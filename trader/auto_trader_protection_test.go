package trader

import (
	"errors"
	"fmt"
	"math"
	"testing"
	"time"

	binancecommon "github.com/adshao/go-binance/v2/common"
)

// TestValidateRiskReward verifies the open gate measuring reward/risk from the
// live market price (stand-in for the fill price) against the configured floor.
func TestValidateRiskReward(t *testing.T) {
	tests := []struct {
		name                string
		action              string
		marketPrice, sl, tp float64
		minRR               float64
		wantErr             bool
	}{
		{"long above floor passes", "open_long", 100, 95, 115, 2.0, false},
		{"long at floor passes (>= is ok)", "open_long", 100, 95, 110, 2.0, false},
		{"long below floor rejected", "open_long", 100, 95, 107, 2.0, true},
		{"short above floor passes", "open_short", 100, 110, 70, 2.0, false},
		{"short below floor rejected", "open_short", 100, 105, 96, 2.0, true},
		{"missing take profit skips the check", "open_long", 100, 95, 0, 3.0, false},
		{"zero floor disables the gate", "open_long", 100, 99.9, 100.1, 0, false},
		{"long stop above market rejected", "open_long", 100, 105, 110, 1.0, true},
		{"short stop below market rejected", "open_short", 100, 95, 90, 1.0, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := validateRiskReward(tt.action, tt.marketPrice, tt.sl, tt.tp, tt.minRR)
			if (err != nil) != tt.wantErr {
				t.Fatalf("validateRiskReward() error = %v, wantErr %v", err, tt.wantErr)
			}
		})
	}
}

// TestFindProtectionPrices verifies effective stop-loss / take-profit selection
// from exchange open orders.
func TestFindProtectionPrices(t *testing.T) {
	tests := []struct {
		name   string
		orders []OpenOrder
		side   string
		wantSL float64
		wantTP float64
	}{
		{
			name: "long uses the highest stop (closest from below)",
			orders: []OpenOrder{
				{Symbol: "ZECUSDT", PositionSide: "LONG", Type: "STOP_MARKET", StopPrice: 1400},
				{Symbol: "ZECUSDT", PositionSide: "LONG", Type: "STOP_MARKET", StopPrice: 1413},
				{Symbol: "ZECUSDT", PositionSide: "LONG", Type: "TAKE_PROFIT_MARKET", StopPrice: 1358},
			},
			side:   "long",
			wantSL: 1413,
			wantTP: 1358,
		},
		{
			name: "short uses the lowest stop (closest from above) and highest TP",
			orders: []OpenOrder{
				{Symbol: "ZECUSDT", PositionSide: "SHORT", Type: "STOP_MARKET", StopPrice: 1430},
				{Symbol: "ZECUSDT", PositionSide: "SHORT", Type: "STOP_MARKET", StopPrice: 1420},
				{Symbol: "ZECUSDT", PositionSide: "SHORT", Type: "TAKE_PROFIT_MARKET", StopPrice: 1290},
				{Symbol: "ZECUSDT", PositionSide: "SHORT", Type: "TAKE_PROFIT_MARKET", StopPrice: 1300},
			},
			side:   "short",
			wantSL: 1420,
			wantTP: 1300,
		},
		{
			name: "BOTH/empty/NET position side matches (one-way mode)",
			orders: []OpenOrder{
				{Symbol: "BTCUSDT", PositionSide: "BOTH", Type: "STOP_MARKET", StopPrice: 90000},
				{Symbol: "BTCUSDT", PositionSide: "", Type: "TAKE_PROFIT_MARKET", StopPrice: 110000},
				{Symbol: "BTCUSDT", PositionSide: "NET", Type: "STOP_MARKET", StopPrice: 91000},
				{Symbol: "BTCUSDT", PositionSide: "NET", Type: "TAKE_PROFIT_MARKET", StopPrice: 108000},
			},
			side:   "long",
			wantSL: 91000,
			wantTP: 108000,
		},
		{
			name: "orders of the opposite side are ignored",
			orders: []OpenOrder{
				{Symbol: "ZECUSDT", PositionSide: "LONG", Type: "STOP_MARKET", StopPrice: 1413},
			},
			side:   "short",
			wantSL: 0,
			wantTP: 0,
		},
		{
			name: "non-conditional orders are ignored",
			orders: []OpenOrder{
				{Symbol: "ZECUSDT", PositionSide: "LONG", Type: "LIMIT", Price: 1400, StopPrice: 0},
			},
			side:   "long",
			wantSL: 0,
			wantTP: 0,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			sl, tp := findProtectionPrices(tt.orders, tt.side)
			if sl != tt.wantSL || tp != tt.wantTP {
				t.Errorf("findProtectionPrices() = (%.4f, %.4f), want (%.4f, %.4f)", sl, tp, tt.wantSL, tt.wantTP)
			}
		})
	}
}

