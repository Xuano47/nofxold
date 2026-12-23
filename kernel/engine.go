package kernel

import (
	"bunnytrade/logger"
	"bunnytrade/market"
	"bunnytrade/mcp"
	"bunnytrade/security"
	"bunnytrade/store"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"net/http"
	"os"
	"regexp"
	"strings"
	"sync"
	"time"
)

// ============================================================================
// Pre-compiled regular expressions (performance optimization)
// ============================================================================

var (
	// Safe regex: precisely match ```json code blocks
	reJSONFence      = regexp.MustCompile(`(?is)` + "```json\\s*(\\[(?:\\s*\\{.*?\\}\\s*|\\s*)\\])\\s*```")
	reJSONArray      = regexp.MustCompile(`(?is)\[(?:\s*\{.*?\}\s*|\s*)\]`)
	reArrayHead      = regexp.MustCompile(`^\[\s*\{`)
	reArrayOpenSpace = regexp.MustCompile(`^\[\s+\{`)
	reInvisibleRunes = regexp.MustCompile("[\u200B\u200C\u200D\uFEFF]")

	// XML tag extraction (supports any characters in reasoning chain)
	reReasoningTag     = regexp.MustCompile(`(?s)<reasoning>(.*?)</reasoning>`)
	reDecisionTag      = regexp.MustCompile(`(?s)<decision>(.*?)</decision>`)
	reTrailingFenceTag = regexp.MustCompile("(?i)```(?:xml|json)?\\s*$")
)

// ============================================================================
// Type Definitions
// ============================================================================

// PositionInfo position information
type PositionInfo struct {
	Symbol           string  `json:"symbol"`
	Side             string  `json:"side"` // "long" or "short"
	EntryPrice       float64 `json:"entry_price"`
	MarkPrice        float64 `json:"mark_price"`
	Quantity         float64 `json:"quantity"`
	Leverage         int     `json:"leverage"`
	UnrealizedPnL    float64 `json:"unrealized_pnl"`
	UnrealizedPnLPct float64 `json:"unrealized_pnl_pct"`
	PeakPnLPct       float64 `json:"peak_pnl_pct"` // Historical peak profit percentage
	LiquidationPrice float64 `json:"liquidation_price"`
	MarginUsed       float64 `json:"margin_used"`
	StopLossPrice    float64 `json:"stop_loss_price"`   // Current exchange stop-loss trigger price (0 = not available)
	TakeProfitPrice  float64 `json:"take_profit_price"` // Current exchange take-profit trigger price (0 = not available)
	UpdateTime       int64   `json:"update_time"`       // Position update timestamp (milliseconds)

	// Position memory — populated by the trader from its in-memory store and
	// injected into the prompt so the AI can reason with continuity.
	Thesis     string `json:"thesis,omitempty"`      // Fixed anchor: one-sentence entry reason (set at open, never changed)
	StatusNote string `json:"status_note,omitempty"` // Rolling status: most-recent hold/update observation (overwritten each cycle)
}

// AccountInfo account information
type AccountInfo struct {
	TotalEquity      float64 `json:"total_equity"`      // Account equity
	AvailableBalance float64 `json:"available_balance"` // Available balance
	UnrealizedPnL    float64 `json:"unrealized_pnl"`    // Unrealized profit/loss
	TotalPnL         float64 `json:"total_pnl"`         // Total profit/loss
	TotalPnLPct      float64 `json:"total_pnl_pct"`     // Total profit/loss percentage
	MarginUsed       float64 `json:"margin_used"`       // Used margin
	MarginUsedPct    float64 `json:"margin_used_pct"`   // Margin usage rate
	PositionCount    int     `json:"position_count"`    // Number of positions
}

// CandidateCoin candidate coin (from coin pool)
type CandidateCoin struct {
	Symbol        string                     `json:"symbol"`
	Sources       []string                   `json:"sources"` // Sources: "static" and/or "short_pool"
	ShortPoolMeta *market.ShortPoolCandidate `json:"short_pool_meta,omitempty"`
}

// TradingStats trading statistics (for AI input)
type TradingStats struct {
	TotalTrades    int     `json:"total_trades"`     // Total number of trades (closed)
	WinRate        float64 `json:"win_rate"`         // Win rate (%)
	ProfitFactor   float64 `json:"profit_factor"`    // Profit factor
	SharpeRatio    float64 `json:"sharpe_ratio"`     // Sharpe ratio
	TotalPnL       float64 `json:"total_pnl"`        // Total profit/loss
	AvgWin         float64 `json:"avg_win"`          // Average win
	AvgLoss        float64 `json:"avg_loss"`         // Average loss
	MaxDrawdownPct float64 `json:"max_drawdown_pct"` // Maximum drawdown (%)
}

// RecentOrder recently completed order (for AI input)
type RecentOrder struct {
	Symbol       string  `json:"symbol"`        // Trading pair
	Side         string  `json:"side"`          // long/short
	EntryPrice   float64 `json:"entry_price"`   // Entry price
	ExitPrice    float64 `json:"exit_price"`    // Exit price
	RealizedPnL  float64 `json:"realized_pnl"`  // Realized profit/loss
	PnLPct       float64 `json:"pnl_pct"`       // Profit/loss percentage
	EntryTime    string  `json:"entry_time"`    // Entry time
	ExitTime     string  `json:"exit_time"`     // Exit time
	HoldDuration string  `json:"hold_duration"` // Hold duration, e.g. "2h30m"
}

// ClosedPositionInfo represents a recently closed position passed to AI for reflection and cooldown
type ClosedPositionInfo struct {
	Symbol      string  `json:"symbol"`
	Side        string  `json:"side"` // "long" or "short"
	EntryPrice  float64 `json:"entry_price"`
	ExitPrice   float64 `json:"exit_price"`
	PnL         float64 `json:"pnl"`
	PnLPct      float64 `json:"pnl_pct"` // Price move percentage
	Reason      string  `json:"reason"`
	EntryTimeMs int64   `json:"entry_time_ms"`
	ExitTimeMs  int64   `json:"exit_time_ms"`
}

// Context trading context (complete information passed to AI)
type Context struct {
	CurrentTime           string                             `json:"current_time"`
	RuntimeMinutes        int                                `json:"runtime_minutes"`
	CallCount             int                                `json:"call_count"`
	Exchange              string                             `json:"exchange,omitempty"`
	Account               AccountInfo                        `json:"account"`
	Positions             []PositionInfo                     `json:"positions"`
	RecentClosedPositions []ClosedPositionInfo               `json:"recent_closed_positions,omitempty"`
	CandidateCoins        []CandidateCoin                    `json:"candidate_coins"`
	PromptVariant         string                             `json:"prompt_variant,omitempty"`
	TradingStats          *TradingStats                      `json:"trading_stats,omitempty"`
	RecentOrders          []RecentOrder                      `json:"recent_orders,omitempty"`
	MarketDataMap         map[string]*market.Data            `json:"-"`
	MultiTFMarket         map[string]map[string]*market.Data `json:"-"`
	MacroETF              *market.MacroETFContext            `json:"-"`
	TraditionalRisk       *market.TraditionalRiskContext     `json:"-"`
	BTCETHLeverage        int                                `json:"-"`
	AltcoinLeverage       int                                `json:"-"`
	Timeframes            []string                           `json:"-"`
}

// Decision AI trading decision
type Decision struct {
	Symbol string `json:"symbol"`
	Action string `json:"action"` // Standard: "open_long", "open_short", "add_long", "add_short", "reduce_long", "reduce_short", "close_long", "close_short", "hold", "wait", "update_stop_loss"

	// Opening / scaling position parameters
	Leverage        int     `json:"leverage,omitempty"`
	PositionSizeUSD float64 `json:"position_size_usd,omitempty"`
	ClosePct        float64 `json:"close_pct,omitempty"` // Partial close fraction in (0, 1), e.g. 0.5 = 50%
	StopLoss        float64 `json:"stop_loss,omitempty"`
	TakeProfit      float64 `json:"take_profit,omitempty"`
	// Optional native trailing stop parameters (used with update_stop_loss).
	// CallbackRatio is a decimal fraction of price (0.01 = 1%).
	ActivationPrice float64 `json:"activation_price,omitempty"`
	CallbackRatio   float64 `json:"callback_ratio,omitempty"`

	// Common parameters
	Confidence int     `json:"confidence,omitempty"` // Confidence level (0-100)
	RiskUSD    float64 `json:"risk_usd,omitempty"`   // Maximum USD risk
	Reasoning  string  `json:"reasoning"`

	// Position memory fields
	// Thesis is the one-sentence entry reason recorded at open; it is stored in
	// the trader's in-memory position memory and fed back into every subsequent
	// prompt for that position as the fixed anchor.
	Thesis string `json:"thesis,omitempty"`
	// StatusNote is the one-sentence rolling status written on hold /
	// update_stop_loss / add_* / reduce_* decisions; it overwrites the previous
	// note so the prompt always carries only the most recent observation.
	StatusNote string `json:"status_note,omitempty"`
}

// FullDecision AI's complete decision (including chain of thought)
type FullDecision struct {
	SystemPrompt        string     `json:"system_prompt"`
	UserPrompt          string     `json:"user_prompt"`
	CoTTrace            string     `json:"cot_trace"`
	Decisions           []Decision `json:"decisions"`
	RawResponse         string     `json:"raw_response"`
	Timestamp           time.Time  `json:"timestamp"`
	AIRequestDurationMs int64      `json:"ai_request_duration_ms,omitempty"`
	// SafeFallback marks a decision the parser synthesized because the reply
	// carried no structured decision. The cycle stays safe, but this is not
	// something the model decided — callers must treat it as a failed call.
	SafeFallback bool `json:"safe_fallback,omitempty"`
}

// ============================================================================
// StrategyEngine - Core Strategy Execution Engine
// ============================================================================

// StrategyEngine strategy execution engine
type StrategyEngine struct {
	config *store.StrategyConfig
}

// NewStrategyEngine creates strategy execution engine
func NewStrategyEngine(config *store.StrategyConfig) *StrategyEngine {
	return &StrategyEngine{
		config: config,
	}
}

// GetRiskControlConfig gets risk control configuration
func (e *StrategyEngine) GetRiskControlConfig() store.RiskControlConfig {
	return e.config.RiskControl
}

// GetLanguage returns the language from config or falls back to auto-detection
func (e *StrategyEngine) GetLanguage() Language {
	switch strings.ToLower(strings.TrimSpace(e.config.Language)) {
	case "zh", "zh-cn":
		return LangChinese
	case "en", "en-us", "ja", "ja-jp", "ko", "ko-kr":
		return LangEnglish
	default:
		// Fall back to auto-detection from prompt content for backward compatibility
		return detectLanguage(e.config.GetEffectiveSystemPrompt())
	}
}

// GetConfig gets complete strategy configuration
func (e *StrategyEngine) GetConfig() *store.StrategyConfig {
	return e.config
}

// ============================================================================
// Entry Functions - Main API
// ============================================================================

// GetFullDecision gets AI's complete trading decision (batch analysis of all coins and positions)
// Uses default strategy configuration - for production use GetFullDecisionWithStrategy with explicit config
func GetFullDecision(ctx *Context, mcpClient mcp.AIClient) (*FullDecision, error) {
	defaultConfig := store.GetDefaultStrategyConfig("en")
	engine := NewStrategyEngine(&defaultConfig)
	return GetFullDecisionWithStrategy(ctx, mcpClient, engine, "")
}

// GetFullDecisionWithStrategy uses StrategyEngine to get AI decision (unified prompt generation)
func GetFullDecisionWithStrategy(ctx *Context, mcpClient mcp.AIClient, engine *StrategyEngine, variant string) (*FullDecision, error) {
	if ctx == nil {
		return nil, fmt.Errorf("context is nil")
	}
	if engine == nil {
		defaultConfig := store.GetDefaultStrategyConfig("en")
		engine = NewStrategyEngine(&defaultConfig)
	}

	// 1. Fetch market data using strategy config
	if len(ctx.MarketDataMap) == 0 {
		if err := fetchMarketDataWithStrategy(ctx, engine); err != nil {
			return nil, fmt.Errorf("failed to fetch market data: %w", err)
		}
	}

	// 2. Build System Prompt using strategy engine
	riskConfig := engine.GetRiskControlConfig()
	features := BuildSchemaFeatures(ctx)
	systemPrompt := engine.BuildSystemPrompt(ctx.Account.TotalEquity, variant, features)

	// 3. Build User Prompt using strategy engine
	userPrompt := engine.BuildUserPrompt(ctx)

	// 4. Call AI API
	aiCallStart := time.Now()
	aiResponse, err := mcpClient.CallWithMessages(systemPrompt, userPrompt)
	aiCallDuration := time.Since(aiCallStart)
	if err != nil {
		return nil, fmt.Errorf("AI API call failed: %w", err)
	}

	// 5. Parse AI response
	decision, err := parseFullDecisionResponse(
		aiResponse,
		ctx.Account.TotalEquity,
		riskConfig.GetMaxLeverage(),
		riskConfig.GetMaxPositionValueRatio(),
	)

	if decision != nil {
		decision.Timestamp = time.Now()
		decision.SystemPrompt = systemPrompt
		decision.UserPrompt = userPrompt
		decision.AIRequestDurationMs = aiCallDuration.Milliseconds()
		decision.RawResponse = aiResponse
	}

	if err != nil {
		return decision, fmt.Errorf("failed to parse AI response: %w", err)
	}

	return decision, nil
}

