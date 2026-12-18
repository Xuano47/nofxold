package market

import (
	"encoding/json"
	"fmt"
	"io"
	"math"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"bunnytrade/logger"
)

const (
	deribitBaseURL      = "https://www.deribit.com/api/v2/public"
	optionsCacheTTL     = 5 * time.Minute
	optionsErrorBackoff = 1 * time.Minute
	optionsMinDVOLBars  = 2
)

type optionsCacheEntry struct {
	data        *OptionsContextData
	fetchedAt   time.Time
	lastErrorAt time.Time
}

var (
	optionsCacheMu   sync.RWMutex
	optionsCache     = make(map[string]*optionsCacheEntry)
	optionsFetchLock sync.Mutex
	deribitClient    = &http.Client{Timeout: 8 * time.Second}
)

var deribitMonths = map[string]time.Month{
	"JAN": time.January,
	"FEB": time.February,
	"MAR": time.March,
	"APR": time.April,
	"MAY": time.May,
	"JUN": time.June,
	"JUL": time.July,
	"AUG": time.August,
	"SEP": time.September,
	"OCT": time.October,
	"NOV": time.November,
	"DEC": time.December,
}

type deribitBookSummary struct {
	InstrumentName          string  `json:"instrument_name"`
	OpenInterest            float64 `json:"open_interest"`
	MarkIV                  float64 `json:"mark_iv"`
	UnderlyingPrice         float64 `json:"underlying_price"`
	EstimatedDeliveryPrice  float64 `json:"estimated_delivery_price"`
}

type deribitBookResp struct {
	Result []deribitBookSummary `json:"result"`
}

type deribitDVOLResp struct {
	Result struct {
		Data [][]float64 `json:"data"`
	} `json:"result"`
}

type deribitRVResp struct {
	Result [][]float64 `json:"result"`
}

type parsedOptionContract struct {
	ExpiryLabel string
	ExpiryTime  time.Time
	Strike      float64
	IsCall      bool
	OI          float64
	MarkIV      float64
	Forward     float64
}

type expiryGroup struct {
	Label      string
	ExpiryTime time.Time
	TotalOI    float64
	Contracts  []parsedOptionContract
}

func deribitOptionsCurrency(symbol string) string {
	switch Normalize(symbol) {
	case "BTCUSDT":
		return "BTC"
	case "ETHUSDT":
		return "ETH"
	default:
		return ""
	}
}

// GetDeribitOptionsContext fetches Deribit options positioning, IV/Skew, and estimated
// dealer GEX for BTC and ETH (returns nil immediately for all other symbols).
func GetDeribitOptionsContext(symbol string) *OptionsContextData {
	currency := deribitOptionsCurrency(symbol)
	if currency == "" {
		return nil
	}

	now := time.Now().UTC()
	optionsCacheMu.RLock()
	if entry, ok := optionsCache[currency]; ok {
		if entry.data != nil && now.Sub(entry.fetchedAt) < optionsCacheTTL {
			data := entry.data
			optionsCacheMu.RUnlock()
			return data
		}
		if !entry.lastErrorAt.IsZero() && now.Sub(entry.lastErrorAt) < optionsErrorBackoff {
			data := entry.data
			optionsCacheMu.RUnlock()
			return data
		}
	}
	optionsCacheMu.RUnlock()

	optionsFetchLock.Lock()
	defer optionsFetchLock.Unlock()

	// Double-check cache after acquiring fetch lock
	now = time.Now().UTC()
	optionsCacheMu.RLock()
	var stale *OptionsContextData
	if entry, ok := optionsCache[currency]; ok {
		stale = entry.data
		if entry.data != nil && now.Sub(entry.fetchedAt) < optionsCacheTTL {
			optionsCacheMu.RUnlock()
			return entry.data
		}
		if !entry.lastErrorAt.IsZero() && now.Sub(entry.lastErrorAt) < optionsErrorBackoff {
			optionsCacheMu.RUnlock()
			return stale
		}
	}
	optionsCacheMu.RUnlock()

	books, dvol, rv, err := fetchDeribitOptionsRaw(currency, now)
	if err != nil {
		logger.Infof("⚠️  [Options] Failed to fetch Deribit %s options: %v", currency, err)
		optionsCacheMu.Lock()
		optionsCache[currency] = &optionsCacheEntry{data: stale, lastErrorAt: now}
		optionsCacheMu.Unlock()
		return stale
	}

	data := computeDeribitOptionsContext(currency, books, dvol, rv, now)
	if data == nil {
		optionsCacheMu.Lock()
		optionsCache[currency] = &optionsCacheEntry{data: stale, lastErrorAt: now}
		optionsCacheMu.Unlock()
		return stale
	}

	optionsCacheMu.Lock()
	optionsCache[currency] = &optionsCacheEntry{data: data, fetchedAt: now}
	optionsCacheMu.Unlock()
	return data
}

