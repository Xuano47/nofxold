package market

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"net/http"
	"bunnytrade/logger"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	// ShortPoolStrategyMetaSqueeze is the pure Meta-LGBM negative-funding squeeze exhaustion selector.
	ShortPoolStrategyMetaSqueeze = "meta_squeeze_short"
	shortPoolStrategyLabel       = "ML逼空衰竭"

	shortPoolWindow          = 12 * time.Hour
	shortPoolScanTimeout     = 35 * time.Second
	shortPoolRefreshCooldown = 30 * time.Second
	shortPoolWorkers         = 8
	shortPoolExchangeTTL     = time.Hour
	shortPoolExtendedPct     = -6.0

	defaultFundingIntervalH = 8
	defaultFundingCap       = 0.0075

	binanceFapiBase = "https://fapi.binance.com"
	binanceSpotBase = "https://api.binance.com"
)

var shortPoolExcludedSymbols = map[string]bool{
	"BTCUSDT":   true,
	"ETHUSDT":   true,
	"USDCUSDT":  true,
	"USDEUSDT":  true,
	"FDUSDUSDT": true,
	"TUSDUSDT":  true,
	"BUSDUSDT":  true,
	"XAUUSDT":   true,
	"XAGUSDT":   true,
	"PAXGUSDT":  true,
}

// ShortPoolCandidate represents a pure-ML Meta-LGBM 4h short-side candidate discovered by the scanner.
type ShortPoolCandidate struct {
	Symbol             string    `json:"symbol"`
	Strategy           string    `json:"strategy"`
	StrategyLabel      string    `json:"strategy_label"`
	MetaScore          float64   `json:"meta_score"`
	TriggeredAt        time.Time `json:"triggered_at"`
	TriggerPrice       float64   `json:"trigger_price"`
	CurrentPrice       float64   `json:"current_price"`
	ChangeSincePct     float64   `json:"change_since_pct"`
	RelBTC24hPct       float64   `json:"rel_btc_24h_pct"`
	RelBTC4hPct        float64   `json:"rel_btc_4h_pct"`
	FundingRatePct     float64   `json:"funding_rate_pct"`
	OIChg4hPct         float64   `json:"oi_chg_4h_pct"`
	OIChg24hPct        float64   `json:"oi_chg_24h_pct"`
	SpotPerpRatio4hPct float64   `json:"spot_perp_ratio_4h_pct"`
	High24hDrawdownPct float64   `json:"high_24h_drawdown_pct"`
	VolCompress        float64   `json:"vol_compress"`
	TakerBuy1hPct      float64   `json:"taker_buy_1h_pct"`
	TakerBuy4hPct      float64   `json:"taker_buy_4h_pct"`
	VolRatio1h         float64   `json:"vol_ratio_1h"`
	QuoteVol24hUSD     float64   `json:"quote_vol_24h_usd"`
	ExtendedDrop       bool      `json:"extended_drop"`
	RankScore          float64   `json:"rank_score"`
	OIDrawdown48hPct   float64   `json:"oi_drawdown_48h_pct,omitempty"`
	FundingIntervalH   int       `json:"funding_interval_h,omitempty"`
}

// ShortPoolSnapshot holds the rolling 12-hour full (unlimited) backend short pool state.
type ShortPoolSnapshot struct {
	UpdatedAt      time.Time            `json:"updated_at"`
	NextUpdateAt   time.Time            `json:"next_update_at"`
	WindowHours    int                  `json:"window_hours"`
	ScannedCount   int                  `json:"scanned_count"`
	ModelVersion   string               `json:"model_version,omitempty"`
	ModelThreshold float64              `json:"model_threshold,omitempty"`
	Candidates     []ShortPoolCandidate `json:"candidates"`
	LastError      string               `json:"last_error,omitempty"`
}

type fundingInfoCfg struct {
	IntervalH int
	Cap       float64
}

var (
	shortPoolMu        sync.RWMutex
	shortPoolScanMu    sync.Mutex
	shortPoolStartOnce sync.Once
	shortPoolEntries   = make(map[string]ShortPoolCandidate)
	shortPoolSnap      = ShortPoolSnapshot{WindowHours: int(shortPoolWindow / time.Hour), Candidates: []ShortPoolCandidate{}}
	shortPoolTestHook  *ShortPoolSnapshot

	shortPoolExchMu        sync.RWMutex
	shortPoolExchSymbols   []string
	shortPoolSpotSymbols   []string
	shortPoolOnboardMs     = make(map[string]int64)
	shortPoolFundCfg       = make(map[string]fundingInfoCfg)
	shortPoolExchUpdatedAt time.Time

	shortPoolHTTP = &http.Client{Timeout: 10 * time.Second}
)

// SetShortPoolSnapshotForTest overrides GetShortPoolSnapshot for deterministic unit tests.
// Pass nil to restore normal behavior.
func SetShortPoolSnapshotForTest(snap *ShortPoolSnapshot) {
	shortPoolMu.Lock()
	defer shortPoolMu.Unlock()
	if snap == nil {
		shortPoolTestHook = nil
		return
	}
	copySnap := *snap
	copySnap.Candidates = append([]ShortPoolCandidate(nil), snap.Candidates...)
	shortPoolTestHook = &copySnap
}

// StartShortPoolScheduler launches an immediate async warmup scan and hourly HH:01:00 UTC scans
// so 4h triggers and live ChangeSincePct / ExtendedDrop flags stay updated.
func StartShortPoolScheduler() {
	shortPoolStartOnce.Do(func() {
		go func() {
			runShortPoolScanWithTimeout()
			for {
				nextRun := nextHourlyScanTime(time.Now().UTC())
				timer := time.NewTimer(time.Until(nextRun))
				<-timer.C
				runShortPoolScanWithTimeout()
			}
		}()
	})
}

func nextHourlyScanTime(now time.Time) time.Time {
	utc := now.UTC()
	candidate := time.Date(utc.Year(), utc.Month(), utc.Day(), utc.Hour(), 1, 0, 0, time.UTC)
	if !candidate.After(utc) {
		candidate = candidate.Add(time.Hour)
	}
	return candidate
}

