package kernel

import (
	"bunnytrade/market"
	"bunnytrade/store"
	"strings"
	"testing"
	"time"
)

// TestPromptBuilder 测试提示词构建器
func TestPromptBuilder(t *testing.T) {
	t.Run("NewPromptBuilder", func(t *testing.T) {
		builderZH := NewPromptBuilder(LangChinese)
		if builderZH == nil {
			t.Fatal("NewPromptBuilder returned nil")
		}
		if builderZH.lang != LangChinese {
			t.Error("Language not set correctly")
		}

		builderEN := NewPromptBuilder(LangEnglish)
		if builderEN.lang != LangEnglish {
			t.Error("Language not set correctly")
		}
	})

	t.Run("BuildSystemPrompt_Chinese", func(t *testing.T) {
		builder := NewPromptBuilder(LangChinese)
		systemPrompt := builder.BuildSystemPrompt()

		if systemPrompt == "" {
			t.Fatal("System prompt is empty")
		}

		// 验证包含关键内容
		mustContain := []string{
			"量化交易AI助手",
			"分析账户状态",
			"分析当前持仓",
			"分析候选币种",
			"做出决策",
			"风险优先",
			"跟踪止盈",
			"顺势交易",
			"分批操作",
			"JSON",
			"symbol",
			"action",
			"reasoning",
		}

		for _, keyword := range mustContain {
			if !strings.Contains(systemPrompt, keyword) {
				t.Errorf("System prompt should contain '%s'", keyword)
			}
		}

		// 验证包含所有有效的action类型
		actions := []string{"HOLD", "PARTIAL_CLOSE", "FULL_CLOSE", "ADD_POSITION", "OPEN_NEW", "WAIT"}
		for _, action := range actions {
			if !strings.Contains(systemPrompt, action) {
				t.Errorf("System prompt should mention action type '%s'", action)
			}
		}
	})

	t.Run("BuildSystemPrompt_English", func(t *testing.T) {
		builder := NewPromptBuilder(LangEnglish)
		systemPrompt := builder.BuildSystemPrompt()

		if systemPrompt == "" {
			t.Fatal("System prompt is empty")
		}

		// 验证包含关键内容
		mustContain := []string{
			"quantitative trading AI",
			"Analyze Account Status",
			"Analyze Current Positions",
			"Analyze Candidate Coins",
			"Make Decisions",
			"Risk First",
			"Trailing Take-Profit",
			"Trend Following",
			"Scale Operations",
			"JSON",
			"symbol",
			"action",
			"reasoning",
		}

		for _, keyword := range mustContain {
			if !strings.Contains(systemPrompt, keyword) {
				t.Errorf("System prompt should contain '%s'", keyword)
			}
		}
	})

	t.Run("BuildUserPrompt", func(t *testing.T) {
		// 创建测试上下文
		ctx := createTestContext()

		builderZH := NewPromptBuilder(LangChinese)
		userPromptZH := builderZH.BuildUserPrompt(ctx)

		if userPromptZH == "" {
			t.Fatal("User prompt is empty")
		}

		// 验证包含数据字段约定
		if !strings.Contains(userPromptZH, "数据字段约定") {
			t.Error("User prompt should contain data conventions")
		}

		// 验证包含账户信息
		if !strings.Contains(userPromptZH, "3079.40") { // Equity
			t.Error("User prompt should contain account equity")
		}

		// 验证包含持仓信息
		if !strings.Contains(userPromptZH, "PIPPINUSDT") {
			t.Error("User prompt should contain position symbol")
		}

		// 验证包含决策要求
		if !strings.Contains(userPromptZH, "现在请做出决策") {
			t.Error("User prompt should contain decision requirements")
		}

		// 英文版本
		builderEN := NewPromptBuilder(LangEnglish)
		userPromptEN := builderEN.BuildUserPrompt(ctx)

		if !strings.Contains(userPromptEN, "Key Data Conventions") {
			t.Error("English user prompt should contain data conventions")
		}

		if !strings.Contains(userPromptEN, "Make Your Decision Now") {
			t.Error("English user prompt should contain decision requirements")
		}
	})
}