func fetchDeribitOptionsRaw(currency string, now time.Time) ([]deribitBookSummary, [][]float64, [][]float64, error) {
	nowMs := now.UnixMilli()
	start90dMs := now.Add(-90 * 24 * time.Hour).UnixMilli()

	var (
		wg       sync.WaitGroup
		books    []deribitBookSummary
		booksErr error
		dvol     [][]float64
		rv       [][]float64
	)

	wg.Add(3)
	go func() {
		defer wg.Done()
		var resp deribitBookResp
		url := fmt.Sprintf("%s/get_book_summary_by_currency?currency=%s&kind=option", deribitBaseURL, currency)
		if err := getDeribitJSON(url, &resp); err != nil {
			booksErr = err
			return
		}
		books = resp.Result
	}()

	go func() {
		defer wg.Done()
		var resp deribitDVOLResp
		url := fmt.Sprintf("%s/get_volatility_index_data?currency=%s&start_timestamp=%d&end_timestamp=%d&resolution=1D",
			deribitBaseURL, currency, start90dMs, nowMs)
		if err := getDeribitJSON(url, &resp); err == nil {
			dvol = resp.Result.Data
		}
	}()

	go func() {
		defer wg.Done()
		var resp deribitRVResp
		url := fmt.Sprintf("%s/get_historical_volatility?currency=%s", deribitBaseURL, currency)
		if err := getDeribitJSON(url, &resp); err == nil {
			rv = resp.Result
		}
	}()

	wg.Wait()
	if booksErr != nil {
		return nil, nil, nil, booksErr
	}
	return books, dvol, rv, nil
}

func getDeribitJSON(url string, out interface{}) error {
	req, err := http.NewRequest(http.MethodGet, url, nil)
	if err != nil {
		return err
	}
	resp, err := deribitClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
		return fmt.Errorf("HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(body)))
	}
	return json.NewDecoder(resp.Body).Decode(out)
}

// parseDeribitInstrument parses instruments like "BTC-18DEC26-50000-C" or "BTC-1JAN27-60000-P".
func parseDeribitInstrument(name string) (expLabel string, expTime time.Time, strike float64, isCall bool, ok bool) {
	parts := strings.Split(strings.TrimSpace(name), "-")
	if len(parts) != 4 {
		return "", time.Time{}, 0, false, false
	}
	expLabel = parts[1]
	expTime, ok = parseDeribitExpiry(expLabel)
	if !ok {
		return "", time.Time{}, 0, false, false
	}
	strike, err := strconv.ParseFloat(parts[2], 64)
	if err != nil || strike <= 0 {
		return "", time.Time{}, 0, false, false
	}
	switch parts[3] {
	case "C":
		isCall = true
	case "P":
		isCall = false
	default:
		return "", time.Time{}, 0, false, false
	}
	return expLabel, expTime, strike, isCall, true
}

func parseDeribitExpiry(label string) (time.Time, bool) {
	if len(label) < 6 || len(label) > 7 {
		return time.Time{}, false
	}
	n := len(label)
	yearStr := label[n-2:]
	monStr := strings.ToUpper(label[n-5 : n-2])
	dayStr := label[:n-5]

	month, ok := deribitMonths[monStr]
	if !ok {
		return time.Time{}, false
	}
	day, err := strconv.Atoi(dayStr)
	if err != nil || day < 1 || day > 31 {
		return time.Time{}, false
	}
	yy, err := strconv.Atoi(yearStr)
	if err != nil {
		return time.Time{}, false
	}
	// Deribit options settle at 08:00 UTC on expiry date.
	return time.Date(2000+yy, month, day, 8, 0, 0, 0, time.UTC), true
}

