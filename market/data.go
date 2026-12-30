package market

import (
	"bunnytrade/logger"
	"bunnytrade/provider/coinank/coinank_api"
	"bunnytrade/provider/coinank/coinank_enum"
	"bunnytrade/provider/hyperliquid"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"strconv"
	"strings"
	"sync"
	"time"
)

// FundingRateCache is the funding rate cache structure
// Binance Funding Rate only updates every 8 hours, using 1-hour cache can significantly reduce API calls
type FundingRateCache struct {
	Rate      float64
	Stats     *FundingStats
	UpdatedAt time.Time
}

// oiCacheEntry caches derived OI statistics
type oiCacheEntry struct {
	Data      *OIData
	UpdatedAt time.Time
}

const (
	// OI history is fetched in 15-minute buckets. Request a few extra so the
	// 24h window still holds 96 complete buckets after the in-progress one is
	// dropped, and so the 24h change always has a point to compare against.
	oiBucketMinutes = 15
	oiWindowBuckets = 24 * (60 / oiBucketMinutes) // 96 buckets = 24 hours
	oiBucketLimit   = oiWindowBuckets + 4
	// OI moves every cycle, a short cache only dedupes repeat lookups
	oiCacheTTL = 5 * time.Minute

	// Funding settles every 8 hours, so 90 settlements cover 30 days
	fundingHistoryLimit  = 90
	fundingSamples7d     = 21 // 7 days x 3 settlements
	fundingMinSamples7d  = 15 // below this the percentile is not meaningful
	fundingMinSamples30d = 60
)

var (
	fundingRateMap sync.Map // map[string]*FundingRateCache
	frCacheTTL     = 1 * time.Hour
	oiCacheMap     sync.Map // map[string]*oiCacheEntry
)

// Note: Kline data now uses free/open API (coinank_api.Kline) which doesn't require authentication

// getKlinesFromCoinAnk fetches kline data from CoinAnk API (replacement for WSMonitorCli)
func getKlinesFromCoinAnk(symbol, interval, exchange string, limit int) ([]Kline, error) {
	// Map interval string to coinank enum
	var coinankInterval coinank_enum.Interval
	switch interval {
	case "1m":
		coinankInterval = coinank_enum.Minute1
	case "3m":
		coinankInterval = coinank_enum.Minute3
	case "5m":
		coinankInterval = coinank_enum.Minute5
	case "15m":
		coinankInterval = coinank_enum.Minute15
	case "30m":
		coinankInterval = coinank_enum.Minute30
	case "1h":
		coinankInterval = coinank_enum.Hour1
	case "2h":
		coinankInterval = coinank_enum.Hour2
	case "4h":
		coinankInterval = coinank_enum.Hour4
	case "6h":
		coinankInterval = coinank_enum.Hour6
	case "8h":
		coinankInterval = coinank_enum.Hour8
	case "12h":
		coinankInterval = coinank_enum.Hour12
	case "1d":
		coinankInterval = coinank_enum.Day1
	case "3d":
		coinankInterval = coinank_enum.Day3
	case "1w":
		coinankInterval = coinank_enum.Week1
	default:
		return nil, fmt.Errorf("unsupported interval: %s", interval)
	}

	// Map exchange string to coinank enum
	var coinankExchange coinank_enum.Exchange
	switch strings.ToLower(exchange) {
	case "binance":
		coinankExchange = coinank_enum.Binance
	case "bybit":
		coinankExchange = coinank_enum.Bybit
	case "okx":
		coinankExchange = coinank_enum.Okex
	case "bitget":
		coinankExchange = coinank_enum.Bitget
	case "gate":
		coinankExchange = coinank_enum.Gate
	case "hyperliquid":
		coinankExchange = coinank_enum.Hyperliquid
	case "aster":
		coinankExchange = coinank_enum.Aster
	default:
		// Default to Binance for unknown exchanges
		coinankExchange = coinank_enum.Binance
	}

	// Call CoinAnk free/open API (no authentication required)
	ctx := context.Background()
	ts := time.Now().UnixMilli()
	// Use "To" side to search backward from current time (get historical klines)
	coinankKlines, err := coinank_api.Kline(ctx, symbol, coinankExchange, ts, coinank_enum.To, limit, coinankInterval)
	if err != nil {
		// If exchange-specific data fails, fallback to Binance
		if coinankExchange != coinank_enum.Binance {
			logger.Warnf("⚠️ CoinAnk %s data failed, falling back to Binance: %v", exchange, err)
			coinankKlines, err = coinank_api.Kline(ctx, symbol, coinank_enum.Binance, ts, coinank_enum.To, limit, coinankInterval)
			if err != nil {
				return nil, fmt.Errorf("CoinAnk API error (fallback): %w", err)
			}
		} else {
			return nil, fmt.Errorf("CoinAnk API error: %w", err)
		}
	}

	// Convert coinank kline format to market.Kline format
	klines := make([]Kline, len(coinankKlines))
	for i, ck := range coinankKlines {
		klines[i] = Kline{
			OpenTime:  ck.StartTime,
			Open:      ck.Open,
			High:      ck.High,
			Low:       ck.Low,
			Close:     ck.Close,
			Volume:    ck.Volume,
			CloseTime: ck.EndTime,
		}
	}

	return klines, nil
}

// getKlinesFromHyperliquid fetches kline data from Hyperliquid API for xyz dex assets
func getKlinesFromHyperliquid(symbol, interval string, limit int) ([]Kline, error) {
	// Remove xyz: prefix if present for the API call
	baseCoin := strings.TrimPrefix(symbol, "xyz:")

	// Map interval to Hyperliquid format
	hlInterval := hyperliquid.MapTimeframe(interval)

	// Create Hyperliquid client
	client := hyperliquid.NewClient()

	// Fetch candles
	ctx := context.Background()
	candles, err := client.GetCandles(ctx, baseCoin, hlInterval, limit)
	if err != nil {
		return nil, fmt.Errorf("Hyperliquid API error: %w", err)
	}

	// Convert to market.Kline format
	klines := make([]Kline, len(candles))
	for i, c := range candles {
		open, _ := strconv.ParseFloat(c.Open, 64)
		high, _ := strconv.ParseFloat(c.High, 64)
		low, _ := strconv.ParseFloat(c.Low, 64)
		closePrice, _ := strconv.ParseFloat(c.Close, 64)
		volume, _ := strconv.ParseFloat(c.Volume, 64)

		klines[i] = Kline{
			OpenTime:  c.OpenTime,
			Open:      open,
			High:      high,
			Low:       low,
			Close:     closePrice,
			Volume:    volume,
			CloseTime: c.CloseTime,
		}
	}

	return klines, nil
}

// Get retrieves market data for the specified token (uses Binance data by default)
func Get(symbol string) (*Data, error) {
	return GetWithExchange(symbol, "binance")
}

// GetWithExchange retrieves market data for the specified token
// (direct Binance preferred, CoinAnk fallback for non-Binance symbols)
func GetWithExchange(symbol, exchange string) (*Data, error) {
	var klines3m, klines4h []Kline
	var err error
	// Normalize symbol
	symbol = Normalize(symbol)

	// Check if this is an xyz dex asset (use Hyperliquid API)
	isXyzAsset := IsXyzDexAsset(symbol)

	// For hyperliquid exchange, also use Hyperliquid API
	useHyperliquidAPI := isXyzAsset || strings.ToLower(exchange) == "hyperliquid"

	// Get 3-minute K-line data (or 5-minute for xyz assets as 3m may not be available)
	if useHyperliquidAPI {
		// Use Hyperliquid API for xyz dex assets (use 5m since 3m may not be available)
		klines3m, err = getKlinesFromHyperliquid(symbol, "5m", 100)
		if err != nil {
			return nil, fmt.Errorf("Failed to get 5-minute K-line from Hyperliquid: %v", err)
		}
	} else {
		// Prefer direct Binance data, fall back to CoinAnk for non-Binance symbols
		klines3m, err = getKlinesWithFallback(symbol, "3m", exchange, 100)
		if err != nil {
			return nil, fmt.Errorf("Failed to get 3-minute K-line (%s): %v", exchange, err)
		}
	}

	// Data staleness detection: Prevent DOGEUSDT-style price freeze issues
	if isStaleData(klines3m, symbol) {
		logger.Infof("⚠️  WARNING: %s detected stale data (consecutive price freeze), skipping symbol", symbol)
		return nil, fmt.Errorf("%s data is stale, possible cache failure", symbol)
	}

	// Get 4-hour K-line data
	if useHyperliquidAPI {
		klines4h, err = getKlinesFromHyperliquid(symbol, "4h", 100)
		if err != nil {
			return nil, fmt.Errorf("Failed to get 4-hour K-line from Hyperliquid: %v", err)
		}
	} else {
		klines4h, err = getKlinesWithFallback(symbol, "4h", exchange, 100)
		if err != nil {
			return nil, fmt.Errorf("Failed to get 4-hour K-line (%s): %v", exchange, err)
		}
	}

	// Check if data is empty
	if len(klines3m) == 0 {
		return nil, fmt.Errorf("3-minute K-line data is empty")
	}
	if len(klines4h) == 0 {
		return nil, fmt.Errorf("4-hour K-line data is empty")
	}

	// Calculate current indicators (based on 3-minute latest data)
	currentPrice := klines3m[len(klines3m)-1].Close
	currentEMA20 := calculateEMA(klines3m, 20)
	currentMACD := calculateMACD(klines3m)
	currentRSI7 := calculateRSI(klines3m, 7)

	// Calculate price change percentage
	// 1-hour price change = price from 20 3-minute K-lines ago
	priceChange1h := 0.0
	if len(klines3m) >= 21 { // Need at least 21 K-lines (current + 20 previous)
		price1hAgo := klines3m[len(klines3m)-21].Close
		if price1hAgo > 0 {
			priceChange1h = ((currentPrice - price1hAgo) / price1hAgo) * 100
		}
	}

	// 4-hour price change = price from 1 4-hour K-line ago
	priceChange4h := 0.0
	if len(klines4h) >= 2 {
		price4hAgo := klines4h[len(klines4h)-2].Close
		if price4hAgo > 0 {
			priceChange4h = ((currentPrice - price4hAgo) / price4hAgo) * 100
		}
	}
	priceChange24h := priceChangeOverDuration(klines4h, currentPrice, 24*time.Hour)

	// Get OI data
	oiData, err := getOpenInterestDataWithExchange(symbol, exchange)
	if err != nil {
		// OI failure doesn't affect overall result, use default values
		oiData = &OIData{}
	}

	// Get Funding Rate
	fundingRate, fundingStats, _ := getFundingRateWithExchange(symbol, exchange)

	// Calculate intraday series data
	intradayData := calculateIntradaySeries(klines3m)

	// Calculate longer-term data
	longerTermData := calculateLongerTermData(klines4h)

	// Daily context (closed 30d range + closed EMA20/EMA50, no 1D ATR)
	dailyContext := getDailyContextWithExchange(symbol, exchange, isXyzAsset, nil)

	return &Data{
		Symbol:            symbol,
		CurrentPrice:      currentPrice,
		PriceChange1h:     priceChange1h,
		PriceChange4h:     priceChange4h,
		PriceChange24h:    priceChange24h,
		CurrentEMA20:      currentEMA20,
		CurrentMACD:       currentMACD,
		CurrentRSI7:       currentRSI7,
		OpenInterest:      oiData,
		FundingRate:       fundingRate,
		Funding:           fundingStats,
		DailyContext:      dailyContext,
		IntradaySeries:    intradayData,
		LongerTermContext: longerTermData,
	}, nil
}

