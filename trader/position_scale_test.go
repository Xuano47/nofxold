package trader

import (
	"bunnytrade/kernel"
	"bunnytrade/store"
	"bunnytrade/trader/types"
	"fmt"
	"math"
	"testing"
	"time"
)

type scaleMockTrader struct {
	types.Trader
	positions     []map[string]interface{}
	openOrders    []OpenOrder
	balance       map[string]interface{}
	marketPrice   float64
	openedQty     float64
	openedLev     int
	closedQty     float64
	closeCalls    []float64
	slCalls            []scaleStopCall
	tpCalls            []scaleStopCall
	slErrByPrice       map[float64]int // remaining failures per price; <0 means always fail
	stalePosPolls      int             // configured number of stale GetPositions polls after Open/Close
	postFillStalePolls int
	pendingPosAmt      float64
	hasPendingPosAmt   bool
}

type scaleStopCall struct {
	symbol string
	side   string
	qty    float64
	price  float64
}

func (m *scaleMockTrader) GetPositions() ([]map[string]interface{}, error) {
	if m.hasPendingPosAmt {
		if m.postFillStalePolls > 0 {
			m.postFillStalePolls--
			return m.positions, nil
		}
		m.hasPendingPosAmt = false
		if math.Abs(m.pendingPosAmt) <= 1e-8 {
			m.positions = nil
		} else if len(m.positions) > 0 {
			m.positions[0]["positionAmt"] = m.pendingPosAmt
		}
	}
	return m.positions, nil
}

func (m *scaleMockTrader) GetOpenOrders(symbol string) ([]OpenOrder, error) {
	return m.openOrders, nil
}

func (m *scaleMockTrader) CancelAllOrders(symbol string) error {
	m.openOrders = nil
	return nil
}

func (m *scaleMockTrader) GetBalance() (map[string]interface{}, error) {
	return m.balance, nil
}

func (m *scaleMockTrader) GetMarketPrice(symbol string) (float64, error) {
	return m.marketPrice, nil
}

func (m *scaleMockTrader) OpenLong(symbol string, quantity float64, leverage int) (map[string]interface{}, error) {
	m.openedQty = quantity
	m.openedLev = leverage
	// Simulate exchange merging into existing position
	if len(m.positions) > 0 {
		cur, _ := m.positions[0]["positionAmt"].(float64)
		next := cur + quantity
		if m.stalePosPolls > 0 {
			m.postFillStalePolls = m.stalePosPolls
			m.pendingPosAmt = next
			m.hasPendingPosAmt = true
		} else {
			m.positions[0]["positionAmt"] = next
		}
	}
	return map[string]interface{}{"orderId": int64(1001)}, nil
}

func (m *scaleMockTrader) OpenShort(symbol string, quantity float64, leverage int) (map[string]interface{}, error) {
	m.openedQty = quantity
	m.openedLev = leverage
	if len(m.positions) > 0 {
		cur, _ := m.positions[0]["positionAmt"].(float64)
		next := cur - quantity
		if m.stalePosPolls > 0 {
			m.postFillStalePolls = m.stalePosPolls
			m.pendingPosAmt = next
			m.hasPendingPosAmt = true
		} else {
			m.positions[0]["positionAmt"] = next
		}
	}
	return map[string]interface{}{"orderId": int64(1002)}, nil
}

func (m *scaleMockTrader) CloseLong(symbol string, quantity float64) (map[string]interface{}, error) {
	m.closedQty = quantity
	m.closeCalls = append(m.closeCalls, quantity)
	if len(m.positions) > 0 {
		cur, _ := m.positions[0]["positionAmt"].(float64)
		rem := cur - quantity
		if quantity == 0 {
			rem = 0
		}
		if m.stalePosPolls > 0 {
			m.postFillStalePolls = m.stalePosPolls
			m.pendingPosAmt = rem
			m.hasPendingPosAmt = true
		} else if rem <= 1e-8 {
			m.positions = nil
		} else {
			m.positions[0]["positionAmt"] = rem
		}
	}
	return map[string]interface{}{"orderId": int64(2001)}, nil
}

func (m *scaleMockTrader) CloseShort(symbol string, quantity float64) (map[string]interface{}, error) {
	m.closedQty = quantity
	m.closeCalls = append(m.closeCalls, quantity)
	if len(m.positions) > 0 {
		cur, _ := m.positions[0]["positionAmt"].(float64)
		rem := (-cur) - quantity
		if quantity == 0 || rem <= 1e-8 {
			m.positions = nil
		} else {
			m.positions[0]["positionAmt"] = -rem
		}
	}
	return map[string]interface{}{"orderId": int64(2002)}, nil
}

