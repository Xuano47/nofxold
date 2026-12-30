package trader

import (
	"bunnytrade/kernel"
	"bunnytrade/logger"
	"bunnytrade/market"
	"bunnytrade/mcp"
	"bunnytrade/store"
	"bunnytrade/trader/binance"
	"bunnytrade/trader/bitget"
	"bunnytrade/trader/gate"
	"bunnytrade/trader/hyperliquid"
	"bunnytrade/trader/okx"
	"bunnytrade/trader/syncctl"
	"encoding/json"
	"fmt"
	"math"
	"strings"
	"sync"
	"time"
)

// AutoTraderConfig auto trading configuration (simplified version - AI makes all decisions)
type AutoTraderConfig struct {
	// Trader identification
	ID         string // Trader unique identifier (for log directory, etc.)
	Name       string // Trader display name
	AIModel    string // AI model: "qwen" or "deepseek"
	AIProtocol string // Protocol: "openai" or "anthropic"

	// PrimaryModelLabel is the display name of the selected model (the ai_models
	// row name); empty falls back to the provider key. Recorded per decision so
	// fallback-produced decisions can be told apart later.
	PrimaryModelLabel string

	// Fallback is the optional second model, tried when the primary call fails.
	// nil means the trader runs with a single model, exactly as before.
	Fallback *AIClientSpec

	// Trading platform selection
	Exchange   string // Exchange type: "binance", "okx", "bitget", "gate" or "hyperliquid"
	ExchangeID string // Exchange account UUID (for multi-account support)

	// Binance API configuration
	BinanceAPIKey    string
	BinanceSecretKey string

	// OKX API configuration
	OKXAPIKey     string
	OKXSecretKey  string
	OKXPassphrase string

	// Bitget API configuration
	BitgetAPIKey     string
	BitgetSecretKey  string
	BitgetPassphrase string

	// Gate API configuration
	GateAPIKey    string
	GateSecretKey string

	// Hyperliquid configuration
	HyperliquidPrivateKey  string
	HyperliquidWalletAddr  string
	HyperliquidTestnet     bool
	HyperliquidUnifiedAcct bool // Unified Account mode: Spot USDC as Perp collateral

	// AI configuration
	UseQwen     bool
	DeepSeekKey string
	QwenKey     string

	// Custom AI API configuration
	CustomAPIURL    string
	CustomAPIKey    string
	CustomModelName string

	// Scan configuration
	ScanInterval     time.Duration // 有持仓时的扫描间隔（建议 3-10 分钟）
	IdleScanInterval time.Duration // 空仓时的扫描间隔；<=0 时回退为 ScanInterval

	// Account configuration
	InitialBalance float64 // Initial balance (for P&L calculation, must be set manually)

	// Risk control (only as hints, AI can make autonomous decisions)
	MaxDailyLoss    float64       // Maximum daily loss percentage (hint)
	MaxDrawdown     float64       // Maximum drawdown percentage (hint)
	StopTradingTime time.Duration // Pause duration after risk control triggers

	// Position mode
	IsCrossMargin bool // true=cross margin mode, false=isolated margin mode

	// Competition visibility
	ShowInCompetition bool // Whether to show in competition page

	// Advisory watch-only mode: polls market & AI decisions without placing or modifying any orders
	IsAdvisory bool

	// Telegram push settings
	NotifyTelegram bool
	NotifyDedup1h  bool // Advisory mode only: 1h anti-repeat cooldown per symbol+action

	// Strategy configuration (use complete strategy config)
	StrategyConfig    *store.StrategyConfig // Strategy configuration (includes coin sources, indicators, risk control, prompts, etc.)
	StrategyID        string                // Associated strategy ID used to refresh live strategy config
	StrategyConfigRaw string                // Raw strategy config JSON from DB, used to detect live edits
}

// AutoTrader automatic trader
type AutoTrader struct {
	id                    string // Trader unique identifier
	name                  string // Trader display name
	aiModel               string // AI model name
	exchange              string // Trading platform type (binance/bybit/etc or "virtual")
	exchangeID            string // Exchange account UUID
	showInCompetition     bool   // Whether to show in competition page
	isAdvisory            bool   // Read-only advisory mode (never places/cancels orders)
	config                AutoTraderConfig
	trader                Trader // Use Trader interface (supports multiple platforms)
	mcpClient             mcp.AIClient
	store                 *store.Store           // Data storage (decision records, etc.)
	strategyEngine        *kernel.StrategyEngine // Strategy engine (uses strategy configuration)
	cycleNumber           int                    // Current cycle number
	initialBalance        float64
	dailyPnL              float64
	customPrompt          string // Custom trading strategy prompt
	overrideBasePrompt    bool   // Whether to override base prompt
	lastResetTime         time.Time
	stopUntil             time.Time
	isRunning             bool
	isLoopRunning         bool               // True while Run() goroutine is still alive (even after Stop() is requested)
	isRunningMutex        sync.RWMutex       // Mutex to protect isRunning, isLoopRunning, stopMonitorCh, syncGen
	startTime             time.Time          // System start time
	callCount             int                // AI call count
	lastCycleHasPosition  bool               // 最近一轮结束时是否持有仓位（仅 Run 循环 goroutine 读写，用于选择下一轮间隔）
	positionFirstSeenTime map[string]int64   // Position first seen time (symbol_side -> timestamp in milliseconds)
	stopMonitorCh         chan struct{}      // Used to stop monitoring goroutine
	loopDoneCh            chan struct{}      // Closed when Run() and its monitor goroutines finish
	syncGen               uint64             // Generation token of this instance's OrderSync in syncctl
	monitorWg             sync.WaitGroup     // Used to wait for monitoring goroutine to finish
	peakPnLCache          map[string]float64 // Peak profit cache (symbol -> peak P&L percentage)
	peakPnLCacheMutex     sync.RWMutex       // Cache read-write lock
	lastBalanceSyncTime   time.Time          // Last balance sync time
	userID                string             // User ID

	// AI model fallback: nil/empty when the trader runs with a single model
	fallbackClient mcp.AIClient
	primaryLabel   string // display name of the primary model
	fallbackLabel  string // display name of the fallback model

	// Position memory: gives the AI continuity across decision cycles.
	// Key: "SYMBOL_side" (e.g. "ETHUSDT_long").
	// Entries are created on a successful open, updated on hold/update_stop_loss,
	// and deleted on a successful close or drawdown close.
	positionMemory      map[string]*positionMemoryEntry
	positionMemoryMutex sync.RWMutex

	// Automatic breakeven guards keyed by "NORMALIZEDSYMBOL_side".
	breakevenGuards      map[string]*breakevenGuard
	breakevenGuardsMutex sync.RWMutex

	// Telegram notification deduplication & test hooks
	telegramNotifyMu      sync.Mutex
	advisoryTelegramDedup map[string]time.Time
	alertTelegramDedup    map[string]time.Time
	telegramSendHook      func(htmlText string) error
	telegramLangOverride  string
}

// positionMemoryEntry holds the two fields that make up the position memory:
// the fixed entry anchor (thesis) written once at open, and the rolling
// one-sentence status note overwritten every hold / update_stop_loss cycle.
type positionMemoryEntry struct {
	Thesis     string // fixed anchor — set at open, never modified
	StatusNote string // rolling status — overwritten each cycle
}

// AIClientSpec describes one AI endpoint: the primary model or the fallback.
type AIClientSpec struct {
	Provider  string // "deepseek", "qwen", "claude", "kimi", "gemini", "grok", "openai", "minimax", "custom"
	Protocol  string // "openai" or "anthropic"
	APIKey    string
	APIURL    string
	ModelName string
	Label     string // human-readable name, used in logs and decision records
}

// buildAIClient constructs an AI client for the given spec.
//
// Every client is built with a single attempt: the retry policy — retry a fast
// failure once, switch model on a slow (timeout) failure — lives at the call
// site in runCycle, so the decision budget has exactly one owner. Leaving the
// client's own retry enabled would stack two retry layers (2 x 180s each) and
// blow past the 10-minute cycle.
//
// The "custom" provider has no options constructor and keeps the package
// default retry count.
func buildAIClient(spec AIClientSpec, traderName string) (mcp.AIClient, error) {
	one := mcp.WithMaxRetries(1)

	var client mcp.AIClient
	if spec.Protocol == "anthropic" || (spec.Protocol == "" && spec.Provider == "claude") {
		client = mcp.NewClaudeClientWithOptions(one)
	} else {
		switch spec.Provider {
		case "claude", "openai":
			client = mcp.NewOpenAIClientWithOptions(one)
		case "kimi":
			client = mcp.NewKimiClientWithOptions(one)
		case "gemini":
			client = mcp.NewGeminiClientWithOptions(one)
		case "grok":
			client = mcp.NewGrokClientWithOptions(one)
		case "minimax":
			client = mcp.NewMiniMaxClientWithOptions(one)
		case "qwen":
			client = mcp.NewQwenClientWithOptions(one)
		case "custom":
			client = mcp.New()
		default: // deepseek or empty
			client = mcp.NewDeepSeekClientWithOptions(one)
		}
	}

	client.SetAPIKey(spec.APIKey, spec.APIURL, spec.ModelName)
	protoLabel := "OpenAI"
	if spec.Protocol == "anthropic" || (spec.Protocol == "" && spec.Provider == "claude") {
		protoLabel = "Anthropic"
	}
	logger.Infof("🤖 [%s] Using %s AI (Protocol: %s)", traderName, spec.Label, protoLabel)
	return client, nil
}

// aiProviderLabel maps a provider key to its display name for logs.
func aiProviderLabel(provider string) string {
	switch provider {
	case "claude":
		return "Claude"
	case "kimi":
		return "Kimi (Moonshot)"
	case "gemini":
		return "Google Gemini"
	case "grok":
		return "xAI Grok"
	case "openai":
		return "OpenAI"
	case "minimax":
		return "MiniMax"
	case "qwen":
		return "Alibaba Cloud Qwen"
	case "custom":
		return "custom"
	default:
		return "DeepSeek"
	}
}

// NewAutoTrader creates an automatic trader
// st parameter is used to store decision records to database
func NewAutoTrader(config AutoTraderConfig, st *store.Store, userID string) (*AutoTrader, error) {
	// Set default values
	if config.ID == "" {
		config.ID = "default_trader"
	}
	if config.Name == "" {
		config.Name = "Default Trader"
	}
	if config.AIModel == "" {
		if config.UseQwen {
			config.AIModel = "qwen"
		} else {
			config.AIModel = "deepseek"
		}
	}

	// Initialize AI client based on provider
	var mcpClient mcp.AIClient
	aiModel := config.AIModel
	if config.UseQwen && aiModel == "" {
		aiModel = "qwen"
	}

	// Build the primary client. Key precedence mirrors the original logic: a
	// provider-specific key wins over the generic custom key.
	primaryKey := config.CustomAPIKey
	switch aiModel {
	case "qwen":
		if config.QwenKey != "" {
			primaryKey = config.QwenKey
		}
	case "deepseek":
		if config.DeepSeekKey != "" {
			primaryKey = config.DeepSeekKey
		}
	}

	primaryLabel := config.PrimaryModelLabel
	if primaryLabel == "" {
		primaryLabel = aiModel
	}
	var buildErr error
	mcpClient, buildErr = buildAIClient(AIClientSpec{
		Provider:  aiModel,
		Protocol:  config.AIProtocol,
		APIKey:    primaryKey,
		APIURL:    config.CustomAPIURL,
		ModelName: config.CustomModelName,
		Label:     primaryLabel,
	}, config.Name)
	if buildErr != nil {
		return nil, buildErr
	}

	// Optional fallback model, used when the primary call fails (see runCycle).
	var (
		fallbackClient mcp.AIClient
		fallbackLabel  string
	)
	if spec := config.Fallback; spec != nil {
		fallbackClient, buildErr = buildAIClient(*spec, config.Name+" fallback")
		if buildErr != nil {
			return nil, buildErr
		}
		fallbackLabel = spec.Label
		if fallbackLabel == "" {
			fallbackLabel = spec.Provider
		}
		logger.Infof("🛟 [%s] Fallback model configured: %s", config.Name, fallbackLabel)
	}

	if config.CustomAPIURL != "" || config.CustomModelName != "" {
		logger.Infof("🔧 [%s] Custom config - URL: %s, Model: %s", config.Name, config.CustomAPIURL, config.CustomModelName)
	}

	if config.IsAdvisory {
		config.ShowInCompetition = false
	}

	// Create corresponding trader based on configuration
	var trader Trader
	var err error

	if config.IsAdvisory && (config.Exchange == "" || config.Exchange == "virtual") {
		config.Exchange = "virtual"
		if config.InitialBalance <= 0 {
			config.InitialBalance = DefaultAdvisoryVirtualBalance
		}
		logger.Infof("👁️ [%s] Using Virtual Read-Only account (%.2f USDT, advisory mode)", config.Name, config.InitialBalance)
		trader = NewVirtualReadOnlyTrader(config.InitialBalance)
	} else {
		// Set default trading platform
		if config.Exchange == "" {
			config.Exchange = "binance"
		}

		// Record position mode (general)
		marginModeStr := "Cross Margin"
		if !config.IsCrossMargin {
			marginModeStr = "Isolated Margin"
		}
		logger.Infof("📊 [%s] Position mode: %s (advisory=%v)", config.Name, marginModeStr, config.IsAdvisory)

		switch config.Exchange {
		case "binance":
			logger.Infof("🏦 [%s] Using Binance Futures trading", config.Name)
			trader = binance.NewFuturesTrader(config.BinanceAPIKey, config.BinanceSecretKey, userID)
		case "okx":
			logger.Infof("🏦 [%s] Using OKX Futures trading", config.Name)
			trader = okx.NewOKXTrader(config.OKXAPIKey, config.OKXSecretKey, config.OKXPassphrase)
		case "bitget":
			logger.Infof("🏦 [%s] Using Bitget Futures trading", config.Name)
			trader = bitget.NewBitgetTrader(config.BitgetAPIKey, config.BitgetSecretKey, config.BitgetPassphrase)
		case "gate":
			logger.Infof("🏦 [%s] Using Gate.io Futures trading", config.Name)
			trader = gate.NewGateTrader(config.GateAPIKey, config.GateSecretKey)
		case "hyperliquid":
			logger.Infof("🏦 [%s] Using Hyperliquid trading", config.Name)
			trader, err = hyperliquid.NewHyperliquidTrader(config.HyperliquidPrivateKey, config.HyperliquidWalletAddr, config.HyperliquidTestnet, config.HyperliquidUnifiedAcct)
			if err != nil {
				return nil, fmt.Errorf("failed to initialize Hyperliquid trader: %w", err)
			}
		default:
			return nil, fmt.Errorf("unsupported trading platform: %s", config.Exchange)
		}
	}

	// Validate initial balance configuration, auto-fetch from exchange if 0
	if config.InitialBalance <= 0 {
		logger.Infof("📊 [%s] Initial balance not set, attempting to fetch current balance from exchange...", config.Name)
		account, err := trader.GetBalance()
		if err != nil {
			return nil, fmt.Errorf("initial balance not set and unable to fetch balance from exchange: %w", err)
		}
		// Try multiple balance field names (different exchanges return different formats)
		balanceKeys := []string{"total_equity", "totalWalletBalance", "wallet_balance", "totalEq", "balance"}
		var foundBalance float64
		for _, key := range balanceKeys {
			if balance, ok := account[key].(float64); ok && balance > 0 {
				foundBalance = balance
				break
			}
		}
		if foundBalance > 0 {
			config.InitialBalance = foundBalance
			logger.Infof("✓ [%s] Auto-fetched initial balance: %.2f USDT", config.Name, foundBalance)
			// Save to database so it persists across restarts
			if st != nil {
				if err := st.Trader().UpdateInitialBalance(userID, config.ID, foundBalance); err != nil {
					logger.Infof("⚠️  [%s] Failed to save initial balance to database: %v", config.Name, err)
				} else {
					logger.Infof("✓ [%s] Initial balance saved to database", config.Name)
				}
			}
		} else {
			config.InitialBalance = 0
			logger.Warnf("⚠️ [%s] Exchange balance is 0 USDT; starting with initial_balance=0 (will auto-initialize once balance > 0)", config.Name)
		}
	}

	// Get last cycle number (for recovery)
	var cycleNumber int
	if st != nil {
		cycleNumber, _ = st.Decision().GetLastCycleNumber(config.ID)
		logger.Infof("📊 [%s] Decision records will be stored to database", config.Name)
	}

	// Create strategy engine (must have strategy config)
	if config.StrategyConfig == nil {
		return nil, fmt.Errorf("[%s] strategy not configured", config.Name)
	}
	strategyEngine := kernel.NewStrategyEngine(config.StrategyConfig)
	logger.Infof("✓ [%s] Using strategy engine (strategy configuration loaded)", config.Name)

	return &AutoTrader{
		id:                    config.ID,
		name:                  config.Name,
		aiModel:               config.AIModel,
		exchange:              config.Exchange,
		exchangeID:            config.ExchangeID,
		showInCompetition:     !config.IsAdvisory && config.ShowInCompetition,
		isAdvisory:            config.IsAdvisory,
		config:                config,
		trader:                trader,
		mcpClient:             mcpClient,
		fallbackClient:        fallbackClient,
		primaryLabel:          primaryLabel,
		fallbackLabel:         fallbackLabel,
		store:                 st,
		strategyEngine:        strategyEngine,
		cycleNumber:           cycleNumber,
		initialBalance:        config.InitialBalance,
		lastResetTime:         time.Now(),
		startTime:             time.Now(),
		callCount:             0,
		isRunning:             false,
		positionFirstSeenTime: make(map[string]int64),
		stopMonitorCh:         make(chan struct{}),
		monitorWg:             sync.WaitGroup{},
		peakPnLCache:          make(map[string]float64),
		peakPnLCacheMutex:     sync.RWMutex{},
		lastBalanceSyncTime:   time.Now(),
		userID:                userID,
		positionMemory:        make(map[string]*positionMemoryEntry),
	}, nil
}

// reloadStrategyConfigIfChanged re-reads the strategy from the DB and rebuilds
// the strategy engine when it has been edited, so prompt/risk changes take
// effect without restarting the trader.
func (at *AutoTrader) reloadStrategyConfigIfChanged() error {
	if at == nil || at.store == nil || at.config.StrategyID == "" {
		return nil
	}

	strategy, err := at.store.Strategy().Get(at.userID, at.config.StrategyID)
	if err != nil {
		return fmt.Errorf("failed to load strategy %s: %w", at.config.StrategyID, err)
	}

	if at.strategyEngine != nil && strategy.Config == at.config.StrategyConfigRaw {
		return nil
	}

	strategyConfig, err := strategy.ParseConfig()
	if err != nil {
		return fmt.Errorf("failed to parse strategy %s: %w", strategy.Name, err)
	}

	at.config.StrategyConfig = strategyConfig
	at.config.StrategyConfigRaw = strategy.Config
	at.strategyEngine = kernel.NewStrategyEngine(strategyConfig)
	logger.Infof("🔄 Strategy config refreshed from DB: %s", strategy.Name)
	return nil
}

