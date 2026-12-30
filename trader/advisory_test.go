package trader

import (
	"errors"
	"strings"
	"testing"
	"time"

	"bunnytrade/kernel"
	"bunnytrade/store"
	"bunnytrade/trader/types"
)

type spyAdvisoryExchangeTrader struct {
	types.Trader
	marketPrice float64
	positions   []map[string]interface{}
	mutated     bool
}

func (s *spyAdvisoryExchangeTrader) GetMarketPrice(_ string) (float64, error) {
	return s.marketPrice, nil
}

func (s *spyAdvisoryExchangeTrader) GetPositions() ([]map[string]interface{}, error) {
	return s.positions, nil
}

func (s *spyAdvisoryExchangeTrader) OpenLong(_ string, _ float64, _ int) (map[string]interface{}, error) {
	s.mutated = true
	return nil, errors.New("OpenLong must never be called in advisory mode")
}

func (s *spyAdvisoryExchangeTrader) OpenShort(_ string, _ float64, _ int) (map[string]interface{}, error) {
	s.mutated = true
	return nil, errors.New("OpenShort must never be called in advisory mode")
}

func (s *spyAdvisoryExchangeTrader) CloseLong(_ string, _ float64) (map[string]interface{}, error) {
	s.mutated = true
	return nil, errors.New("CloseLong must never be called in advisory mode")
}

func (s *spyAdvisoryExchangeTrader) CloseShort(_ string, _ float64) (map[string]interface{}, error) {
	s.mutated = true
	return nil, errors.New("CloseShort must never be called in advisory mode")
}

func (s *spyAdvisoryExchangeTrader) SetStopLoss(_, _ string, _, _ float64) error {
	s.mutated = true
	return errors.New("SetStopLoss must never be called in advisory mode")
}

func TestVirtualReadOnlyTrader_DefaultsAndWriteGuards(t *testing.T) {
	vt := NewVirtualReadOnlyTrader(0)
	bal, err := vt.GetBalance()
	if err != nil {
		t.Fatalf("GetBalance failed: %v", err)
	}
	if eq, _ := bal["totalEquity"].(float64); eq != DefaultAdvisoryVirtualBalance {
		t.Fatalf("expected default virtual balance %.2f, got %.2f", DefaultAdvisoryVirtualBalance, eq)
	}

	positions, err := vt.GetPositions()
	if err != nil || len(positions) != 0 {
		t.Fatalf("expected empty positions, got len=%d err=%v", len(positions), err)
	}

	orders, err := vt.GetOpenOrders("ETHUSDT")
	if err != nil || len(orders) != 0 {
		t.Fatalf("expected empty open orders, got len=%d err=%v", len(orders), err)
	}

	closed, err := vt.GetClosedPnL(time.Now(), 10)
	if err != nil || len(closed) != 0 {
		t.Fatalf("expected empty closed PnL, got len=%d err=%v", len(closed), err)
	}

	if _, err := vt.OpenLong("ETHUSDT", 1, 5); !errors.Is(err, errAdvisoryReadOnly) {
		t.Errorf("OpenLong expected errAdvisoryReadOnly, got %v", err)
	}
	if _, err := vt.OpenShort("ETHUSDT", 1, 5); !errors.Is(err, errAdvisoryReadOnly) {
		t.Errorf("OpenShort expected errAdvisoryReadOnly, got %v", err)
	}
	if _, err := vt.CloseLong("ETHUSDT", 0); !errors.Is(err, errAdvisoryReadOnly) {
		t.Errorf("CloseLong expected errAdvisoryReadOnly, got %v", err)
	}
	if _, err := vt.CloseShort("ETHUSDT", 0); !errors.Is(err, errAdvisoryReadOnly) {
		t.Errorf("CloseShort expected errAdvisoryReadOnly, got %v", err)
	}
	if err := vt.SetStopLoss("ETHUSDT", "LONG", 1, 1500); !errors.Is(err, errAdvisoryReadOnly) {
		t.Errorf("SetStopLoss expected errAdvisoryReadOnly, got %v", err)
	}
	if err := vt.CancelAllOrders("ETHUSDT"); !errors.Is(err, errAdvisoryReadOnly) {
		t.Errorf("CancelAllOrders expected errAdvisoryReadOnly, got %v", err)
	}
}