func computeDeribitOptionsContext(currency string, books []deribitBookSummary, dvolCandles [][]float64, rvPoints [][]float64, now time.Time) *OptionsContextData {
	if len(books) == 0 {
		return nil
	}

	groupMap := make(map[string]*expiryGroup)
	var spotSamples []float64
	var totalChainOI float64

	for _, b := range books {
		expLabel, expTime, strike, isCall, ok := parseDeribitInstrument(b.InstrumentName)
		if !ok || !expTime.After(now) {
			continue
		}
		if b.EstimatedDeliveryPrice > 0 {
			spotSamples = append(spotSamples, b.EstimatedDeliveryPrice)
		} else if b.UnderlyingPrice > 0 {
			spotSamples = append(spotSamples, b.UnderlyingPrice)
		}
		fwd := b.UnderlyingPrice
		if fwd <= 0 {
			fwd = b.EstimatedDeliveryPrice
		}

		grp, exists := groupMap[expLabel]
		if !exists {
			grp = &expiryGroup{Label: expLabel, ExpiryTime: expTime}
			groupMap[expLabel] = grp
		}
		oi := math.Max(0, b.OpenInterest)
		grp.TotalOI += oi
		totalChainOI += oi
		grp.Contracts = append(grp.Contracts, parsedOptionContract{
			ExpiryLabel: expLabel,
			ExpiryTime:  expTime,
			Strike:      strike,
			IsCall:      isCall,
			OI:          oi,
			MarkIV:      b.MarkIV,
			Forward:     fwd,
		})
	}

	if len(groupMap) == 0 || len(spotSamples) == 0 {
		return nil
	}
	sort.Float64s(spotSamples)
	spot := spotSamples[len(spotSamples)/2]
	if spot <= 0 {
		return nil
	}

	groups := make([]*expiryGroup, 0, len(groupMap))
	for _, g := range groupMap {
		if g.TotalOI > 0 {
			groups = append(groups, g)
		}
	}
	if len(groups) == 0 {
		return nil
	}
	sort.Slice(groups, func(i, j int) bool {
		return groups[i].ExpiryTime.Before(groups[j].ExpiryTime)
	})

	front := selectFrontExpiry(groups, totalChainOI)
	nextMajor := selectNextMajorExpiry(groups, front, now)

	out := &OptionsContextData{
		Currency:        currency,
		AsOfUTC:         now.UTC().Format("15:04"),
		SpotPrice:       spot,
		FrontExpiry:     summarizeExpiry(front, spot, now),
		NextMajorExpiry: summarizeExpiry(nextMajor, spot, now),
	}

	volExpiry := selectVolExpiry(groups, front, now)
	populateATMAndSkew(out, volExpiry, spot, now)
	populateDVOLAndRV(out, dvolCandles, rvPoints)
	populateEstimatedGEX(out, groups, spot, now)

	return out
}

func selectFrontExpiry(groups []*expiryGroup, totalChainOI float64) *expiryGroup {
	minMaterialOI := totalChainOI * 0.01
	for _, g := range groups {
		if g.ExpiryTime.Weekday() == time.Friday && g.TotalOI >= minMaterialOI {
			return g
		}
	}
	for _, g := range groups {
		if g.ExpiryTime.Weekday() == time.Friday {
			return g
		}
	}
	return groups[0]
}

func selectNextMajorExpiry(groups []*expiryGroup, front *expiryGroup, now time.Time) *expiryGroup {
	if front == nil {
		return nil
	}
	var bestWithin120 *expiryGroup
	var bestAny *expiryGroup
	for _, g := range groups {
		if !g.ExpiryTime.After(front.ExpiryTime) {
			continue
		}
		if bestAny == nil || g.TotalOI > bestAny.TotalOI {
			bestAny = g
		}
		if g.ExpiryTime.Sub(now) <= 120*24*time.Hour {
			if bestWithin120 == nil || g.TotalOI > bestWithin120.TotalOI {
				bestWithin120 = g
			}
		}
	}
	if bestWithin120 != nil {
		return bestWithin120
	}
	return bestAny
}

func selectVolExpiry(groups []*expiryGroup, front *expiryGroup, now time.Time) *expiryGroup {
	if front != nil && front.ExpiryTime.Sub(now) >= 24*time.Hour {
		return front
	}
	for _, g := range groups {
		if g.ExpiryTime.Sub(now) >= 24*time.Hour {
			return g
		}
	}
	return front
}

