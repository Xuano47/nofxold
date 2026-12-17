package market

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"net/http"
	"nofx/logger"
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

	shortPoolWindow          = 6 * time.Hour
	shortPoolScanTimeout     = 35 * time.Second
	shortPoolRefreshCooldown = 30 * time.Second
	shortPoolWorkers         = 8
	shortPoolExchangeTTL     = time.Hour
	shortPoolExtendedPct     = -6.0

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

// ShortPoolCandidate represents a pure-ML Meta-LGBM short-side candidate discovered by the hourly scanner.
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
}

// ShortPoolSnapshot holds the rolling 6-hour full (unlimited) backend short pool state.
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

// StartShortPoolScheduler launches an immediate async warmup scan and hourly HH:01:00 UTC scans.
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
		logger.Infof("🎯 Short Pool ML (%s) updated: %d candidates in 6h window (%d stage-2 scanned)",
			snap.ModelVersion, len(snap.Candidates), snap.ScannedCount)
	}
	return snap
}

// GetShortPoolSnapshot returns the current rolling 6h short pool snapshot.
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

// dropUnclosed1hBar trims trailing forming 1h candles whose CloseTime > nowMs.
func dropUnclosed1hBar(klines []Kline, nowMs int64) []Kline {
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
	FundingRate      float64
	FundingChg24h    float64
	PremiumClose     float64
	OIChg4h          float64
	OIChg24h         float64
	VolToOI          float64
	SpotPerpRatio4h  float64
	FundingSettledOK bool
}