// GetWithTimeframes retrieves market data for specified multiple timeframes
// timeframes: list of timeframes, e.g. ["5m", "15m", "1h", "4h"]
// primaryTimeframe: primary timeframe (used for calculating current indicators), defaults to timeframes[0]
// count: number of K-lines for each timeframe
func normalizeMarketExchange(exchange string) string {
	ex := strings.ToLower(strings.TrimSpace(exchange))
	if ex == "" || ex == "virtual" {
		return "binance"
	}
	return ex
}

func marketCacheKey(exchange, symbol string) string {
	return normalizeMarketExchange(exchange) + ":" + Normalize(symbol)
}

func GetWithTimeframes(symbol string, timeframes []string, primaryTimeframe string, count int) (*Data, error) {
	return getWithTimeframes(symbol, "binance", timeframes, primaryTimeframe, func(string) int { return count })
}

// GetWithTimeframeCounts is like GetWithTimeframes but resolves the K-line
// count per timeframe via counts, falling back to defaultCount when a
// timeframe has no override.
func GetWithTimeframeCounts(symbol string, timeframes []string, primaryTimeframe string, counts map[string]int, defaultCount int) (*Data, error) {
	return GetWithTimeframeCountsForExchange(symbol, "binance", timeframes, primaryTimeframe, counts, defaultCount)
}

// GetWithTimeframeCountsForExchange routes K-lines, OI, Funding Rate, and Order Flow
// according to the target exchange.
func GetWithTimeframeCountsForExchange(symbol, exchange string, timeframes []string, primaryTimeframe string, counts map[string]int, defaultCount int) (*Data, error) {
	return getWithTimeframes(symbol, exchange, timeframes, primaryTimeframe, func(tf string) int {
		if n, ok := counts[tf]; ok && n > 0 {
			return n
		}
		return defaultCount
	})
}

func getWithTimeframes(symbol, exchange string, timeframes []string, primaryTimeframe string, countFor func(string) int) (*Data, error) {
	rawSymbol := symbol
	symbol = Normalize(symbol)
	exchange = normalizeMarketExchange(exchange)

	if len(timeframes) == 0 {
		return nil, fmt.Errorf("at least one timeframe is required")
	}

	// If primary timeframe is not specified, use the first one
	if primaryTimeframe == "" {
		primaryTimeframe = timeframes[0]
	}

	// Ensure primary timeframe is in the list
	hasPrimary := false
	for _, tf := range timeframes {
		if tf == primaryTimeframe {
			hasPrimary = true
			break
		}
	}
	if !hasPrimary {
		timeframes = append([]string{primaryTimeframe}, timeframes...)
	}

	// Store data for all timeframes
	timeframeData := make(map[string]*TimeframeSeriesData)
	var primaryKlines []Kline
	var klines1h []Kline
	var klines4h []Kline
	var klines15m []Kline
	var klines5m []Kline
	var klines1d []Kline

	// Check if this is an xyz dex asset (use Hyperliquid API)
	isXyzAsset := IsXyzDexAsset(symbol)

	// Get K-line data for each timeframe
	for _, tf := range timeframes {
		var klines []Kline
		var err error

		if isXyzAsset {
			// Use Hyperliquid API for xyz dex assets
			klines, err = getKlinesFromHyperliquid(symbol, tf, 200)
			if err != nil {
				logger.Infof("⚠️ Failed to get %s %s K-line from Hyperliquid: %v", symbol, tf, err)
				continue
			}
		} else {
			// Route through exchange-native K-line provider with CoinAnk fallback
			klines, err = getKlinesWithFallback(symbol, tf, exchange, 200)
			if err != nil {
				logger.Infof("⚠️ Failed to get %s %s K-line (%s): %v", symbol, tf, exchange, err)
				continue
			}
		}

		if len(klines) == 0 {
			logger.Infof("⚠️ %s %s K-line data is empty", symbol, tf)
			continue
		}

		// Save primary timeframe K-lines for calculating base indicators
		if tf == primaryTimeframe {
			primaryKlines = klines
		}
		if tf == "1h" {
			klines1h = klines
		}
		if tf == "4h" {
			klines4h = klines
		}
		if tf == "15m" {
			klines15m = klines
		}
		if tf == "5m" {
			klines5m = klines
		}
		if tf == "1d" {
			klines1d = klines
		}

		// Calculate series data for this timeframe (use count from config)
		seriesData := calculateTimeframeSeries(klines, tf, countFor(tf))
		timeframeData[tf] = seriesData
	}

	// If primary timeframe data is empty, return error
	if len(primaryKlines) == 0 {
		return nil, fmt.Errorf("Primary timeframe %s K-line data is empty", primaryTimeframe)
	}

	// Data staleness detection
	if isStaleData(primaryKlines, symbol) {
		logger.Infof("⚠️  WARNING: %s detected stale data (consecutive price freeze), skipping symbol", symbol)
		return nil, fmt.Errorf("%s data is stale, possible cache failure", symbol)
	}

	// Calculate current indicators (based on primary timeframe latest data)
	currentPrice := primaryKlines[len(primaryKlines)-1].Close
	currentEMA20 := calculateEMA(primaryKlines, 20)
	currentMACD := calculateMACD(primaryKlines)
	currentRSI7 := calculateRSI(primaryKlines, 7)

	// Calculate price changes
	priceChange1h := calculatePriceChangeByBars(primaryKlines, primaryTimeframe, 60)  // 1 hour
	priceChange4h := calculatePriceChangeByBars(primaryKlines, primaryTimeframe, 240) // 4 hours
	priceChange24h := 0.0
	for _, series := range [][]Kline{klines1h, klines4h, klines15m, primaryKlines, klines1d} {
		if len(series) == 0 {
			continue
		}
		if change, ok := priceChangeOverDurationOK(series, currentPrice, 24*time.Hour); ok {
			priceChange24h = change
			break
		}
	}

	// Get OI, Funding Rate, DailyContext+VP/RV, Cross-Exchange Funding, and SpotPerp concurrently (bounded per symbol).
	var (
		oiData               *OIData
		fundingRate          float64
		fundingStats         *FundingStats
		crossExchangeFunding *CrossExchangeFundingData
		dailyContext         *DailyContextData
		spotPerp             *SpotPerpData
		auxWG                sync.WaitGroup
	)
	auxWG.Add(4)
	go func() {
		defer auxWG.Done()
		var err error
		oiData, err = getOpenInterestDataWithExchange(symbol, exchange)
		if err != nil {
			oiData = &OIData{}
		}
	}()
	go func() {
		defer auxWG.Done()
		fundingRate, fundingStats, _ = getFundingRateWithExchange(symbol, exchange)
	}()
	go func() {
		defer auxWG.Done()
		crossExchangeFunding = GetCrossExchangeFunding(symbol, isXyzAsset)
	}()
	go func() {
		defer auxWG.Done()
		dailyContext = getDailyContextWith1h(symbol, exchange, isXyzAsset, klines1d, klines1h)
	}()
	if !isXyzAsset && len(klines1h) > 0 {
		auxWG.Add(1)
		go func() {
			defer auxWG.Done()
			spotPerp = FetchSpotPerpDivergence(rawSymbol, currentPrice, klines1h)
		}()
	}
	auxWG.Wait()

	liqFlow := GetLiqFlowSnapshot(symbol, isXyzAsset)

	// Calculate Order Flow (fall back to Binance 1h/15m/5m taker volume for non-Binance exchanges)
	var orderFlow *OrderFlowData
	if len(klines1h) > 0 || len(klines15m) > 0 || len(klines5m) > 0 {
		orderFlow = CalculateOrderFlowWith5m(klines1h, klines15m, klines5m)
	}
	need5mOrderFlow := len(klines5m) > 0
	if (orderFlow == nil || (need5mOrderFlow && !orderFlow.HasClosed5m && !orderFlow.HasForming5m)) && exchange != "binance" && !isXyzAsset {
		orderFlow = fetchBinanceOrderFlow(symbol, need5mOrderFlow)
	}

	return &Data{
		Symbol:               symbol,
		CurrentPrice:         currentPrice,
		PriceChange1h:        priceChange1h,
		PriceChange4h:        priceChange4h,
		PriceChange24h:       priceChange24h,
		CurrentEMA20:         currentEMA20,
		CurrentMACD:          currentMACD,
		CurrentRSI7:          currentRSI7,
		OpenInterest:         oiData,
		FundingRate:          fundingRate,
		Funding:              fundingStats,
		CrossExchangeFunding: crossExchangeFunding,
		OrderFlow:            orderFlow,
		SpotPerp:             spotPerp,
		LiqFlow:              liqFlow,
		DailyContext:         dailyContext,
		TimeframeData:        timeframeData,
	}, nil
}

