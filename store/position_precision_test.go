package store

import (
	"path/filepath"
	"testing"
	"time"
)

func TestPositionBuilder_SmallBTC_0002PartialClose(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "test_small_btc.db")
	st, err := New(dbPath)
	if err != nil {
		t.Fatalf("failed to create store: %v", err)
	}

	traderID := "trader_small_btc"
	pb := NewPositionBuilder(st.Position())
	now := time.Now().UTC().UnixMilli()

	// Open 0.0002 BTC LONG @ 45000, fee=0.01
	if err := pb.ProcessTrade(traderID, "ex1", "bitget", "BTCUSDT", "LONG", "open_long", 0.0002, 45000, 0.01, 0, now, "t1"); err != nil {
		t.Fatalf("open_long failed: %v", err)
	}

	// Partial close 0.0001 BTC @ 46000, pnl=+0.10, fee=0.005 -> remaining must stay OPEN at 0.0001
	if err := pb.ProcessTrade(traderID, "ex1", "bitget", "BTCUSDT", "LONG", "close_long", 0.0001, 46000, 0.005, 0.10, now+1000, "t2"); err != nil {
		t.Fatalf("first partial close failed: %v", err)
	}

	openPos, err := st.Position().GetOpenPositionBySymbol(traderID, "BTCUSDT", "LONG")
	if err != nil || openPos == nil {
		t.Fatalf("expected 0.0001 BTC position to remain OPEN after partial close, got=%+v err=%v", openPos, err)
	}
	if openPos.Quantity != 0.0001 {
		t.Fatalf("expected remaining Quantity=0.0001, got %.8f", openPos.Quantity)
	}

	// Final close remaining 0.0001 BTC @ 47000, pnl=+0.20, fee=0.005
	if err := pb.ProcessTrade(traderID, "ex1", "bitget", "BTCUSDT", "LONG", "close_long", 0.0001, 47000, 0.005, 0.20, now+2000, "t3"); err != nil {
		t.Fatalf("second close failed: %v", err)
	}

	openAfter, err := st.Position().GetOpenPositions(traderID)
	if err != nil || len(openAfter) != 0 {
		t.Fatalf("expected 0 open positions after full close, got=%+v err=%v", openAfter, err)
	}
	closed, err := st.Position().GetClosedPositions(traderID, 10)
	if err != nil || len(closed) != 1 {
		t.Fatalf("expected 1 closed position, got=%+v err=%v", closed, err)
	}
	if closed[0].RealizedPnL < 0.299 || closed[0].RealizedPnL > 0.301 {
		t.Fatalf("expected combined RealizedPnL=0.30, got %.8f", closed[0].RealizedPnL)
	}
	if closed[0].Fee < 0.0199 || closed[0].Fee > 0.0201 {
		t.Fatalf("expected combined Fee=0.02, got %.8f", closed[0].Fee)
	}
}
