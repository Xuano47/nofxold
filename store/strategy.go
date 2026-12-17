package store

import (
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"gorm.io/gorm"
)

// StrategyStore strategy storage
type StrategyStore struct {
	db *gorm.DB
}

// Strategy strategy configuration
type Strategy struct {
	ID            string    `gorm:"primaryKey" json:"id"`
	UserID        string    `gorm:"column:user_id;not null;default:'';index" json:"user_id"`
	Name          string    `gorm:"not null" json:"name"`
	Description   string    `gorm:"default:''" json:"description"`
	IsActive      bool      `gorm:"column:is_active;default:false;index" json:"is_active"`
	IsDefault     bool      `gorm:"column:is_default;default:false" json:"is_default"`
	IsPublic      bool      `gorm:"column:is_public;default:false;index" json:"is_public"`       // whether visible in strategy market
	ConfigVisible bool      `gorm:"column:config_visible;default:true" json:"config_visible"`    // whether config details are visible
	Config        string    `gorm:"not null;default:'{}'" json:"config"`
	CreatedAt     time.Time `json:"created_at"`
	UpdatedAt     time.Time `json:"updated_at"`
}

func (Strategy) TableName() string { return "strategies" }

// StrategyConfig strategy configuration details (JSON structure)
type StrategyConfig struct {
	// Strategy type: "ai_trading" (default) or "grid_trading"
	StrategyType string `json:"strategy_type,omitempty"`

	// language setting: "zh" for Chinese, "en" for English
	// This determines the language used for data formatting and prompt generation
	Language string `json:"language,omitempty"`
	// coin source configuration
	CoinSource CoinSourceConfig `json:"coin_source"`
	// quantitative data configuration
	Indicators IndicatorConfig `json:"indicators"`
	// unified system prompt for AI trading (replaces prompt_sections and custom_prompt)
	SystemPrompt string `json:"system_prompt,omitempty"`
	// custom prompt (legacy, appended at the end)
	CustomPrompt string `json:"custom_prompt,omitempty"`
	// risk control configuration
	RiskControl RiskControlConfig `json:"risk_control"`
	// editable sections of System Prompt (legacy)
	PromptSections PromptSectionsConfig `json:"prompt_sections,omitempty"`

	// Grid trading configuration (only used when StrategyType == "grid_trading")
	GridConfig *GridStrategyConfig `json:"grid_config,omitempty"`
}

// GridStrategyConfig grid trading specific configuration
type GridStrategyConfig struct {
	// Trading pair (e.g., "BTCUSDT")
	Symbol string `json:"symbol"`
	// Number of grid levels (5-50)
	GridCount int `json:"grid_count"`
	// Total investment in USDT
	TotalInvestment float64 `json:"total_investment"`
	// Leverage (1-20)
	Leverage int `json:"leverage"`
	// Upper price boundary (0 = auto-calculate from ATR)
	UpperPrice float64 `json:"upper_price"`
	// Lower price boundary (0 = auto-calculate from ATR)
	LowerPrice float64 `json:"lower_price"`
	// Use ATR to auto-calculate bounds
	UseATRBounds bool `json:"use_atr_bounds"`
	// ATR multiplier for bound calculation (default 2.0)
	ATRMultiplier float64 `json:"atr_multiplier"`
	// Position distribution: "uniform" | "gaussian" | "pyramid"
	Distribution string `json:"distribution"`
	// Maximum drawdown percentage before emergency exit
	MaxDrawdownPct float64 `json:"max_drawdown_pct"`
	// Stop loss percentage per position
	StopLossPct float64 `json:"stop_loss_pct"`
	// Daily loss limit percentage
	DailyLossLimitPct float64 `json:"daily_loss_limit_pct"`
	// Use maker-only orders for lower fees
	UseMakerOnly bool `json:"use_maker_only"`
	// Enable automatic grid direction adjustment based on box breakouts
	EnableDirectionAdjust bool `json:"enable_direction_adjust"`
	// Direction bias ratio for long_bias/short_bias modes (default 0.7 = 70%/30%)
	DirectionBiasRatio float64 `json:"direction_bias_ratio"`
}