func runShortPoolScanWithTimeout() ShortPoolSnapshot {
	ctx, cancel := context.WithTimeout(context.Background(), shortPoolScanTimeout)
	defer cancel()
	snap, err := ScanShortPoolOnce(ctx)
	if err != nil {
		logger.Warnf("⚠️ Short Pool ML scan error: %v", err)
	} else {
		logger.Infof("🎯 Short Pool ML (%s) updated: %d candidates in %dh window (%d stage-2 scanned)",
			snap.ModelVersion, len(snap.Candidates), snap.WindowHours, snap.ScannedCount)
	}
	return snap
}

// GetShortPoolSnapshot returns the current rolling short pool snapshot.
// If no scan has occurred yet, it triggers one synchronous warmup scan.
func GetShortPoolSnapshot() ShortPoolSnapshot {
	shortPoolMu.RLock()
	if shortPoolTestHook != nil {
		out := *shortPoolTestHook
		out.Candidates = append([]ShortPoolCandidate(nil), shortPoolTestHook.Candidates...)
		shortPoolMu.RUnlock()
		return out
	}
	hasScanned := !shortPoolSnap.UpdatedAt.IsZero()
	snapCopy := copySnapshotLocked()
	shortPoolMu.RUnlock()

	if hasScanned {
		return snapCopy
	}
	return runShortPoolScanWithTimeout()
}

// RefreshShortPoolNow runs a scan if at least shortPoolRefreshCooldown has elapsed since the last update.
func RefreshShortPoolNow() ShortPoolSnapshot {
	shortPoolMu.RLock()
	if shortPoolTestHook != nil {
		out := *shortPoolTestHook
		out.Candidates = append([]ShortPoolCandidate(nil), shortPoolTestHook.Candidates...)
		shortPoolMu.RUnlock()
		return out
	}
	recent := !shortPoolSnap.UpdatedAt.IsZero() && time.Since(shortPoolSnap.UpdatedAt) < shortPoolRefreshCooldown
	snapCopy := copySnapshotLocked()
	shortPoolMu.RUnlock()

	if recent {
		return snapCopy
	}
	return runShortPoolScanWithTimeout()
}

func copySnapshotLocked() ShortPoolSnapshot {
	out := shortPoolSnap
	out.Candidates = make([]ShortPoolCandidate, len(shortPoolSnap.Candidates))
	copy(out.Candidates, shortPoolSnap.Candidates)
	return out
}

// dropUnclosedBar trims trailing forming candles whose CloseTime > nowMs.
func dropUnclosedBar(klines []Kline, nowMs int64) []Kline {
	if len(klines) == 0 {
		return nil
	}
	end := len(klines)
	for end > 0 && klines[end-1].CloseTime > nowMs {
		end--
	}
	return klines[:end]
}

type metaAuxFeatures struct {
	FundingRate       float64
	FundingChg24h     float64
	PremiumClose      float64
	PremiumRetrace24h float64
	OIChg4h           float64
	OIChg24h          float64
	OIDrawdown48h     float64
	VolToOI           float64
	SpotPerpRatio4h   float64
	CumFunding48h     float64
	FundingRetrace48h float64
	FundingIntervalH  int
	FundingToCap      float64
	DaysSinceListing  float64
	FundingSettledOK  bool
}

func isFundGuardBlocked(fundingRate float64, intervalH int, funnel FunnelRulesConfig) bool {
	return funnel.FundGuardIntervalH > 0 && intervalH == funnel.FundGuardIntervalH && fundingRate <= funnel.FundGuardMaxRate
}