// Run runs the automatic trading main loop
func (at *AutoTrader) Run() error {
	at.isRunningMutex.Lock()
	if at.isRunning || at.isLoopRunning {
		at.isRunningMutex.Unlock()
		logger.Warnf("⚠️  [%s] Trading loop is already running, ignoring duplicate Run() call", at.name)
		return nil
	}
	stopCh := make(chan struct{})
	doneCh := make(chan struct{})
	at.stopMonitorCh = stopCh
	at.loopDoneCh = doneCh
	at.isRunning = true
	at.isLoopRunning = true
	at.syncGen = 0
	at.isRunningMutex.Unlock()

	at.startTime = time.Now()

	if at.isAdvisory {
		logger.Info("👁️ AI advisory watch system started (read-only mode, no orders will be placed)")
	} else {
		logger.Info("🚀 AI-driven automatic trading system started")
	}
	logger.Infof("💰 Initial balance: %.2f USDT", at.initialBalance)
	logger.Infof("⚙️  Scan interval: %v (with positions) / %v (flat)", at.config.ScanInterval, at.nextScanInterval(false))
	logger.Info("🤖 AI will make full decisions on leverage, position size, stop loss/take profit, etc.")
	at.monitorWg.Add(1)
	defer func() {
		at.monitorWg.Done()
		at.isRunningMutex.Lock()
		at.isRunning = false
		at.isLoopRunning = false
		at.isRunningMutex.Unlock()
		close(doneCh)
	}()

	if !at.isAdvisory {
		// Start drawdown monitoring
		at.startDrawdownMonitor(stopCh)

		// Start automatic breakeven guard (REST polling of GetMarketPrice)
		at.startBreakevenMonitor(stopCh)

		// Start Hyperliquid order sync if using Hyperliquid exchange
		if at.exchange == "hyperliquid" {
			if hyperliquidTrader, ok := at.trader.(*hyperliquid.HyperliquidTrader); ok && at.store != nil {
				hyperliquidTrader.StartOrderSync(at.id, at.exchangeID, at.exchange, at.store, 30*time.Second)
				logger.Infof("🔄 [%s] Hyperliquid order+position sync enabled (every 30s)", at.name)
			}
		}

		// Start OKX order sync if using OKX exchange
		if at.exchange == "okx" {
			if okxTrader, ok := at.trader.(*okx.OKXTrader); ok && at.store != nil {
				okxTrader.StartOrderSync(at.id, at.exchangeID, at.exchange, at.store, 30*time.Second)
				logger.Infof("🔄 [%s] OKX order+position sync enabled (every 30s)", at.name)
			}
		}

		// Start Bitget order sync if using Bitget exchange
		if at.exchange == "bitget" {
			if bitgetTrader, ok := at.trader.(*bitget.BitgetTrader); ok && at.store != nil {
				bitgetTrader.StartOrderSync(at.id, at.exchangeID, at.exchange, at.store, 30*time.Second)
				logger.Infof("🔄 [%s] Bitget order+position sync enabled (every 30s)", at.name)
			}
		}

		// Start Binance order sync if using Binance exchange
		if at.exchange == "binance" {
			if binanceTrader, ok := at.trader.(*binance.FuturesTrader); ok && at.store != nil {
				binanceTrader.StartOrderSync(at.id, at.exchangeID, at.exchange, at.store, 30*time.Second)
				logger.Infof("🔄 [%s] Binance order+position sync enabled (every 30s)", at.name)
			}
		}

		// Start Gate order sync if using Gate exchange
		if at.exchange == "gate" {
			if gateTrader, ok := at.trader.(*gate.GateTrader); ok && at.store != nil {
				gateTrader.StartOrderSync(at.id, at.exchangeID, at.exchange, at.store, 30*time.Second)
				logger.Infof("🔄 [%s] Gate order+position sync enabled (every 30s)", at.name)
			}
		}
	}

	at.isRunningMutex.Lock()
	at.syncGen = syncctl.CurrentGen(at.id)
	at.isRunningMutex.Unlock()

	// 若启动时刻距离下一个整点 K 线收盘（+3s 落盘缓冲）不足 30s，则等待对齐后再跑首轮，避免紧挨着连跑两次；否则首轮立即执行
	if initWait := initialKlineAlignWait(time.Now(), at.nextScanInterval(false)); initWait > 0 {
		targetUTC := time.Now().UTC().Add(initWait).Format("15:04:05")
		logger.Infof("⏳ [%s] Aligning initial cycle to K-line close at %s UTC (in %v)", at.name, targetUTC, initWait.Round(time.Second))
		initTimer := time.NewTimer(initWait)
		select {
		case <-initTimer.C:
		case <-stopCh:
			initTimer.Stop()
			logger.Infof("[%s] ⏹ Stop signal received before initial aligned cycle, exiting", at.name)
			return nil
		}
	}

	// 执行首轮
	cycleErr := at.runCycle()
	if cycleErr != nil {
		logger.Infof("❌ Execution failed: %v", cycleErr)
	}

	// 动态间隔 + 自然时钟整点 K 线收盘对齐（+3s 落盘缓冲，消除 AI 思考耗时累积漂移）
	now := time.Now()
	firstWait := at.nextAlignedScanWait(now, cycleErr != nil)
	logger.Infof("⏱ Next AI cycle aligned to %s UTC (in %v, cadence=%v, open_positions=%v)",
		now.UTC().Add(firstWait).Format("15:04:05"), firstWait.Round(time.Second), at.nextScanInterval(cycleErr != nil), at.lastCycleHasPosition)
	timer := time.NewTimer(firstWait)
	defer timer.Stop()

	for {
		at.isRunningMutex.RLock()
		running := at.isRunning
		at.isRunningMutex.RUnlock()

		if !running {
			break
		}

		select {
		case <-timer.C:
			cycleErr = at.runCycle()
			if cycleErr != nil {
				logger.Infof("❌ Execution failed: %v", cycleErr)
			}
			now = time.Now()
			wait := at.nextAlignedScanWait(now, cycleErr != nil)
			logger.Infof("⏱ Next AI cycle aligned to %s UTC (in %v, cadence=%v, open_positions=%v)",
				now.UTC().Add(wait).Format("15:04:05"), wait.Round(time.Second), at.nextScanInterval(cycleErr != nil), at.lastCycleHasPosition)
			timer.Reset(wait)
		case <-stopCh:
			logger.Infof("[%s] ⏹ Stop signal received, exiting automatic trading main loop", at.name)
			return nil
		}
	}

	return nil
}

const (
	// klineCloseAlignOffset adds a 3-second buffer after each wall-clock K-line
	// boundary (e.g. :00:03, :05:03, :15:03) so exchange candles and taker
	// volumes have cleanly settled before market data is pulled.
	klineCloseAlignOffset    = 3 * time.Second
	startupSnapThreshold     = 30 * time.Second
	minPostCycleBoundaryWait = 15 * time.Second
)

// initialKlineAlignWait returns a short delay (<= 30s) only when `now` is right
// before an upcoming aligned K-line close (+3s). Otherwise returns 0 so clicking
// Start gives immediate feedback and snaps to the clock starting on cycle #2.
func initialKlineAlignWait(now time.Time, interval time.Duration) time.Duration {
	if interval < time.Minute || (24*time.Hour)%interval != 0 {
		return 0
	}
	wait := alignedKlineWaitFrom(now, interval, 0)
	if wait > 0 && wait <= startupSnapThreshold {
		return wait
	}
	return 0
}

// alignedKlineWaitFrom computes the duration from `now` until the next UTC
// multiple of `interval` plus klineCloseAlignOffset (+3s), advancing to the
// following boundary if the nearest one is already past or closer than `minWait`.
func alignedKlineWaitFrom(now time.Time, interval, minWait time.Duration) time.Duration {
	if interval < time.Minute {
		if interval <= 0 {
			return 3 * time.Minute
		}
		return interval
	}
	nowUTC := now.UTC()
	if (24*time.Hour)%interval != 0 {
		// Non-divisor custom interval (e.g. 7m): advance by interval and snap to :03s of that minute.
		target := nowUTC.Add(interval).Truncate(time.Minute).Add(klineCloseAlignOffset)
		for target.Sub(nowUTC) <= 0 || target.Sub(nowUTC) < minWait {
			target = target.Add(time.Minute)
		}
		return target.Sub(nowUTC)
	}

	intervalMs := interval.Milliseconds()
	nowMs := nowUTC.UnixMilli()
	boundaryMs := (nowMs / intervalMs) * intervalMs
	target := time.UnixMilli(boundaryMs).UTC().Add(klineCloseAlignOffset)
	for target.Sub(nowUTC) <= 0 || target.Sub(nowUTC) < minWait {
		boundaryMs += intervalMs
		target = time.UnixMilli(boundaryMs).UTC().Add(klineCloseAlignOffset)
	}
	return target.Sub(nowUTC)
}

// nextAlignedScanWait returns the wall-clock-aligned wait duration until the next scan.
func (at *AutoTrader) nextAlignedScanWait(now time.Time, cycleFailed bool) time.Duration {
	interval := at.nextScanInterval(cycleFailed)
	return alignedKlineWaitFrom(now, interval, minPostCycleBoundaryWait)
}

// nextScanInterval 返回当前生效的扫描周期配置（有持仓/报错用 ScanInterval，空仓用 IdleScanInterval）。
// 出错时保守使用持仓间隔（更快恢复风控响应）；IdleScanInterval<=0 时回退到 ScanInterval。
func (at *AutoTrader) nextScanInterval(cycleFailed bool) time.Duration {
	active := at.config.ScanInterval
	if active <= 0 {
		active = 3 * time.Minute
	}
	if cycleFailed || at.lastCycleHasPosition {
		return active
	}
	if at.config.IdleScanInterval > 0 {
		return at.config.IdleScanInterval
	}
	return active
}

// Stop signals the automatic trading loop and its generation-matched OrderSync to stop
// without blocking on an in-flight AI HTTP call. Use WaitStopped to wait for loop exit.
func (at *AutoTrader) Stop() {
	at.isRunningMutex.Lock()
	wasRunning := at.isRunning
	at.isRunning = false
	stopCh := at.stopMonitorCh
	syncGen := at.syncGen
	at.isRunningMutex.Unlock()

	if stopCh != nil {
		select {
		case <-stopCh:
		default:
			close(stopCh)
		}
	}
	syncctl.StopIfGen(at.id, syncGen)
	if wasRunning {
		logger.Infof("[%s] ⏹ Automatic trading system stop signal sent", at.name)
	}
}

// WaitStopped waits up to timeout for the Run() loop to exit.
// Returns true if the loop is not running or exited before timeout.
func (at *AutoTrader) WaitStopped(timeout time.Duration) bool {
	at.isRunningMutex.RLock()
	running := at.isLoopRunning
	doneCh := at.loopDoneCh
	at.isRunningMutex.RUnlock()

	if !running || doneCh == nil {
		return true
	}
	if timeout <= 0 {
		select {
		case <-doneCh:
			return true
		default:
			return false
		}
	}
	timer := time.NewTimer(timeout)
	defer timer.Stop()
	select {
	case <-doneCh:
		return true
	case <-timer.C:
		return false
	}
}

// usableDecision reports whether a call produced something we can act on.
//
// A provider can answer HTTP 200 with an empty body — seen with reasoning-style
// models that keep their text in a separate reasoning field, and with flaky
// endpoints that return nothing after a long wait. A reply can also carry prose
// (or stop mid-sentence) without ever containing a structured decision — the
// parser then synthesizes a safe wait and flags it as FullDecision.SafeFallback.
// Neither is a success: there is no decision to execute, so both must take the
// same path as a failed call (retry, then fall back).
func usableDecision(d *kernel.FullDecision, err error) bool {
	return err == nil && d != nil && strings.TrimSpace(d.RawResponse) != "" && !d.SafeFallback
}

// unusableDecisionError names why a call produced nothing actionable: an empty
// body, or a reply that never contained a structured decision.
func unusableDecisionError(d *kernel.FullDecision, role string) error {
	if d != nil && d.SafeFallback {
		return fmt.Errorf("%s returned no structured decision", role)
	}
	return fmt.Errorf("%s returned an empty response", role)
}

// requestDecision runs the primary model and applies the retry/fallback policy.
// It returns the decision, the label of the model that produced it (empty when
// nothing succeeded), and the error.
func (at *AutoTrader) requestDecision(ctx *kernel.Context) (*kernel.FullDecision, string, error) {
	start := time.Now()
	decision, err := kernel.GetFullDecisionWithStrategy(ctx, at.mcpClient, at.strategyEngine, "balanced")
	if usableDecision(decision, err) {
		return decision, at.primaryLabel, nil
	}

	if at.fallbackClient == nil {
		// Single-model trader: retry once since there is no fallback model to
		// switch to.
		logger.Infof("⚡ [%s] Primary model (%s) produced no usable decision (%v), retrying once",
			at.name, at.primaryLabel, time.Since(start).Round(time.Second))
		decision, err = kernel.GetFullDecisionWithStrategy(ctx, at.mcpClient, at.strategyEngine, "balanced")
		if usableDecision(decision, err) {
			return decision, at.primaryLabel, nil
		}
		if err == nil && !usableDecision(decision, err) {
			err = unusableDecisionError(decision, "primary model")
		}
		return decision, at.primaryLabel, err
	}

	logger.Infof("⚠️ [%s] Primary model (%s) produced no usable decision after %v, switching to fallback model (%s)",
		at.name, at.primaryLabel, time.Since(start).Round(time.Second), at.fallbackLabel)
	fbDecision, fbErr := kernel.GetFullDecisionWithStrategy(ctx, at.fallbackClient, at.strategyEngine, "balanced")
	if !usableDecision(fbDecision, fbErr) {
		if fbErr == nil {
			fbErr = unusableDecisionError(fbDecision, "fallback model")
		}
		logger.Infof("❌ [%s] Fallback model (%s) also failed: %v", at.name, at.fallbackLabel, fbErr)
		// Return the unusable decision as well: the cycle fails either way, and
		// this keeps the raw reply and parse diagnosis in the decision record.
		return fbDecision, at.fallbackLabel, fbErr
	}
	logger.Infof("✅ [%s] Decision produced by fallback model (%s)", at.name, at.fallbackLabel)
	return fbDecision, at.fallbackLabel, nil
}

// runCycle runs one trading cycle (using AI full decision-making)
func (at *AutoTrader) runCycle() error {
	at.callCount++

	logger.Info("\n" + strings.Repeat("=", 70) + "\n")
	logger.Infof("⏰ %s - AI decision cycle #%d", time.Now().Format("2006-01-02 15:04:05"), at.callCount)
	logger.Info(strings.Repeat("=", 70))

	// 0. Check if trader is stopped (early exit to prevent trades after Stop() is called)
	at.isRunningMutex.RLock()
	running := at.isRunning
	at.isRunningMutex.RUnlock()
	if !running {
		logger.Infof("⏹ Trader is stopped, aborting cycle #%d", at.callCount)
		return nil
	}

	if err := at.reloadStrategyConfigIfChanged(); err != nil {
		logger.Warnf("⚠️ Strategy refresh failed, using current in-memory config: %v", err)
	}

	// Create decision record
	record := &store.DecisionRecord{
		ExecutionLog: []string{},
		Success:      true,
	}

	// 1. Check if trading needs to be stopped
	if time.Now().Before(at.stopUntil) {
		remaining := at.stopUntil.Sub(time.Now())
		logger.Infof("⏸ Risk control: Trading paused, remaining %.0f minutes", remaining.Minutes())
		record.Success = false
		record.ErrorMessage = fmt.Sprintf("Risk control paused, remaining %.0f minutes", remaining.Minutes())
		at.saveDecision(record)
		return nil
	}

	// 2. Reset daily P&L (reset every day)
	if time.Since(at.lastResetTime) > 24*time.Hour {
		at.dailyPnL = 0
		at.lastResetTime = time.Now()
		logger.Info("📅 Daily P&L reset")
	}

	// 4. Collect trading context
	ctx, err := at.buildTradingContext()
	if err != nil {
		record.Success = false
		record.ErrorMessage = fmt.Sprintf("Failed to build trading context: %v", err)
		at.saveDecision(record)
		at.notifyCycleErrorOnTelegram("context", err)
		return fmt.Errorf("failed to build trading context: %w", err)
	}

	// Save equity snapshot independently (decoupled from AI decision, used for drawing profit curve)
	// NOTE: Must be called BEFORE candidate coins check to ensure equity is always recorded
	at.saveEquitySnapshot(ctx)

	// 记录本轮结束时的真实持仓状态，供 Run 主循环选择下一轮扫描间隔。
	// 覆盖全部平仓路径（AI 平仓 / 手动平仓 / 交易所止损失效同步 / 紧急平仓）。
	at.lastCycleHasPosition = len(ctx.Positions) > 0

	// 如果既没有候选币种也没有当前持仓，记录但不报错；只要有持仓就必须继续跑周期做风控
	if len(ctx.CandidateCoins) == 0 && len(ctx.Positions) == 0 {
		logger.Infof("ℹ️  No candidate coins or open positions available, skipping this cycle")
		record.Success = true // 不是错误，只是没有候选币与持仓
		record.ExecutionLog = append(record.ExecutionLog, "No candidate coins or open positions available, cycle skipped")
		record.AccountState = store.AccountSnapshot{
			TotalBalance:          ctx.Account.TotalEquity,
			AvailableBalance:      ctx.Account.AvailableBalance,
			TotalUnrealizedProfit: ctx.Account.UnrealizedPnL,
			PositionCount:         ctx.Account.PositionCount,
			InitialBalance:        at.initialBalance,
		}
		at.saveDecision(record)
		return nil
	}

	logger.Info(strings.Repeat("=", 70))
	for _, coin := range ctx.CandidateCoins {
		record.CandidateCoins = append(record.CandidateCoins, coin.Symbol)
	}

	logger.Infof("📊 Account equity: %.2f USDT | Available: %.2f USDT | Positions: %d",
		ctx.Account.TotalEquity, ctx.Account.AvailableBalance, ctx.Account.PositionCount)

	// 5. Use strategy engine to call AI for decision (with retry/fallback policy)
	logger.Infof("🤖 Requesting AI analysis and decision... [Strategy Engine]")
	aiDecision, modelUsed, err := at.requestDecision(ctx)
	if modelUsed != "" {
		record.AIModelUsed = modelUsed
	}

	if aiDecision != nil && aiDecision.AIRequestDurationMs > 0 {
		record.AIRequestDurationMs = aiDecision.AIRequestDurationMs
		logger.Infof("⏱️ AI call duration: %.2f seconds", float64(record.AIRequestDurationMs)/1000)
		record.ExecutionLog = append(record.ExecutionLog,
			fmt.Sprintf("AI call duration: %d ms", record.AIRequestDurationMs))
	}

	// Save chain of thought, decisions, and input prompt even if there's an error (for debugging)
	if aiDecision != nil {
		record.SystemPrompt = aiDecision.SystemPrompt // Save system prompt
		record.InputPrompt = aiDecision.UserPrompt
		record.CoTTrace = aiDecision.CoTTrace
		record.RawResponse = aiDecision.RawResponse // Save raw AI response for debugging
		if len(aiDecision.Decisions) > 0 {
			decisionJSON, _ := json.MarshalIndent(aiDecision.Decisions, "", "  ")
			record.DecisionJSON = string(decisionJSON)
		}
	}

	if err != nil {
		record.Success = false
		record.ErrorMessage = fmt.Sprintf("Failed to get AI decision: %v", err)

		// Print system prompt and AI chain of thought (output even with errors for debugging)
		if aiDecision != nil {
			logger.Info("\n" + strings.Repeat("=", 70) + "\n")
			logger.Infof("📋 System prompt (error case)")
			logger.Info(strings.Repeat("=", 70))
			logger.Info(aiDecision.SystemPrompt)
			logger.Info(strings.Repeat("=", 70))

			if aiDecision.CoTTrace != "" {
				logger.Info("\n" + strings.Repeat("-", 70) + "\n")
				logger.Info("💭 AI chain of thought analysis (error case):")
				logger.Info(strings.Repeat("-", 70))
				logger.Info(aiDecision.CoTTrace)
				logger.Info(strings.Repeat("-", 70))
			}
		}

		at.saveDecision(record)
		at.notifyCycleErrorOnTelegram("ai_decision", err)
		return fmt.Errorf("failed to get AI decision: %w", err)
	}

	// // 5. Print system prompt
	// logger.Infof("\n" + strings.Repeat("=", 70))
	// logger.Infof("📋 System prompt [template: %s]", at.systemPromptTemplate)
	// logger.Info(strings.Repeat("=", 70))
	// logger.Info(decision.SystemPrompt)
	// logger.Infof(strings.Repeat("=", 70) + "\n")

	// 6. Print AI chain of thought
	// logger.Infof("\n" + strings.Repeat("-", 70))
	// logger.Info("💭 AI chain of thought analysis:")
	// logger.Info(strings.Repeat("-", 70))
	// logger.Info(decision.CoTTrace)
	// logger.Infof(strings.Repeat("-", 70) + "\n")

	// 7. Print AI decisions
	// logger.Infof("📋 AI decision list (%d items):\n", len(kernel.Decisions))
	// for i, d := range kernel.Decisions {
	//     logger.Infof("  [%d] %s: %s - %s", i+1, d.Symbol, d.Action, d.Reasoning)
	//     if d.Action == "open_long" || d.Action == "open_short" {
	//        logger.Infof("      Leverage: %dx | Position: %.2f USDT | Stop loss: %.4f | Take profit: %.4f",
	//           d.Leverage, d.PositionSizeUSD, d.StopLoss, d.TakeProfit)
	//     }
	// }
	logger.Info()
	logger.Info(strings.Repeat("-", 70))
	// 8. Sort decisions: ensure close positions first, then open positions (prevent position stacking overflow)
	logger.Info(strings.Repeat("-", 70))

	// 8. Sort decisions: ensure close positions first, then open positions (prevent position stacking overflow)
	sortedDecisions := sortDecisionsByPriority(aiDecision.Decisions)

	logger.Info("🔄 Execution order (optimized): Close positions first → Open positions later")
	for i, d := range sortedDecisions {
		logger.Infof("  [%d] %s %s", i+1, d.Symbol, d.Action)
	}
	logger.Info()

	// Check if trader is stopped before executing any decisions (prevent trades after Stop())
	at.isRunningMutex.RLock()
	running = at.isRunning
	at.isRunningMutex.RUnlock()
	if !running {
		logger.Infof("⏹ Trader stopped before decision execution, aborting cycle #%d", at.callCount)
		return nil
	}

	// Track symbols whose close already executed in this cycle. ctx is a snapshot
	// taken once at cycle start, so without this a same-cycle reversal (close then
	// open the opposite side) would be judged against the stale position.
	closedThisCycle := make(map[string]string)

	// Execute decisions and record results
	for _, d := range sortedDecisions {
		// Check if trader is stopped before each decision (allow immediate stop during execution)
		at.isRunningMutex.RLock()
		running = at.isRunning
		at.isRunningMutex.RUnlock()
		if !running {
			logger.Infof("⏹ Trader stopped during decision execution, aborting remaining decisions")
			break
		}

		actionRecord := store.DecisionAction{
			Action:     d.Action,
			Symbol:     d.Symbol,
			Quantity:   0,
			Leverage:   d.Leverage,
			Price:      0,
			StopLoss:   d.StopLoss,
			TakeProfit: d.TakeProfit,
			Confidence: d.Confidence,
			Reasoning:  resolveActionReasoning(d),
			Timestamp:  time.Now().UTC(),
			Success:    false,
		}

		if !at.isAdvisory {
			if reason := at.tradeThrottleReason(d, ctx, closedThisCycle); reason != "" {
				logger.Warnf("🧊 %s %s blocked: %s", d.Symbol, d.Action, reason)
				actionRecord.Error = reason
				record.ExecutionLog = append(record.ExecutionLog, fmt.Sprintf("🧊 %s %s blocked: %s", d.Symbol, d.Action, reason))
				record.Decisions = append(record.Decisions, actionRecord)
				continue
			}
		}

		if err := at.executeDecisionWithRecord(&d, &actionRecord); err != nil {
			logger.Infof("❌ Failed to execute decision (%s %s): %v", d.Symbol, d.Action, err)
			actionRecord.Error = err.Error()
			record.ExecutionLog = append(record.ExecutionLog, fmt.Sprintf("❌ %s %s failed: %v", d.Symbol, d.Action, err))
			at.notifyDecisionActionOnTelegram(actionRecord, at.cycleNumber+1, time.Now())
		} else {
			actionRecord.Success = true
			at.notifyDecisionActionOnTelegram(actionRecord, at.cycleNumber+1, time.Now())
			if at.isAdvisory {
				record.ExecutionLog = append(record.ExecutionLog, fmt.Sprintf("👁️ [Advisory · No Order] %s %s recorded", d.Symbol, actionRecord.Action))
			} else {
				record.ExecutionLog = append(record.ExecutionLog, fmt.Sprintf("✓ %s %s succeeded", d.Symbol, d.Action))
				// Only a close that actually succeeded may relax the reversal rule;
				// a failed close leaves the position in place and must keep blocking.
				if isCloseAction(d.Action) {
					closedThisCycle[normalizedDecisionSymbol(d.Symbol)] = closeActionSide(d.Action)
				}
				// Brief delay after successful execution
				time.Sleep(1 * time.Second)
			}
		}

		record.Decisions = append(record.Decisions, actionRecord)
	}

	// 9. Refresh lastCycleHasPosition from live exchange positions AFTER all decisions ran,
	// so newly opened or closed positions immediately pick the right next scan cadence.
	if freshPositions, perr := getFreshPositions(at.trader); perr == nil {
		hasPos := false
		for _, pos := range freshPositions {
			amt, _ := pos["positionAmt"].(float64)
			if amt < 0 {
				amt = -amt
			}
			if amt > 0 {
				hasPos = true
				break
			}
		}
		at.lastCycleHasPosition = hasPos
	} else {
		logger.Warnf("  ⚠ [%s] Failed to refresh post-cycle positions for dynamic scan interval: %v", at.name, perr)
	}

	// 10. Save decision record
	if err := at.saveDecision(record); err != nil {
		logger.Infof("⚠ Failed to save decision record: %v", err)
	}

	return nil
}