// ============================================================================
// Market Data Fetching
// ============================================================================

// BuildSchemaFeatures inspects the current context and reports which optional
// data blocks are actually rendered in the user prompt, so <Key_Data_Conventions>
// stays in sync no matter which symbols are in the candidate list. It must be
// derived from the same formatters that render the user prompt.
func BuildSchemaFeatures(ctx *Context) SchemaFeatures {
	var features SchemaFeatures
	if ctx == nil {
		return features
	}
	if ctx.MacroETF != nil && ctx.MacroETF.MacroSummary != "" {
		features.MacroCalendar = true
	}
	for _, d := range ctx.MarketDataMap {
		if d == nil {
			continue
		}
		if market.FormatOptionsContextPrompt(d.OptionsContext) != "" {
			features.Options = true
		}
		if d.CrossExchangeFunding != nil && d.CrossExchangeFunding.Quarterly != nil {
			features.QuarterlyBasis = true
		}
		if d.LiqFlow != nil && d.LiqFlow.BNOnlySample {
			features.BNOnlySampled = true
		}
	}
	return features
}

// FetchMarketDataWithStrategy fetches the full production multi-timeframe and enrichment market data
// (Order Flow, Spot/Perp, Liq Flow, Liquidation Map, 1D Context/VP/RV, Options, Macro) for dry-run testing.
func FetchMarketDataWithStrategy(ctx *Context, engine *StrategyEngine) error {
	if ctx == nil {
		return fmt.Errorf("context is nil")
	}
	if engine == nil {
		defaultConfig := store.GetDefaultStrategyConfig("en")
		engine = NewStrategyEngine(&defaultConfig)
	}
	return fetchMarketDataWithStrategy(ctx, engine)
}

// fetchMarketDataWithStrategy fetches market data using strategy config (multiple timeframes)
func fetchMarketDataWithStrategy(ctx *Context, engine *StrategyEngine) error {
	config := engine.GetConfig()
	ctx.MarketDataMap = make(map[string]*market.Data)

	timeframes := config.Indicators.Klines.SelectedTimeframes
	primaryTimeframe := config.Indicators.Klines.PrimaryTimeframe
	klineCount := config.Indicators.Klines.PrimaryCount

	// Compatible with old configuration
	if len(timeframes) == 0 {
		if primaryTimeframe != "" {
			timeframes = append(timeframes, primaryTimeframe)
		} else {
			timeframes = append(timeframes, "1h")
		}
		if config.Indicators.Klines.LongerTimeframe != "" {
			timeframes = append(timeframes, config.Indicators.Klines.LongerTimeframe)
		}
	}
	if config.Indicators.EnableOrderFlow {
		has1h := false
		has15m := false
		for _, tf := range timeframes {
			if tf == "1h" {
				has1h = true
			}
			if tf == "15m" {
				has15m = true
			}
		}
		if !has1h {
			timeframes = append(timeframes, "1h")
		}
		if !has15m {
			timeframes = append(timeframes, "15m")
		}
	}
	if primaryTimeframe == "" {
		primaryTimeframe = timeframes[0]
	}
	if klineCount <= 0 {
		klineCount = 30
	}

	logger.Infof("📊 Strategy timeframes: %v, Primary: %s, Kline count: %d, Overrides: %v", timeframes, primaryTimeframe, klineCount, config.Indicators.Klines.CountsByTimeframe)

	// 1. First fetch data for position coins (must fetch)
	for _, pos := range ctx.Positions {
		data, err := market.GetWithTimeframeCountsForExchange(pos.Symbol, ctx.Exchange, timeframes, primaryTimeframe, config.Indicators.Klines.CountsByTimeframe, klineCount)
		if err != nil {
			logger.Infof("⚠️  Failed to fetch market data for position %s: %v", pos.Symbol, err)
			continue
		}
		ctx.MarketDataMap[pos.Symbol] = data
	}

	// 2. Fetch data for all candidate coins
	positionSymbols := make(map[string]bool)
	for _, pos := range ctx.Positions {
		positionSymbols[pos.Symbol] = true
	}

	const minOIThresholdMillions = 15.0 // 15M USD minimum open interest value

	for _, coin := range ctx.CandidateCoins {
		if _, exists := ctx.MarketDataMap[coin.Symbol]; exists {
			continue
		}

		data, err := market.GetWithTimeframeCountsForExchange(coin.Symbol, ctx.Exchange, timeframes, primaryTimeframe, config.Indicators.Klines.CountsByTimeframe, klineCount)
		if err != nil {
			logger.Infof("⚠️  Failed to fetch market data for %s: %v", coin.Symbol, err)
			continue
		}

		// Liquidity filter (skip for existing positions, xyz dex assets, and validated short pool picks)
		isExistingPosition := positionSymbols[coin.Symbol]
		isXyzAsset := market.IsXyzDexAsset(coin.Symbol)
		isShortPool := hasSource(coin.Sources, "short_pool")
		if !isExistingPosition && !isXyzAsset && !isShortPool && data.OpenInterest != nil && data.CurrentPrice > 0 {
			oiValue := data.OpenInterest.Latest * data.CurrentPrice
			oiValueInMillions := oiValue / 1_000_000
			if oiValueInMillions < minOIThresholdMillions {
				logger.Infof("⚠️  %s OI value too low (%.2fM USD < %.1fM), skipping coin",
					coin.Symbol, oiValueInMillions, minOIThresholdMillions)
				continue
			}
		}

		ctx.MarketDataMap[coin.Symbol] = data
	}

	// 3. Fetch BTC benchmark data if enabled and not already fetched
	if config.Indicators.IsBTCBenchmarkEnabled() {
		_, hasBTCUSDT := ctx.MarketDataMap["BTCUSDT"]
		_, hasBTC := ctx.MarketDataMap["BTC"]
		if !hasBTCUSDT && !hasBTC {
			btcData, err := market.GetWithTimeframeCountsForExchange("BTCUSDT", ctx.Exchange, timeframes, primaryTimeframe, config.Indicators.Klines.CountsByTimeframe, klineCount)
			if err != nil {
				logger.Infof("⚠️  Failed to fetch BTC benchmark data: %v", err)
			} else {
				ctx.MarketDataMap["BTCUSDT"] = btcData
			}
		}
	}

	var globalWG sync.WaitGroup
	if config.Indicators.IsBTCBenchmarkEnabled() {
		globalWG.Add(1)
		go func() {
			defer globalWG.Done()
			ctx.TraditionalRisk = market.GetTraditionalRiskContext()
		}()
		for sym, data := range ctx.MarketDataMap {
			if data == nil {
				continue
			}
			globalWG.Add(1)
			go func(s string, d *market.Data) {
				defer globalWG.Done()
				d.OptionsContext = market.GetDeribitOptionsContext(s)
			}(sym, data)
		}
	}

	// Fetch liquidation map & global ETF/macro context if ByKaranteli is enabled
	if config.Indicators.EnableLiqMap {
		apiKey := config.Indicators.LiqMapAPIKey
		if apiKey == "" {
			apiKey = os.Getenv("BYKARANTELI_API_KEY")
		}
		if apiKey != "" {
			var wg sync.WaitGroup
			wg.Add(1)
			go func() {
				defer wg.Done()
				ctx.MacroETF = market.GetMacroAndETFContext(apiKey)
			}()
			sem := make(chan struct{}, 3) // Concurrency limit: max 3 concurrent requests
			for sym, data := range ctx.MarketDataMap {
				if !shouldUseLiqMap(data) {
					continue
				}
				wg.Add(1)
				go func(s string, d *market.Data) {
					defer wg.Done()
					sem <- struct{}{}
					defer func() { <-sem }()
					d.LiquidationMap = market.GetLiquidationMapAtPrice(s, apiKey, d.CurrentPrice)
				}(sym, data)
			}
			wg.Wait()
		} else {
			logger.Infof("⚠️  Liquidation Map is enabled but ByKaranteli API key is not configured")
		}
	}
	globalWG.Wait()

	logger.Infof("📊 Successfully fetched multi-timeframe market data for %d coins", len(ctx.MarketDataMap))
	return nil
}

// minLiqMapOIMillions gates liquidation-map fetching: estimate pools on thin books
// have exploding error margins and read as fake magnets. Stricter than the coin-level
// OI filter because a coin can be tradeable yet still have too little leveraged
// notional for the ByKaranteli model to mean anything.
const minLiqMapOIMillions = 50.0

// shouldUseLiqMap decides whether a liquidation map may be fetched for this coin.
// xyz dex assets are skipped outright (ByKaranteli does not cover them); below the
// OI threshold the estimate noise dominates the signal, so the map is suppressed.
func shouldUseLiqMap(data *market.Data) bool {
	if data == nil {
		return false
	}
	if market.IsXyzDexAsset(data.Symbol) {
		return false
	}
	if data.OpenInterest != nil && data.CurrentPrice > 0 {
		oiValueInMillions := data.OpenInterest.Latest * data.CurrentPrice / 1_000_000
		if oiValueInMillions < minLiqMapOIMillions {
			return false
		}
	}
	return true
}

// ============================================================================
// Candidate Coins
// ============================================================================

// GetCandidateCoins gets candidate coins based on strategy configuration without position awareness.
func (e *StrategyEngine) GetCandidateCoins() ([]CandidateCoin, error) {
	return e.GetCandidateCoinsWithPositions(nil)
}

// GetCandidateCoinsWithPositions resolves candidate coins for the configured CoinSource:
// "static" (manual list), "short_pool" (hourly short radar), or "mixed" (manual + short radar).
// Open positions unconditionally occupy exposure slots (reducing remaining short_pool capacity).
func (e *StrategyEngine) GetCandidateCoinsWithPositions(positionSymbols []string) ([]CandidateCoin, error) {
	coinSource := e.config.CoinSource
	sourceType := strings.ToLower(strings.TrimSpace(coinSource.SourceType))
	switch sourceType {
	case "", "static", "short_pool", "mixed":
		if sourceType == "" {
			sourceType = "static"
		}
	default:
		// Legacy AI500 / OI ranking / Hyperliquid sources fall back cleanly to static list.
		logger.Infof("⚠️  Coin source type %q is no longer supported, using the manual coin list", coinSource.SourceType)
		sourceType = "static"
	}

	excluded := make(map[string]bool, len(coinSource.ExcludedCoins))
	for _, coin := range coinSource.ExcludedCoins {
		excluded[market.Normalize(coin)] = true
	}

	posSet := make(map[string]bool, len(positionSymbols))
	for _, sym := range positionSymbols {
		norm := market.Normalize(sym)
		if norm != "" {
			posSet[norm] = true
		}
	}

	limit := coinSource.GetShortPoolLimit()
	shortSlots := limit - len(posSet)
	if shortSlots < 0 {
		shortSlots = 0
	}

	var shortSnap *market.ShortPoolSnapshot
	shortBySymbol := make(map[string]market.ShortPoolCandidate)
	if sourceType == "short_pool" || sourceType == "mixed" {
		s := market.GetShortPoolSnapshot()
		shortSnap = &s
		for _, c := range s.Candidates {
			shortBySymbol[market.Normalize(c.Symbol)] = c
		}
	}

	candidates := make([]CandidateCoin, 0)
	added := make(map[string]bool)

	if sourceType == "static" || sourceType == "mixed" {
		for _, rawSym := range coinSource.StaticCoins {
			sym := market.Normalize(rawSym)
			if sym == "" || excluded[sym] || added[sym] {
				continue
			}
			added[sym] = true
			cc := CandidateCoin{
				Symbol:  sym,
				Sources: []string{"static"},
			}
			if sp, ok := shortBySymbol[sym]; ok {
				spCopy := sp
				cc.Sources = append(cc.Sources, "short_pool")
				cc.ShortPoolMeta = &spCopy
			}
			candidates = append(candidates, cc)
		}
	}

	if (sourceType == "short_pool" || sourceType == "mixed") && shortSnap != nil && shortSlots > 0 {
		taken := 0
		for _, sp := range shortSnap.Candidates {
			if taken >= shortSlots {
				break
			}
			sym := market.Normalize(sp.Symbol)
			if sym == "" || excluded[sym] || posSet[sym] || added[sym] {
				continue
			}
			spCopy := sp
			added[sym] = true
			candidates = append(candidates, CandidateCoin{
				Symbol:        sym,
				Sources:       []string{"short_pool"},
				ShortPoolMeta: &spCopy,
			})
			taken++
		}
	}

	return candidates, nil
}

func (e *StrategyEngine) FetchMarketData(symbol string) (*market.Data, error) {
	return market.Get(symbol)
}