// calculateTimeframeSeries calculates series data for a single timeframe.
// GetATR14 returns the 14-period ATR for symbol on the given timeframe, using
// the same kline routing as the market snapshot builder. Used by the automatic
// breakeven guard to compute an ATR-based trigger distance.
func GetATR14(symbol, timeframe, exchange string) (float64, error) {
	var klines []Kline
	var err error
	if IsXyzDexAsset(symbol) {
		klines, err = getKlinesFromHyperliquid(symbol, timeframe, 200)
	} else {
		klines, err = getKlinesWithFallback(symbol, timeframe, normalizeMarketExchange(exchange), 200)
	}
	if err != nil {
		return 0, err
	}
	closedKlines, _ := trimFormingKline(klines, time.Now().UnixMilli())
	if len(closedKlines) < 15 {
		return 0, fmt.Errorf("insufficient %s closed klines for ATR14: %d", timeframe, len(closedKlines))
	}
	atr := calculateATR(closedKlines, 14)
	if atr <= 0 {
		return 0, fmt.Errorf("ATR14 is zero for %s %s", symbol, timeframe)
	}
	return atr, nil
}

// trimFormingKline drops an unclosed trailing candle at nowMs (handling both
// explicit CloseTime and OpenTime-only candles) and reports whether one was trimmed.
func trimFormingKline(klines []Kline, nowMs int64) ([]Kline, bool) {
	if len(klines) == 0 {
		return klines, false
	}
	last := klines[len(klines)-1]
	if last.CloseTime > 0 && last.CloseTime > nowMs {
		return klines[:len(klines)-1], true
	}
	if last.CloseTime == 0 && len(klines) >= 2 {
		intervalMs := klines[1].OpenTime - klines[0].OpenTime
		if intervalMs > 0 && last.OpenTime > 0 && nowMs < last.OpenTime+intervalMs {
			return klines[:len(klines)-1], true
		}
	}
	return klines, false
}

func calculateTimeframeSeries(klines []Kline, timeframe string, count int) *TimeframeSeriesData {
	return calculateTimeframeSeriesAt(klines, timeframe, count, time.Now().UnixMilli())
}

// calculateTimeframeSeriesAt slices the trailing `count` closed bars (plus the trailing
// forming bar, if unclosed at nowMs) and computes all aligned series.
func calculateTimeframeSeriesAt(klines []Kline, timeframe string, count int, nowMs int64) *TimeframeSeriesData {
	if count <= 0 {
		count = 10 // default
	}

	closedKlines, hasTrailingForming := trimFormingKline(klines, nowMs)
	sliceCount := count
	if hasTrailingForming {
		sliceCount = count + 1
	}

	data := &TimeframeSeriesData{
		Timeframe:          timeframe,
		Klines:             make([]KlineBar, 0, sliceCount),
		MidPrices:          make([]float64, 0, sliceCount),
		EMA20Values:        make([]float64, 0, sliceCount),
		EMA50Values:        make([]float64, 0, sliceCount),
		MACDValues:         make([]float64, 0, sliceCount),
		RSI7Values:         make([]float64, 0, sliceCount),
		RSI14Values:        make([]float64, 0, sliceCount),
		Volume:             make([]float64, 0, sliceCount),
		BOLLUpper:          make([]float64, 0, sliceCount),
		BOLLMiddle:         make([]float64, 0, sliceCount),
		BOLLLower:          make([]float64, 0, sliceCount),
		HasTrailingForming: hasTrailingForming,
	}

	// Get latest N closed bars (+ trailing forming bar if present) based on count from config
	start := len(klines) - sliceCount
	if start < 0 {
		start = 0
	}

	for i := start; i < len(klines); i++ {
		// Store full OHLCV kline data
		data.Klines = append(data.Klines, KlineBar{
			Time:   klines[i].OpenTime,
			Open:   klines[i].Open,
			High:   klines[i].High,
			Low:    klines[i].Low,
			Close:  klines[i].Close,
			Volume: klines[i].Volume,
		})

		// Keep MidPrices and Volume for backward compatibility
		data.MidPrices = append(data.MidPrices, klines[i].Close)
		data.Volume = append(data.Volume, klines[i].Volume)

		// Calculate EMA20 for each point
		if i >= 19 {
			ema20 := calculateEMA(klines[:i+1], 20)
			data.EMA20Values = append(data.EMA20Values, ema20)
		}

		// Calculate EMA50 for each point
		if i >= 49 {
			ema50 := calculateEMA(klines[:i+1], 50)
			data.EMA50Values = append(data.EMA50Values, ema50)
		}

		// Calculate MACD for each point
		if i >= 25 {
			macd := calculateMACD(klines[:i+1])
			data.MACDValues = append(data.MACDValues, macd)
		}

		// Calculate RSI for each point
		if i >= 7 {
			rsi7 := calculateRSI(klines[:i+1], 7)
			data.RSI7Values = append(data.RSI7Values, rsi7)
		}
		if i >= 14 {
			rsi14 := calculateRSI(klines[:i+1], 14)
			data.RSI14Values = append(data.RSI14Values, rsi14)
		}

		// Calculate Bollinger Bands (period 20, std dev multiplier 2)
		if i >= 19 {
			upper, middle, lower := calculateBOLL(klines[:i+1], 20, 2.0)
			data.BOLLUpper = append(data.BOLLUpper, upper)
			data.BOLLMiddle = append(data.BOLLMiddle, middle)
			data.BOLLLower = append(data.BOLLLower, lower)
		}
	}

	// Calculate ATR14 strictly over closed bars so a newly opened forming bar (TR≈0) does not shrink ATR
	atrSource := closedKlines
	if len(atrSource) <= 14 {
		atrSource = klines
	}
	data.ATR14 = calculateATR(atrSource, 14)

	return data
}

// calculatePriceChangeByBars calculates how many K-lines to look back for price change based on timeframe
func calculatePriceChangeByBars(klines []Kline, timeframe string, targetMinutes int) float64 {
	if len(klines) < 2 {
		return 0
	}

	// Parse timeframe to minutes
	tfMinutes := parseTimeframeToMinutes(timeframe)
	if tfMinutes <= 0 {
		return 0
	}

	// Calculate how many K-lines to look back
	barsBack := targetMinutes / tfMinutes
	if barsBack < 1 {
		barsBack = 1
	}

	currentPrice := klines[len(klines)-1].Close
	idx := len(klines) - 1 - barsBack
	if idx < 0 {
		idx = 0
	}

	oldPrice := klines[idx].Close
	if oldPrice > 0 {
		return ((currentPrice - oldPrice) / oldPrice) * 100
	}
	return 0
}

// parseTimeframeToMinutes parses timeframe string to minutes
func parseTimeframeToMinutes(tf string) int {
	switch tf {
	case "1m":
		return 1
	case "3m":
		return 3
	case "5m":
		return 5
	case "15m":
		return 15
	case "30m":
		return 30
	case "1h":
		return 60
	case "2h":
		return 120
	case "4h":
		return 240
	case "6h":
		return 360
	case "8h":
		return 480
	case "12h":
		return 720
	case "1d":
		return 1440
	case "3d":
		return 4320
	case "1w":
		return 10080
	default:
		return 0
	}
}

// calculateEMA calculates EMA
func calculateEMA(klines []Kline, period int) float64 {
	if len(klines) < period {
		return 0
	}

	// Calculate SMA as initial EMA
	sum := 0.0
	for i := 0; i < period; i++ {
		sum += klines[i].Close
	}
	ema := sum / float64(period)

	// Calculate EMA
	multiplier := 2.0 / float64(period+1)
	for i := period; i < len(klines); i++ {
		ema = (klines[i].Close-ema)*multiplier + ema
	}

	return ema
}

// calculateMACD calculates MACD
func calculateMACD(klines []Kline) float64 {
	if len(klines) < 26 {
		return 0
	}

	// Calculate 12-period and 26-period EMA
	ema12 := calculateEMA(klines, 12)
	ema26 := calculateEMA(klines, 26)

	// MACD = EMA12 - EMA26
	return ema12 - ema26
}

// calculateRSI calculates RSI
func calculateRSI(klines []Kline, period int) float64 {
	if len(klines) <= period {
		return 0
	}

	gains := 0.0
	losses := 0.0

	// Calculate initial average gain/loss
	for i := 1; i <= period; i++ {
		change := klines[i].Close - klines[i-1].Close
		if change > 0 {
			gains += change
		} else {
			losses += -change
		}
	}

	avgGain := gains / float64(period)
	avgLoss := losses / float64(period)

	// Use Wilder smoothing method to calculate subsequent RSI
	for i := period + 1; i < len(klines); i++ {
		change := klines[i].Close - klines[i-1].Close
		if change > 0 {
			avgGain = (avgGain*float64(period-1) + change) / float64(period)
			avgLoss = (avgLoss * float64(period-1)) / float64(period)
		} else {
			avgGain = (avgGain * float64(period-1)) / float64(period)
			avgLoss = (avgLoss*float64(period-1) + (-change)) / float64(period)
		}
	}

	if avgLoss == 0 {
		return 100
	}

	rs := avgGain / avgLoss
	rsi := 100 - (100 / (1 + rs))

	return rsi
}

// calculateATR calculates ATR
func calculateATR(klines []Kline, period int) float64 {
	if len(klines) <= period {
		return 0
	}

	trs := make([]float64, len(klines))
	for i := 1; i < len(klines); i++ {
		high := klines[i].High
		low := klines[i].Low
		prevClose := klines[i-1].Close

		tr1 := high - low
		tr2 := math.Abs(high - prevClose)
		tr3 := math.Abs(low - prevClose)

		trs[i] = math.Max(tr1, math.Max(tr2, tr3))
	}

	// Calculate initial ATR
	sum := 0.0
	for i := 1; i <= period; i++ {
		sum += trs[i]
	}
	atr := sum / float64(period)

	// Wilder smoothing
	for i := period + 1; i < len(klines); i++ {
		atr = (atr*float64(period-1) + trs[i]) / float64(period)
	}

	return atr
}