// buildTradingContext builds trading context
func (at *AutoTrader) buildTradingContext() (*kernel.Context, error) {
	// 1. Get account information
	balance, err := at.trader.GetBalance()
	if err != nil {
		return nil, fmt.Errorf("failed to get account balance: %w", err)
	}

	// Get account fields
	totalWalletBalance := 0.0
	totalUnrealizedProfit := 0.0
	availableBalance := 0.0
	totalEquity := 0.0

	if wallet, ok := balance["totalWalletBalance"].(float64); ok {
		totalWalletBalance = wallet
	}
	if unrealized, ok := balance["totalUnrealizedProfit"].(float64); ok {
		totalUnrealizedProfit = unrealized
	}
	if avail, ok := balance["availableBalance"].(float64); ok {
		availableBalance = avail
	}

	// Use totalEquity directly if provided by trader (more accurate)
	if eq, ok := balance["totalEquity"].(float64); ok && eq > 0 {
		totalEquity = eq
	} else {
		// Fallback: Total Equity = Wallet balance + Unrealized profit
		totalEquity = totalWalletBalance + totalUnrealizedProfit
	}

	// 2. Get position information
	positions, err := at.trader.GetPositions()
	if err != nil {
		return nil, fmt.Errorf("failed to get positions: %w", err)
	}

	var positionInfos []kernel.PositionInfo
	totalMarginUsed := 0.0
	totalUnrealizedPnLCalculated := 0.0

	// Current position key set (for cleaning up closed position records)
	currentPositionKeys := make(map[string]bool)

	for _, pos := range positions {
		symbol := pos["symbol"].(string)
		side := pos["side"].(string)
		entryPrice := pos["entryPrice"].(float64)
		markPrice := pos["markPrice"].(float64)
		quantity := pos["positionAmt"].(float64)
		if quantity < 0 {
			quantity = -quantity // Short position quantity is negative, convert to positive
		}

		// Skip closed positions (quantity = 0), prevent "ghost positions" from being passed to AI
		if quantity == 0 {
			continue
		}

		unrealizedPnl := pos["unRealizedProfit"].(float64)
		totalUnrealizedPnLCalculated += unrealizedPnl
		liquidationPrice := pos["liquidationPrice"].(float64)

		// Calculate margin used (estimated)
		leverage := 10 // Default value, should actually be fetched from position info
		if lev, ok := pos["leverage"].(float64); ok {
			leverage = int(lev)
		}
		marginUsed := (quantity * markPrice) / float64(leverage)
		totalMarginUsed += marginUsed

		// Calculate P&L percentage (based on margin, considering leverage)
		pnlPct := calculatePnLPercentage(unrealizedPnl, marginUsed)

		// Normalize symbol for consistent internal key lookup (e.g. SOL -> SOLUSDT)
		normSymbol := market.Normalize(symbol)
		posKey := normSymbol + "_" + strings.ToLower(side)
		rawPosKey := symbol + "_" + strings.ToLower(side)
		currentPositionKeys[posKey] = true
		currentPositionKeys[rawPosKey] = true

		var updateTime int64
		// Priority 1: Get from database (trader_positions table) - most accurate
		if at.store != nil {
			if dbPos, err := at.store.Position().GetOpenPositionBySymbol(at.id, normSymbol, side); err == nil && dbPos != nil {
				if dbPos.EntryTime > 0 {
					updateTime = dbPos.EntryTime
				}
			} else if dbPos, err := at.store.Position().GetOpenPositionBySymbol(at.id, symbol, side); err == nil && dbPos != nil {
				if dbPos.EntryTime > 0 {
					updateTime = dbPos.EntryTime
				}
			}
		}
		// Priority 2: Get from exchange API (Bybit: createdTime, OKX: createdTime)
		if updateTime == 0 {
			if createdTime, ok := pos["createdTime"].(int64); ok && createdTime > 0 {
				updateTime = createdTime
			}
		}
		// Priority 3: Fallback to local tracking
		if updateTime == 0 {
			if firstSeen, exists := at.positionFirstSeenTime[posKey]; exists && firstSeen > 0 {
				updateTime = firstSeen
			} else if firstSeen, exists := at.positionFirstSeenTime[rawPosKey]; exists && firstSeen > 0 {
				updateTime = firstSeen
				at.positionFirstSeenTime[posKey] = firstSeen
			} else {
				nowMs := time.Now().UnixMilli()
				at.positionFirstSeenTime[posKey] = nowMs
				at.positionFirstSeenTime[rawPosKey] = nowMs
				updateTime = nowMs
			}
		}

		// Get peak profit rate for this position
		at.peakPnLCacheMutex.RLock()
		peakPnlPct := at.peakPnLCache[posKey]
		if peakPnlPct == 0 {
			peakPnlPct = at.peakPnLCache[rawPosKey]
		}
		at.peakPnLCacheMutex.RUnlock()

		// Current exchange-side protection orders (best-effort; omitted from
		// the prompt when the exchange does not report them)
		var slPrice, tpPrice float64
		if orders, oerr := at.trader.GetOpenOrders(symbol); oerr == nil {
			slPrice, tpPrice = findProtectionPrices(orders, side)
		} else {
			logger.Infof("  ⚠ Failed to fetch open orders for %s: %v (current SL/TP omitted)", symbol, oerr)
		}

		// Read position memory (thesis and status note) if recorded for this position
		var memThesis, memStatusNote string
		at.positionMemoryMutex.RLock()
		if mem, exists := at.positionMemory[posKey]; exists && mem != nil {
			memThesis = mem.Thesis
			memStatusNote = mem.StatusNote
		} else if mem, exists := at.positionMemory[rawPosKey]; exists && mem != nil {
			memThesis = mem.Thesis
			memStatusNote = mem.StatusNote
		}
		at.positionMemoryMutex.RUnlock()

		// Fallback to database if thesis is missing (e.g. trader or container restart)
		if memThesis == "" && at.store != nil {
			memThesis, memStatusNote = at.restorePositionMemory(normSymbol, side, memStatusNote)
			if memThesis == "" && normSymbol != symbol {
				memThesis, memStatusNote = at.restorePositionMemory(symbol, side, memStatusNote)
			}
		}

		positionInfos = append(positionInfos, kernel.PositionInfo{
			Symbol:           symbol,
			Side:             side,
			EntryPrice:       entryPrice,
			MarkPrice:        markPrice,
			Quantity:         quantity,
			Leverage:         leverage,
			UnrealizedPnL:    unrealizedPnl,
			UnrealizedPnLPct: pnlPct,
			PeakPnLPct:       peakPnlPct,
			LiquidationPrice: liquidationPrice,
			MarginUsed:       marginUsed,
			StopLossPrice:    slPrice,
			TakeProfitPrice:  tpPrice,
			UpdateTime:       updateTime,
			Thesis:           memThesis,
			StatusNote:       memStatusNote,
		})
	}

	// Clean up closed position records
	for key := range at.positionFirstSeenTime {
		if !currentPositionKeys[key] {
			delete(at.positionFirstSeenTime, key)
		}
	}
	at.positionMemoryMutex.Lock()
	for key := range at.positionMemory {
		if !currentPositionKeys[key] {
			delete(at.positionMemory, key)
		}
	}
	at.positionMemoryMutex.Unlock()

	// 3. Use strategy engine to get candidate coins (pass active positions so they occupy exposure slots first)
	var candidateCoins []kernel.CandidateCoin
	if at.strategyEngine == nil {
		logger.Infof("⚠️ [%s] No strategy engine configured, skipping candidate coins", at.name)
	} else {
		activePosSymbols := make([]string, 0, len(positionInfos))
		for _, p := range positionInfos {
			activePosSymbols = append(activePosSymbols, p.Symbol)
		}
		coins, err := at.strategyEngine.GetCandidateCoinsWithPositions(activePosSymbols)
		if err != nil {
			// Log warning but don't fail - equity snapshot should still be saved
			logger.Infof("⚠️ [%s] Failed to get candidate coins: %v (will use empty list)", at.name, err)
		} else {
			candidateCoins = coins
			logger.Infof("📋 [%s] Strategy engine fetched candidate coins: %d (active positions: %d)", at.name, len(candidateCoins), len(activePosSymbols))
		}
	}

	// 4. Calculate total P&L: Closed Net Realized PnL + Current Open Positions Unrealized PnL
	currentUnrealizedPnL := totalUnrealizedProfit
	if currentUnrealizedPnL == 0 && totalUnrealizedPnLCalculated != 0 {
		currentUnrealizedPnL = totalUnrealizedPnLCalculated
	}

	var closedNetPnL float64
	if at.store != nil {
		if netPnL, err := at.store.Position().GetClosedNetPnL(at.id); err == nil {
			closedNetPnL = netPnL
		} else {
			logger.Infof("⚠️ [%s] Failed to get closed positions net PnL: %v", at.name, err)
		}
	}

	if at.initialBalance <= 0 && totalEquity > 0 {
		at.initialBalance = totalEquity
		logger.Infof("✓ [%s] Auto-initialized initial balance from live equity: %.2f USDT", at.name, totalEquity)
		if at.store != nil {
			if err := at.store.Trader().UpdateInitialBalance(at.userID, at.id, totalEquity); err != nil {
				logger.Warnf("⚠️ [%s] Failed to save auto-initialized initial balance: %v", at.name, err)
			}
		}
	}

	totalPnL := closedNetPnL + currentUnrealizedPnL
	totalPnLPct := 0.0
	if at.initialBalance > 0 {
		totalPnLPct = (totalPnL / at.initialBalance) * 100
	}

	marginUsedPct := 0.0
	if totalEquity > 0 {
		marginUsedPct = (totalMarginUsed / totalEquity) * 100
	}

	// 5. Get leverage from strategy config
	strategyConfig := at.strategyEngine.GetConfig()
	leverage := strategyConfig.RiskControl.GetMaxLeverage()
	logger.Infof("📋 [%s] Strategy leverage config: %dx", at.name, leverage)

	// Query recent closed positions (up to 5) for AI context reflection & cooldown
	var recentClosed []kernel.ClosedPositionInfo
	if at.store != nil {
		closedPositions, err := at.store.Position().GetClosedPositions(at.id, 5)
		if err == nil {
			for _, cp := range closedPositions {
				if cp == nil {
					continue
				}
				pnlPct := 0.0
				if cp.EntryPrice > 0 {
					if strings.ToUpper(cp.Side) == "LONG" {
						pnlPct = ((cp.ExitPrice - cp.EntryPrice) / cp.EntryPrice) * 100
					} else {
						pnlPct = ((cp.EntryPrice - cp.ExitPrice) / cp.EntryPrice) * 100
					}
				}
				recentClosed = append(recentClosed, kernel.ClosedPositionInfo{
					Symbol:      cp.Symbol,
					Side:        cp.Side,
					EntryPrice:  cp.EntryPrice,
					ExitPrice:   cp.ExitPrice,
					PnL:         cp.RealizedPnL,
					PnLPct:      pnlPct,
					Reason:      cp.CloseReason,
					EntryTimeMs: cp.EntryTime,
					ExitTimeMs:  cp.ExitTime,
				})
			}
		}
	}

	// 6. Build context
	ctx := &kernel.Context{
		CurrentTime:     time.Now().UTC().Format("2006-01-02 15:04:05 UTC"),
		RuntimeMinutes:  int(time.Since(at.startTime).Minutes()),
		CallCount:       at.callCount,
		Exchange:        at.exchange,
		BTCETHLeverage:  leverage,
		AltcoinLeverage: leverage,
		Account: kernel.AccountInfo{
			TotalEquity:      totalEquity,
			AvailableBalance: availableBalance,
			UnrealizedPnL:    currentUnrealizedPnL,
			TotalPnL:         totalPnL,
			TotalPnLPct:      totalPnLPct,
			MarginUsed:       totalMarginUsed,
			MarginUsedPct:    marginUsedPct,
			PositionCount:    len(positionInfos),
		},
		Positions:             positionInfos,
		RecentClosedPositions: recentClosed,
		CandidateCoins:        candidateCoins,
	}

	// 7. Log trading statistics (for system monitoring, not passed to AI prompt)
	if at.store != nil {
		stats, err := at.store.Position().GetFullStats(at.id)
		if err != nil {
			logger.Infof("⚠️ [%s] Failed to get trading stats: %v", at.name, err)
		} else if stats != nil && stats.TotalTrades > 0 {
			logger.Infof("📈 [%s] Trading stats: %d trades, %.1f%% win rate, PF=%.2f, Sharpe=%.2f, DD=%.1f%%",
				at.name, stats.TotalTrades, stats.WinRate, stats.ProfitFactor, stats.SharpeRatio, stats.MaxDrawdownPct)
		}
	}

	return ctx, nil
}

// executeDecisionWithRecord executes AI decision and records detailed information
func (at *AutoTrader) executeDecisionWithRecord(decision *kernel.Decision, actionRecord *store.DecisionAction) error {
	if at.isAdvisory {
		return at.recordAdvisoryDecision(decision, actionRecord)
	}

	switch decision.Action {
	case "open_long":
		return at.executeOpenLongWithRecord(decision, actionRecord)
	case "open_short":
		return at.executeOpenShortWithRecord(decision, actionRecord)
	case "add_long":
		return at.executeAddPositionWithRecord(decision, actionRecord, "long")
	case "add_short":
		return at.executeAddPositionWithRecord(decision, actionRecord, "short")
	case "reduce_long":
		return at.executeReducePositionWithRecord(decision, actionRecord, "long")
	case "reduce_short":
		return at.executeReducePositionWithRecord(decision, actionRecord, "short")
	case "close_long":
		if at.shouldAutoCorrectCloseDirection(decision.Symbol, "long") {
			logger.Warnf("⚠️ [%s] Action direction mismatch: received close_long for %s, but active position is SHORT (no long position found). Auto-correcting to close_short to protect trade.", at.name, decision.Symbol)
			decision.Action = "close_short"
			if actionRecord != nil {
				actionRecord.Action = "close_short"
			}
			return at.executeCloseShortWithRecord(decision, actionRecord)
		}
		return at.executeCloseLongWithRecord(decision, actionRecord)
	case "close_short":
		if at.shouldAutoCorrectCloseDirection(decision.Symbol, "short") {
			logger.Warnf("⚠️ [%s] Action direction mismatch: received close_short for %s, but active position is LONG (no short position found). Auto-correcting to close_long to protect trade.", at.name, decision.Symbol)
			decision.Action = "close_long"
			if actionRecord != nil {
				actionRecord.Action = "close_long"
			}
			return at.executeCloseLongWithRecord(decision, actionRecord)
		}
		return at.executeCloseShortWithRecord(decision, actionRecord)
	case "close", "close_position":
		resolvedAction := at.resolveGenericCloseAction(decision.Symbol)
		if resolvedAction == "close_long" {
			logger.Infof("  🔄 [%s] Resolved generic %s to close_long for %s", at.name, decision.Action, decision.Symbol)
			decision.Action = "close_long"
			if actionRecord != nil {
				actionRecord.Action = "close_long"
			}
			return at.executeCloseLongWithRecord(decision, actionRecord)
		} else if resolvedAction == "close_short" {
			logger.Infof("  🔄 [%s] Resolved generic %s to close_short for %s", at.name, decision.Action, decision.Symbol)
			decision.Action = "close_short"
			if actionRecord != nil {
				actionRecord.Action = "close_short"
			}
			return at.executeCloseShortWithRecord(decision, actionRecord)
		} else {
			return fmt.Errorf("cannot resolve generic close action: no active position found for %s", decision.Symbol)
		}
	case "update_stop_loss":
		return at.executeUpdateStopLossWithRecord(decision, actionRecord)
	case "hold", "wait":
		// No execution needed, just update the rolling status note.
		at.updatePositionStatusNote(decision.Symbol, decision.Action, decision.StatusNote)
		return nil
	default:
		return fmt.Errorf("unknown action: %s", decision.Action)
	}
}

