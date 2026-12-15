package market

import "time"

// Data market data structure
type Data struct {
	Symbol            string
	CurrentPrice      float64
	PriceChange1h     float64 // 1-hour price change percentage
	PriceChange4h     float64 // 4-hour price change percentage
	CurrentEMA20      float64
	CurrentMACD       float64
	CurrentRSI7       float64
	OpenInterest      *OIData
	FundingRate       float64 // current funding rate (fraction, e.g. 0.0001 = 0.01%)
	Funding           *FundingStats
	OrderFlow         *OrderFlowData // order flow statistics (taker buy/sell delta)
	LiquidationMap    *LiquidationMapData // liquidation heatmap/distribution (ByKaranteli)
	DailyContext      *DailyContextData   // closed 1D range & EMA20/EMA50 context (always-on, no 1D ATR)
	OptionsContext    *OptionsContextData `json:"options_context,omitempty"` // Deribit options context (BTC/ETH only)
	IntradaySeries    *IntradayData
	LongerTermContext *LongerTermData
	// Multi-timeframe data (new)
	TimeframeData map[string]*TimeframeSeriesData `json:"timeframe_data,omitempty"`
}

// KlineBar single kline bar with OHLCV data
type KlineBar struct {
	Time   int64   `json:"time"`   // Unix timestamp in milliseconds
	Open   float64 `json:"open"`   // Open price
	High   float64 `json:"high"`   // High price
	Low    float64 `json:"low"`    // Low price
	Close  float64 `json:"close"`  // Close price
	Volume float64 `json:"volume"` // Volume
}

// DailyContextData summarizes closed 1D range and trend context (intentionally omits 1D ATR).
type DailyContextData struct {
	RangeDays       int     // Closed daily bars in range (up to 30; <3 omitted)
	RangeLow        float64 // Lowest Low across last RangeDays closed daily bars
	RangeHigh       float64 // Highest High across last RangeDays closed daily bars
	HasEMA20        bool    // True when >= 20 closed daily bars
	EMA20           float64 // Latest closed 1D EMA20
	HasEMA20Slope   bool    // True when >= 23 closed daily bars (3-day lookback available)
	EMA20SlopePct   float64 // 3-day % change of closed EMA20: (ema[n-1] - ema[n-4]) / ema[n-4] * 100
	HasEMA50        bool    // True when >= 50 closed daily bars
	EMA50           float64 // Latest closed 1D EMA50
	HasEMA50Slope   bool    // True when >= 55 closed daily bars (5-day lookback available)
	EMA50SlopePct   float64 // 5-day % change of closed EMA50: (ema[n-1] - ema[n-6]) / ema[n-6] * 100
	LastClosedClose int64   // CloseTime (unix ms) of latest closed 1D bar for rollover invalidation
}

// TimeframeSeriesData series data for a single timeframe
type TimeframeSeriesData struct {
	Timeframe   string     `json:"timeframe"`    // Timeframe identifier, e.g. "5m", "15m", "1h"
	Klines      []KlineBar `json:"klines"`       // Full OHLCV kline data
	MidPrices   []float64  `json:"mid_prices"`   // Price series (deprecated, kept for compatibility)
	EMA20Values []float64  `json:"ema20_values"` // EMA20 series
	EMA50Values []float64  `json:"ema50_values"` // EMA50 series
	MACDValues  []float64  `json:"macd_values"`  // MACD series
	RSI7Values  []float64  `json:"rsi7_values"`  // RSI7 series
	RSI14Values []float64  `json:"rsi14_values"` // RSI14 series
	Volume      []float64  `json:"volume"`       // Volume series (deprecated, use Klines)
	ATR14       float64    `json:"atr14"`        // ATR14
	// Bollinger Bands (period 20, std dev multiplier 2)
	BOLLUpper  []float64 `json:"boll_upper"`  // Upper band
	BOLLMiddle []float64 `json:"boll_middle"` // Middle band (SMA)
	BOLLLower  []float64 `json:"boll_lower"`  // Lower band
}

// OIData Open Interest statistics derived from Binance openInterestHist.
// Values are base-asset amounts (not USDT) and every field is a raw
// measurement — never an interpretation.
type OIData struct {
	Latest       float64 // most recent settled bucket
	Avg24h       float64 // mean over the last 24 hours
	Change1hPct  float64 // change versus 1 hour ago, in percent
	Change4hPct  float64 // change versus 4 hours ago, in percent
	Change24hPct float64 // change versus 24 hours ago, in percent
	Samples      int     // buckets the statistics were computed from
}