// computeMetaShortFeatures builds the exact 27 causal 4h features matching train_meta_short_model.py.
// Returns passesFunnel=false if closed bars fail the wide causal funnel or FundGuard.
func computeMetaShortFeatures(
	closed []Kline,
	btcRet24h float64,
	btcRet4h float64,
	aux metaAuxFeatures,
	funnel FunnelRulesConfig,
) (feats [MetaFeatureCount]float64, vol24hUSD float64, passesFunnel bool) {
	n := len(closed)
	if n < 7 {
		return feats, 0, false
	}
	last := closed[n-1]
	prev1 := closed[n-2]
	prev6 := closed[n-7]
	if last.Close <= 0 || prev1.Close <= 0 || prev6.Close <= 0 {
		return feats, 0, false
	}

	var qvol12h, tbv12h float64
	for i := n - 6; i < n; i++ {
		vol24hUSD += closed[i].QuoteVolume
		if i >= n-3 {
			qvol12h += closed[i].QuoteVolume
			tbv12h += closed[i].TakerBuyQuoteVolume
		}
	}
	if vol24hUSD <= 0 {
		return feats, 0, false
	}

	ret4h := last.Close/prev1.Close - 1.0
	ret24h := last.Close/prev6.Close - 1.0
	relBTC24h := ret24h - btcRet24h
	relBTC4h := ret4h - btcRet4h

	if !aux.FundingSettledOK {
		return feats, vol24hUSD, false
	}
	if relBTC24h < funnel.MinRelBTC24h || aux.FundingRate > funnel.MaxFundingRate || ret4h > funnel.MaxRet4h {
		return feats, vol24hUSD, false
	}
	if isFundGuardBlocked(aux.FundingRate, aux.FundingIntervalH, funnel) {
		return feats, vol24hUSD, false
	}

	// high_24h_drawdown = close[last] / max(high[n-6..n-1]) - 1
	high24h := closed[n-6].High
	for i := n - 5; i < n; i++ {
		if closed[i].High > high24h {
			high24h = closed[i].High
		}
	}
	high24hDD := math.NaN()
	if high24h > 0 {
		high24hDD = last.Close/high24h - 1.0
	}

	// max_pump_48h: rolling 12 bars (min_periods=6) high / low - 1
	start48 := n - 12
	if start48 < 0 {
		start48 = 0
	}
	maxPump48h := math.NaN()
	if n-start48 >= 6 {
		hi48 := closed[start48].High
		lo48 := closed[start48].Low
		for i := start48 + 1; i < n; i++ {
			if closed[i].High > hi48 {
				hi48 = closed[i].High
			}
			if closed[i].Low < lo48 {
				lo48 = closed[i].Low
			}
		}
		if lo48 > 0 {
			maxPump48h = hi48/lo48 - 1.0
		}
	}

	takerBuy4h := math.NaN()
	if last.QuoteVolume > 0 {
		takerBuy4h = last.TakerBuyQuoteVolume / last.QuoteVolume
	}
	takerBuy12h := math.NaN()
	if qvol12h > 0 {
		takerBuy12h = tbv12h / qvol12h
	}

	// vol_ratio_4h = qvol[last] / mean(qvol[max(0,n-13)..n-2]) (min_periods=6)
	volRatio4h := math.NaN()
	prevEnd := n - 1
	prevStart := prevEnd - 12
	if prevStart < 0 {
		prevStart = 0
	}
	if prevEnd-prevStart >= 6 {
		var sumPrev float64
		for i := prevStart; i < prevEnd; i++ {
			sumPrev += closed[i].QuoteVolume
		}
		meanPrev := sumPrev / float64(prevEnd-prevStart)
		if meanPrev > 0 {
			volRatio4h = last.QuoteVolume / meanPrev
		}
	}

	bodyTop := last.Open
	if last.Close > bodyTop {
		bodyTop = last.Close
	}
	upperWick4h := (last.High - bodyTop) / last.Close

	// vol_compress = mean(tr[n-3..n-1]) / mean(tr[max(0,n-18)..n-1]) (min_periods=6 for denom)
	volCompress := math.NaN()
	start18 := n - 18
	if start18 < 0 {
		start18 = 0
	}
	if n-start18 >= 6 {
		var sumTR3, sumTR18 float64
		for i := start18; i < n; i++ {
			c := closed[i].Close
			if c <= 0 {
				sumTR18 = math.NaN()
				break
			}
			tr := (closed[i].High - closed[i].Low) / c
			sumTR18 += tr
			if i >= n-3 {
				sumTR3 += tr
			}
		}
		if !math.IsNaN(sumTR18) {
			mean3 := sumTR3 / 3.0
			mean18 := sumTR18 / float64(n-start18)
			if mean18 > 0 {
				volCompress = mean3 / mean18
			}
		}
	}

	logVol24h := math.Log1p(math.Max(0.0, vol24hUSD))

	oiPriceDiv24h := math.NaN()
	if !math.IsNaN(aux.OIChg24h) {
		oiPriceDiv24h = aux.OIChg24h - ret24h
	}

	fundingIntervalF := math.NaN()
	is1hFunding := 0.0
	if aux.FundingIntervalH > 0 {
		fundingIntervalF = float64(aux.FundingIntervalH)
		if aux.FundingIntervalH == 1 {
			is1hFunding = 1.0
		}
	}

	feats = [MetaFeatureCount]float64{
		relBTC24h,             // 0: rel_btc_24h
		relBTC4h,              // 1: rel_btc_4h
		ret4h,                 // 2: ret_4h
		high24hDD,             // 3: high_24h_drawdown
		maxPump48h,            // 4: max_pump_48h
		aux.FundingRate,       // 5: funding_rate
		aux.FundingChg24h,     // 6: funding_chg_24h
		aux.PremiumClose,      // 7: premium_close
		aux.OIChg4h,           // 8: oi_chg_4h
		aux.OIChg24h,          // 9: oi_chg_24h
		aux.VolToOI,           // 10: vol_to_oi
		takerBuy4h,            // 11: taker_buy_ratio_4h
		takerBuy12h,           // 12: taker_buy_ratio_12h
		volRatio4h,            // 13: vol_ratio_4h
		aux.SpotPerpRatio4h,   // 14: spot_perp_ratio_4h
		upperWick4h,           // 15: upper_wick_4h
		volCompress,           // 16: vol_compress
		logVol24h,             // 17: log_vol_24h
		aux.OIDrawdown48h,     // 18: oi_drawdown_48h
		oiPriceDiv24h,         // 19: oi_price_div_24h
		aux.CumFunding48h,     // 20: cum_funding_48h
		aux.FundingRetrace48h, // 21: funding_retrace_48h
		fundingIntervalF,      // 22: funding_interval_h
		is1hFunding,           // 23: is_1h_funding
		aux.FundingToCap,      // 24: funding_to_cap
		aux.DaysSinceListing,  // 25: days_since_listing
		aux.PremiumRetrace24h, // 26: premium_retrace_24h
	}
	return feats, vol24hUSD, true
}

func finiteOrZero(v float64) float64 {
	if math.IsNaN(v) || math.IsInf(v, 0) {
		return 0
	}
	return v
}

func sortShortPoolCandidates(list []ShortPoolCandidate) {
	sort.Slice(list, func(i, j int) bool {
		a, b := list[i], list[j]
		if a.ExtendedDrop != b.ExtendedDrop {
			return !a.ExtendedDrop
		}
		if a.MetaScore != b.MetaScore {
			return a.MetaScore > b.MetaScore
		}
		if a.RelBTC24hPct != b.RelBTC24hPct {
			return a.RelBTC24hPct > b.RelBTC24hPct
		}
		if !a.TriggeredAt.Equal(b.TriggeredAt) {
			return a.TriggeredAt.After(b.TriggeredAt)
		}
		return a.Symbol < b.Symbol
	})
}

func mergeShortPoolWindow(
	existing map[string]ShortPoolCandidate,
	incoming []ShortPoolCandidate,
	livePrices map[string]float64,
	now time.Time,
	window time.Duration,
) []ShortPoolCandidate {
	for _, cand := range incoming {
		existing[cand.Symbol] = cand
	}

	result := make([]ShortPoolCandidate, 0, len(existing))
	for sym, item := range existing {
		if now.Sub(item.TriggeredAt) > window {
			delete(existing, sym)
			continue
		}
		if px, ok := livePrices[sym]; ok && px > 0 {
			item.CurrentPrice = px
		}
		if item.TriggerPrice > 0 && item.CurrentPrice > 0 {
			item.ChangeSincePct = (item.CurrentPrice/item.TriggerPrice - 1.0) * 100.0
			item.ExtendedDrop = item.ChangeSincePct <= shortPoolExtendedPct
		}
		existing[sym] = item
		result = append(result, item)
	}

	sortShortPoolCandidates(result)
	return result
}