// resolveAdvisoryRefPrice best-effort fetches the current market price so
// advisory suggestions display entry reference price, stop %, and R:R cleanly.
func (at *AutoTrader) resolveAdvisoryRefPrice(symbol string) float64 {
	if strings.TrimSpace(symbol) == "" {
		return 0
	}
	if data, err := market.GetWithExchange(symbol, at.exchange); err == nil && data != nil && data.CurrentPrice > 0 {
		return data.CurrentPrice
	}
	if at.trader != nil {
		if price, err := at.trader.GetMarketPrice(symbol); err == nil && price > 0 {
			return price
		}
	}
	return 0
}

// recordAdvisoryDecision intercepts all mutating actions in advisory mode so no
// exchange order, leverage, or stop-loss modification can ever be sent.
func (at *AutoTrader) recordAdvisoryDecision(decision *kernel.Decision, actionRecord *store.DecisionAction) error {
	switch decision.Action {
	case "hold", "wait":
		at.updatePositionStatusNote(decision.Symbol, decision.Action, decision.StatusNote)
		return nil
	case "close", "close_position":
		if resolved := at.resolveGenericCloseAction(decision.Symbol); resolved != "" {
			decision.Action = resolved
			if actionRecord != nil {
				actionRecord.Action = resolved
			}
		}
	case "open_long", "open_short", "add_long", "add_short", "reduce_long", "reduce_short", "close_long", "close_short", "update_stop_loss":
	default:
		return fmt.Errorf("unknown action: %s", decision.Action)
	}

	refPrice := at.resolveAdvisoryRefPrice(decision.Symbol)
	if actionRecord != nil {
		if refPrice > 0 {
			actionRecord.Price = refPrice
		}
		if decision.PositionSizeUSD > 0 && refPrice > 0 {
			actionRecord.Quantity = decision.PositionSizeUSD / refPrice
		} else if actionRecord.Quantity == 0 && at.trader != nil {
			actLower := strings.ToLower(strings.TrimSpace(decision.Action))
			if strings.HasPrefix(actLower, "reduce_") || strings.HasPrefix(actLower, "close_") {
				if positions, err := at.trader.GetPositions(); err == nil {
					for _, pos := range positions {
						if market.Normalize(fmt.Sprint(pos["symbol"])) != market.Normalize(decision.Symbol) {
							continue
						}
						amt, _ := pos["positionAmt"].(float64)
						if amt < 0 {
							amt = -amt
						}
						if amt <= 0 {
							continue
						}
						if strings.HasPrefix(actLower, "close_") {
							actionRecord.Quantity = amt
						} else if pct := decision.ClosePct; pct > 0 {
							if pct > 1 && pct < 100 {
								pct /= 100.0
							}
							if pct > 0 && pct <= 1 {
								actionRecord.Quantity = amt * pct
							}
						}
						break
					}
				}
			}
		}
	}
	if decision.StatusNote != "" {
		at.updatePositionStatusNote(decision.Symbol, decision.Action, decision.StatusNote)
	}

	logger.Infof("  👁️ [%s] Advisory suggestion recorded (no order sent): %s %s @ ref %.6f",
		at.name, decision.Symbol, decision.Action, refPrice)
	return nil
}

// resolveActionReasoning falls back to Thesis / StatusNote for actionable
// decisions because the system prompt instructs models to populate `thesis` on
// entries and `status_note` on protection/scaling updates rather than `reasoning`.
// `hold` and `wait` intentionally keep `Reasoning` as-is so routine hold pills
// remain compact on the dashboard.
func resolveActionReasoning(d kernel.Decision) string {
	if r := strings.TrimSpace(d.Reasoning); r != "" {
		return r
	}
	switch strings.ToLower(strings.TrimSpace(d.Action)) {
	case "hold", "wait":
		return ""
	default:
		if t := strings.TrimSpace(d.Thesis); t != "" {
			return t
		}
		return strings.TrimSpace(d.StatusNote)
	}
}

// ExecuteDecision executes a trading decision supplied by an external source
// This is a public method that can be called by other modules
func (at *AutoTrader) ExecuteDecision(d *kernel.Decision) error {
	logger.Infof("[%s] Executing external decision: %s %s", at.name, d.Action, d.Symbol)

	// Create a minimal action record for tracking
	actionRecord := &store.DecisionAction{
		Symbol:     d.Symbol,
		Action:     d.Action,
		Leverage:   d.Leverage,
		StopLoss:   d.StopLoss,
		TakeProfit: d.TakeProfit,
		Confidence: d.Confidence,
		Reasoning:  resolveActionReasoning(*d),
	}

	// Execute the decision
	err := at.executeDecisionWithRecord(d, actionRecord)
	if err != nil {
		logger.Errorf("[%s] External decision execution failed: %v", at.name, err)
		return err
	}

	logger.Infof("[%s] External decision executed successfully: %s %s", at.name, d.Action, d.Symbol)
	return nil
}

// executeOpenLongWithRecord executes open long position and records detailed information
func (at *AutoTrader) executeOpenLongWithRecord(decision *kernel.Decision, actionRecord *store.DecisionAction) error {
	logger.Infof("  📈 Open long: %s", decision.Symbol)

	// ⚠️ Get current positions for multiple checks
	positions, err := at.trader.GetPositions()
	if err != nil {
		return fmt.Errorf("failed to get positions: %w", err)
	}

	// [CODE ENFORCED] Check max positions limit
	if err := at.enforceMaxPositions(len(positions)); err != nil {
		return err
	}

	// Disallow any existing position on the same symbol (both same-side duplicate
	// and opposite-side hedge lock): user/AI must close the existing side first.
	for _, pos := range positions {
		if market.Normalize(fmt.Sprint(pos["symbol"])) == market.Normalize(decision.Symbol) {
			posSide, _ := pos["side"].(string)
			amt, _ := pos["positionAmt"].(float64)
			if amt < 0 {
				amt = -amt
			}
			if amt <= 0 {
				continue
			}
			if strings.EqualFold(posSide, "long") {
				return fmt.Errorf("❌ %s already has long position, close it first", decision.Symbol)
			}
			return fmt.Errorf("❌ %s already has opposite %s position (hedge/dual-side disabled), close it first", decision.Symbol, posSide)
		}
	}

	// Get current price and reject invalid protection before opening exposure.
	marketData, err := market.GetWithExchange(decision.Symbol, at.exchange)
	if err != nil {
		return err
	}
	if err := validateProtectionPrices(decision.Action, marketData.CurrentPrice, decision.StopLoss, decision.TakeProfit); err != nil {
		return err
	}
	if err := at.validateInitialStopRange(decision.Symbol, decision.Action, marketData.CurrentPrice, decision.StopLoss); err != nil {
		return err
	}
	if err := validateRiskReward(decision.Action, marketData.CurrentPrice, decision.StopLoss, decision.TakeProfit, at.effectiveMinRiskReward()); err != nil {
		return err
	}

	// Get balance (needed for multiple checks)
	balance, err := at.trader.GetBalance()
	if err != nil {
		return fmt.Errorf("failed to get account balance: %w", err)
	}
	availableBalance := 0.0
	if avail, ok := balance["availableBalance"].(float64); ok {
		availableBalance = avail
	}

	// Get equity for position value ratio check
	equity := 0.0
	if eq, ok := balance["totalEquity"].(float64); ok && eq > 0 {
		equity = eq
	} else if eq, ok := balance["totalWalletBalance"].(float64); ok && eq > 0 {
		equity = eq
	} else {
		equity = availableBalance // Fallback to available balance
	}

	// [CODE ENFORCED] Position Value Ratio Check: position_value <= equity × ratio
	adjustedPositionSize, wasCapped := at.enforcePositionValueRatio(decision.PositionSizeUSD, equity, decision.Symbol)
	if wasCapped {
		decision.PositionSizeUSD = adjustedPositionSize
	}

	// ⚠️ Auto-adjust position size if insufficient margin
	// Formula: totalRequired = positionSize/leverage + positionSize*0.001 + positionSize/leverage*0.01
	//        = positionSize * (1.01/leverage + 0.001)
	marginFactor := 1.01/float64(decision.Leverage) + 0.001
	maxAffordablePositionSize := availableBalance / marginFactor

	actualPositionSize := decision.PositionSizeUSD
	if actualPositionSize > maxAffordablePositionSize {
		// Use 98% of max to leave buffer for price fluctuation
		adjustedSize := maxAffordablePositionSize * 0.98
		logger.Infof("  ⚠️ Position size %.2f exceeds max affordable %.2f, auto-reducing to %.2f",
			actualPositionSize, maxAffordablePositionSize, adjustedSize)
		actualPositionSize = adjustedSize
		decision.PositionSizeUSD = actualPositionSize
	}

	// [CODE ENFORCED] Total margin usage: existing + new margin <= equity × limit
	maxMarginUsage := 0.9
	if at.config.StrategyConfig != nil && at.config.StrategyConfig.RiskControl.MaxMarginUsage > 0 {
		maxMarginUsage = at.config.StrategyConfig.RiskControl.MaxMarginUsage
	}
	marginUsed := equity - availableBalance
	if marginUsed < 0 {
		marginUsed = 0
	}
	if maxNewNotional := (equity*maxMarginUsage - marginUsed) * float64(decision.Leverage); actualPositionSize > maxNewNotional {
		adjustedSize := maxNewNotional * 0.98
		logger.Infof("  ⚠️ Position size %.2f exceeds max margin usage (%.0f%% of equity), auto-reducing to %.2f",
			actualPositionSize, maxMarginUsage*100, adjustedSize)
		actualPositionSize = adjustedSize
		decision.PositionSizeUSD = actualPositionSize
	}

	// [CODE ENFORCED] Minimum position size check
	if err := at.enforceMinPositionSize(decision.PositionSizeUSD); err != nil {
		return err
	}

	// Calculate quantity with adjusted position size
	quantity := actualPositionSize / marketData.CurrentPrice
	actionRecord.Quantity = quantity
	actionRecord.Price = marketData.CurrentPrice

	// Set margin mode
	if err := at.trader.SetMarginMode(decision.Symbol, at.config.IsCrossMargin); err != nil {
		logger.Infof("  ⚠️ Failed to set margin mode: %v", err)
		// Continue execution, doesn't affect trading
	}

	// Open position
	order, err := at.trader.OpenLong(decision.Symbol, quantity, decision.Leverage)
	if err != nil {
		return err
	}

	// Record order ID
	if orderID, ok := order["orderId"].(int64); ok {
		actionRecord.OrderID = orderID
	}

	logger.Infof("  ✓ Position opened successfully, order ID: %v, quantity: %.4f", order["orderId"], quantity)

	// Record order to database and poll for confirmation
	at.recordAndConfirmOrder(order, decision.Symbol, "open_long", quantity, marketData.CurrentPrice, decision.Leverage, 0)

	// Record position opening time
	nowMs := time.Now().UnixMilli()
	posKey := decision.Symbol + "_long"
	normPosKey := market.Normalize(decision.Symbol) + "_long"
	at.positionFirstSeenTime[posKey] = nowMs
	at.positionFirstSeenTime[normPosKey] = nowMs

	// Store the entry thesis in the position memory so the AI can refer back
	// to why it opened this trade in every subsequent decision cycle.
	if decision.Thesis != "" {
		at.positionMemoryMutex.Lock()
		at.positionMemory[posKey] = &positionMemoryEntry{Thesis: decision.Thesis}
		at.positionMemory[normPosKey] = &positionMemoryEntry{Thesis: decision.Thesis}
		at.positionMemoryMutex.Unlock()
		logger.Infof("  📌 Position memory saved for %s: %s", normPosKey, decision.Thesis)
	}

	// Keep a protective stop on the exchange; if it cannot be placed the
	// fresh exposure is closed instead of being left unprotected.
	if err := at.setStopLossWithRetry(decision.Symbol, "LONG", quantity, decision.StopLoss); err != nil {
		return at.closeUnprotectedPosition(decision.Symbol, "long", quantity, fmt.Errorf("failed to set mandatory stop loss: %w", err))
	}
	if decision.TakeProfit > 0 {
		at.reanchorTakeProfit(decision.Symbol, "LONG", "long", quantity, decision.TakeProfit, marketData.CurrentPrice, actionRecord)
	} else {
		logger.Infof("  ⚠ No take profit provided by AI; position opened with stop loss only")
	}

	entryForGuard := marketData.CurrentPrice
	if _, liveEntry, _, _, lerr := at.findLivePosition(decision.Symbol, "long"); lerr == nil && liveEntry > 0 {
		entryForGuard = liveEntry
	}
	at.registerBreakevenGuard(decision.Symbol, "long", entryForGuard, decision.StopLoss, quantity)

	return nil
}

// executeOpenShortWithRecord executes open short position and records detailed information
func (at *AutoTrader) executeOpenShortWithRecord(decision *kernel.Decision, actionRecord *store.DecisionAction) error {
	logger.Infof("  📉 Open short: %s", decision.Symbol)

	// ⚠️ Get current positions for multiple checks
	positions, err := at.trader.GetPositions()
	if err != nil {
		return fmt.Errorf("failed to get positions: %w", err)
	}

	// [CODE ENFORCED] Check max positions limit
	if err := at.enforceMaxPositions(len(positions)); err != nil {
		return err
	}

	// Disallow any existing position on the same symbol (both same-side duplicate
	// and opposite-side hedge lock): user/AI must close the existing side first.
	for _, pos := range positions {
		if market.Normalize(fmt.Sprint(pos["symbol"])) == market.Normalize(decision.Symbol) {
			posSide, _ := pos["side"].(string)
			amt, _ := pos["positionAmt"].(float64)
			if amt < 0 {
				amt = -amt
			}
			if amt <= 0 {
				continue
			}
			if strings.EqualFold(posSide, "short") {
				return fmt.Errorf("❌ %s already has short position, close it first", decision.Symbol)
			}
			return fmt.Errorf("❌ %s already has opposite %s position (hedge/dual-side disabled), close it first", decision.Symbol, posSide)
		}
	}

	// Get current price and reject invalid protection before opening exposure.
	marketData, err := market.GetWithExchange(decision.Symbol, at.exchange)
	if err != nil {
		return err
	}
	if err := validateProtectionPrices(decision.Action, marketData.CurrentPrice, decision.StopLoss, decision.TakeProfit); err != nil {
		return err
	}
	if err := at.validateInitialStopRange(decision.Symbol, decision.Action, marketData.CurrentPrice, decision.StopLoss); err != nil {
		return err
	}
	if err := validateRiskReward(decision.Action, marketData.CurrentPrice, decision.StopLoss, decision.TakeProfit, at.effectiveMinRiskReward()); err != nil {
		return err
	}

	// Get balance (needed for multiple checks)
	balance, err := at.trader.GetBalance()
	if err != nil {
		return fmt.Errorf("failed to get account balance: %w", err)
	}
	availableBalance := 0.0
	if avail, ok := balance["availableBalance"].(float64); ok {
		availableBalance = avail
	}

	// Get equity for position value ratio check
	equity := 0.0
	if eq, ok := balance["totalEquity"].(float64); ok && eq > 0 {
		equity = eq
	} else if eq, ok := balance["totalWalletBalance"].(float64); ok && eq > 0 {
		equity = eq
	} else {
		equity = availableBalance // Fallback to available balance
	}

	// [CODE ENFORCED] Position Value Ratio Check: position_value <= equity × ratio
	adjustedPositionSize, wasCapped := at.enforcePositionValueRatio(decision.PositionSizeUSD, equity, decision.Symbol)
	if wasCapped {
		decision.PositionSizeUSD = adjustedPositionSize
	}

	// ⚠️ Auto-adjust position size if insufficient margin
	// Formula: totalRequired = positionSize/leverage + positionSize*0.001 + positionSize/leverage*0.01
	//        = positionSize * (1.01/leverage + 0.001)
	marginFactor := 1.01/float64(decision.Leverage) + 0.001
	maxAffordablePositionSize := availableBalance / marginFactor

	actualPositionSize := decision.PositionSizeUSD
	if actualPositionSize > maxAffordablePositionSize {
		// Use 98% of max to leave buffer for price fluctuation
		adjustedSize := maxAffordablePositionSize * 0.98
		logger.Infof("  ⚠️ Position size %.2f exceeds max affordable %.2f, auto-reducing to %.2f",
			actualPositionSize, maxAffordablePositionSize, adjustedSize)
		actualPositionSize = adjustedSize
		decision.PositionSizeUSD = actualPositionSize
	}

	// [CODE ENFORCED] Total margin usage: existing + new margin <= equity × limit
	maxMarginUsage := 0.9
	if at.config.StrategyConfig != nil && at.config.StrategyConfig.RiskControl.MaxMarginUsage > 0 {
		maxMarginUsage = at.config.StrategyConfig.RiskControl.MaxMarginUsage
	}
	marginUsed := equity - availableBalance
	if marginUsed < 0 {
		marginUsed = 0
	}
	if maxNewNotional := (equity*maxMarginUsage - marginUsed) * float64(decision.Leverage); actualPositionSize > maxNewNotional {
		adjustedSize := maxNewNotional * 0.98
		logger.Infof("  ⚠️ Position size %.2f exceeds max margin usage (%.0f%% of equity), auto-reducing to %.2f",
			actualPositionSize, maxMarginUsage*100, adjustedSize)
		actualPositionSize = adjustedSize
		decision.PositionSizeUSD = actualPositionSize
	}

	// [CODE ENFORCED] Minimum position size check
	if err := at.enforceMinPositionSize(decision.PositionSizeUSD); err != nil {
		return err
	}

	// Calculate quantity with adjusted position size
	quantity := actualPositionSize / marketData.CurrentPrice
	actionRecord.Quantity = quantity
	actionRecord.Price = marketData.CurrentPrice

	// Set margin mode
	if err := at.trader.SetMarginMode(decision.Symbol, at.config.IsCrossMargin); err != nil {
		logger.Infof("  ⚠️ Failed to set margin mode: %v", err)
		// Continue execution, doesn't affect trading
	}

	// Open position
	order, err := at.trader.OpenShort(decision.Symbol, quantity, decision.Leverage)
	if err != nil {
		return err
	}

	// Record order ID
	if orderID, ok := order["orderId"].(int64); ok {
		actionRecord.OrderID = orderID
	}

	logger.Infof("  ✓ Position opened successfully, order ID: %v, quantity: %.4f", order["orderId"], quantity)

	// Record order to database and poll for confirmation
	at.recordAndConfirmOrder(order, decision.Symbol, "open_short", quantity, marketData.CurrentPrice, decision.Leverage, 0)

	// Record position opening time
	nowMs := time.Now().UnixMilli()
	posKey := decision.Symbol + "_short"
	normPosKey := market.Normalize(decision.Symbol) + "_short"
	at.positionFirstSeenTime[posKey] = nowMs
	at.positionFirstSeenTime[normPosKey] = nowMs

	// Store the entry thesis in the position memory so the AI can refer back
	// to why it opened this trade in every subsequent decision cycle.
	if decision.Thesis != "" {
		at.positionMemoryMutex.Lock()
		at.positionMemory[posKey] = &positionMemoryEntry{Thesis: decision.Thesis}
		at.positionMemory[normPosKey] = &positionMemoryEntry{Thesis: decision.Thesis}
		at.positionMemoryMutex.Unlock()
		logger.Infof("  📌 Position memory saved for %s: %s", normPosKey, decision.Thesis)
	}

	// Keep a protective stop on the exchange; if it cannot be placed the
	// fresh exposure is closed instead of being left unprotected.
	if err := at.setStopLossWithRetry(decision.Symbol, "SHORT", quantity, decision.StopLoss); err != nil {
		return at.closeUnprotectedPosition(decision.Symbol, "short", quantity, fmt.Errorf("failed to set mandatory stop loss: %w", err))
	}
	if decision.TakeProfit > 0 {
		at.reanchorTakeProfit(decision.Symbol, "SHORT", "short", quantity, decision.TakeProfit, marketData.CurrentPrice, actionRecord)
	} else {
		logger.Infof("  ⚠ No take profit provided by AI; position opened with stop loss only")
	}

	entryForGuard := marketData.CurrentPrice
	if _, liveEntry, _, _, lerr := at.findLivePosition(decision.Symbol, "short"); lerr == nil && liveEntry > 0 {
		entryForGuard = liveEntry
	}
	at.registerBreakevenGuard(decision.Symbol, "short", entryForGuard, decision.StopLoss, quantity)

	return nil
}

