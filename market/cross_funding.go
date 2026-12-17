package market

import (
	"context"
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
)

const (
	binancePremiumIndexURL = "https://fapi.binance.com/fapi/v1/premiumIndex"
	binanceFundingInfoURL  = "https://fapi.binance.com/fapi/v1/fundingInfo"
	bybitLinearTickersURL  = "https://api.bybit.com/v5/market/tickers?category=linear"
	okxSwapInstrumentsURL  = "https://www.okx.com/api/v5/public/instruments?instType=SWAP"
	okxFundingRateURLFmt   = "https://www.okx.com/api/v5/public/funding-rate?instId=%s"

	crossMarketCacheTTL = 5 * time.Minute
	crossRegistryTTL    = time.Hour
	bybitTopNSymbols    = 50
)

var crossHTTPClient = &http.Client{Timeout: 8 * time.Second}

type bnBulkCache struct {
	mu        sync.Mutex
	perps     map[string]float64             // symbol -> lastFundingRate
	quarterly map[string]*QuarterlyBasisPoint // base symbol (e.g. "BTCUSDT") -> selected quarterly contract
	fetchedAt time.Time
}

type bybitTickerSnapshot struct {
	funding   map[string]ExchangeFundingPoint
	top50     []string
	fetchedAt time.Time
}

type okxSwapRegistry struct {
	mu        sync.Mutex
	ctValMap  map[string]float64 // instId (e.g. "BTC-USDT-SWAP") -> ctVal
	fetchedAt time.Time
}

type bnFundingInfoCache struct {
	mu        sync.Mutex
	intervals map[string]int // symbol -> intervalHours (only non-default entries or all entries)
	fetchedAt time.Time
}

type okxFundCacheEntry struct {
	pt        ExchangeFundingPoint
	has       bool
	fetchedAt time.Time
}

var (
	bnPremCache       bnBulkCache
	bnIntervalCache   bnFundingInfoCache
	okxInstReg        okxSwapRegistry
	bybitCacheMu      sync.Mutex
	bybitCacheState   bybitTickerSnapshot
	okxPerSymFundMu   sync.Mutex
	okxPerSymFundMap  = make(map[string]okxFundCacheEntry)
)