// TestValidateDecisionFormat 测试决策格式验证
func TestValidateDecisionFormat(t *testing.T) {
	t.Run("ValidDecision", func(t *testing.T) {
		decisions := []Decision{
			{
				Symbol:          "BTCUSDT",
				Action:          "OPEN_NEW",
				Leverage:        3,
				PositionSizeUSD: 1000,
				StopLoss:        42000,
				TakeProfit:      48000,
				Confidence:      85,
				Reasoning:       "详细的推理过程",
			},
		}

		err := ValidateDecisionFormat(decisions)
		if err != nil {
			t.Errorf("Valid decision should not return error: %v", err)
		}
	})

	t.Run("EmptyDecisions", func(t *testing.T) {
		decisions := []Decision{}

		err := ValidateDecisionFormat(decisions)
		if err == nil {
			t.Error("Empty decisions should return error")
		}

		if !strings.Contains(err.Error(), "不能为空") {
			t.Errorf("Error message should mention '不能为空', got: %v", err)
		}
	})

	t.Run("MissingSymbol", func(t *testing.T) {
		decisions := []Decision{
			{
				Symbol:    "", // Missing
				Action:    "HOLD",
				Reasoning: "Test",
			},
		}

		err := ValidateDecisionFormat(decisions)
		if err == nil {
			t.Error("Missing symbol should return error")
		}

		if !strings.Contains(err.Error(), "symbol") {
			t.Errorf("Error should mention 'symbol', got: %v", err)
		}
	})

	t.Run("MissingAction", func(t *testing.T) {
		decisions := []Decision{
			{
				Symbol:    "BTCUSDT",
				Action:    "", // Missing
				Reasoning: "Test",
			},
		}

		err := ValidateDecisionFormat(decisions)
		if err == nil {
			t.Error("Missing action should return error")
		}
	})

	t.Run("MissingReasoning", func(t *testing.T) {
		decisions := []Decision{
			{
				Symbol:    "BTCUSDT",
				Action:    "HOLD",
				Reasoning: "", // Missing
			},
		}

		err := ValidateDecisionFormat(decisions)
		if err == nil {
			t.Error("Missing reasoning should return error")
		}
	})

	t.Run("InvalidAction", func(t *testing.T) {
		decisions := []Decision{
			{
				Symbol:    "BTCUSDT",
				Action:    "INVALID_ACTION",
				Reasoning: "Test",
			},
		}

		err := ValidateDecisionFormat(decisions)
		if err == nil {
			t.Error("Invalid action should return error")
		}

		if !strings.Contains(err.Error(), "无效的action") {
			t.Errorf("Error should mention '无效的action', got: %v", err)
		}
	})

	t.Run("OpenNewMissingLeverage", func(t *testing.T) {
		decisions := []Decision{
			{
				Symbol:          "BTCUSDT",
				Action:          "OPEN_NEW",
				Leverage:        0, // Missing
				PositionSizeUSD: 1000,
				Reasoning:       "Test",
			},
		}

		err := ValidateDecisionFormat(decisions)
		if err == nil {
			t.Error("OPEN_NEW without leverage should return error")
		}

		if !strings.Contains(err.Error(), "leverage") {
			t.Errorf("Error should mention 'leverage', got: %v", err)
		}
	})

	t.Run("OpenNewMissingPositionSize", func(t *testing.T) {
		decisions := []Decision{
			{
				Symbol:          "BTCUSDT",
				Action:          "OPEN_NEW",
				Leverage:        3,
				PositionSizeUSD: 0, // Missing
				Reasoning:       "Test",
			},
		}

		err := ValidateDecisionFormat(decisions)
		if err == nil {
			t.Error("OPEN_NEW without position_size_usd should return error")
		}

		if !strings.Contains(err.Error(), "position_size_usd") {
			t.Errorf("Error should mention 'position_size_usd', got: %v", err)
		}
	})

	t.Run("MultipleDecisions", func(t *testing.T) {
		decisions := []Decision{
			{
				Symbol:    "BTCUSDT",
				Action:    "HOLD",
				Reasoning: "Hold BTC",
			},
			{
				Symbol:          "ETHUSDT",
				Action:          "OPEN_NEW",
				Leverage:        3,
				PositionSizeUSD: 500,
				Reasoning:       "Open ETH",
			},
		}

		err := ValidateDecisionFormat(decisions)
		if err != nil {
			t.Errorf("Multiple valid decisions should not return error: %v", err)
		}
	})

	t.Run("ValidActions", func(t *testing.T) {
		validActions := []string{"HOLD", "PARTIAL_CLOSE", "FULL_CLOSE", "ADD_POSITION", "OPEN_NEW", "WAIT"}

		for _, action := range validActions {
			decisions := []Decision{
				{
					Symbol:    "BTCUSDT",
					Action:    action,
					Reasoning: "Test " + action,
				},
			}

			// OPEN_NEW需要额外字段
			if action == "OPEN_NEW" {
				decisions[0].Leverage = 3
				decisions[0].PositionSizeUSD = 1000
			}

			err := ValidateDecisionFormat(decisions)
			if err != nil {
				t.Errorf("Valid action '%s' should not return error: %v", action, err)
			}
		}
	})
}