func TestAdvisoryMode_BlocksExecutionAndCompetition(t *testing.T) {
	spy := &spyAdvisoryExchangeTrader{
		marketPrice: 2000.0,
		positions: []map[string]interface{}{
			{"symbol": "ETHUSDT", "side": "long", "positionAmt": 1.0},
		},
	}

	at := &AutoTrader{
		id:                "adv-1",
		name:              "Watch AI",
		exchange:          "virtual",
		isAdvisory:        true,
		showInCompetition: true, // even if misconfigured, GetShowInCompetition must return false
		trader:            spy,
		positionMemory:    make(map[string]*positionMemoryEntry),
	}

	if at.GetShowInCompetition() {
		t.Fatal("advisory trader must never be shown in competition")
	}
	at.SetShowInCompetition(true)
	if at.GetShowInCompetition() {
		t.Fatal("SetShowInCompetition(true) must be ignored for advisory trader")
	}

	actions := []kernel.Decision{
		{Symbol: "BTCUSDT", Action: "open_long", PositionSizeUSD: 400, Leverage: 5, StopLoss: 1900, TakeProfit: 2200},
		{Symbol: "BTCUSDT", Action: "open_short", PositionSizeUSD: 200, Leverage: 5, StopLoss: 2100, TakeProfit: 1800},
		{Symbol: "ETHUSDT", Action: "add_long", PositionSizeUSD: 100, Leverage: 5},
		{Symbol: "ETHUSDT", Action: "reduce_long", PositionSizeUSD: 100},
		{Symbol: "ETHUSDT", Action: "update_stop_loss", StopLoss: 1950, StatusNote: "trail to structure"},
		{Symbol: "ETHUSDT", Action: "close"},
		{Symbol: "ETHUSDT", Action: "close_long"},
		{Symbol: "ETHUSDT", Action: "hold", StatusNote: "holding trend"},
		{Symbol: "ETHUSDT", Action: "wait"},
	}

	for _, d := range actions {
		rec := &store.DecisionAction{Symbol: d.Symbol, Action: d.Action}
		if err := at.executeDecisionWithRecord(&d, rec); err != nil {
			t.Fatalf("advisory executeDecisionWithRecord(%s) returned error: %v", d.Action, err)
		}
		if spy.mutated {
			t.Fatalf("exchange trader was mutated during advisory action %s", d.Action)
		}
	}

	// Verify generic "close" resolved against real open position and reference price/qty populated
	openDecision := kernel.Decision{Symbol: "FAKE_TEST_SYMBOL_NO_NET", Action: "open_long", PositionSizeUSD: 500, Leverage: 5}
	openRec := &store.DecisionAction{Symbol: openDecision.Symbol, Action: openDecision.Action}
	if err := at.executeDecisionWithRecord(&openDecision, openRec); err != nil {
		t.Fatalf("advisory open_long failed: %v", err)
	}
	if openRec.Price != 2000.0 {
		t.Errorf("expected fallback ref price 2000.0, got %.2f", openRec.Price)
	}
	if openRec.Quantity != 0.25 {
		t.Errorf("expected ref quantity 0.25, got %.4f", openRec.Quantity)
	}
}

