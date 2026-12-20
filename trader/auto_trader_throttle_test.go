package trader

import (
	"bunnytrade/kernel"
	"bunnytrade/store"
	"testing"
	"time"
)

func TestCloseThrottleReason_MinHoldSwitch(t *testing.T) {
	now := time.Now()
	recentUpdateTime := now.Add(-5 * time.Minute).UnixMilli()

	ctx := &kernel.Context{
		Positions: []kernel.PositionInfo{
			{
				Symbol:           "BTCUSDT",
				Side:             "long",
				UpdateTime:       recentUpdateTime,
				UnrealizedPnLPct: 0.5,
				Leverage:         1,
			},
		},
	}

	closeDecision := kernel.Decision{
		Action: "close_long",
		Symbol: "BTCUSDT",
	}

	t.Run("disabled by default (EnableMinHold=false) allows instant close", func(t *testing.T) {
		at := &AutoTrader{
			config: AutoTraderConfig{
				StrategyConfig: &store.StrategyConfig{
					RiskControl: store.RiskControlConfig{
						EnableMinHold:  false,
						MinHoldMinutes: 15,
					},
				},
			},
		}

		reason := at.closeThrottleReason(closeDecision, ctx)
		if reason != "" {
			t.Fatalf("expected empty reason when min hold is disabled, got: %s", reason)
		}
	})

	t.Run("enabled blocks close before min hold duration", func(t *testing.T) {
		at := &AutoTrader{
			config: AutoTraderConfig{
				StrategyConfig: &store.StrategyConfig{
					RiskControl: store.RiskControlConfig{
						EnableMinHold:  true,
						MinHoldMinutes: 15,
					},
				},
			},
		}

		reason := at.closeThrottleReason(closeDecision, ctx)
		if reason == "" {
			t.Fatalf("expected throttle reason when position held for only 5m, got empty")
		}
	})

	t.Run("enabled allows close after min hold duration", func(t *testing.T) {
		oldUpdateTime := now.Add(-20 * time.Minute).UnixMilli()
		oldCtx := &kernel.Context{
			Positions: []kernel.PositionInfo{
				{
					Symbol:           "BTCUSDT",
					Side:             "long",
					UpdateTime:       oldUpdateTime,
					UnrealizedPnLPct: 0.5,
					Leverage:         1,
				},
			},
		}

		at := &AutoTrader{
			config: AutoTraderConfig{
				StrategyConfig: &store.StrategyConfig{
					RiskControl: store.RiskControlConfig{
						EnableMinHold:  true,
						MinHoldMinutes: 15,
					},
				},
			},
		}

		reason := at.closeThrottleReason(closeDecision, oldCtx)
		if reason != "" {
			t.Fatalf("expected empty reason when position held for 20m, got: %s", reason)
		}
	})

	t.Run("enabled bypasses hold limit if stop-loss threshold hit", func(t *testing.T) {
		slCtx := &kernel.Context{
			Positions: []kernel.PositionInfo{
				{
					Symbol:           "BTCUSDT",
					Side:             "long",
					UpdateTime:       recentUpdateTime,
					UnrealizedPnLPct: -3.5, // <= -3.0%
					Leverage:         1,
				},
			},
		}

		at := &AutoTrader{
			config: AutoTraderConfig{
				StrategyConfig: &store.StrategyConfig{
					RiskControl: store.RiskControlConfig{
						EnableMinHold:  true,
						MinHoldMinutes: 15,
					},
				},
			},
		}

		reason := at.closeThrottleReason(closeDecision, slCtx)
		if reason != "" {
			t.Fatalf("expected bypass for stop-loss <= -3%%, got: %s", reason)
		}
	})
}