// FundingStats history-derived funding facts, nil when unavailable.
type FundingStats struct {
	Avg7d         float64 // mean of the last 7 days of settlements
	Pct7d         float64 // 0-100 percentile of the current rate within 7 days
	Pct30d        float64 // 0-100 percentile of the current rate within 30 days
	NextFundingMs int64   // next settlement time (unix ms, 0 = unknown)
	Samples7d     int
	Samples30d    int
}

// OrderFlowData order flow statistics derived from K-line taker volumes.
// Delta values are in USDT (not base asset units) to maintain scale consistency across coins.
type OrderFlowData struct {
	Latest1hDeltaUSDT    float64   `json:"latest_1h_delta_usdt"`    // Net taker volume in latest closed 1h bar (USDT)
	Latest1hDeltaRatio   float64   `json:"latest_1h_delta_ratio"`   // Net delta as % of closed 1h quote volume (e.g. +28.5)
	Forming1hDeltaUSDT   float64   `json:"forming_1h_delta_usdt"`   // Net taker volume in current forming 1h bar (USDT)
	Forming1hElapsedPct  int       `json:"forming_1h_elapsed_pct"`  // Elapsed % of current 1h bar (0-100)
	HasForming1h         bool      `json:"has_forming_1h"`          // True when an unclosed 1h bar exists
	Latest15mDeltaUSDT   float64   `json:"latest_15m_delta_usdt"`   // Net taker volume in latest closed 15m bar (USDT)
	Trend15mDeltaUSDT    []float64 `json:"trend_15m_delta_usdt"`    // Net taker volume of last 3 closed 15m bars (oldest → latest)
	Forming15mDeltaUSDT  float64   `json:"forming_15m_delta_usdt"`  // Net taker volume in current forming 15m bar (USDT)
	Forming15mElapsedPct int       `json:"forming_15m_elapsed_pct"` // Elapsed % of current 15m bar (0-100)
	HasForming15m        bool      `json:"has_forming_15m"`         // True when an unclosed 15m bar exists
}

// LiquidationMapData represents aggregated 24H liquidation heatmap intelligence from ByKaranteli
type LiquidationMapData struct {
	Symbol            string  `json:"symbol"`
	BiasLabel         string  `json:"bias_label"`
	SnapshotPrice     float64 `json:"snapshot_price,omitempty"`
	AsOfUTC           string  `json:"as_of_utc,omitempty"`
	LongTotalUSD      float64 `json:"long_total_usd"`
	ShortTotalUSD     float64 `json:"short_total_usd"`
	NearestAbovePrice float64 `json:"nearest_above_price"`
	NearestAboveDist  float64 `json:"nearest_above_dist"`
	NearestBelowPrice float64 `json:"nearest_below_price"`
	NearestBelowDist  float64 `json:"nearest_below_dist"`
	MaxShortPoolPrice float64 `json:"max_short_pool_price"`
	MaxShortPoolDist  float64 `json:"max_short_pool_dist"`
	MaxShortPoolUSD   float64 `json:"max_short_pool_usd"`
	MaxLongPoolPrice  float64 `json:"max_long_pool_price"`
	MaxLongPoolDist   float64 `json:"max_long_pool_dist"`
	MaxLongPoolUSD    float64 `json:"max_long_pool_usd"`
}

// OptionsExpirySummary summarizes OI walls and Max Pain for a single Deribit expiry.
type OptionsExpirySummary struct {
	ExpiryLabel   string  `json:"expiry_label"`
	DaysToExpiry  float64 `json:"days_to_expiry"`
	TotalOI       float64 `json:"total_oi"`
	CallTotalOI   float64 `json:"call_total_oi"`
	PutTotalOI    float64 `json:"put_total_oi"`
	MaxPain       float64 `json:"max_pain"`
	CallWallPrice float64 `json:"call_wall_price"`
	CallWallOI    float64 `json:"call_wall_oi"`
	CallWallShare float64 `json:"call_wall_share_pct"`
	PutWallPrice  float64 `json:"put_wall_price"`
	PutWallOI     float64 `json:"put_wall_oi"`
	PutWallShare  float64 `json:"put_wall_share_pct"`
}