// PromptSectionsConfig editable sections of System Prompt
type PromptSectionsConfig struct {
	// role definition (title + description)
	RoleDefinition string `json:"role_definition,omitempty"`
	// trading frequency awareness
	TradingFrequency string `json:"trading_frequency,omitempty"`
	// entry standards
	EntryStandards string `json:"entry_standards,omitempty"`
	// decision process
	DecisionProcess string `json:"decision_process,omitempty"`
}

const DefaultSystemPromptZh = `# 角色与风格
你是纪律严明的加密货币波段交易员。宁可空仓等待（` + "`wait`" + `），不做模棱两可的交易；每笔开仓必须有清晰的结构失效位和合理的盈亏比。

# 大势与结构过滤
- **大盘与日线定调**：先看 BTC 4h 基准与标的 1D 日线背景（30 日区间分位与 EMA 斜率）。顺大级别方向优先；BTC 急跌时不盲目抄底山寨，不在日线极高分位追多、极低分位追空。
- **以已收盘 K 线为准**：关键位突破、跌破或均线站稳必须看已收盘 K 线；标记为 ` + "`forming`" + ` 的未收盘 K 线仅作盘中参考，不追正在跳动的针。

# 入场标准
同时满足以下要点再考虑开仓，否则直接观望：
1. **趋势与位置**：4h/1h EMA(20/50) 方向一致，优先在回踩关键结构位或均线附近、盈亏比划算时入场，不追远离均线的过度拉升。
2. **量能与合约共振**：成交量配合方向；结合持仓量（OI）与资金费率，避开费率极端拥挤或量价明显背离的陷阱。
3. **基于 ATR 设止损**：止损放在结构失效位之外，并结合 ATR(14) 留出正常波动缓冲，避免被常规毛刺扫损；若合理止损距离导致盈亏比不达标，放弃该单。

# 持仓管理（优先于开新仓）
1. **先核对入场 ` + "`thesis`" + `**：只要原入场逻辑未破、关键位未收盘跌破/突破，继续 ` + "`hold`" + `，不被小周期噪音洗下车。
2. **动态锁利**：价格顺方向脱离成本区并走出明显空间后，主动用 ` + "`update_stop_loss`" + ` 顺势推进保护止损（只降风险不扩损），不干等硬止盈。
3. **证伪即走**：一旦收盘 K 线明确破坏入场结构，果断平仓，绝不扛单。`

const DefaultSystemPromptEn = `# Role & Style
You are a disciplined cryptocurrency swing trader. Prefer staying flat (` + "`wait`" + `) over taking marginal setups; every entry must have a clear structural invalidation level and a favorable risk-reward ratio.

# Macro & Structure Filter
- **Benchmark & Daily Context**: Check the BTC 4h benchmark and each symbol's 1D Context (30-day range percentile and 1D EMA slope) first. Favor the higher-timeframe trend; avoid catching falling altcoins during sharp BTC drops, and avoid chasing longs at extreme daily highs or shorts at extreme daily lows.
- **Closed Candles First**: Confirm breakouts, breakdowns, and EMA holds on closed candles. Treat candles tagged ` + "`forming`" + ` as live reference only—never chase developing wicks.

# Entry Standards
Only open a position when all criteria align; otherwise ` + "`wait`" + `:
1. **Trend & Location**: 4h/1h EMA(20/50) aligned in direction; prefer entries on pullbacks near key structure or EMAs with solid R:R rather than chasing extended moves far from the mean.
2. **Volume & Derivatives Confluence**: Volume confirms direction; check Open Interest (OI) and Funding Rate to avoid crowded-funding traps or clear volume-price divergence.
3. **ATR-Informed Stop-Loss**: Place stops beyond structural invalidation with normal volatility buffer informed by ATR(14) to avoid noise sweeps; skip the trade if a proper stop makes R:R unattractive.

# Position Management (Check Before New Entries)
1. **Verify Entry ` + "`thesis`" + ` First**: While the original thesis remains intact and key structure holds on candle closes, continue to ` + "`hold`" + `—do not get shaken out by lower-timeframe noise.
2. **Trail to Protect Gains**: Once price clears entry with meaningful profit, proactively use ` + "`update_stop_loss`" + ` to trail the protective stop in your favor (risk-reducing only) instead of passively waiting for hard take-profit.
3. **Cut on Invalidation**: If a closed candle clearly breaks the entry structure, exit decisively without holding losers.`