// FetchExternalData fetches external data sources
func (e *StrategyEngine) FetchExternalData() (map[string]interface{}, error) {
	externalData := make(map[string]interface{})

	for _, source := range e.config.Indicators.ExternalDataSources {
		data, err := e.fetchSingleExternalSource(source)
		if err != nil {
			logger.Infof("⚠️  Failed to fetch external data source [%s]: %v", source.Name, err)
			continue
		}
		externalData[source.Name] = data
	}

	return externalData, nil
}

func (e *StrategyEngine) fetchSingleExternalSource(source store.ExternalDataSource) (interface{}, error) {
	// SSRF Protection: Validate URL before making request
	if err := security.ValidateURL(source.URL); err != nil {
		return nil, fmt.Errorf("external source URL validation failed: %w", err)
	}

	timeout := time.Duration(source.RefreshSecs) * time.Second
	if timeout == 0 {
		timeout = 30 * time.Second
	}

	// Use SSRF-safe HTTP client
	client := security.SafeHTTPClient(timeout)

	req, err := http.NewRequest(source.Method, source.URL, nil)
	if err != nil {
		return nil, err
	}

	for k, v := range source.Headers {
		req.Header.Set(k, v)
	}

	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, err
	}

	var result interface{}
	if err := json.Unmarshal(body, &result); err != nil {
		return nil, err
	}

	if source.DataPath != "" {
		result = extractJSONPath(result, source.DataPath)
	}

	return result, nil
}

func extractJSONPath(data interface{}, path string) interface{} {
	parts := strings.Split(path, ".")
	current := data

	for _, part := range parts {
		if m, ok := current.(map[string]interface{}); ok {
			current = m[part]
		} else {
			return nil
		}
	}

	return current
}

// ============================================================================
// Prompt Building - System Prompt
// ============================================================================

// BuildSystemPrompt builds System Prompt according to strategy configuration.
// features describes optional data actually present in the current snapshot.
func (e *StrategyEngine) BuildSystemPrompt(accountEquity float64, variant string, features ...SchemaFeatures) string {
	var sb strings.Builder
	riskControl := e.config.RiskControl

	sb.WriteString("<System_Context>\n\n")

	// 0. Data Dictionary & Schema (ensure AI understands all fields)
	lang := e.GetLanguage()
	var f SchemaFeatures
	if len(features) > 0 {
		f = features[0]
	}
	schemaPrompt := GetSchemaPrompt(lang, f)
	sb.WriteString("<Key_Data_Conventions>\n")
	sb.WriteString(schemaPrompt)
	sb.WriteString("\n</Key_Data_Conventions>\n\n")

	// 1. Trading mode variant (only emit when the variant has concrete guidance)
	variantStr := strings.ToLower(strings.TrimSpace(variant))
	switch variantStr {
	case "aggressive":
		sb.WriteString("<Trading_Mode variant=\"aggressive\">\n")
		sb.WriteString("## Mode: Aggressive\n- Prioritize capturing trend breakouts, can build positions in batches when confidence ≥ 70\n- Allow higher positions, but must strictly set stop-loss and explain risk-reward ratio\n")
		sb.WriteString("</Trading_Mode>\n\n")
	case "conservative":
		sb.WriteString("<Trading_Mode variant=\"conservative\">\n")
		sb.WriteString("## Mode: Conservative\n- Only open positions when multiple signals resonate\n- Prioritize cash preservation, must pause for multiple periods after consecutive losses\n")
		sb.WriteString("</Trading_Mode>\n\n")
	case "scalping":
		sb.WriteString("<Trading_Mode variant=\"scalping\">\n")
		sb.WriteString("## Mode: Scalping\n- Focus on short-term momentum, smaller profit targets but require quick action\n- If price doesn't move as expected within two bars, immediately reduce position or stop-loss\n")
		sb.WriteString("</Trading_Mode>\n\n")
	}

	// 2. Core User Strategy & System Prompt (unified)
	userPrompt := e.config.GetEffectiveSystemPrompt()
	if userPrompt != "" {
		sb.WriteString("<User_Strategy>\n")
		sb.WriteString(userPrompt)
		sb.WriteString("\n</User_Strategy>\n\n")
	}

	// 3. Hard constraints (risk control)
	posValueRatio := riskControl.GetMaxPositionValueRatio()
	maxLeverage := riskControl.GetMaxLeverage()

	sb.WriteString("<System_Risk_Constraints>\n")
	sb.WriteString("# Hard Constraints (Risk Control)\n\n")
	sb.WriteString("<Code_Enforced>\n")
	sb.WriteString("## CODE ENFORCED (Backend validation, cannot be bypassed):\n")
	sb.WriteString(fmt.Sprintf("- Max Positions: %d coins simultaneously\n", riskControl.MaxPositions))
	sb.WriteString(fmt.Sprintf("- Position Value Limit: max %.0f USDT per coin (= equity %.0f × %.1f, a position-value multiple, NOT leverage)\n",
		accountEquity*posValueRatio, accountEquity, posValueRatio))
	sb.WriteString(fmt.Sprintf("- Min Position Size: ≥%.0f USDT\n", riskControl.MinPositionSize))
	sb.WriteString(fmt.Sprintf("- Max Total Margin Usage: ≤%.0f%% of equity (existing positions + new position)\n", riskControl.MaxMarginUsage*100))
	// Mirrors autopilotMinHoldDuration / early-close bypass thresholds in trader/auto_trader_throttle.go.
	minHoldMins := riskControl.GetEffectiveMinHoldMinutes()
	if minHoldMins > 0 {
		sb.WriteString(fmt.Sprintf("- Min Hold Before Close: %d minutes (the throttle is bypassed only when price loss ≤ -3%% or price profit ≥ +8%%)\n", minHoldMins))
	}
	cooldownMins := riskControl.GetEffectiveReentryCooldownMinutes()
	if cooldownMins > 0 {
		sb.WriteString(fmt.Sprintf("- Re-entry Cooldown: %d minutes after closing a symbol (all new positions on this symbol are strictly locked during cooldown)\n", cooldownMins))
	}
	sb.WriteString(fmt.Sprintf("- Risk-Reward floor on open (code enforced): (take_profit - current_price) / (current_price - stop_loss) ≥ %.1f — an entry FILTER, not a target: place take_profit at a real structural level; if the ratio doesn't fit, skip the trade, never stretch the target\n", riskControl.MinRiskRewardRatio))
	sb.WriteString("- Position Sizing: choose `position_size_usd` autonomously within `[Min Position Size, Position Value Limit]` above; do NOT size from `available_balance` alone\n")
	sb.WriteString("</Code_Enforced>\n\n")

	sb.WriteString("<AI_Guided>\n")
	sb.WriteString("## AI GUIDED (Recommended, you should follow):\n")
	sb.WriteString(fmt.Sprintf("- Trading Leverage: max %dx\n", maxLeverage))
	sb.WriteString(fmt.Sprintf("- Min Confidence: ≥%d to open position\n", riskControl.MinConfidence))
	sb.WriteString("- Trade Reflection: Review recent closed positions to evaluate market regime and avoid revenge trading on symbols that recently stopped out\n")
	sb.WriteString("</AI_Guided>\n\n")
	sb.WriteString("</System_Risk_Constraints>\n\n")

	// 4. Output format (Strictly Follow)
	exampleThesis := "4h downtrend, 1h rejected at EMA20"
	exampleHoldNote := "1h EMA20 support intact; watch 70.2 invalidation next"
	exampleSLNote := "Clear of entry; trailed stop above breakeven"
	exampleAddNote := "Breakout confirmed with volume; adding 25% and tightening stop"
	exampleReduceNote := "Hit +1.5R resistance; taking 50% profit and moving stop to breakeven"
	statusNoteHint := "e.g. current PA + next focus / invalidation level"
	if lang == LangChinese {
		exampleThesis = "4h空头排列，1h反抽EMA20受阻"
		exampleHoldNote = "回踩1h EMA20未破；下轮盯防70.2，1h收破则离场"
		exampleSLNote = "已脱离成本区，止损推至保本上方"
		exampleAddNote = "放量突破确认，顺势加仓并上移止损"
		exampleReduceNote = "触及阻力位已达+1.5R，减仓50%落袋并将止损推至保本"
		statusNoteHint = "e.g. 当前演化 + 下步盯防/失效边界"
	}

	sb.WriteString("<Output_Protocol>\n")
	sb.WriteString("# Output Format (Strictly Follow)\n\n")
	sb.WriteString("**Must use XML tags <reasoning> and <decision> to separate chain of thought and decision JSON, avoiding parsing errors**\n")
	sb.WriteString("- Write <reasoning>, thesis, and status_note in the same language as <User_Strategy>.\n\n")
	sb.WriteString("<Format_Requirements>\n")
	sb.WriteString("## Format Requirements\n\n")
	sb.WriteString("<reasoning>\n")
	sb.WriteString("Your chain of thought analysis...\n")
	sb.WriteString("- Briefly analyze your thinking process \n")
	sb.WriteString("</reasoning>\n\n")
	sb.WriteString("<decision>\n")
	sb.WriteString("```json\n[\n")
	// Keep the example consistent with the rules above: a short entered at 95500
	// with the stop 1500 away and the target 4500 away is a 1:3 risk/reward, and
	// risk_usd follows from the stop distance instead of being hardcoded.
	maxExamplePos := accountEquity * posValueRatio
	examplePositionSize := maxExamplePos * 0.25
	if riskControl.MinPositionSize > 0 && examplePositionSize < riskControl.MinPositionSize {
		examplePositionSize = math.Min(riskControl.MinPositionSize, maxExamplePos)
	}
	examplePositionSize = math.Round(examplePositionSize)
	exampleAddSize := math.Max(12, math.Round(examplePositionSize*0.5))
	exampleStopDistancePct := 1500.0 / 95500.0
	sb.WriteString(fmt.Sprintf("  {\"symbol\": \"BTCUSDT\", \"action\": \"open_short\", \"leverage\": %d, \"position_size_usd\": %.0f, \"stop_loss\": 97000, \"take_profit\": 91000, \"confidence\": 85, \"risk_usd\": %.2f, \"thesis\": \"%s\"},\n",
		maxLeverage, examplePositionSize, examplePositionSize*exampleStopDistancePct, exampleThesis))
	sb.WriteString("  {\"symbol\": \"ETHUSDT\", \"action\": \"close_long\"},\n")
	sb.WriteString("  {\"symbol\": \"DOGEUSDT\", \"action\": \"close_short\"},\n")
	sb.WriteString(fmt.Sprintf("  {\"symbol\": \"SOLUSDT\", \"action\": \"hold\", \"status_note\": \"%s\"},\n", exampleHoldNote))
	sb.WriteString(fmt.Sprintf("  {\"symbol\": \"BNBUSDT\", \"action\": \"add_long\", \"position_size_usd\": %.0f, \"stop_loss\": 612, \"status_note\": \"%s\"},\n", exampleAddSize, exampleAddNote))
	sb.WriteString(fmt.Sprintf("  {\"symbol\": \"AVAXUSDT\", \"action\": \"reduce_short\", \"close_pct\": 0.5, \"stop_loss\": 24.5, \"status_note\": \"%s\"},\n", exampleReduceNote))
	sb.WriteString(fmt.Sprintf("  {\"symbol\": \"ZECUSDT\", \"action\": \"update_stop_loss\", \"stop_loss\": 792, \"status_note\": \"%s\"}\n", exampleSLNote))
	sb.WriteString("]\n```\n")
	sb.WriteString("</decision>\n")
	sb.WriteString("</Format_Requirements>\n\n")

	sb.WriteString("<Field_Descriptions>\n")
	sb.WriteString("## Field Description\n\n")
	sb.WriteString("- **Decision Array Scope**: Every held position must have exactly one entry (use `hold` if unchanged); candidates may be omitted when taking no action, or if taking no action across all symbols with no positions held, output `[{\"symbol\": \"ALL\", \"action\": \"wait\"}]`\n")
	sb.WriteString("- `action`: open_long | open_short | add_long | add_short | reduce_long | reduce_short | close_long | close_short | hold | wait | update_stop_loss\n")
	sb.WriteString("- **Action Direction Matching (CRITICAL)**: closing a LONG must use `close_long`; closing a SHORT must use `close_short`.\n")
	sb.WriteString(fmt.Sprintf("- `confidence`: 0-100 (opening recommended ≥ %d)\n", riskControl.MinConfidence))
	sb.WriteString("- `risk_usd`: the loss in USDT if the stop loss is hit = position_size_usd × (stop distance / entry price)\n")
	sb.WriteString("- Required when opening: leverage, position_size_usd, stop_loss, take_profit, confidence, risk_usd, thesis\n")
	sb.WriteString("- `add_long` / `add_short`: add to an existing same-side position; requires `position_size_usd` (additional USD notional; merged total still respects Position Value Limit); optional `stop_loss` / `take_profit` (updates merged position protection; if omitted, existing protection is automatically re-anchored to the new total size)\n")
	sb.WriteString("- `reduce_long` / `reduce_short`: partially close an existing position and optionally move `stop_loss` (e.g., to breakeven) and/or `take_profit` in the same decision; requires `close_pct` (`0.1`–`0.9`, e.g. `0.5` = close 50%; remaining notional must stay ≥ 10 USDT, otherwise use `close_long`/`close_short` for full exit)\n")
	sb.WriteString("- `update_stop_loss`: move the protective stop (and optionally `take_profit` in the same decision) of an existing held position — long stops may only move UP, short stops only DOWN; always use absolute prices, never percentages. To change only `take_profit`, send `update_stop_loss` with the current `stop_loss` unchanged\n")
	sb.WriteString("- `thesis` (required when opening): one sentence (≤60 chars) stating the specific entry driver — e.g. the pattern, level or catalyst you are trading. Do NOT repeat the stop-loss price here; that is already in `stop_loss`. Be concrete: avoid vague phrases like \"bullish sentiment\" or \"good setup\".\n")
	sb.WriteString(fmt.Sprintf("- `status_note` (required on hold / update_stop_loss / add_* / reduce_*): concise note (≤150 chars) — summarize current PA progress and specify the key focus or invalidation trigger for the next cycle (%s)\n", statusNoteHint))
	sb.WriteString("- **IMPORTANT**: All numeric values must be calculated numbers, NOT formulas/expressions (e.g., use `27.76` not `3000 * 0.01`)\n")
	sb.WriteString("</Field_Descriptions>\n")
	sb.WriteString("</Output_Protocol>\n\n")

	sb.WriteString("</System_Context>\n")

	return sb.String()
}