func TestComputeBreakevenLevels(t *testing.T) {
	// Long: 1% trigger distance on entry 100 → trigger 101, breakeven 100.15
	trigger, breakeven, err := computeBreakevenLevels("long", 100, 1.0)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if trigger != 101 || math.Abs(breakeven-100.15) > 1e-9 {
		t.Errorf("long levels = (%.4f, %.4f), want (101, 100.15)", trigger, breakeven)
	}

	// Short: 1% trigger distance on entry 100 → trigger 99, breakeven 99.85
	trigger, breakeven, err = computeBreakevenLevels("short", 100, 1.0)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if trigger != 99 || math.Abs(breakeven-99.85) > 1e-9 {
		t.Errorf("short levels = (%.4f, %.4f), want (99, 99.85)", trigger, breakeven)
	}

	// Inverted: trigger distance (0.1%) smaller than 0.15% breakeven buffer.
	if _, _, err := computeBreakevenLevels("long", 100, 0.1); err == nil {
		t.Error("expected inverted long levels to be rejected")
	}
	if _, _, err := computeBreakevenLevels("short", 100, 0.1); err == nil {
		t.Error("expected inverted short levels to be rejected")
	}

	// Inside the extra 0.05% safety pad: raw gap exists but is too small to
	// survive tick rounding / spread, so the guard must refuse to arm.
	if _, _, err := computeBreakevenLevels("long", 100, 0.16); err == nil {
		t.Error("expected long levels inside safety pad (dist 0.16%) to be rejected")
	}
	if _, _, err := computeBreakevenLevels("long", 100, 0.19); err == nil {
		t.Error("expected long levels inside safety pad (dist 0.19%) to be rejected")
	}
	if _, _, err := computeBreakevenLevels("short", 100, 0.16); err == nil {
		t.Error("expected short levels inside safety pad (dist 0.16%) to be rejected")
	}

	// Beyond the pad: accepted on both sides.
	if trigger, be, err := computeBreakevenLevels("long", 100, 0.25); err != nil {
		t.Errorf("long dist 0.25%% should pass, got %v", err)
	} else if trigger != 100.25 || math.Abs(be-100.15) > 1e-9 {
		t.Errorf("long tight-but-valid levels = (%.4f, %.4f), want (100.25, 100.15)", trigger, be)
	}
	if trigger, be, err := computeBreakevenLevels("short", 100, 0.25); err != nil {
		t.Errorf("short dist 0.25%% should pass, got %v", err)
	} else if trigger != 99.75 || math.Abs(be-99.85) > 1e-9 {
		t.Errorf("short tight-but-valid levels = (%.4f, %.4f), want (99.75, 99.85)", trigger, be)
	}
}

func TestComputeChandelierCandidate(t *testing.T) {
	tests := []struct {
		name      string
		side      string
		peak, atr float64
		mult      float64
		want      float64
		wantErr   bool
	}{
		{"long: peak minus ATR multiple", "long", 110, 2, 2.5, 105, false},
		{"short: peak plus ATR multiple", "short", 90, 2, 2.5, 95, false},
		{"long candidate must stay positive", "long", 1, 2, 2.5, 0, true},
		{"zero peak rejected", "long", 0, 2, 2.5, 0, true},
		{"zero ATR rejected", "long", 110, 0, 2.5, 0, true},
		{"zero multiplier rejected", "long", 110, 2, 0, 0, true},
		{"unknown side rejected", "both", 110, 2, 2.5, 0, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := computeChandelierCandidate(tt.side, tt.peak, tt.atr, tt.mult)
			if (err != nil) != tt.wantErr {
				t.Fatalf("computeChandelierCandidate() error = %v, wantErr %v", err, tt.wantErr)
			}
			if !tt.wantErr && math.Abs(got-tt.want) > 1e-9 {
				t.Errorf("computeChandelierCandidate() = %.4f, want %.4f", got, tt.want)
			}
		})
	}
}