// TestFormatDecisionExample 测试决策示例格式化
func TestFormatDecisionExample(t *testing.T) {
	t.Run("Chinese", func(t *testing.T) {
		example := FormatDecisionExample(LangChinese)

		if example == "" {
			t.Fatal("Decision example is empty")
		}

		// 应该是有效的JSON
		if !strings.HasPrefix(strings.TrimSpace(example), "[") {
			t.Error("Example should be a JSON array")
		}

		if !strings.Contains(example, "BTCUSDT") {
			t.Error("Example should contain BTCUSDT")
		}
	})

	t.Run("English", func(t *testing.T) {
		example := FormatDecisionExample(LangEnglish)

		if example == "" {
			t.Fatal("Decision example is empty")
		}

		// 验证是有效的JSON格式
		if !strings.HasPrefix(strings.TrimSpace(example), "[") {
			t.Error("Example should be a JSON array")
		}
	})
}

// BenchmarkBuildSystemPrompt 性能测试
func BenchmarkBuildSystemPrompt(b *testing.B) {
	builder := NewPromptBuilder(LangChinese)

	b.Run("Chinese", func(b *testing.B) {
		for i := 0; i < b.N; i++ {
			_ = builder.BuildSystemPrompt()
		}
	})

	builderEN := NewPromptBuilder(LangEnglish)
	b.Run("English", func(b *testing.B) {
		for i := 0; i < b.N; i++ {
			_ = builderEN.BuildSystemPrompt()
		}
	})
}

// BenchmarkBuildUserPrompt 性能测试
func BenchmarkBuildUserPrompt(b *testing.B) {
	builder := NewPromptBuilder(LangChinese)
	ctx := createTestContext()

	b.Run("Chinese", func(b *testing.B) {
		for i := 0; i < b.N; i++ {
			_ = builder.BuildUserPrompt(ctx)
		}
	})

	builderEN := NewPromptBuilder(LangEnglish)
	b.Run("English", func(b *testing.B) {
		for i := 0; i < b.N; i++ {
			_ = builderEN.BuildUserPrompt(ctx)
		}
	})
}

// createTestContext 创建测试用的交易上下文
func createTestContext() *Context {
	return &Context{
		CurrentTime:    time.Now().UTC().Format("2006-01-02 15:04:05 UTC"),
		RuntimeMinutes: 78,
		CallCount:      27,
		Account: AccountInfo{
			TotalEquity:      3079.40,
			AvailableBalance: 2353.02,
			UnrealizedPnL:    21.48,
			TotalPnL:         470.89,
			TotalPnLPct:      15.87,
			MarginUsed:       726.38,
			MarginUsedPct:    23.6,
			PositionCount:    1,
		},
		Positions: []PositionInfo{
			{
				Symbol:           "PIPPINUSDT",
				Side:             "long",
				EntryPrice:       0.4888,
				MarkPrice:        0.4937,
				Quantity:         4414.0,
				Leverage:         3,
				UnrealizedPnL:    21.48,
				UnrealizedPnLPct: 2.96,
				PeakPnLPct:       2.99,
				LiquidationPrice: 0.0000,
				MarginUsed:       726.0,
				UpdateTime:       time.Now().UnixMilli(),
			},
		},
		RecentOrders: []RecentOrder{
			{
				Symbol:       "PIPPINUSDT",
				Side:         "long",
				EntryPrice:   0.4756,
				ExitPrice:    0.4862,
				RealizedPnL:  46.10,
				PnLPct:       6.71,
				EntryTime:    "12-24 04:36 UTC",
				ExitTime:     "12-24 05:35 UTC",
				HoldDuration: "58m",
			},
		},
		CandidateCoins: []CandidateCoin{
			{
				Symbol:  "BTCUSDT",
				Sources: []string{"ai500"},
			},
			{
				Symbol:  "ETHUSDT",
				Sources: []string{"oi_top"},
			},
		},
		Timeframes: []string{"5M", "15M", "1H", "4H"},
	}
}