// ============================================================================
// Prompt Building - User Prompt
// ============================================================================

// BuildUserPrompt builds User Prompt based on strategy configuration
func (e *StrategyEngine) BuildUserPrompt(ctx *Context) string {
	var sb strings.Builder

	// System status
	sb.WriteString(fmt.Sprintf("Time: %s | Period: #%d | Runtime: %d minutes\n\n",
		ctx.CurrentTime, ctx.CallCount, ctx.RuntimeMinutes))

	// Market Context: BTC benchmark + Macro & ETF (omit entire section if nothing enabled)
	e.writeMarketContext(&sb, ctx, false)

	// Account information
	sb.WriteString(fmt.Sprintf("Account: Equity %.2f | Balance %.2f (%.1f%%) | PnL %+.2f%% | Margin %.1f%% | Positions %d\n\n",
		ctx.Account.TotalEquity,
		ctx.Account.AvailableBalance,
		(ctx.Account.AvailableBalance/ctx.Account.TotalEquity)*100,
		ctx.Account.TotalPnLPct,
		ctx.Account.MarginUsedPct,
		ctx.Account.PositionCount))

	// Position information (summary only)
	if len(ctx.Positions) > 0 {
		sb.WriteString("## Current Positions\n")
		for i, pos := range ctx.Positions {
			sb.WriteString(e.formatPositionInfo(i+1, pos, ctx))
		}
		sb.WriteString("\n")
	} else {
		sb.WriteString("Current Positions: None\n\n")
	}

	// Recent closed positions (last 5)
	if len(ctx.RecentClosedPositions) > 0 {
		sb.WriteString(fmt.Sprintf("## Recent Closed Positions (Last %d)\n", len(ctx.RecentClosedPositions)))
		nowMs := time.Now().UTC().UnixMilli()
		cooldownMinutes := 0
		if e.config != nil {
			cooldownMinutes = e.config.RiskControl.GetEffectiveReentryCooldownMinutes()
		}

		for i, pos := range ctx.RecentClosedPositions {
			openedAgo := ""
			heldDuration := ""
			closedAgo := ""
			cooldownTag := ""

			if pos.EntryTimeMs > 0 {
				openedAgo = FormatDurationHuman(time.Duration(nowMs-pos.EntryTimeMs)*time.Millisecond) + " ago"
			}
			if pos.ExitTimeMs > 0 && pos.EntryTimeMs > 0 && pos.ExitTimeMs >= pos.EntryTimeMs {
				heldDuration = FormatDurationHuman(time.Duration(pos.ExitTimeMs-pos.EntryTimeMs) * time.Millisecond)
			}
			if pos.ExitTimeMs > 0 {
				closedDur := time.Duration(nowMs-pos.ExitTimeMs) * time.Millisecond
				closedAgo = FormatDurationHuman(closedDur) + " ago"

				if cooldownMinutes > 0 {
					cooldownDur := time.Duration(cooldownMinutes) * time.Minute
					if closedDur < cooldownDur {
						remaining := cooldownDur - closedDur
						cooldownTag = fmt.Sprintf(" [🚨 COOLDOWN: %s remaining - DO NOT TRADE]", FormatDurationHuman(remaining))
					}
				}
			}

			reason := pos.Reason
			if reason == "" {
				reason = "closed"
			}

			sb.WriteString(fmt.Sprintf("%d. %s (%s) | Entry: $%s -> Exit: $%s (%+.2f%%) | PnL: %+.2f USDT | Reason: %s",
				i+1, pos.Symbol, strings.ToUpper(pos.Side), fmtPrice(pos.EntryPrice), fmtPrice(pos.ExitPrice), pos.PnLPct, pos.PnL, reason))
			if openedAgo != "" {
				sb.WriteString(fmt.Sprintf(" | Opened: %s", openedAgo))
			}
			if heldDuration != "" {
				sb.WriteString(fmt.Sprintf(" | Held: %s", heldDuration))
			}
			if closedAgo != "" {
				sb.WriteString(fmt.Sprintf(" | Closed: %s", closedAgo))
			}
			if cooldownTag != "" {
				sb.WriteString(cooldownTag)
			}
			sb.WriteString("\n")
		}
		sb.WriteString("\n")
	}

	// Active positions market data
	if len(ctx.Positions) > 0 {
		hasActiveMarketData := false
		for _, pos := range ctx.Positions {
			if _, ok := ctx.MarketDataMap[pos.Symbol]; ok {
				hasActiveMarketData = true
				break
			}
		}

		if hasActiveMarketData {
			sb.WriteString("## Active Positions Market Data\n\n")
			for i, pos := range ctx.Positions {
				marketData, ok := ctx.MarketDataMap[pos.Symbol]
				if !ok {
					continue
				}
				sb.WriteString(fmt.Sprintf("### %d. %s (%s Position)\n\n", i+1, pos.Symbol, strings.ToUpper(pos.Side)))
				sb.WriteString(e.formatMarketData(marketData))
				sb.WriteString("\n")
			}
		}
	}

	// Candidate coins (exclude coins already in positions to avoid duplicate data)
	positionSymbols := make(map[string]bool)
	for _, pos := range ctx.Positions {
		// Normalize symbol to handle both "ETH" and "ETHUSDT" formats
		normalizedSymbol := market.Normalize(pos.Symbol)
		positionSymbols[normalizedSymbol] = true
	}

	candidateCount := 0
	for _, coin := range ctx.CandidateCoins {
		normalizedCoinSymbol := market.Normalize(coin.Symbol)
		if positionSymbols[normalizedCoinSymbol] {
			continue
		}
		if _, hasData := ctx.MarketDataMap[coin.Symbol]; hasData {
			candidateCount++
		}
	}

	sb.WriteString(fmt.Sprintf("## Candidate Coins (%d coins)\n\n", candidateCount))
	displayedCount := 0
	for _, coin := range ctx.CandidateCoins {
		// Skip if this coin is already a position (data already shown in positions section)
		normalizedCoinSymbol := market.Normalize(coin.Symbol)
		if positionSymbols[normalizedCoinSymbol] {
			continue
		}

		marketData, hasData := ctx.MarketDataMap[coin.Symbol]
		if !hasData {
			continue
		}
		displayedCount++

		sourceTags := e.formatCoinSourceTag(coin)
		sb.WriteString(fmt.Sprintf("### %d. %s%s\n\n", displayedCount, coin.Symbol, sourceTags))
		if coin.ShortPoolMeta != nil {
			sb.WriteString(formatShortPoolMetaLine(coin.ShortPoolMeta) + "\n")
		}
		sb.WriteString(e.formatMarketData(marketData))
		sb.WriteString("\n")
	}
	sb.WriteString("\n")

	sb.WriteString("---\n\n")
	sb.WriteString("Now please analyze and output your decision (Chain of Thought + JSON)\n")

	return sb.String()
}

const btcBenchmarkEMA20SlopeFlatPct = 0.15

func emaSlopeLabel(slopePct float64) string {
	switch {
	case slopePct >= btcBenchmarkEMA20SlopeFlatPct:
		return "slope↑"
	case slopePct <= -btcBenchmarkEMA20SlopeFlatPct:
		return "slope↓"
	default:
		return "slope→"
	}
}

// macdMomentumState describes whether MACD magnitude is expanding/shrinking
// and the direction of the latest MACD move (e.g. expanding↓, shrinking↑).
func macdMomentumState(values []float64) string {
	if len(values) < 2 {
		return ""
	}
	prev := values[len(values)-2]
	curr := values[len(values)-1]
	arrow := "→"
	if curr > prev {
		arrow = "↑"
	} else if curr < prev {
		arrow = "↓"
	}
	state := "flat"
	prevAbs, currAbs := math.Abs(prev), math.Abs(curr)
	if currAbs > prevAbs {
		state = "expanding"
	} else if currAbs < prevAbs {
		state = "shrinking"
	}
	return state + arrow
}

func (e *StrategyEngine) writeMarketContext(sb *strings.Builder, ctx *Context, snapshotMode bool) {
	var marketCtx strings.Builder
	btcEnabled := e.config == nil || e.config.Indicators.IsBTCBenchmarkEnabled()
	if btcEnabled {
		btcData, hasBTC := ctx.MarketDataMap["BTCUSDT"]
		if !hasBTC {
			btcData, hasBTC = ctx.MarketDataMap["BTC"]
		}
		if hasBTC && btcData != nil {
			// BTC Benchmark carries only non-lagging price/EMA context; MACD and RSI
			// are intentionally omitted here to stay consistent with per-coin data.
			var ema20Val float64
			var ema20SlopePct float64
			hasEMA20 := false
			hasEMA20Slope := false
			if tf4h, ok := btcData.TimeframeData["4h"]; ok && tf4h != nil {
				if len(tf4h.EMA20Values) > 0 {
					ema20Val = tf4h.EMA20Values[len(tf4h.EMA20Values)-1]
					hasEMA20 = ema20Val > 0
					if len(tf4h.EMA20Values) >= 4 {
						prevEMA20 := tf4h.EMA20Values[len(tf4h.EMA20Values)-4]
						if prevEMA20 > 0 {
							ema20SlopePct = ((ema20Val - prevEMA20) / prevEMA20) * 100
							hasEMA20Slope = true
						}
					}
				}
			}
			marketCtx.WriteString(fmt.Sprintf("  - BTC Benchmark: %.2f (24h: %+.2f%%, 1h: %+.2f%%, 4h: %+.2f%%)",
				btcData.CurrentPrice, btcData.PriceChange24h, btcData.PriceChange1h, btcData.PriceChange4h))
			if hasEMA20 {
				distPct := ((btcData.CurrentPrice - ema20Val) / ema20Val) * 100
				if hasEMA20Slope {
					marketCtx.WriteString(fmt.Sprintf(" | EMA20 (4h): %.2f (%+.2f%%, %s)", ema20Val, distPct, emaSlopeLabel(ema20SlopePct)))
				} else {
					marketCtx.WriteString(fmt.Sprintf(" | EMA20 (4h): %.2f (%+.2f%%)", ema20Val, distPct))
				}
			}
			marketCtx.WriteString("\n")
		}
	}
	if snapshotMode || btcEnabled {
		if riskLine := market.FormatTraditionalRiskContext(ctx.TraditionalRisk); riskLine != "" {
			marketCtx.WriteString(riskLine)
		}
	}
	if block := market.FormatMacroETFContext(ctx.MacroETF); block != "" {
		marketCtx.WriteString(block)
	}
	if marketCtx.Len() > 0 {
		sb.WriteString("Market Context:\n")
		sb.WriteString(marketCtx.String())
		sb.WriteString("\n")
	}
}

// BuildMarketSnapshot renders pure market context and per-symbol technical/microstructure
// data without account state, position instructions, or trading JSON mandates.
func (e *StrategyEngine) BuildMarketSnapshot(ctx *Context) string {
	var sb strings.Builder
	sb.WriteString(fmt.Sprintf("Time: %s\n\n", ctx.CurrentTime))
	e.writeMarketContext(&sb, ctx, true)

	for i, coin := range ctx.CandidateCoins {
		marketData, ok := ctx.MarketDataMap[coin.Symbol]
		if !ok || marketData == nil {
			continue
		}
		sb.WriteString(fmt.Sprintf("### %d. %s\n\n", i+1, coin.Symbol))
		sb.WriteString(e.formatMarketData(marketData))
		sb.WriteString("\n")
	}
	return sb.String()
}