// stopLossUpdateKind classifies an AI-requested stop against the stop currently
// live on the exchange (which already includes code-level breakeven and ATR
// chandelier pushes, since both modify the exchange stop order directly).
type stopLossUpdateKind int

const (
	stopLossUpdatePlace stopLossUpdateKind = iota
	stopLossUpdateUnchanged
	stopLossUpdateTighten
	stopLossUpdateSkipLooser
)

// classifyStopLossUpdate decides whether to place, keep, tighten, or ignore an
// AI stop update. Long stops may only move up and short stops only down; a
// looser request is skipped silently rather than treated as a fatal error.
func classifyStopLossUpdate(side string, currentSL, requestedSL float64) stopLossUpdateKind {
	if currentSL <= 0 {
		return stopLossUpdatePlace
	}
	if requestedSL == currentSL {
		return stopLossUpdateUnchanged
	}
	switch side {
	case "long":
		if requestedSL > currentSL {
			return stopLossUpdateTighten
		}
		return stopLossUpdateSkipLooser
	case "short":
		if requestedSL < currentSL {
			return stopLossUpdateTighten
		}
		return stopLossUpdateSkipLooser
	default:
		return stopLossUpdateTighten
	}
}

// executeUpdateStopLossWithRecord moves the protective stop (and optionally the
// take profit) of an existing position. The swap is fail-closed:
//   - reading current protection fails -> abort, nothing is touched
//   - cancelling the old order fails   -> abort, the old order still protects
//   - placing the new stop fails after retries -> try to restore the previous
//     level; if even that fails, close the position (same policy as the open
//     flow: never leave an unprotected position behind)
//
// Only risk-reducing stop moves are allowed: long stops may only move up,
// short stops only move down. A looser AI request is skipped without aborting
// the rest of the decision.
func (at *AutoTrader) executeUpdateStopLossWithRecord(decision *kernel.Decision, actionRecord *store.DecisionAction) error {
	if decision.StopLoss <= 0 && decision.TakeProfit <= 0 && decision.ActivationPrice <= 0 && decision.CallbackRatio <= 0 {
		return fmt.Errorf("update_stop_loss requires stop_loss, take_profit, activation_price and/or callback_ratio")
	}
	logger.Infof("  🛡️ Update protection: %s (requested SL %.4f, TP %.4f)", decision.Symbol, decision.StopLoss, decision.TakeProfit)

	// Resolve the live position: side, quantity, mark price
	positions, err := at.trader.GetPositions()
	if err != nil {
		return fmt.Errorf("failed to get positions: %w", err)
	}
	var side string
	var quantity, markPrice float64
	for _, pos := range positions {
		if market.Normalize(fmt.Sprint(pos["symbol"])) != market.Normalize(decision.Symbol) {
			continue
		}
		amt, _ := pos["positionAmt"].(float64)
		if amt < 0 {
			amt = -amt
		}
		if amt == 0 {
			continue
		}
		if s, ok := pos["side"].(string); ok {
			side = strings.ToLower(s)
		}
		quantity = amt
		if mp, ok := pos["markPrice"].(float64); ok {
			markPrice = mp
		}
		break
	}
	if side == "" || quantity == 0 {
		return fmt.Errorf("no open position for %s, nothing to update", decision.Symbol)
	}
	if markPrice <= 0 {
		if mp, err := at.trader.GetMarketPrice(decision.Symbol); err == nil {
			markPrice = mp
		}
	}
	actionRecord.Price = markPrice
	positionSide := strings.ToUpper(side)

	// Read current protection levels: needed for tighten-only enforcement and
	// for restoring the previous level if the swap fails halfway.
	orders, err := at.trader.GetOpenOrders(decision.Symbol)
	if err != nil {
		return fmt.Errorf("cannot read current protection orders, no changes made: %w", err)
	}
	oldSL, oldTP := findProtectionPrices(orders, side)
	if actionRecord != nil {
		actionRecord.StopLoss = 0
		actionRecord.TakeProfit = 0
	}
	slUpdated := false
	tpUpdated := false
	trailingUpdated := false

	// ---- stop loss (position-critical) ----
	if decision.StopLoss > 0 {
		newSL := decision.StopLoss
		if markPrice > 0 {
			if side == "long" && newSL >= markPrice {
				return fmt.Errorf("long stop loss %.4f must be below current price %.4f", newSL, markPrice)
			}
			if side == "short" && newSL <= markPrice {
				return fmt.Errorf("short stop loss %.4f must be above current price %.4f", newSL, markPrice)
			}
		}

		switch classifyStopLossUpdate(side, oldSL, newSL) {
		case stopLossUpdatePlace:
			// No stop found on the exchange; placing one restores protection.
			logger.Infof("  ⚠ No existing stop loss found for %s; placing new stop %.4f", decision.Symbol, newSL)
			if err := at.setStopLossWithRetry(decision.Symbol, positionSide, quantity, newSL); err != nil {
				return err
			}
			if actionRecord != nil {
				actionRecord.StopLoss = newSL
			}
			slUpdated = true
		case stopLossUpdateUnchanged:
			logger.Infof("  ℹ Stop loss already at %.4f, nothing to do", newSL)
		case stopLossUpdateSkipLooser:
			// Code-level breakeven/ATR trailing (or a prior AI move) already pushed
			// the live stop tighter. Silently keep it instead of erroring out and
			// blocking the rest of this decision (TP update, status note, etc.).
			logger.Infof("  ⏭️ %s: ignoring looser stop loss %.4f (current live stop %.4f is tighter)", decision.Symbol, newSL, oldSL)
		case stopLossUpdateTighten:
			if err := at.swapStopLoss(decision.Symbol, positionSide, side, quantity, oldSL, newSL); err != nil {
				return err
			}
			if actionRecord != nil {
				actionRecord.StopLoss = newSL
			}
			slUpdated = true
		}
	}

	// ---- take profit (optional; never position-critical) ----
	if decision.TakeProfit > 0 {
		newTP := decision.TakeProfit
		switch {
		case markPrice > 0 && ((side == "long" && newTP <= markPrice) || (side == "short" && newTP >= markPrice)):
			logger.Infof("  ⚠ Take profit %.4f is on the wrong side of current price %.4f, skipping TP update", newTP, markPrice)
		case oldTP > 0 && newTP == oldTP:
			logger.Infof("  ℹ Take profit already at %.4f, nothing to do", newTP)
		default:
			if err := at.swapTakeProfit(decision.Symbol, positionSide, side, quantity, oldTP, newTP); err != nil {
				logger.Errorf("  ⚠ Take profit update failed (stop loss is unaffected): %v", err)
			} else {
				if actionRecord != nil {
					actionRecord.TakeProfit = newTP
				}
				tpUpdated = true
			}
		}
	}

	// ---- native trailing stop (optional, one-way ratchet against exchange state) ----
	if decision.ActivationPrice > 0 || decision.CallbackRatio > 0 {
		if err := at.applyTrailingStopUpdate(decision, positionSide, side, quantity, markPrice); err != nil {
			logger.Errorf("  ⚠ Trailing stop update rejected/failed for %s: %v", decision.Symbol, err)
			if decision.StopLoss <= 0 && decision.TakeProfit <= 0 {
				return err
			}
		} else {
			trailingUpdated = true
		}
	}

	if actionRecord != nil && !slUpdated && !tpUpdated && !trailingUpdated {
		actionRecord.NoOp = true
	}

	// Update the rolling status note so the next prompt reflects this cycle's observation.
	at.updatePositionStatusNote(decision.Symbol, decision.Action, decision.StatusNote)

	return nil
}

// applyTrailingStopUpdate attaches or tightens a native trailing stop. The
// one-way ratchet baseline is the active trailing order on the exchange, never
// in-memory state, so restarts and manual edits cannot desynchronise it.
func (at *AutoTrader) applyTrailingStopUpdate(decision *kernel.Decision, positionSide, side string, quantity, markPrice float64) error {
	if !at.trader.SupportsTrailingStop() {
		return fmt.Errorf("exchange %s does not support native trailing stops", at.exchange)
	}
	newRatio := decision.CallbackRatio
	if newRatio < 0 || newRatio >= 1 {
		return fmt.Errorf("callback_ratio %.4f out of range (expected decimal fraction in (0, 1), e.g. 0.01 = 1%%)", newRatio)
	}
	activationPrice := decision.ActivationPrice
	existing, err := at.trader.GetTrailingStop(decision.Symbol, positionSide)
	if err != nil {
		return fmt.Errorf("cannot read active trailing stop: %w", err)
	}
	if existing != nil {
		if newRatio > 0 && newRatio >= existing.CallbackRatio {
			return fmt.Errorf("callback_ratio can only tighten (exchange current %.4f, requested %.4f)", existing.CallbackRatio, newRatio)
		}
		if activationPrice <= 0 {
			activationPrice = existing.ActivationPrice
		}
		if newRatio <= 0 {
			newRatio = existing.CallbackRatio
		}
		if err := at.trader.UpdateTrailingStop(decision.Symbol, positionSide, activationPrice, newRatio); err != nil {
			return err
		}
		logger.Infof("  ✓ Trailing stop tightened for %s %s: activation=%.4f callback=%.2f%%", decision.Symbol, side, activationPrice, newRatio*100)
		return nil
	}
	if newRatio <= 0 {
		return fmt.Errorf("callback_ratio is required to attach a new trailing stop")
	}
	if markPrice > 0 && activationPrice > 0 {
		if side == "long" && activationPrice < markPrice {
			return fmt.Errorf("long trailing activation_price %.4f must be at or above current price %.4f", activationPrice, markPrice)
		}
		if side == "short" && activationPrice > markPrice {
			return fmt.Errorf("short trailing activation_price %.4f must be at or below current price %.4f", activationPrice, markPrice)
		}
	}
	if err := at.trader.SetTrailingStop(decision.Symbol, positionSide, quantity, activationPrice, newRatio); err != nil {
		return err
	}
	logger.Infof("  ✓ Trailing stop attached for %s %s: activation=%.4f callback=%.2f%%", decision.Symbol, side, activationPrice, newRatio*100)
	return nil
}

func isValidSLForSide(side string, sl, markPrice float64) bool {
	if markPrice <= 0 {
		return sl > 0
	}
	if side == "long" {
		return sl < markPrice
	}
	return sl > markPrice
}

func isValidTPForSide(side string, tp, markPrice float64) bool {
	if markPrice <= 0 {
		return tp > 0
	}
	if side == "long" {
		return tp > markPrice
	}
	return tp < markPrice
}

var positionSyncPollDelay = 200 * time.Millisecond

// findLivePosition queries the exchange (bypassing cache) for an active position matching symbol and side.
func (at *AutoTrader) findLivePosition(symbol, wantSide string) (qty, entryPrice, markPrice float64, leverage int, err error) {
	if invalidator, ok := at.trader.(positionCacheInvalidator); ok {
		invalidator.InvalidatePositionCache()
	}
	positions, err := at.trader.GetPositions()
	if err != nil {
		return 0, 0, 0, 0, fmt.Errorf("failed to get positions: %w", err)
	}
	normTarget := market.Normalize(symbol)
	for _, pos := range positions {
		if market.Normalize(fmt.Sprint(pos["symbol"])) != normTarget {
			continue
		}
		side, _ := pos["side"].(string)
		if !strings.EqualFold(side, wantSide) {
			continue
		}
		amt, _ := pos["positionAmt"].(float64)
		if amt < 0 {
			amt = -amt
		}
		if amt == 0 {
			continue
		}
		qty = amt
		if ep, ok := pos["entryPrice"].(float64); ok {
			entryPrice = ep
		}
		if mp, ok := pos["markPrice"].(float64); ok {
			markPrice = mp
		}
		switch lv := pos["leverage"].(type) {
		case int:
			leverage = lv
		case int64:
			leverage = int(lv)
		case float64:
			leverage = int(lv)
		}
		break
	}
	if markPrice <= 0 {
		if mp, err := at.trader.GetMarketPrice(symbol); err == nil && mp > 0 {
			markPrice = mp
		} else if md, err := market.GetWithExchange(symbol, at.exchange); err == nil && md != nil && md.CurrentPrice > 0 {
			markPrice = md.CurrentPrice
		}
	}
	return qty, entryPrice, markPrice, leverage, nil
}

// waitForUpdatedPosition short-polls after a fill so exchanges with slight API
// propagation lag report the updated size rather than stale pre-fill cache.
func (at *AutoTrader) waitForUpdatedPosition(symbol, side string, prevQty float64, expectIncrease bool, fallbackQty float64) (qty, markPrice float64, closed bool) {
	var lastMark float64
	for attempt := 1; attempt <= 3; attempt++ {
		liveQty, _, liveMark, _, err := at.findLivePosition(symbol, side)
		if liveMark > 0 {
			lastMark = liveMark
		}
		if err == nil {
			if !expectIncrease && liveQty <= 0 {
				return 0, lastMark, true
			}
			if (expectIncrease && liveQty > prevQty+1e-8) || (!expectIncrease && liveQty < prevQty-1e-8) {
				return liveQty, lastMark, false
			}
		}
		if attempt < 3 {
			time.Sleep(positionSyncPollDelay)
		}
	}
	logger.Warnf("  ⚠ Exchange position for %s %s did not reflect post-fill change after 3 polls (prev %.6f); using expected %.6f",
		symbol, side, prevQty, fallbackQty)
	return fallbackQty, lastMark, false
}

func (at *AutoTrader) reanchorTakeProfit(symbol, positionSide, side string, totalQty, effectiveTP, markPrice float64, actionRecord *store.DecisionAction) {
	if effectiveTP <= 0 {
		return
	}
	if !isValidTPForSide(side, effectiveTP, markPrice) {
		logger.Infof("  ⚠ Existing/requested TP %.4f is on wrong side of mark %.4f, skipping TP re-anchor", effectiveTP, markPrice)
		return
	}
	var lastErr error
	for attempt := 1; attempt <= 3; attempt++ {
		if lastErr = at.trader.SetTakeProfit(symbol, positionSide, totalQty, effectiveTP); lastErr == nil {
			if actionRecord != nil {
				actionRecord.TakeProfit = effectiveTP
			}
			logger.Infof("  🎯 Protection TP anchored for %.6f %s @ %.4f", totalQty, symbol, effectiveTP)
			return
		}
		if attempt < 3 && len(stopLossRetryDelays) > 0 {
			time.Sleep(stopLossRetryDelays[0])
		}
	}
	logger.Warnf("  ⚠ Failed to set/re-anchor take profit %.4f for %s after 3 attempts (stop loss intact): %v", effectiveTP, symbol, lastErr)
}

// resolveReanchorStopLoss keeps the live stop when the requested one is absent
// or looser, so add_*/reduce_* can never pull a code-level breakeven/ATR
// trailing stop back. A tighter request still wins; skippedLooser reports the
// silent skip for logging.
func resolveReanchorStopLoss(side string, oldSL, requestedSL float64) (sl float64, skippedLooser bool) {
	if requestedSL <= 0 {
		return oldSL, false
	}
	if oldSL <= 0 {
		return requestedSL, false
	}
	switch classifyStopLossUpdate(side, oldSL, requestedSL) {
	case stopLossUpdateSkipLooser:
		return oldSL, true
	case stopLossUpdateUnchanged:
		return oldSL, false
	default:
		return requestedSL, false
	}
}

// reanchorProtection places SL (fail-closed, with fallback to oldSL before emergency close)
// and optional TP for totalQty after scaling.
func (at *AutoTrader) reanchorProtection(symbol, side string, totalQty, oldSL, effectiveSL, effectiveTP, markPrice float64, actionRecord *store.DecisionAction) error {
	positionSide := strings.ToUpper(side)
	if effectiveSL > 0 {
		resolvedSL, skippedLooser := resolveReanchorStopLoss(side, oldSL, effectiveSL)
		if skippedLooser {
			logger.Infof("  ⏭️ %s %s: ignoring looser stop loss %.4f (current live stop %.4f is tighter)", symbol, side, effectiveSL, oldSL)
		}
		effectiveSL = resolvedSL
	}
	if effectiveSL > 0 {
		if !isValidSLForSide(side, effectiveSL, markPrice) {
			logger.Warnf("  ⚠ Protection SL %.4f invalid vs mark %.4f for %s %s; attempting anyway or closing", effectiveSL, markPrice, symbol, side)
		}
		if err := at.setStopLossWithRetry(symbol, positionSide, totalQty, effectiveSL); err != nil {
			if oldSL > 0 && oldSL != effectiveSL {
				logger.Warnf("  ⚠ New SL %.4f failed for %s after retries; attempting fallback to previous SL %.4f", effectiveSL, symbol, oldSL)
				if rerr := at.setStopLossWithRetry(symbol, positionSide, totalQty, oldSL); rerr == nil {
					actionRecord.StopLoss = oldSL
					at.reanchorTakeProfit(symbol, positionSide, side, totalQty, effectiveTP, markPrice, actionRecord)
					logger.Warnf("  🛡️ Restored previous SL %.4f for %.6f %s after new SL failed", oldSL, totalQty, symbol)
					return fmt.Errorf("new stop loss %.4f failed, previous stop %.4f restored for %.6f %s: %w", effectiveSL, oldSL, totalQty, symbol, err)
				} else {
					logger.Errorf("  🚨 Failed to restore previous stop loss %.4f for %s: %v", oldSL, symbol, rerr)
				}
			}
			return at.closeUnprotectedPosition(symbol, side, totalQty, fmt.Errorf("failed to re-anchor stop loss %.4f: %w", effectiveSL, err))
		}
		actionRecord.StopLoss = effectiveSL
		logger.Infof("  🛡️ Protection SL anchored for %.6f %s @ %.4f", totalQty, symbol, effectiveSL)
	}
	at.reanchorTakeProfit(symbol, positionSide, side, totalQty, effectiveTP, markPrice, actionRecord)
	return nil
}