func getBinancePremiumSnapshot() (map[string]float64, map[string]*QuarterlyBasisPoint) {
	bnPremCache.mu.Lock()
	defer bnPremCache.mu.Unlock()
	if bnPremCache.perps != nil && time.Since(bnPremCache.fetchedAt) < crossMarketCacheTTL {
		return bnPremCache.perps, bnPremCache.quarterly
	}

	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, binancePremiumIndexURL, nil)
	if err != nil {
		return bnPremCache.perps, bnPremCache.quarterly
	}
	resp, err := crossHTTPClient.Do(req)
	if err != nil || resp.StatusCode != http.StatusOK {
		if resp != nil {
			resp.Body.Close()
		}
		return bnPremCache.perps, bnPremCache.quarterly
	}
	defer resp.Body.Close()

	var rows []struct {
		Symbol          string `json:"symbol"`
		MarkPrice       string `json:"markPrice"`
		IndexPrice      string `json:"indexPrice"`
		LastFundingRate string `json:"lastFundingRate"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 4<<20)).Decode(&rows); err != nil {
		return bnPremCache.perps, bnPremCache.quarterly
	}

	now := time.Now().UTC()
	perps := make(map[string]float64, len(rows))
	qCandidates := make(map[string][]*QuarterlyBasisPoint)

	for _, r := range rows {
		if strings.Contains(r.Symbol, "_") {
			parts := strings.SplitN(r.Symbol, "_", 2)
			if len(parts) != 2 || len(parts[1]) != 6 {
				continue
			}
			mark, e1 := strconv.ParseFloat(r.MarkPrice, 64)
			idx, e2 := strconv.ParseFloat(r.IndexPrice, 64)
			if e1 != nil || e2 != nil || mark <= 0 || idx <= 0 {
				continue
			}
			qb := computeQuarterlyBasis(r.Symbol, parts[1], mark, idx, now)
			if qb != nil {
				qCandidates[parts[0]] = append(qCandidates[parts[0]], qb)
			}
			continue
		}
		if fr, err := strconv.ParseFloat(r.LastFundingRate, 64); err == nil {
			perps[r.Symbol] = fr
		}
	}

	quarterly := make(map[string]*QuarterlyBasisPoint, len(qCandidates))
	for baseSym, list := range qCandidates {
		if chosen := pickQuarterlyContract(list); chosen != nil {
			quarterly[baseSym] = chosen
		}
	}

	bnPremCache.perps = perps
	bnPremCache.quarterly = quarterly
	bnPremCache.fetchedAt = time.Now()
	return perps, quarterly
}

func computeQuarterlyBasis(contract, yymmdd string, mark, index float64, now time.Time) *QuarterlyBasisPoint {
	expDay, err := time.ParseInLocation("060102", yymmdd, time.UTC)
	if err != nil {
		return nil
	}
	expiry := expDay.Add(8 * time.Hour) // Binance quarterly contracts settle at 08:00 UTC
	days := expiry.Sub(now).Hours() / 24.0
	if days <= 1.0 || index <= 0 || mark <= 0 {
		return nil
	}
	basisPct := ((mark - index) / index) * 100.0
	annPct := basisPct * (365.0 / days)
	return &QuarterlyBasisPoint{
		Contract:      contract,
		DaysToExpiry:  days,
		MarkPrice:     mark,
		IndexPrice:    index,
		BasisPct:      basisPct,
		AnnualizedPct: annPct,
	}
}

func pickQuarterlyContract(list []*QuarterlyBasisPoint) *QuarterlyBasisPoint {
	if len(list) == 0 {
		return nil
	}
	sort.Slice(list, func(i, j int) bool {
		return list[i].DaysToExpiry < list[j].DaysToExpiry
	})
	for _, c := range list {
		if c.DaysToExpiry >= 7.0 {
			return c
		}
	}
	return list[0]
}

func getBinanceFundingIntervalMap() map[string]int {
	bnIntervalCache.mu.Lock()
	defer bnIntervalCache.mu.Unlock()
	if bnIntervalCache.intervals != nil && time.Since(bnIntervalCache.fetchedAt) < crossRegistryTTL {
		return bnIntervalCache.intervals
	}

	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, binanceFundingInfoURL, nil)
	if err != nil {
		return bnIntervalCache.intervals
	}
	resp, err := crossHTTPClient.Do(req)
	if err != nil || resp.StatusCode != http.StatusOK {
		if resp != nil {
			resp.Body.Close()
		}
		return bnIntervalCache.intervals
	}
	defer resp.Body.Close()

	var rows []struct {
		Symbol               string `json:"symbol"`
		FundingIntervalHours int    `json:"fundingIntervalHours"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 2<<20)).Decode(&rows); err != nil {
		return bnIntervalCache.intervals
	}
	out := make(map[string]int, len(rows))
	for _, r := range rows {
		if r.FundingIntervalHours > 0 {
			out[r.Symbol] = r.FundingIntervalHours
		}
	}
	bnIntervalCache.intervals = out
	bnIntervalCache.fetchedAt = time.Now()
	return out
}