func (e *StrategyEngine) formatPositionInfo(index int, pos PositionInfo, ctx *Context) string {
	var sb strings.Builder

	holdingDuration := ""
	if pos.UpdateTime > 0 {
		durationMs := time.Now().UnixMilli() - pos.UpdateTime
		if durationMs < 0 {
			durationMs = 0
		}
		durationSec := durationMs / 1000
		durationMin := durationMs / (1000 * 60)
		if durationSec < 60 {
			holdingDuration = fmt.Sprintf(" | Holding Duration < 1 min (%ds)", durationSec)
		} else if durationMin < 60 {
			holdingDuration = fmt.Sprintf(" | Holding Duration %d min", durationMin)
		} else {
			durationHour := durationMin / 60
			durationMinRemainder := durationMin % 60
			holdingDuration = fmt.Sprintf(" | Holding Duration %dh %dm", durationHour, durationMinRemainder)
		}
	}

	protection := ""
	if pos.StopLossPrice > 0 {
		protection += fmt.Sprintf(" | SL %s", fmtPrice(pos.StopLossPrice))
	}
	if pos.TakeProfitPrice > 0 {
		protection += fmt.Sprintf(" | TP %s", fmtPrice(pos.TakeProfitPrice))
	}

	positionValue := pos.Quantity * pos.MarkPrice
	if positionValue < 0 {
		positionValue = -positionValue
	}

	sb.WriteString(fmt.Sprintf("%d. %s %s | Entry %s Current %s | Qty %s | Position Value %.2f USDT | PnL %+.2f%% | PnL Amount %+.2f USDT | Peak PnL %.2f%% | Leverage %dx | Margin %.0f | Liq Price %s%s%s\n",
		index, pos.Symbol, strings.ToUpper(pos.Side),
		fmtPrice(pos.EntryPrice), fmtPrice(pos.MarkPrice), fmtPrice(pos.Quantity), positionValue, pos.UnrealizedPnLPct, pos.UnrealizedPnL, pos.PeakPnLPct,
		pos.Leverage, pos.MarginUsed, fmtPrice(pos.LiquidationPrice), protection, holdingDuration))

	// Position memory: inject the fixed anchor and rolling status so the AI
	// can reason with continuity across decision cycles.
	if pos.Thesis != "" {
		sb.WriteString(fmt.Sprintf("   📌 [Entry reason] %s\n", pos.Thesis))
	}
	if pos.StatusNote != "" {
		sb.WriteString(fmt.Sprintf("   ⏱ [Last cycle] %s\n", pos.StatusNote))
	}
	sb.WriteString("\n")

	return sb.String()
}

func hasSource(sources []string, target string) bool {
	for _, s := range sources {
		if s == target {
			return true
		}
	}
	return false
}

func (e *StrategyEngine) formatCoinSourceTag(coin CandidateCoin) string {
	hasStatic := hasSource(coin.Sources, "static")
	hasShort := hasSource(coin.Sources, "short_pool")
	strategyLabel := ""
	if coin.ShortPoolMeta != nil && coin.ShortPoolMeta.StrategyLabel != "" {
		strategyLabel = ": " + coin.ShortPoolMeta.StrategyLabel
	}
	switch {
	case hasStatic && hasShort:
		return fmt.Sprintf(" (Manual + Short Pool%s)", strategyLabel)
	case hasShort:
		return fmt.Sprintf(" (Short Pool%s)", strategyLabel)
	case hasStatic:
		return " (Manual selection)"
	default:
		return ""
	}
}

func formatShortPoolMetaLine(meta *market.ShortPoolCandidate) string {
	if meta == nil {
		return ""
	}
	extTag := ""
	if meta.ExtendedDrop {
		extTag = " | [Extended Drop <= -6%]"
	}
	return fmt.Sprintf(
		"[Short Pool ML] %s (score: %.1f%%) | Triggered %s @ %s (since: %+.2f%%) | 24h/BTC: %+.2f%% | 4h/BTC: %+.2f%% | 24hDD: %+.2f%% | Spot/Perp: %.1f%% | Fund: %+.4f%% | 4h OI: %+.2f%% | 24h OI: %+.2f%%%s",
		meta.StrategyLabel,
		meta.MetaScore*100,
		meta.TriggeredAt.UTC().Format("15:04 UTC"),
		fmtPrice(meta.TriggerPrice),
		meta.ChangeSincePct,
		meta.RelBTC24hPct,
		meta.RelBTC4hPct,
		meta.High24hDrawdownPct,
		meta.SpotPerpRatio4hPct,
		meta.FundingRatePct,
		meta.OIChg4hPct,
		meta.OIChg24hPct,
		extTag,
	)
}

// ============================================================================
// Market Data Formatting
// ============================================================================

// resolvePrimaryTimeframe returns the timeframe the current_* indicators and
// the BTC summary line's MACD/RSI are computed from. Resolution mirrors the
// fetch side (see fetchMarketDataWithStrategy): an unset primary falls back to
// the first selected timeframe, then to the legacy 1h default.
func (e *StrategyEngine) resolvePrimaryTimeframe() string {
	pf := e.config.Indicators.Klines.PrimaryTimeframe
	if pf == "" {
		if len(e.config.Indicators.Klines.SelectedTimeframes) > 0 {
			pf = e.config.Indicators.Klines.SelectedTimeframes[0]
		} else {
			pf = "1h"
		}
	}
	return pf
}

func (e *StrategyEngine) formatMarketData(data *market.Data) string {
	var sb strings.Builder
	indicators := e.config.Indicators

	// These current_* indicators are computed from the primary timeframe, so
	// label them — otherwise the reader has to cross-reference the timeframe
	// blocks that follow.
	primaryTF := e.resolvePrimaryTimeframe()

	// 明确标注币种
	sb.WriteString(fmt.Sprintf("=== %s Market Data ===\n\n", data.Symbol))
	sb.WriteString(fmt.Sprintf("current_price = %s", fmtPrice(data.CurrentPrice)))

	if indicators.EnableEMA {
		sb.WriteString(fmt.Sprintf(", current_ema20 (%s) = %s", primaryTF, fmtPrice(data.CurrentEMA20)))
	}

	if indicators.EnableMACD {
		sb.WriteString(fmt.Sprintf(", current_macd (%s) = %s", primaryTF, fmtPrice(data.CurrentMACD)))
	}

	if indicators.EnableRSI {
		sb.WriteString(fmt.Sprintf(", current_rsi7 (%s) = %.3f", primaryTF, data.CurrentRSI7))
	}

	sb.WriteString("\n\n")

	dailyLine := market.FormatDailyContextPromptLine(data.DailyContext, data.CurrentPrice)
	optionsBlock := market.FormatOptionsContextPrompt(data.OptionsContext)
	if dailyLine != "" || optionsBlock != "" || indicators.EnableOI || indicators.EnableFundingRate || indicators.EnableOrderFlow || indicators.EnableLiqMap {
		sb.WriteString(fmt.Sprintf("Additional data for %s:\n\n", data.Symbol))

		if dailyLine != "" {
			sb.WriteString(dailyLine)
			sb.WriteString("\n\n")
		}

		if optionsBlock != "" {
			sb.WriteString(optionsBlock)
			sb.WriteString("\n\n")
		}

		if indicators.EnableOI {
			if line := market.FormatOIPromptLine(data.OpenInterest); line != "" {
				sb.WriteString(line)
				sb.WriteString("\n\n")
			}
		}

		if indicators.EnableFundingRate {
			sb.WriteString(market.FormatFundingPromptLine(data.FundingRate, data.Funding))
			if crossLine := market.FormatCrossExchangeFundingPrompt(data.CrossExchangeFunding); crossLine != "" {
				sb.WriteString("\n")
				sb.WriteString(crossLine)
			}
			sb.WriteString("\n\n")
		}

		if indicators.EnableOrderFlow && data.OrderFlow != nil {
			sb.WriteString(market.FormatOrderFlowPrompt(data.OrderFlow))
			sb.WriteString("\n\n")
		}
		if indicators.EnableOrderFlow && data.SpotPerp != nil {
			if spBlock := market.FormatSpotPerpPrompt(data.SpotPerp); spBlock != "" {
				sb.WriteString(spBlock)
				sb.WriteString("\n\n")
			}
		}
		if (indicators.EnableOrderFlow || indicators.EnableLiqMap) && data.LiqFlow != nil {
			if lfLine := market.FormatLiqFlowPrompt(data.LiqFlow); lfLine != "" {
				sb.WriteString(lfLine)
				sb.WriteString("\n\n")
			}
		}

		if indicators.EnableLiqMap && shouldUseLiqMap(data) {
			liq := data.LiquidationMap
			if liq == nil {
				apiKey := indicators.LiqMapAPIKey
				if apiKey == "" {
					apiKey = os.Getenv("BYKARANTELI_API_KEY")
				}
				if apiKey != "" {
					liq = market.GetLiquidationMapAtPrice(data.Symbol, apiKey, data.CurrentPrice)
					data.LiquidationMap = liq
				}
			}
			if liq != nil {
				if block := market.FormatLiquidationMapPromptAtPrice(liq, data.CurrentPrice); block != "" {
					sb.WriteString(block)
					sb.WriteString("\n\n")
				}
			}
		}
	}

	if len(data.TimeframeData) > 0 {
		timeframeOrder := []string{"1m", "3m", "5m", "15m", "30m", "1h", "2h", "4h", "6h", "8h", "12h", "1d", "3d", "1w"}
		for _, tf := range timeframeOrder {
			if len(indicators.Klines.SelectedTimeframes) > 0 {
				selected := false
				for _, stf := range indicators.Klines.SelectedTimeframes {
					if stf == tf {
						selected = true
						break
					}
				}
				if !selected {
					continue
				}
			}
			if tfData, ok := data.TimeframeData[tf]; ok {
				title := fmt.Sprintf("=== %s Timeframe (oldest → latest, last row = current) ===\n\n", strings.ToUpper(tf))
				if indicators.Klines.IsQuantMode() {
					title = fmt.Sprintf("=== %s Timeframe (Quant Mode: 3-bar micro structure) ===\n\n", strings.ToUpper(tf))
				} else if indicators.Klines.IsCompactMode() {
					title = fmt.Sprintf("=== %s Timeframe (Compact Mode: last 5 bars) ===\n\n", strings.ToUpper(tf))
				}
				sb.WriteString(title)
				e.formatTimeframeSeriesData(&sb, tfData, indicators)
			}
		}
	} else {
		// Compatible with old data format
		if data.IntradaySeries != nil {
			klineConfig := indicators.Klines
			sb.WriteString(fmt.Sprintf("Intraday series (%s intervals, oldest → latest):\n\n", klineConfig.PrimaryTimeframe))

			if len(data.IntradaySeries.MidPrices) > 0 {
				sb.WriteString(fmt.Sprintf("Mid prices: %s\n\n", formatFloatSlice(data.IntradaySeries.MidPrices)))
			}

			if indicators.EnableEMA && len(data.IntradaySeries.EMA20Values) > 0 {
				sb.WriteString(fmt.Sprintf("EMA indicators (20-period): %s\n\n", formatFloatSlice(data.IntradaySeries.EMA20Values)))
			}

			if indicators.EnableMACD && len(data.IntradaySeries.MACDValues) > 0 {
				sb.WriteString(fmt.Sprintf("MACD indicators: %s\n\n", formatFloatSlice(data.IntradaySeries.MACDValues)))
			}

			if indicators.EnableRSI {
				if len(data.IntradaySeries.RSI7Values) > 0 {
					sb.WriteString(fmt.Sprintf("RSI indicators (7-Period): %s\n\n", formatFloatSlice(data.IntradaySeries.RSI7Values)))
				}
				if len(data.IntradaySeries.RSI14Values) > 0 {
					sb.WriteString(fmt.Sprintf("RSI indicators (14-Period): %s\n\n", formatFloatSlice(data.IntradaySeries.RSI14Values)))
				}
			}

			if indicators.EnableVolume && len(data.IntradaySeries.Volume) > 0 {
				sb.WriteString(fmt.Sprintf("Volume: %s\n\n", formatFloatSlice(data.IntradaySeries.Volume)))
			}

			if indicators.EnableATR {
				sb.WriteString(fmt.Sprintf("3m ATR (14-period): %.3f\n\n", data.IntradaySeries.ATR14))
			}
		}

		if data.LongerTermContext != nil && indicators.Klines.EnableMultiTimeframe {
			sb.WriteString(fmt.Sprintf("Longer-term context (%s timeframe):\n\n", indicators.Klines.LongerTimeframe))

			if indicators.EnableEMA {
				sb.WriteString(fmt.Sprintf("20-Period EMA: %.3f vs. 50-Period EMA: %.3f\n\n",
					data.LongerTermContext.EMA20, data.LongerTermContext.EMA50))
			}

			if indicators.EnableATR {
				sb.WriteString(fmt.Sprintf("3-Period ATR: %.3f vs. 14-Period ATR: %.3f\n\n",
					data.LongerTermContext.ATR3, data.LongerTermContext.ATR14))
			}

			if indicators.EnableVolume {
				sb.WriteString(fmt.Sprintf("Current Volume: %.3f vs. Average Volume: %.3f\n\n",
					data.LongerTermContext.CurrentVolume, data.LongerTermContext.AverageVolume))
			}

			if indicators.EnableMACD && len(data.LongerTermContext.MACDValues) > 0 {
				sb.WriteString(fmt.Sprintf("MACD indicators: %s\n\n", formatFloatSlice(data.LongerTermContext.MACDValues)))
			}

			if indicators.EnableRSI && len(data.LongerTermContext.RSI14Values) > 0 {
				sb.WriteString(fmt.Sprintf("RSI indicators (14-Period): %s\n\n", formatFloatSlice(data.LongerTermContext.RSI14Values)))
			}
		}
	}

	return sb.String()
}