// calculateBOLL calculates Bollinger Bands (upper, middle, lower)
// period: typically 20, multiplier: typically 2
func calculateBOLL(klines []Kline, period int, multiplier float64) (upper, middle, lower float64) {
	if len(klines) < period {
		return 0, 0, 0
	}

	// Calculate SMA (middle band)
	sum := 0.0
	for i := len(klines) - period; i < len(klines); i++ {
		sum += klines[i].Close
	}
	sma := sum / float64(period)

	// Calculate standard deviation
	variance := 0.0
	for i := len(klines) - period; i < len(klines); i++ {
		diff := klines[i].Close - sma
		variance += diff * diff
	}
	stdDev := math.Sqrt(variance / float64(period))

	// Calculate bands
	middle = sma
	upper = sma + multiplier*stdDev
	lower = sma - multiplier*stdDev

	return upper, middle, lower
}

// calculateIntradaySeries calculates intraday series data
func calculateIntradaySeries(klines []Kline) *IntradayData {
	data := &IntradayData{
		MidPrices:   make([]float64, 0, 10),
		EMA20Values: make([]float64, 0, 10),
		MACDValues:  make([]float64, 0, 10),
		RSI7Values:  make([]float64, 0, 10),
		RSI14Values: make([]float64, 0, 10),
		Volume:      make([]float64, 0, 10),
	}

	// Get latest 10 data points
	start := len(klines) - 10
	if start < 0 {
		start = 0
	}

	for i := start; i < len(klines); i++ {
		data.MidPrices = append(data.MidPrices, klines[i].Close)
		data.Volume = append(data.Volume, klines[i].Volume)

		// Calculate EMA20 for each point
		if i >= 19 {
			ema20 := calculateEMA(klines[:i+1], 20)
			data.EMA20Values = append(data.EMA20Values, ema20)
		}

		// Calculate MACD for each point
		if i >= 25 {
			macd := calculateMACD(klines[:i+1])
			data.MACDValues = append(data.MACDValues, macd)
		}

		// Calculate RSI for each point
		if i >= 7 {
			rsi7 := calculateRSI(klines[:i+1], 7)
			data.RSI7Values = append(data.RSI7Values, rsi7)
		}
		if i >= 14 {
			rsi14 := calculateRSI(klines[:i+1], 14)
			data.RSI14Values = append(data.RSI14Values, rsi14)
		}
	}

	// Calculate 3m ATR14
	data.ATR14 = calculateATR(klines, 14)

	return data
}

// calculateLongerTermData calculates longer-term data
func calculateLongerTermData(klines []Kline) *LongerTermData {
	data := &LongerTermData{
		MACDValues:  make([]float64, 0, 10),
		RSI14Values: make([]float64, 0, 10),
	}

	// Calculate EMA
	data.EMA20 = calculateEMA(klines, 20)
	data.EMA50 = calculateEMA(klines, 50)

	// Calculate ATR
	data.ATR3 = calculateATR(klines, 3)
	data.ATR14 = calculateATR(klines, 14)

	// Calculate volume
	if len(klines) > 0 {
		data.CurrentVolume = klines[len(klines)-1].Volume
		// Calculate average volume
		sum := 0.0
		for _, k := range klines {
			sum += k.Volume
		}
		data.AverageVolume = sum / float64(len(klines))
	}

	// Calculate MACD and RSI series
	start := len(klines) - 10
	if start < 0 {
		start = 0
	}

	for i := start; i < len(klines); i++ {
		if i >= 25 {
			macd := calculateMACD(klines[:i+1])
			data.MACDValues = append(data.MACDValues, macd)
		}
		if i >= 14 {
			rsi14 := calculateRSI(klines[:i+1], 14)
			data.RSI14Values = append(data.RSI14Values, rsi14)
		}
	}

	return data
}

// fetchBinanceOrderFlow borrows 1h (26 bars: up to 24 closed + 1 forming for 1h/4h/24h CVD),
// 15m (4 bars in standard mode, or 18 bars in short-term 5m mode for rolling 1h/4h CVD),
// and optional 5m (5 bars: 3-4 closed + 1 forming) K-lines from Binance for exchanges whose candles omit taker buy volume.
func fetchBinanceOrderFlow(symbol string, include5m bool) *OrderFlowData {
	symbol = Normalize(symbol)
	if isBinanceUnlisted(symbol) {
		return nil
	}
	k1h, err1 := getKlinesFromBinance(symbol, "1h", 26)
	if err1 != nil && errors.Is(err1, errBinanceSymbolNotListed) {
		markBinanceUnlisted(symbol)
		return nil
	}
	limit15m := 4
	if include5m {
		limit15m = 18
	}
	k15m, err2 := getKlinesFromBinance(symbol, "15m", limit15m)
	if err2 != nil && errors.Is(err2, errBinanceSymbolNotListed) {
		markBinanceUnlisted(symbol)
		return nil
	}
	var k5m []Kline
	if include5m {
		var err3 error
		k5m, err3 = getKlinesFromBinance(symbol, "5m", 5)
		if err3 != nil && errors.Is(err3, errBinanceSymbolNotListed) {
			markBinanceUnlisted(symbol)
			return nil
		}
	}
	if len(k1h) == 0 && len(k15m) == 0 && len(k5m) == 0 {
		return nil
	}
	return CalculateOrderFlowWith5m(k1h, k15m, k5m)
}

func getOpenInterestData(symbol string) (*OIData, error) {
	return getOpenInterestDataWithExchange(symbol, "binance")
}

// getOpenInterestDataWithExchange retrieves OI history and derives measured statistics
// scoped by <exchange>:<symbol> in the cache.
func getOpenInterestDataWithExchange(symbol, exchange string) (*OIData, error) {
	ex := normalizeMarketExchange(exchange)
	cacheKey := marketCacheKey(ex, symbol)
	if cached, ok := oiCacheMap.Load(cacheKey); ok {
		entry := cached.(*oiCacheEntry)
		if time.Since(entry.UpdatedAt) < oiCacheTTL {
			return entry.Data, nil
		}
	}

	var oi *OIData
	var err error
	switch ex {
	case "okx":
		oi, err = getOKXOpenInterestData(symbol)
	case "gate":
		oi, err = getGateOpenInterestData(symbol)
	default:
		oi, err = getBinanceOpenInterestData(symbol)
	}
	if err != nil {
		return nil, err
	}
	oiCacheMap.Store(cacheKey, &oiCacheEntry{Data: oi, UpdatedAt: time.Now()})
	return oi, nil
}

// getBinanceOpenInterestData retrieves Binance OI history (15-minute buckets, 24h window).
func getBinanceOpenInterestData(symbol string) (*OIData, error) {

	url := fmt.Sprintf("https://fapi.binance.com/futures/data/openInterestHist?symbol=%s&period=%dm&limit=%d",
		symbol, oiBucketMinutes, oiBucketLimit)

	apiClient := NewAPIClient()
	resp, err := apiClient.client.Get(url)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, err
	}

	var rows []struct {
		SumOpenInterest string `json:"sumOpenInterest"`
		Timestamp       int64  `json:"timestamp"`
	}

	if err := json.Unmarshal(body, &rows); err != nil {
		return nil, err
	}

	// Drop the bucket that is still forming: a partial bucket would distort the
	// latest value and every change measured against it.
	bucketMs := int64(oiBucketMinutes) * 60 * 1000
	if n := len(rows); n > 0 && time.Now().UTC().UnixMilli() < rows[n-1].Timestamp+bucketMs {
		rows = rows[:n-1]
	}

	values := make([]float64, 0, len(rows))
	for _, row := range rows {
		if v, err := strconv.ParseFloat(row.SumOpenInterest, 64); err == nil && v > 0 {
			values = append(values, v)
		}
	}
	if len(values) < 2 {
		return nil, fmt.Errorf("open interest history for %s too short (%d points)", symbol, len(values))
	}

	// The 24h average must cover the last 24 hours only: the response can
	// include older buckets that exist purely to keep the window complete.
	avgStart := len(values) - oiWindowBuckets
	if avgStart < 0 {
		avgStart = 0
	}

	oi := &OIData{
		Latest:       values[len(values)-1],
		Avg24h:       meanOf(values[avgStart:]),
		Change1hPct:  oiChangeAgo(values, 1),
		Change4hPct:  oiChangeAgo(values, 4),
		Change24hPct: oiChangeAgo(values, 24),
		Samples:      len(values),
	}

	return oi, nil
}

// oiChangeAgo returns the percentage change of the latest bucket versus the
// bucket `hours` ago. Returns 0 when the history does not reach back that far;
// callers check Samples before rendering.
func oiChangeAgo(values []float64, hours int) float64 {
	idx := len(values) - 1 - hours*(60/oiBucketMinutes)
	if idx < 0 {
		return 0
	}
	prev := values[idx]
	if prev <= 0 {
		return 0
	}
	return (values[len(values)-1] - prev) / prev * 100
}

// oiBucketsFor returns how many buckets a window needs to be trustworthy.
func oiBucketsFor(hours int) int { return hours*(60/oiBucketMinutes) + 1 }

func meanOf(values []float64) float64 {
	if len(values) == 0 {
		return 0
	}
	sum := 0.0
	for _, v := range values {
		sum += v
	}
	return sum / float64(len(values))
}

// percentileOf returns the share of samples below value, in percent.
func percentileOf(samples []float64, value float64) float64 {
	if len(samples) == 0 {
		return 0
	}
	below := 0
	for _, s := range samples {
		if s < value {
			below++
		}
	}
	return float64(below) / float64(len(samples)) * 100
}

func getFundingRate(symbol string) (float64, *FundingStats, error) {
	return getFundingRateWithExchange(symbol, "binance")
}

