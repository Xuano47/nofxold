package market

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"nofx/logger"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	shortPoolWindow        = 6 * time.Hour
	shortPoolScanTimeout   = 25 * time.Second
	shortPoolRefreshCooldown = 30 * time.Second
	shortPoolWorkers       = 6
	shortPoolExchangeTTL   = time.Hour
	shortPoolExtendedPct   = -6.0

	binanceFapiBase = "https://fapi.binance.com"
)

var shortPoolExcludedSymbols = map[string]bool{
	"BTCUSDT":  true,
	"ETHUSDT":  true,
	"USDCUSDT": true,
	"USDEUSDT": true,
	"FDUSDUSDT": true,
	"TUSDUSDT": true,
	"BUSDUSDT": true,
	"XAUUSDT":  true,
	"XAGUSDT":  true,
	"PAXGUSDT": true,
}

// ShortPoolCandidate represents an empirically validated short-side setup discovered by the hourly scanner.
type ShortPoolCandidate struct {
	Symbol         string    `json:"symbol"`
	Strategy       string    `json:"strategy"`       // "squeeze_exhaustion" | "weak_new_short"
	StrategyLabel  string    `json:"strategy_label"` // "负费率逼空衰竭" | "弱势新空"
	TriggeredAt    time.Time `json:"triggered_at"`   // Closed 1h bar open time (UTC)
	TriggerPrice   float64   `json:"trigger_price"`
	CurrentPrice   float64   `json:"current_price"`
	ChangeSincePct float64   `json:"change_since_pct"` // (CurrentPrice/TriggerPrice - 1) * 100
	RelBTC24hPct   float64   `json:"rel_btc_24h_pct"`
	RelBTC4hPct    float64   `json:"rel_btc_4h_pct"`
	FundingRatePct float64   `json:"funding_rate_pct"` // Settled or latest funding rate in % (e.g. -0.045)
	OIChg4hPct     float64   `json:"oi_chg_4h_pct"`    // Coin-denominated 4h OI change in %
	TakerBuy1hPct  float64   `json:"taker_buy_1h_pct"` // 1h taker buy quote volume share in %
	TakerBuy4hPct  float64   `json:"taker_buy_4h_pct"` // 4h taker buy quote volume share in %
	VolRatio1h     float64   `json:"vol_ratio_1h"`     // Latest closed 1h quote vol / 20h avg
	QuoteVol24hUSD float64   `json:"quote_vol_24h_usd"`
	ExtendedDrop   bool      `json:"extended_drop"` // True when ChangeSincePct <= -6.0% (deprioritized)
	RankScore      float64   `json:"rank_score"`
}

// ShortPoolSnapshot holds the rolling 6-hour full (unlimited) backend short pool state.
type ShortPoolSnapshot struct {
	UpdatedAt    time.Time            `json:"updated_at"`
	NextUpdateAt time.Time            `json:"next_update_at"`
	WindowHours  int                  `json:"window_hours"`
	ScannedCount int                  `json:"scanned_count"`
	Candidates   []ShortPoolCandidate `json:"candidates"`
	LastError    string               `json:"last_error,omitempty"`
}

var (
	shortPoolMu        sync.RWMutex
	shortPoolScanMu    sync.Mutex
	shortPoolEntries   = make(map[string]ShortPoolCandidate)
	shortPoolSnap      = ShortPoolSnapshot{WindowHours: int(shortPoolWindow / time.Hour), Candidates: []ShortPoolCandidate{}}
	shortPoolTestHook  *ShortPoolSnapshot
	shortPoolSchedOnce sync.Once

	shortPoolExchMu        sync.RWMutex
	shortPoolExchSymbols   []string
	shortPoolExchUpdatedAt time.Time

	shortPoolHTTP = &http.Client{Timeout: 12 * time.Second}
)