func (m *scaleMockTrader) SetStopLoss(symbol string, positionSide string, quantity, stopPrice float64) error {
	m.slCalls = append(m.slCalls, scaleStopCall{symbol: symbol, side: positionSide, qty: quantity, price: stopPrice})
	if m.slErrByPrice != nil {
		if rem, ok := m.slErrByPrice[stopPrice]; ok {
			if rem < 0 {
				return fmt.Errorf("mock SL error at %.4f", stopPrice)
			}
			if rem > 0 {
				m.slErrByPrice[stopPrice] = rem - 1
				return fmt.Errorf("mock transient SL error at %.4f (%d left)", stopPrice, rem-1)
			}
		}
	}
	return nil
}

func (m *scaleMockTrader) SetTakeProfit(symbol string, positionSide string, quantity, takeProfitPrice float64) error {
	m.tpCalls = append(m.tpCalls, scaleStopCall{symbol: symbol, side: positionSide, qty: quantity, price: takeProfitPrice})
	return nil
}

func newTestAutoTraderForScale(mock *scaleMockTrader) *AutoTrader {
	return &AutoTrader{
		id:     "test-scale",
		name:   "test-scale",
		trader: mock,
		config: AutoTraderConfig{
			StrategyConfig: &store.StrategyConfig{
				RiskControl: store.RiskControlConfig{
					MaxLeverage:           10,
					MaxPositionValueRatio: 2.0,
					MaxMarginUsage:        0.9,
					MinPositionSize:       12,
				},
			},
		},
		positionFirstSeenTime: make(map[string]int64),
		positionMemory:        make(map[string]*positionMemoryEntry),
		peakPnLCache:          make(map[string]float64),
	}
}

func TestExecuteAddPosition_MergesAndReanchorsProtection(t *testing.T) {
	t.Run("inherits existing SL/TP and caps at single-coin limit", func(t *testing.T) {
		mock := &scaleMockTrader{
			positions: []map[string]interface{}{
				{"symbol": "SOLUSDT", "side": "long", "positionAmt": 1.0, "entryPrice": 100.0, "markPrice": 100.0, "leverage": 5},
			},
			openOrders: []OpenOrder{
				{Symbol: "SOLUSDT", PositionSide: "LONG", Type: "STOP_MARKET", StopPrice: 90},
				{Symbol: "SOLUSDT", PositionSide: "LONG", Type: "TAKE_PROFIT_MARKET", StopPrice: 140},
			},
			balance: map[string]interface{}{"availableBalance": 80.0, "totalEquity": 100.0},
		}
		at := newTestAutoTraderForScale(mock)
		// Equity=100, MaxPosRatio=2.0 -> max total = 200. Existing = 100, so cap add to 100 even though 150 requested.
		d := &kernel.Decision{Symbol: "SOLUSDT", Action: "add_long", PositionSizeUSD: 150, StatusNote: "Breakout add"}
		rec := &store.DecisionAction{Symbol: "SOLUSDT", Action: "add_long"}

		if err := at.executeAddPositionWithRecord(d, rec, "long"); err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if math.Abs(mock.openedQty-1.0) > 1e-6 {
			t.Fatalf("openedQty = %.6f, want 1.0 (capped to $100 remaining room)", mock.openedQty)
		}
		if mock.openedLev != 5 {
			t.Fatalf("openedLev = %d, want 5 (inherited)", mock.openedLev)
		}
		if len(mock.slCalls) != 1 || math.Abs(mock.slCalls[0].qty-2.0) > 1e-6 || mock.slCalls[0].price != 90 {
			t.Fatalf("SL calls = %+v, want qty=2.0 price=90", mock.slCalls)
		}
		if len(mock.tpCalls) != 1 || math.Abs(mock.tpCalls[0].qty-2.0) > 1e-6 || mock.tpCalls[0].price != 140 {
			t.Fatalf("TP calls = %+v, want qty=2.0 price=140", mock.tpCalls)
		}
	})

	t.Run("overrides SL/TP when provided on add", func(t *testing.T) {
		mock := &scaleMockTrader{
			positions: []map[string]interface{}{
				{"symbol": "SOLUSDT", "side": "long", "positionAmt": 0.5, "entryPrice": 100.0, "markPrice": 110.0, "leverage": 5},
			},
			openOrders: []OpenOrder{
				{Symbol: "SOLUSDT", PositionSide: "LONG", Type: "STOP_MARKET", StopPrice: 90},
			},
			balance: map[string]interface{}{"availableBalance": 200.0, "totalEquity": 200.0},
		}
		at := newTestAutoTraderForScale(mock)
		d := &kernel.Decision{Symbol: "SOLUSDT", Action: "add_long", PositionSizeUSD: 55, StopLoss: 102, TakeProfit: 150}
		rec := &store.DecisionAction{Symbol: "SOLUSDT", Action: "add_long"}

		if err := at.executeAddPositionWithRecord(d, rec, "long"); err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if len(mock.slCalls) != 1 || math.Abs(mock.slCalls[0].qty-1.0) > 1e-6 || mock.slCalls[0].price != 102 {
			t.Fatalf("SL calls = %+v, want qty=1.0 price=102", mock.slCalls)
		}
		if len(mock.tpCalls) != 1 || math.Abs(mock.tpCalls[0].qty-1.0) > 1e-6 || mock.tpCalls[0].price != 150 {
			t.Fatalf("TP calls = %+v, want qty=1.0 price=150", mock.tpCalls)
		}
	})
}

