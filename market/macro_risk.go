package market

import (
	"bunnytrade/logger"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync"
	"time"
)

const (
	yahooChartBaseURL           = "https://query1.finance.yahoo.com/v8/finance/chart"
	binanceSpotTickerURL        = "https://api.binance.com/api/v3/ticker/24hr?symbol=ETHBTC"
	binanceSpotBTCTickerURL     = "https://api.binance.com/api/v3/ticker/24hr?symbol=BTCUSDT"
	coinGeckoGlobalURL          = "https://api.coingecko.com/api/v3/global"
	traditionalRiskCacheTTL     = 5 * time.Minute
	traditionalRiskErrorBackoff = time.Minute
	traditionalRiskMaxStaleSec  = 2 * 3600 // Reject weekend/holiday quotes even if tradingPeriod claims active
	btcDomCacheTTL              = 15 * time.Minute
)

var traditionalRiskHTTPClient = &http.Client{Timeout: 8 * time.Second}

// TraditionalRiskQuote holds live market metrics for a macro risk proxy (QQQ or DXY).
type TraditionalRiskQuote struct {
	Price    float64
	Change1d float64
	Has1h    bool
	Change1h float64
	Session  string
	IsActive bool
}

// CryptoMacroQuote holds cross-asset crypto rotation gauges (BTC.D & ETH/BTC).
type CryptoMacroQuote struct {
	ETHBTC          float64
	ETHBTCChange24h float64
	HasETHBTC       bool
	BTCDominance    float64
	BTCDChange24h   float64
	HasBTCD         bool
	HasBTCDChange   bool
}

// TraditionalRiskContext holds global traditional market risk and crypto rotation gauges shared across symbols.
type TraditionalRiskContext struct {
	QQQ         *TraditionalRiskQuote
	DXY         *TraditionalRiskQuote
	VIX         *TraditionalRiskQuote
	US10Y       *TraditionalRiskQuote
	CryptoMacro *CryptoMacroQuote
	FetchedAt   time.Time
}

var (
	traditionalRiskMu        sync.Mutex
	traditionalRiskCache     *TraditionalRiskContext
	traditionalRiskCachedAt  time.Time
	traditionalRiskLastErrAt time.Time

	btcDomMu     sync.Mutex
	btcDomCached *btcDomSnapshot
)

type btcDomSnapshot struct {
	Dominance      float64
	TotalMarketCap float64
	TotalChange24h float64
	CachedAt       time.Time
}

type yahooChartResponse struct {
	Chart struct {
		Result []struct {
			Meta struct {
				RegularMarketPrice   float64 `json:"regularMarketPrice"`
				RegularMarketTime    int64   `json:"regularMarketTime"`
				PreviousClose        float64 `json:"previousClose"`
				ChartPreviousClose   float64 `json:"chartPreviousClose"`
				CurrentTradingPeriod struct {
					Pre struct {
						Start int64 `json:"start"`
						End   int64 `json:"end"`
					} `json:"pre"`
					Regular struct {
						Start int64 `json:"start"`
						End   int64 `json:"end"`
					} `json:"regular"`
					Post struct {
						Start int64 `json:"start"`
						End   int64 `json:"end"`
					} `json:"post"`
				} `json:"currentTradingPeriod"`
			} `json:"meta"`
			Timestamp  []int64 `json:"timestamp"`
			Indicators struct {
				Quote []struct {
					Close []*float64 `json:"close"`
				} `json:"quote"`
			} `json:"indicators"`
		} `json:"result"`
	} `json:"chart"`
}

func detectYahooSession(periods struct {
	Pre struct {
		Start int64 `json:"start"`
		End   int64 `json:"end"`
	} `json:"pre"`
	Regular struct {
		Start int64 `json:"start"`
		End   int64 `json:"end"`
	} `json:"regular"`
	Post struct {
		Start int64 `json:"start"`
		End   int64 `json:"end"`
	} `json:"post"`
}, nowUnix int64) (string, bool) {
	if periods.Regular.Start > 0 && nowUnix >= periods.Regular.Start && nowUnix < periods.Regular.End {
		return "US Regular", true
	}
	if periods.Pre.Start > 0 && periods.Pre.End > periods.Pre.Start && nowUnix >= periods.Pre.Start && nowUnix < periods.Pre.End {
		return "US Pre", true
	}
	if periods.Post.Start > 0 && periods.Post.End > periods.Post.Start && nowUnix >= periods.Post.Start && nowUnix < periods.Post.End {
		return "US After", true
	}
	return "", false
}