// SetShortPoolSnapshotForTest overrides GetShortPoolSnapshot for deterministic unit tests.
// Pass nil to restore normal live/cache behavior.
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
	shortPoolSchedOnce.Do(func() {
		go func() {
			runShortPoolScanWithTimeout()
			for {
				next := nextHourlyScanTime(time.Now().UTC())
				timer := time.NewTimer(time.Until(next))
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
		logger.Warnf("⚠️ Short Pool scan error: %v", err)
	} else {
		logger.Infof("🎯 Short Pool updated: %d candidates in 6h window (%d stage-2 scanned)", len(snap.Candidates), snap.ScannedCount)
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

// dropUnclosed1hBar trims a trailing forming 1h candle whose CloseTime > nowMs.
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

// evalSqueezeExhaustion evaluates closed 1h klines for [空-负费率逼空衰竭]:
// rel_btc_24h >= +10%, settled funding_rate <= -0.03%, ret_1h <= -1.5%, taker_buy_1h <= 46%.
func evalSqueezeExhaustion(symbol string, closed []Kline, btcRet24h, btcRet4h, settledFunding, quoteVol24h float64) (bool, ShortPoolCandidate) {
	n := len(closed)
	if n < 25 {
		return false, ShortPoolCandidate{}
	}
	cur := closed[n-1]
	prev1 := closed[n-2]
	prev4 := closed[n-5]
	prev24 := closed[n-25]
	if cur.Close <= 0 || prev1.Close <= 0 || prev4.Close <= 0 || prev24.Close <= 0 || cur.QuoteVolume <= 0 {
		return false, ShortPoolCandidate{}
	}

	ret1h := cur.Close/prev1.Close - 1.0
	ret4h := cur.Close/prev4.Close - 1.0
	ret24h := cur.Close/prev24.Close - 1.0
	relBTC24h := ret24h - btcRet24h
	relBTC4h := ret4h - btcRet4h
	takerBuy1h := cur.TakerBuyQuoteVolume / cur.QuoteVolume

	if relBTC24h < 0.10 || settledFunding > -0.0003 || ret1h > -0.015 || takerBuy1h > 0.46 {
		return false, ShortPoolCandidate{}
	}

	return true, ShortPoolCandidate{
		Symbol:         Normalize(symbol),
		Strategy:       "squeeze_exhaustion",
		StrategyLabel:  "负费率逼空衰竭",
		TriggeredAt:    time.UnixMilli(cur.OpenTime).UTC(),
		TriggerPrice:   cur.Close,
		CurrentPrice:   cur.Close,
		ChangeSincePct: 0,
		RelBTC24hPct:   relBTC24h * 100.0,
		RelBTC4hPct:    relBTC4h * 100.0,
		FundingRatePct: settledFunding * 100.0,
		TakerBuy1hPct:  takerBuy1h * 100.0,
		QuoteVol24hUSD: quoteVol24h,
		RankScore:      relBTC24h * 100.0,
	}
}

// evalWeakNewShort evaluates closed 1h klines and 4h OI change for [空-弱势新空]:
// rel_btc_4h <= -3%, ret_1h <= -1%, vol_ratio_1h >= 2.0x, taker_buy_4h <= 45%, oi_chg_4h >= +4%.
func evalWeakNewShort(symbol string, closed []Kline, btcRet24h, btcRet4h, oiChg4h, fundingRate, quoteVol24h float64) (bool, ShortPoolCandidate) {
	n := len(closed)
	if n < 25 {
		return false, ShortPoolCandidate{}
	}
	cur := closed[n-1]
	prev1 := closed[n-2]
	prev4 := closed[n-5]
	prev24 := closed[n-25]
	if cur.Close <= 0 || prev1.Close <= 0 || prev4.Close <= 0 || prev24.Close <= 0 || cur.QuoteVolume <= 0 {
		return false, ShortPoolCandidate{}
	}

	ret1h := cur.Close/prev1.Close - 1.0
	ret4h := cur.Close/prev4.Close - 1.0
	ret24h := cur.Close/prev24.Close - 1.0
	relBTC4h := ret4h - btcRet4h
	relBTC24h := ret24h - btcRet24h
	if relBTC4h > -0.03 || ret1h > -0.01 {
		return false, ShortPoolCandidate{}
	}

	var sumPrev20 float64
	for i := n - 21; i < n-1; i++ {
		sumPrev20 += closed[i].QuoteVolume
	}
	avg20 := sumPrev20 / 20.0
	if avg20 <= 0 {
		return false, ShortPoolCandidate{}
	}
	volRatio1h := cur.QuoteVolume / avg20
	if volRatio1h < 2.0 {
		return false, ShortPoolCandidate{}
	}

	var sum4hQuote, sum4hTaker float64
	for i := n - 4; i < n; i++ {
		sum4hQuote += closed[i].QuoteVolume
		sum4hTaker += closed[i].TakerBuyQuoteVolume
	}
	if sum4hQuote <= 0 {
		return false, ShortPoolCandidate{}
	}
	takerBuy4h := sum4hTaker / sum4hQuote
	if takerBuy4h > 0.45 || oiChg4h < 0.04 {
		return false, ShortPoolCandidate{}
	}

	takerBuy1h := cur.TakerBuyQuoteVolume / cur.QuoteVolume
	return true, ShortPoolCandidate{
		Symbol:         Normalize(symbol),
		Strategy:       "weak_new_short",
		StrategyLabel:  "弱势新空",
		TriggeredAt:    time.UnixMilli(cur.OpenTime).UTC(),
		TriggerPrice:   cur.Close,
		CurrentPrice:   cur.Close,
		ChangeSincePct: 0,
		RelBTC24hPct:   relBTC24h * 100.0,
		RelBTC4hPct:    relBTC4h * 100.0,
		FundingRatePct: fundingRate * 100.0,
		OIChg4hPct:     oiChg4h * 100.0,
		TakerBuy1hPct:  takerBuy1h * 100.0,
		TakerBuy4hPct:  takerBuy4h * 100.0,
		VolRatio1h:     volRatio1h,
		QuoteVol24hUSD: quoteVol24h,
		RankScore:      oiChg4h * 100.0,
	}
}

func sortShortPoolCandidates(list []ShortPoolCandidate) {
	sort.Slice(list, func(i, j int) bool {
		a, b := list[i], list[j]
		if a.ExtendedDrop != b.ExtendedDrop {
			return !a.ExtendedDrop
		}
		if a.Strategy != b.Strategy {
			return a.Strategy == "squeeze_exhaustion"
		}
		if a.RankScore != b.RankScore {
			return a.RankScore > b.RankScore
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
		prev, ok := existing[cand.Symbol]
		if ok && prev.TriggeredAt.Equal(cand.TriggeredAt) && prev.Strategy == "squeeze_exhaustion" && cand.Strategy != "squeeze_exhaustion" {
			continue
		}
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

// ScanShortPoolOnce performs a two-stage low-weight Binance USDT-M perpetual scan and updates the 6h pool.
func ScanShortPoolOnce(ctx context.Context) (ShortPoolSnapshot, error) {
	shortPoolScanMu.Lock()
	defer shortPoolScanMu.Unlock()

	now := time.Now().UTC()
	nowMs := now.UnixMilli()

	activeSet, err := getCachedShortPoolActiveSymbols(ctx)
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
		btcKlines, bErr = getKlinesFromBinance("BTCUSDT", "1h", 30)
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
		if f, err := strconv.ParseFloat(p.LastFundingRate, 64); err == nil {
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
		symbol      string
		rel24hPct   float64
		quoteVol    float64
		funding     float64
		wantSqueeze bool
		wantWeak    bool
	}

	livePrices := make(map[string]float64, len(tickers))
	weakList := make([]prefilterCandidate, 0, len(tickers))
	suspects := make(map[string]*prefilterCandidate)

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

		if fr <= -0.00025 && rel24h >= 6.0 {
			suspects[t.Symbol] = &prefilterCandidate{
				symbol:      t.Symbol,
				rel24hPct:   rel24h,
				quoteVol:    qvol,
				funding:     fr,
				wantSqueeze: true,
			}
		}
		if rel24h <= -1.5 {
			weakList = append(weakList, prefilterCandidate{
				symbol:    t.Symbol,
				rel24hPct: rel24h,
				quoteVol:  qvol,
				funding:   fr,
				wantWeak:  true,
			})
		}
	}

	// Keep the 50 weakest performers relative to BTC to cap stage-2 REST calls.
	sort.Slice(weakList, func(i, j int) bool { return weakList[i].rel24hPct < weakList[j].rel24hPct })
	if len(weakList) > 50 {
		weakList = weakList[:50]
	}
	for _, w := range weakList {
		if existing, ok := suspects[w.symbol]; ok {
			existing.wantWeak = true
		} else {
			wc := w
			suspects[w.symbol] = &wc
		}
	}

	jobs := make([]prefilterCandidate, 0, len(suspects))
	for _, s := range suspects {
		jobs = append(jobs, *s)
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
				klines, err := getKlinesFromBinance(job.symbol, "1h", 30)
				if err != nil {
					continue
				}
				closed := dropUnclosed1hBar(klines, nowMs)
				if len(closed) < 25 {
					continue
				}

				if job.wantSqueeze {
					// Pre-check kline criteria before spending an extra fundingRate request.
					if okPre, _ := evalSqueezeExhaustion(job.symbol, closed, btcRet24h, btcRet4h, -0.001, job.quoteVol); okPre {
						if settledFR, err := fetchLatestSettledFunding(ctx, job.symbol); err == nil {
							if ok, cand := evalSqueezeExhaustion(job.symbol, closed, btcRet24h, btcRet4h, settledFR, job.quoteVol); ok {
								incomingMu.Lock()
								incoming = append(incoming, cand)
								incomingMu.Unlock()
								continue
							}
						}
					}
				}

				if job.wantWeak {
					// Pre-check price/vol/taker before spending an extra openInterestHist request.
					if okPre, _ := evalWeakNewShort(job.symbol, closed, btcRet24h, btcRet4h, 0.10, job.funding, job.quoteVol); okPre {
						if oiChg4h, err := fetchCoinOIChg4h(ctx, job.symbol, closed[len(closed)-1].OpenTime); err == nil {
							if ok, cand := evalWeakNewShort(job.symbol, closed, btcRet24h, btcRet4h, oiChg4h, job.funding, job.quoteVol); ok {
								incomingMu.Lock()
								incoming = append(incoming, cand)
								incomingMu.Unlock()
							}
						}
					}
				}
			}
		}()
	}
	scanWG.Wait()

	shortPoolMu.Lock()
	merged := mergeShortPoolWindow(shortPoolEntries, incoming, livePrices, now, shortPoolWindow)
	shortPoolSnap = ShortPoolSnapshot{
		UpdatedAt:    now,
		NextUpdateAt: nextHourlyScanTime(now),
		WindowHours:  int(shortPoolWindow / time.Hour),
		ScannedCount: len(jobs),
		Candidates:   merged,
	}
	out := copySnapshotLocked()
	shortPoolMu.Unlock()
	return out, nil
}

func recordShortPoolScanError(now time.Time, err error) (ShortPoolSnapshot, error) {
	shortPoolMu.Lock()
	shortPoolSnap.LastError = err.Error()
	if shortPoolSnap.NextUpdateAt.IsZero() || !shortPoolSnap.NextUpdateAt.After(now) {
		shortPoolSnap.NextUpdateAt = nextHourlyScanTime(now)
	}
	out := copySnapshotLocked()
	shortPoolMu.Unlock()
	return out, err
}

func getCachedShortPoolActiveSymbols(ctx context.Context) (map[string]bool, error) {
	shortPoolExchMu.RLock()
	if len(shortPoolExchSymbols) > 0 && time.Since(shortPoolExchUpdatedAt) < shortPoolExchangeTTL {
		out := make(map[string]bool, len(shortPoolExchSymbols))
		for _, s := range shortPoolExchSymbols {
			out[s] = true
		}
		shortPoolExchMu.RUnlock()
		return out, nil
	}
	shortPoolExchMu.RUnlock()

	var info ExchangeInfo
	if err := fetchJSONCtx(ctx, binanceFapiBase+"/fapi/v1/exchangeInfo", &info); err != nil {
		return nil, err
	}

	syms := make([]string, 0, len(info.Symbols))
	out := make(map[string]bool, len(info.Symbols))
	for _, s := range info.Symbols {
		if s.Status == "TRADING" && s.ContractType == "PERPETUAL" && s.QuoteAsset == "USDT" && !shortPoolExcludedSymbols[s.Symbol] {
			syms = append(syms, s.Symbol)
			out[s.Symbol] = true
		}
	}

	shortPoolExchMu.Lock()
	shortPoolExchSymbols = syms
	shortPoolExchUpdatedAt = time.Now()
	shortPoolExchMu.Unlock()
	return out, nil
}

func fetchLatestSettledFunding(ctx context.Context, symbol string) (float64, error) {
	var rows []struct {
		FundingTime int64  `json:"fundingTime"`
		FundingRate string `json:"fundingRate"`
	}
	url := fmt.Sprintf("%s/fapi/v1/fundingRate?symbol=%s&limit=2", binanceFapiBase, symbol)
	if err := fetchJSONCtx(ctx, url, &rows); err != nil {
		return 0, err
	}
	if len(rows) == 0 {
		return 0, fmt.Errorf("empty fundingRate for %s", symbol)
	}
	return strconv.ParseFloat(rows[len(rows)-1].FundingRate, 64)
}

func fetchCoinOIChg4h(ctx context.Context, symbol string, latestBarOpenMs int64) (float64, error) {
	var rows []struct {
		SumOpenInterest string `json:"sumOpenInterest"`
		Timestamp       int64  `json:"timestamp"`
	}
	url := fmt.Sprintf("%s/futures/data/openInterestHist?symbol=%s&period=1h&limit=8", binanceFapiBase, symbol)
	if err := fetchJSONCtx(ctx, url, &rows); err != nil {
		return 0, err
	}
	if len(rows) < 5 {
		return 0, fmt.Errorf("insufficient OI rows for %s: %d", symbol, len(rows))
	}

	const hourMs = int64(3_600_000)
	byHour := make(map[int64]float64, len(rows))
	for _, r := range rows {
		val, err := strconv.ParseFloat(r.SumOpenInterest, 64)
		if err != nil || val <= 0 {
			continue
		}
		h := (r.Timestamp / hourMs) * hourMs
		byHour[h] = val
	}

	// Prefer the exact bar open hour; Binance openInterestHist may label the latest closed hour as openTime or openTime+1h.
	targetHour := latestBarOpenMs
	if _, ok := byHour[targetHour]; !ok {
		if _, okNext := byHour[latestBarOpenMs+hourMs]; okNext {
			targetHour = latestBarOpenMs + hourMs
		}
	}
	curOI, okCur := byHour[targetHour]
	prevOI, okPrev := byHour[targetHour-4*hourMs]
	if okCur && okPrev && prevOI > 0 {
		return curOI/prevOI - 1.0, nil
	}

	// Fallback: compare latest settled bucket vs 4 hours earlier if exact hour bucket differs slightly.
	latest := rows[len(rows)-1]
	curVal, err1 := strconv.ParseFloat(latest.SumOpenInterest, 64)
	prevVal, err2 := strconv.ParseFloat(rows[len(rows)-5].SumOpenInterest, 64)
	if err1 != nil || err2 != nil || prevVal <= 0 {
		return 0, fmt.Errorf("invalid OI values for %s", symbol)
	}
	return curVal/prevVal - 1.0, nil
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