// ScanShortPoolOnce performs a two-stage low-weight Binance USDT-M perpetual scan on 4h closed bars,
// evaluates every wide-funnel candidate with the 27-feature Meta-LGBM classifier, and updates the 12h pool.
func ScanShortPoolOnce(ctx context.Context) (ShortPoolSnapshot, error) {
	shortPoolScanMu.Lock()
	defer shortPoolScanMu.Unlock()

	now := time.Now().UTC()
	nowMs := now.UnixMilli()

	model, err := GetMetaShortModel()
	if err != nil {
		return recordShortPoolScanError(now, err)
	}

	activeSet, spotSet, onboardMap, fundCfgMap, err := getCachedShortPoolMetadata(ctx)
	if err != nil {
		return recordShortPoolScanError(now, err)
	}

	type tickerItem struct {
		Symbol             string `json:"symbol"`
		LastPrice          string `json:"lastPrice"`
		PriceChangePercent string `json:"priceChangePercent"`
		QuoteVolume        string `json:"quoteVolume"`
	}
	type premItem struct {
		Symbol          string `json:"symbol"`
		LastFundingRate string `json:"lastFundingRate"`
	}

	var tickers []tickerItem
	var premiums []premItem
	var btcKlines []Kline
	var tErr, pErr, bErr error

	var wg sync.WaitGroup
	wg.Add(3)
	go func() {
		defer wg.Done()
		tErr = fetchJSONCtx(ctx, binanceFapiBase+"/fapi/v1/ticker/24hr", &tickers)
	}()
	go func() {
		defer wg.Done()
		pErr = fetchJSONCtx(ctx, binanceFapiBase+"/fapi/v1/premiumIndex", &premiums)
	}()
	go func() {
		defer wg.Done()
		btcKlines, bErr = fetchBinanceKlinesCtx(ctx, binanceFapiBase+"/fapi/v1/klines?symbol=BTCUSDT&interval=4h&limit=12")
	}()
	wg.Wait()

	if tErr != nil {
		return recordShortPoolScanError(now, fmt.Errorf("ticker/24hr: %w", tErr))
	}
	if pErr != nil {
		return recordShortPoolScanError(now, fmt.Errorf("premiumIndex: %w", pErr))
	}
	if bErr != nil {
		return recordShortPoolScanError(now, fmt.Errorf("BTCUSDT 4h klines: %w", bErr))
	}

	btcClosed := dropUnclosedBar(btcKlines, nowMs)
	if len(btcClosed) < 7 {
		return recordShortPoolScanError(now, fmt.Errorf("insufficient closed BTC 4h bars: %d", len(btcClosed)))
	}
	bn := len(btcClosed)
	btcRet4h := btcClosed[bn-1].Close/btcClosed[bn-2].Close - 1.0
	btcRet24h := btcClosed[bn-1].Close/btcClosed[bn-7].Close - 1.0

	fundingMap := make(map[string]float64, len(premiums))
	for _, p := range premiums {
		if f, parseErr := strconv.ParseFloat(p.LastFundingRate, 64); parseErr == nil {
			fundingMap[p.Symbol] = f
		}
	}

	var btcTickerPct float64
	for _, t := range tickers {
		if t.Symbol == "BTCUSDT" {
			btcTickerPct, _ = strconv.ParseFloat(t.PriceChangePercent, 64)
			break
		}
	}

	type prefilterCandidate struct {
		symbol  string
		spotSym string
	}

	livePrices := make(map[string]float64, len(tickers))
	jobs := make([]prefilterCandidate, 0, 64)

	// Stage 1 wide prefilter with generous margin around learned funnel thresholds:
	//   closed-bar rel_btc_24h >= +5% => stage-1 rel24h >= +2.0%
	//   settled funding <= -0.01%    => stage-1 lastFundingRate <= +0.005%
	minStage1RelPct := model.FunnelRules.MinRelBTC24h*100.0 - 3.0
	maxStage1Funding := model.FunnelRules.MaxFundingRate + 0.00015

	for _, t := range tickers {
		px, _ := strconv.ParseFloat(t.LastPrice, 64)
		if px > 0 {
			livePrices[Normalize(t.Symbol)] = px
		}
		if !activeSet[t.Symbol] {
			continue
		}
		pct24h, _ := strconv.ParseFloat(t.PriceChangePercent, 64)
		qvol, _ := strconv.ParseFloat(t.QuoteVolume, 64)
		if qvol <= 0 {
			continue
		}
		rel24h := pct24h - btcTickerPct
		fr := fundingMap[t.Symbol]
		if fr <= maxStage1Funding && rel24h >= minStage1RelPct {
			spotSym := ""
			if spotSet[t.Symbol] {
				spotSym = t.Symbol
			} else if strings.HasPrefix(t.Symbol, "1000") && spotSet[t.Symbol[4:]] {
				spotSym = t.Symbol[4:]
			}
			jobs = append(jobs, prefilterCandidate{symbol: t.Symbol, spotSym: spotSym})
		}
	}

	var incomingMu sync.Mutex
	var incoming []ShortPoolCandidate
	jobCh := make(chan prefilterCandidate, len(jobs))
	for _, j := range jobs {
		jobCh <- j
	}
	close(jobCh)

	var scanWG sync.WaitGroup
	for w := 0; w < shortPoolWorkers; w++ {
		scanWG.Add(1)
		go func() {
			defer scanWG.Done()
			for job := range jobCh {
				if ctx.Err() != nil {
					return
				}

				perpURL := fmt.Sprintf("%s/fapi/v1/klines?symbol=%s&interval=4h&limit=30", binanceFapiBase, job.symbol)
				klines, kErr := fetchBinanceKlinesCtx(ctx, perpURL)
				if kErr != nil {
					continue
				}
				closed := dropUnclosedBar(klines, nowMs)
				if len(closed) < 19 {
					continue
				}

				last := closed[len(closed)-1]
				prev1 := closed[len(closed)-2]
				prev6 := closed[len(closed)-7]
				if last.Close <= 0 || prev1.Close <= 0 || prev6.Close <= 0 {
					continue
				}
				ret4hPre := last.Close/prev1.Close - 1.0
				rel24hPre := (last.Close/prev6.Close - 1.0) - btcRet24h
				if rel24hPre < model.FunnelRules.MinRelBTC24h || ret4hPre > model.FunnelRules.MaxRet4h {
					continue
				}

				fCfg, hasFCfg := fundCfgMap[job.symbol]
				defIvH := defaultFundingIntervalH
				fCap := defaultFundingCap
				if hasFCfg {
					if fCfg.IntervalH > 0 {
						defIvH = fCfg.IntervalH
					}
					if fCfg.Cap > 0 {
						fCap = fCfg.Cap
					}
				}

				fStats, fErr := fetchFundingMetrics4h(ctx, job.symbol, last.OpenTime, defIvH, fCap)
				if fErr != nil || fStats.latestRate > model.FunnelRules.MaxFundingRate {
					continue
				}
				if isFundGuardBlocked(fStats.latestRate, fStats.intervalH, model.FunnelRules) {
					continue
				}

				var vol24hUSD float64
				for i := len(closed) - 6; i < len(closed); i++ {
					vol24hUSD += closed[i].QuoteVolume
				}
				perp4hUSD := last.QuoteVolume

				// Fetch OI, premiumIndexKlines, and optional Spot 4h klines concurrently.
				var (
					oiChg4h       = math.NaN()
					oiChg24h      = math.NaN()
					oiDrawdown48h = math.NaN()
					volToOI       = math.NaN()
					premClose     = math.NaN()
					premRet24h    = math.NaN()
					spotRatio     = 0.0
					auxWG         sync.WaitGroup
				)

				auxWG.Add(2)
				go func() {
					defer auxWG.Done()
					oiChg4h, oiChg24h, volToOI, oiDrawdown48h = fetchOIMetrics4h(ctx, job.symbol, last.OpenTime, vol24hUSD)
				}()
				go func() {
					defer auxWG.Done()
					premClose, premRet24h = fetchPremiumMetrics4h(ctx, job.symbol, last.OpenTime, nowMs)
				}()
				if job.spotSym != "" && perp4hUSD > 0 {
					auxWG.Add(1)
					go func() {
						defer auxWG.Done()
						spotRatio = fetchSpotPerpRatio4h(ctx, job.spotSym, last.OpenTime, perp4hUSD, nowMs)
					}()
				}
				auxWG.Wait()

				daysListed := math.NaN()
				if obMs := onboardMap[job.symbol]; obMs > 0 {
					daysListed = float64(last.OpenTime-obMs) / 86_400_000.0
				}

				aux := metaAuxFeatures{
					FundingRate:       fStats.latestRate,
					FundingChg24h:     fStats.chg24h,
					PremiumClose:      premClose,
					PremiumRetrace24h: premRet24h,
					OIChg4h:           oiChg4h,
					OIChg24h:          oiChg24h,
					OIDrawdown48h:     oiDrawdown48h,
					VolToOI:           volToOI,
					SpotPerpRatio4h:   spotRatio,
					CumFunding48h:     fStats.cum48h,
					FundingRetrace48h: fStats.retrace48h,
					FundingIntervalH:  fStats.intervalH,
					FundingToCap:      fStats.toCap,
					DaysSinceListing:  daysListed,
					FundingSettledOK:  true,
				}
				feats, _, passes := computeMetaShortFeatures(closed, btcRet24h, btcRet4h, aux, model.FunnelRules)
				if !passes {
					continue
				}

				score := model.Predict(feats)
				if score < model.Threshold {
					continue
				}

				triggeredAt := time.UnixMilli(last.CloseTime).UTC()
				curPx := last.Close
				if px, ok := livePrices[Normalize(job.symbol)]; ok && px > 0 {
					curPx = px
				}
				changeSincePct := 0.0
				if last.Close > 0 && curPx > 0 {
					changeSincePct = (curPx/last.Close - 1.0) * 100.0
				}

				cand := ShortPoolCandidate{
					Symbol:             Normalize(job.symbol),
					Strategy:           ShortPoolStrategyMetaSqueeze,
					StrategyLabel:      shortPoolStrategyLabel,
					MetaScore:          score,
					TriggeredAt:        triggeredAt,
					TriggerPrice:       last.Close,
					CurrentPrice:       curPx,
					ChangeSincePct:     changeSincePct,
					RelBTC24hPct:       finiteOrZero(feats[0] * 100.0),
					RelBTC4hPct:        finiteOrZero(feats[1] * 100.0),
					FundingRatePct:     finiteOrZero(feats[5] * 100.0),
					OIChg4hPct:         finiteOrZero(feats[8] * 100.0),
					OIChg24hPct:        finiteOrZero(feats[9] * 100.0),
					SpotPerpRatio4hPct: finiteOrZero(feats[14] * 100.0),
					High24hDrawdownPct: finiteOrZero(feats[3] * 100.0),
					VolCompress:        finiteOrZero(feats[16]),
					TakerBuy1hPct:      finiteOrZero(feats[12] * 100.0), // 12h taker buy stored for backward compat
					TakerBuy4hPct:      finiteOrZero(feats[11] * 100.0),
					VolRatio1h:         finiteOrZero(feats[13]), // 4h vol ratio stored for backward compat
					QuoteVol24hUSD:     vol24hUSD,
					ExtendedDrop:       changeSincePct <= shortPoolExtendedPct,
					RankScore:          score * 100.0,
					OIDrawdown48hPct:   finiteOrZero(feats[18] * 100.0),
					FundingIntervalH:   fStats.intervalH,
				}
				incomingMu.Lock()
				incoming = append(incoming, cand)
				incomingMu.Unlock()
			}
		}()
	}
	scanWG.Wait()

	shortPoolMu.Lock()
	defer shortPoolMu.Unlock()

	merged := mergeShortPoolWindow(shortPoolEntries, incoming, livePrices, now, shortPoolWindow)
	shortPoolSnap = ShortPoolSnapshot{
		UpdatedAt:      now,
		NextUpdateAt:   nextHourlyScanTime(now),
		WindowHours:    int(shortPoolWindow / time.Hour),
		ScannedCount:   len(jobs),
		ModelVersion:   model.ModelVersion,
		ModelThreshold: model.Threshold,
		Candidates:     merged,
	}
	return copySnapshotLocked(), nil
}