func parseYahooChartQuote(body []byte, nowUnix int64, want1h bool) (*TraditionalRiskQuote, error) {
	var parsed yahooChartResponse
	if err := json.Unmarshal(body, &parsed); err != nil {
		return nil, fmt.Errorf("yahoo chart decode failed: %w", err)
	}
	if len(parsed.Chart.Result) == 0 {
		return nil, fmt.Errorf("yahoo chart returned empty result")
	}
	res := parsed.Chart.Result[0]
	meta := res.Meta

	session, active := detectYahooSession(meta.CurrentTradingPeriod, nowUnix)
	out := &TraditionalRiskQuote{
		Session:  session,
		IsActive: active,
	}
	if !active {
		return out, nil
	}

	type barPoint struct {
		ts    int64
		close float64
	}
	var validBars []barPoint
	if len(res.Indicators.Quote) > 0 {
		closes := res.Indicators.Quote[0].Close
		n := len(res.Timestamp)
		if len(closes) < n {
			n = len(closes)
		}
		validBars = make([]barPoint, 0, n)
		for i := 0; i < n; i++ {
			if closes[i] != nil && *closes[i] > 0 {
				validBars = append(validBars, barPoint{ts: res.Timestamp[i], close: *closes[i]})
			}
		}
	}

	// Guard against misleading weekend/holiday tradingPeriod windows (e.g. DX-Y.NYB on Sundays)
	latestTs := meta.RegularMarketTime
	if len(validBars) > 0 && validBars[len(validBars)-1].ts > latestTs {
		latestTs = validBars[len(validBars)-1].ts
	}
	if latestTs > 0 && nowUnix-latestTs > traditionalRiskMaxStaleSec {
		out.IsActive = false
		out.Session = ""
		return out, nil
	}

	var price float64
	if session == "US Pre" || session == "US After" {
		if len(validBars) > 0 {
			price = validBars[len(validBars)-1].close
		} else {
			price = meta.RegularMarketPrice
		}
	} else {
		price = meta.RegularMarketPrice
		if price <= 0 && len(validBars) > 0 {
			price = validBars[len(validBars)-1].close
		}
	}
	if price <= 0 {
		return nil, fmt.Errorf("yahoo chart missing valid price")
	}
	out.Price = price

	prevClose := meta.PreviousClose
	if prevClose <= 0 {
		prevClose = meta.ChartPreviousClose
	}
	if prevClose > 0 {
		out.Change1d = ((price - prevClose) / prevClose) * 100
	}

	if want1h && len(validBars) >= 2 {
		latestTs := validBars[len(validBars)-1].ts
		for i := len(validBars) - 2; i >= 0; i-- {
			deltaSec := latestTs - validBars[i].ts
			if deltaSec >= 3600 {
				if deltaSec <= 5400 && validBars[i].close > 0 {
					out.Has1h = true
					out.Change1h = ((price - validBars[i].close) / validBars[i].close) * 100
				}
				break
			}
		}
	}

	return out, nil
}

func fetchYahooQuote(symbol string, nowUnix int64, want1h bool) (*TraditionalRiskQuote, error) {
	url := fmt.Sprintf("%s/%s?interval=15m&range=1d&includePrePost=true", yahooChartBaseURL, symbol)
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "Mozilla/5.0")
	req.Header.Set("Accept", "application/json")

	resp, err := traditionalRiskHTTPClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(io.LimitReader(resp.Body, 2<<20))
	if err != nil {
		return nil, err
	}
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("yahoo HTTP %d", resp.StatusCode)
	}

	return parseYahooChartQuote(body, nowUnix, want1h)
}