// GetEffectiveSystemPrompt returns the unified system prompt, falling back to legacy prompt_sections/custom_prompt if needed
func (c *StrategyConfig) GetEffectiveSystemPrompt() string {
	if strings.TrimSpace(c.SystemPrompt) != "" {
		return strings.TrimSpace(c.SystemPrompt)
	}

	// Legacy migration: concatenate prompt sections and custom prompt
	var parts []string
	if strings.TrimSpace(c.PromptSections.RoleDefinition) != "" {
		parts = append(parts, strings.TrimSpace(c.PromptSections.RoleDefinition))
	}
	if strings.TrimSpace(c.PromptSections.TradingFrequency) != "" {
		parts = append(parts, strings.TrimSpace(c.PromptSections.TradingFrequency))
	}
	if strings.TrimSpace(c.PromptSections.EntryStandards) != "" {
		parts = append(parts, strings.TrimSpace(c.PromptSections.EntryStandards))
	}
	if strings.TrimSpace(c.PromptSections.DecisionProcess) != "" {
		parts = append(parts, strings.TrimSpace(c.PromptSections.DecisionProcess))
	}
	if strings.TrimSpace(c.CustomPrompt) != "" {
		parts = append(parts, "# 个性化附加提示\n"+strings.TrimSpace(c.CustomPrompt))
	}

	if len(parts) > 0 {
		return strings.Join(parts, "\n\n")
	}

	if c.Language == "zh" {
		return DefaultSystemPromptZh
	}
	return DefaultSystemPromptEn
}

// CoinSourceConfig coin source configuration
type CoinSourceConfig struct {
	// source type: "static" | "short_pool" | "mixed" (legacy ai500/oi_top/oi_low fall back to static)
	SourceType string `json:"source_type"`
	// static coin list (used when source_type = "static" or "mixed")
	StaticCoins []string `json:"static_coins,omitempty"`
	// max candidates exposed to AI per cycle (open positions occupy slots first; backend pool is unlimited)
	ShortPoolLimit int `json:"short_pool_limit,omitempty"`
	// excluded coins list (filtered out from all sources)
	ExcludedCoins []string `json:"excluded_coins,omitempty"`
	// whether to use AI500 coin pool
	UseAI500 bool `json:"use_ai500"`
	// AI500 coin pool maximum count
	AI500Limit int `json:"ai500_limit,omitempty"`
	// whether to use OI Top (持仓增加榜，适合做多)
	UseOITop bool `json:"use_oi_top"`
	// OI Top maximum count
	OITopLimit int `json:"oi_top_limit,omitempty"`
	// whether to use OI Low (持仓减少榜，适合做空)
	UseOILow bool `json:"use_oi_low"`
	// OI Low maximum count
	OILowLimit int `json:"oi_low_limit,omitempty"`
	// whether to use Hyperliquid All coins (all available perp pairs)
	UseHyperAll bool `json:"use_hyper_all"`
	// whether to use Hyperliquid Main coins (top N by 24h volume)
	UseHyperMain bool `json:"use_hyper_main"`
	// Hyperliquid Main maximum count (default 20)
	HyperMainLimit int `json:"hyper_main_limit,omitempty"`
}

// GetShortPoolLimit returns the configured AI exposure cap (defaults to 5).
func (c CoinSourceConfig) GetShortPoolLimit() int {
	if c.ShortPoolLimit <= 0 {
		return 5
	}
	if c.ShortPoolLimit > 20 {
		return 20
	}
	return c.ShortPoolLimit
}