// getFundingRateWithExchange retrieves the current funding rate plus history-derived facts
// scoped by <exchange>:<symbol> in the cache.
func getFundingRateWithExchange(symbol, exchange string) (float64, *FundingStats, error) {
	ex := normalizeMarketExchange(exchange)
	cacheKey := marketCacheKey(ex, symbol)
	if cached, ok := fundingRateMap.Load(cacheKey); ok {
		cache := cached.(*FundingRateCache)
		if time.Since(cache.UpdatedAt) < frCacheTTL {
			return cache.Rate, cache.Stats, nil
		}
	}

	var rate float64
	var stats *FundingStats
	var err error
	switch ex {
	case "okx":
		rate, stats, err = getOKXFundingRate(symbol)
	case "gate":
		rate, stats, err = getGateFundingRate(symbol)
	default:
		var nextFundingMs int64
		rate, nextFundingMs, err = fetchCurrentFundingRate(symbol)
		if err == nil {
			stats = fetchFundingHistory(symbol, rate, nextFundingMs)
			if stats == nil {
				stats = &FundingStats{NextFundingMs: nextFundingMs}
			}
			stats.FundingIntervalHours = 8
			if intervals := getBinanceFundingIntervalMap(); intervals != nil {
				if h, ok := intervals[Normalize(symbol)]; ok && h > 0 {
					stats.FundingIntervalHours = h
				}
			}
		}
	}
	if err != nil {
		return 0, nil, err
	}

	fundingRateMap.Store(cacheKey, &FundingRateCache{
		Rate:      rate,
		Stats:     stats,
		UpdatedAt: time.Now(),
	})

	return rate, stats, nil
}

// fetchCurrentFundingRate reads the latest settled rate and the next settlement
// time from premiumIndex.
func fetchCurrentFundingRate(symbol string) (float64, int64, error) {
	url := fmt.Sprintf("https://fapi.binance.com/fapi/v1/premiumIndex?symbol=%s", symbol)

	apiClient := NewAPIClient()
	resp, err := apiClient.client.Get(url)
	if err != nil {
		return 0, 0, err
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return 0, 0, err
	}

	var result struct {
		Symbol          string `json:"symbol"`
		MarkPrice       string `json:"markPrice"`
		IndexPrice      string `json:"indexPrice"`
		LastFundingRate string `json:"lastFundingRate"`
		NextFundingTime int64  `json:"nextFundingTime"`
		InterestRate    string `json:"interestRate"`
		Time            int64  `json:"time"`
	}

	if err := json.Unmarshal(body, &result); err != nil {
		return 0, 0, err
	}

	rate, _ := strconv.ParseFloat(result.LastFundingRate, 64)
	return rate, result.NextFundingTime, nil
}

// fetchFundingHistory derives the 7d/30d statistics. Returns nil when the
// history is too short to be meaningful — better to omit the numbers than to
// publish a percentile computed from a handful of settlements.
func fetchFundingHistory(symbol string, current float64, nextFundingMs int64) *FundingStats {
	url := fmt.Sprintf("https://fapi.binance.com/fapi/v1/fundingRate?symbol=%s&limit=%d",
		symbol, fundingHistoryLimit)

	apiClient := NewAPIClient()
	resp, err := apiClient.client.Get(url)
	if err != nil {
		return nil
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil
	}

	var rows []struct {
		FundingRate string `json:"fundingRate"`
		FundingTime int64  `json:"fundingTime"`
	}

	if err := json.Unmarshal(body, &rows); err != nil {
		return nil
	}

	rates := make([]float64, 0, len(rows))
	for _, row := range rows {
		if v, err := strconv.ParseFloat(row.FundingRate, 64); err == nil {
			rates = append(rates, v)
		}
	}

	return buildFundingStats(rates, current, nextFundingMs)
}

func buildFundingStats(rates []float64, current float64, nextFundingMs int64) *FundingStats {
	stats := &FundingStats{NextFundingMs: nextFundingMs}
	if len(rates) >= fundingMinSamples7d {
		start := len(rates) - fundingSamples7d
		if start < 0 {
			start = 0
		}
		window := rates[start:]
		stats.Avg7d = meanOf(window)
		stats.Pct7d = percentileOf(window, current)
		stats.Samples7d = len(window)
	}
	if len(rates) >= fundingMinSamples30d {
		stats.Pct30d = percentileOf(rates, current)
		stats.Samples30d = len(rates)
	}
	return stats
}

// FormatOIPromptLine renders OI statistics as raw facts for the prompt.
// Returns "" when the data is unavailable — never fabricate a value.
func FormatOIPromptLine(oi *OIData) string {
	if oi == nil || oi.Latest <= 0 {
		return ""
	}

	parts := make([]string, 0, 4)
	if oi.Samples >= oiBucketsFor(1) {
		parts = append(parts, fmt.Sprintf("1h %+.2f%%", oi.Change1hPct))
	}
	if oi.Samples >= oiBucketsFor(4) {
		parts = append(parts, fmt.Sprintf("4h %+.2f%%", oi.Change4hPct))
	}
	if oi.Samples >= oiBucketsFor(24) {
		parts = append(parts, fmt.Sprintf("24h %+.2f%%", oi.Change24hPct))
		if oi.Avg24h > 0 {
			parts = append(parts, "24h avg "+formatPriceWithDynamicPrecision(oi.Avg24h))
		}
	}

	line := "Open Interest: " + formatPriceWithDynamicPrecision(oi.Latest)
	if len(parts) > 0 {
		line += " (" + strings.Join(parts, " | ") + ")"
	}
	return line
}

// FormatFundingPromptLine renders the funding rate and its history facts.
func FormatFundingPromptLine(rate float64, stats *FundingStats) string {
	intervalHours := 8
	if stats != nil && stats.FundingIntervalHours > 0 {
		intervalHours = stats.FundingIntervalHours
	}
	line := fmt.Sprintf("Funding: %.5f%%/%dh", rate*100, intervalHours)

	parts := make([]string, 0, 4)
	if stats != nil {
		if stats.Samples7d >= fundingMinSamples7d {
			parts = append(parts,
				fmt.Sprintf("7d avg %.5f%%", stats.Avg7d*100),
				fmt.Sprintf("7d pct %.0f%%", stats.Pct7d))
		}
		if stats.Samples30d >= fundingMinSamples30d {
			parts = append(parts, fmt.Sprintf("30d pct %.0f%%", stats.Pct30d))
		}
		if stats.NextFundingMs > 0 {
			if left := time.Until(time.UnixMilli(stats.NextFundingMs)); left > 0 {
				parts = append(parts, "next in "+formatShortDuration(left))
			}
		}
	}
	if len(parts) > 0 {
		line += " (" + strings.Join(parts, " | ") + ")"
	}
	return line
}

// formatShortDuration renders a duration as "2h41m" / "41m".
func formatShortDuration(d time.Duration) string {
	if d >= time.Hour {
		return fmt.Sprintf("%dh%02dm", int(d.Hours()), int(d.Minutes())%60)
	}
	return fmt.Sprintf("%dm", int(d.Minutes()))
}

// splitClosedAndForming separates an unclosed trailing bar (when CloseTime > nowMs) from closed bars
// and computes its elapsed percentage (0-100).
func splitClosedAndForming(klines []Kline, nowMs int64) (closed []Kline, forming *Kline, elapsedPct int) {
	if len(klines) <= 1 {
		return klines, nil, 0
	}
	last := klines[len(klines)-1]
	if last.CloseTime > 0 && last.CloseTime > nowMs {
		pct := 0
		if last.OpenTime > 0 && last.CloseTime > last.OpenTime {
			totalMs := last.CloseTime - last.OpenTime + 1
			elapsedMs := nowMs - last.OpenTime
			if elapsedMs < 0 {
				elapsedMs = 0
			}
			pct = int((elapsedMs * 100) / totalMs)
			if pct > 100 {
				pct = 100
			}
		}
		return klines[:len(klines)-1], &last, pct
	}
	return klines, nil, 0
}

func calcKlineDelta(k Kline) (delta float64, ratio float64, ok bool) {
	quoteVol := k.QuoteVolume
	takerBuyQuote := k.TakerBuyQuoteVolume
	if quoteVol == 0 && k.Volume > 0 && k.Close > 0 {
		quoteVol = k.Volume * k.Close
		takerBuyQuote = k.TakerBuyBaseVolume * k.Close
	}
	if quoteVol > 0 && (takerBuyQuote > 0 || k.TakerBuyBaseVolume > 0) {
		takerSellQuote := quoteVol - takerBuyQuote
		delta = takerBuyQuote - takerSellQuote
		ratio = (delta / quoteVol) * 100
		return delta, ratio, true
	}
	return 0, 0, false
}

// CalculateOrderFlow calculates order flow statistics from 1h and 15m Klines.
// Closed bars and any currently forming bar are separated so confirmation and real-time warnings never mix.
// Returns nil if no taker volume is present in the data (e.g. non-Binance or Hyperliquid).
func CalculateOrderFlow(klines1h, klines15m []Kline) *OrderFlowData {
	return CalculateOrderFlowWith5m(klines1h, klines15m, nil)
}