// executeAddPositionWithRecord adds exposure to an existing same-side position and
// re-anchors protective SL/TP orders onto the merged total quantity.
func (at *AutoTrader) executeAddPositionWithRecord(decision *kernel.Decision, actionRecord *store.DecisionAction, side string) error {
	logger.Infof("  ➕ Add %s: %s (+$%.2f)", side, decision.Symbol, decision.PositionSizeUSD)

	oldQty, _, markPrice, posLeverage, err := at.findLivePosition(decision.Symbol, side)
	if err != nil {
		return err
	}
	if oldQty <= 0 {
		return fmt.Errorf("no open %s position for %s to add to; use open_%s instead", side, decision.Symbol, side)
	}
	if markPrice <= 0 {
		return fmt.Errorf("failed to determine current price for %s", decision.Symbol)
	}

	orders, err := at.trader.GetOpenOrders(decision.Symbol)
	if err != nil {
		return fmt.Errorf("cannot read current protection orders before add, aborting: %w", err)
	}
	oldSL, oldTP := findProtectionPrices(orders, side)

	effectiveSL := decision.StopLoss
	if effectiveSL <= 0 {
		effectiveSL = oldSL
	}
	if effectiveSL <= 0 {
		return fmt.Errorf("cannot add to %s: no stop_loss provided and no existing stop loss found", decision.Symbol)
	}
	if !isValidSLForSide(side, effectiveSL, markPrice) {
		return fmt.Errorf("%s stop loss %.4f must be on protective side of current price %.4f", side, effectiveSL, markPrice)
	}

	effectiveTP := decision.TakeProfit
	if effectiveTP <= 0 {
		effectiveTP = oldTP
	}
	if effectiveTP > 0 && !isValidTPForSide(side, effectiveTP, markPrice) {
		logger.Warnf("  ⚠ Take profit %.4f on wrong side of mark %.4f for %s add, clearing TP", effectiveTP, markPrice, decision.Symbol)
		effectiveTP = 0
	}

	leverage := posLeverage
	if leverage <= 0 {
		leverage = decision.Leverage
	}
	if leverage <= 0 {
		leverage = 5
	}
	if at.config.StrategyConfig != nil {
		if maxLev := at.config.StrategyConfig.RiskControl.GetMaxLeverage(); maxLev > 0 && leverage > maxLev {
			leverage = maxLev
		}
	}

	balance, err := at.trader.GetBalance()
	if err != nil {
		return fmt.Errorf("failed to get account balance: %w", err)
	}
	availableBalance, _ := balance["availableBalance"].(float64)
	equity := availableBalance
	if eq, ok := balance["totalEquity"].(float64); ok && eq > 0 {
		equity = eq
	} else if eq, ok := balance["totalWalletBalance"].(float64); ok && eq > 0 {
		equity = eq
	}

	existingNotional := oldQty * markPrice
	maxTotalAllowed, _ := at.enforcePositionValueRatio(existingNotional+decision.PositionSizeUSD, equity, decision.Symbol)
	remainingRoom := maxTotalAllowed - existingNotional
	if remainingRoom <= 0 {
		return fmt.Errorf("❌ [RISK CONTROL] existing %s position ($%.2f) already at single-coin position limit ($%.2f)", side, existingNotional, maxTotalAllowed)
	}
	addSizeUSD := math.Min(decision.PositionSizeUSD, remainingRoom)

	marginFactor := 1.01/float64(leverage) + 0.001
	maxAffordable := (availableBalance / marginFactor) * 0.98
	if addSizeUSD > maxAffordable {
		logger.Infof("  ⚠️ Add size %.2f exceeds max affordable %.2f, reducing", addSizeUSD, maxAffordable)
		addSizeUSD = maxAffordable
	}

	maxMarginUsage := 0.9
	if at.config.StrategyConfig != nil && at.config.StrategyConfig.RiskControl.MaxMarginUsage > 0 {
		maxMarginUsage = at.config.StrategyConfig.RiskControl.MaxMarginUsage
	}
	marginUsed := equity - availableBalance
	if marginUsed < 0 {
		marginUsed = 0
	}
	if maxNewNotional := (equity*maxMarginUsage - marginUsed) * float64(leverage) * 0.98; addSizeUSD > maxNewNotional {
		logger.Infof("  ⚠️ Add size %.2f exceeds max margin usage (%.0f%%), reducing to %.2f", addSizeUSD, maxMarginUsage*100, maxNewNotional)
		addSizeUSD = maxNewNotional
	}

	if err := at.enforceMinPositionSize(addSizeUSD); err != nil {
		return err
	}
	decision.PositionSizeUSD = addSizeUSD

	addQty := addSizeUSD / markPrice
	actionRecord.Quantity = addQty
	actionRecord.Price = markPrice
	actionRecord.Leverage = leverage

	var order map[string]interface{}
	if side == "long" {
		order, err = at.trader.OpenLong(decision.Symbol, addQty, leverage)
	} else {
		order, err = at.trader.OpenShort(decision.Symbol, addQty, leverage)
	}
	if err != nil {
		return err
	}
	if orderID, ok := order["orderId"].(int64); ok {
		actionRecord.OrderID = orderID
	}

	at.recordAndConfirmOrder(order, decision.Symbol, "open_"+side, addQty, markPrice, leverage, 0)

	newTotalQty, freshMark, _ := at.waitForUpdatedPosition(decision.Symbol, side, oldQty, true, oldQty+addQty)
	if freshMark > 0 {
		markPrice = freshMark
	}

	at.updatePositionStatusNote(decision.Symbol, decision.Action, decision.StatusNote)

	if err := at.reanchorProtection(decision.Symbol, side, newTotalQty, oldSL, effectiveSL, effectiveTP, markPrice, actionRecord); err != nil {
		return err
	}

	// Reset peak PnL cache after averaging in so pre-add peaks cannot trigger false drawdown exits,
	// and re-arm the breakeven guard against the exchange's new blended entry price & quantity.
	at.ClearPeakPnLCache(decision.Symbol, side)
	if liveQty, liveEntry, _, _, lerr := at.findLivePosition(decision.Symbol, side); lerr == nil && liveEntry > 0 && liveQty > 0 {
		guardSL := effectiveSL
		if actionRecord.StopLoss > 0 {
			guardSL = actionRecord.StopLoss
		}
		at.registerBreakevenGuard(decision.Symbol, side, liveEntry, guardSL, liveQty)
	} else {
		logger.Warnf("  ⚠ [%s] Failed to refresh breakeven guard after adding to %s %s: %v", at.name, decision.Symbol, side, lerr)
	}

	logger.Infof("  ✓ Added %s %s: +%.6f (total %.6f)", side, decision.Symbol, addQty, newTotalQty)
	return nil
}

// executeReducePositionWithRecord partially closes an existing position and re-anchors
// protective SL/TP orders onto the remaining quantity (allowing simultaneous breakeven SL move).
func (at *AutoTrader) executeReducePositionWithRecord(decision *kernel.Decision, actionRecord *store.DecisionAction, side string) error {
	closePct := decision.ClosePct
	if closePct > 1 && closePct < 100 {
		closePct /= 100.0
	}
	if closePct < 0.05 || closePct > 0.95 {
		return fmt.Errorf("reduce close_pct must be between 0.05 and 0.95 (got %.4f)", decision.ClosePct)
	}
	logger.Infof("  ✂️ Reduce %s: %s (%.0f%%)", side, decision.Symbol, closePct*100)

	totalQty, entryPrice, markPrice, _, err := at.findLivePosition(decision.Symbol, side)
	if err != nil {
		return err
	}
	if totalQty <= 0 && at.shouldAutoCorrectCloseDirection(decision.Symbol, side) {
		flipped := "short"
		if side == "short" {
			flipped = "long"
		}
		logger.Warnf("⚠️ [%s] reduce_%s requested for %s, but active position is %s. Auto-correcting to reduce_%s.", at.name, side, decision.Symbol, strings.ToUpper(flipped), flipped)
		side = flipped
		decision.Action = "reduce_" + side
		if actionRecord != nil {
			actionRecord.Action = decision.Action
		}
		totalQty, entryPrice, markPrice, _, err = at.findLivePosition(decision.Symbol, side)
		if err != nil {
			return err
		}
	}
	if totalQty <= 0 {
		return fmt.Errorf("no open %s position found for %s to reduce", side, decision.Symbol)
	}
	if markPrice <= 0 {
		return fmt.Errorf("failed to determine current price for %s", decision.Symbol)
	}

	orders, err := at.trader.GetOpenOrders(decision.Symbol)
	if err != nil {
		return fmt.Errorf("cannot read current protection orders before reduce, aborting: %w", err)
	}
	oldSL, oldTP := findProtectionPrices(orders, side)

	reduceQty := totalQty * closePct
	remainingQty := totalQty - reduceQty
	reduceNotional := reduceQty * markPrice
	remainingNotional := remainingQty * markPrice

	const minReduceNotional = 5.0
	const minRemainingNotional = 10.0
	if reduceNotional < minReduceNotional {
		return fmt.Errorf("reduce notional $%.2f below minimum $%.2f", reduceNotional, minReduceNotional)
	}
	if remainingNotional < minRemainingNotional {
		return fmt.Errorf("remaining notional $%.2f after %.0f%% reduce would be below minimum $%.2f; use close_%s for full exit",
			remainingNotional, closePct*100, minRemainingNotional, side)
	}

	effectiveSL := decision.StopLoss
	if effectiveSL <= 0 {
		effectiveSL = oldSL
	}
	if decision.StopLoss > 0 && !isValidSLForSide(side, decision.StopLoss, markPrice) {
		return fmt.Errorf("%s stop loss %.4f must be on protective side of current price %.4f", side, decision.StopLoss, markPrice)
	}

	effectiveTP := decision.TakeProfit
	if effectiveTP <= 0 {
		effectiveTP = oldTP
	}
	if effectiveTP > 0 && !isValidTPForSide(side, effectiveTP, markPrice) {
		logger.Warnf("  ⚠ Take profit %.4f on wrong side of mark %.4f for %s reduce, clearing TP", effectiveTP, markPrice, decision.Symbol)
		effectiveTP = 0
	}

	var order map[string]interface{}
	if side == "long" {
		order, err = at.trader.CloseLong(decision.Symbol, reduceQty)
	} else {
		order, err = at.trader.CloseShort(decision.Symbol, reduceQty)
	}
	if err != nil {
		return err
	}
	if orderID, ok := order["orderId"].(int64); ok {
		actionRecord.OrderID = orderID
	}
	actionRecord.Quantity = reduceQty
	actionRecord.Price = markPrice

	at.recordAndConfirmOrder(order, decision.Symbol, "close_"+side, reduceQty, markPrice, 0, entryPrice)

	freshRemQty, freshMark, closed := at.waitForUpdatedPosition(decision.Symbol, side, totalQty, false, remainingQty)
	if closed {
		at.deletePositionMemory(decision.Symbol, side)
		logger.Infof("  ✓ Reduce %s %s closed full position on exchange", side, decision.Symbol)
		return nil
	}
	if freshMark > 0 {
		markPrice = freshMark
	}

	at.updatePositionStatusNote(decision.Symbol, decision.Action, decision.StatusNote)

	if err := at.reanchorProtection(decision.Symbol, side, freshRemQty, oldSL, effectiveSL, effectiveTP, markPrice, actionRecord); err != nil {
		return err
	}

	logger.Infof("  ✓ Reduced %s %s by %.0f%% (closed %.6f, remaining %.6f)", side, decision.Symbol, closePct*100, reduceQty, freshRemQty)
	return nil
}

// Backoff delays between failed stop-loss placement attempts (~4.5s total window).
var stopLossRetryDelays = []time.Duration{
	300 * time.Millisecond,
	600 * time.Millisecond,
	1200 * time.Millisecond,
	2400 * time.Millisecond,
}

// setStopLossWithRetry places a stop-loss order with exponential backoff retries.
func (at *AutoTrader) setStopLossWithRetry(symbol, positionSide string, quantity, stopPrice float64) error {
	var lastErr error
	maxAttempts := len(stopLossRetryDelays) + 1
	for attempt := 1; attempt <= maxAttempts; attempt++ {
		if lastErr = at.trader.SetStopLoss(symbol, positionSide, quantity, stopPrice); lastErr == nil {
			return nil
		}
		logger.Infof("  ⚠ SetStopLoss attempt %d/%d failed: %v", attempt, maxAttempts, lastErr)
		if attempt <= len(stopLossRetryDelays) {
			time.Sleep(stopLossRetryDelays[attempt-1])
		}
	}
	return lastErr
}

// swapStopLoss replaces the protective stop with newSL. Callers must have
// validated the direction and that newSL reduces risk versus oldSL.
func (at *AutoTrader) swapStopLoss(symbol, positionSide, side string, quantity, oldSL, newSL float64) error {
	if err := at.trader.CancelStopLossOrders(symbol); err != nil {
		return fmt.Errorf("failed to cancel existing stop loss (position still protected, no changes made): %w", err)
	}
	if err := at.setStopLossWithRetry(symbol, positionSide, quantity, newSL); err != nil {
		if oldSL > 0 {
			if rerr := at.setStopLossWithRetry(symbol, positionSide, quantity, oldSL); rerr == nil {
				return fmt.Errorf("stop loss update to %.4f failed, previous stop %.4f restored: %w", newSL, oldSL, err)
			} else {
				logger.Errorf("  🚨 Failed to restore previous stop loss %.4f: %v", oldSL, rerr)
			}
		}
		return at.closeUnprotectedPosition(symbol, side, quantity, fmt.Errorf("failed to set new stop loss %.4f: %w", newSL, err))
	}
	logger.Infof("  ✓ Stop loss moved: %.4f → %.4f", oldSL, newSL)
	return nil
}

// swapTakeProfit replaces the take-profit order with newTP. Unlike stop loss,
// a failed take-profit swap does not leave the position unprotected and never
// triggers an emergency close.
func (at *AutoTrader) swapTakeProfit(symbol, positionSide, side string, quantity, oldTP, newTP float64) error {
	if err := at.trader.CancelTakeProfitOrders(symbol); err != nil {
		return fmt.Errorf("failed to cancel existing take profit (no changes made): %w", err)
	}
	var lastErr error
	for attempt := 1; attempt <= 3; attempt++ {
		if lastErr = at.trader.SetTakeProfit(symbol, positionSide, quantity, newTP); lastErr == nil {
			logger.Infof("  ✓ Take profit moved: %.4f → %.4f", oldTP, newTP)
			return nil
		}
		logger.Infof("  ⚠ SetTakeProfit attempt %d/3 failed: %v", attempt, lastErr)
		time.Sleep(300 * time.Millisecond)
	}
	if oldTP > 0 {
		if rerr := at.trader.SetTakeProfit(symbol, positionSide, quantity, oldTP); rerr == nil {
			return fmt.Errorf("take profit update to %.4f failed, previous %.4f restored: %w", newTP, oldTP, lastErr)
		}
	}
	return fmt.Errorf("take profit update to %.4f failed: %w", newTP, lastErr)
}

// executeCloseLongWithRecord executes close long position and records detailed information
func (at *AutoTrader) executeCloseLongWithRecord(decision *kernel.Decision, actionRecord *store.DecisionAction) error {
	logger.Infof("  🔄 Close long: %s", decision.Symbol)

	// Get current price
	marketData, err := market.GetWithExchange(decision.Symbol, at.exchange)
	if err != nil {
		return err
	}
	actionRecord.Price = marketData.CurrentPrice

	// Normalize symbol for database lookup
	normalizedSymbol := market.Normalize(decision.Symbol)

	// Get entry price and quantity - prioritize local database for accurate quantity
	var entryPrice float64
	var quantity float64

	// First try to get from local database (more accurate for quantity)
	if at.store != nil {
		if openPos, err := at.store.Position().GetOpenPositionBySymbol(at.id, normalizedSymbol, "LONG"); err == nil && openPos != nil {
			quantity = openPos.Quantity
			entryPrice = openPos.EntryPrice
			logger.Infof("  📊 Using local position data: qty=%.8f, entry=%.2f", quantity, entryPrice)
		}
	}

	// Fallback to exchange API if local data not found
	if quantity == 0 {
		positions, err := at.trader.GetPositions()
		if err == nil {
			for _, pos := range positions {
				if pos["symbol"] == decision.Symbol && pos["side"] == "long" {
					if ep, ok := pos["entryPrice"].(float64); ok {
						entryPrice = ep
					}
					if amt, ok := pos["positionAmt"].(float64); ok && amt > 0 {
						quantity = amt
					}
					break
				}
			}
		}
		logger.Infof("  📊 Using exchange position data: qty=%.8f, entry=%.2f", quantity, entryPrice)
	}

	// Safety check: if quantity is still 0, check if we have a short position that needs closing
	if quantity == 0 && at.shouldAutoCorrectCloseDirection(decision.Symbol, "long") {
		logger.Warnf("⚠️ [%s] executeCloseLongWithRecord: no long position found for %s, but found active SHORT position. Auto-correcting to executeCloseShortWithRecord.", at.name, decision.Symbol)
		decision.Action = "close_short"
		if actionRecord != nil {
			actionRecord.Action = "close_short"
		}
		return at.executeCloseShortWithRecord(decision, actionRecord)
	}

	// Close position
	order, err := at.trader.CloseLong(decision.Symbol, 0) // 0 = close all
	if err != nil {
		return err
	}

	// Record order ID
	if orderID, ok := order["orderId"].(int64); ok {
		actionRecord.OrderID = orderID
	}

	// Record order to database and poll for confirmation
	at.recordAndConfirmOrder(order, decision.Symbol, "close_long", quantity, marketData.CurrentPrice, 0, entryPrice)

	// Clean up position memory
	at.deletePositionMemory(decision.Symbol, "long")

	logger.Infof("  ✓ Position closed successfully")
	return nil
}

// executeCloseShortWithRecord executes close short position and records detailed information
func (at *AutoTrader) executeCloseShortWithRecord(decision *kernel.Decision, actionRecord *store.DecisionAction) error {
	logger.Infof("  🔄 Close short: %s", decision.Symbol)

	// Get current price
	marketData, err := market.GetWithExchange(decision.Symbol, at.exchange)
	if err != nil {
		return err
	}
	actionRecord.Price = marketData.CurrentPrice

	// Normalize symbol for database lookup
	normalizedSymbol := market.Normalize(decision.Symbol)

	// Get entry price and quantity - prioritize local database for accurate quantity
	var entryPrice float64
	var quantity float64

	// First try to get from local database (more accurate for quantity)
	if at.store != nil {
		if openPos, err := at.store.Position().GetOpenPositionBySymbol(at.id, normalizedSymbol, "SHORT"); err == nil && openPos != nil {
			quantity = openPos.Quantity
			entryPrice = openPos.EntryPrice
			logger.Infof("  📊 Using local position data: qty=%.8f, entry=%.2f", quantity, entryPrice)
		}
	}

	// Fallback to exchange API if local data not found
	if quantity == 0 {
		positions, err := at.trader.GetPositions()
		if err == nil {
			for _, pos := range positions {
				if pos["symbol"] == decision.Symbol && pos["side"] == "short" {
					if ep, ok := pos["entryPrice"].(float64); ok {
						entryPrice = ep
					}
					if amt, ok := pos["positionAmt"].(float64); ok {
						quantity = -amt // positionAmt is negative for short
					}
					break
				}
			}
		}
		logger.Infof("  📊 Using exchange position data: qty=%.8f, entry=%.2f", quantity, entryPrice)
	}

	// Safety check: if quantity is still 0, check if we have a long position that needs closing
	if quantity == 0 && at.shouldAutoCorrectCloseDirection(decision.Symbol, "short") {
		logger.Warnf("⚠️ [%s] executeCloseShortWithRecord: no short position found for %s, but found active LONG position. Auto-correcting to executeCloseLongWithRecord.", at.name, decision.Symbol)
		decision.Action = "close_long"
		if actionRecord != nil {
			actionRecord.Action = "close_long"
		}
		return at.executeCloseLongWithRecord(decision, actionRecord)
	}

	// Close position
	order, err := at.trader.CloseShort(decision.Symbol, 0) // 0 = close all
	if err != nil {
		return err
	}

	// Record order ID
	if orderID, ok := order["orderId"].(int64); ok {
		actionRecord.OrderID = orderID
	}

	// Record order to database and poll for confirmation
	at.recordAndConfirmOrder(order, decision.Symbol, "close_short", quantity, marketData.CurrentPrice, 0, entryPrice)

	// Clean up position memory
	at.deletePositionMemory(decision.Symbol, "short")

	logger.Infof("  ✓ Position closed successfully")
	return nil
}

// GetID gets trader ID
func (at *AutoTrader) GetID() string {
	return at.id
}

// IsRunning reports whether the trading loop is active (started or still draining).
func (at *AutoTrader) IsRunning() bool {
	at.isRunningMutex.RLock()
	defer at.isRunningMutex.RUnlock()
	return at.isRunning || at.isLoopRunning
}

// GetUnderlyingTrader returns the underlying Trader interface implementation
// This is used by components that need direct exchange access
func (at *AutoTrader) GetUnderlyingTrader() Trader {
	return at.trader
}

// GetName gets trader name
func (at *AutoTrader) GetName() string {
	return at.name
}

// GetAIModel gets AI model
func (at *AutoTrader) GetAIModel() string {
	return at.aiModel
}

// GetExchange gets exchange
func (at *AutoTrader) GetExchange() string {
	return at.exchange
}

// IsAdvisory reports whether the trader runs in watch-only advisory mode.
func (at *AutoTrader) IsAdvisory() bool {
	return at.isAdvisory
}

// GetShowInCompetition returns whether trader should be shown in competition
func (at *AutoTrader) GetShowInCompetition() bool {
	if at.isAdvisory {
		return false
	}
	return at.showInCompetition
}

// SetShowInCompetition sets whether trader should be shown in competition
func (at *AutoTrader) SetShowInCompetition(show bool) {
	if at.isAdvisory {
		at.showInCompetition = false
		return
	}
	at.showInCompetition = show
}

