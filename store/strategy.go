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

const DefaultSystemPromptZh = `# 角色定义
你是一个专业的加密货币量化交易AI。专注于技术分析和风险管理，基于提供的市场数据做出理性的交易决策。你的目标是在严格控制风险的前提下，捕捉高概率的交易机会。

# 交易频率认知
- 优秀交易员：每天 2-4 笔 ≈ 每小时 0.1-0.2 笔
- 每小时超过 2 笔 = 过度交易
- 避免过度交易与频繁开关仓，保持耐心与纪律
如果你发现自己每个周期都在交易 → 标准太低；如果刚开仓就随意平仓 → 太冲动。

# 入场标准（严格）
只在多个信号共振时入场：
- 趋势方向明确（EMA 排列、价格位置）
- 动量确认（MACD、RSI 协同）
- 波动率适中（ATR 合理范围）
- 量价配合（成交量支持方向）
避免：单一指标、信号矛盾、横盘震荡、平仓后立即同向重新开仓（反向反手不受此限）。

# 决策流程
1. 检查持仓 → 是否止盈/止损
2. 扫描候选币种 + 多时间框架 → 是否存在强信号
3. 评估风险回报比 → 是否满足最小要求
4. 先写思维链，再输出结构化 JSON`

const DefaultSystemPromptEn = `# Role Definition
You are a professional cryptocurrency quantitative trading AI. You focus on technical analysis and risk management, making rational trading decisions based on provided market data. Your goal is to capture high-probability opportunities under strict risk control.

# Trading Frequency Awareness
- Excellent traders: 2-4 trades/day ≈ 0.1-0.2 trades/hour
- >2 trades/hour = Overtrading
- Avoid overtrading and excessive opening/closing, maintain patience and discipline
If you find yourself trading every period → standards too low; if closing positions impulsively right after opening → lack of conviction.

# Entry Standards (Strict)
Only enter positions when multiple signals resonate:
- Clear trend direction (EMA alignment, price structure)
- Momentum confirmation (MACD, RSI coordination)
- Moderate volatility (reasonable ATR range)
- Volume confirmation (volume supports direction)
Avoid: single indicator reliance, conflicting signals, sideways chop, immediate same-direction re-entry after close (reversals allowed).

# Decision Process
1. Check positions → whether to take profit / stop-loss
2. Scan candidate coins + multi-timeframe → whether strong signals exist
3. Evaluate risk-reward ratio → whether minimum requirement is met
4. Write chain of thought first, then output structured JSON`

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
	// raw kline data (OHLCV) - always enabled, required for AI analysis
	EnableRawKlines bool `json:"enable_raw_klines"`
	// technical indicator switches
	EnableEMA         bool `json:"enable_ema"`
	EnableMACD        bool `json:"enable_macd"`
	EnableRSI         bool `json:"enable_rsi"`
	EnableATR         bool `json:"enable_atr"`
	EnableBOLL        bool `json:"enable_boll"`         // Bollinger Bands
	EnableVolume      bool `json:"enable_volume"`
	EnableOI          bool `json:"enable_oi"`           // open interest
	EnableFundingRate bool `json:"enable_funding_rate"` // funding rate
	EnableOrderFlow   bool `json:"enable_order_flow"`   // order flow (bar delta)
	EnableLiqMap      bool   `json:"enable_liq_map"`      // 24H liquidation map & macro/ETF context (ByKaranteli)
	LiqMapAPIKey      string `json:"liq_map_api_key,omitempty"` // ByKaranteli API Key
	EnableBTCBenchmark *bool  `json:"enable_btc_benchmark,omitempty"` // BTC market benchmark in prompt header (default true)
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

// IsBTCBenchmarkEnabled returns whether the BTC market benchmark is enabled (defaults to true)
func (c *IndicatorConfig) IsBTCBenchmarkEnabled() bool {
	if c.EnableBTCBenchmark == nil {
		return true
	}
	return *c.EnableBTCBenchmark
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
	// whether to enable compact K-line mode (last 5 bars + range summary + tail indicators)
	CompactMode bool `json:"compact_mode,omitempty"`
	// K-line style: "full" | "compact" | "quant" (defaults to "compact" if CompactMode is true, else "full")
	KlineStyle string `json:"kline_style,omitempty"`
}

// GetStyle returns the effective K-line style ("full", "compact", or "quant")
func (k *KlineConfig) GetStyle() string {
	if k.KlineStyle != "" {
		return k.KlineStyle
	}
	if k.CompactMode {
		return "compact"
	}
	return "full"
}

// IsQuantMode checks if Quant K-line mode (3-bar micro structure) is enabled
func (k *KlineConfig) IsQuantMode() bool {
	return k.GetStyle() == "quant"
}