// CalculateOrderFlowWith5m calculates order flow statistics across 1h, 15m, and optional 5m K-lines.
func CalculateOrderFlowWith5m(klines1h, klines15m, klines5m []Kline) *OrderFlowData {
	nowMs := time.Now().UnixMilli()
	closed1h, forming1h, elapsed1h := splitClosedAndForming(klines1h, nowMs)
	closed15m, forming15m, elapsed15m := splitClosedAndForming(klines15m, nowMs)
	closed5m, forming5m, elapsed5m := splitClosedAndForming(klines5m, nowMs)

	var latest1hDeltaUSDT float64
	var latest1hDeltaRatio float64
	hasClosed1h := false
	has1hData := false

	if len(closed1h) > 0 {
		if delta, ratio, ok := calcKlineDelta(closed1h[len(closed1h)-1]); ok {
			latest1hDeltaUSDT = delta
			latest1hDeltaRatio = ratio
			hasClosed1h = true
			has1hData = true
		}
	}

	var forming1hDelta float64
	hasForming1h := false
	if forming1h != nil {
		if delta, _, ok := calcKlineDelta(*forming1h); ok {
			forming1hDelta = delta
			hasForming1h = true
			has1hData = true
		}
	}

	trend15m := make([]float64, 0, 3)
	var latest15mDeltaRatio float64
	hasClosed15m := false
	has15mData := false
	n15 := len(closed15m)
	start15 := n15 - 3
	if start15 < 0 {
		start15 = 0
	}
	for i := start15; i < n15; i++ {
		delta, ratio, ok := calcKlineDelta(closed15m[i])
		if ok {
			hasClosed15m = true
			has15mData = true
			if i == n15-1 {
				latest15mDeltaRatio = ratio
			}
		}
		trend15m = append(trend15m, delta)
	}

	var forming15mDelta float64
	hasForming15m := false
	if forming15m != nil {
		if delta, _, ok := calcKlineDelta(*forming15m); ok {
			forming15mDelta = delta
			hasForming15m = true
			has15mData = true
		}
	}

	trend5m := make([]float64, 0, 3)
	var latest5mDeltaUSDT, latest5mDeltaRatio float64
	hasClosed5m := false
	has5mData := false
	n5 := len(closed5m)
	start5 := n5 - 3
	if start5 < 0 {
		start5 = 0
	}
	for i := start5; i < n5; i++ {
		delta, ratio, ok := calcKlineDelta(closed5m[i])
		if ok {
			hasClosed5m = true
			has5mData = true
			if i == n5-1 {
				latest5mDeltaUSDT = delta
				latest5mDeltaRatio = ratio
			}
		}
		trend5m = append(trend5m, delta)
	}

	var forming5mDelta float64
	hasForming5m := false
	if forming5m != nil {
		if delta, _, ok := calcKlineDelta(*forming5m); ok {
			forming5mDelta = delta
			hasForming5m = true
			has5mData = true
		}
	}

	if !has1hData && !has15mData && !has5mData {
		return nil
	}

	var latest15mDelta float64
	if len(trend15m) > 0 {
		latest15mDelta = trend15m[len(trend15m)-1]
	}

	var delta4h, ratio4h float64
	var has4h bool
	if len(closed1h) >= 4 {
		delta4h, ratio4h, has4h = aggregateClosedDelta(closed1h[len(closed1h)-4:])
	}

	var delta24h, ratio24h float64
	var has24h bool
	if len(closed1h) >= 24 {
		delta24h, ratio24h, has24h = aggregateClosedDelta(closed1h[len(closed1h)-24:])
	}

	// Short-term rolling closed CVD (1h = 4×15m, 4h = 16×15m; fallback to closed 1h bars if <4/16 15m bars)
	var delta1hCVD, ratio1hCVD float64
	var has1hCVD bool
	if len(closed15m) >= 4 {
		delta1hCVD, ratio1hCVD, has1hCVD = aggregateClosedDelta(closed15m[len(closed15m)-4:])
	} else if hasClosed1h {
		delta1hCVD, ratio1hCVD, has1hCVD = latest1hDeltaUSDT, latest1hDeltaRatio, true
	}

	var delta4hShort, ratio4hShort float64
	var has4hShort bool
	if len(closed15m) >= 16 {
		delta4hShort, ratio4hShort, has4hShort = aggregateClosedDelta(closed15m[len(closed15m)-16:])
	} else if has4h {
		delta4hShort, ratio4hShort, has4hShort = delta4h, ratio4h, true
	}

	return &OrderFlowData{
		Latest1hDeltaUSDT:    latest1hDeltaUSDT,
		Latest1hDeltaRatio:   latest1hDeltaRatio,
		HasClosed1h:          hasClosed1h,
		Forming1hDeltaUSDT:   forming1hDelta,
		Forming1hElapsedPct:  elapsed1h,
		HasForming1h:         hasForming1h,
		Latest15mDeltaUSDT:   latest15mDelta,
		Latest15mDeltaRatio:  latest15mDeltaRatio,
		HasClosed15m:         hasClosed15m,
		Trend15mDeltaUSDT:    trend15m,
		Forming15mDeltaUSDT:  forming15mDelta,
		Forming15mElapsedPct: elapsed15m,
		HasForming15m:        hasForming15m,
		Latest5mDeltaUSDT:    latest5mDeltaUSDT,
		Latest5mDeltaRatio:   latest5mDeltaRatio,
		HasClosed5m:          hasClosed5m,
		Trend5mDeltaUSDT:     trend5m,
		Forming5mDeltaUSDT:   forming5mDelta,
		Forming5mElapsedPct:  elapsed5m,
		HasForming5m:         hasForming5m,
		Delta1hCVDUSDT:       delta1hCVD,
		Delta1hCVDRatio:      ratio1hCVD,
		Has1hCVD:             has1hCVD,
		Delta4hShortUSDT:     delta4hShort,
		Delta4hShortRatio:    ratio4hShort,
		Has4hShortDelta:      has4hShort,
		Delta4hUSDT:          delta4h,
		Delta4hRatio:         ratio4h,
		Has4hDelta:           has4h,
		Delta24hUSDT:         delta24h,
		Delta24hRatio:        ratio24h,
		Has24hDelta:          has24h,
	}
}

func aggregateClosedDelta(bars []Kline) (deltaUSDT, ratioPct float64, ok bool) {
	if len(bars) == 0 {
		return 0, 0, false
	}
	var sumDelta, sumVol float64
	for _, b := range bars {
		d, _, barOK := calcKlineDelta(b)
		if !barOK {
			return 0, 0, false
		}
		sumDelta += d
		sumVol += b.QuoteVolume
	}
	if sumVol <= 0 {
		return 0, 0, false
	}
	return sumDelta, (sumDelta / sumVol) * 100.0, true
}

// formatUSDCompact formats USD amount into compact string ($123.4M, $1.2B, $45.6K)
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

// FormatCompactUSDT formats a dollar value with sign and compact scale (K, M, B).
func FormatCompactUSDT(val float64) string {
	abs := math.Abs(val)
	sign := "+"
	if val < 0 {
		sign = "-"
	} else if val == 0 {
		return "0"
	}

	if abs >= 1_000_000_000 {
		return fmt.Sprintf("%s%.2fB", sign, abs/1_000_000_000)
	} else if abs >= 1_000_000 {
		return fmt.Sprintf("%s%.2fM", sign, abs/1_000_000)
	} else if abs >= 1_000 {
		return fmt.Sprintf("%s%.1fK", sign, abs/1_000)
	}
	return fmt.Sprintf("%s%.1f", sign, abs)
}

// FormatOrderFlowPrompt renders standard (1h/15m) order flow analysis for prompt injection.
func FormatOrderFlowPrompt(of *OrderFlowData) string {
	return FormatOrderFlowPromptWithMode(of, "1h_15m")
}

// FormatOrderFlowPromptWithMode renders order flow analysis according to mode ("1h_15m" default or "15m_5m" short-term).
func FormatOrderFlowPromptWithMode(of *OrderFlowData, mode string) string {
	if of == nil {
		return ""
	}

	if strings.EqualFold(strings.TrimSpace(mode), "15m_5m") {
		var lines []string
		hasClosed15m := of.HasClosed15m || of.Latest15mDeltaUSDT != 0 || of.Latest15mDeltaRatio != 0
		if hasClosed15m {
			lines = append(lines, fmt.Sprintf("  15m_closed_delta: %s USDT (ratio %+.1f%%)",
				FormatCompactUSDT(of.Latest15mDeltaUSDT), of.Latest15mDeltaRatio))
		}
		if of.HasForming15m {
			lines = append(lines, fmt.Sprintf("  15m_forming_delta: %s USDT (elapsed %d%%)",
				FormatCompactUSDT(of.Forming15mDeltaUSDT), of.Forming15mElapsedPct))
		}
		hasClosed5m := of.HasClosed5m || len(of.Trend5mDeltaUSDT) > 0
		if hasClosed5m && len(of.Trend5mDeltaUSDT) > 0 {
			trend5mStrs := make([]string, len(of.Trend5mDeltaUSDT))
			for i, v := range of.Trend5mDeltaUSDT {
				trend5mStrs[i] = FormatCompactUSDT(v)
			}
			lines = append(lines, fmt.Sprintf("  5m_closed_delta_3bar: [%s] (oldest → latest, all closed)",
				strings.Join(trend5mStrs, ", ")))
		}
		if of.HasForming5m {
			lines = append(lines, fmt.Sprintf("  5m_forming_delta: %s USDT (elapsed %d%%)",
				FormatCompactUSDT(of.Forming5mDeltaUSDT), of.Forming5mElapsedPct))
		}
		if of.Has1hCVD || of.Has4hShortDelta {
			var cvdParts []string
			if of.Has1hCVD {
				cvdParts = append(cvdParts, fmt.Sprintf("1h %s (%+.1f%%)", FormatCompactUSDT(of.Delta1hCVDUSDT), of.Delta1hCVDRatio))
			}
			if of.Has4hShortDelta {
				cvdParts = append(cvdParts, fmt.Sprintf("4h %s (%+.1f%%)", FormatCompactUSDT(of.Delta4hShortUSDT), of.Delta4hShortRatio))
			}
			lines = append(lines, "  multi_tf_cvd_closed: "+strings.Join(cvdParts, " | "))
		}
		if len(lines) == 0 {
			return ""
		}
		return "Order Flow (15m/5m short-term, taker buy - taker sell, USDT net volume):\n" + strings.Join(lines, "\n")
	}

	var lines []string
	hasClosed1h := of.HasClosed1h || of.Latest1hDeltaUSDT != 0 || of.Latest1hDeltaRatio != 0
	if hasClosed1h {
		lines = append(lines, fmt.Sprintf("  1h_closed_delta: %s USDT (ratio %+.1f%%)",
			FormatCompactUSDT(of.Latest1hDeltaUSDT), of.Latest1hDeltaRatio))
	}
	if of.HasForming1h {
		lines = append(lines, fmt.Sprintf("  1h_forming_delta: %s USDT (elapsed %d%%)",
			FormatCompactUSDT(of.Forming1hDeltaUSDT), of.Forming1hElapsedPct))
	}
	hasClosed15m := of.HasClosed15m || len(of.Trend15mDeltaUSDT) > 0
	if hasClosed15m && len(of.Trend15mDeltaUSDT) > 0 {
		trendStrs := make([]string, len(of.Trend15mDeltaUSDT))
		for i, v := range of.Trend15mDeltaUSDT {
			trendStrs[i] = FormatCompactUSDT(v)
		}
		lines = append(lines, fmt.Sprintf("  15m_closed_delta_3bar: [%s] (oldest → latest, all closed)",
			strings.Join(trendStrs, ", ")))
	}
	if of.HasForming15m {
		lines = append(lines, fmt.Sprintf("  15m_forming_delta: %s USDT (elapsed %d%%)",
			FormatCompactUSDT(of.Forming15mDeltaUSDT), of.Forming15mElapsedPct))
	}
	if of.Has4hDelta || of.Has24hDelta {
		var cvdParts []string
		if of.Has4hDelta {
			cvdParts = append(cvdParts, fmt.Sprintf("4h %s (%+.1f%%)", FormatCompactUSDT(of.Delta4hUSDT), of.Delta4hRatio))
		}
		if of.Has24hDelta {
			cvdParts = append(cvdParts, fmt.Sprintf("24h %s (%+.1f%%)", FormatCompactUSDT(of.Delta24hUSDT), of.Delta24hRatio))
		}
		lines = append(lines, "  multi_tf_cvd_closed: "+strings.Join(cvdParts, " | "))
	}
	if len(lines) == 0 {
		return ""
	}
	return "Order Flow (taker buy - taker sell, USDT net volume):\n" + strings.Join(lines, "\n")
}