func TestStrategyEngine_BTCBenchmarkToggle(t *testing.T) {
	btcData := &market.Data{
		Symbol:        "BTCUSDT",
		CurrentPrice:  90000.0,
		PriceChange1h: 0.5,
		PriceChange4h: 1.2,
		CurrentMACD:   100.5,
		CurrentRSI7:   65.0,
	}
	solData := &market.Data{
		Symbol:        "SOLUSDT",
		CurrentPrice:  180.0,
		PriceChange1h: 1.0,
		PriceChange4h: 2.0,
	}

	ctx := &Context{
		CurrentTime:    "2026-10-11 12:00:00",
		CallCount:      1,
		RuntimeMinutes: 10,
		Account: AccountInfo{
			TotalEquity:      1000,
			AvailableBalance: 800,
		},
		CandidateCoins: []CandidateCoin{
			{Symbol: "SOLUSDT", Sources: []string{"ai500"}},
		},
		MarketDataMap: map[string]*market.Data{
			"BTCUSDT": btcData,
			"SOLUSDT": solData,
		},
	}

	// 1. Default (nil): benchmark enabled, candidate coins count decoupled
	configDefault := store.GetDefaultStrategyConfig("en")
	engineDefault := NewStrategyEngine(&configDefault)
	promptDefault := engineDefault.BuildUserPrompt(ctx)

	if !strings.Contains(promptDefault, "Market Context:\n  - BTC Benchmark: 90000.00") {
		t.Errorf("Expected BTC benchmark in default prompt, got:\n%s", promptDefault)
	}
	if !strings.Contains(promptDefault, "## Candidate Coins (1 coins)") {
		t.Errorf("Expected exactly 1 candidate coin (SOLUSDT), got:\n%s", promptDefault)
	}

	// 2. Explicitly disabled: EnableBTCBenchmark = false
	bFalse := false
	configDisabled := configDefault
	configDisabled.Indicators.EnableBTCBenchmark = &bFalse
	engineDisabled := NewStrategyEngine(&configDisabled)
	promptDisabled := engineDisabled.BuildUserPrompt(ctx)

	if strings.Contains(promptDisabled, "Market Context:") || strings.Contains(promptDisabled, "BTC Benchmark:") {
		t.Errorf("Expected NO Market Context when BTC benchmark disabled and no macro ETF, got:\n%s", promptDisabled)
	}
	if !strings.Contains(promptDisabled, "## Candidate Coins (1 coins)") {
		t.Errorf("Expected exactly 1 candidate coin (SOLUSDT), got:\n%s", promptDisabled)
	}

	// 3. Explicitly enabled: EnableBTCBenchmark = true
	bTrue := true
	configEnabled := configDefault
	configEnabled.Indicators.EnableBTCBenchmark = &bTrue
	engineEnabled := NewStrategyEngine(&configEnabled)
	promptEnabled := engineEnabled.BuildUserPrompt(ctx)

	if !strings.Contains(promptEnabled, "Market Context:\n  - BTC Benchmark: 90000.00") {
		t.Errorf("Expected BTC benchmark when enabled, got:\n%s", promptEnabled)
	}

	// 4. Prefers 4h MACD/RSI when 4h TimeframeData is available
	btcData.TimeframeData = map[string]*market.TimeframeSeriesData{
		"4h": {
			Timeframe:  "4h",
			MACDValues: []float64{100.0, 222.5},
			RSI7Values: []float64{50.0, 58.25},
		},
	}
	prompt4h := engineEnabled.BuildUserPrompt(ctx)
	if !strings.Contains(prompt4h, "MACD (4h): 222.5000 | RSI (4h): 58.25") {
		t.Errorf("Expected 4h MACD/RSI in BTC benchmark, got:\n%s", prompt4h)
	}
}