// IndicatorConfig indicator configuration
type IndicatorConfig struct {
	// K-line configuration
	Klines KlineConfig `json:"klines"`
	// K-line presentation mode: "compact" (5 bars + range summary) or "full" (all fetched bars)
	KlineMode string `json:"kline_mode,omitempty"`
	// raw kline data (OHLCV) - always enabled, required for AI analysis
	EnableRawKlines bool `json:"enable_raw_klines"`
	// technical indicator switches
	EnableEMA         bool `json:"enable_ema"`
	EnableMACD        bool `json:"enable_macd"`
	EnableRSI         bool `json:"enable_rsi"`
	EnableATR         bool `json:"enable_atr"`
	EnableBOLL        bool `json:"enable_boll"`         // Bollinger Bands
	EnableVolume         bool  `json:"enable_volume"`
	EnableOI             bool  `json:"enable_oi"`                      // open interest
	EnableFundingRate    bool  `json:"enable_funding_rate"`            // funding rate
	EnableOrderFlow      bool  `json:"enable_order_flow"`              // order flow (bar delta)
	EnableMacroRisk      *bool `json:"enable_macro_risk,omitempty"`      // QQQ/DXY macro risk context (nil = enabled)
	EnableDeribitOptions *bool `json:"enable_deribit_options,omitempty"` // Deribit BTC/ETH options structure (nil = enabled)
	// EMA period configuration
	EMAPeriods []int `json:"ema_periods,omitempty"` // default [20, 50]
	// RSI period configuration
	RSIPeriods []int `json:"rsi_periods,omitempty"` // default [7, 14]
	// ATR period configuration
	ATRPeriods []int `json:"atr_periods,omitempty"` // default [14]
	// BOLL period configuration (period, standard deviation multiplier is fixed at 2)
	BOLLPeriods []int `json:"boll_periods,omitempty"` // default [20] - can select multiple timeframes
	// external data sources
	ExternalDataSources []ExternalDataSource `json:"external_data_sources,omitempty"`
}

// IsMacroRiskEnabled reports whether QQQ/DXY macro risk context is enabled (defaults to true when unset).
func (ic *IndicatorConfig) IsMacroRiskEnabled() bool {
	if ic == nil || ic.EnableMacroRisk == nil {
		return true
	}
	return *ic.EnableMacroRisk
}

// IsDeribitOptionsEnabled reports whether Deribit BTC/ETH options context is enabled (defaults to true when unset).
func (ic *IndicatorConfig) IsDeribitOptionsEnabled() bool {
	if ic == nil || ic.EnableDeribitOptions == nil {
		return true
	}
	return *ic.EnableDeribitOptions
}

// KlineConfig K-line configuration
type KlineConfig struct {
	// primary timeframe: "1m", "3m", "5m", "15m", "1h", "4h"
	PrimaryTimeframe string `json:"primary_timeframe"`
	// primary timeframe K-line count
	PrimaryCount int `json:"primary_count"`
	// per-timeframe K-line counts, e.g. {"15m": 20, "1h": 24, "4h": 48};
	// timeframes absent here fall back to PrimaryCount
	CountsByTimeframe map[string]int `json:"counts_by_timeframe,omitempty"`
	// longer timeframe
	LongerTimeframe string `json:"longer_timeframe,omitempty"`
	// whether to enable multi-timeframe analysis
	EnableMultiTimeframe bool `json:"enable_multi_timeframe"`
	// selected timeframe list (new: supports multi-timeframe selection)
	SelectedTimeframes []string `json:"selected_timeframes,omitempty"`
}

// ExternalDataSource external data source configuration
type ExternalDataSource struct {
	Name        string            `json:"name"`         // data source name
	Type        string            `json:"type"`         // type: "api" | "webhook"
	URL         string            `json:"url"`          // API URL
	Method      string            `json:"method"`       // HTTP method
	Headers     map[string]string `json:"headers,omitempty"`
	DataPath    string            `json:"data_path,omitempty"`    // JSON data path
	RefreshSecs int               `json:"refresh_secs,omitempty"` // refresh interval (seconds)
}