func parseYahooIndexQuote(body []byte, nowUnix int64) (*TraditionalRiskQuote, error) {
	var parsed yahooChartResponse
	if err := json.Unmarshal(body, &parsed); err != nil {
		return nil, fmt.Errorf("yahoo index decode failed: %w", err)
	}
	if len(parsed.Chart.Result) == 0 {
		return nil, fmt.Errorf("yahoo index returned empty result")
	}
	res := parsed.Chart.Result[0]
	meta := res.Meta

	session, active := detectYahooSession(meta.CurrentTradingPeriod, nowUnix)
	latestTs := meta.RegularMarketTime
	price := meta.RegularMarketPrice
	if len(res.Indicators.Quote) > 0 {
		closes := res.Indicators.Quote[0].Close
		for i := len(closes) - 1; i >= 0; i-- {
			if closes[i] != nil && *closes[i] > 0 {
				if price <= 0 {
					price = *closes[i]
				}
				if i < len(res.Timestamp) && res.Timestamp[i] > latestTs {
					latestTs = res.Timestamp[i]
				}
				break
			}
		}
	}
	if latestTs > 0 && nowUnix-latestTs > traditionalRiskMaxStaleSec {
		active = false
		session = ""
	}
	if price <= 0 {
		return nil, fmt.Errorf("yahoo index missing valid price")
	}
	out := &TraditionalRiskQuote{
		Price:    price,
		Session:  session,
		IsActive: active,
	}
	prevClose := meta.PreviousClose
	if prevClose <= 0 {
		prevClose = meta.ChartPreviousClose
	}
	if prevClose > 0 {
		out.Change1d = ((price - prevClose) / prevClose) * 100
	}
	return out, nil
}

func fetchYahooIndexQuote(symbol string, nowUnix int64) (*TraditionalRiskQuote, error) {
	url := fmt.Sprintf("%s/%s?interval=15m&range=1d&includePrePost=true", yahooChartBaseURL, symbol)
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "Mozilla/5.0")
	req.Header.Set("Accept", "application/json")

	resp, err := traditionalRiskHTTPClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(io.LimitReader(resp.Body, 2<<20))
	if err != nil {
		return nil, err
	}
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("yahoo HTTP %d", resp.StatusCode)
	}
	return parseYahooIndexQuote(body, nowUnix)
}

func fetchBinanceSpotTicker(url string) (price, change24h float64, ok bool) {
	ctx, cancel := context.WithTimeout(context.Background(), 6*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return 0, 0, false
	}
	resp, err := traditionalRiskHTTPClient.Do(req)
	if err != nil {
		return 0, 0, false
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return 0, 0, false
	}
	var item struct {
		LastPrice          float64 `json:"lastPrice,string"`
		PriceChangePercent float64 `json:"priceChangePercent,string"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 256<<10)).Decode(&item); err != nil {
		return 0, 0, false
	}
	if item.LastPrice <= 0 {
		return 0, 0, false
	}
	return item.LastPrice, item.PriceChangePercent, true
}

func fetchBinanceETHBTC() (price, change24h float64, ok bool) {
	return fetchBinanceSpotTicker(binanceSpotTickerURL)
}

func fetchBinanceBTC() (price, change24h float64, ok bool) {
	return fetchBinanceSpotTicker(binanceSpotBTCTickerURL)
}

func fetchCoinGeckoBTCD() (dom, totalMarketCap, totalChange24h float64, ok bool) {
	btcDomMu.Lock()
	if btcDomCached != nil && btcDomCached.Dominance > 0 && time.Since(btcDomCached.CachedAt) < btcDomCacheTTL {
		v := *btcDomCached
		btcDomMu.Unlock()
		return v.Dominance, v.TotalMarketCap, v.TotalChange24h, true
	}
	btcDomMu.Unlock()

	ctx, cancel := context.WithTimeout(context.Background(), 6*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, coinGeckoGlobalURL, nil)
	if err != nil {
		return 0, 0, 0, false
	}
	req.Header.Set("Accept", "application/json")
	resp, err := traditionalRiskHTTPClient.Do(req)
	if err != nil {
		return 0, 0, 0, false
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return 0, 0, 0, false
	}
	var parsed struct {
		Data struct {
			MarketCapPercentage      map[string]float64 `json:"market_cap_percentage"`
			TotalMarketCap           map[string]float64 `json:"total_market_cap"`
			MarketCapChange24hPctUSD float64            `json:"market_cap_change_percentage_24h_usd"`
		} `json:"data"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 512<<10)).Decode(&parsed); err != nil {
		return 0, 0, 0, false
	}
	dom = parsed.Data.MarketCapPercentage["btc"]
	totalMarketCap = parsed.Data.TotalMarketCap["usd"]
	totalChange24h = parsed.Data.MarketCapChange24hPctUSD
	if dom <= 0 {
		return 0, 0, 0, false
	}
	btcDomMu.Lock()
	btcDomCached = &btcDomSnapshot{
		Dominance:      dom,
		TotalMarketCap: totalMarketCap,
		TotalChange24h: totalChange24h,
		CachedAt:       time.Now(),
	}
	btcDomMu.Unlock()
	return dom, totalMarketCap, totalChange24h, true
}