func TestStrategyEngine_RecentClosedPositionsAndCooldown(t *testing.T) {
	nowMs := time.Now().UTC().UnixMilli()

	ctx := &Context{
		CurrentTime:    "2026-10-11 12:00:00 UTC",
		Account:        AccountInfo{TotalEquity: 1000},
		CandidateCoins: []CandidateCoin{},
		MarketDataMap:  map[string]*market.Data{},
		RecentClosedPositions: []ClosedPositionInfo{
			{
				Symbol:      "BTCUSDT",
				Side:        "long",
				EntryPrice:  67200.0,
				ExitPrice:   65500.0,
				PnL:         -42.0,
				PnLPct:      -2.53,
				Reason:      "stop_loss",
				EntryTimeMs: nowMs - 51*60*1000, // 51m ago
				ExitTimeMs:  nowMs - 6*60*1000,  // 6m ago
			},
			{
				Symbol:      "ETHUSDT",
				Side:        "short",
				EntryPrice:  3450.0,
				ExitPrice:   3320.0,
				PnL:         65.0,
				PnLPct:      3.77,
				Reason:      "take_profit",
				EntryTimeMs: nowMs - 3*60*60*1000, // 3h ago
				ExitTimeMs:  nowMs - 50*60*1000,   // 50m ago
			},
		},
	}

	// 1. With cooldown enabled (15 minutes)
	configDefault := store.GetDefaultStrategyConfig("en")
	configDefault.RiskControl.EnableReentryCooldown = true
	configDefault.RiskControl.ReentryCooldownMinutes = 15

	engine := NewStrategyEngine(&configDefault)
	prompt := engine.BuildUserPrompt(ctx)

	// Verify header
	if !strings.Contains(prompt, "## Recent Closed Positions (Last 2)") {
		t.Errorf("Expected '## Recent Closed Positions (Last 2)', got:\n%s", prompt)
	}

	// Verify BTC has cooldown warning (closed 6m ago, < 15m)
	if !strings.Contains(prompt, "[🚨 COOLDOWN:") || !strings.Contains(prompt, "remaining - DO NOT TRADE]") {
		t.Errorf("Expected cooldown tag for BTC, got:\n%s", prompt)
	}

	// Verify ETH does NOT have cooldown warning (closed 50m ago, > 15m)
	lines := strings.Split(prompt, "\n")
	for _, l := range lines {
		if strings.Contains(l, "ETHUSDT") && strings.Contains(l, "COOLDOWN") {
			t.Errorf("ETH should NOT have cooldown tag, got line: %s", l)
		}
	}

	// 2. With cooldown disabled
	configDisabled := configDefault
	configDisabled.RiskControl.EnableReentryCooldown = false
	engineDisabled := NewStrategyEngine(&configDisabled)
	promptDisabled := engineDisabled.BuildUserPrompt(ctx)

	// Still displays recent closed positions
	if !strings.Contains(promptDisabled, "## Recent Closed Positions (Last 2)") {
		t.Errorf("Expected recent closed positions even when cooldown disabled, got:\n%s", promptDisabled)
	}
	// But NO cooldown tag anywhere
	if strings.Contains(promptDisabled, "COOLDOWN") {
		t.Errorf("Expected NO cooldown tag when cooldown is disabled, got:\n%s", promptDisabled)
	}
}