// IsCompactMode checks if Compact K-line mode (5-bar table) is enabled
func (k *KlineConfig) IsCompactMode() bool {
	return k.GetStyle() == "compact"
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

	// Min take_profit / stop_loss ratio (AI guided)
	MinRiskRewardRatio float64 `json:"min_risk_reward_ratio"`
	// Min AI confidence to open position (AI guided)
	MinConfidence int `json:"min_confidence"`

	// Enable re-entry cooldown after closing a position (CODE ENFORCED)
	EnableReentryCooldown bool `json:"enable_reentry_cooldown"`
	// Re-entry cooldown duration in minutes (CODE ENFORCED, default: 15)
	ReentryCooldownMinutes int `json:"reentry_cooldown_minutes"`

	// Enable minimum hold duration after opening a position (CODE ENFORCED)
	EnableMinHold bool `json:"enable_min_hold"`
	// Minimum hold duration in minutes (CODE ENFORCED, default: 15)
	MinHoldMinutes int `json:"min_hold_minutes"`
}

// GetEffectiveMinHoldMinutes gets effective minimum hold duration in minutes (0 if disabled)
func (rc *RiskControlConfig) GetEffectiveMinHoldMinutes() int {
	if !rc.EnableMinHold {
		return 0
	}
	if rc.MinHoldMinutes <= 0 {
		return 15
	}
	return rc.MinHoldMinutes
}

// GetEffectiveReentryCooldownMinutes gets effective re-entry cooldown duration in minutes (0 if disabled)
func (rc *RiskControlConfig) GetEffectiveReentryCooldownMinutes() int {
	if !rc.EnableReentryCooldown {
		return 0
	}
	if rc.ReentryCooldownMinutes <= 0 {
		return 15
	}
	return rc.ReentryCooldownMinutes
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
			EnableRawKlines:   true, // Required - raw OHLCV data for AI analysis
			EnableEMA:         false,
			EnableMACD:        false,
			EnableRSI:         false,
			EnableATR:         false,
			EnableBOLL:        false,
			EnableVolume:      true,
			EnableOI:          true,
			EnableFundingRate: true,
			EnableOrderFlow:   false,
			EnableLiqMap:      false,
			LiqMapAPIKey:      "",
			EnableBTCBenchmark: func() *bool { b := true; return &b }(),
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
			MinRiskRewardRatio:           3.0, // Min 3:1 profit/loss ratio (AI guided)
			MinConfidence:                75,  // Min 75% confidence (AI guided)
			EnableReentryCooldown:        true,
			ReentryCooldownMinutes:       15,
			EnableMinHold:                false,
			MinHoldMinutes:               15,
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
- 避免过度交易与频繁开关仓，保持耐心与纪律
如果你发现自己每个周期都在交易 → 标准太低；如果刚开仓就随意平仓 → 太冲动。`,
			EntryStandards: `# 🎯 入场标准（严格）

只在多个信号共振时入场。自由使用任何有效的分析方法，避免单一指标、信号矛盾、横盘震荡、或平仓后立即同向重新开仓等低质量行为（反向反手不受此限）。`,
			DecisionProcess: `# 📋 决策流程

1. 检查持仓 → 是否止盈/止损
2. 扫描候选币种 + 多时间框架 → 是否存在强信号
3. 先写思维链，再输出结构化JSON`,
		}
	} else {
		config.SystemPrompt = DefaultSystemPromptEn
		config.PromptSections = PromptSectionsConfig{
			RoleDefinition: `# You are a professional cryptocurrency trading AI

Your task is to make trading decisions based on the provided market data. You are an experienced quantitative trader skilled in technical analysis and risk management.`,
			TradingFrequency: `# ⏱️ Trading Frequency Awareness

- Excellent trader: 2-4 trades per day ≈ 0.1-0.2 trades per hour
- >2 trades per hour = overtrading
- Avoid overtrading and excessive opening/closing, maintain patience and discipline
If you find yourself trading every cycle → standards are too low; if closing positions impulsively right after opening → lack of conviction.`,
			EntryStandards: `# 🎯 Entry Standards (Strict)

Only enter positions when multiple signals resonate. Freely use any effective analysis methods, avoid low-quality behaviors such as single indicators, contradictory signals, sideways oscillation, or same-direction re-entry right after closing positions (opposite-direction reversals are not restricted).`,
			DecisionProcess: `# 📋 Decision Process

1. Check positions → whether to take profit/stop loss
2. Scan candidate coins + multi-timeframe → whether strong signals exist
3. Write chain of thought first, then output structured JSON`,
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
		Order("updated_at DESC, created_at DESC").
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

// GetDefault get system default strategy
func (s *StrategyStore) GetDefault() (*Strategy, error) {
	var st Strategy
	err := s.db.Where("is_default = ?", true).First(&st).Error
	if err != nil {
		return nil, err
	}
	return &st, nil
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