func getBybitTickersSnapshot() (map[string]ExchangeFundingPoint, []string) {
	bybitCacheMu.Lock()
	defer bybitCacheMu.Unlock()
	if bybitCacheState.funding != nil && time.Since(bybitCacheState.fetchedAt) < crossMarketCacheTTL {
		return bybitCacheState.funding, bybitCacheState.top50
	}

	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, bybitLinearTickersURL, nil)
	if err != nil {
		return bybitCacheState.funding, bybitCacheState.top50
	}
	resp, err := crossHTTPClient.Do(req)
	if err != nil || resp.StatusCode != http.StatusOK {
		if resp != nil {
			resp.Body.Close()
		}
		return bybitCacheState.funding, bybitCacheState.top50
	}
	defer resp.Body.Close()

	var payload struct {
		RetCode int `json:"retCode"`
		Result  struct {
			List []struct {
				Symbol              string `json:"symbol"`
				FundingRate         string `json:"fundingRate"`
				FundingIntervalHour string `json:"fundingIntervalHour"`
				Turnover24h         string `json:"turnover24h"`
			} `json:"list"`
		} `json:"result"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 8<<20)).Decode(&payload); err != nil || payload.RetCode != 0 {
		return bybitCacheState.funding, bybitCacheState.top50
	}

	type volRank struct {
		sym  string
		turn float64
	}
	fundingMap := make(map[string]ExchangeFundingPoint, len(payload.Result.List))
	ranked := make([]volRank, 0, len(payload.Result.List))

	for _, item := range payload.Result.List {
		if !strings.HasSuffix(item.Symbol, "USDT") || strings.Contains(item.Symbol, "-") {
			continue
		}
		fr, err := strconv.ParseFloat(item.FundingRate, 64)
		if err != nil {
			continue
		}
		ih, err := strconv.Atoi(item.FundingIntervalHour)
		if err != nil || ih <= 0 {
			ih = 8
		}
		fundingMap[item.Symbol] = ExchangeFundingPoint{
			Exchange:      "BYB",
			Rate:          fr,
			IntervalHours: ih,
		}
		if tv, err := strconv.ParseFloat(item.Turnover24h, 64); err == nil && tv > 0 {
			ranked = append(ranked, volRank{sym: item.Symbol, turn: tv})
		}
	}

	sort.Slice(ranked, func(i, j int) bool { return ranked[i].turn > ranked[j].turn })
	limit := bybitTopNSymbols
	if len(ranked) < limit {
		limit = len(ranked)
	}
	top50 := make([]string, limit)
	for i := 0; i < limit; i++ {
		top50[i] = ranked[i].sym
	}

	bybitCacheState = bybitTickerSnapshot{
		funding:   fundingMap,
		top50:     top50,
		fetchedAt: time.Now(),
	}
	return bybitCacheState.funding, bybitCacheState.top50
}

func getOKXSwapRegistry() map[string]float64 {
	okxInstReg.mu.Lock()
	defer okxInstReg.mu.Unlock()
	if okxInstReg.ctValMap != nil && time.Since(okxInstReg.fetchedAt) < crossRegistryTTL {
		return okxInstReg.ctValMap
	}

	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, okxSwapInstrumentsURL, nil)
	if err != nil {
		return okxInstReg.ctValMap
	}
	resp, err := crossHTTPClient.Do(req)
	if err != nil || resp.StatusCode != http.StatusOK {
		if resp != nil {
			resp.Body.Close()
		}
		return okxInstReg.ctValMap
	}
	defer resp.Body.Close()

	var payload struct {
		Code string `json:"code"`
		Data []struct {
			InstID string `json:"instId"`
			CtVal  string `json:"ctVal"`
			State  string `json:"state"`
		} `json:"data"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 4<<20)).Decode(&payload); err != nil || payload.Code != "0" {
		return okxInstReg.ctValMap
	}

	m := make(map[string]float64, len(payload.Data))
	for _, d := range payload.Data {
		if !strings.HasSuffix(d.InstID, "-USDT-SWAP") || (d.State != "" && d.State != "live") {
			continue
		}
		ctVal, err := strconv.ParseFloat(d.CtVal, 64)
		if err != nil || ctVal <= 0 {
			continue
		}
		m[d.InstID] = ctVal
	}

	okxInstReg.ctValMap = m
	okxInstReg.fetchedAt = time.Now()
	return m
}

func resolveOKXSwapInstID(normSymbol string, okxMap map[string]float64) string {
	if len(okxMap) == 0 {
		return ""
	}
	base := strings.TrimSuffix(Normalize(normSymbol), "USDT")
	direct := base + "-USDT-SWAP"
	if _, ok := okxMap[direct]; ok {
		return direct
	}
	if strings.HasPrefix(base, "1000") {
		alt := base[4:] + "-USDT-SWAP"
		if _, ok := okxMap[alt]; ok {
			return alt
		}
	}
	return ""
}

