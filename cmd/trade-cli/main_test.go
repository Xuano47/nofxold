package main

import (
	"errors"
	"math"
	tradertypes "nofx/trader/types"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

type mockTrader struct {
	markPrice         float64
	positions         []map[string]interface{}
	openOrders        []tradertypes.OpenOrder
	setStopLossErr    error
	setTakeProfitErr  error
	cancelSLErr       error
	calls             []string
	emergencyClosed   bool
	placedSL          float64
	placedTP          float64
	restoredSLCount   int
}

func (m *mockTrader) GetBalance() (map[string]interface{}, error) {
	return map[string]interface{}{"total_equity": 1000.0, "available_balance": 800.0}, nil
}
func (m *mockTrader) GetPositions() ([]map[string]interface{}, error) { return m.positions, nil }
func (m *mockTrader) OpenLong(symbol string, quantity float64, leverage int) (map[string]interface{}, error) {
	m.calls = append(m.calls, "OpenLong")
	return map[string]interface{}{"orderId": int64(101)}, nil
}
func (m *mockTrader) OpenShort(symbol string, quantity float64, leverage int) (map[string]interface{}, error) {
	m.calls = append(m.calls, "OpenShort")
	return map[string]interface{}{"orderId": int64(102)}, nil
}
func (m *mockTrader) CloseLong(symbol string, quantity float64) (map[string]interface{}, error) {
	m.calls = append(m.calls, "CloseLong")
	m.emergencyClosed = true
	return map[string]interface{}{"orderId": int64(103)}, nil
}
func (m *mockTrader) CloseShort(symbol string, quantity float64) (map[string]interface{}, error) {
	m.calls = append(m.calls, "CloseShort")
	m.emergencyClosed = true
	return map[string]interface{}{"orderId": int64(104)}, nil
}
func (m *mockTrader) SetLeverage(symbol string, leverage int) error               { return nil }
func (m *mockTrader) SetMarginMode(symbol string, isCrossMargin bool) error      { return nil }
func (m *mockTrader) GetMarketPrice(symbol string) (float64, error)              { return m.markPrice, nil }
func (m *mockTrader) SetStopLoss(symbol, positionSide string, qty, sp float64) error {
	m.calls = append(m.calls, "SetStopLoss")
	if m.setStopLossErr != nil {
		if m.placedSL == 0 && sp > 0 {
			m.restoredSLCount++
		}
		return m.setStopLossErr
	}
	m.placedSL = sp
	return nil
}
func (m *mockTrader) SetTakeProfit(symbol, positionSide string, qty, tp float64) error {
	m.calls = append(m.calls, "SetTakeProfit")
	if m.setTakeProfitErr != nil {
		return m.setTakeProfitErr
	}
	m.placedTP = tp
	return nil
}
func (m *mockTrader) CancelStopLossOrders(symbol string) error {
	m.calls = append(m.calls, "CancelStopLossOrders")
	return m.cancelSLErr
}
func (m *mockTrader) CancelTakeProfitOrders(symbol string) error {
	m.calls = append(m.calls, "CancelTakeProfitOrders")
	return nil
}
func (m *mockTrader) CancelAllOrders(symbol string) error {
	m.calls = append(m.calls, "CancelAllOrders")
	return nil
}
func (m *mockTrader) CancelStopOrders(symbol string) error                       { return nil }
func (m *mockTrader) FormatQuantity(symbol string, qty float64) (string, error)  { return "0.01", nil }
func (m *mockTrader) GetOrderStatus(symbol, orderID string) (map[string]interface{}, error) {
	return nil, nil
}
func (m *mockTrader) GetClosedPnL(start time.Time, limit int) ([]tradertypes.ClosedPnLRecord, error) {
	return nil, nil
}
func (m *mockTrader) GetOpenOrders(symbol string) ([]tradertypes.OpenOrder, error) {
	return m.openOrders, nil
}

func testRiskCfg() *RiskConfig {
	return &RiskConfig{
		Exchange:             "binance",
		CrossMargin:          true,
		MaxLeverage:          5,
		MinPositionUSD:       12,
		MaxPositionUSD:       500,
		MaxRiskPerTradeUSD:   20,
		MaxPositions:         2,
		AllowDuplicateSymbol: false,
	}
}

func TestLoadRiskConfigMissing(t *testing.T) {
	_, err := loadRiskConfig(filepath.Join(t.TempDir(), "missing.json"))
	if err == nil || !strings.Contains(err.Error(), "init-risk") {
		t.Fatalf("expected actionable missing config error, got %v", err)
	}
}

func TestValidateOpenPlanGuardrails(t *testing.T) {
	cfg := testRiskCfg()

	// Missing SL rejected
	if _, err := validateOpenPlan(OpenRequest{Symbol: "BTC", Side: "long", Notional: 100, Leverage: 3}, cfg, 50000, nil); err == nil {
		t.Fatalf("expected error when stop-loss is missing")
	}
	// Wrong-side SL rejected
	if _, err := validateOpenPlan(OpenRequest{Symbol: "BTC", Side: "long", Notional: 100, Leverage: 3, StopLoss: 51000}, cfg, 50000, nil); err == nil {
		t.Fatalf("expected error when long SL >= markPrice")
	}
	// Leverage limit
	if _, err := validateOpenPlan(OpenRequest{Symbol: "BTC", Side: "long", Notional: 100, Leverage: 10, StopLoss: 49000}, cfg, 50000, nil); err == nil {
		t.Fatalf("expected leverage limit rejection")
	}
	// Notional limit
	if _, err := validateOpenPlan(OpenRequest{Symbol: "BTC", Side: "long", Notional: 600, Leverage: 2, StopLoss: 49500}, cfg, 50000, nil); err == nil {
		t.Fatalf("expected max_position_usd rejection")
	}
	// Risk-per-trade limit (500 * 10% = 50 > 20)
	if _, err := validateOpenPlan(OpenRequest{Symbol: "BTC", Side: "long", Notional: 500, Leverage: 2, StopLoss: 45000}, cfg, 50000, nil); err == nil {
		t.Fatalf("expected max_risk_per_trade_usd rejection")
	}
	// Auto-sizing via --risk-usd (risk=10, SL=2% below => notional=500)
	plan, err := validateOpenPlan(OpenRequest{Symbol: "btc", Side: "short", RiskUSD: 10, Leverage: 5, StopLoss: 51000, TakeProfit: 47000}, cfg, 50000, nil)
	if err != nil {
		t.Fatalf("unexpected validation error: %v", err)
	}
	if plan.Symbol != "BTCUSDT" || math.Abs(plan.NotionalUSD-500) > 1e-6 || math.Abs(plan.RiskRewardRatio-3.0) > 1e-6 {
		t.Fatalf("unexpected auto-sized plan: %+v", plan)
	}
	// Duplicate symbol guard
	if _, err := validateOpenPlan(OpenRequest{Symbol: "BTC", Side: "long", Notional: 100, Leverage: 2, StopLoss: 49000}, cfg, 50000, []ActivePos{{Symbol: "BTCUSDT", Side: "long", Quantity: 0.01}}); err == nil {
		t.Fatalf("expected duplicate symbol rejection")
	}
	// Whitelist check
	cfg.AllowedSymbols = []string{"ETHUSDT"}
	if _, err := validateOpenPlan(OpenRequest{Symbol: "BTC", Side: "long", Notional: 100, Leverage: 2, StopLoss: 49000}, cfg, 50000, nil); err == nil {
		t.Fatalf("expected allowed_symbols whitelist rejection")
	}
}

func TestExecuteOpen_EmergencyCloseWhenStopLossFails(t *testing.T) {
	cfg := testRiskCfg()
	plan, err := validateOpenPlan(OpenRequest{Symbol: "BTC", Side: "long", Notional: 100, Leverage: 2, StopLoss: 49000, TakeProfit: 53000}, cfg, 50000, nil)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	tr := &mockTrader{markPrice: 50000, setStopLossErr: errors.New("exchange rejected SL")}
	_, err = executeOpen(tr, cfg, plan)
	if err == nil || !strings.Contains(err.Error(), "emergency close") {
		t.Fatalf("expected emergency close error, got %v", err)
	}
	if !tr.emergencyClosed {
		t.Fatalf("expected CloseLong to be triggered when mandatory SetStopLoss failed")
	}
}

func TestExecuteUpdateSL_TightenOnlyGuard(t *testing.T) {
	tr := &mockTrader{
		markPrice: 50000,
		positions: []map[string]interface{}{
			{"symbol": "BTCUSDT", "side": "long", "positionAmt": 0.01, "markPrice": 50000.0},
		},
		openOrders: []tradertypes.OpenOrder{
			{Symbol: "BTCUSDT", Side: "SELL", PositionSide: "LONG", Type: "STOP_MARKET", StopPrice: 48500},
		},
	}

	// Loosening SL (48500 -> 48000) blocked unless --allow-widen
	if _, err := prepareUpdateSL(tr, "BTC", 48000, 0, false); err == nil {
		t.Fatalf("expected tighten-only guard to reject loosening SL")
	}

	// Tightening SL (48500 -> 49200) allowed and executes cleanly
	plan, err := prepareUpdateSL(tr, "BTC", 49200, 0, false)
	if err != nil {
		t.Fatalf("unexpected error preparing tighter SL: %v", err)
	}
	if _, err := executeUpdateSL(tr, plan); err != nil {
		t.Fatalf("unexpected executeUpdateSL error: %v", err)
	}
	if tr.placedSL != 49200 {
		t.Fatalf("expected placedSL 49200, got %.2f", tr.placedSL)
	}
}

func TestDefaultRiskFilePath_CurrentDirAndOverride(t *testing.T) {
	t.Setenv("BUNNY_RISK_FILE", "")
	if got := defaultRiskFilePath(); got != "risk.json" {
		t.Fatalf("expected defaultRiskFilePath() = %q, got %q", "risk.json", got)
	}
	t.Setenv("BUNNY_RISK_FILE", "custom/risk.json")
	if got := defaultRiskFilePath(); got != "custom/risk.json" {
		t.Fatalf("expected BUNNY_RISK_FILE override %q, got %q", "custom/risk.json", got)
	}
	if got := resolveRiskPath("explicit.json"); got != "explicit.json" {
		t.Fatalf("expected resolveRiskPath explicit override %q, got %q", "explicit.json", got)
	}
}

func TestParseAllowedSymbols_SkipsEmptyEntries(t *testing.T) {
	if got := parseAllowedSymbols(""); len(got) != 0 {
		t.Fatalf("expected empty allowed symbols for blank input, got %v", got)
	}
	if got := parseAllowedSymbols(" , "); len(got) != 0 {
		t.Fatalf("expected empty allowed symbols for comma-only input, got %v", got)
	}
	got := parseAllowedSymbols("btc, eth ")
	if len(got) != 2 || got[0] != "BTCUSDT" || got[1] != "ETHUSDT" {
		t.Fatalf("unexpected normalized symbols: %v", got)
	}
}