// computeMetaShortFeatures builds the exact 18 causal features matching train_meta_short_model.py.
// Returns passesFunnel=false if closed bars fail the wide causal funnel:
//
//	vol_24h_usd > 0, rel_btc_24h >= funnel.MinRelBTC24h, funding_rate <= funnel.MaxFundingRate, ret_1h <= funnel.MaxRet1h.
func computeMetaShortFeatures(
	closed []Kline,
	btcRet24h float64,
	btcRet4h float64,
	aux metaAuxFeatures,
	funnel FunnelRulesConfig,
) (feats [MetaFeatureCount]float64, vol24hUSD float64, passesFunnel bool) {
	n := len(closed)
	if n < 25 {
		return feats, 0, false
	}
	last := closed[n-1]
	prev1 := closed[n-2]
	prev4 := closed[n-5]
	prev24 := closed[n-25]
	if last.Close <= 0 || prev1.Close <= 0 || prev4.Close <= 0 || prev24.Close <= 0 {
		return feats, 0, false
	}

	var qvol4h, tbv4h float64
	for i := n - 24; i < n; i++ {
		vol24hUSD += closed[i].QuoteVolume
		if i >= n-4 {
			qvol4h += closed[i].QuoteVolume
			tbv4h += closed[i].TakerBuyQuoteVolume
		}
	}
	if vol24hUSD <= 0 {
		return feats, 0, false
	}

	ret1h := last.Close/prev1.Close - 1.0
	ret4h := last.Close/prev4.Close - 1.0
	ret24h := last.Close/prev24.Close - 1.0
	relBTC24h := ret24h - btcRet24h
	relBTC4h := ret4h - btcRet4h

	if !aux.FundingSettledOK {
		return feats, vol24hUSD, false
	}
	if relBTC24h < funnel.MinRelBTC24h || aux.FundingRate > funnel.MaxFundingRate || ret1h > funnel.MaxRet1h {
		return feats, vol24hUSD, false
	}

	// high_24h_drawdown = close[last] / max(high[n-24..n]) - 1
	high24h := closed[n-24].High
	for i := n - 23; i < n; i++ {
		if closed[i].High > high24h {
			high24h = closed[i].High
		}
	}
	high24hDD := math.NaN()
	if high24h > 0 {
		high24hDD = last.Close/high24h - 1.0
	}

	// max_pump_48h: rolling 48h (min_periods=24) high / low - 1
	start48 := n - 48
	if start48 < 0 {
		start48 = 0
	}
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
	maxPump48h := math.NaN()
	if lo48 > 0 {
		maxPump48h = hi48/lo48 - 1.0
	}

	takerBuy1h := math.NaN()
	if last.QuoteVolume > 0 {
		takerBuy1h = last.TakerBuyQuoteVolume / last.QuoteVolume
	}
	takerBuy4h := math.NaN()
	if qvol4h > 0 {
		takerBuy4h = tbv4h / qvol4h
	}

	// vol_ratio_1h = qvol[last] / mean(qvol[max(0,n-21)..n-1]) (min_periods=12)
	volRatio1h := math.NaN()
	prevEnd := n - 1
	prevStart := prevEnd - 20
	if prevStart < 0 {
		prevStart = 0
	}
	if prevEnd-prevStart >= 12 {
		var sumPrev float64
		for i := prevStart; i < prevEnd; i++ {
			sumPrev += closed[i].QuoteVolume
		}
		meanPrev := sumPrev / float64(prevEnd-prevStart)
		if meanPrev > 0 {
			volRatio1h = last.QuoteVolume / meanPrev
		}
	}

	bodyTop := last.Open
	if last.Close > bodyTop {
		bodyTop = last.Close
	}
	upperWick1h := (last.High - bodyTop) / last.Close

	// vol_compress = mean(tr[n-12..n]) / mean(tr[max(0,n-72)..n]) (min_periods=48 for denom)
	volCompress := math.NaN()
	if n >= 48 {
		start72 := n - 72
		if start72 < 0 {
			start72 = 0
		}
		var sumTR12, sumTR72 float64
		for i := start72; i < n; i++ {
			c := closed[i].Close
			if c <= 0 {
				sumTR72 = math.NaN()
				break
			}
			tr := (closed[i].High - closed[i].Low) / c
			sumTR72 += tr
			if i >= n-12 {
				sumTR12 += tr
			}
		}
		if !math.IsNaN(sumTR72) {
			mean12 := sumTR12 / 12.0
			mean72 := sumTR72 / float64(n-start72)
			if mean72 > 0 {
				volCompress = mean12 / mean72
			}
		}
	}

	logVol24h := math.Log1p(math.Max(0.0, vol24hUSD))

	feats = [MetaFeatureCount]float64{
		relBTC24h,          // 0: rel_btc_24h
		relBTC4h,           // 1: rel_btc_4h
		ret1h,              // 2: ret_1h
		high24hDD,          // 3: high_24h_drawdown
		maxPump48h,         // 4: max_pump_48h
		aux.FundingRate,    // 5: funding_rate
		aux.FundingChg24h,  // 6: funding_chg_24h
		aux.PremiumClose,   // 7: premium_close
		aux.OIChg4h,        // 8: oi_chg_4h
		aux.OIChg24h,       // 9: oi_chg_24h
		aux.VolToOI,        // 10: vol_to_oi
		takerBuy1h,         // 11: taker_buy_ratio_1h
		takerBuy4h,         // 12: taker_buy_ratio_4h
		volRatio1h,         // 13: vol_ratio_1h
		aux.SpotPerpRatio4h, // 14: spot_perp_ratio_4h
		upperWick1h,        // 15: upper_wick_1h
		volCompress,        // 16: vol_compress
		logVol24h,          // 17: log_vol_24h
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

// ScanShortPoolOnce performs a two-stage low-weight Binance USDT-M perpetual scan,
// evaluates every wide-funnel candidate with the Meta-LGBM classifier, and updates the 6h pool.
func ScanShortPoolOnce(ctx context.Context) (ShortPoolSnapshot, error) {
	shortPoolScanMu.Lock()
	defer shortPoolScanMu.Unlock()

	now := time.Now().UTC()
	nowMs := now.UnixMilli()

	model, err := GetMetaShortModel()
	if err != nil {
		return recordShortPoolScanError(now, err)
	}

	activeSet, spotSet, err := getCachedShortPoolActiveSymbols(ctx)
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
		btcKlines, bErr = fetchBinanceKlinesCtx(ctx, binanceFapiBase+"/fapi/v1/klines?symbol=BTCUSDT&interval=1h&limit=30")
	}()
	wg.Wait()

	if tErr != nil {
		return recordShortPoolScanError(now, fmt.Errorf("ticker/24hr: %w", tErr))
	}
	if pErr != nil {
		return recordShortPoolScanError(now, fmt.Errorf("premiumIndex: %w", pErr))
	}
	if bErr != nil {
		return recordShortPoolScanError(now, fmt.Errorf("BTCUSDT klines: %w", bErr))
	}

	btcClosed := dropUnclosed1hBar(btcKlines, nowMs)
	if len(btcClosed) < 25 {
		return recordShortPoolScanError(now, fmt.Errorf("insufficient closed BTC 1h bars: %d", len(btcClosed)))
	}
	bn := len(btcClosed)
	btcRet4h := btcClosed[bn-1].Close/btcClosed[bn-5].Close - 1.0
	btcRet24h := btcClosed[bn-1].Close/btcClosed[bn-25].Close - 1.0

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

				perpURL := fmt.Sprintf("%s/fapi/v1/klines?symbol=%s&interval=1h&limit=80", binanceFapiBase, job.symbol)
				klines, kErr := fetchBinanceKlinesCtx(ctx, perpURL)
				if kErr != nil {
					continue
				}
				closed := dropUnclosed1hBar(klines, nowMs)
				if len(closed) < 49 {
					continue
				}

				last := closed[len(closed)-1]
				prev1 := closed[len(closed)-2]
				prev24 := closed[len(closed)-25]
				if last.Close <= 0 || prev1.Close <= 0 || prev24.Close <= 0 {
					continue
				}
				ret1hPre := last.Close/prev1.Close - 1.0
				rel24hPre := (last.Close/prev24.Close - 1.0) - btcRet24h
				if rel24hPre < model.FunnelRules.MinRelBTC24h || ret1hPre > model.FunnelRules.MaxRet1h {
					continue
				}

				fundLatest, fundChg24h, fErr := fetchSettledFundingHistory(ctx, job.symbol, last.OpenTime, last.CloseTime)
				if fErr != nil || fundLatest > model.FunnelRules.MaxFundingRate {
					continue
				}

				var vol24hUSD, perp4hUSD float64
				for i := len(closed) - 24; i < len(closed); i++ {
					vol24hUSD += closed[i].QuoteVolume
					if i >= len(closed)-4 {
						perp4hUSD += closed[i].QuoteVolume
					}
				}

				// Fetch OI, premiumIndexKlines, and optional Spot 4h klines concurrently.
				var (
					oiChg4h   = math.NaN()
					oiChg24h  = math.NaN()
					volToOI   = math.NaN()
					premClose = math.NaN()
					spotRatio = 0.0
					auxWG     sync.WaitGroup
				)

				auxWG.Add(2)
				go func() {
					defer auxWG.Done()
					oiChg4h, oiChg24h, volToOI = fetchOIMetrics(ctx, job.symbol, last.OpenTime, vol24hUSD)
				}()
				go func() {
					defer auxWG.Done()
					premClose = fetchPremiumClose(ctx, job.symbol, last.OpenTime, nowMs)
				}()
				if job.spotSym != "" && perp4hUSD > 0 {
					auxWG.Add(1)
					go func() {
						defer auxWG.Done()
						spotRatio = fetchSpotPerpRatio4h(ctx, job.spotSym, closed[len(closed)-4:], perp4hUSD, nowMs)
					}()
				}
				auxWG.Wait()

				aux := metaAuxFeatures{
					FundingRate:      fundLatest,
					FundingChg24h:    fundChg24h,
					PremiumClose:     premClose,
					OIChg4h:          oiChg4h,
					OIChg24h:         oiChg24h,
					VolToOI:          volToOI,
					SpotPerpRatio4h:  spotRatio,
					FundingSettledOK: true,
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
					TakerBuy1hPct:      finiteOrZero(feats[11] * 100.0),
					TakerBuy4hPct:      finiteOrZero(feats[12] * 100.0),
					VolRatio1h:         finiteOrZero(feats[13]),
					QuoteVol24hUSD:     vol24hUSD,
					ExtendedDrop:       changeSincePct <= shortPoolExtendedPct,
					RankScore:          score * 100.0,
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

func getCachedShortPoolActiveSymbols(ctx context.Context) (activeSet map[string]bool, spotSet map[string]bool, err error) {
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
		shortPoolExchMu.RUnlock()
		return activeSet, spotSet, nil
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
		fErr, sErr error
		wg         sync.WaitGroup
	)
	wg.Add(2)
	go func() {
		defer wg.Done()
		fErr = fetchJSONCtx(ctx, binanceFapiBase+"/fapi/v1/exchangeInfo", &fapiInfo)
	}()
	go func() {
		defer wg.Done()
		sErr = fetchJSONCtx(ctx, binanceSpotBase+"/api/v3/exchangeInfo?symbolStatus=TRADING", &spotInfo)
	}()
	wg.Wait()

	if fErr != nil {
		return nil, nil, fErr
	}

	syms := make([]string, 0, len(fapiInfo.Symbols))
	activeSet = make(map[string]bool, len(fapiInfo.Symbols))
	for _, s := range fapiInfo.Symbols {
		if s.Status == "TRADING" && s.ContractType == "PERPETUAL" && s.QuoteAsset == "USDT" && !shortPoolExcludedSymbols[s.Symbol] {
			syms = append(syms, s.Symbol)
			activeSet[s.Symbol] = true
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

	shortPoolExchMu.Lock()
	shortPoolExchSymbols = syms
	shortPoolSpotSymbols = spotSyms
	shortPoolExchUpdatedAt = time.Now()
	shortPoolExchMu.Unlock()
	return activeSet, spotSet, nil
}

func fetchSettledFundingHistory(ctx context.Context, symbol string, latestOpenMs, latestCloseMs int64) (latest float64, chg24h float64, err error) {
	var rows []struct {
		FundingTime int64  `json:"fundingTime"`
		FundingRate string `json:"fundingRate"`
	}
	// limit=40 covers >24h even for coins on 1h funding intervals.
	url := fmt.Sprintf("%s/fapi/v1/fundingRate?symbol=%s&limit=40", binanceFapiBase, symbol)
	if err := fetchJSONCtx(ctx, url, &rows); err != nil {
		return 0, math.NaN(), err
	}
	if len(rows) == 0 {
		return 0, math.NaN(), fmt.Errorf("empty fundingRate for %s", symbol)
	}

	const dayMs = int64(24 * 3_600_000)
	// Keep 60s slack on boundary timestamps for settlement jitter.
	cutoffLatest := latestCloseMs + 60_000
	cutoff24h := latestOpenMs - dayMs + 60_000

	foundLatest := false
	found24h := false
	var val24h float64
	for _, r := range rows {
		val, parseErr := strconv.ParseFloat(r.FundingRate, 64)
		if parseErr != nil {
			continue
		}
		if r.FundingTime <= cutoffLatest {
			latest = val
			foundLatest = true
		}
		if r.FundingTime <= cutoff24h {
			val24h = val
			found24h = true
		}
	}
	if !foundLatest {
		latest, err = strconv.ParseFloat(rows[len(rows)-1].FundingRate, 64)
		if err != nil {
			return 0, math.NaN(), err
		}
	}
	if !found24h {
		return latest, math.NaN(), nil
	}
	return latest, latest - val24h, nil
}

func fetchOIMetrics(ctx context.Context, symbol string, latestBarOpenMs int64, vol24hUSD float64) (oiChg4h, oiChg24h, volToOI float64) {
	oiChg4h, oiChg24h, volToOI = math.NaN(), math.NaN(), math.NaN()

	var rows []struct {
		SumOpenInterest      string `json:"sumOpenInterest"`
		SumOpenInterestValue string `json:"sumOpenInterestValue"`
		Timestamp            int64  `json:"timestamp"`
	}
	url := fmt.Sprintf("%s/futures/data/openInterestHist?symbol=%s&period=1h&limit=28", binanceFapiBase, symbol)
	if err := fetchJSONCtx(ctx, url, &rows); err != nil || len(rows) == 0 {
		return
	}

	const hourMs = int64(3_600_000)
	type oiPoint struct {
		coin float64
		usd  float64
	}
	byHour := make(map[int64]oiPoint, len(rows))
	for _, r := range rows {
		coin, err1 := strconv.ParseFloat(r.SumOpenInterest, 64)
		usd, err2 := strconv.ParseFloat(r.SumOpenInterestValue, 64)
		if err1 != nil || coin <= 0 {
			continue
		}
		if err2 != nil {
			usd = 0
		}
		h := (r.Timestamp / hourMs) * hourMs
		byHour[h] = oiPoint{coin: coin, usd: usd}
	}

	targetHour := latestBarOpenMs
	if _, ok := byHour[targetHour]; !ok {
		if _, okNext := byHour[latestBarOpenMs+hourMs]; okNext {
			targetHour = latestBarOpenMs + hourMs
		}
	}
	cur, okCur := byHour[targetHour]
	if okCur {
		if p4, ok4 := byHour[targetHour-4*hourMs]; ok4 && p4.coin > 0 {
			oiChg4h = cur.coin/p4.coin - 1.0
		}
		if p24, ok24 := byHour[targetHour-24*hourMs]; ok24 && p24.coin > 0 {
			oiChg24h = cur.coin/p24.coin - 1.0
		}
		if cur.usd > 0 && vol24hUSD > 0 {
			volToOI = vol24hUSD / cur.usd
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
	if n >= 5 {
		if prev4, e := strconv.ParseFloat(rows[n-5].SumOpenInterest, 64); e == nil && prev4 > 0 {
			oiChg4h = curCoin/prev4 - 1.0
		}
	}
	if n >= 25 {
		if prev24, e := strconv.ParseFloat(rows[n-25].SumOpenInterest, 64); e == nil && prev24 > 0 {
			oiChg24h = curCoin/prev24 - 1.0
		}
	}
	if curUSD > 0 && vol24hUSD > 0 {
		volToOI = vol24hUSD / curUSD
	}
	return
}

func fetchPremiumClose(ctx context.Context, symbol string, latestOpenMs, nowMs int64) float64 {
	url := fmt.Sprintf("%s/fapi/v1/premiumIndexKlines?symbol=%s&interval=1h&limit=4", binanceFapiBase, symbol)
	bars, err := fetchBinanceKlinesCtx(ctx, url)
	if err != nil {
		return math.NaN()
	}
	closed := dropUnclosed1hBar(bars, nowMs)
	if len(closed) == 0 {
		return math.NaN()
	}
	for i := len(closed) - 1; i >= 0; i-- {
		if closed[i].OpenTime == latestOpenMs {
			return closed[i].Close
		}
	}
	return closed[len(closed)-1].Close
}

func fetchSpotPerpRatio4h(ctx context.Context, spotSymbol string, last4Perp []Kline, perp4hUSD float64, nowMs int64) float64 {
	if len(last4Perp) < 4 || perp4hUSD <= 0 {
		return 0
	}
	url := fmt.Sprintf("%s/api/v3/klines?symbol=%s&interval=1h&limit=8", binanceSpotBase, spotSymbol)
	spotBars, err := fetchBinanceKlinesCtx(ctx, url)
	if err != nil {
		return math.NaN()
	}
	closed := dropUnclosed1hBar(spotBars, nowMs)
	if len(closed) == 0 {
		return 0
	}
	spotByOpen := make(map[int64]float64, len(closed))
	for _, b := range closed {
		spotByOpen[b.OpenTime] = b.QuoteVolume
	}
	var spot4h float64
	for _, pb := range last4Perp {
		spot4h += spotByOpen[pb.OpenTime]
	}
	return spot4h / perp4hUSD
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