func getOKXSymbolFunding(instID string) (ExchangeFundingPoint, bool) {
	if instID == "" {
		return ExchangeFundingPoint{}, false
	}
	okxPerSymFundMu.Lock()
	if ent, ok := okxPerSymFundMap[instID]; ok && time.Since(ent.fetchedAt) < crossMarketCacheTTL {
		okxPerSymFundMu.Unlock()
		return ent.pt, ent.has
	}
	okxPerSymFundMu.Unlock()

	ctx, cancel := context.WithTimeout(context.Background(), 6*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, fmt.Sprintf(okxFundingRateURLFmt, instID), nil)
	if err != nil {
		return ExchangeFundingPoint{}, false
	}
	resp, err := crossHTTPClient.Do(req)
	if err != nil || resp.StatusCode != http.StatusOK {
		if resp != nil {
			resp.Body.Close()
		}
		return ExchangeFundingPoint{}, false
	}
	defer resp.Body.Close()

	var payload struct {
		Code string `json:"code"`
		Data []struct {
			FundingRate     string `json:"fundingRate"`
			FundingTime     string `json:"fundingTime"`
			NextFundingTime string `json:"nextFundingTime"`
		} `json:"data"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 256<<10)).Decode(&payload); err != nil || payload.Code != "0" || len(payload.Data) == 0 {
		return ExchangeFundingPoint{}, false
	}
	d := payload.Data[0]
	fr, err := strconv.ParseFloat(d.FundingRate, 64)
	if err != nil {
		return ExchangeFundingPoint{}, false
	}
	ih := 8
	ft, e1 := strconv.ParseInt(d.FundingTime, 10, 64)
	nft, e2 := strconv.ParseInt(d.NextFundingTime, 10, 64)
	if e1 == nil && e2 == nil && nft > ft {
		h := int(math.Round(float64(nft-ft) / 3_600_000.0))
		if h > 0 && h <= 24 {
			ih = h
		}
	}

	pt := ExchangeFundingPoint{Exchange: "OKX", Rate: fr, IntervalHours: ih}
	okxPerSymFundMu.Lock()
	okxPerSymFundMap[instID] = okxFundCacheEntry{pt: pt, has: true, fetchedAt: time.Now()}
	okxPerSymFundMu.Unlock()
	return pt, true
}

// GetCrossExchangeFunding collects Binance, Bybit & OKX funding rates plus Binance quarterly basis.
func GetCrossExchangeFunding(symbol string, isXyzAsset bool) *CrossExchangeFundingData {
	if isXyzAsset {
		return nil
	}
	norm := Normalize(symbol)

	var (
		bnPerps     map[string]float64
		bnQuarterly map[string]*QuarterlyBasisPoint
		bnIntervals map[string]int
		bybitMap    map[string]ExchangeFundingPoint
		okxMap      map[string]float64
		wg          sync.WaitGroup
	)
	wg.Add(4)
	go func() {
		defer wg.Done()
		bnPerps, bnQuarterly = getBinancePremiumSnapshot()
	}()
	go func() {
		defer wg.Done()
		bnIntervals = getBinanceFundingIntervalMap()
	}()
	go func() {
		defer wg.Done()
		bybitMap, _ = getBybitTickersSnapshot()
	}()
	go func() {
		defer wg.Done()
		okxMap = getOKXSwapRegistry()
	}()
	wg.Wait()

	var pts []ExchangeFundingPoint
	if fr, ok := bnPerps[norm]; ok {
		ih := 8
		if v, exists := bnIntervals[norm]; exists && v > 0 {
			ih = v
		}
		pts = append(pts, ExchangeFundingPoint{Exchange: "BN", Rate: fr, IntervalHours: ih})
	}
	if pt, ok := bybitMap[norm]; ok {
		pts = append(pts, pt)
	}
	if instID := resolveOKXSwapInstID(norm, okxMap); instID != "" {
		if pt, ok := getOKXSymbolFunding(instID); ok {
			pts = append(pts, pt)
		}
	}

	qb := bnQuarterly[norm]
	if len(pts) < 2 && qb == nil {
		return nil
	}
	return &CrossExchangeFundingData{
		Points:    pts,
		Quarterly: qb,
	}
}

// FormatCrossExchangeFundingPrompt renders cross-exchange funding comparison (>=2 exchanges) and quarterly basis.
func FormatCrossExchangeFundingPrompt(cf *CrossExchangeFundingData) string {
	if cf == nil {
		return ""
	}
	var lines []string
	if len(cf.Points) >= 2 {
		parts := make([]string, len(cf.Points))
		minRate := cf.Points[0].Rate
		maxRate := cf.Points[0].Rate
		sameInterval := true
		baseInterval := cf.Points[0].IntervalHours
		for i, p := range cf.Points {
			if p.Rate < minRate {
				minRate = p.Rate
			}
			if p.Rate > maxRate {
				maxRate = p.Rate
			}
			if p.IntervalHours != baseInterval {
				sameInterval = false
			}
			if p.IntervalHours > 0 && p.IntervalHours != 8 {
				parts[i] = fmt.Sprintf("%s %+.4f%%/%dh", p.Exchange, p.Rate*100.0, p.IntervalHours)
			} else {
				parts[i] = fmt.Sprintf("%s %+.4f%%", p.Exchange, p.Rate*100.0)
			}
		}
		line := fmt.Sprintf("Cross-Exchange Funding (%d/3): %s", len(cf.Points), strings.Join(parts, " | "))
		if sameInterval {
			line += fmt.Sprintf(" (spread %.4f%%)", (maxRate-minRate)*100.0)
		}
		lines = append(lines, line)
	}
	if cf.Quarterly != nil {
		q := cf.Quarterly
		lines = append(lines, fmt.Sprintf("Quarterly Basis (%s, %.0fd): %+.2f%% (%+.1f%% ann)",
			q.Contract, q.DaysToExpiry, q.BasisPct, q.AnnualizedPct))
	}
	return strings.Join(lines, "\n")
}