func summarizeExpiry(grp *expiryGroup, spot float64, now time.Time) *OptionsExpirySummary {
	if grp == nil || len(grp.Contracts) == 0 {
		return nil
	}

	callByStrike := make(map[float64]float64)
	putByStrike := make(map[float64]float64)
	strikeSet := make(map[float64]struct{})
	var callTotal, putTotal float64

	for _, c := range grp.Contracts {
		strikeSet[c.Strike] = struct{}{}
		if c.IsCall {
			callTotal += c.OI
			callByStrike[c.Strike] += c.OI
		} else {
			putTotal += c.OI
			putByStrike[c.Strike] += c.OI
		}
	}

	strikes := make([]float64, 0, len(strikeSet))
	for k := range strikeSet {
		strikes = append(strikes, k)
	}
	sort.Float64s(strikes)

	var callWallPrice, callWallOI float64
	var putWallPrice, putWallOI float64
	for _, k := range strikes {
		if oi := callByStrike[k]; oi > callWallOI {
			callWallOI = oi
			callWallPrice = k
		}
		if oi := putByStrike[k]; oi > putWallOI {
			putWallOI = oi
			putWallPrice = k
		}
	}

	maxPain := 0.0
	bestPain := math.Inf(1)
	for _, settle := range strikes {
		pain := 0.0
		for k, oi := range callByStrike {
			if settle > k {
				pain += (settle - k) * oi
			}
		}
		for k, oi := range putByStrike {
			if k > settle {
				pain += (k - settle) * oi
			}
		}
		if pain < bestPain || (math.Abs(pain-bestPain) <= 1e-6 && math.Abs(settle-spot) < math.Abs(maxPain-spot)) {
			bestPain = pain
			maxPain = settle
		}
	}

	var callShare, putShare float64
	if callTotal > 0 {
		callShare = (callWallOI / callTotal) * 100.0
	}
	if putTotal > 0 {
		putShare = (putWallOI / putTotal) * 100.0
	}

	return &OptionsExpirySummary{
		ExpiryLabel:   grp.Label,
		DaysToExpiry:  grp.ExpiryTime.Sub(now).Hours() / 24.0,
		TotalOI:       callTotal + putTotal,
		CallTotalOI:   callTotal,
		PutTotalOI:    putTotal,
		MaxPain:       maxPain,
		CallWallPrice: callWallPrice,
		CallWallOI:    callWallOI,
		CallWallShare: callShare,
		PutWallPrice:  putWallPrice,
		PutWallOI:     putWallOI,
		PutWallShare:  putShare,
	}
}

func populateATMAndSkew(out *OptionsContextData, grp *expiryGroup, spot float64, now time.Time) {
	if grp == nil || len(grp.Contracts) == 0 {
		return
	}
	tYears := grp.ExpiryTime.Sub(now).Seconds() / (365.0 * 86400.0)
	if tYears <= 0 {
		return
	}

	// Find ATM strike (closest to forward/spot with mark_iv > 0)
	bestDist := math.Inf(1)
	atmStrike := 0.0
	for _, c := range grp.Contracts {
		if c.MarkIV <= 0 {
			continue
		}
		ref := c.Forward
		if ref <= 0 {
			ref = spot
		}
		if d := math.Abs(c.Strike - ref); d < bestDist {
			bestDist = d
			atmStrike = c.Strike
		}
	}
	if atmStrike > 0 {
		var sumIV float64
		var cnt int
		for _, c := range grp.Contracts {
			if c.Strike == atmStrike && c.MarkIV > 0 {
				sumIV += c.MarkIV
				cnt++
			}
		}
		if cnt > 0 {
			out.ATMIV = sumIV / float64(cnt)
		}
	}

	// Find 25-delta Call and Put IVs
	bestCallDiff := math.Inf(1)
	bestPutDiff := math.Inf(1)
	var call25IV, put25IV float64
	for _, c := range grp.Contracts {
		if c.MarkIV <= 0 {
			continue
		}
		ref := c.Forward
		if ref <= 0 {
			ref = spot
		}
		callDelta, _, ok := black76Greeks(ref, c.Strike, tYears, c.MarkIV/100.0)
		if !ok {
			continue
		}
		if c.IsCall {
			if callDelta >= 0.10 && callDelta <= 0.45 {
				if diff := math.Abs(callDelta - 0.25); diff < bestCallDiff {
					bestCallDiff = diff
					call25IV = c.MarkIV
				}
			}
		} else {
			putDelta := callDelta - 1.0
			if putDelta <= -0.10 && putDelta >= -0.45 {
				if diff := math.Abs(putDelta - (-0.25)); diff < bestPutDiff {
					bestPutDiff = diff
					put25IV = c.MarkIV
				}
			}
		}
	}

	if call25IV > 0 && put25IV > 0 {
		out.Call25dIV = call25IV
		out.Put25dIV = put25IV
		out.RR25d = call25IV - put25IV
		out.Has25dRR = true
	}
}