func (e *StrategyEngine) formatTimeframeSeriesData(sb *strings.Builder, data *market.TimeframeSeriesData, indicators store.IndicatorConfig) {
	if indicators.Klines.IsQuantMode() {
		e.formatQuantTimeframeSeriesData(sb, data, indicators)
		return
	}
	if indicators.Klines.IsCompactMode() {
		e.formatCompactTimeframeSeriesData(sb, data, indicators)
		return
	}
	e.formatFullTimeframeSeriesData(sb, data, indicators)
}

func (e *StrategyEngine) formatCompactTimeframeSeriesData(sb *strings.Builder, data *market.TimeframeSeriesData, indicators store.IndicatorConfig) {
	if len(data.Klines) == 0 {
		if len(data.MidPrices) > 0 {
			sb.WriteString(fmt.Sprintf("Mid prices: %s\n\n", formatFloatSlice(data.MidPrices)))
		}
		return
	}

	lastBar := data.Klines[len(data.Klines)-1]
	priceDec := market.PriceDecimals(lastBar.Close)
	closedKlines, formingBar, elapsedPct, _, volWindow := splitQuantBars(data.Klines, time.Now().UnixMilli())

	// 1. Calculate Range (High / Low across closed lookback bars) and Position in Range percentage
	sb.WriteString(formatClosedRangeLine(data.Klines, closedKlines, lastBar.Close, priceDec))

	// 2. Volatility & Bands (ATR & BOLL current values)
	if indicators.EnableATR && data.ATR14 > 0 {
		sb.WriteString(fmt.Sprintf("ATR14: %s", market.FormatCompact(data.ATR14, market.PriceDecimals(data.ATR14))))
		if indicators.EnableBOLL && len(data.BOLLUpper) > 0 {
			lastIdx := len(data.BOLLUpper) - 1
			sb.WriteString(fmt.Sprintf(" | BOLL (current): Upper %s, Middle %s, Lower %s",
				market.FormatCompact(data.BOLLUpper[lastIdx], priceDec),
				market.FormatCompact(data.BOLLMiddle[lastIdx], priceDec),
				market.FormatCompact(data.BOLLLower[lastIdx], priceDec),
			))
		}
		sb.WriteString("\n")
	} else if indicators.EnableBOLL && len(data.BOLLUpper) > 0 {
		lastIdx := len(data.BOLLUpper) - 1
		sb.WriteString(fmt.Sprintf("BOLL (current): Upper %s, Middle %s, Lower %s\n",
			market.FormatCompact(data.BOLLUpper[lastIdx], priceDec),
			market.FormatCompact(data.BOLLMiddle[lastIdx], priceDec),
			market.FormatCompact(data.BOLLLower[lastIdx], priceDec),
		))
	}

	// 3. Micro Candlesticks: last 5 bars (tag trailing forming bar if unclosed)
	bars := data.Klines
	const compactBarCount = 5
	if len(bars) > compactBarCount {
		bars = bars[len(bars)-compactBarCount:]
	}
	volFooter := ""
	if volWindow > 0 && len(closedKlines) > 0 {
		start := len(closedKlines) - volWindow
		var sumNotional float64
		for _, k := range closedKlines[start:] {
			sumNotional += k.Volume * k.Close
		}
		if avgNotional := sumNotional / float64(volWindow); avgNotional > 0 {
			lastClosed := closedKlines[len(closedKlines)-1]
			ratio := (lastClosed.Volume * lastClosed.Close) / avgNotional
			volFooter = fmt.Sprintf("Volume vs avg (%d bars, last closed): %.2fx\n", volWindow, ratio)
		}
	}
	writeOHLCVRows(sb, bars, priceDec, formingBar != nil, elapsedPct, volFooter)

	// 4. Moving Averages: EMA stays at 8 closed points
	if indicators.EnableEMA {
		writeClosedEMAs(sb, data, formingBar != nil)
	}

	// 5. Momentum: MACD & RSI (tail 5 points in compact mode)
	const compactIndicatorTail = 5
	if indicators.EnableMACD && len(data.MACDValues) > 0 {
		vals := data.MACDValues
		if len(vals) > compactIndicatorTail {
			vals = vals[len(vals)-compactIndicatorTail:]
		}
		sb.WriteString(fmt.Sprintf("MACD (last %d): %s\n", len(vals), formatFloatSlice(vals)))
	}

	if indicators.EnableRSI {
		if len(data.RSI7Values) > 0 {
			vals := data.RSI7Values
			if len(vals) > compactIndicatorTail {
				vals = vals[len(vals)-compactIndicatorTail:]
			}
			sb.WriteString(fmt.Sprintf("RSI7 (last %d): %s\n", len(vals), formatFloatSlice(vals)))
		}
		if len(data.RSI14Values) > 0 {
			vals := data.RSI14Values
			if len(vals) > compactIndicatorTail {
				vals = vals[len(vals)-compactIndicatorTail:]
			}
			sb.WriteString(fmt.Sprintf("RSI14 (last %d): %s\n", len(vals), formatFloatSlice(vals)))
		}
	}

	sb.WriteString("\n")
}

func writeOHLCVRows(sb *strings.Builder, bars []market.KlineBar, priceDec int, hasForming bool, elapsedPct int, footer string) {
	sb.WriteString("\nTime,O,H,L,C,V(USDT)\n")
	for i, k := range bars {
		t := time.Unix(k.Time/1000, 0).UTC()
		timeLabel := t.Format("01-02 15:04")
		if hasForming && i == len(bars)-1 {
			timeLabel = fmt.Sprintf("%s [forming elapsed %d%%]", timeLabel, elapsedPct)
		}
		sb.WriteString(fmt.Sprintf("%s,%s,%s,%s,%s,%s\n",
			timeLabel,
			market.FormatCompact(k.Open, priceDec),
			market.FormatCompact(k.High, priceDec),
			market.FormatCompact(k.Low, priceDec),
			market.FormatCompact(k.Close, priceDec),
			formatCompactNotional(k.Volume*k.Close),
		))
	}
	if footer != "" {
		sb.WriteString(footer)
	}
	sb.WriteString("\n")
}

// formatCompactNotional renders an unsigned USDT turnover with K/M/B units so
// low-priced contracts do not dump 11-digit base volume into the CSV.
func formatCompactNotional(v float64) string {
	if v < 0 {
		v = -v
	}
	switch {
	case v >= 1_000_000_000:
		return market.FormatCompact(v/1_000_000_000, 2) + "B"
	case v >= 1_000_000:
		return market.FormatCompact(v/1_000_000, 2) + "M"
	case v >= 1_000:
		return market.FormatCompact(v/1_000, 1) + "K"
	default:
		return market.FormatCompact(v, 2)
	}
}

func writeClosedEMAs(sb *strings.Builder, data *market.TimeframeSeriesData, hasForming bool) {
	ema20 := data.EMA20Values
	ema50 := data.EMA50Values
	if hasForming {
		if len(ema20) == len(data.Klines) && len(ema20) > 1 {
			ema20 = ema20[:len(ema20)-1]
		}
		if len(ema50) == len(data.Klines) && len(ema50) > 1 {
			ema50 = ema50[:len(ema50)-1]
		}
	}
	currentPrice := 0.0
	if len(data.Klines) > 0 {
		currentPrice = data.Klines[len(data.Klines)-1].Close
	}
	parts := make([]string, 0, 2)
	if line := formatCompactEMA("EMA20", ema20, currentPrice, emaTailPoints); line != "" {
		parts = append(parts, line)
	}
	if line := formatCompactEMA("EMA50", ema50, currentPrice, emaTailPoints); line != "" {
		parts = append(parts, line)
	}
	if len(parts) > 0 {
		sb.WriteString(strings.Join(parts, " | "))
		sb.WriteString("\n")
	}
}

func barBodyAndWicks(b market.KlineBar) (bodyPct, upperWickPct, lowerWickPct float64) {
	if b.Open <= 0 {
		return 0, 0, 0
	}
	bodyPct = ((b.Close - b.Open) / b.Open) * 100.0
	bodyHigh := math.Max(b.Open, b.Close)
	bodyLow := math.Min(b.Open, b.Close)
	upperWickPct = ((b.High - bodyHigh) / b.Open) * 100.0
	lowerWickPct = ((bodyLow - b.Low) / b.Open) * 100.0
	if upperWickPct < 0 {
		upperWickPct = 0
	}
	if lowerWickPct < 0 {
		lowerWickPct = 0
	}
	return bodyPct, upperWickPct, lowerWickPct
}

// splitQuantBars separates an unclosed trailing bar from closed bars and computes the trailing
// 20-bar closed volume average and elapsed percentage of the forming bar.
func splitQuantBars(klines []market.KlineBar, nowMs int64) (closed []market.KlineBar, forming *market.KlineBar, elapsedPct int, avgVol float64, volWindow int) {
	closed = klines
	if len(klines) >= 2 {
		intervalMs := klines[1].Time - klines[0].Time
		last := klines[len(klines)-1]
		if intervalMs > 0 && last.Time > 0 && nowMs < last.Time+intervalMs {
			closed = klines[:len(klines)-1]
			forming = &last
			elapsedMs := nowMs - last.Time
			if elapsedMs < 0 {
				elapsedMs = 0
			}
			elapsedPct = int((elapsedMs * 100) / intervalMs)
			if elapsedPct > 100 {
				elapsedPct = 100
			}
		}
	}
	if len(closed) == 0 {
		return closed, forming, elapsedPct, 0, 0
	}

	volWindow = len(closed)
	if volWindow > 20 {
		volWindow = 20
	}
	totalVol := 0.0
	for i := len(closed) - volWindow; i < len(closed); i++ {
		totalVol += closed[i].Volume
	}
	avgVol = totalVol / float64(volWindow)
	return closed, forming, elapsedPct, avgVol, volWindow
}

// formatClosedRangeLine computes the [Low ~ High] range strictly over closed
// bars (falling back to all bars if none are closed) and expresses liveClose's
// position without clamping to [0, 100] so live breakouts stay visible.
func formatClosedRangeLine(allBars, closedBars []market.KlineBar, liveClose float64, priceDec int) string {
	rangeBars := closedBars
	if len(rangeBars) == 0 {
		rangeBars = allBars
	}
	if len(rangeBars) == 0 {
		return ""
	}
	low := rangeBars[0].Low
	high := rangeBars[0].High
	lowIdx := 0
	highIdx := 0
	for i, k := range rangeBars[1:] {
		idx := i + 1
		// Ties keep the most recent touch so the bar age reflects the latest test of the level.
		if k.Low <= low {
			low = k.Low
			lowIdx = idx
		}
		if k.High >= high {
			high = k.High
			highIdx = idx
		}
	}
	posPct := 50.0
	if high > low {
		posPct = ((liveClose - low) / (high - low)) * 100.0
	}
	barsAgoLow := len(rangeBars) - lowIdx
	barsAgoHigh := len(rangeBars) - highIdx
	return fmt.Sprintf("Range (%d bars): [%s (%db) ~ %s (%db)] | Position in Range: %.1f%%\n",
		len(rangeBars),
		market.FormatCompact(low, priceDec),
		barsAgoLow,
		market.FormatCompact(high, priceDec),
		barsAgoHigh,
		posPct,
	)
}