func TestPassesTrailingStep(t *testing.T) {
	tests := []struct {
		name                      string
		side                      string
		candidate, current, price float64
		atr                       float64
		want                      bool
	}{
		{"long tightening passes", "long", 105, 100, 110, 2, true},
		{"long ratchet blocks pull-back when ATR expands", "long", 98, 100, 110, 2, false},
		{"long equal level rejected", "long", 100, 100, 110, 2, false},
		{"long step below threshold rejected", "long", 100.2, 100, 105, 2, false},
		{"long step above threshold passes", "long", 100.31, 100, 105, 2, true},
		{"long candidate at/above market rejected", "long", 100.5, 100, 100.4, 2, false},
		{"short tightening passes", "short", 95, 100, 90, 2, true},
		{"short ratchet blocks pull-back when ATR expands", "short", 102, 100, 90, 2, false},
		{"short equal level rejected", "short", 100, 100, 90, 2, false},
		{"short step below threshold rejected", "short", 99.8, 100, 95, 2, false},
		{"short step above threshold passes", "short", 99.69, 100, 95, 2, true},
		{"short candidate at/below market rejected", "short", 99.5, 100, 99.6, 2, false},
		{"missing exchange stop rejected", "long", 105, 0, 110, 2, false},
		{"unknown side rejected", "both", 105, 100, 110, 2, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := passesTrailingStep(tt.side, tt.candidate, tt.current, tt.price, tt.atr)
			if got != tt.want {
				t.Errorf("passesTrailingStep() = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestFindProtectionPricesIgnoresTrailingStop(t *testing.T) {
	orders := []OpenOrder{
		{Symbol: "BTCUSDT", PositionSide: "LONG", Type: "TRAILING_STOP_MARKET", StopPrice: 95000},
		{Symbol: "BTCUSDT", PositionSide: "LONG", Type: "STOP_MARKET", StopPrice: 90000},
	}
	sl, _ := findProtectionPrices(orders, "long")
	if sl != 90000 {
		t.Errorf("stop loss = %.4f, want 90000 (trailing must be ignored)", sl)
	}
}

func TestClassifyStopLossUpdate(t *testing.T) {
	tests := []struct {
		name        string
		side        string
		currentSL   float64
		requestedSL float64
		want        stopLossUpdateKind
	}{
		{"long tighter move allowed", "long", 100, 105, stopLossUpdateTighten},
		{"long looser move silently skipped", "long", 100, 95, stopLossUpdateSkipLooser},
		{"long equal is no-op", "long", 100, 100, stopLossUpdateUnchanged},
		{"short tighter move allowed", "short", 100, 95, stopLossUpdateTighten},
		{"short looser move silently skipped", "short", 100, 105, stopLossUpdateSkipLooser},
		{"short equal is no-op", "short", 100, 100, stopLossUpdateUnchanged},
		{"long with no live stop places requested", "long", 0, 95, stopLossUpdatePlace},
		{"short with no live stop places requested", "short", 0, 105, stopLossUpdatePlace},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := classifyStopLossUpdate(tt.side, tt.currentSL, tt.requestedSL); got != tt.want {
				t.Errorf("classifyStopLossUpdate() = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestResolveReanchorStopLoss(t *testing.T) {
	tests := []struct {
		name        string
		side        string
		oldSL       float64
		requestedSL float64
		wantSL      float64
		wantSkipped bool
	}{
		{"no request keeps live stop", "long", 100, 0, 100, false},
		{"no live stop places request", "long", 0, 95, 95, false},
		{"long tighter request wins", "long", 100, 105, 105, false},
		{"long looser request is skipped", "long", 100, 95, 100, true},
		{"long equal keeps live stop", "long", 100, 100, 100, false},
		{"short tighter request wins", "short", 100, 95, 95, false},
		{"short looser request is skipped", "short", 100, 105, 100, true},
		{"short equal keeps live stop", "short", 100, 100, 100, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			gotSL, gotSkipped := resolveReanchorStopLoss(tt.side, tt.oldSL, tt.requestedSL)
			if gotSL != tt.wantSL || gotSkipped != tt.wantSkipped {
				t.Errorf("resolveReanchorStopLoss() = (%.4f, %v), want (%.4f, %v)", gotSL, gotSkipped, tt.wantSL, tt.wantSkipped)
			}
		})
	}
}

func TestIsDeterministicStopRejection(t *testing.T) {
	apiErr := binancecommon.APIError{Code: -1111, Message: "Precision is over the maximum defined for this asset."}
	wrapped := fmt.Errorf("place breakeven stop: %w", apiErr)

	if !isDeterministicStopRejection(wrapped) {
		t.Fatal("wrapped Binance -1111 must be classified as deterministic")
	}
	if !isDeterministicStopRejection(errors.New("<APIError> code=-1111, msg=Precision is over the maximum defined for this asset.")) {
		t.Fatal("stringified Binance -1111 must be classified as deterministic")
	}
	if isDeterministicStopRejection(errors.New("context deadline exceeded")) {
		t.Fatal("transient network errors must remain retryable")
	}
	if isDeterministicStopRejection(&binancecommon.APIError{Code: -2010, Message: "insufficient balance"}) {
		t.Fatal("other Binance API errors must not all be terminal")
	}
}

func TestGuardRejectBackoffProgression(t *testing.T) {
	cases := []struct {
		count int
		want  time.Duration
	}{
		{1, 5 * time.Minute},
		{2, 10 * time.Minute},
		{3, 20 * time.Minute},
		{4, 30 * time.Minute},
		{5, 30 * time.Minute},
		{99, 30 * time.Minute},
	}
	for _, tc := range cases {
		if got := guardRejectBackoff(tc.count); got != tc.want {
			t.Errorf("guardRejectBackoff(%d) = %v, want %v", tc.count, got, tc.want)
		}
	}
}

func TestMarkGuardBackoffAndClear(t *testing.T) {
	at := &AutoTrader{
		breakevenGuards: map[string]*breakevenGuard{
			"ETHUSDT_short": {
				Symbol:           "ETHUSDT",
				Side:             "short",
				Done:             true,
				TrailingInFlight: true,
			},
		},
	}
	key := "ETHUSDT_short"

	before := time.Now()
	if d := at.markGuardBackoff(key, errors.New("code=-1111")); d != 5*time.Minute {
		t.Fatalf("first backoff = %v, want 5m", d)
	}
	g := at.breakevenGuards[key]
	if g.RejectCount != 1 {
		t.Fatalf("RejectCount = %d, want 1", g.RejectCount)
	}
	if g.Done != true {
		t.Fatal("backoff must not flip Done")
	}
	if g.TrailingInFlight != false {
		t.Fatal("backoff must clear TrailingInFlight")
	}
	if g.RetryAfter.Before(before.Add(5*time.Minute-time.Second)) || g.RetryAfter.After(time.Now().Add(5*time.Minute+time.Second)) {
		t.Fatalf("RetryAfter %v not ~5m out", g.RetryAfter)
	}

	if d := at.markGuardBackoff(key, errors.New("code=-1111")); d != 10*time.Minute {
		t.Fatalf("second backoff = %v, want 10m", d)
	}
	if at.breakevenGuards[key].RejectCount != 2 {
		t.Fatalf("RejectCount = %d, want 2", at.breakevenGuards[key].RejectCount)
	}

	at.clearGuardBackoff(key)
	g = at.breakevenGuards[key]
	if g.RejectCount != 0 || !g.RetryAfter.IsZero() || g.RejectReason != "" {
		t.Fatalf("clearGuardBackoff did not reset state: %+v", g)
	}
	if !g.Done {
		t.Fatal("clearGuardBackoff must preserve Done")
	}

	if d := at.markGuardBackoff("missing_key", errors.New("x")); d != 0 {
		t.Fatalf("missing guard backoff = %v, want 0", d)
	}
}