func TestStrategyEngine_PromptLayout_Option1(t *testing.T) {
	nowMs := time.Now().UTC().UnixMilli()

	ctx := &Context{
		CurrentTime: "2026-10-11 17:14:32 UTC",
		Account: AccountInfo{
			TotalEquity:      100.0,
			AvailableBalance: 70.0,
			PositionCount:    1,
		},
		Positions: []PositionInfo{
			{
				Symbol:           "UNIUSDT",
				Side:             "long",
				EntryPrice:       7.837,
				MarkPrice:        7.848,
				Quantity:         18,
				UnrealizedPnL:    0.20,
				UnrealizedPnLPct: 0.71,
				Leverage:         5,
				MarginUsed:       28,
				Thesis:           "4h收复EMA20",
				StatusNote:       "15m缩量整理",
			},
		},
		RecentClosedPositions: []ClosedPositionInfo{
			{
				Symbol:     "DOGEUSDT",
				Side:       "long",
				EntryPrice: 0.0863,
				ExitPrice:  0.0868,
				PnL:        0.98,
				PnLPct:     0.61,
				ExitTimeMs: nowMs - 55*60*1000,
			},
		},
		CandidateCoins: []CandidateCoin{
			{
				Symbol:  "STRKUSDT",
				Sources: []string{"static"},
			},
		},
		MarketDataMap: map[string]*market.Data{
			"UNIUSDT": {
				CurrentPrice: 7.848,
			},
			"STRKUSDT": {
				CurrentPrice: 0.1213,
			},
		},
	}

	config := store.GetDefaultStrategyConfig("en")
	engine := NewStrategyEngine(&config)
	prompt := engine.BuildUserPrompt(ctx)

	// 1. Verify all expected section headers are present
	idxCurrent := strings.Index(prompt, "## Current Positions")
	idxClosed := strings.Index(prompt, "## Recent Closed Positions (Last 1)")
	idxActiveMarket := strings.Index(prompt, "## Active Positions Market Data")
	idxCandidate := strings.Index(prompt, "## Candidate Coins (1 coins)")

	if idxCurrent == -1 {
		t.Fatalf("Missing '## Current Positions' in prompt:\n%s", prompt)
	}
	if idxClosed == -1 {
		t.Fatalf("Missing '## Recent Closed Positions' in prompt:\n%s", prompt)
	}
	if idxActiveMarket == -1 {
		t.Fatalf("Missing '## Active Positions Market Data' in prompt:\n%s", prompt)
	}
	if idxCandidate == -1 {
		t.Fatalf("Missing '## Candidate Coins' in prompt:\n%s", prompt)
	}

	// 2. Strict layout order:
	// Account/Current Positions -> Recent Closed Positions -> Active Positions Market Data -> Candidate Coins
	if !(idxCurrent < idxClosed && idxClosed < idxActiveMarket && idxActiveMarket < idxCandidate) {
		t.Fatalf("Invalid layout sequence: Current(%d) < Closed(%d) < ActiveMarket(%d) < Candidate(%d)",
			idxCurrent, idxClosed, idxActiveMarket, idxCandidate)
	}

	// 3. Verify Active Market Data section contains the position header
	if !strings.Contains(prompt, "### 1. UNIUSDT (LONG Position)") {
		t.Errorf("Expected '### 1. UNIUSDT (LONG Position)', got:\n%s", prompt)
	}

	// 4. Verify candidate coins contains STRKUSDT
	if !strings.Contains(prompt, "### 1. STRKUSDT (Manual selection)") {
		t.Errorf("Expected '### 1. STRKUSDT (Manual selection)', got:\n%s", prompt)
	}
}