func TestTelegramNotification_SilenceAndOptionalDedup(t *testing.T) {
	var sent []string
	at := &AutoTrader{
		id:         "adv-tg",
		name:       "ETH参谋",
		isAdvisory: true,
		config: AutoTraderConfig{
			IsAdvisory:     true,
			NotifyTelegram: true,
			NotifyDedup1h:  true,
		},
		telegramSendHook: func(htmlText string) error {
			sent = append(sent, htmlText)
			return nil
		},
	}

	base := time.Date(2026, 12, 28, 12, 0, 0, 0, time.UTC)

	// 1. wait and hold must NEVER trigger Telegram notifications
	at.notifyDecisionActionOnTelegram(store.DecisionAction{Symbol: "ETHUSDT", Action: "wait", Success: true}, 1, base)
	at.notifyDecisionActionOnTelegram(store.DecisionAction{Symbol: "ETHUSDT", Action: "hold", Success: true}, 1, base)
	if len(sent) != 0 {
		t.Fatalf("expected wait/hold to be silent, got %d messages", len(sent))
	}

	// 2. First open_long triggers push; repeat within 1h is skipped when NotifyDedup1h=true
	openAct := store.DecisionAction{
		Symbol:     "ETHUSDT",
		Action:     "open_long",
		Price:      1600,
		StopLoss:   1560,
		TakeProfit: 1700,
		Leverage:   5,
		Confidence: 80,
		Reasoning:  "1h 回踩 EMA20 企稳 <突破确认>",
		Success:    true,
	}
	at.notifyDecisionActionOnTelegram(openAct, 2, base)
	if len(sent) != 1 {
		t.Fatalf("expected 1 message on initial open_long, got %d", len(sent))
	}
	at.notifyDecisionActionOnTelegram(openAct, 3, base.Add(30*time.Minute))
	if len(sent) != 1 {
		t.Fatalf("expected repeat open_long within 30m to be skipped, got %d", len(sent))
	}

	// Different direction on same symbol within 1h is NOT skipped
	shortAct := openAct
	shortAct.Action = "open_short"
	at.notifyDecisionActionOnTelegram(shortAct, 4, base.Add(35*time.Minute))
	if len(sent) != 2 {
		t.Fatalf("expected opposite direction open_short to push immediately, got %d", len(sent))
	}

	// Same direction after 61m pushes again
	at.notifyDecisionActionOnTelegram(openAct, 5, base.Add(61*time.Minute))
	if len(sent) != 3 {
		t.Fatalf("expected open_long after 61m to push again, got %d", len(sent))
	}

	// 2b. SL/TP adjustments (update_stop_loss) must NEVER be blocked by 1h cooldown,
	// even if repeated 15 minutes later at the exact same price while user hasn't edited orders yet.
	trailSLAct := store.DecisionAction{
		Symbol:    "ZECUSDT",
		Action:    "update_stop_loss",
		Price:     860,
		StopLoss:  843,
		Reasoning: "脱离成本区，止损上移锁利",
		Success:   true,
	}
	at.notifyDecisionActionOnTelegram(trailSLAct, 6, base.Add(70*time.Minute))
	if len(sent) != 4 {
		t.Fatalf("expected initial ZEC update_stop_loss to push, got %d", len(sent))
	}
	// Repeat exact same ZEC SL 15 minutes later -> still pushes!
	at.notifyDecisionActionOnTelegram(trailSLAct, 7, base.Add(85*time.Minute))
	if len(sent) != 5 {
		t.Fatalf("expected repeat ZEC update_stop_loss 15m later to bypass 1h cooldown, got %d", len(sent))
	}
	// TP-only adjustment 5 minutes later -> also pushes with UPDATE TP label!
	updateTPAct := store.DecisionAction{
		Symbol:     "ZECUSDT",
		Action:     "update_stop_loss",
		Price:      865,
		TakeProfit: 920,
		Reasoning:  "动能延续，上移止盈目标",
		Success:    true,
	}
	at.notifyDecisionActionOnTelegram(updateTPAct, 8, base.Add(90*time.Minute))
	if len(sent) != 6 {
		t.Fatalf("expected TP-only update_stop_loss 5m later to push, got %d", len(sent))
	}
	if !strings.Contains(sent[len(sent)-1], "UPDATE TP") {
		t.Errorf("expected TP-only update_stop_loss to carry UPDATE TP label, got:\n%s", sent[len(sent)-1])
	}

	// 2c. Reduce and Close advisories must ALSO bypass 1h cooldown and push every cycle
	reduceAct := store.DecisionAction{
		Symbol:    "ZECUSDT",
		Action:    "reduce_long",
		Price:     870,
		Quantity:  0.5,
		Reasoning: "触及第一阻力位减半锁利",
		Success:   true,
	}
	at.notifyDecisionActionOnTelegram(reduceAct, 9, base.Add(95*time.Minute))
	at.notifyDecisionActionOnTelegram(reduceAct, 10, base.Add(110*time.Minute))
	if len(sent) != 8 {
		t.Fatalf("expected repeated reduce_long within 15m to bypass 1h cooldown, got %d", len(sent))
	}

	closeAct := store.DecisionAction{
		Symbol:    "ZECUSDT",
		Action:    "close_long",
		Price:     855,
		Reasoning: "跌破15m结构离场",
		Success:   true,
	}
	at.notifyDecisionActionOnTelegram(closeAct, 11, base.Add(115*time.Minute))
	at.notifyDecisionActionOnTelegram(closeAct, 12, base.Add(125*time.Minute))
	if len(sent) != 10 {
		t.Fatalf("expected repeated close_long within 10m to bypass 1h cooldown, got %d", len(sent))
	}

	// Meanwhile add_long IS still subject to 1h cooldown when NotifyDedup1h=true
	addAct := store.DecisionAction{
		Symbol:    "ETHUSDT",
		Action:    "add_long",
		Price:     1620,
		Quantity:  0.1,
		StopLoss:  1590,
		Reasoning: "突破加仓",
		Success:   true,
	}
	at.notifyDecisionActionOnTelegram(addAct, 13, base.Add(130*time.Minute))
	at.notifyDecisionActionOnTelegram(addAct, 14, base.Add(140*time.Minute))
	if len(sent) != 11 {
		t.Fatalf("expected repeat add_long within 10m to be throttled by 1h cooldown, got %d", len(sent))
	}

	// 3. Optional NotifyDedup1h=false pushes open_long/add_long every cycle even within 5 minutes
	at.config.NotifyDedup1h = false
	at.notifyDecisionActionOnTelegram(openAct, 15, base.Add(65*time.Minute))
	if len(sent) != 12 {
		t.Fatalf("expected open_long to push immediately when NotifyDedup1h=false, got %d", len(sent))
	}

	// 4. Live Trading AI (isAdvisory=false) NEVER applies 1h cooldown on any real action
	var liveSent []string
	liveAT := &AutoTrader{
		id:         "live-tg",
		name:       "实盘交易员",
		isAdvisory: false,
		config: AutoTraderConfig{
			IsAdvisory:     false,
			NotifyTelegram: true,
			NotifyDedup1h:  true, // even if true in struct, live trader never throttles real executions
		},
		telegramSendHook: func(htmlText string) error {
			liveSent = append(liveSent, htmlText)
			return nil
		},
	}
	liveAT.notifyDecisionActionOnTelegram(openAct, 1, base)
	liveAT.notifyDecisionActionOnTelegram(openAct, 2, base.Add(10*time.Minute))
	liveAT.notifyDecisionActionOnTelegram(trailSLAct, 3, base.Add(15*time.Minute))
	liveAT.notifyDecisionActionOnTelegram(reduceAct, 4, base.Add(20*time.Minute))
	liveAT.notifyDecisionActionOnTelegram(closeAct, 5, base.Add(25*time.Minute))
	if len(liveSent) != 5 {
		t.Fatalf("expected live Trading AI to push every real execution without cooldown, got %d", len(liveSent))
	}
}

