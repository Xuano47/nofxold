package kernel

import (
	"testing"
)

// TestLeverageFallback tests automatic correction when leverage exceeds limit
func TestLeverageFallback(t *testing.T) {
	tests := []struct {
		name          string
		decision      Decision
		accountEquity float64
		maxLeverage   int
		maxPosRatio   float64
		wantLeverage  int // Expected leverage after correction
		wantError     bool
	}{
		{
			name: "Leverage exceeded - auto-correct to limit",
			decision: Decision{
				Symbol:          "SOLUSDT",
				Action:          "open_long",
				Leverage:        20, // Exceeds limit
				PositionSizeUSD: 100,
				StopLoss:        50,
				TakeProfit:      200,
			},
			accountEquity: 100,
			maxLeverage:   5, // Limit 5x
			maxPosRatio:   2.0,
			wantLeverage:  5, // Should be corrected to 5
			wantError:     false,
		},
		{
			name: "BTC leverage exceeded - auto-correct to limit",
			decision: Decision{
				Symbol:          "BTCUSDT",
				Action:          "open_long",
				Leverage:        20, // Exceeds limit
				PositionSizeUSD: 500,
				StopLoss:        90000,
				TakeProfit:      110000,
			},
			accountEquity: 100,
			maxLeverage:   10, // Limit 10x
			maxPosRatio:   10.0,
			wantLeverage:  10, // Should be corrected to 10
			wantError:     false,
		},
		{
			name: "Leverage within limit - no correction",
			decision: Decision{
				Symbol:          "ETHUSDT",
				Action:          "open_short",
				Leverage:        5, // Not exceeded
				PositionSizeUSD: 500,
				StopLoss:        4000,
				TakeProfit:      3000,
			},
			accountEquity: 100,
			maxLeverage:   10,
			maxPosRatio:   10.0,
			wantLeverage:  5, // Stays unchanged
			wantError:     false,
		},
		{
			name: "Leverage is 0 - should error",
			decision: Decision{
				Symbol:          "SOLUSDT",
				Action:          "open_long",
				Leverage:        0, // Invalid
				PositionSizeUSD: 100,
				StopLoss:        50,
				TakeProfit:      200,
			},
			accountEquity: 100,
			maxLeverage:   5,
			maxPosRatio:   2.0,
			wantLeverage:  0,
			wantError:     true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := validateDecision(&tt.decision, tt.accountEquity, tt.maxLeverage, tt.maxPosRatio)

			// Check error status
			if (err != nil) != tt.wantError {
				t.Errorf("validateDecision() error = %v, wantError %v", err, tt.wantError)
				return
			}

			// If shouldn't error, check if leverage was correctly corrected
			if !tt.wantError && tt.decision.Leverage != tt.wantLeverage {
				t.Errorf("Leverage not corrected: got %d, want %d", tt.decision.Leverage, tt.wantLeverage)
			}
		})
	}
}

// TestUpdateStopLossValidation verifies the update_stop_loss action passes
// validation when at least one protective parameter is provided: an absolute
// stop/take-profit price or native trailing-stop activation/callback fields.
func TestUpdateStopLossValidation(t *testing.T) {
	tests := []struct {
		name      string
		decision  Decision
		wantError bool
	}{
		{
			name:      "stop loss only - valid",
			decision:  Decision{Symbol: "ZECUSDT", Action: "update_stop_loss", StopLoss: 1390},
			wantError: false,
		},
		{
			name:      "take profit only - valid",
			decision:  Decision{Symbol: "ZECUSDT", Action: "update_stop_loss", TakeProfit: 1358},
			wantError: false,
		},
		{
			name:      "both prices - valid",
			decision:  Decision{Symbol: "ZECUSDT", Action: "update_stop_loss", StopLoss: 1390, TakeProfit: 1358},
			wantError: false,
		},
		{
			name:      "activation price only - valid (native trailing arm)",
			decision:  Decision{Symbol: "ZECUSDT", Action: "update_stop_loss", ActivationPrice: 1450},
			wantError: false,
		},
		{
			name:      "callback ratio only - valid (tighten trailing)",
			decision:  Decision{Symbol: "ZECUSDT", Action: "update_stop_loss", CallbackRatio: 0.01},
			wantError: false,
		},
		{
			name:      "activation and callback - valid",
			decision:  Decision{Symbol: "ZECUSDT", Action: "update_stop_loss", ActivationPrice: 1450, CallbackRatio: 0.01},
			wantError: false,
		},
		{
			name:      "no protective fields - rejected",
			decision:  Decision{Symbol: "ZECUSDT", Action: "update_stop_loss"},
			wantError: true,
		},
		{
			name:      "unknown action - rejected",
			decision:  Decision{Symbol: "ZECUSDT", Action: "move_stop", StopLoss: 1390},
			wantError: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := validateDecision(&tt.decision, 100, 10, 1.5)
			if (err != nil) != tt.wantError {
				t.Errorf("validateDecision() error = %v, wantError %v", err, tt.wantError)
			}
		})
	}
}