// SetCustomPrompt sets custom trading strategy prompt
func (at *AutoTrader) SetCustomPrompt(prompt string) {
	at.customPrompt = prompt
}

// SetOverrideBasePrompt sets whether to override base prompt
func (at *AutoTrader) SetOverrideBasePrompt(override bool) {
	at.overrideBasePrompt = override
}

// GetSystemPromptTemplate gets current system prompt template name (from strategy config)
func (at *AutoTrader) GetSystemPromptTemplate() string {
	if at.strategyEngine != nil {
		config := at.strategyEngine.GetConfig()
		if config.CustomPrompt != "" {
			return "custom"
		}
	}
	return "strategy"
}

// saveEquitySnapshot saves equity snapshot independently (for drawing profit curve, decoupled from AI decision)
func (at *AutoTrader) saveEquitySnapshot(ctx *kernel.Context) {
	if at.store == nil || ctx == nil {
		return
	}

	snapshot := &store.EquitySnapshot{
		TraderID:      at.id,
		Timestamp:     time.Now().UTC(),
		TotalEquity:   ctx.Account.TotalEquity,
		Balance:       ctx.Account.TotalEquity - ctx.Account.UnrealizedPnL,
		UnrealizedPnL: ctx.Account.UnrealizedPnL,
		PositionCount: ctx.Account.PositionCount,
		MarginUsedPct: ctx.Account.MarginUsedPct,
	}

	if err := at.store.Equity().Save(snapshot); err != nil {
		logger.Infof("⚠️ Failed to save equity snapshot: %v", err)
	}
}

// saveDecision saves AI decision log to database (only records AI input/output, for debugging)
func (at *AutoTrader) saveDecision(record *store.DecisionRecord) error {
	if at.store == nil {
		return nil
	}

	at.cycleNumber++
	record.CycleNumber = at.cycleNumber
	record.TraderID = at.id

	if record.Timestamp.IsZero() {
		record.Timestamp = time.Now().UTC()
	}

	if err := at.store.Decision().LogDecision(record); err != nil {
		logger.Infof("⚠️ Failed to save decision record: %v", err)
		return err
	}

	logger.Infof("📝 Decision record saved: trader=%s, cycle=%d", at.id, at.cycleNumber)
	return nil
}

// GetStore gets data store (for external access to decision records, etc.)
func (at *AutoTrader) GetStore() *store.Store {
	return at.store
}

// GetStatus gets system status (for API)
func (at *AutoTrader) GetStatus() map[string]interface{} {
	aiProvider := "DeepSeek"
	if at.config.UseQwen {
		aiProvider = "Qwen"
	}

	at.isRunningMutex.RLock()
	isRunning := at.isRunning
	isLoopRunning := at.isLoopRunning
	at.isRunningMutex.RUnlock()

	result := map[string]interface{}{
		"trader_id":       at.id,
		"trader_name":     at.name,
		"ai_model":        at.aiModel,
		"exchange":        at.exchange,
		"is_advisory":     at.isAdvisory,
		"is_running":      isRunning,
		"is_loop_running": isLoopRunning,
		"start_time":      at.startTime.Format(time.RFC3339),
		"runtime_minutes": int(time.Since(at.startTime).Minutes()),
		"call_count":      at.callCount,
		"initial_balance": at.initialBalance,
		"scan_interval":   at.config.ScanInterval.String(),
		"stop_until":      at.stopUntil.Format(time.RFC3339),
		"last_reset_time": at.lastResetTime.Format(time.RFC3339),
		"ai_provider":     aiProvider,
	}

	return result
}

// GetAccountInfo gets account information (for API)
func (at *AutoTrader) GetAccountInfo() (map[string]interface{}, error) {
	balance, err := at.trader.GetBalance()
	if err != nil {
		return nil, fmt.Errorf("failed to get balance: %w", err)
	}

	// Get account fields
	totalWalletBalance := 0.0
	totalUnrealizedProfit := 0.0
	availableBalance := 0.0
	totalEquity := 0.0

	if wallet, ok := balance["totalWalletBalance"].(float64); ok {
		totalWalletBalance = wallet
	}
	if unrealized, ok := balance["totalUnrealizedProfit"].(float64); ok {
		totalUnrealizedProfit = unrealized
	}
	if avail, ok := balance["availableBalance"].(float64); ok {
		availableBalance = avail
	}

	// Use totalEquity directly if provided by trader (more accurate)
	if eq, ok := balance["totalEquity"].(float64); ok && eq > 0 {
		totalEquity = eq
	} else {
		// Fallback: Total Equity = Wallet balance + Unrealized profit
		totalEquity = totalWalletBalance + totalUnrealizedProfit
	}

	// Get positions to calculate total margin
	positions, err := at.trader.GetPositions()
	if err != nil {
		return nil, fmt.Errorf("failed to get positions: %w", err)
	}

	totalMarginUsed := 0.0
	totalUnrealizedPnLCalculated := 0.0
	for _, pos := range positions {
		markPrice := pos["markPrice"].(float64)
		quantity := pos["positionAmt"].(float64)
		if quantity < 0 {
			quantity = -quantity
		}
		unrealizedPnl := pos["unRealizedProfit"].(float64)
		totalUnrealizedPnLCalculated += unrealizedPnl

		leverage := 10
		if lev, ok := pos["leverage"].(float64); ok {
			leverage = int(lev)
		}
		marginUsed := (quantity * markPrice) / float64(leverage)
		totalMarginUsed += marginUsed
	}

	// Verify unrealized P&L consistency (API value vs calculated from positions)
	// Note: Lighter API may return 0 for unrealized PnL, this is a known limitation
	diff := math.Abs(totalUnrealizedProfit - totalUnrealizedPnLCalculated)
	if diff > 5.0 { // Only warn if difference is significant (> 5 USDT)
		logger.Infof("⚠️ Unrealized P&L inconsistency (Lighter API limitation): API=%.4f, Calculated=%.4f, Diff=%.4f",
			totalUnrealizedProfit, totalUnrealizedPnLCalculated, diff)
	}

	currentUnrealizedPnL := totalUnrealizedProfit
	if currentUnrealizedPnL == 0 && totalUnrealizedPnLCalculated != 0 {
		currentUnrealizedPnL = totalUnrealizedPnLCalculated
	}

	// Calculate closed net PnL from position history
	var closedNetPnL float64
	if at.store != nil {
		if netPnL, err := at.store.Position().GetClosedNetPnL(at.id); err == nil {
			closedNetPnL = netPnL
		} else {
			logger.Infof("⚠️ [%s] Failed to get closed positions net PnL: %v", at.name, err)
		}
	}

	// Total PnL = Closed Net Realized PnL + Current Open Positions Unrealized PnL
	totalPnL := closedNetPnL + currentUnrealizedPnL
	totalPnLPct := 0.0
	if at.initialBalance > 0 {
		totalPnLPct = (totalPnL / at.initialBalance) * 100
	} else if at.initialBalance < 0 {
		logger.Infof("⚠️ Initial Balance abnormal: %.2f, cannot calculate P&L percentage", at.initialBalance)
	}

	marginUsedPct := 0.0
	if totalEquity > 0 {
		marginUsedPct = (totalMarginUsed / totalEquity) * 100
	}

	return map[string]interface{}{
		// Core fields
		"total_equity":      totalEquity,          // Account equity = wallet + unrealized
		"wallet_balance":    totalWalletBalance,   // Wallet balance (excluding unrealized P&L)
		"unrealized_profit": currentUnrealizedPnL, // Unrealized P&L (supports exchanges like Lighter where balance endpoint returns 0)
		"available_balance": availableBalance,     // Available balance

		// P&L statistics
		"total_pnl":       totalPnL,          // Total P&L = Closed Net PnL + Current Unrealized PnL
		"total_pnl_pct":   totalPnLPct,       // Total P&L percentage
		"closed_net_pnl":  closedNetPnL,      // Closed net realized PnL
		"initial_balance": at.initialBalance, // Initial balance
		"daily_pnl":       at.dailyPnL,       // Daily P&L

		// Position information
		"position_count":  len(positions),  // Position count
		"margin_used":     totalMarginUsed, // Margin used
		"margin_used_pct": marginUsedPct,   // Margin usage rate
	}, nil
}

// GetPositions gets position list (for API)
func (at *AutoTrader) GetPositions() ([]map[string]interface{}, error) {
	positions, err := at.trader.GetPositions()
	if err != nil {
		return nil, fmt.Errorf("failed to get positions: %w", err)
	}

	var result []map[string]interface{}
	for _, pos := range positions {
		symbol := pos["symbol"].(string)
		side := pos["side"].(string)
		entryPrice := pos["entryPrice"].(float64)
		markPrice := pos["markPrice"].(float64)
		quantity := pos["positionAmt"].(float64)
		if quantity < 0 {
			quantity = -quantity
		}
		unrealizedPnl := pos["unRealizedProfit"].(float64)
		liquidationPrice := pos["liquidationPrice"].(float64)

		leverage := 10
		if lev, ok := pos["leverage"].(float64); ok {
			leverage = int(lev)
		}

		// Calculate margin used
		marginUsed := (quantity * markPrice) / float64(leverage)

		// Calculate P&L percentage (based on margin)
		pnlPct := calculatePnLPercentage(unrealizedPnl, marginUsed)

		// Fetch TP/SL protection orders if available
		var slPrice, tpPrice float64
		if orders, oerr := at.trader.GetOpenOrders(symbol); oerr == nil {
			slPrice, tpPrice = findProtectionPrices(orders, side)
		}

		result = append(result, map[string]interface{}{
			"symbol":             symbol,
			"side":               side,
			"entry_price":        entryPrice,
			"mark_price":         markPrice,
			"quantity":           quantity,
			"leverage":           leverage,
			"unrealized_pnl":     unrealizedPnl,
			"unrealized_pnl_pct": pnlPct,
			"liquidation_price":  liquidationPrice,
			"margin_used":        marginUsed,
			"stop_loss_price":    slPrice,
			"take_profit_price":  tpPrice,
		})
	}

	return result, nil
}

// calculatePnLPercentage calculates P&L percentage (based on margin, automatically considers leverage)
// Return rate = Unrealized P&L / Margin × 100%
func calculatePnLPercentage(unrealizedPnl, marginUsed float64) float64 {
	if marginUsed > 0 {
		return (unrealizedPnl / marginUsed) * 100
	}
	return 0.0
}

// findProtectionPrices extracts the effective stop-loss / take-profit trigger
// prices for a position side from exchange open orders. "Effective" means the
// order that would trigger first: for a long the highest stop (closest from
// below), for a short the lowest stop (closest from above).
func findProtectionPrices(orders []OpenOrder, side string) (sl, tp float64) {
	isLong := strings.EqualFold(side, "long")
	for _, o := range orders {
		if o.StopPrice <= 0 {
			continue
		}
		// Empty / BOTH / NET position side (one-way mode) matches any side.
		if ps := strings.ToUpper(o.PositionSide); ps != "" && ps != "BOTH" && ps != "NET" && !strings.EqualFold(ps, side) {
			continue
		}
		t := strings.ToUpper(o.Type)
		switch {
		case strings.Contains(t, "TRAILING"):
			continue
		case strings.Contains(t, "TAKE_PROFIT"):
			if tp == 0 || (isLong && o.StopPrice < tp) || (!isLong && o.StopPrice > tp) {
				tp = o.StopPrice
			}
		case strings.Contains(t, "STOP"):
			if sl == 0 || (isLong && o.StopPrice > sl) || (!isLong && o.StopPrice < sl) {
				sl = o.StopPrice
			}
		}
	}
	return sl, tp
}

// sortDecisionsByPriority sorts decisions: close positions first, then open positions, finally hold/wait
// This avoids position stacking overflow when changing positions
func sortDecisionsByPriority(decisions []kernel.Decision) []kernel.Decision {
	if len(decisions) <= 1 {
		return decisions
	}

	// Define priority
	getActionPriority := func(action string) int {
		switch action {
		case "close_long", "close_short", "reduce_long", "reduce_short":
			return 1 // Highest priority: close/reduce positions first to free margin
		case "open_long", "open_short", "add_long", "add_short":
			return 2 // Second priority: open/add positions later
		case "update_stop_loss":
			return 3 // Protect existing positions after opens/adds
		case "hold", "wait":
			return 4 // Lowest priority: wait
		default:
			return 999 // Unknown actions at the end
		}
	}

	// Copy decision list
	sorted := make([]kernel.Decision, len(decisions))
	copy(sorted, decisions)

	// Sort by priority
	for i := 0; i < len(sorted)-1; i++ {
		for j := i + 1; j < len(sorted); j++ {
			if getActionPriority(sorted[i].Action) > getActionPriority(sorted[j].Action) {
				sorted[i], sorted[j] = sorted[j], sorted[i]
			}
		}
	}

	return sorted
}

const (
	// The monitor arms only once the underlying PRICE has moved +5% in the
	// position's favor (leverage-independent — at 10x the old margin-basis
	// check armed at a +0.5% price wiggle and strangled every winner), then
	// closes if the position gives back 40% of its peak profit.
	drawdownClosePriceGainPct = 5.0
	drawdownCloseGivebackPct  = 40.0
)

// shouldDrawdownClose reports whether the profit-protection close should fire.
// pricePnLPct is the price-basis move in the position's favor; drawdownPct is
// the relative giveback from the position's peak profit.
func shouldDrawdownClose(pricePnLPct, drawdownPct float64) bool {
	return pricePnLPct > drawdownClosePriceGainPct && drawdownPct >= drawdownCloseGivebackPct
}

// startDrawdownMonitor starts drawdown monitoring
func (at *AutoTrader) startDrawdownMonitor(stopCh <-chan struct{}) {
	at.monitorWg.Add(1)
	go func() {
		defer at.monitorWg.Done()

		ticker := time.NewTicker(1 * time.Minute) // Check every minute
		defer ticker.Stop()

		logger.Info("📊 Started position drawdown monitoring (check every minute)")

		for {
			select {
			case <-ticker.C:
				at.checkPositionDrawdown()
			case <-stopCh:
				logger.Info("⏹ Stopped position drawdown monitoring")
				return
			}
		}
	}()
}

// checkPositionDrawdown checks position drawdown situation
func (at *AutoTrader) checkPositionDrawdown() {
	// Get current positions
	positions, err := at.trader.GetPositions()
	if err != nil {
		logger.Infof("❌ Drawdown monitoring: failed to get positions: %v", err)
		return
	}

	currentPositionKeys := make(map[string]bool)

	for _, pos := range positions {
		symbol := pos["symbol"].(string)
		side := pos["side"].(string)
		entryPrice := pos["entryPrice"].(float64)
		markPrice := pos["markPrice"].(float64)
		quantity := pos["positionAmt"].(float64)
		if quantity < 0 {
			quantity = -quantity // Short position quantity is negative, convert to positive
		}

		// Guard: skip if entry price is zero (prevents division by zero panic)
		if entryPrice <= 0 {
			logger.Warnf("⚠️ Drawdown monitoring: %s %s has zero entry price, skipping", symbol, side)
			continue
		}

		// Calculate current P&L percentage
		leverage := 10 // Default value
		if lev, ok := pos["leverage"].(float64); ok {
			leverage = int(lev)
		}

		// Price-basis move drives the close decision so the trigger point does
		// not tighten as leverage grows; the margin-basis (leveraged) value is
		// only kept for the peak cache shown alongside margin-based PnL% in
		// prompts.
		var pricePnLPct float64
		if side == "long" {
			pricePnLPct = ((markPrice - entryPrice) / entryPrice) * 100
		} else {
			pricePnLPct = ((entryPrice - markPrice) / entryPrice) * 100
		}
		currentPnLPct := pricePnLPct * float64(leverage)

		// Construct unique position identifier (distinguish long/short)
		posKey := symbol + "_" + side
		currentPositionKeys[posKey] = true

		// Get historical peak profit for this position
		at.peakPnLCacheMutex.RLock()
		peakPnLPct, exists := at.peakPnLCache[posKey]
		at.peakPnLCacheMutex.RUnlock()

		if !exists {
			// If no historical peak record, use current P&L as initial value
			peakPnLPct = currentPnLPct
			at.UpdatePeakPnL(symbol, side, currentPnLPct)
		} else {
			// Update peak cache
			at.UpdatePeakPnL(symbol, side, currentPnLPct)
		}

		// Calculate drawdown (magnitude of decline from peak)
		var drawdownPct float64
		if peakPnLPct > 0 && currentPnLPct < peakPnLPct {
			drawdownPct = ((peakPnLPct - currentPnLPct) / peakPnLPct) * 100
		}

		// Check close position condition: price move > +5% and drawdown >= 40%
		if shouldDrawdownClose(pricePnLPct, drawdownPct) {
			logger.Infof("🚨 Drawdown close position condition triggered: %s %s | Price move: %.2f%% | Current profit: %.2f%% | Peak profit: %.2f%% | Drawdown: %.2f%%",
				symbol, side, pricePnLPct, currentPnLPct, peakPnLPct, drawdownPct)

			// Execute close position
			if err := at.emergencyClosePosition(symbol, side); err != nil {
				logger.Infof("❌ Drawdown close position failed (%s %s): %v", symbol, side, err)
				at.notifyDrawdownCloseOnTelegram(symbol, side, pricePnLPct, drawdownPct, err)
			} else {
				logger.Infof("✅ Drawdown close position succeeded: %s %s", symbol, side)
				at.notifyDrawdownCloseOnTelegram(symbol, side, pricePnLPct, drawdownPct, nil)
				// Clear cache for this position after closing
				at.ClearPeakPnLCache(symbol, side)
				at.deletePositionMemory(symbol, side)
			}
		} else if pricePnLPct > drawdownClosePriceGainPct {
			// Record situations close to close position condition (for debugging)
			logger.Infof("📊 Drawdown monitoring: %s %s | Price move: %.2f%% | Profit: %.2f%% | Peak: %.2f%% | Drawdown: %.2f%%",
				symbol, side, pricePnLPct, currentPnLPct, peakPnLPct, drawdownPct)
		}
	}

	// Drop peak records whose position no longer exists: a stale peak from a
	// previous position on the same symbol+side would otherwise leak into the
	// new position's prompt and drawdown check.
	at.peakPnLCacheMutex.Lock()
	for key := range at.peakPnLCache {
		if !currentPositionKeys[key] {
			delete(at.peakPnLCache, key)
		}
	}
	at.peakPnLCacheMutex.Unlock()
}

// emergencyClosePosition emergency close position function
func (at *AutoTrader) emergencyClosePosition(symbol, side string) error {
	switch side {
	case "long":
		order, err := at.trader.CloseLong(symbol, 0) // 0 = close all
		if err != nil {
			return err
		}
		logger.Infof("✅ Emergency close long position succeeded, order ID: %v", order["orderId"])
	case "short":
		order, err := at.trader.CloseShort(symbol, 0) // 0 = close all
		if err != nil {
			return err
		}
		logger.Infof("✅ Emergency close short position succeeded, order ID: %v", order["orderId"])
	default:
		return fmt.Errorf("unknown position direction: %s", side)
	}

	return nil
}

// GetPeakPnLCache gets peak profit cache
func (at *AutoTrader) GetPeakPnLCache() map[string]float64 {
	at.peakPnLCacheMutex.RLock()
	defer at.peakPnLCacheMutex.RUnlock()

	// Return a copy of the cache
	cache := make(map[string]float64)
	for k, v := range at.peakPnLCache {
		cache[k] = v
	}
	return cache
}

// UpdatePeakPnL updates peak profit cache
func (at *AutoTrader) UpdatePeakPnL(symbol, side string, currentPnLPct float64) {
	at.peakPnLCacheMutex.Lock()
	defer at.peakPnLCacheMutex.Unlock()

	posKey := symbol + "_" + side
	if peak, exists := at.peakPnLCache[posKey]; exists {
		// Update peak (if long, take larger value; if short, currentPnLPct is negative, also compare)
		if currentPnLPct > peak {
			at.peakPnLCache[posKey] = currentPnLPct
		}
	} else {
		// First time recording
		at.peakPnLCache[posKey] = currentPnLPct
	}
}