func TestStrategyEngine_DailyContextAlwaysOnPrompt(t *testing.T) {
	config := store.GetDefaultStrategyConfig("en")
	config.Indicators.EnableOI = false
	config.Indicators.EnableFundingRate = false
	config.Indicators.EnableOrderFlow = false
	config.Indicators.EnableLiqMap = false

	engine := NewStrategyEngine(&config)
	sysPrompt := engine.BuildSystemPrompt(1000, "en")
	if !strings.Contains(sysPrompt, "1D Context per coin (30d closed range, live price position %, closed EMA20/EMA50 & slope; intentionally omits 1D ATR)") {
		t.Errorf("Expected 1D Context in <Available_Market_Indicators>, got:\n%s", sysPrompt)
	}
	if !strings.Contains(sysPrompt, "**1D Context**:") {
		t.Errorf("Expected 1D Context in <Key_Data_Conventions>, got:\n%s", sysPrompt)
	}

	ctx := &Context{
		CurrentTime:    "2026-11-24 00:00:00 UTC",
		Account:        AccountInfo{TotalEquity: 1000, AvailableBalance: 1000},
		CandidateCoins: []CandidateCoin{{Symbol: "BTCUSDT", Sources: []string{"static"}}},
		MarketDataMap: map[string]*market.Data{
			"BTCUSDT": {
				Symbol:       "BTCUSDT",
				CurrentPrice: 60000,
				DailyContext: &market.DailyContextData{
					RangeDays:     30,
					RangeLow:      54200,
					RangeHigh:     71800,
					HasEMA20:      true,
					EMA20:         64800,
					HasEMA20Slope: true,
					EMA20SlopePct: -1.2,
					HasEMA50:      true,
					EMA50:         67200,
					HasEMA50Slope: true,
					EMA50SlopePct: -0.6,
				},
			},
		},
	}

	userPrompt := engine.BuildUserPrompt(ctx)
	if !strings.Contains(userPrompt, "Additional data for BTCUSDT:") {
		t.Fatalf("Expected Additional data header even when optional modules are off, got:\n%s", userPrompt)
	}
	if !strings.Contains(userPrompt, "1D Context: Range(30d) [54200.00 ~ 71800.00] (pos 33%) | EMA20 64800.00 (-7.4%, slope↓) | EMA50 67200.00 (-10.7%, slope↓)") {
		t.Errorf("Unexpected 1D Context rendering in user prompt:\n%s", userPrompt)
	}
}

func TestStrategyEngine_TraditionalRiskPrompt(t *testing.T) {
	config := store.GetDefaultStrategyConfig("en")
	ctx := &Context{
		CurrentTime:    "2026-12-14 15:00:00 UTC",
		Account:        AccountInfo{TotalEquity: 1000, AvailableBalance: 1000},
		CandidateCoins: []CandidateCoin{},
		MarketDataMap: map[string]*market.Data{
			"BTCUSDT": {
				Symbol:        "BTCUSDT",
				CurrentPrice:  90000,
				PriceChange1h: 0.4,
				PriceChange4h: 1.1,
			},
		},
		TraditionalRisk: &market.TraditionalRiskContext{
			QQQ: &market.TraditionalRiskQuote{
				Price:    640.57,
				Change1d: 1.26,
				Has1h:    true,
				Change1h: -0.30,
				Session:  "US Regular",
				IsActive: true,
			},
			DXY: &market.TraditionalRiskQuote{
				Price:    105.49,
				Change1d: -0.25,
				IsActive: true,
			},
		},
	}

	// Enabled (default): renders inside Market Context
	engine := NewStrategyEngine(&config)
	prompt := engine.BuildUserPrompt(ctx)
	if !strings.Contains(prompt, "  - Macro Risk: QQQ 640.57 (1d: +1.26%, 1h: -0.30%) [US Regular] | DXY 105.49 (1d: -0.25%)") {
		t.Errorf("Expected Macro Risk inside Market Context, got:\n%s", prompt)
	}

	// Disabled benchmark toggle: hides Macro Risk too
	bFalse := false
	configDisabled := config
	configDisabled.Indicators.EnableBTCBenchmark = &bFalse
	engineDisabled := NewStrategyEngine(&configDisabled)
	if got := engineDisabled.BuildUserPrompt(ctx); strings.Contains(got, "Macro Risk:") {
		t.Errorf("Expected Macro Risk to follow BTC benchmark toggle, got:\n%s", got)
	}
}