// OptionsContextData holds Deribit options structure, volatility surface, and estimated GEX for BTC/ETH.
type OptionsContextData struct {
	Currency        string                `json:"currency"` // "BTC" or "ETH"
	AsOfUTC         string                `json:"as_of_utc"`
	SpotPrice       float64               `json:"spot_price"`
	FrontExpiry     *OptionsExpirySummary `json:"front_expiry,omitempty"`
	NextMajorExpiry *OptionsExpirySummary `json:"next_major_expiry,omitempty"`
	ATMIV           float64               `json:"atm_iv_pct,omitempty"`
	DVOL            float64               `json:"dvol_pct,omitempty"`
	DVOLPct90d      float64               `json:"dvol_pct_90d,omitempty"`
	HasDVOLPct90d   bool                  `json:"has_dvol_pct_90d,omitempty"`
	DVOLChange7d    float64               `json:"dvol_change_7d_pt,omitempty"`
	HasDVOLChange7d bool                  `json:"has_dvol_change_7d,omitempty"`
	RV              float64               `json:"rv_pct,omitempty"`
	IVRVRatio       float64               `json:"iv_rv_ratio,omitempty"`
	Call25dIV       float64               `json:"call_25d_iv_pct,omitempty"`
	Put25dIV        float64               `json:"put_25d_iv_pct,omitempty"`
	RR25d           float64               `json:"rr_25d_pct,omitempty"` // Call25dIV - Put25dIV
	Has25dRR        bool                  `json:"has_25d_rr,omitempty"`
	EstNetGEXUSD    float64               `json:"est_net_gex_usd,omitempty"`
	GammaFlipPrice  float64               `json:"gamma_flip_price,omitempty"`
	HasGammaFlip    bool                  `json:"has_gamma_flip,omitempty"`
	GammaPeakPrices []float64             `json:"gamma_peak_prices,omitempty"`
	ZeroOneDTEShare float64               `json:"zero_one_dte_gamma_share_pct,omitempty"`
}

// IntradayData intraday data (3-minute interval)
type IntradayData struct {
	MidPrices   []float64
	EMA20Values []float64
	MACDValues  []float64
	RSI7Values  []float64
	RSI14Values []float64
	Volume      []float64
	ATR14       float64
}

// LongerTermData longer-term data (4-hour timeframe)
type LongerTermData struct {
	EMA20         float64
	EMA50         float64
	ATR3          float64
	ATR14         float64
	CurrentVolume float64
	AverageVolume float64
	MACDValues    []float64
	RSI14Values   []float64
}

// Binance API response structure
type ExchangeInfo struct {
	Symbols []SymbolInfo `json:"symbols"`
}

type SymbolInfo struct {
	Symbol            string `json:"symbol"`
	Status            string `json:"status"`
	BaseAsset         string `json:"baseAsset"`
	QuoteAsset        string `json:"quoteAsset"`
	ContractType      string `json:"contractType"`
	PricePrecision    int    `json:"pricePrecision"`
	QuantityPrecision int    `json:"quantityPrecision"`
}

type Kline struct {
	OpenTime            int64   `json:"openTime"`
	Open                float64 `json:"open"`
	High                float64 `json:"high"`
	Low                 float64 `json:"low"`
	Close               float64 `json:"close"`
	Volume              float64 `json:"volume"`
	CloseTime           int64   `json:"closeTime"`
	QuoteVolume         float64 `json:"quoteVolume"`
	Trades              int     `json:"trades"`
	TakerBuyBaseVolume  float64 `json:"takerBuyBaseVolume"`
	TakerBuyQuoteVolume float64 `json:"takerBuyQuoteVolume"`
}

type KlineResponse []interface{}

type PriceTicker struct {
	Symbol string `json:"symbol"`
	Price  string `json:"price"`
}

type Ticker24hr struct {
	Symbol             string `json:"symbol"`
	PriceChange        string `json:"priceChange"`
	PriceChangePercent string `json:"priceChangePercent"`
	Volume             string `json:"volume"`
	QuoteVolume        string `json:"quoteVolume"`
}

// SymbolFeatures feature data structure
type SymbolFeatures struct {
	Symbol           string    `json:"symbol"`
	Timestamp        time.Time `json:"timestamp"`
	Price            float64   `json:"price"`
	PriceChange15Min float64   `json:"price_change_15min"`
	PriceChange1H    float64   `json:"price_change_1h"`
	PriceChange4H    float64   `json:"price_change_4h"`
	Volume           float64   `json:"volume"`
	VolumeRatio5     float64   `json:"volume_ratio_5"`
	VolumeRatio20    float64   `json:"volume_ratio_20"`
	VolumeTrend      float64   `json:"volume_trend"`
	RSI14            float64   `json:"rsi_14"`
	SMA5             float64   `json:"sma_5"`
	SMA10            float64   `json:"sma_10"`
	SMA20            float64   `json:"sma_20"`
	HighLowRatio     float64   `json:"high_low_ratio"`
	Volatility20     float64   `json:"volatility_20"`
	PositionInRange  float64   `json:"position_in_range"`
}