func populateDVOLAndRV(out *OptionsContextData, dvolCandles [][]float64, rvPoints [][]float64) {
	if len(dvolCandles) > 0 {
		var valid []struct {
			ts    float64
			close float64
		}
		for _, row := range dvolCandles {
			if len(row) >= 5 && row[4] > 0 {
				valid = append(valid, struct {
					ts    float64
					close float64
				}{ts: row[0], close: row[4]})
			}
		}
		if len(valid) > 0 {
			latest := valid[len(valid)-1]
			out.DVOL = latest.close
			if len(valid) >= optionsMinDVOLBars {
				below := 0
				for _, pt := range valid {
					if pt.close <= latest.close {
						below++
					}
				}
				out.DVOLPct90d = (float64(below) / float64(len(valid))) * 100.0
				out.HasDVOLPct90d = true

				targetTs := latest.ts - float64(7*24*3600*1000)
				maxTol := float64(2 * 24 * 3600 * 1000)
				bestDiff := math.Inf(1)
				prev7d := 0.0
				for _, pt := range valid {
					if diff := math.Abs(pt.ts - targetTs); diff < bestDiff && diff <= maxTol {
						bestDiff = diff
						prev7d = pt.close
					}
				}
				if prev7d > 0 {
					out.DVOLChange7d = latest.close - prev7d
					out.HasDVOLChange7d = true
				}
			}
		}
	}

	for i := len(rvPoints) - 1; i >= 0; i-- {
		if len(rvPoints[i]) >= 2 && rvPoints[i][1] > 0 {
			out.RV = rvPoints[i][1]
			break
		}
	}
	if out.RV > 0 {
		ivRef := out.DVOL
		if ivRef <= 0 {
			ivRef = out.ATMIV
		}
		if ivRef > 0 {
			out.IVRVRatio = ivRef / out.RV
		}
	}
}

func populateEstimatedGEX(out *OptionsContextData, groups []*expiryGroup, spot float64, now time.Time) {
	if spot <= 0 {
		return
	}

	var all []parsedOptionContract
	for _, g := range groups {
		for _, c := range g.Contracts {
			if c.OI > 0 && c.MarkIV > 0 && c.ExpiryTime.After(now) {
				all = append(all, c)
			}
		}
	}
	if len(all) == 0 {
		return
	}

	absByStrike := make(map[float64]float64)
	var netGEX, totalAbsGamma, gamma01DTE float64

	for _, c := range all {
		tYears := c.ExpiryTime.Sub(now).Seconds() / (365.0 * 86400.0)
		_, gamma, ok := black76Greeks(spot, c.Strike, tYears, c.MarkIV/100.0)
		if !ok {
			continue
		}
		dollarGamma := gamma * c.OI * spot * spot * 0.01
		if c.IsCall {
			netGEX += dollarGamma
		} else {
			netGEX -= dollarGamma
		}
		absByStrike[c.Strike] += dollarGamma
		totalAbsGamma += dollarGamma
		if c.ExpiryTime.Sub(now) <= 24*time.Hour {
			gamma01DTE += dollarGamma
		}
	}

	if totalAbsGamma <= 0 {
		return
	}
	out.EstNetGEXUSD = netGEX
	out.ZeroOneDTEShare = (gamma01DTE / totalAbsGamma) * 100.0

	type strikeGamma struct {
		strike float64
		gamma  float64
	}
	ranked := make([]strikeGamma, 0, len(absByStrike))
	for k, g := range absByStrike {
		ranked = append(ranked, strikeGamma{strike: k, gamma: g})
	}
	sort.Slice(ranked, func(i, j int) bool {
		if ranked[i].gamma == ranked[j].gamma {
			return ranked[i].strike < ranked[j].strike
		}
		return ranked[i].gamma > ranked[j].gamma
	})
	for i := 0; i < len(ranked) && i < 2; i++ {
		out.GammaPeakPrices = append(out.GammaPeakPrices, ranked[i].strike)
	}

	// Scan +-20% around spot to locate the nearest zero-crossing (Gamma Flip)
	const gridSteps = 80
	lowP := spot * 0.80
	highP := spot * 1.20
	step := (highP - lowP) / float64(gridSteps)
	evalNet := func(p float64) float64 {
		sum := 0.0
		for _, c := range all {
			tYears := c.ExpiryTime.Sub(now).Seconds() / (365.0 * 86400.0)
			_, gamma, ok := black76Greeks(p, c.Strike, tYears, c.MarkIV/100.0)
			if !ok {
				continue
			}
			dg := gamma * c.OI * p * p * 0.01
			if c.IsCall {
				sum += dg
			} else {
				sum -= dg
			}
		}
		return sum
	}

	prevP := lowP
	prevG := evalNet(prevP)
	bestDist := math.Inf(1)
	for i := 1; i <= gridSteps; i++ {
		curP := lowP + float64(i)*step
		curG := evalNet(curP)
		if (prevG <= 0 && curG >= 0) || (prevG >= 0 && curG <= 0) {
			if prevG != curG {
				flip := prevP + (-prevG/(curG-prevG))*(curP-prevP)
				if d := math.Abs(flip - spot); d < bestDist {
					bestDist = d
					out.GammaFlipPrice = flip
					out.HasGammaFlip = true
				}
			}
		}
		prevP = curP
		prevG = curG
	}
}