func recordShortPoolScanError(now time.Time, err error) (ShortPoolSnapshot, error) {
	shortPoolMu.Lock()
	defer shortPoolMu.Unlock()
	shortPoolSnap.UpdatedAt = now
	shortPoolSnap.NextUpdateAt = nextHourlyScanTime(now)
	shortPoolSnap.LastError = err.Error()
	return copySnapshotLocked(), err
}

func getCachedShortPoolMetadata(ctx context.Context) (
	activeSet map[string]bool,
	spotSet map[string]bool,
	onboardMap map[string]int64,
	fundCfgMap map[string]fundingInfoCfg,
	err error,
) {
	shortPoolExchMu.RLock()
	if len(shortPoolExchSymbols) > 0 && time.Since(shortPoolExchUpdatedAt) < shortPoolExchangeTTL {
		activeSet = make(map[string]bool, len(shortPoolExchSymbols))
		for _, s := range shortPoolExchSymbols {
			activeSet[s] = true
		}
		spotSet = make(map[string]bool, len(shortPoolSpotSymbols))
		for _, s := range shortPoolSpotSymbols {
			spotSet[s] = true
		}
		onboardMap = make(map[string]int64, len(shortPoolOnboardMs))
		for k, v := range shortPoolOnboardMs {
			onboardMap[k] = v
		}
		fundCfgMap = make(map[string]fundingInfoCfg, len(shortPoolFundCfg))
		for k, v := range shortPoolFundCfg {
			fundCfgMap[k] = v
		}
		shortPoolExchMu.RUnlock()
		return activeSet, spotSet, onboardMap, fundCfgMap, nil
	}
	shortPoolExchMu.RUnlock()

	var (
		fapiInfo ExchangeInfo
		spotInfo struct {
			Symbols []struct {
				Symbol     string `json:"symbol"`
				Status     string `json:"status"`
				QuoteAsset string `json:"quoteAsset"`
			} `json:"symbols"`
		}
		fundInfoRows []struct {
			Symbol                 string `json:"symbol"`
			FundingIntervalHours   int    `json:"fundingIntervalHours"`
			AdjustedFundingRateCap string `json:"adjustedFundingRateCap"`
		}
		fErr, sErr, fiErr error
		wg                sync.WaitGroup
	)
	wg.Add(3)
	go func() {
		defer wg.Done()
		fErr = fetchJSONCtx(ctx, binanceFapiBase+"/fapi/v1/exchangeInfo", &fapiInfo)
	}()
	go func() {
		defer wg.Done()
		sErr = fetchJSONCtx(ctx, binanceSpotBase+"/api/v3/exchangeInfo?symbolStatus=TRADING", &spotInfo)
	}()
	go func() {
		defer wg.Done()
		fiErr = fetchJSONCtx(ctx, binanceFapiBase+"/fapi/v1/fundingInfo", &fundInfoRows)
	}()
	wg.Wait()

	if fErr != nil {
		return nil, nil, nil, nil, fErr
	}

	syms := make([]string, 0, len(fapiInfo.Symbols))
	activeSet = make(map[string]bool, len(fapiInfo.Symbols))
	onboardMap = make(map[string]int64, len(fapiInfo.Symbols))
	for _, s := range fapiInfo.Symbols {
		if s.Status == "TRADING" && s.ContractType == "PERPETUAL" && s.QuoteAsset == "USDT" && !shortPoolExcludedSymbols[s.Symbol] {
			syms = append(syms, s.Symbol)
			activeSet[s.Symbol] = true
			if s.OnboardDate > 0 {
				onboardMap[s.Symbol] = s.OnboardDate
			}
		}
	}

	spotSyms := make([]string, 0, len(spotInfo.Symbols))
	spotSet = make(map[string]bool, len(spotInfo.Symbols))
	if sErr == nil {
		for _, s := range spotInfo.Symbols {
			if s.Status == "TRADING" && s.QuoteAsset == "USDT" {
				spotSyms = append(spotSyms, s.Symbol)
				spotSet[s.Symbol] = true
			}
		}
	}

	fundCfgMap = make(map[string]fundingInfoCfg, len(fundInfoRows))
	if fiErr == nil {
		for _, r := range fundInfoRows {
			if r.Symbol == "" {
				continue
			}
			iv := r.FundingIntervalHours
			if iv <= 0 {
				iv = defaultFundingIntervalH
			}
			capVal := defaultFundingCap
			if f, pErr := strconv.ParseFloat(r.AdjustedFundingRateCap, 64); pErr == nil && math.Abs(f) > 0 {
				capVal = math.Abs(f)
			}
			fundCfgMap[r.Symbol] = fundingInfoCfg{IntervalH: iv, Cap: capVal}
		}
	}

	shortPoolExchMu.Lock()
	shortPoolExchSymbols = syms
	shortPoolSpotSymbols = spotSyms
	shortPoolOnboardMs = onboardMap
	shortPoolFundCfg = fundCfgMap
	shortPoolExchUpdatedAt = time.Now()
	shortPoolExchMu.Unlock()
	return activeSet, spotSet, onboardMap, fundCfgMap, nil
}