// computeBTCDominanceChange24h derives BTC dominance 24h change in percentage points
// from current dominance, total crypto market cap, total mcap 24h change and BTC 24h price change.
func computeBTCDominanceChange24h(dom, totalMarketCap, totalChange24hPct, btcChange24hPct float64) (float64, bool) {
	if dom <= 0 || totalMarketCap <= 0 || totalChange24hPct <= -100 || btcChange24hPct <= -100 {
		return 0, false
	}
	totalPrev := totalMarketCap / (1 + totalChange24hPct/100)
	btcMcapNow := totalMarketCap * dom / 100
	btcMcapPrev := btcMcapNow / (1 + btcChange24hPct/100)
	if totalPrev <= 0 || btcMcapPrev <= 0 {
		return 0, false
	}
	domPrev := btcMcapPrev / totalPrev * 100
	return dom - domPrev, true
}

// GetTraditionalRiskContext returns globally cached QQQ, DXY, VIX, US10Y & crypto rotation gauges (5m TTL).
func GetTraditionalRiskContext() *TraditionalRiskContext {
	traditionalRiskMu.Lock()
	if traditionalRiskCache != nil && time.Since(traditionalRiskCachedAt) < traditionalRiskCacheTTL {
		cached := traditionalRiskCache
		traditionalRiskMu.Unlock()
		return cached
	}
	if !traditionalRiskLastErrAt.IsZero() && time.Since(traditionalRiskLastErrAt) < traditionalRiskErrorBackoff {
		traditionalRiskMu.Unlock()
		return nil
	}
	traditionalRiskMu.Unlock()

	now := time.Now()
	nowUnix := now.Unix()

	var (
		qqq             *TraditionalRiskQuote
		dxy             *TraditionalRiskQuote
		vix             *TraditionalRiskQuote
		us10y           *TraditionalRiskQuote
		qqqErr          error
		dxyErr          error
		vixErr          error
		tnxErr          error
		ethPx           float64
		ethChg          float64
		hasEth          bool
		btcDom          float64
		btcDomTotalMcap float64
		btcDomTotalChg  float64
		hasDom          bool
		btcChg          float64
		hasBTC          bool
		wg              sync.WaitGroup
	)
	wg.Add(7)
	go func() {
		defer wg.Done()
		qqq, qqqErr = fetchYahooQuote("QQQ", nowUnix, true)
	}()
	go func() {
		defer wg.Done()
		dxy, dxyErr = fetchYahooQuote("DX-Y.NYB", nowUnix, false)
	}()
	go func() {
		defer wg.Done()
		vix, vixErr = fetchYahooIndexQuote("%5EVIX", nowUnix)
	}()
	go func() {
		defer wg.Done()
		us10y, tnxErr = fetchYahooIndexQuote("%5ETNX", nowUnix)
	}()
	go func() {
		defer wg.Done()
		ethPx, ethChg, hasEth = fetchBinanceETHBTC()
	}()
	go func() {
		defer wg.Done()
		btcDom, btcDomTotalMcap, btcDomTotalChg, hasDom = fetchCoinGeckoBTCD()
	}()
	go func() {
		defer wg.Done()
		_, btcChg, hasBTC = fetchBinanceBTC()
	}()
	wg.Wait()

	if qqqErr != nil && dxyErr != nil && vixErr != nil && tnxErr != nil && !hasEth && !hasDom {
		logger.Infof("⚠️ Traditional macro risk fetch failed (QQQ: %v, DXY: %v)", qqqErr, dxyErr)
		traditionalRiskMu.Lock()
		traditionalRiskLastErrAt = time.Now()
		traditionalRiskMu.Unlock()
		return nil
	}

	var cryptoMacro *CryptoMacroQuote
	if hasEth || hasDom {
		domChange, hasDomChange := 0.0, false
		if hasDom && hasBTC {
			domChange, hasDomChange = computeBTCDominanceChange24h(btcDom, btcDomTotalMcap, btcDomTotalChg, btcChg)
		}
		cryptoMacro = &CryptoMacroQuote{
			ETHBTC:          ethPx,
			ETHBTCChange24h: ethChg,
			HasETHBTC:       hasEth,
			BTCDominance:    btcDom,
			BTCDChange24h:   domChange,
			HasBTCD:         hasDom,
			HasBTCDChange:   hasDomChange,
		}
	}

	res := &TraditionalRiskContext{
		QQQ:         qqq,
		DXY:         dxy,
		VIX:         vix,
		US10Y:       us10y,
		CryptoMacro: cryptoMacro,
		FetchedAt:   now,
	}

	traditionalRiskMu.Lock()
	traditionalRiskCache = res
	traditionalRiskCachedAt = now
	traditionalRiskLastErrAt = time.Time{}
	traditionalRiskMu.Unlock()

	return res
}