func black76Greeks(forward, strike, tYears, sigma float64) (callDelta, gamma float64, ok bool) {
	if forward <= 0 || strike <= 0 || tYears <= 0 || sigma <= 0 {
		return 0, 0, false
	}
	sqrtT := math.Sqrt(tYears)
	volSqrtT := sigma * sqrtT
	if volSqrtT <= 0 {
		return 0, 0, false
	}
	d1 := (math.Log(forward/strike) + 0.5*sigma*sigma*tYears) / volSqrtT
	callDelta = 0.5 * math.Erfc(-d1/math.Sqrt2)
	pdf := math.Exp(-0.5*d1*d1) / math.Sqrt(2.0*math.Pi)
	gamma = pdf / (forward * volSqrtT)
	return callDelta, gamma, !math.IsNaN(callDelta) && !math.IsNaN(gamma)
}

func formatCompactOI(v float64) string {
	if v >= 1000 {
		return fmt.Sprintf("%.1fk", v/1000.0)
	}
	return fmt.Sprintf("%.0f", v)
}

func formatUSDCompact(val float64) string {
	abs := math.Abs(val)
	sign := ""
	if val < 0 {
		sign = "-"
	}

	if abs >= 1_000_000_000 {
		return fmt.Sprintf("%s$%.1fB", sign, abs/1_000_000_000)
	} else if abs >= 1_000_000 {
		return fmt.Sprintf("%s$%.1fM", sign, abs/1_000_000)
	} else if abs >= 1_000 {
		return fmt.Sprintf("%s$%.1fK", sign, abs/1_000)
	}
	return fmt.Sprintf("%s$%.1f", sign, abs)
}

func formatStrikePrice(v float64) string {
	if v <= 0 {
		return "0"
	}
	if math.Abs(v-math.Round(v)) < 1e-6 && v >= 10 {
		return fmt.Sprintf("%.0f", math.Round(v))
	}
	return FormatCompact(v, PriceDecimals(v))
}

func formatExpiryWallLine(prefix string, exp *OptionsExpirySummary) string {
	if exp == nil || exp.TotalOI <= 0 {
		return ""
	}
	return fmt.Sprintf("  - %s: MaxPain %s | CallWall %s (%s/%s, %.0f%%) | PutWall %s (%s/%s, %.0f%%)\n",
		prefix,
		formatStrikePrice(exp.MaxPain),
		formatStrikePrice(exp.CallWallPrice), formatCompactOI(exp.CallWallOI), formatCompactOI(exp.CallTotalOI), exp.CallWallShare,
		formatStrikePrice(exp.PutWallPrice), formatCompactOI(exp.PutWallOI), formatCompactOI(exp.PutTotalOI), exp.PutWallShare,
	)
}