type fundingMetrics4h struct {
	latestRate float64
	chg24h     float64
	retrace48h float64
	cum48h     float64
	intervalH  int
	toCap      float64
}

func inferFundingIntervalHours(rt []int64, idx int, defaultIntervalH int) int {
	if idx < 1 || idx >= len(rt) {
		return defaultIntervalH
	}
	rawH := float64(rt[idx]-rt[idx-1]) / 3_600_000.0
	valid := [4]int{1, 2, 4, 8}
	bestH := valid[0]
	bestDiff := math.Abs(float64(bestH) - rawH)
	for _, c := range valid[1:] {
		if d := math.Abs(float64(c) - rawH); d < bestDiff {
			bestDiff = d
			bestH = c
		}
	}
	if bestDiff <= 0.3 {
		return bestH
	}
	return defaultIntervalH
}

func fetchFundingMetrics4h(ctx context.Context, symbol string, latestBarOpenMs int64, defaultIntervalH int, capRate float64) (fundingMetrics4h, error) {
	out := fundingMetrics4h{
		chg24h:     math.NaN(),
		retrace48h: math.NaN(),
		cum48h:     math.NaN(),
		intervalH:  defaultIntervalH,
		toCap:      math.NaN(),
	}
	var rows []struct {
		FundingTime int64  `json:"fundingTime"`
		FundingRate string `json:"fundingRate"`
	}
	// limit=60 covers >=60h even for 1h-settled funding coins.
	url := fmt.Sprintf("%s/fapi/v1/fundingRate?symbol=%s&limit=60", binanceFapiBase, symbol)
	if err := fetchJSONCtx(ctx, url, &rows); err != nil {
		return out, err
	}
	if len(rows) == 0 {
		return out, fmt.Errorf("empty fundingRate for %s", symbol)
	}

	const hourMs = int64(3_600_000)
	const bar4Ms = 4 * hourMs

	type fPoint struct {
		rt   int64
		rate float64
	}
	pts := make([]fPoint, 0, len(rows))
	for _, r := range rows {
		val, parseErr := strconv.ParseFloat(r.FundingRate, 64)
		if parseErr != nil || math.IsNaN(val) {
			continue
		}
		snapped := ((r.FundingTime + hourMs/2) / hourMs) * hourMs
		pts = append(pts, fPoint{rt: snapped, rate: val})
	}
	if len(pts) == 0 {
		return out, fmt.Errorf("no valid fundingRate rows for %s", symbol)
	}
	sort.Slice(pts, func(i, j int) bool { return pts[i].rt < pts[j].rt })

	rtSlice := make([]int64, len(pts))
	for i, p := range pts {
		rtSlice[i] = p.rt
	}

	// Evaluate causal funding_rate on each of the 12 4h bars ending at latestBarOpenMs
	// using the 4th sub-hour open timestamp (barOpen + 3h), matching Python build_4h_and_1h_lookup.
	var barRates [12]float64
	var barIdx [12]int
	for k := 0; k < 12; k++ {
		barOpen := latestBarOpenMs - int64(11-k)*bar4Ms
		barCutoff := barOpen + 3*hourMs
		idx := sort.Search(len(rtSlice), func(i int) bool { return rtSlice[i] > barCutoff }) - 1
		barIdx[k] = idx
		if idx >= 0 {
			barRates[k] = pts[idx].rate
		} else {
			barRates[k] = math.NaN()
		}
	}

	if barIdx[11] < 0 {
		return out, fmt.Errorf("no settled funding before cutoff for %s", symbol)
	}
	out.latestRate = barRates[11]
	out.intervalH = inferFundingIntervalHours(rtSlice, barIdx[11], defaultIntervalH)
	if capRate > 0 {
		out.toCap = out.latestRate / capRate
	}
	if !math.IsNaN(barRates[5]) {
		out.chg24h = out.latestRate - barRates[5]
	}

	// funding_retrace_48h: latest - rolling(12, min_periods=6).min()
	minRate := math.Inf(1)
	validCnt := 0
	for k := 0; k < 12; k++ {
		if !math.IsNaN(barRates[k]) {
			validCnt++
			if barRates[k] < minRate {
				minRate = barRates[k]
			}
		}
	}
	if validCnt >= 6 {
		out.retrace48h = out.latestRate - minRate
	}

	// cum_funding_48h: sum of settled funding on 1h bars belonging to the 12 4h bars
	// ([latestBarOpenMs - 44h .. latestBarOpenMs + 3h], where barOpen = rt - 1h).
	winStartBar := latestBarOpenMs - 44*hourMs
	winEndBar := latestBarOpenMs + 3*hourMs
	var sum48h float64
	for _, p := range pts {
		settledBarOpen := p.rt - hourMs
		if settledBarOpen >= winStartBar && settledBarOpen <= winEndBar {
			sum48h += p.rate
		}
	}
	out.cum48h = sum48h
	return out, nil
}

