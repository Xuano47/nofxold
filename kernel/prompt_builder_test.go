package kernel

import (
	"bunnytrade/market"
	"bunnytrade/store"
	"strings"
	"testing"
	"time"
)

func TestStrategyEngine_BTCBenchmarkToggle(t *testing.T) {
	btcData := &market.Data{
		Symbol:         "BTCUSDT",
		CurrentPrice:   90000.0,
		PriceChange1h:  0.5,
		PriceChange4h:  1.2,
		PriceChange24h: 2.4,
		CurrentMACD:    100.5,
		CurrentRSI7:    65.0,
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

	// 4. Uses 4h EMA20 for the BTC benchmark when 4h data is available, without MACD/RSI
	btcData.TimeframeData = map[string]*market.TimeframeSeriesData{
		"4h": {
			Timeframe:   "4h",
			MACDValues:  []float64{100.0, 222.5},
			RSI7Values:  []float64{50.0, 58.25},
			EMA20Values: []float64{88000, 88100, 88200, 88500},
		},
	}
	prompt4h := engineEnabled.BuildUserPrompt(ctx)
	for _, want := range []string{
		"BTC Benchmark: 90000.00 (24h: +2.40%, 1h: +0.50%, 4h: +1.20%)",
		"EMA20 (4h): 88500.00 (+1.69%, slope↑)",
	} {
		if !strings.Contains(prompt4h, want) {
			t.Errorf("Expected %q in BTC benchmark, got:\n%s", want, prompt4h)
		}
	}
	for _, forbidden := range []string{"MACD (4h)", "RSI (4h)"} {
		if strings.Contains(prompt4h, forbidden) {
			t.Errorf("BTC benchmark must not contain lagging %q, got:\n%s", forbidden, prompt4h)
		}
	}
}

func TestBuildSchemaFeatures_CoversOptionalBlocksWithoutBTC(t *testing.T) {
	ctx := &Context{
		CandidateCoins: []CandidateCoin{{Symbol: "ETHUSDT"}},
		MarketDataMap: map[string]*market.Data{
			"ETHUSDT": {
				Symbol: "ETHUSDT",
				OptionsContext: &market.OptionsContextData{
					Currency: "ETH",
					AsOfUTC:  "2026-12-22 00:00",
					FrontExpiry: &market.OptionsExpirySummary{
						ExpiryLabel:  "26DEC26",
						DaysToExpiry: 4,
						TotalOI:      1_000_000,
						MaxPain:      3000,
					},
				},
				CrossExchangeFunding: &market.CrossExchangeFundingData{
					Quarterly: &market.QuarterlyBasisPoint{
						Contract:      "ETHUSDT_270326",
						DaysToExpiry:  90,
						BasisPct:      0.5,
						AnnualizedPct: 2.0,
					},
				},
			},
		},
	}

	features := BuildSchemaFeatures(ctx)
	if !features.Options || !features.QuarterlyBasis {
		t.Fatalf("expected Options/QuarterlyBasis features, got %+v", features)
	}
	if features.MacroCalendar {
		t.Fatalf("expected MacroCalendar disabled without macro module, got %+v", features)
	}

	for _, tc := range []struct {
		lang string
		want []string
	}{
		{"zh", []string{"期权数据 (Options", "Quarterly Basis"}},
		{"en", []string{"**Options (Deribit)", "Quarterly Basis"}},
	} {
		cfg := store.GetDefaultStrategyConfig(tc.lang)
		cfg.Language = tc.lang
		prompt := NewStrategyEngine(&cfg).BuildSystemPrompt(1000, "balanced", features)
		for _, kw := range tc.want {
			if !strings.Contains(prompt, kw) {
				t.Errorf("%s prompt missing %q in <Key_Data_Conventions>:\n%s", tc.lang, kw, prompt)
			}
		}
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

	engine := NewStrategyEngine(&config)
	sysPrompt := engine.BuildSystemPrompt(1000, "en")
	if !strings.Contains(sysPrompt, "**1D Context**:") {
		t.Errorf("Expected 1D Context in <Key_Data_Conventions>, got:\n%s", sysPrompt)
	}
	if strings.Contains(sysPrompt, "<Available_Market_Indicators>") {
		t.Errorf("Expected <Available_Market_Indicators> to be removed, got:\n%s", sysPrompt)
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
	cfgOff.Indicators.Klines.KlineStyle = "compact"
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
	for _, required := range []string{"MACD (last 2):", "RSI7 (last 2):", "RSI14 (last 2):", "BOLL (last closed):"} {
		if !strings.Contains(outOn, required) {
			t.Errorf("Expected %q when MACD/RSI/BOLL enabled, got:\n%s", required, outOn)
		}
	}
	for _, forbidden := range []string{"MACD (4h)", "RSI (4h)"} {
		if strings.Contains(outOn, forbidden) {
			t.Errorf("BTC benchmark must not contain lagging %q, got:\n%s", forbidden, outOn)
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

func TestStrategyEngine_ShortTermOrderFlowPrompt(t *testing.T) {
	cfg := store.GetDefaultStrategyConfig("zh")
	cfg.Indicators.EnableOrderFlow = true
	cfg.Indicators.OrderFlowMode = "15m_5m"
	cfg.Indicators.Klines.SelectedTimeframes = []string{"5m", "15m"}
	cfg.Indicators.Klines.PrimaryTimeframe = "5m"

	engine := NewStrategyEngine(&cfg)
	sysPrompt := engine.BuildSystemPrompt(1000, "balanced")
	if !strings.Contains(sysPrompt, "订单流 (Order Flow, 15m/5m 短线)") {
		t.Errorf("Expected 15m/5m short-term order flow convention in system prompt, got:\n%s", sysPrompt)
	}

	of := &market.OrderFlowData{
		HasClosed15m:         true,
		Latest15mDeltaUSDT:   450_000,
		Latest15mDeltaRatio:  22.5,
		HasForming15m:        true,
		Forming15mDeltaUSDT:  120_000,
		Forming15mElapsedPct: 60,
		HasClosed5m:          true,
		Trend5mDeltaUSDT:     []float64{-50_000, 180_000, 320_000},
		HasForming5m:         true,
		Forming5mDeltaUSDT:   40_000,
		Forming5mElapsedPct:  35,
		Has1hCVD:             true,
		Delta1hCVDUSDT:       1_100_000,
		Delta1hCVDRatio:      14.2,
		Has4hShortDelta:      true,
		Delta4hShortUSDT:     2_800_000,
		Delta4hShortRatio:    9.6,
	}
	ctx := &Context{
		CurrentTime:    "2026-12-30 10:00:00 UTC",
		CandidateCoins: []CandidateCoin{{Symbol: "ETHUSDT"}},
		MarketDataMap: map[string]*market.Data{
			"ETHUSDT": {
				Symbol:       "ETHUSDT",
				CurrentPrice: 1600,
				OrderFlow:    of,
			},
		},
	}
	userPrompt := engine.BuildUserPrompt(ctx)
	for _, want := range []string{
		"Order Flow (15m/5m short-term, taker buy - taker sell, USDT net volume):",
		"15m_closed_delta: +450.0K USDT (ratio +22.5%)",
		"5m_closed_delta_3bar: [-50.0K, +180.0K, +320.0K]",
		"multi_tf_cvd_closed: 1h +1.10M (+14.2%) | 4h +2.80M (+9.6%)",
	} {
		if !strings.Contains(userPrompt, want) {
			t.Errorf("User prompt missing %q, got:\n%s", want, userPrompt)
		}
	}
}