func TestExecuteAddPosition_RequiresExistingPosition(t *testing.T) {
	mock := &scaleMockTrader{
		positions: nil,
		balance:   map[string]interface{}{"availableBalance": 100.0, "totalEquity": 100.0},
	}
	at := newTestAutoTraderForScale(mock)
	d := &kernel.Decision{Symbol: "SOLUSDT", Action: "add_long", PositionSizeUSD: 50, StopLoss: 90}
	rec := &store.DecisionAction{Symbol: "SOLUSDT", Action: "add_long"}

	if err := at.executeAddPositionWithRecord(d, rec, "long"); err == nil {
		t.Fatal("expected error when no existing position exists")
	}
}

func TestExecuteReducePosition_PartialCloseAndBreakevenSL(t *testing.T) {
	mock := &scaleMockTrader{
		positions: []map[string]interface{}{
			{"symbol": "SOLUSDT", "side": "long", "positionAmt": 2.0, "entryPrice": 100.0, "markPrice": 115.0, "leverage": 5},
		},
		openOrders: []OpenOrder{
			{Symbol: "SOLUSDT", PositionSide: "LONG", Type: "STOP_MARKET", StopPrice: 92},
			{Symbol: "SOLUSDT", PositionSide: "LONG", Type: "TAKE_PROFIT_MARKET", StopPrice: 140},
		},
	}
	at := newTestAutoTraderForScale(mock)
	at.positionMemory["SOLUSDT_long"] = &positionMemoryEntry{Thesis: "Original breakout thesis"}

	d := &kernel.Decision{
		Symbol:     "SOLUSDT",
		Action:     "reduce_long",
		ClosePct:   0.5,
		StopLoss:   100.5, // Move SL to breakeven+
		StatusNote: "Took 50% at +1.5R; moved SL to breakeven",
	}
	rec := &store.DecisionAction{Symbol: "SOLUSDT", Action: "reduce_long"}

	if err := at.executeReducePositionWithRecord(d, rec, "long"); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if math.Abs(mock.closedQty-1.0) > 1e-6 {
		t.Fatalf("closedQty = %.6f, want 1.0", mock.closedQty)
	}
	if len(mock.slCalls) != 1 || math.Abs(mock.slCalls[0].qty-1.0) > 1e-6 || mock.slCalls[0].price != 100.5 {
		t.Fatalf("SL calls = %+v, want remaining qty=1.0 price=100.5", mock.slCalls)
	}
	if len(mock.tpCalls) != 1 || math.Abs(mock.tpCalls[0].qty-1.0) > 1e-6 || mock.tpCalls[0].price != 140 {
		t.Fatalf("TP calls = %+v, want remaining qty=1.0 price=140", mock.tpCalls)
	}
	mem := at.positionMemory["SOLUSDT_long"]
	if mem == nil || mem.Thesis != "Original breakout thesis" || mem.StatusNote != d.StatusNote {
		t.Fatalf("position memory altered unexpectedly: %+v", mem)
	}
}