func TestResolveActionReasoning_FallbackToThesisAndStatusNote(t *testing.T) {
	if got := resolveActionReasoning(kernel.Decision{Action: "open_long", Thesis: "1h回踩EMA20企稳"}); got != "1h回踩EMA20企稳" {
		t.Errorf("open_long expected thesis fallback, got %q", got)
	}
	if got := resolveActionReasoning(kernel.Decision{Action: "update_stop_loss", StatusNote: "止损上移至843保本上方"}); got != "止损上移至843保本上方" {
		t.Errorf("update_stop_loss expected status_note fallback, got %q", got)
	}
	if got := resolveActionReasoning(kernel.Decision{Action: "hold", StatusNote: "继续持有观察"}); got != "" {
		t.Errorf("hold should keep empty reasoning so dashboard pill stays compact, got %q", got)
	}
}

func TestKlineCloseAlignment_ZeroDriftAndStartupSnap(t *testing.T) {
	// 1. Mid-interval start (18:52:10, 15m): run immediately (wait=0), then snap to 19:00:03
	tMid := time.Date(2026, 12, 30, 10, 52, 10, 0, time.UTC)
	if w := initialKlineAlignWait(tMid, 15*time.Minute); w != 0 {
		t.Errorf("expected immediate start at 10:52:10, got wait=%v", w)
	}
	tMidDone := time.Date(2026, 12, 30, 10, 52, 38, 0, time.UTC)
	wNext := alignedKlineWaitFrom(tMidDone, 15*time.Minute, minPostCycleBoundaryWait)
	if fireAt := tMidDone.Add(wNext); fireAt != time.Date(2026, 12, 30, 11, 0, 3, 0, time.UTC) {
		t.Errorf("expected next fire at 11:00:03 UTC, got %s", fireAt.Format("15:04:05"))
	}

	// 2. Near-boundary start (10:59:42, 15m -> 21s before 11:00:03): wait 21s to fire cleanly on bar close
	tNear := time.Date(2026, 12, 30, 10, 59, 42, 0, time.UTC)
	if w := initialKlineAlignWait(tNear, 15*time.Minute); w != 21*time.Second {
		t.Errorf("expected 21s startup snap at 10:59:42, got %v", w)
	}

	// 3. Zero drift across slow AI calls: started at 11:00:03, AI took 44s -> finished at 11:00:47 -> next is still 11:15:03!
	tAfterSlowAI := time.Date(2026, 12, 30, 11, 0, 47, 0, time.UTC)
	wZeroDrift := alignedKlineWaitFrom(tAfterSlowAI, 15*time.Minute, minPostCycleBoundaryWait)
	if fireAt := tAfterSlowAI.Add(wZeroDrift); fireAt != time.Date(2026, 12, 30, 11, 15, 3, 0, time.UTC) {
		t.Errorf("expected zero-drift fire at 11:15:03 UTC, got %s", fireAt.Format("15:04:05"))
	}

	// 4. 5m scalping cadence: finished at 11:05:29 -> next is 11:10:03
	t5mDone := time.Date(2026, 12, 30, 11, 5, 29, 0, time.UTC)
	w5m := alignedKlineWaitFrom(t5mDone, 5*time.Minute, minPostCycleBoundaryWait)
	if fireAt := t5mDone.Add(w5m); fireAt != time.Date(2026, 12, 30, 11, 10, 3, 0, time.UTC) {
		t.Errorf("expected 5m aligned fire at 11:10:03 UTC, got %s", fireAt.Format("15:04:05"))
	}

	// 5. Boundary double-fire guard: if a cycle finished at 11:00:01 (2s before 11:00:03), skip to 11:15:03 instead of re-firing in 2s
	tJustBeforeOffset := time.Date(2026, 12, 30, 11, 0, 1, 0, time.UTC)
	wGuard := alignedKlineWaitFrom(tJustBeforeOffset, 15*time.Minute, minPostCycleBoundaryWait)
	if fireAt := tJustBeforeOffset.Add(wGuard); fireAt != time.Date(2026, 12, 30, 11, 15, 3, 0, time.UTC) {
		t.Errorf("expected boundary double-fire guard to advance to 11:15:03 UTC, got %s", fireAt.Format("15:04:05"))
	}
}