func TestAddPositionValidation(t *testing.T) {
	tests := []struct {
		name         string
		decision     Decision
		wantLeverage int
		wantError    bool
	}{
		{
			name:         "valid add_long without SL/TP or leverage",
			decision:     Decision{Symbol: "SOLUSDT", Action: "add_long", PositionSizeUSD: 50},
			wantLeverage: 0,
			wantError:    false,
		},
		{
			name:         "valid add_short with SL/TP and leverage clamped",
			decision:     Decision{Symbol: "BTCUSDT", Action: "add_short", PositionSizeUSD: 80, Leverage: 25, StopLoss: 96000, TakeProfit: 90000},
			wantLeverage: 10,
			wantError:    false,
		},
		{
			name:      "add_long below general minimum",
			decision:  Decision{Symbol: "SOLUSDT", Action: "add_long", PositionSizeUSD: 8},
			wantError: true,
		},
		{
			name:      "add_long BTC below 60 USDT minimum",
			decision:  Decision{Symbol: "BTCUSDT", Action: "add_long", PositionSizeUSD: 40},
			wantError: true,
		},
		{
			name:      "add_long exceeds single coin limit",
			decision:  Decision{Symbol: "SOLUSDT", Action: "add_long", PositionSizeUSD: 200},
			wantError: true,
		},
		{
			name:      "add_long inverted SL/TP",
			decision:  Decision{Symbol: "SOLUSDT", Action: "add_long", PositionSizeUSD: 50, StopLoss: 150, TakeProfit: 120},
			wantError: true,
		},
		{
			name:      "add_short inverted SL/TP",
			decision:  Decision{Symbol: "SOLUSDT", Action: "add_short", PositionSizeUSD: 50, StopLoss: 100, TakeProfit: 130},
			wantError: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := validateDecision(&tt.decision, 100, 10, 1.5)
			if (err != nil) != tt.wantError {
				t.Errorf("validateDecision() error = %v, wantError %v", err, tt.wantError)
				return
			}
			if !tt.wantError && tt.wantLeverage > 0 && tt.decision.Leverage != tt.wantLeverage {
				t.Errorf("got leverage %d, want %d", tt.decision.Leverage, tt.wantLeverage)
			}
		})
	}
}

func TestReducePositionValidation(t *testing.T) {
	tests := []struct {
		name      string
		decision  Decision
		wantPct   float64
		wantError bool
	}{
		{
			name:      "valid reduce_long 0.5 with breakeven SL",
			decision:  Decision{Symbol: "SOLUSDT", Action: "reduce_long", ClosePct: 0.5, StopLoss: 100},
			wantPct:   0.5,
			wantError: false,
		},
		{
			name:      "normalizes 50 percent to 0.5",
			decision:  Decision{Symbol: "SOLUSDT", Action: "reduce_short", ClosePct: 50, StopLoss: 105, TakeProfit: 90},
			wantPct:   0.5,
			wantError: false,
		},
		{
			name:      "zero close_pct rejected",
			decision:  Decision{Symbol: "SOLUSDT", Action: "reduce_long", ClosePct: 0},
			wantError: true,
		},
		{
			name:      "100% close_pct rejected (must use close_*)",
			decision:  Decision{Symbol: "SOLUSDT", Action: "reduce_long", ClosePct: 1.0},
			wantError: true,
		},
		{
			name:      "too small 0.01 rejected",
			decision:  Decision{Symbol: "SOLUSDT", Action: "reduce_long", ClosePct: 0.01},
			wantError: true,
		},
		{
			name:      "0.99 rejected",
			decision:  Decision{Symbol: "SOLUSDT", Action: "reduce_short", ClosePct: 0.99},
			wantError: true,
		},
		{
			name:      "inverted SL/TP on reduce_long rejected",
			decision:  Decision{Symbol: "SOLUSDT", Action: "reduce_long", ClosePct: 0.5, StopLoss: 120, TakeProfit: 100},
			wantError: true,
		},
		{
			name:      "inverted SL/TP on reduce_short rejected",
			decision:  Decision{Symbol: "SOLUSDT", Action: "reduce_short", ClosePct: 0.5, StopLoss: 90, TakeProfit: 110},
			wantError: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := validateDecision(&tt.decision, 100, 10, 1.5)
			if (err != nil) != tt.wantError {
				t.Errorf("validateDecision() error = %v, wantError %v", err, tt.wantError)
				return
			}
			if !tt.wantError && tt.decision.ClosePct != tt.wantPct {
				t.Errorf("got ClosePct %v, want %v", tt.decision.ClosePct, tt.wantPct)
			}
		})
	}
}

// contains checks if string contains substring (helper function)
func contains(s, substr string) bool {
	return len(s) >= len(substr) && (s == substr || len(substr) == 0 ||
		(len(s) > 0 && len(substr) > 0 && stringContains(s, substr)))
}

func stringContains(s, substr string) bool {
	for i := 0; i <= len(s)-len(substr); i++ {
		if s[i:i+len(substr)] == substr {
			return true
		}
	}
	return false
}