func TestBuildMarketSnapshot_IndicatorGating(t *testing.T) {
	now := time.Now().UTC().UnixMilli()
	tfData := &market.TimeframeSeriesData{
		Timeframe: "4h",
		Klines: []market.KlineBar{
			{Time: now - 3*4*3600*1000, Open: 89000, High: 89500, Low: 88800, Close: 89200, Volume: 100},
			{Time: now - 2*4*3600*1000, Open: 89200, High: 89800, Low: 89100, Close: 89600, Volume: 110},
			{Time: now - 4*3600*1000, Open: 89600, High: 90200, Low: 89500, Close: 90000, Volume: 120},
		},
		EMA20Values: []float64{89100, 89300, 89500},
		MACDValues:  []float64{100.0, 222.5},
		RSI7Values:  []float64{50.0, 58.25},
		RSI14Values: []float64{48.0, 54.5},
		ATR14:       450.0,
		BOLLUpper:   []float64{91000},
		BOLLMiddle:  []float64{89500},
		BOLLLower:   []float64{88000},
	}

	btc := &market.Data{
		Symbol:        "BTCUSDT",
		CurrentPrice:  90000,
		PriceChange1h: 0.4,
		PriceChange4h: 1.1,
		CurrentEMA20:  89500,
		CurrentMACD:   222.5,
		CurrentRSI7:   58.25,
		TimeframeData: map[string]*market.TimeframeSeriesData{"4h": tfData},
	}

	ctx := &Context{
		CurrentTime:    "2026-12-14 00:00:00 UTC",
		CandidateCoins: []CandidateCoin{{Symbol: "BTCUSDT"}},
		MarketDataMap:  map[string]*market.Data{"BTCUSDT": btc},
		TraditionalRisk: &market.TraditionalRiskContext{
			QQQ: &market.TraditionalRiskQuote{Price: 640.57, Change1d: 1.26, IsActive: true},
		},
	}

	// 1. Default slim mode: MACD, RSI, BOLL off; EMA20, ATR14, Range kept
	cfgOff := store.GetDefaultStrategyConfig("zh")
	cfgOff.Indicators.Klines.KlineStyle = "quant"
	cfgOff.Indicators.Klines.SelectedTimeframes = []string{"4h"}
	cfgOff.Indicators.Klines.PrimaryTimeframe = "4h"
	cfgOff.Indicators.EnableEMA = true
	cfgOff.Indicators.EnableATR = true
	cfgOff.Indicators.EnableMACD = false
	cfgOff.Indicators.EnableRSI = false
	cfgOff.Indicators.EnableBOLL = false

	outOff := NewStrategyEngine(&cfgOff).BuildMarketSnapshot(ctx)
	for _, forbidden := range []string{"MACD", "RSI", "BOLL", "current_macd", "current_rsi7"} {
		if strings.Contains(outOff, forbidden) {
			t.Errorf("Expected no %q when MACD/RSI/BOLL disabled, got:\n%s", forbidden, outOff)
		}
	}
	for _, required := range []string{"BTC Benchmark: 90000.00", "current_ema20", "ATR14:", "Range (3 bars):"} {
		if !strings.Contains(outOff, required) {
			t.Errorf("Expected %q in slim snapshot, got:\n%s", required, outOff)
		}
	}

	// 2. Opt-in mode: MACD, RSI, BOLL enabled
	cfgOn := cfgOff
	cfgOn.Indicators.EnableMACD = true
	cfgOn.Indicators.EnableRSI = true
	cfgOn.Indicators.EnableBOLL = true

	outOn := NewStrategyEngine(&cfgOn).BuildMarketSnapshot(ctx)
	for _, required := range []string{"MACD (4h): 222.5000", "RSI (4h): 58.25", "MACD (last 2):", "RSI7 (last 2):", "RSI14 (last 2):", "BOLL (current):"} {
		if !strings.Contains(outOn, required) {
			t.Errorf("Expected %q when MACD/RSI/BOLL enabled, got:\n%s", required, outOn)
		}
	}

	// 3. --no-btc in snapshot mode hides BTC Benchmark but keeps Macro Risk
	bFalse := false
	cfgNoBTC := cfgOff
	cfgNoBTC.Indicators.EnableBTCBenchmark = &bFalse
	outNoBTC := NewStrategyEngine(&cfgNoBTC).BuildMarketSnapshot(ctx)
	if strings.Contains(outNoBTC, "BTC Benchmark:") {
		t.Errorf("Expected BTC Benchmark hidden when EnableBTCBenchmark=false, got:\n%s", outNoBTC)
	}
	if !strings.Contains(outNoBTC, "Macro Risk: QQQ 640.57") {
		t.Errorf("Expected Macro Risk preserved in snapshot mode when BTC Benchmark disabled, got:\n%s", outNoBTC)
	}
}