func fetchOIMetrics4h(ctx context.Context, symbol string, latestBarOpenMs int64, vol24hUSD float64) (oiChg4h, oiChg24h, volToOI, oiDrawdown48h float64) {
	oiChg4h, oiChg24h, volToOI, oiDrawdown48h = math.NaN(), math.NaN(), math.NaN(), math.NaN()

	var rows []struct {
		SumOpenInterest      string `json:"sumOpenInterest"`
		SumOpenInterestValue string `json:"sumOpenInterestValue"`
		Timestamp            int64  `json:"timestamp"`
	}
	url := fmt.Sprintf("%s/futures/data/openInterestHist?symbol=%s&period=4h&limit=20", binanceFapiBase, symbol)
	if err := fetchJSONCtx(ctx, url, &rows); err != nil || len(rows) == 0 {
		return
	}

	const hourMs = int64(3_600_000)
	const bar4Ms = 4 * hourMs
	type oiPoint struct {
		coin float64
		usd  float64
	}
	byBar := make(map[int64]oiPoint, len(rows))
	for _, r := range rows {
		coin, err1 := strconv.ParseFloat(r.SumOpenInterest, 64)
		usd, err2 := strconv.ParseFloat(r.SumOpenInterestValue, 64)
		if err1 != nil || coin <= 0 {
			continue
		}
		if err2 != nil {
			usd = 0
		}
		bucket := ((r.Timestamp + 2*hourMs) / bar4Ms) * bar4Ms
		byBar[bucket] = oiPoint{coin: coin, usd: usd}
	}

	// Binance openInterestHist?period=4h records the close boundary (latestBarOpenMs + 4h) once settled.
	targetTs := latestBarOpenMs + bar4Ms
	if _, ok := byBar[targetTs]; !ok {
		if _, okOpen := byBar[latestBarOpenMs]; okOpen {
			targetTs = latestBarOpenMs
		}
	}
	if cur, okCur := byBar[targetTs]; okCur {
		if p4, ok4 := byBar[targetTs-bar4Ms]; ok4 && p4.coin > 0 {
			oiChg4h = cur.coin/p4.coin - 1.0
		}
		if p24, ok24 := byBar[targetTs-6*bar4Ms]; ok24 && p24.coin > 0 {
			oiChg24h = cur.coin/p24.coin - 1.0
		}
		if cur.usd > 0 && vol24hUSD > 0 {
			volToOI = vol24hUSD / cur.usd
		}
		maxCoin := 0.0
		valid48 := 0
		for j := 0; j < 12; j++ {
			if pt, ok := byBar[targetTs-int64(j)*bar4Ms]; ok && pt.coin > 0 {
				valid48++
				if pt.coin > maxCoin {
					maxCoin = pt.coin
				}
			}
		}
		if valid48 >= 6 && maxCoin > 0 {
			oiDrawdown48h = cur.coin/maxCoin - 1.0
		}
		return
	}

	// Fallback if timestamp buckets do not align cleanly.
	n := len(rows)
	curCoin, err1 := strconv.ParseFloat(rows[n-1].SumOpenInterest, 64)
	curUSD, _ := strconv.ParseFloat(rows[n-1].SumOpenInterestValue, 64)
	if err1 != nil || curCoin <= 0 {
		return
	}
	if n >= 2 {
		if prev4, e := strconv.ParseFloat(rows[n-2].SumOpenInterest, 64); e == nil && prev4 > 0 {
			oiChg4h = curCoin/prev4 - 1.0
		}
	}
	if n >= 7 {
		if prev24, e := strconv.ParseFloat(rows[n-7].SumOpenInterest, 64); e == nil && prev24 > 0 {
			oiChg24h = curCoin/prev24 - 1.0
		}
	}
	if curUSD > 0 && vol24hUSD > 0 {
		volToOI = vol24hUSD / curUSD
	}
	if n >= 6 {
		start := n - 12
		if start < 0 {
			start = 0
		}
		maxCoin := 0.0
		for i := start; i < n; i++ {
			if c, e := strconv.ParseFloat(rows[i].SumOpenInterest, 64); e == nil && c > maxCoin {
				maxCoin = c
			}
		}
		if maxCoin > 0 {
			oiDrawdown48h = curCoin/maxCoin - 1.0
		}
	}
	return
}

