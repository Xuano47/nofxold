package binance

import (
	"testing"

	"bunnytrade/trader/types"
)

func TestBinanceDetermineOrderAction_HedgeBreakevenAndOneWay(t *testing.T) {
	tests := []struct {
		name         string
		side         string
		positionSide string
		realizedPnL  float64
		want         string
	}{
		{"hedge long open", "BUY", "LONG", 0, "open_long"},
		{"hedge long breakeven close", "SELL", "LONG", 0, "close_long"},
		{"hedge long profit close", "SELL", "LONG", 12.5, "close_long"},
		{"hedge short open", "SELL", "SHORT", 0, "open_short"},
		{"hedge short breakeven close", "BUY", "SHORT", 0, "close_short"},
		{"hedge short loss close", "BUY", "SHORT", -3.2, "close_short"},
		{"one-way BOTH close short by pnl", "BUY", "BOTH", -1.0, "close_short"},
		{"one-way BOTH close long by pnl", "SELL", "BOTH", 1.0, "close_long"},
		{"one-way BOTH open long default", "BUY", "BOTH", 0, "open_long"},
		{"one-way BOTH open short default", "SELL", "BOTH", 0, "open_short"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := determineBinanceOrderAction(tt.side, tt.positionSide, tt.realizedPnL); got != tt.want {
				t.Fatalf("determineBinanceOrderAction(%q, %q, %.2f) = %q, want %q",
					tt.side, tt.positionSide, tt.realizedPnL, got, tt.want)
			}
		})
	}
}

func TestBinanceResolveTradeLegs_OneWayShortRoundTripAndFlip(t *testing.T) {
	// 1. Open short in one-way BOTH mode (no open long position, pnl=0)
	legs := resolveBinanceTradeLegs(types.TradeRecord{
		Symbol:       "DOGEUSDT",
		Side:         "SELL",
		PositionSide: "BOTH",
		Quantity:     100,
		Fee:          0.1,
		RealizedPnL:  0,
	}, 0, 0)
	if len(legs) != 1 || legs[0].OrderAction != "open_short" || legs[0].PositionSide != "SHORT" {
		t.Fatalf("expected open_short/SHORT, got %+v", legs)
	}

	// 2. Breakeven close short (openShortQty=100, pnl=0)
	legs = resolveBinanceTradeLegs(types.TradeRecord{
		Symbol:       "DOGEUSDT",
		Side:         "BUY",
		PositionSide: "BOTH",
		Quantity:     100,
		Fee:          0.1,
		RealizedPnL:  0,
	}, 0, 100)
	if len(legs) != 1 || legs[0].OrderAction != "close_short" || legs[0].PositionSide != "SHORT" {
		t.Fatalf("expected close_short/SHORT for breakeven close, got %+v", legs)
	}

	// 3. Orphan close short (no openShortQty in DB, RealizedPnL != 0) must NOT create open_long
	legs = resolveBinanceTradeLegs(types.TradeRecord{
		Symbol:       "DOGEUSDT",
		Side:         "BUY",
		PositionSide: "BOTH",
		Quantity:     50,
		RealizedPnL:  -2.5,
	}, 0, 0)
	if len(legs) != 1 || legs[0].OrderAction != "close_short" || legs[0].PositionSide != "SHORT" {
		t.Fatalf("expected close_short/SHORT for orphan close, got %+v", legs)
	}

	// 4. Flip long -> short: openLongQty=100, SELL 150
	legs = resolveBinanceTradeLegs(types.TradeRecord{
		Symbol:       "SOLUSDT",
		Side:         "SELL",
		PositionSide: "BOTH",
		Quantity:     150,
		Fee:          0.3,
		RealizedPnL:  10,
	}, 100, 0)
	if len(legs) != 2 ||
		legs[0].OrderAction != "close_long" || legs[0].Qty != 100 ||
		legs[1].OrderAction != "open_short" || legs[1].Qty != 50 {
		t.Fatalf("expected close_long(100)+open_short(50), got %+v", legs)
	}
}