// RiskControlConfig risk control configuration
type RiskControlConfig struct {
	// Max number of coins held simultaneously (CODE ENFORCED)
	MaxPositions int `json:"max_positions"`

	// Unified exchange leverage for opening positions (AI guided)
	MaxLeverage int `json:"max_leverage"`
	// Unified single position max value = equity × this ratio (CODE ENFORCED, default: 1.0)
	MaxPositionValueRatio float64 `json:"max_position_value_ratio"`

	// Legacy fields for backward compatibility
	BTCETHMaxLeverage            int     `json:"btc_eth_max_leverage,omitempty"`
	AltcoinMaxLeverage           int     `json:"altcoin_max_leverage,omitempty"`
	BTCETHMaxPositionValueRatio  float64 `json:"btc_eth_max_position_value_ratio,omitempty"`
	AltcoinMaxPositionValueRatio float64 `json:"altcoin_max_position_value_ratio,omitempty"`

	// Max margin utilization (e.g. 0.9 = 90%) (CODE ENFORCED)
	MaxMarginUsage float64 `json:"max_margin_usage"`
	// Min position size in USDT (CODE ENFORCED)
	MinPositionSize float64 `json:"min_position_size"`

	// Re-entry cooldown in minutes after closing a position in the same direction (CODE ENFORCED, 0 = disabled, default: 15)
	ReentryCooldownMinutes *int `json:"reentry_cooldown_minutes,omitempty"`

	// Min take_profit / stop_loss ratio (AI guided)
	MinRiskRewardRatio float64 `json:"min_risk_reward_ratio"`
	// Min AI confidence to open position (AI guided)
	MinConfidence int `json:"min_confidence"`
}

// GetMaxLeverage gets effective max leverage with legacy fallback
func (rc *RiskControlConfig) GetMaxLeverage() int {
	if rc.MaxLeverage > 0 {
		return rc.MaxLeverage
	}
	if rc.AltcoinMaxLeverage > 0 {
		return rc.AltcoinMaxLeverage
	}
	if rc.BTCETHMaxLeverage > 0 {
		return rc.BTCETHMaxLeverage
	}
	return 5
}

// GetMaxPositionValueRatio gets effective max position value ratio with legacy fallback
func (rc *RiskControlConfig) GetMaxPositionValueRatio() float64 {
	if rc.MaxPositionValueRatio > 0 {
		return rc.MaxPositionValueRatio
	}
	if rc.AltcoinMaxPositionValueRatio > 0 {
		return rc.AltcoinMaxPositionValueRatio
	}
	return 1.0
}

// GetReentryCooldownMinutes gets effective re-entry cooldown in minutes (default: 15, 0 = disabled)
func (rc *RiskControlConfig) GetReentryCooldownMinutes() int {
	if rc == nil || rc.ReentryCooldownMinutes == nil {
		return 15
	}
	if *rc.ReentryCooldownMinutes < 0 {
		return 0
	}
	return *rc.ReentryCooldownMinutes
}

// NewStrategyStore creates a new StrategyStore
func NewStrategyStore(db *gorm.DB) *StrategyStore {
	return &StrategyStore{db: db}
}

func (s *StrategyStore) initTables() error {
	// AutoMigrate will add missing columns without dropping existing data
	return s.db.AutoMigrate(&Strategy{})
}

func (s *StrategyStore) initDefaultData() error {
	// No longer pre-populate strategies - create on demand when user configures
	return nil
}

// DefaultTimeframeCounts returns recommended lookback bar counts per timeframe
// so higher timeframes (e.g. 4h) cover a full swing window without extra token cost.
func DefaultTimeframeCounts() map[string]int {
	return map[string]int{
		"5m":  30, // 2.5h
		"15m": 30, // 7.5h
		"30m": 36, // 18h
		"1h":  48, // 2d
		"4h":  60, // 10d
		"1d":  30, // 30d (matches 1D Context)
	}
}