func fetchPremiumMetrics4h(ctx context.Context, symbol string, latestOpenMs, nowMs int64) (premClose, premRetrace24h float64) {
	premClose, premRetrace24h = math.NaN(), math.NaN()
	url := fmt.Sprintf("%s/fapi/v1/premiumIndexKlines?symbol=%s&interval=4h&limit=10", binanceFapiBase, symbol)
	bars, err := fetchBinanceKlinesCtx(ctx, url)
	if err != nil {
		return
	}
	closed := dropUnclosedBar(bars, nowMs)
	if len(closed) == 0 {
		return
	}

	idx := len(closed) - 1
	for i := len(closed) - 1; i >= 0; i-- {
		if closed[i].OpenTime == latestOpenMs {
			idx = i
			break
		}
	}
	premClose = closed[idx].Close
	start := idx - 5
	if start < 0 {
		start = 0
	}
	if idx-start+1 >= 3 {
		minPrem := closed[start].Close
		for i := start + 1; i <= idx; i++ {
			if closed[i].Close < minPrem {
				minPrem = closed[i].Close
			}
		}
		premRetrace24h = premClose - minPrem
	}
	return
}

func fetchSpotPerpRatio4h(ctx context.Context, spotSymbol string, latestOpenMs int64, perp4hUSD float64, nowMs int64) float64 {
	if spotSymbol == "" || perp4hUSD <= 0 {
		return 0
	}
	url := fmt.Sprintf("%s/api/v3/klines?symbol=%s&interval=4h&limit=4", binanceSpotBase, spotSymbol)
	spotBars, err := fetchBinanceKlinesCtx(ctx, url)
	if err != nil {
		return math.NaN()
	}
	closed := dropUnclosedBar(spotBars, nowMs)
	if len(closed) == 0 {
		return 0
	}
	for i := len(closed) - 1; i >= 0; i-- {
		if closed[i].OpenTime == latestOpenMs {
			return closed[i].QuoteVolume / perp4hUSD
		}
	}
	return 0
}

func fetchBinanceKlinesCtx(ctx context.Context, url string) ([]Kline, error) {
	var raw [][]interface{}
	if err := fetchJSONCtx(ctx, url, &raw); err != nil {
		return nil, err
	}
	klines := make([]Kline, 0, len(raw))
	for _, item := range raw {
		if len(item) < 11 {
			continue
		}
		openTimeF, ok0 := item[0].(float64)
		closeTimeF, ok6 := item[6].(float64)
		if !ok0 || !ok6 {
			continue
		}
		k := Kline{
			OpenTime:            int64(openTimeF),
			Open:                parseKlineFloat(item[1]),
			High:                parseKlineFloat(item[2]),
			Low:                 parseKlineFloat(item[3]),
			Close:               parseKlineFloat(item[4]),
			Volume:              parseKlineFloat(item[5]),
			CloseTime:           int64(closeTimeF),
			QuoteVolume:         parseKlineFloat(item[7]),
			TakerBuyBaseVolume:  parseKlineFloat(item[9]),
			TakerBuyQuoteVolume: parseKlineFloat(item[10]),
		}
		klines = append(klines, k)
	}
	return klines, nil
}

func parseKlineFloat(v interface{}) float64 {
	switch x := v.(type) {
	case string:
		f, _ := strconv.ParseFloat(x, 64)
		return f
	case float64:
		return x
	default:
		return 0
	}
}

func fetchJSONCtx(ctx context.Context, url string, dst interface{}) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return err
	}
	resp, err := shortPoolHTTP.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	if err != nil {
		return err
	}
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(body)))
	}
	return json.Unmarshal(body, dst)
}