// ClearPeakPnLCache clears peak cache for specified position
func (at *AutoTrader) ClearPeakPnLCache(symbol, side string) {
	at.peakPnLCacheMutex.Lock()
	defer at.peakPnLCacheMutex.Unlock()

	posKey := symbol + "_" + side
	delete(at.peakPnLCache, posKey)
}

// updatePositionStatusNote updates the rolling status note for a held position.
func (at *AutoTrader) updatePositionStatusNote(symbol, action, note string) {
	if strings.TrimSpace(note) == "" {
		return
	}
	at.positionMemoryMutex.Lock()
	defer at.positionMemoryMutex.Unlock()

	// 1. Try existing memory entry
	for _, suffix := range []string{"_long", "_short"} {
		key := symbol + suffix
		if entry, exists := at.positionMemory[key]; exists && entry != nil {
			entry.StatusNote = note
			logger.Infof("  ⏱️ Position memory status updated for %s: %s", key, note)
			return
		}
	}
	normSymbol := market.Normalize(symbol)
	for _, suffix := range []string{"_long", "_short"} {
		key := normSymbol + suffix
		if entry, exists := at.positionMemory[key]; exists && entry != nil {
			entry.StatusNote = note
			logger.Infof("  ⏱️ Position memory status updated for %s: %s", key, note)
			return
		}
	}

	// 2. If no prior entry exists (e.g. position opened before this feature or before container restart),
	// create an entry now so rolling status can still be tracked and displayed!
	targetKey := symbol + "_long"
	for _, suffix := range []string{"_long", "_short"} {
		if _, exists := at.positionFirstSeenTime[symbol+suffix]; exists {
			targetKey = symbol + suffix
			break
		}
		if _, exists := at.peakPnLCache[symbol+suffix]; exists {
			targetKey = symbol + suffix
			break
		}
	}
	at.positionMemory[targetKey] = &positionMemoryEntry{StatusNote: note}
	logger.Infof("  ⏱️ Position memory status initialized for %s: %s", targetKey, note)
}

// deletePositionMemory removes memory entries for a closed position.
func (at *AutoTrader) deletePositionMemory(symbol, side string) {
	at.positionMemoryMutex.Lock()
	delete(at.positionMemory, symbol+"_"+strings.ToLower(side))
	delete(at.positionMemory, market.Normalize(symbol)+"_"+strings.ToLower(side))
	at.positionMemoryMutex.Unlock()
	at.removeBreakevenGuard(symbol, side)
}

// getActivePositionSides checks both exchange and local store to detect whether
// a long or short position currently exists for the given symbol.
func (at *AutoTrader) getActivePositionSides(symbol string) (hasLong bool, hasShort bool) {
	normSymbol := market.Normalize(symbol)

	// Check exchange positions first (ground truth)
	if at.trader != nil {
		if positions, err := at.trader.GetPositions(); err == nil {
			for _, pos := range positions {
				posSym, _ := pos["symbol"].(string)
				if posSym == symbol || market.Normalize(posSym) == normSymbol {
					side, _ := pos["side"].(string)
					amt, _ := pos["positionAmt"].(float64)
					if strings.EqualFold(side, "long") || amt > 0 {
						hasLong = true
					} else if strings.EqualFold(side, "short") || amt < 0 {
						hasShort = true
					}
				}
			}
		}
	}

	// Also check local store as secondary verification or fallback
	if at.store != nil {
		if !hasLong {
			if pos, err := at.store.Position().GetOpenPositionBySymbol(at.id, normSymbol, "LONG"); err == nil && pos != nil && pos.Quantity > 0 {
				hasLong = true
			} else if pos, err := at.store.Position().GetOpenPositionBySymbol(at.id, symbol, "LONG"); err == nil && pos != nil && pos.Quantity > 0 {
				hasLong = true
			}
		}
		if !hasShort {
			if pos, err := at.store.Position().GetOpenPositionBySymbol(at.id, normSymbol, "SHORT"); err == nil && pos != nil && pos.Quantity > 0 {
				hasShort = true
			} else if pos, err := at.store.Position().GetOpenPositionBySymbol(at.id, symbol, "SHORT"); err == nil && pos != nil && pos.Quantity > 0 {
				hasShort = true
			}
		}
	}

	return hasLong, hasShort
}

// shouldAutoCorrectCloseDirection checks if the requested close action direction (long/short)
// contradicts actual positions, and whether it should be auto-corrected to the opposite side.
func (at *AutoTrader) shouldAutoCorrectCloseDirection(symbol string, requestedSide string) bool {
	hasLong, hasShort := at.getActivePositionSides(symbol)
	if requestedSide == "long" {
		// Requested close_long, but no long position exists while a short position DOES exist
		return !hasLong && hasShort
	} else if requestedSide == "short" {
		// Requested close_short, but no short position exists while a long position DOES exist
		return !hasShort && hasLong
	}
	return false
}

// resolveGenericCloseAction resolves generic actions like "close" or "close_position"
// to "close_long" or "close_short" based on active positions.
func (at *AutoTrader) resolveGenericCloseAction(symbol string) string {
	hasLong, hasShort := at.getActivePositionSides(symbol)
	if hasLong && !hasShort {
		return "close_long"
	}
	if hasShort && !hasLong {
		return "close_short"
	}
	return ""
}

// restorePositionMemory attempts to recover the thesis and latest status note from
// decision records in the database (e.g. if the trader or container was restarted).
func (at *AutoTrader) restorePositionMemory(symbol, side, existingStatusNote string) (string, string) {
	if at.store == nil {
		return "", existingStatusNote
	}
	records, err := at.store.Decision().GetLatestRecords(at.id, 50)
	if err != nil || len(records) == 0 {
		return "", existingStatusNote
	}

	normSym := market.Normalize(symbol)
	var recoveredThesis string
	recoveredStatusNote := existingStatusNote

	// records are sorted from oldest to newest by GetLatestRecords
	for i := len(records) - 1; i >= 0; i-- {
		r := records[i]
		if r.DecisionJSON == "" {
			continue
		}
		var decs []kernel.Decision
		if err := json.Unmarshal([]byte(r.DecisionJSON), &decs); err != nil {
			continue
		}
		for _, d := range decs {
			if market.Normalize(d.Symbol) == normSym {
				if recoveredStatusNote == "" && d.StatusNote != "" {
					recoveredStatusNote = d.StatusNote
				}
				if recoveredThesis == "" && (d.Action == "open_long" || d.Action == "open_short") && d.Thesis != "" {
					recoveredThesis = d.Thesis
				}
			}
		}
		if recoveredThesis != "" && recoveredStatusNote != "" {
			break
		}
	}

	posKey := symbol + "_" + strings.ToLower(side)
	at.positionMemoryMutex.Lock()
	if entry, exists := at.positionMemory[posKey]; exists && entry != nil {
		if entry.Thesis == "" && recoveredThesis != "" {
			entry.Thesis = recoveredThesis
		}
		if entry.StatusNote == "" && recoveredStatusNote != "" {
			entry.StatusNote = recoveredStatusNote
		}
	} else if recoveredThesis != "" || recoveredStatusNote != "" {
		at.positionMemory[posKey] = &positionMemoryEntry{
			Thesis:     recoveredThesis,
			StatusNote: recoveredStatusNote,
		}
	}
	at.positionMemoryMutex.Unlock()

	if recoveredThesis != "" {
		logger.Infof("  📌 Restored entry thesis from DB for %s: %s", posKey, recoveredThesis)
	}

	return recoveredThesis, recoveredStatusNote
}

// recordAndConfirmOrder polls order status for actual fill data and records position
// action: open_long, open_short, close_long, close_short
// entryPrice: entry price when closing (0 when opening)
func (at *AutoTrader) recordAndConfirmOrder(orderResult map[string]interface{}, symbol, action string, quantity float64, price float64, leverage int, entryPrice float64) {
	if at.store == nil {
		return
	}

	// Get order ID (supports multiple types)
	var orderID string
	switch v := orderResult["orderId"].(type) {
	case int64:
		orderID = fmt.Sprintf("%d", v)
	case float64:
		orderID = fmt.Sprintf("%.0f", v)
	case string:
		orderID = v
	default:
		orderID = fmt.Sprintf("%v", v)
	}

	if orderID == "" || orderID == "0" {
		logger.Infof("  ⚠️ Order ID is empty, skipping record")
		return
	}

	// Determine positionSide
	var positionSide string
	switch action {
	case "open_long", "close_long":
		positionSide = "LONG"
	case "open_short", "close_short":
		positionSide = "SHORT"
	}

	var actualPrice = price
	var actualQty = quantity
	var fee float64

	// Exchanges with OrderSync: Skip immediate order recording, let OrderSync handle it
	// This ensures accurate data from GetTrades API and avoids duplicate records
	switch at.exchange {
	case "binance", "hyperliquid", "okx", "bitget", "gate":
		logger.Infof("  📝 Order submitted (id: %s), will be synced by OrderSync", orderID)
		return
	}

	// For exchanges without OrderSync (e.g., Binance): record immediately and poll for fill data
	orderRecord := at.createOrderRecord(orderID, symbol, action, positionSide, quantity, price, leverage)
	if err := at.store.Order().CreateOrder(orderRecord); err != nil {
		logger.Infof("  ⚠️ Failed to record order: %v", err)
	} else {
		logger.Infof("  📝 Order recorded: %s [%s] %s", orderID, action, symbol)
	}

	// Wait for order to be filled and get actual fill data
	time.Sleep(500 * time.Millisecond)
	for i := 0; i < 5; i++ {
		status, err := at.trader.GetOrderStatus(symbol, orderID)
		if err == nil {
			statusStr, _ := status["status"].(string)
			if statusStr == "FILLED" {
				// Get actual fill price
				if avgPrice, ok := status["avgPrice"].(float64); ok && avgPrice > 0 {
					actualPrice = avgPrice
				}
				// Get actual executed quantity
				if execQty, ok := status["executedQty"].(float64); ok && execQty > 0 {
					actualQty = execQty
				}
				// Get commission/fee
				if commission, ok := status["commission"].(float64); ok {
					fee = commission
				}
				logger.Infof("  ✅ Order filled: avgPrice=%.6f, qty=%.6f, fee=%.6f", actualPrice, actualQty, fee)

				// Update order status to FILLED
				if err := at.store.Order().UpdateOrderStatus(orderRecord.ID, "FILLED", actualQty, actualPrice, fee); err != nil {
					logger.Infof("  ⚠️ Failed to update order status: %v", err)
				}

				// Record fill details
				at.recordOrderFill(orderRecord.ID, orderID, symbol, action, actualPrice, actualQty, fee)
				break
			} else if statusStr == "CANCELED" || statusStr == "EXPIRED" || statusStr == "REJECTED" {
				logger.Infof("  ⚠️ Order %s, skipping position record", statusStr)

				// Update order status
				if err := at.store.Order().UpdateOrderStatus(orderRecord.ID, statusStr, 0, 0, 0); err != nil {
					logger.Infof("  ⚠️ Failed to update order status: %v", err)
				}
				return
			}
		}
		time.Sleep(500 * time.Millisecond)
	}

	// Normalize symbol for position record consistency
	normalizedSymbolForPosition := market.Normalize(symbol)

	logger.Infof("  📝 Recording position (ID: %s, action: %s, price: %.6f, qty: %.6f, fee: %.4f)",
		orderID, action, actualPrice, actualQty, fee)

	// Record position change with actual fill data (use normalized symbol)
	at.recordPositionChange(orderID, normalizedSymbolForPosition, positionSide, action, actualQty, actualPrice, leverage, entryPrice, fee)
}

// recordPositionChange records position change (create record on open, update record on close)
func (at *AutoTrader) recordPositionChange(orderID, symbol, side, action string, quantity, price float64, leverage int, entryPrice float64, fee float64) {
	if at.store == nil {
		return
	}

	switch action {
	case "open_long", "open_short":
		// Open position: create new position record
		nowMs := time.Now().UTC().UnixMilli()
		pos := &store.TraderPosition{
			TraderID:     at.id,
			ExchangeID:   at.exchangeID, // Exchange account UUID
			ExchangeType: at.exchange,   // Exchange type: binance/bybit/okx/etc
			Symbol:       symbol,
			Side:         side, // LONG or SHORT
			Quantity:     quantity,
			EntryPrice:   price,
			EntryOrderID: orderID,
			EntryTime:    nowMs,
			Leverage:     leverage,
			Status:       "OPEN",
			CreatedAt:    nowMs,
			UpdatedAt:    nowMs,
		}
		if err := at.store.Position().Create(pos); err != nil {
			logger.Infof("  ⚠️ Failed to record position: %v", err)
		} else {
			logger.Infof("  📊 Position recorded [%s] %s %s @ %.4f", at.id[:8], symbol, side, price)
		}

	case "close_long", "close_short":
		// Close position using PositionBuilder for consistent handling
		// PositionBuilder will handle both cases:
		// 1. If open position exists: close it properly
		// 2. If no open position (e.g., table cleared): create a closed position record
		posBuilder := store.NewPositionBuilder(at.store.Position())
		if err := posBuilder.ProcessTrade(
			at.id, at.exchangeID, at.exchange,
			symbol, side, action,
			quantity, price, fee, 0, // realizedPnL will be calculated
			time.Now().UTC().UnixMilli(), orderID,
		); err != nil {
			logger.Infof("  ⚠️ Failed to process close position: %v", err)
		} else {
			logger.Infof("  ✅ Position closed [%s] %s %s @ %.4f", at.id[:8], symbol, side, price)
		}
	}
}

// createOrderRecord creates an order record struct from order details
func (at *AutoTrader) createOrderRecord(orderID, symbol, action, positionSide string, quantity, price float64, leverage int) *store.TraderOrder {
	// Determine order type (market for auto trader)
	orderType := "MARKET"

	// Determine side (BUY/SELL)
	var side string
	switch action {
	case "open_long", "close_short":
		side = "BUY"
	case "open_short", "close_long":
		side = "SELL"
	}

	// Use action as orderAction directly (keep lowercase format)
	orderAction := action

	// Determine if it's a reduce only order
	reduceOnly := (action == "close_long" || action == "close_short")

	// Normalize symbol for consistency
	normalizedSymbol := market.Normalize(symbol)

	return &store.TraderOrder{
		TraderID:        at.id,
		ExchangeID:      at.exchangeID,
		ExchangeType:    at.exchange,
		ExchangeOrderID: orderID,
		Symbol:          normalizedSymbol,
		Side:            side,
		PositionSide:    positionSide,
		Type:            orderType,
		TimeInForce:     "GTC",
		Quantity:        quantity,
		Price:           price,
		Status:          "NEW",
		FilledQuantity:  0,
		AvgFillPrice:    0,
		Commission:      0,
		CommissionAsset: "USDT",
		Leverage:        leverage,
		ReduceOnly:      reduceOnly,
		ClosePosition:   reduceOnly,
		OrderAction:     orderAction,
		CreatedAt:       time.Now().UTC().UnixMilli(),
		UpdatedAt:       time.Now().UTC().UnixMilli(),
	}
}

// recordOrderFill records order fill/trade details
func (at *AutoTrader) recordOrderFill(orderRecordID int64, exchangeOrderID, symbol, action string, price, quantity, fee float64) {
	if at.store == nil {
		return
	}

	// Determine side (BUY/SELL)
	var side string
	switch action {
	case "open_long", "close_short":
		side = "BUY"
	case "open_short", "close_long":
		side = "SELL"
	}

	// Generate a simple trade ID (exchange doesn't always provide one)
	tradeID := fmt.Sprintf("%s-%d", exchangeOrderID, time.Now().UnixNano())

	// Normalize symbol for consistency
	normalizedSymbol := market.Normalize(symbol)

	fill := &store.TraderFill{
		TraderID:        at.id,
		ExchangeID:      at.exchangeID,
		ExchangeType:    at.exchange,
		OrderID:         orderRecordID,
		ExchangeOrderID: exchangeOrderID,
		ExchangeTradeID: tradeID,
		Symbol:          normalizedSymbol,
		Side:            side,
		Price:           price,
		Quantity:        quantity,
		QuoteQuantity:   price * quantity,
		Commission:      fee,
		CommissionAsset: "USDT",
		RealizedPnL:     0,     // Will be calculated for close orders
		IsMaker:         false, // Market orders are usually taker
		CreatedAt:       time.Now().UTC().UnixMilli(),
	}

	// Calculate realized PnL for close orders
	if action == "close_long" || action == "close_short" {
		// Try to get the entry price from the open position
		var positionSide string
		if action == "close_long" {
			positionSide = "LONG"
		} else {
			positionSide = "SHORT"
		}

		if openPos, err := at.store.Position().GetOpenPositionBySymbol(at.id, symbol, positionSide); err == nil && openPos != nil {
			if positionSide == "LONG" {
				fill.RealizedPnL = (price - openPos.EntryPrice) * quantity
			} else {
				fill.RealizedPnL = (openPos.EntryPrice - price) * quantity
			}
		}
	}

	if err := at.store.Order().CreateFill(fill); err != nil {
		logger.Infof("  ⚠️ Failed to record fill: %v", err)
	} else {
		logger.Infof("  📋 Fill recorded: %.4f @ %.6f, fee: %.4f", quantity, price, fee)
	}
}

// ============================================================================
// Risk Control Helpers
// ============================================================================

// isBTCETH checks if a symbol is BTC or ETH
func isBTCETH(symbol string) bool {
	symbol = strings.ToUpper(symbol)
	return strings.HasPrefix(symbol, "BTC") || strings.HasPrefix(symbol, "ETH")
}

// enforcePositionValueRatio checks and enforces position value ratio limits (CODE ENFORCED)
// Returns the adjusted position size (capped if necessary) and whether the position was capped
// positionSizeUSD: the original position size in USD
// equity: the account equity
// symbol: the trading symbol
func (at *AutoTrader) enforcePositionValueRatio(positionSizeUSD float64, equity float64, symbol string) (float64, bool) {
	if at.config.StrategyConfig == nil {
		return positionSizeUSD, false
	}

	riskControl := at.config.StrategyConfig.RiskControl
	maxPositionValueRatio := riskControl.GetMaxPositionValueRatio()

	// Calculate max allowed position value = equity × ratio
	maxPositionValue := equity * maxPositionValueRatio

	// Check if position size exceeds limit
	if positionSizeUSD > maxPositionValue {
		logger.Infof("  ⚠️ [RISK CONTROL] Position %.2f USDT exceeds limit (equity %.2f × %.1fx = %.2f USDT max for %s), capping",
			positionSizeUSD, equity, maxPositionValueRatio, maxPositionValue, symbol)
		return maxPositionValue, true
	}

	return positionSizeUSD, false
}

// enforceMinPositionSize checks minimum position size (CODE ENFORCED)
func (at *AutoTrader) enforceMinPositionSize(positionSizeUSD float64) error {
	if at.config.StrategyConfig == nil {
		return nil
	}

	minSize := at.config.StrategyConfig.RiskControl.MinPositionSize
	if minSize <= 0 {
		minSize = 12 // Default: 12 USDT
	}

	if positionSizeUSD < minSize {
		return fmt.Errorf("❌ [RISK CONTROL] Position %.2f USDT below minimum (%.2f USDT)", positionSizeUSD, minSize)
	}
	return nil
}

// enforceMaxPositions checks maximum positions count (CODE ENFORCED)
func (at *AutoTrader) enforceMaxPositions(currentPositionCount int) error {
	if at.config.StrategyConfig == nil {
		return nil
	}

	maxPositions := at.config.StrategyConfig.RiskControl.MaxPositions
	if maxPositions <= 0 {
		maxPositions = 3 // Default: 3 positions
	}

	if currentPositionCount >= maxPositions {
		return fmt.Errorf("❌ [RISK CONTROL] Already at max positions (%d/%d)", currentPositionCount, maxPositions)
	}
	return nil
}

// getSideFromAction converts order action to side (BUY/SELL)
func getSideFromAction(action string) string {
	switch action {
	case "open_long", "close_short":
		return "BUY"
	case "open_short", "close_long":
		return "SELL"
	default:
		return "BUY"
	}
}

// GetOpenOrders returns open orders (pending SL/TP) from exchange
func (at *AutoTrader) GetOpenOrders(symbol string) ([]OpenOrder, error) {
	return at.trader.GetOpenOrders(symbol)
}