func TestTelegramNotification_MultilingualFormatting(t *testing.T) {
	act := store.DecisionAction{
		Symbol:     "ZECUSDT",
		Action:     "open_long",
		Price:      873.78,
		Quantity:   25.0 / 873.78,
		StopLoss:   843,
		TakeProfit: 930,
		Leverage:   5,
		Confidence: 85,
		Reasoning:  "breakout retest",
		Success:    true,
	}

	cases := []struct {
		lang       string
		wantSubstr string
		wantSize   string
	}{
		{"zh", "[盯盘建议 · 未下单]", "仓位: <code>25.0 USDT</code>"},
		{"en", "[Watch AI · No Order]", "Size: <code>25.0 USDT</code>"},
		{"ja", "[監視AI提案・未発注]", "サイズ: <code>25.0 USDT</code>"},
		{"ko", "[관망 AI 제안 · 미주문]", "규모: <code>25.0 USDT</code>"},
	}

	for _, tc := range cases {
		var got string
		at := &AutoTrader{
			id:                   "adv-i18n",
			name:                 "Watcher",
			isAdvisory:           true,
			telegramLangOverride: tc.lang,
			config: AutoTraderConfig{
				IsAdvisory:     true,
				NotifyTelegram: true,
				NotifyDedup1h:  false,
			},
			telegramSendHook: func(htmlText string) error {
				got = htmlText
				return nil
			},
		}
		at.notifyDecisionActionOnTelegram(act, 1, time.Now())
		if !strings.Contains(got, tc.wantSubstr) {
			t.Errorf("lang=%s expected %q in output, got:\n%s", tc.lang, tc.wantSubstr, got)
		}
		if !strings.Contains(got, tc.wantSize) {
			t.Errorf("lang=%s expected USDT size %q in output, got:\n%s", tc.lang, tc.wantSize, got)
		}
	}
}