// FormatTraditionalRiskContext renders compact Macro Risk (QQQ, DXY, VIX, US10Y) and Crypto Rotation (BTC.D, ETH/BTC) lines.
func FormatTraditionalRiskContext(r *TraditionalRiskContext) string {
	if r == nil {
		return ""
	}
	var parts []string
	if r.QQQ != nil && r.QQQ.IsActive && r.QQQ.Price > 0 {
		if r.QQQ.Has1h {
			parts = append(parts, fmt.Sprintf("QQQ %.2f (1d: %+.2f%%, 1h: %+.2f%%) [%s]",
				r.QQQ.Price, r.QQQ.Change1d, r.QQQ.Change1h, r.QQQ.Session))
		} else {
			parts = append(parts, fmt.Sprintf("QQQ %.2f (1d: %+.2f%%) [%s]",
				r.QQQ.Price, r.QQQ.Change1d, r.QQQ.Session))
		}
	}
	if r.DXY != nil && r.DXY.IsActive && r.DXY.Price > 0 {
		parts = append(parts, fmt.Sprintf("DXY %.2f (1d: %+.2f%%)", r.DXY.Price, r.DXY.Change1d))
	}
	if r.VIX != nil && r.VIX.Price > 0 {
		tag := ""
		if !r.VIX.IsActive {
			tag = " [closed]"
		}
		parts = append(parts, fmt.Sprintf("VIX %.2f (1d: %+.2f%%)%s", r.VIX.Price, r.VIX.Change1d, tag))
	}
	if r.US10Y != nil && r.US10Y.Price > 0 {
		tag := ""
		if !r.US10Y.IsActive {
			tag = " [closed]"
		}
		parts = append(parts, fmt.Sprintf("US10Y %.2f%% (1d: %+.2f%%)%s", r.US10Y.Price, r.US10Y.Change1d, tag))
	}

	var sb strings.Builder
	if len(parts) > 0 {
		sb.WriteString("  - Macro Risk: " + strings.Join(parts, " | ") + "\n")
	}
	if r.CryptoMacro != nil {
		var cparts []string
		if r.CryptoMacro.HasBTCD && r.CryptoMacro.BTCDominance > 0 {
			if r.CryptoMacro.HasBTCDChange {
				cparts = append(cparts, fmt.Sprintf("BTC.D %.2f%% (24h: %+.2fpp)",
					r.CryptoMacro.BTCDominance, r.CryptoMacro.BTCDChange24h))
			} else {
				cparts = append(cparts, fmt.Sprintf("BTC.D %.2f%%", r.CryptoMacro.BTCDominance))
			}
		}
		if r.CryptoMacro.HasETHBTC && r.CryptoMacro.ETHBTC > 0 {
			cparts = append(cparts, fmt.Sprintf("ETH/BTC %.5f (24h: %+.2f%%)",
				r.CryptoMacro.ETHBTC, r.CryptoMacro.ETHBTCChange24h))
		}
		if len(cparts) > 0 {
			sb.WriteString("  - Crypto Rotation: " + strings.Join(cparts, " | ") + "\n")
		}
	}
	return sb.String()
}