// FormatOptionsContextPrompt formats Deribit BTC/ETH options structure into compact prompt lines.
func FormatOptionsContextPrompt(opt *OptionsContextData) string {
	if opt == nil || opt.FrontExpiry == nil {
		return ""
	}

	var sb strings.Builder
	sb.WriteString(fmt.Sprintf("Options (Deribit, as of %s UTC, exp %s in %.1fd):\n",
		opt.AsOfUTC, opt.FrontExpiry.ExpiryLabel, opt.FrontExpiry.DaysToExpiry))

	sb.WriteString(formatExpiryWallLine(
		fmt.Sprintf("Front Expiry (OI %s)", formatCompactOI(opt.FrontExpiry.TotalOI)),
		opt.FrontExpiry,
	))

	if opt.NextMajorExpiry != nil && opt.NextMajorExpiry.TotalOI > 0 {
		sb.WriteString(formatExpiryWallLine(
			fmt.Sprintf("Next Major (%s, %.1fd, OI %s)", opt.NextMajorExpiry.ExpiryLabel, opt.NextMajorExpiry.DaysToExpiry, formatCompactOI(opt.NextMajorExpiry.TotalOI)),
			opt.NextMajorExpiry,
		))
	}

	var volParts []string
	if opt.ATMIV > 0 {
		volParts = append(volParts, fmt.Sprintf("ATM IV %.1f%%", opt.ATMIV))
	}
	if opt.DVOL > 0 {
		var dvolDetails []string
		if opt.HasDVOLPct90d {
			dvolDetails = append(dvolDetails, fmt.Sprintf("90d pct %.0f%%", opt.DVOLPct90d))
		}
		if opt.HasDVOLChange7d {
			dvolDetails = append(dvolDetails, fmt.Sprintf("7d %+.1fpt", opt.DVOLChange7d))
		}
		if len(dvolDetails) > 0 {
			volParts = append(volParts, fmt.Sprintf("DVOL %.1f%% (%s)", opt.DVOL, strings.Join(dvolDetails, ", ")))
		} else {
			volParts = append(volParts, fmt.Sprintf("DVOL %.1f%%", opt.DVOL))
		}
	}
	if opt.IVRVRatio > 0 {
		numLabel := "DVOL"
		if opt.DVOL <= 0 {
			numLabel = "ATMIV"
		}
		if opt.RV > 0 {
			volParts = append(volParts, fmt.Sprintf("%s/DeribitHV %.2f (HV %.1f%%)", numLabel, opt.IVRVRatio, opt.RV))
		} else {
			volParts = append(volParts, fmt.Sprintf("%s/DeribitHV %.2f", numLabel, opt.IVRVRatio))
		}
	}
	if opt.Has25dRR {
		volParts = append(volParts, fmt.Sprintf("25d RR %+.1f%% (Call %.1f%% vs Put %.1f%%)",
			opt.RR25d, opt.Call25dIV, opt.Put25dIV))
	}
	if len(volParts) > 0 {
		sb.WriteString("  - Vol & Skew: ")
		sb.WriteString(strings.Join(volParts, " | "))
		sb.WriteString("\n")
	}

	if len(opt.GammaPeakPrices) > 0 || opt.HasGammaFlip || opt.EstNetGEXUSD != 0 {
		gexParts := []string{fmt.Sprintf("Net %s", formatUSDCompact(opt.EstNetGEXUSD))}
		if opt.HasGammaFlip {
			gexParts = append(gexParts, fmt.Sprintf("Flip %s", formatStrikePrice(opt.GammaFlipPrice)))
		}
		if len(opt.GammaPeakPrices) > 0 {
			peaks := make([]string, len(opt.GammaPeakPrices))
			for i, p := range opt.GammaPeakPrices {
				peaks[i] = formatStrikePrice(p)
			}
			gexParts = append(gexParts, fmt.Sprintf("Gamma Peaks %s", strings.Join(peaks, "/")))
		}
		gexParts = append(gexParts, fmt.Sprintf("0-1DTE Share %.0f%%", opt.ZeroOneDTEShare))
		sb.WriteString("  - Est. GEX (dealer-assumption): ")
		sb.WriteString(strings.Join(gexParts, " | "))
		sb.WriteString("\n")
	}

	return strings.TrimRight(sb.String(), "\n")
}