func TestExecuteReducePosition_DustGuard(t *testing.T) {
	mock := &scaleMockTrader{
		positions: []map[string]interface{}{
			// $15 notional -> reducing 50% leaves $7.50 (< $10 minimum)
			{"symbol": "SOLUSDT", "side": "long", "positionAmt": 0.15, "entryPrice": 100.0, "markPrice": 100.0, "leverage": 5},
		},
		openOrders: []OpenOrder{
			{Symbol: "SOLUSDT", PositionSide: "LONG", Type: "STOP_MARKET", StopPrice: 90},
		},
	}
	at := newTestAutoTraderForScale(mock)
	d := &kernel.Decision{Symbol: "SOLUSDT", Action: "reduce_long", ClosePct: 0.5}
	rec := &store.DecisionAction{Symbol: "SOLUSDT", Action: "reduce_long"}

	if err := at.executeReducePositionWithRecord(d, rec, "long"); err == nil {
		t.Fatal("expected dust guard error when remaining notional < $10")
	}
	if mock.closedQty != 0 {
		t.Fatalf("expected no order placed on dust guard failure, got closedQty=%.4f", mock.closedQty)
	}
}

func TestSortDecisionsByPriority_WithAddAndReduce(t *testing.T) {
	decisions := []kernel.Decision{
		{Symbol: "HOLD", Action: "hold"},
		{Symbol: "TRAIL", Action: "update_stop_loss"},
		{Symbol: "ADD", Action: "add_long"},
		{Symbol: "OPEN", Action: "open_short"},
		{Symbol: "REDUCE", Action: "reduce_short"},
		{Symbol: "CLOSE", Action: "close_long"},
	}

	sorted := sortDecisionsByPriority(decisions)
	want := []string{"reduce_short", "close_long", "add_long", "open_short", "update_stop_loss", "hold"}
	for i, w := range want {
		if sorted[i].Action != w {
			t.Fatalf("index %d = %s, want %s (full: %+v)", i, sorted[i].Action, w, sorted)
		}
	}
}

func withFastStopLossRetries(t *testing.T) {
	t.Helper()
	origDelays := stopLossRetryDelays
	origPoll := positionSyncPollDelay
	stopLossRetryDelays = []time.Duration{
		time.Millisecond,
		time.Millisecond,
		time.Millisecond,
		time.Millisecond,
	}
	positionSyncPollDelay = time.Millisecond
	t.Cleanup(func() {
		stopLossRetryDelays = origDelays
		positionSyncPollDelay = origPoll
	})
}

func TestSetStopLossWithRetry_SucceedsOnFifthAttempt(t *testing.T) {
	withFastStopLossRetries(t)
	mock := &scaleMockTrader{
		slErrByPrice: map[float64]int{95.0: 4}, // Fail 4 times, succeed on 5th
	}
	at := newTestAutoTraderForScale(mock)

	if err := at.setStopLossWithRetry("SOLUSDT", "LONG", 1.0, 95.0); err != nil {
		t.Fatalf("expected 5th attempt to succeed, got error: %v", err)
	}
	if len(mock.slCalls) != 5 {
		t.Fatalf("expected 5 SetStopLoss attempts, got %d", len(mock.slCalls))
	}
}

func TestReanchorProtection_FallsBackToOldSL(t *testing.T) {
	withFastStopLossRetries(t)
	mock := &scaleMockTrader{
		positions: []map[string]interface{}{
			{"symbol": "SOLUSDT", "side": "long", "positionAmt": 2.0, "entryPrice": 100.0, "markPrice": 101.0, "leverage": 5},
		},
		openOrders: []OpenOrder{
			{Symbol: "SOLUSDT", PositionSide: "LONG", Type: "STOP_MARKET", StopPrice: 92},
			{Symbol: "SOLUSDT", PositionSide: "LONG", Type: "TAKE_PROFIT_MARKET", StopPrice: 140},
		},
		slErrByPrice: map[float64]int{100.5: -1}, // New breakeven SL always fails; old SL 92 succeeds
	}
	at := newTestAutoTraderForScale(mock)
	at.positionMemory["SOLUSDT_long"] = &positionMemoryEntry{Thesis: "Breakout"}

	d := &kernel.Decision{
		Symbol:     "SOLUSDT",
		Action:     "reduce_long",
		ClosePct:   0.5,
		StopLoss:   100.5,
		StatusNote: "Took 50% profit",
	}
	rec := &store.DecisionAction{Symbol: "SOLUSDT", Action: "reduce_long"}

	err := at.executeReducePositionWithRecord(d, rec, "long")
	if err == nil {
		t.Fatal("expected fallback error surfacing new SL failure even though old SL was restored")
	}
	if rec.StopLoss != 92 {
		t.Fatalf("rec.StopLoss = %.4f, want restored oldSL 92", rec.StopLoss)
	}
	if len(mock.closeCalls) != 1 {
		t.Fatalf("expected only 1 CloseLong call (50%% reduce, NO emergency close), got %d (%+v)", len(mock.closeCalls), mock.closeCalls)
	}
	if len(mock.tpCalls) != 1 || mock.tpCalls[0].price != 140 {
		t.Fatalf("expected TP to still be re-anchored after old SL restore, got %+v", mock.tpCalls)
	}
	if mem := at.positionMemory["SOLUSDT_long"]; mem == nil || mem.StatusNote != d.StatusNote {
		t.Fatalf("expected StatusNote to persist on fallback, got %+v", mem)
	}
}