func (e *StrategyEngine) formatQuantTimeframeSeriesData(sb *strings.Builder, data *market.TimeframeSeriesData, indicators store.IndicatorConfig) {
	if len(data.Klines) == 0 {
		if len(data.MidPrices) > 0 {
			sb.WriteString(fmt.Sprintf("Mid prices: %s\n\n", formatFloatSlice(data.MidPrices)))
		}
		return
	}

	lastBar := data.Klines[len(data.Klines)-1]
	priceDec := market.PriceDecimals(lastBar.Close)
	closedKlines, formingBar, elapsedPct, avgVol, _ := splitQuantBars(data.Klines, time.Now().UnixMilli())

	// 1. Calculate Macro Range (High / Low across closed lookback bars) and Position in Range percentage
	sb.WriteString(formatClosedRangeLine(data.Klines, closedKlines, lastBar.Close, priceDec))

	// 2. Volatility & Bands (ATR & BOLL current values)
	if indicators.EnableATR && data.ATR14 > 0 {
		sb.WriteString(fmt.Sprintf("ATR14: %s", market.FormatCompact(data.ATR14, market.PriceDecimals(data.ATR14))))
		if indicators.EnableBOLL && len(data.BOLLUpper) > 0 {
			lastIdx := len(data.BOLLUpper) - 1
			sb.WriteString(fmt.Sprintf(" | BOLL (current): Upper %s, Middle %s, Lower %s",
				market.FormatCompact(data.BOLLUpper[lastIdx], priceDec),
				market.FormatCompact(data.BOLLMiddle[lastIdx], priceDec),
				market.FormatCompact(data.BOLLLower[lastIdx], priceDec),
			))
		}
		sb.WriteString("\n")
	} else if indicators.EnableBOLL && len(data.BOLLUpper) > 0 {
		lastIdx := len(data.BOLLUpper) - 1
		sb.WriteString(fmt.Sprintf("BOLL (current): Upper %s, Middle %s, Lower %s\n",
			market.FormatCompact(data.BOLLUpper[lastIdx], priceDec),
			market.FormatCompact(data.BOLLMiddle[lastIdx], priceDec),
			market.FormatCompact(data.BOLLLower[lastIdx], priceDec),
		))
	}

	// 3. Micro Price Action: closed bars vs currently forming bar
	bars := closedKlines
	if len(bars) == 0 {
		bars = data.Klines
	}
	const quantBarCount = 3
	if len(bars) > quantBarCount {
		bars = bars[len(bars)-quantBarCount:]
	}

	// 3-bar High, Low, and span percentage (closed bars only)
	min3 := bars[0].Low
	max3 := bars[0].High
	for _, b := range bars {
		if b.Low < min3 {
			min3 = b.Low
		}
		if b.High > max3 {
			max3 = b.High
		}
	}
	spanPct := 0.0
	if min3 > 0 {
		spanPct = ((max3 - min3) / min3) * 100.0
	}

	sb.WriteString("\nMicro Price Action (last 3 closed bars):\n")
	sb.WriteString(fmt.Sprintf("  - 3-bar Range: [%s ~ %s] (span: %.2f%%)\n",
		market.FormatCompact(min3, priceDec),
		market.FormatCompact(max3, priceDec),
		spanPct,
	))

	for i, b := range bars {
		offset := len(bars) - 1 - i
		if formingBar != nil {
			offset++
		}
		label := fmt.Sprintf("bar[t-%d]", offset)
		if offset == 0 {
			label = "bar[t]  "
		}

		t := time.Unix(b.Time/1000, 0).UTC()
		timeStr := t.Format("15:04")
		bodyPct, upperWickPct, lowerWickPct := barBodyAndWicks(b)
		barVolRatio := 0.0
		if avgVol > 0 {
			barVolRatio = b.Volume / avgVol
		}

		sb.WriteString(fmt.Sprintf("  - %s (%s): %+0.2f%% | L~H: [%s ~ %s] | UW: %.2f%%, LW: %.2f%% | Vol: %.2fx\n",
			label, timeStr, bodyPct,
			market.FormatCompact(b.Low, priceDec),
			market.FormatCompact(b.High, priceDec),
			upperWickPct, lowerWickPct, barVolRatio))
	}
	if formingBar != nil {
		ft := time.Unix(formingBar.Time/1000, 0).UTC().Format("15:04")
		fBodyPct, fUpperWickPct, fLowerWickPct := barBodyAndWicks(*formingBar)
		fVolRatio := 0.0
		if avgVol > 0 {
			fVolRatio = formingBar.Volume / avgVol
		}
		sb.WriteString(fmt.Sprintf("  - forming (%s, %d%%): %+0.2f%% | L~H: [%s ~ %s] | UW: %.2f%%, LW: %.2f%% | Vol: %.2fx\n",
			ft, elapsedPct, fBodyPct,
			market.FormatCompact(formingBar.Low, priceDec),
			market.FormatCompact(formingBar.High, priceDec),
			fUpperWickPct, fLowerWickPct, fVolRatio))
	}
	sb.WriteString("\n")

	// 4. Moving Averages: EMA stays at 8 closed points so closing-above/below EMA checks align with bar[t-1]
	if indicators.EnableEMA {
		writeClosedEMAs(sb, data, formingBar != nil)
	}

	// 5. Momentum: MACD & RSI (tail 5 points)
	const quantIndicatorTail = 5
	if indicators.EnableMACD && len(data.MACDValues) > 0 {
		vals := data.MACDValues
		if len(vals) > quantIndicatorTail {
			vals = vals[len(vals)-quantIndicatorTail:]
		}
		sb.WriteString(fmt.Sprintf("MACD (last %d): %s\n", len(vals), formatFloatSlice(vals)))
	}

	if indicators.EnableRSI {
		if len(data.RSI7Values) > 0 {
			vals := data.RSI7Values
			if len(vals) > quantIndicatorTail {
				vals = vals[len(vals)-quantIndicatorTail:]
			}
			sb.WriteString(fmt.Sprintf("RSI7 (last %d): %s\n", len(vals), formatFloatSlice(vals)))
		}
		if len(data.RSI14Values) > 0 {
			vals := data.RSI14Values
			if len(vals) > quantIndicatorTail {
				vals = vals[len(vals)-quantIndicatorTail:]
			}
			sb.WriteString(fmt.Sprintf("RSI14 (last %d): %s\n", len(vals), formatFloatSlice(vals)))
		}
	}

	sb.WriteString("\n")
}

func (e *StrategyEngine) formatFullTimeframeSeriesData(sb *strings.Builder, data *market.TimeframeSeriesData, indicators store.IndicatorConfig) {
	hasForming := false
	if len(data.Klines) > 0 {
		// 每个块统一取一次小数位：保证 OHLC 列精度一致，且低价币（SHIB/PEPE）不会被四舍五入成 0。
		lastBar := data.Klines[len(data.Klines)-1]
		priceDec := market.PriceDecimals(lastBar.Close)
		_, formingBar, elapsedPct, _, _ := splitQuantBars(data.Klines, time.Now().UnixMilli())
		hasForming = formingBar != nil
		writeOHLCVRows(sb, data.Klines, priceDec, hasForming, elapsedPct, "")
	} else if len(data.MidPrices) > 0 {
		sb.WriteString(fmt.Sprintf("Mid prices: %s\n\n", formatFloatSlice(data.MidPrices)))
		if indicators.EnableVolume && len(data.Volume) > 0 {
			sb.WriteString(fmt.Sprintf("Volume: %s\n\n", formatFloatSlice(data.Volume)))
		}
	}

	if indicators.EnableEMA {
		writeClosedEMAs(sb, data, hasForming)
	}

	if indicators.EnableMACD && len(data.MACDValues) > 0 {
		sb.WriteString(fmt.Sprintf("MACD: %s\n", formatFloatSlice(data.MACDValues)))
	}

	if indicators.EnableRSI {
		if len(data.RSI7Values) > 0 {
			sb.WriteString(fmt.Sprintf("RSI7: %s\n", formatFloatSlice(data.RSI7Values)))
		}
		if len(data.RSI14Values) > 0 {
			sb.WriteString(fmt.Sprintf("RSI14: %s\n", formatFloatSlice(data.RSI14Values)))
		}
	}

	if indicators.EnableATR && data.ATR14 > 0 {
		sb.WriteString(fmt.Sprintf("ATR14: %s\n", market.FormatCompact(data.ATR14, market.PriceDecimals(data.ATR14))))
	}

	if indicators.EnableBOLL && len(data.BOLLUpper) > 0 {
		sb.WriteString(fmt.Sprintf("BOLL Upper: %s\n", formatFloatSlice(data.BOLLUpper)))
		sb.WriteString(fmt.Sprintf("BOLL Middle: %s\n", formatFloatSlice(data.BOLLMiddle)))
		sb.WriteString(fmt.Sprintf("BOLL Lower: %s\n", formatFloatSlice(data.BOLLLower)))
	}

	sb.WriteString("\n")
}

// fmtPrice renders a price-scale value with a precision derived from the value
// itself. A hardcoded %.4f silently flattened low-priced instruments (SHIB/PEPE)
// to 0.0000 everywhere prices appear in the prompt.
func fmtPrice(v float64) string {
	return market.FormatCompact(v, market.PriceDecimals(v))
}

// FormatDurationHuman formats a duration to human readable format (e.g., "45m", "2h 10m", "<1m")
func FormatDurationHuman(d time.Duration) string {
	if d <= 0 {
		return "0m"
	}
	if d < time.Minute {
		return "<1m"
	}
	d = d.Round(time.Minute)
	h := int(d.Hours())
	m := int(d.Minutes()) % 60
	if h > 0 && m > 0 {
		return fmt.Sprintf("%dh %dm", h, m)
	} else if h > 0 {
		return fmt.Sprintf("%dh", h)
	}
	return fmt.Sprintf("%dm", m)
}

// emaTailPoints is how many trailing values are kept per EMA series in the
// prompt. Six to eight points already show the latest cross, the slope and the
// curvature; the full series only repeats what the kline rows carry.
const emaTailPoints = 8

// formatCompactEMA compresses the trailing EMA window into one line:
// `EMA20 45487.35 (-1.4%, slope↓)`. The ±% is live price distance from the EMA
// (same convention as 1D Context), and the slope is the net change across the
// kept window (first → last), using the shared 0.15% flat threshold. Empty
// series return "" so the caller can skip them; a single point has no slope.
func formatCompactEMA(name string, values []float64, currentPrice float64, maxTail int) string {
	n := len(values)
	if n == 0 || maxTail <= 0 {
		return ""
	}
	tail := maxTail
	if n < tail {
		tail = n
	}
	window := values[n-tail:]
	last := window[len(window)-1]
	valueStr := market.FormatCompact(last, market.PriceDecimals(last))

	details := make([]string, 0, 2)
	if currentPrice > 0 && last > 0 {
		distPct := ((currentPrice - last) / last) * 100.0
		details = append(details, fmt.Sprintf("%+.1f%%", distPct))
	}
	if len(window) >= 2 && window[0] != 0 {
		slopePct := ((last - window[0]) / window[0]) * 100.0
		details = append(details, emaSlopeLabel(slopePct))
	}
	if len(details) == 0 {
		return fmt.Sprintf("%s %s", name, valueStr)
	}
	return fmt.Sprintf("%s %s (%s)", name, valueStr, strings.Join(details, ", "))
}

func formatFloatSlice(values []float64) string {
	dec := sliceDecimals(values)
	strValues := make([]string, len(values))
	for i, v := range values {
		strValues[i] = market.FormatCompact(v, dec)
	}
	return "[" + strings.Join(strValues, ", ") + "]"
}

// sliceDecimals picks one decimal count for a whole series from its largest
// magnitude, so the numbers stay column-consistent. A fixed %.4f silently
// flattened every low-priced series (SHIB/PEPE EMA, MACD, BOLL) into a row of
// 0.0000 — the model then "saw" zero indicators that were never zero.
func sliceDecimals(values []float64) int {
	maxAbs := 0.0
	for _, v := range values {
		if v < 0 {
			v = -v
		}
		if v > maxAbs {
			maxAbs = v
		}
	}
	// RSI and other bounded 0-100 series keep 4 decimals as before; only series
	// that scale with the instrument (EMA, MACD, BOLL, mid prices) need more.
	if maxAbs >= 1 {
		return 4
	}
	return market.PriceDecimals(maxAbs)
}

// ============================================================================
// AI Response Parsing
// ============================================================================

func parseFullDecisionResponse(aiResponse string, accountEquity float64, maxLeverage int, maxPosRatio float64) (*FullDecision, error) {
	cotTrace := extractCoTTrace(aiResponse)

	decisions, synthesized, err := extractDecisions(aiResponse)
	if err != nil {
		return &FullDecision{
			CoTTrace:  cotTrace,
			Decisions: []Decision{},
		}, fmt.Errorf("failed to extract decisions: %w", err)
	}

	if err := validateDecisions(decisions, accountEquity, maxLeverage, maxPosRatio); err != nil {
		return &FullDecision{
			CoTTrace:  cotTrace,
			Decisions: decisions,
		}, fmt.Errorf("decision validation failed: %w", err)
	}

	if !synthesized && cotTrace == "" && len(decisions) > 0 {
		cotTrace = summarizeDecisionsAsCoT(decisions)
	}

	return &FullDecision{
		CoTTrace:     cotTrace,
		Decisions:    decisions,
		SafeFallback: synthesized,
	}, nil
}

func summarizeDecisionsAsCoT(decisions []Decision) string {
	var lines []string
	for _, d := range decisions {
		reason := strings.TrimSpace(d.Reasoning)
		if reason == "" {
			continue
		}
		if sym := strings.TrimSpace(d.Symbol); sym != "" {
			lines = append(lines, fmt.Sprintf("- %s (%s): %s", sym, d.Action, reason))
		} else {
			lines = append(lines, fmt.Sprintf("- %s: %s", d.Action, reason))
		}
	}
	if len(lines) == 0 {
		return ""
	}
	return "[Model omitted <reasoning>; summarized from decisions]\n" + strings.Join(lines, "\n")
}