// Format formats and outputs market data
func Format(data *Data) string {
	var sb strings.Builder

	// Format price with dynamic precision
	priceStr := formatPriceWithDynamicPrecision(data.CurrentPrice)
	sb.WriteString(fmt.Sprintf("current_price = %s, current_ema20 = %.3f, current_macd = %.3f, current_rsi (7 period) = %.3f\n\n",
		priceStr, data.CurrentEMA20, data.CurrentMACD, data.CurrentRSI7))

	sb.WriteString(fmt.Sprintf("In addition, here is the latest %s open interest and funding rate for perps:\n\n",
		data.Symbol))

	if line := FormatOIPromptLine(data.OpenInterest); line != "" {
		sb.WriteString(line)
		sb.WriteString("\n\n")
	}

	sb.WriteString(FormatFundingPromptLine(data.FundingRate, data.Funding))
	sb.WriteString("\n\n")

	if data.IntradaySeries != nil {
		sb.WriteString("Intraday series (3‑minute intervals, oldest → latest):\n\n")

		if len(data.IntradaySeries.MidPrices) > 0 {
			sb.WriteString(fmt.Sprintf("Mid prices: %s\n\n", formatFloatSlice(data.IntradaySeries.MidPrices)))
		}

		if len(data.IntradaySeries.EMA20Values) > 0 {
			sb.WriteString(fmt.Sprintf("EMA indicators (20‑period): %s\n\n", formatFloatSlice(data.IntradaySeries.EMA20Values)))
		}

		if len(data.IntradaySeries.MACDValues) > 0 {
			sb.WriteString(fmt.Sprintf("MACD indicators: %s\n\n", formatFloatSlice(data.IntradaySeries.MACDValues)))
		}

		if len(data.IntradaySeries.RSI7Values) > 0 {
			sb.WriteString(fmt.Sprintf("RSI indicators (7‑Period): %s\n\n", formatFloatSlice(data.IntradaySeries.RSI7Values)))
		}

		if len(data.IntradaySeries.RSI14Values) > 0 {
			sb.WriteString(fmt.Sprintf("RSI indicators (14‑Period): %s\n\n", formatFloatSlice(data.IntradaySeries.RSI14Values)))
		}

		if len(data.IntradaySeries.Volume) > 0 {
			sb.WriteString(fmt.Sprintf("Volume: %s\n\n", formatFloatSlice(data.IntradaySeries.Volume)))
		}

		sb.WriteString(fmt.Sprintf("3m ATR (14‑period): %.3f\n\n", data.IntradaySeries.ATR14))
	}

	if data.LongerTermContext != nil {
		sb.WriteString("Longer‑term context (4‑hour timeframe):\n\n")

		sb.WriteString(fmt.Sprintf("20‑Period EMA: %.3f vs. 50‑Period EMA: %.3f\n\n",
			data.LongerTermContext.EMA20, data.LongerTermContext.EMA50))

		sb.WriteString(fmt.Sprintf("3‑Period ATR: %.3f vs. 14‑Period ATR: %.3f\n\n",
			data.LongerTermContext.ATR3, data.LongerTermContext.ATR14))

		sb.WriteString(fmt.Sprintf("Current Volume: %.3f vs. Average Volume: %.3f\n\n",
			data.LongerTermContext.CurrentVolume, data.LongerTermContext.AverageVolume))

		if len(data.LongerTermContext.MACDValues) > 0 {
			sb.WriteString(fmt.Sprintf("MACD indicators: %s\n\n", formatFloatSlice(data.LongerTermContext.MACDValues)))
		}

		if len(data.LongerTermContext.RSI14Values) > 0 {
			sb.WriteString(fmt.Sprintf("RSI indicators (14‑Period): %s\n\n", formatFloatSlice(data.LongerTermContext.RSI14Values)))
		}
	}

	// Multi-timeframe data (new)
	if len(data.TimeframeData) > 0 {
		// Output sorted by timeframe
		timeframeOrder := []string{"1m", "3m", "5m", "15m", "30m", "1h", "2h", "4h", "6h", "8h", "12h", "1d", "3d", "1w"}
		for _, tf := range timeframeOrder {
			if tfData, ok := data.TimeframeData[tf]; ok {
				sb.WriteString(fmt.Sprintf("=== %s Timeframe ===\n\n", strings.ToUpper(tf)))
				formatTimeframeData(&sb, tfData)
			}
		}
	}

	return sb.String()
}

// formatTimeframeData formats data for a single timeframe
func formatTimeframeData(sb *strings.Builder, data *TimeframeSeriesData) {
	// Use OHLCV table format if kline data is available
	if len(data.Klines) > 0 {
		sb.WriteString("Time(UTC)      Open      High      Low       Close     Volume\n")
		for i, k := range data.Klines {
			t := time.Unix(k.Time/1000, 0).UTC()
			timeStr := t.Format("01-02 15:04")
			marker := ""
			if i == len(data.Klines)-1 {
				marker = "  <- current"
			}
			sb.WriteString(fmt.Sprintf("%-14s %-9.4f %-9.4f %-9.4f %-9.4f %-12.2f%s\n",
				timeStr, k.Open, k.High, k.Low, k.Close, k.Volume, marker))
		}
		sb.WriteString("\n")
	} else if len(data.MidPrices) > 0 {
		// Fallback to old format for backward compatibility
		sb.WriteString(fmt.Sprintf("Mid prices: %s\n\n", formatFloatSlice(data.MidPrices)))
		if len(data.Volume) > 0 {
			sb.WriteString(fmt.Sprintf("Volume: %s\n\n", formatFloatSlice(data.Volume)))
		}
	}

	// Technical indicators
	if len(data.EMA20Values) > 0 {
		sb.WriteString(fmt.Sprintf("EMA20: %s\n", formatFloatSlice(data.EMA20Values)))
	}

	if len(data.EMA50Values) > 0 {
		sb.WriteString(fmt.Sprintf("EMA50: %s\n", formatFloatSlice(data.EMA50Values)))
	}

	if len(data.MACDValues) > 0 {
		sb.WriteString(fmt.Sprintf("MACD: %s\n", formatFloatSlice(data.MACDValues)))
	}

	if len(data.RSI7Values) > 0 {
		sb.WriteString(fmt.Sprintf("RSI7: %s\n", formatFloatSlice(data.RSI7Values)))
	}

	if len(data.RSI14Values) > 0 {
		sb.WriteString(fmt.Sprintf("RSI14: %s\n", formatFloatSlice(data.RSI14Values)))
	}

	if data.ATR14 > 0 {
		sb.WriteString(fmt.Sprintf("ATR14: %.4f\n", data.ATR14))
	}

	sb.WriteString("\n")
}

// formatPriceWithDynamicPrecision dynamically selects precision based on price range
// This perfectly supports all coins from ultra-low price meme coins (< 0.0001) to BTC/ETH
func formatPriceWithDynamicPrecision(price float64) string {
	switch {
	case price < 0.0001:
		// Ultra-low price meme coins: 1000SATS, 1000WHY, DOGS
		// 0.00002070 → "0.00002070" (8 decimal places)
		return fmt.Sprintf("%.8f", price)
	case price < 0.001:
		// Low price meme coins: NEIRO, HMSTR, HOT, NOT
		// 0.00015060 → "0.000151" (6 decimal places)
		return fmt.Sprintf("%.6f", price)
	case price < 0.01:
		// Mid-low price coins: PEPE, SHIB, MEME
		// 0.00556800 → "0.005568" (6 decimal places)
		return fmt.Sprintf("%.6f", price)
	case price < 1.0:
		// Low price coins: ASTER, DOGE, ADA, TRX
		// 0.9954 → "0.9954" (4 decimal places)
		return fmt.Sprintf("%.4f", price)
	case price < 100:
		// Mid price coins: SOL, AVAX, LINK, MATIC
		// 23.4567 → "23.4567" (4 decimal places)
		return fmt.Sprintf("%.4f", price)
	default:
		// High price coins: BTC, ETH (save tokens)
		// 45678.9123 → "45678.91" (2 decimal places)
		return fmt.Sprintf("%.2f", price)
	}
}

// PriceDecimals returns the decimal places used to render a price of the given
// magnitude. Prompt renderers pick one precision per block so OHLC columns stay
// consistent and low-priced coins (SHIB/PEPE) are not rounded to zero.
func PriceDecimals(price float64) int {
	switch {
	case price < 0.0001:
		return 8
	case price < 0.01:
		return 6
	case price < 100:
		return 4
	default:
		return 2
	}
}

// VolumeDecimals returns the decimal places used to render a volume of the
// given magnitude. Large volumes lose meaningless decimals; small ones keep
// enough digits to avoid rounding to zero.
func VolumeDecimals(v float64) int {
	switch {
	case v >= 1000:
		return 0
	case v >= 1:
		return 2
	case v >= 0.01:
		return 4
	default:
		return 6
	}
}