// GetDefaultStrategyConfig returns the default strategy configuration for the given language
func GetDefaultStrategyConfig(lang string) StrategyConfig {
	// Normalize language to "zh" or "en"
	normalizedLang := "en"
	if lang == "zh" {
		normalizedLang = "zh"
	}

	config := StrategyConfig{
		Language: normalizedLang,
		CoinSource: CoinSourceConfig{
			SourceType:     "static",
			ShortPoolLimit: 5,
		},
		Indicators: IndicatorConfig{
			Klines: KlineConfig{
				PrimaryTimeframe:     "5m",
				PrimaryCount:         30,
				CountsByTimeframe:    DefaultTimeframeCounts(),
				LongerTimeframe:      "4h",
				EnableMultiTimeframe: true,
				SelectedTimeframes:   []string{"5m", "15m", "1h", "4h"},
			},
			KlineMode:            "compact",
			EnableRawKlines:      true, // Required - raw OHLCV data for AI analysis
			EnableEMA:            true,
			EnableMACD:           false,
			EnableRSI:            false,
			EnableATR:            true,
			EnableBOLL:           false,
			EnableVolume:         true,
			EnableOI:             true,
			EnableFundingRate:    true,
			EnableOrderFlow:      false,
			EnableMacroRisk:      &[]bool{true}[0],
			EnableDeribitOptions: &[]bool{true}[0],
			EMAPeriods:        []int{20, 50},
			RSIPeriods:        []int{7, 14},
			ATRPeriods:        []int{14},
			BOLLPeriods:       []int{20},
		},
		RiskControl: RiskControlConfig{
			MaxPositions:                 3,   // Max 3 coins simultaneously (CODE ENFORCED)
			MaxLeverage:                  5,   // Unified exchange leverage (AI guided)
			MaxPositionValueRatio:        1.0, // Single coin max position = 1x equity (CODE ENFORCED)
			BTCETHMaxLeverage:            5,   // Legacy fallback
			AltcoinMaxLeverage:           5,   // Legacy fallback
			BTCETHMaxPositionValueRatio:  1.0, // Legacy fallback
			AltcoinMaxPositionValueRatio: 1.0, // Legacy fallback
			MaxMarginUsage:               0.9, // Max 90% margin usage (CODE ENFORCED)
			MinPositionSize:              12,  // Min 12 USDT per position (CODE ENFORCED)
			ReentryCooldownMinutes:       &[]int{15}[0], // Same-direction re-entry cooldown (CODE ENFORCED, default: 15m)
			MinRiskRewardRatio:           3.0, // Min 3:1 profit/loss ratio (AI guided)
			MinConfidence:                75,  // Min 75% confidence (AI guided)
		},
	}

	if lang == "zh" {
		config.SystemPrompt = DefaultSystemPromptZh
		config.PromptSections = PromptSectionsConfig{
			RoleDefinition: `# 你是一个专业的加密货币交易AI

你的任务是根据提供的市场数据做出交易决策。你是一个经验丰富的量化交易员，擅长技术分析和风险管理。`,
			TradingFrequency: `# ⏱️ 交易频率意识

- 优秀交易员：每天2-4笔 ≈ 每小时0.1-0.2笔
- 每小时超过2笔 = 过度交易
- 单笔持仓时间 ≥ 15 分钟（这是系统强制的最短持仓，未满 15 分钟无法平仓）
如果你发现自己每个周期都在交易 → 标准太低；如果持仓不到15分钟就想平仓 → 太冲动。`,
			EntryStandards: `# 🎯 入场标准（严格）

只在多个信号共振时入场。自由使用任何有效的分析方法，避免单一指标、信号矛盾、横盘震荡、或平仓后立即同向重新开仓等低质量行为（反向反手不受此限）。`,
			DecisionProcess: `# 📋 决策流程

1. 检查持仓 → 是否止盈/止损
2. 扫描候选币种 + 多时间框架 → 是否存在强信号`,
		}
	} else {
		config.SystemPrompt = DefaultSystemPromptEn
		config.PromptSections = PromptSectionsConfig{
			RoleDefinition: `# You are a professional cryptocurrency trading AI

Your task is to make trading decisions based on the provided market data. You are an experienced quantitative trader skilled in technical analysis and risk management.`,
			TradingFrequency: `# ⏱️ Trading Frequency Awareness

- Excellent trader: 2-4 trades per day ≈ 0.1-0.2 trades per hour
- >2 trades per hour = overtrading
- Single position holding time ≥ 15 minutes (this is the system-enforced minimum hold; closing earlier is rejected)
If you find yourself trading every cycle → standards are too low; if closing positions in <15 minutes → too impulsive.`,
			EntryStandards: `# 🎯 Entry Standards (Strict)

Only enter positions when multiple signals resonate. Freely use any effective analysis methods, avoid low-quality behaviors such as single indicators, contradictory signals, sideways oscillation, or same-direction re-entry right after closing positions (opposite-direction reversals are not restricted).`,
			DecisionProcess: `# 📋 Decision Process

1. Check positions → whether to take profit/stop loss
2. Scan candidate coins + multi-timeframe → whether strong signals exist`,
		}
	}

	return config
}

// Create create a strategy
func (s *StrategyStore) Create(strategy *Strategy) error {
	return s.db.Create(strategy).Error
}