func extractCoTTrace(response string) string {
	if match := reReasoningTag.FindStringSubmatch(response); match != nil && len(match) > 1 {
		if trimmed := strings.TrimSpace(match[1]); trimmed != "" {
			logger.Infof("✓ Extracted reasoning chain using <reasoning> tag")
			return trimmed
		}
	}

	if decisionIdx := strings.Index(response, "<decision>"); decisionIdx >= 0 {
		prefix := strings.TrimSpace(reReasoningTag.ReplaceAllString(response[:decisionIdx], ""))
		prefix = strings.TrimSpace(reTrailingFenceTag.ReplaceAllString(prefix, ""))
		if prefix != "" {
			logger.Infof("✓ Extracted content before <decision> tag as reasoning chain")
		}
		return prefix
	}

	if jsonStart := strings.Index(response, "["); jsonStart >= 0 {
		prefix := strings.TrimSpace(reReasoningTag.ReplaceAllString(response[:jsonStart], ""))
		prefix = strings.TrimSpace(reTrailingFenceTag.ReplaceAllString(prefix, ""))
		if prefix != "" {
			logger.Infof("⚠️  Extracted reasoning chain using old format ([ character separator)")
		}
		return prefix
	}

	return strings.TrimSpace(reReasoningTag.ReplaceAllString(response, ""))
}

// extractDecisions parses the decision JSON out of the model reply. The middle
// result reports that no JSON was found, so the returned decision is a
// synthesized safe wait rather than something the model actually decided.
func extractDecisions(response string) ([]Decision, bool, error) {
	s := removeInvisibleRunes(response)
	s = strings.TrimSpace(s)
	s = fixMissingQuotes(s)

	var jsonPart string
	if match := reDecisionTag.FindStringSubmatch(s); match != nil && len(match) > 1 {
		jsonPart = strings.TrimSpace(match[1])
		logger.Infof("✓ Extracted JSON using <decision> tag")
	} else {
		jsonPart = s
		logger.Infof("⚠️  <decision> tag not found, searching JSON in full text")
	}

	jsonPart = fixMissingQuotes(jsonPart)

	if m := reJSONFence.FindStringSubmatch(jsonPart); m != nil && len(m) > 1 {
		jsonContent := strings.TrimSpace(m[1])
		jsonContent = compactArrayOpen(jsonContent)
		jsonContent = fixMissingQuotes(jsonContent)
		if err := validateJSONFormat(jsonContent); err != nil {
			return nil, false, fmt.Errorf("JSON format validation failed: %w\nJSON content: %s\nFull response:\n%s", err, jsonContent, response)
		}
		var decisions []Decision
		if err := json.Unmarshal([]byte(jsonContent), &decisions); err != nil {
			return nil, false, fmt.Errorf("JSON parsing failed: %w\nJSON content: %s", err, jsonContent)
		}
		return decisions, false, nil
	}

	jsonContent := strings.TrimSpace(reJSONArray.FindString(jsonPart))
	if jsonContent == "" {
		logger.Infof("⚠️  [SafeFallback] AI didn't output JSON decision, entering safe wait mode")

		cotSummary := jsonPart
		if len(cotSummary) > 240 {
			cotSummary = cotSummary[:240] + "..."
		}

		fallbackDecision := Decision{
			Symbol:    "ALL",
			Action:    "wait",
			Reasoning: fmt.Sprintf("Model didn't output structured JSON decision, entering safe wait; summary: %s", cotSummary),
		}

		return []Decision{fallbackDecision}, true, nil
	}

	jsonContent = compactArrayOpen(jsonContent)
	jsonContent = fixMissingQuotes(jsonContent)

	if err := validateJSONFormat(jsonContent); err != nil {
		return nil, false, fmt.Errorf("JSON format validation failed: %w\nJSON content: %s\nFull response:\n%s", err, jsonContent, response)
	}

	var decisions []Decision
	if err := json.Unmarshal([]byte(jsonContent), &decisions); err != nil {
		return nil, false, fmt.Errorf("JSON parsing failed: %w\nJSON content: %s", err, jsonContent)
	}

	return decisions, false, nil
}

func fixMissingQuotes(jsonStr string) string {
	jsonStr = strings.ReplaceAll(jsonStr, "\u201c", "\"")
	jsonStr = strings.ReplaceAll(jsonStr, "\u201d", "\"")
	jsonStr = strings.ReplaceAll(jsonStr, "\u2018", "'")
	jsonStr = strings.ReplaceAll(jsonStr, "\u2019", "'")

	jsonStr = strings.ReplaceAll(jsonStr, "［", "[")
	jsonStr = strings.ReplaceAll(jsonStr, "］", "]")
	jsonStr = strings.ReplaceAll(jsonStr, "｛", "{")
	jsonStr = strings.ReplaceAll(jsonStr, "｝", "}")
	jsonStr = strings.ReplaceAll(jsonStr, "：", ":")
	jsonStr = strings.ReplaceAll(jsonStr, "，", ",")

	jsonStr = strings.ReplaceAll(jsonStr, "【", "[")
	jsonStr = strings.ReplaceAll(jsonStr, "】", "]")
	jsonStr = strings.ReplaceAll(jsonStr, "〔", "[")
	jsonStr = strings.ReplaceAll(jsonStr, "〕", "]")
	jsonStr = strings.ReplaceAll(jsonStr, "、", ",")

	jsonStr = strings.ReplaceAll(jsonStr, "　", " ")

	return jsonStr
}

func validateJSONFormat(jsonStr string) error {
	trimmed := strings.TrimSpace(jsonStr)
	if trimmed == "[]" {
		return nil
	}

	if !reArrayHead.MatchString(trimmed) {
		if strings.HasPrefix(trimmed, "[") && !strings.Contains(trimmed[:min(20, len(trimmed))], "{") {
			return fmt.Errorf("not a valid decision array (must contain objects {}), actual content: %s", trimmed[:min(50, len(trimmed))])
		}
		return fmt.Errorf("JSON must start with [{ (whitespace allowed), actual: %s", trimmed[:min(20, len(trimmed))])
	}

	if strings.Contains(jsonStr, "~") {
		return fmt.Errorf("JSON cannot contain range symbol ~, all numbers must be precise single values")
	}

	for i := 0; i < len(jsonStr)-4; i++ {
		if jsonStr[i] >= '0' && jsonStr[i] <= '9' &&
			jsonStr[i+1] == ',' &&
			jsonStr[i+2] >= '0' && jsonStr[i+2] <= '9' &&
			jsonStr[i+3] >= '0' && jsonStr[i+3] <= '9' &&
			jsonStr[i+4] >= '0' && jsonStr[i+4] <= '9' {
			return fmt.Errorf("JSON numbers cannot contain thousand separator comma, found: %s", jsonStr[i:min(i+10, len(jsonStr))])
		}
	}

	return nil
}

func min(a, b int) int {
	if a < b {
		return a
	}
	return b
}

func removeInvisibleRunes(s string) string {
	return reInvisibleRunes.ReplaceAllString(s, "")
}

func compactArrayOpen(s string) string {
	return reArrayOpenSpace.ReplaceAllString(strings.TrimSpace(s), "[{")
}

// ============================================================================
// Decision Validation
// ============================================================================

func validateDecisions(decisions []Decision, accountEquity float64, maxLeverage int, maxPosRatio float64) error {
	for i := range decisions {
		if err := validateDecision(&decisions[i], accountEquity, maxLeverage, maxPosRatio); err != nil {
			return fmt.Errorf("decision #%d validation failed: %w", i+1, err)
		}
	}
	return nil
}

func validatePositionSizeBounds(symbol string, sizeUSD, accountEquity, maxPosRatio float64) error {
	if sizeUSD <= 0 {
		return fmt.Errorf("position size must be greater than 0: %.2f", sizeUSD)
	}

	const minPositionSizeGeneral = 12.0
	const minPositionSizeBTCETH = 60.0
	if symbol == "BTCUSDT" || symbol == "ETHUSDT" {
		if sizeUSD < minPositionSizeBTCETH {
			return fmt.Errorf("%s position amount too small (%.2f USDT), must be ≥%.2f USDT", symbol, sizeUSD, minPositionSizeBTCETH)
		}
	} else if sizeUSD < minPositionSizeGeneral {
		return fmt.Errorf("position amount too small (%.2f USDT), must be ≥%.2f USDT", sizeUSD, minPositionSizeGeneral)
	}

	maxPositionValue := accountEquity * maxPosRatio
	tolerance := maxPositionValue * 0.01
	if sizeUSD > maxPositionValue+tolerance {
		return fmt.Errorf("single coin position value cannot exceed %.0f USDT (%.1fx account equity), actual: %.0f", maxPositionValue, maxPosRatio, sizeUSD)
	}
	return nil
}

func validateStopVsTakeProfit(isLong bool, stopLoss, takeProfit float64) error {
	if isLong {
		if stopLoss >= takeProfit {
			return fmt.Errorf("for long positions, stop loss price must be less than take profit price")
		}
	} else {
		if stopLoss <= takeProfit {
			return fmt.Errorf("for short positions, stop loss price must be greater than take profit price")
		}
	}
	return nil
}

func clampLeverageLimit(d *Decision, maxLeverage int) {
	if d.Leverage > maxLeverage {
		logger.Infof("⚠️  [Leverage Fallback] %s leverage exceeded (%dx > %dx), auto-adjusting to limit %dx",
			d.Symbol, d.Leverage, maxLeverage, maxLeverage)
		d.Leverage = maxLeverage
	}
}

func validateDecision(d *Decision, accountEquity float64, maxLeverage int, maxPosRatio float64) error {
	validActions := map[string]bool{
		"open_long":        true,
		"open_short":       true,
		"add_long":         true,
		"add_short":        true,
		"reduce_long":      true,
		"reduce_short":     true,
		"close_long":       true,
		"close_short":      true,
		"close":            true,
		"close_position":   true,
		"hold":             true,
		"wait":             true,
		"update_stop_loss": true,
	}

	if !validActions[d.Action] {
		return fmt.Errorf("invalid action: %s", d.Action)
	}

	if d.Action == "open_long" || d.Action == "open_short" {
		if d.Leverage <= 0 {
			return fmt.Errorf("leverage must be greater than 0: %d", d.Leverage)
		}
		clampLeverageLimit(d, maxLeverage)
		if err := validatePositionSizeBounds(d.Symbol, d.PositionSizeUSD, accountEquity, maxPosRatio); err != nil {
			return err
		}
		if d.StopLoss <= 0 || d.TakeProfit <= 0 {
			return fmt.Errorf("stop loss and take profit must be greater than 0")
		}
		if err := validateStopVsTakeProfit(d.Action == "open_long", d.StopLoss, d.TakeProfit); err != nil {
			return err
		}

		// The reward/risk floor is enforced at the execution layer
		// (validateRiskReward in trader/auto_trader_protection.go) against the
		// live market price instead of a synthetic entry derived from SL/TP.
	}

	if d.Action == "add_long" || d.Action == "add_short" {
		if d.Leverage > 0 {
			clampLeverageLimit(d, maxLeverage)
		}
		if err := validatePositionSizeBounds(d.Symbol, d.PositionSizeUSD, accountEquity, maxPosRatio); err != nil {
			return err
		}
		if d.StopLoss > 0 && d.TakeProfit > 0 {
			if err := validateStopVsTakeProfit(d.Action == "add_long", d.StopLoss, d.TakeProfit); err != nil {
				return err
			}
		}
	}

	if d.Action == "reduce_long" || d.Action == "reduce_short" {
		if d.ClosePct > 1 && d.ClosePct < 100 {
			d.ClosePct /= 100.0
		}
		if d.ClosePct < 0.05 || d.ClosePct > 0.95 {
			return fmt.Errorf("reduce close_pct must be between 0.05 and 0.95 (e.g. 0.5 for 50%%); use close_long/close_short for 100%% exit (got %.4f)", d.ClosePct)
		}
		if d.StopLoss > 0 && d.TakeProfit > 0 {
			if err := validateStopVsTakeProfit(d.Action == "reduce_long", d.StopLoss, d.TakeProfit); err != nil {
				return err
			}
		}
	}

	if d.Action == "update_stop_loss" {
		if d.StopLoss <= 0 && d.TakeProfit <= 0 && d.ActivationPrice <= 0 && d.CallbackRatio <= 0 {
			return fmt.Errorf("update_stop_loss requires stop_loss, take_profit, activation_price and/or callback_ratio")
		}
	}

	return nil
}

// ============================================================================
// Helper Functions
// ============================================================================

// detectLanguage detects language from text content.
// Returns LangChinese for Chinese text, and LangEnglish for English, Japanese, or Korean text
// (Kana / Hangul take precedence over CJK ideographs to avoid misclassifying Japanese or Hanja-mixed Korean).
func detectLanguage(text string) Language {
	hasHan := false
	for _, r := range text {
		switch {
		case (r >= 0x3040 && r <= 0x309F) || // Hiragana
			(r >= 0x30A0 && r <= 0x30FF) || // Katakana
			(r >= 0xAC00 && r <= 0xD7AF) || // Hangul Syllables
			(r >= 0x1100 && r <= 0x11FF) || // Hangul Jamo
			(r >= 0x3130 && r <= 0x318F): // Hangul Compatibility Jamo
			return LangEnglish
		case r >= 0x4E00 && r <= 0x9FFF:
			hasHan = true
		}
	}
	if hasHan {
		return LangChinese
	}
	return LangEnglish
}