// FormatCompact renders v with at most decimals decimal places, then trims
// trailing zeros. It never emits scientific notation (%g would turn 0.00002345
// into "2.345e-05"), which keeps token usage low and the prompt unambiguous.
func FormatCompact(v float64, decimals int) string {
	s := strconv.FormatFloat(v, 'f', decimals, 64)
	if strings.Contains(s, ".") {
		s = strings.TrimRight(s, "0")
		s = strings.TrimRight(s, ".")
	}
	if s == "" || s == "-" {
		return "0"
	}
	return s
}

// formatFloatSlice formats float64 slice to string (using dynamic precision)
func formatFloatSlice(values []float64) string {
	strValues := make([]string, len(values))
	for i, v := range values {
		strValues[i] = formatPriceWithDynamicPrecision(v)
	}
	return "[" + strings.Join(strValues, ", ") + "]"
}

// IsXyzDexAsset checks if a symbol explicitly has the xyz: prefix
func IsXyzDexAsset(symbol string) bool {
	return strings.HasPrefix(strings.ToUpper(symbol), "XYZ:")
}

// Normalize normalizes symbol
// For crypto and standard assets: ensures it's a USDT trading pair
// For explicit xyz assets: preserves xyz: prefix without USDT suffix
func Normalize(symbol string) string {
	symbol = strings.ToUpper(symbol)

	// If symbol explicitly starts with XYZ:, keep it as an xyz dex asset
	if strings.HasPrefix(symbol, "XYZ:") {
		base := symbol[4:]
		for _, suffix := range []string{"USDT", "USD", "-USDC"} {
			if strings.HasSuffix(base, suffix) {
				base = strings.TrimSuffix(base, suffix)
				break
			}
		}
		return "xyz:" + base
	}

	// Remove exchange-specific separators (Gate uses BTC_USDT, OKX uses BTC-USDT-SWAP)
	symbol = strings.ReplaceAll(symbol, "_", "")
	symbol = strings.ReplaceAll(symbol, "-SWAP", "")
	symbol = strings.ReplaceAll(symbol, "-", "")

	// For regular crypto assets
	if strings.HasSuffix(symbol, "USDT") {
		return symbol
	}
	return symbol + "USDT"
}

// parseFloat parses float value
func parseFloat(v interface{}) (float64, error) {
	switch val := v.(type) {
	case string:
		return strconv.ParseFloat(val, 64)
	case float64:
		return val, nil
	case int:
		return float64(val), nil
	case int64:
		return float64(val), nil
	default:
		return 0, fmt.Errorf("unsupported type: %T", v)
	}
}

// BuildDataFromKlines constructs market data snapshot from preloaded K-line series (for backtesting/simulation).
func BuildDataFromKlines(symbol string, primary []Kline, longer []Kline) (*Data, error) {
	if len(primary) == 0 {
		return nil, fmt.Errorf("primary series is empty")
	}

	symbol = Normalize(symbol)
	current := primary[len(primary)-1]
	currentPrice := current.Close

	data := &Data{
		Symbol:            symbol,
		CurrentPrice:      currentPrice,
		CurrentEMA20:      calculateEMA(primary, 20),
		CurrentMACD:       calculateMACD(primary),
		CurrentRSI7:       calculateRSI(primary, 7),
		PriceChange1h:     priceChangeFromSeries(primary, time.Hour),
		PriceChange4h:     priceChangeFromSeries(primary, 4*time.Hour),
		PriceChange24h:    priceChangeFromSeries(primary, 24*time.Hour),
		OpenInterest:      &OIData{},
		FundingRate:       0,
		IntradaySeries:    calculateIntradaySeries(primary),
		LongerTermContext: nil,
	}

	if len(longer) > 0 {
		data.LongerTermContext = calculateLongerTermData(longer)
	}

	return data, nil
}

func priceChangeOverDuration(klines []Kline, currentPrice float64, duration time.Duration) float64 {
	change, _ := priceChangeOverDurationOK(klines, currentPrice, duration)
	return change
}

func priceChangeOverDurationOK(klines []Kline, currentPrice float64, duration time.Duration) (float64, bool) {
	if len(klines) == 0 || currentPrice <= 0 || duration <= 0 {
		return 0, false
	}
	target := klines[len(klines)-1].CloseTime - duration.Milliseconds()
	for i := len(klines) - 1; i >= 0; i-- {
		if klines[i].CloseTime <= target {
			if price := klines[i].Close; price > 0 {
				return ((currentPrice - price) / price) * 100, true
			}
			return 0, false
		}
	}
	return 0, false
}

func priceChangeFromSeries(series []Kline, duration time.Duration) float64 {
	if len(series) == 0 || duration <= 0 {
		return 0
	}
	last := series[len(series)-1]
	target := last.CloseTime - duration.Milliseconds()
	for i := len(series) - 1; i >= 0; i-- {
		if series[i].CloseTime <= target {
			price := series[i].Close
			if price > 0 {
				return ((last.Close - price) / price) * 100
			}
			break
		}
	}
	return 0
}

// isStaleData detects stale data (consecutive price freeze)
// Fix DOGEUSDT-style issue: consecutive N periods with completely unchanged prices indicate data source anomaly
func isStaleData(klines []Kline, symbol string) bool {
	if len(klines) < 5 {
		return false // Insufficient data to determine
	}

	// Detection threshold: 5 consecutive 3-minute periods with unchanged price (15 minutes without fluctuation)
	const stalePriceThreshold = 5
	const priceTolerancePct = 0.0001 // 0.01% fluctuation tolerance (avoid false positives)

	// Take the last stalePriceThreshold K-lines
	recentKlines := klines[len(klines)-stalePriceThreshold:]
	firstPrice := recentKlines[0].Close

	// Check if all prices are within tolerance
	for i := 1; i < len(recentKlines); i++ {
		priceDiff := math.Abs(recentKlines[i].Close-firstPrice) / firstPrice
		if priceDiff > priceTolerancePct {
			return false // Price fluctuation exists, data is normal
		}
	}

	// Additional check: MACD and volume
	// If price is unchanged but MACD/volume shows normal fluctuation, it might be a real market situation (extremely low volatility)
	// Check if volume is also 0 (data completely frozen)
	allVolumeZero := true
	for _, k := range recentKlines {
		if k.Volume > 0 {
			allVolumeZero = false
			break
		}
	}

	if allVolumeZero {
		logger.Infof("⚠️  %s stale data confirmed: price freeze + zero volume", symbol)
		return true
	}

	// Price frozen but has volume: might be extremely low volatility market, allow but log warning
	logger.Infof("⚠️  %s detected extreme price stability (no fluctuation for %d consecutive periods), but volume is normal", symbol, stalePriceThreshold)
	return false
}

// ========== 导出的指标计算函数（供测试使用） ==========

// ExportCalculateEMA exports calculateEMA for testing
func ExportCalculateEMA(klines []Kline, period int) float64 {
	return calculateEMA(klines, period)
}

// ExportCalculateMACD exports calculateMACD for testing
func ExportCalculateMACD(klines []Kline) float64 {
	return calculateMACD(klines)
}

// ExportCalculateRSI exports calculateRSI for testing
func ExportCalculateRSI(klines []Kline, period int) float64 {
	return calculateRSI(klines, period)
}

// ExportCalculateATR exports calculateATR for testing
func ExportCalculateATR(klines []Kline, period int) float64 {
	return calculateATR(klines, period)
}

// ExportCalculateBOLL exports calculateBOLL for testing
func ExportCalculateBOLL(klines []Kline, period int, multiplier float64) (upper, middle, lower float64) {
	return calculateBOLL(klines, period, multiplier)
}

// calculateDonchian calculates Donchian channel (highest high, lowest low) for given period
func calculateDonchian(klines []Kline, period int) (upper, lower float64) {
	if len(klines) == 0 || period <= 0 {
		return 0, 0
	}

	// Use all available klines if period > len(klines)
	start := len(klines) - period
	if start < 0 {
		start = 0
	}

	upper = klines[start].High
	lower = klines[start].Low

	for i := start + 1; i < len(klines); i++ {
		if klines[i].High > upper {
			upper = klines[i].High
		}
		if klines[i].Low < lower {
			lower = klines[i].Low
		}
	}

	return upper, lower
}

// ExportCalculateDonchian exports calculateDonchian for testing
func ExportCalculateDonchian(klines []Kline, period int) (float64, float64) {
	return calculateDonchian(klines, period)
}

// Box period constants (in 1h candles)
const (
	ShortBoxPeriod = 72  // 3 days of 1h candles
	MidBoxPeriod   = 240 // 10 days of 1h candles
	LongBoxPeriod  = 500 // ~21 days of 1h candles
)

// calculateBoxData calculates multi-period box data from klines
func calculateBoxData(klines []Kline, currentPrice float64) *BoxData {
	box := &BoxData{
		CurrentPrice: currentPrice,
	}

	if len(klines) == 0 {
		return box
	}

	box.ShortUpper, box.ShortLower = calculateDonchian(klines, ShortBoxPeriod)
	box.MidUpper, box.MidLower = calculateDonchian(klines, MidBoxPeriod)
	box.LongUpper, box.LongLower = calculateDonchian(klines, LongBoxPeriod)

	return box
}

// ExportCalculateBoxData exports calculateBoxData for testing
func ExportCalculateBoxData(klines []Kline, currentPrice float64) *BoxData {
	return calculateBoxData(klines, currentPrice)
}

// GetBoxData fetches 1h klines and calculates box data for a symbol
func GetBoxData(symbol string) (*BoxData, error) {
	symbol = Normalize(symbol)

	// Fetch 500 1h klines
	var klines []Kline
	var err error

	if IsXyzDexAsset(symbol) {
		klines, err = getKlinesFromHyperliquid(symbol, "1h", LongBoxPeriod)
	} else {
		klines, err = getKlinesWithFallback(symbol, "1h", "binance", LongBoxPeriod)
	}

	if err != nil {
		return nil, fmt.Errorf("failed to get 1h klines: %w", err)
	}

	if len(klines) == 0 {
		return nil, fmt.Errorf("no kline data available")
	}

	currentPrice := klines[len(klines)-1].Close

	return calculateBoxData(klines, currentPrice), nil
}