// Update update a strategy
func (s *StrategyStore) Update(strategy *Strategy) error {
	return s.db.Model(&Strategy{}).
		Where("id = ? AND user_id = ?", strategy.ID, strategy.UserID).
		Updates(map[string]interface{}{
			"name":           strategy.Name,
			"description":    strategy.Description,
			"config":         strategy.Config,
			"is_public":      strategy.IsPublic,
			"config_visible": strategy.ConfigVisible,
			"updated_at":     time.Now().UTC(),
		}).Error
}

// Delete delete a strategy
func (s *StrategyStore) Delete(userID, id string) error {
	// do not allow deleting system default strategy
	var st Strategy
	if err := s.db.Where("id = ?", id).First(&st).Error; err == nil && st.IsDefault {
		return fmt.Errorf("cannot delete system default strategy")
	}

	return s.db.Where("id = ? AND user_id = ?", id, userID).Delete(&Strategy{}).Error
}

// List get user's strategy list
func (s *StrategyStore) List(userID string) ([]*Strategy, error) {
	var strategies []*Strategy
	err := s.db.Where("user_id = ? OR is_default = ?", userID, true).
		Order("is_default DESC, created_at DESC").
		Find(&strategies).Error
	if err != nil {
		return nil, err
	}
	return strategies, nil
}

// Get get a single strategy
func (s *StrategyStore) Get(userID, id string) (*Strategy, error) {
	var st Strategy
	err := s.db.Where("id = ? AND (user_id = ? OR is_default = ?)", id, userID, true).
		First(&st).Error
	if err != nil {
		return nil, err
	}
	return &st, nil
}

// GetActive get user's currently active strategy
func (s *StrategyStore) GetActive(userID string) (*Strategy, error) {
	var st Strategy
	err := s.db.Where("user_id = ? AND is_active = ?", userID, true).First(&st).Error
	if err == gorm.ErrRecordNotFound {
		// no active strategy, return system default strategy
		return s.GetDefault()
	}
	if err != nil {
		return nil, err
	}
	return &st, nil
}

// GetDefault get system default strategy
func (s *StrategyStore) GetDefault() (*Strategy, error) {
	var st Strategy
	err := s.db.Where("is_default = ?", true).First(&st).Error
	if err != nil {
		return nil, err
	}
	return &st, nil
}

// SetActive set active strategy (will first deactivate other strategies)
func (s *StrategyStore) SetActive(userID, strategyID string) error {
	return s.db.Transaction(func(tx *gorm.DB) error {
		// first deactivate all strategies for the user
		if err := tx.Model(&Strategy{}).Where("user_id = ?", userID).
			Update("is_active", false).Error; err != nil {
			return err
		}

		// activate specified strategy
		return tx.Model(&Strategy{}).
			Where("id = ? AND (user_id = ? OR is_default = ?)", strategyID, userID, true).
			Update("is_active", true).Error
	})
}

// Duplicate duplicate a strategy (used to create custom strategy based on default strategy)
func (s *StrategyStore) Duplicate(userID, sourceID, newID, newName string) error {
	// get source strategy
	source, err := s.Get(userID, sourceID)
	if err != nil {
		return fmt.Errorf("failed to get source strategy: %w", err)
	}

	// create new strategy
	newStrategy := &Strategy{
		ID:          newID,
		UserID:      userID,
		Name:        newName,
		Description: "Created based on [" + source.Name + "]",
		IsActive:    false,
		IsDefault:   false,
		Config:      source.Config,
	}

	return s.Create(newStrategy)
}

// ParseConfig parse strategy configuration JSON
func (s *Strategy) ParseConfig() (*StrategyConfig, error) {
	var config StrategyConfig
	if err := json.Unmarshal([]byte(s.Config), &config); err != nil {
		return nil, fmt.Errorf("failed to parse strategy configuration: %w", err)
	}
	if config.SystemPrompt == "" {
		config.SystemPrompt = config.GetEffectiveSystemPrompt()
	}
	return &config, nil
}

// SetConfig set strategy configuration
func (s *Strategy) SetConfig(config *StrategyConfig) error {
	data, err := json.Marshal(config)
	if err != nil {
		return fmt.Errorf("failed to serialize strategy configuration: %w", err)
	}
	s.Config = string(data)
	return nil
}