func TestReanchorProtection_EmergencyClosesWhenBothFail(t *testing.T) {
	withFastStopLossRetries(t)
	mock := &scaleMockTrader{
		positions: []map[string]interface{}{
			{"symbol": "SOLUSDT", "side": "long", "positionAmt": 2.0, "entryPrice": 100.0, "markPrice": 115.0, "leverage": 5},
		},
		openOrders: []OpenOrder{
			{Symbol: "SOLUSDT", PositionSide: "LONG", Type: "STOP_MARKET", StopPrice: 92},
		},
		slErrByPrice: map[float64]int{100.5: -1, 92.0: -1}, // Both new SL and old SL fail
	}
	at := newTestAutoTraderForScale(mock)

	d := &kernel.Decision{Symbol: "SOLUSDT", Action: "reduce_long", ClosePct: 0.5, StopLoss: 100.5}
	rec := &store.DecisionAction{Symbol: "SOLUSDT", Action: "reduce_long"}

	if err := at.executeReducePositionWithRecord(d, rec, "long"); err == nil {
		t.Fatal("expected error when both new SL and fallback SL fail")
	}
	if len(mock.closeCalls) != 2 {
		t.Fatalf("expected 2 CloseLong calls (50%% reduce + emergency close), got %d (%+v)", len(mock.closeCalls), mock.closeCalls)
	}
}

func TestWaitForUpdatedPosition_HandlesStaleExchangeCache(t *testing.T) {
	t.Run("add_long waits past 2 stale polls and sees merged qty on 3rd poll", func(t *testing.T) {
		withFastStopLossRetries(t)
		mock := &scaleMockTrader{
			positions: []map[string]interface{}{
				{"symbol": "SOLUSDT", "side": "long", "positionAmt": 1.0, "entryPrice": 100.0, "markPrice": 100.0, "leverage": 5},
			},
			openOrders: []OpenOrder{
				{Symbol: "SOLUSDT", PositionSide: "LONG", Type: "STOP_MARKET", StopPrice: 90},
			},
			balance:       map[string]interface{}{"availableBalance": 200.0, "totalEquity": 200.0},
			stalePosPolls: 2, // first 2 post-fill polls still report 1.0; 3rd poll reports 1.5
		}
		at := newTestAutoTraderForScale(mock)
		d := &kernel.Decision{Symbol: "SOLUSDT", Action: "add_long", PositionSizeUSD: 50}
		rec := &store.DecisionAction{Symbol: "SOLUSDT", Action: "add_long"}

		if err := at.executeAddPositionWithRecord(d, rec, "long"); err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if len(mock.slCalls) != 1 || math.Abs(mock.slCalls[0].qty-1.5) > 1e-6 {
			t.Fatalf("SL calls = %+v, want qty=1.5", mock.slCalls)
		}
	})

	t.Run("reduce_long falls back to expected remainingQty when all 3 polls stay stale", func(t *testing.T) {
		withFastStopLossRetries(t)
		mock := &scaleMockTrader{
			positions: []map[string]interface{}{
				{"symbol": "SOLUSDT", "side": "long", "positionAmt": 2.0, "entryPrice": 100.0, "markPrice": 115.0, "leverage": 5},
			},
			openOrders: []OpenOrder{
				{Symbol: "SOLUSDT", PositionSide: "LONG", Type: "STOP_MARKET", StopPrice: 92},
			},
			stalePosPolls: 10, // all 3 post-fill polls stay stale at 2.0
		}
		at := newTestAutoTraderForScale(mock)
		d := &kernel.Decision{Symbol: "SOLUSDT", Action: "reduce_long", ClosePct: 0.5, StopLoss: 100.5}
		rec := &store.DecisionAction{Symbol: "SOLUSDT", Action: "reduce_long"}

		if err := at.executeReducePositionWithRecord(d, rec, "long"); err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if len(mock.slCalls) != 1 || math.Abs(mock.slCalls[0].qty-1.0) > 1e-6 {
			t.Fatalf("SL calls = %+v, want fallback remaining qty=1.0 (not stale 2.0)", mock.slCalls)
		}
	})
}