// Alert alert data structure
type Alert struct {
	Type      string    `json:"type"`
	Symbol    string    `json:"symbol"`
	Value     float64   `json:"value"`
	Threshold float64   `json:"threshold"`
	Message   string    `json:"message"`
	Timestamp time.Time `json:"timestamp"`
}

type Config struct {
	AlertThresholds AlertThresholds `json:"alert_thresholds"`
	UpdateInterval  int             `json:"update_interval"` // seconds
	CleanupConfig   CleanupConfig   `json:"cleanup_config"`
}

type AlertThresholds struct {
	VolumeSpike      float64 `json:"volume_spike"`
	PriceChange15Min float64 `json:"price_change_15min"`
	VolumeTrend      float64 `json:"volume_trend"`
	RSIOverbought    float64 `json:"rsi_overbought"`
	RSIOversold      float64 `json:"rsi_oversold"`
}
type CleanupConfig struct {
	InactiveTimeout   time.Duration `json:"inactive_timeout"`    // Inactive timeout duration
	MinScoreThreshold float64       `json:"min_score_threshold"` // Minimum score threshold
	NoAlertTimeout    time.Duration `json:"no_alert_timeout"`    // No alert timeout duration
	CheckInterval     time.Duration `json:"check_interval"`      // Check interval
}

var config = Config{
	AlertThresholds: AlertThresholds{
		VolumeSpike:      3.0,
		PriceChange15Min: 0.05,
		VolumeTrend:      2.0,
		RSIOverbought:    70,
		RSIOversold:      30,
	},
	CleanupConfig: CleanupConfig{
		InactiveTimeout:   30 * time.Minute,
		MinScoreThreshold: 15.0,
		NoAlertTimeout:    20 * time.Minute,
		CheckInterval:     5 * time.Minute,
	},
	UpdateInterval: 60, // 1 minute
}

// BoxData represents multi-period Donchian channel (box) data
type BoxData struct {
	// Short-term box (72 1h candles = 3 days)
	ShortUpper float64 `json:"short_upper"`
	ShortLower float64 `json:"short_lower"`

	// Mid-term box (240 1h candles = 10 days)
	MidUpper float64 `json:"mid_upper"`
	MidLower float64 `json:"mid_lower"`

	// Long-term box (500 1h candles = ~21 days)
	LongUpper float64 `json:"long_upper"`
	LongLower float64 `json:"long_lower"`

	// Current price position relative to boxes
	CurrentPrice float64 `json:"current_price"`
}

// RegimeLevel represents the ranging classification level
type RegimeLevel string

const (
	RegimeLevelNarrow   RegimeLevel = "narrow"   // 窄幅震荡
	RegimeLevelStandard RegimeLevel = "standard" // 标准震荡
	RegimeLevelWide     RegimeLevel = "wide"     // 宽幅震荡
	RegimeLevelVolatile RegimeLevel = "volatile" // 剧烈震荡
	RegimeLevelTrending RegimeLevel = "trending" // 趋势
)

// BreakoutLevel represents which box level has been broken
type BreakoutLevel string

const (
	BreakoutNone  BreakoutLevel = "none"
	BreakoutShort BreakoutLevel = "short"
	BreakoutMid   BreakoutLevel = "mid"
	BreakoutLong  BreakoutLevel = "long"
)

// GridDirection represents the current grid trading direction bias
type GridDirection string

const (
	GridDirectionNeutral   GridDirection = "neutral"     // 50% buy + 50% sell
	GridDirectionLong      GridDirection = "long"        // 100% buy
	GridDirectionShort     GridDirection = "short"       // 100% sell
	GridDirectionLongBias  GridDirection = "long_bias"   // 70% buy + 30% sell (default)
	GridDirectionShortBias GridDirection = "short_bias"  // 30% buy + 70% sell (default)
)

// GetBuySellRatio returns the buy and sell ratio for this direction
// biasRatio is the ratio for biased directions (default 0.7 means 70%/30%)
func (d GridDirection) GetBuySellRatio(biasRatio float64) (buyRatio, sellRatio float64) {
	if biasRatio <= 0 || biasRatio > 1 {
		biasRatio = 0.7 // Default 70%/30%
	}

	switch d {
	case GridDirectionNeutral:
		return 0.5, 0.5
	case GridDirectionLong:
		return 1.0, 0.0
	case GridDirectionShort:
		return 0.0, 1.0
	case GridDirectionLongBias:
		return biasRatio, 1.0 - biasRatio
	case GridDirectionShortBias:
		return 1.0 - biasRatio, biasRatio
	default:
		return 0.5, 0.5
	}
}
