package store

import (
	"path/filepath"
	"testing"
	"time"
)

func TestPositionStats_NetPnLAndWinRate(t *testing.T) {
	// Initialize a temporary sqlite database
	dbPath := filepath.Join(t.TempDir(), "test_stats.db")
	st, err := New(dbPath)
	if err != nil {
		t.Fatalf("failed to create store: %v", err)
	}

	traderID := "test_trader_stats"
	posStore := st.Position()

	now := time.Now().UTC().UnixMilli()

	// Position 1: Real Win
	// Entry: 100, Exit: 105, Gross: +5, Fee: 1 => Net: +4 (>0: WIN)
	pos1 := &TraderPosition{
		TraderID:     traderID,
		Symbol:       "BTCUSDT",
		Side:         "LONG",
		Quantity:     1,
		EntryPrice:   100,
		ExitPrice:    105,
		RealizedPnL:  5.0,
		Fee:          1.0,
		Status:       "CLOSED",
		EntryTime:    now - 3600000,
		ExitTime:     now - 3000000,
	}

	// Position 2: Fake Win (Gross > 0, but Net < 0 due to fees)
	// Entry: 100, Exit: 101, Gross: +1, Fee: 2.5 => Net: -1.5 (<0: LOSS!)
	pos2 := &TraderPosition{
		TraderID:     traderID,
		Symbol:       "ETHUSDT",
		Side:         "LONG",
		Quantity:     1,
		EntryPrice:   100,
		ExitPrice:    101,
		RealizedPnL:  1.0,
		Fee:          2.5,
		Status:       "CLOSED",
		EntryTime:    now - 2500000,
		ExitTime:     now - 2000000,
	}

	// Position 3: Real Loss
	// Entry: 100, Exit: 95, Gross: -5, Fee: 0.5 => Net: -5.5 (<0: LOSS)
	pos3 := &TraderPosition{
		TraderID:     traderID,
		Symbol:       "BTCUSDT",
		Side:         "SHORT",
		Quantity:     1,
		EntryPrice:   100,
		ExitPrice:    105,
		RealizedPnL:  -5.0,
		Fee:          0.5,
		Status:       "CLOSED",
		EntryTime:    now - 1500000,
		ExitTime:     now - 1000000,
	}

	for _, p := range []*TraderPosition{pos1, pos2, pos3} {
		if err := st.gdb.Create(p).Error; err != nil {
			t.Fatalf("failed to insert position: %v", err)
		}
	}

	// Test GetPositionStats
	statsMap, err := posStore.GetPositionStats(traderID)
	if err != nil {
		t.Fatalf("GetPositionStats failed: %v", err)
	}

	if total := statsMap["total_trades"].(int); total != 3 {
		t.Errorf("expected total_trades=3, got %d", total)
	}
	// Crucial test: Win count must be 1, NOT 2 (because pos2 is net loss)
	if wins := statsMap["win_trades"].(int); wins != 1 {
		t.Errorf("expected win_trades=1 (net profit > 0), got %d", wins)
	}
	expectedNetPnL := (5.0 + 1.0 - 5.0) - (1.0 + 2.5 + 0.5) // 1.0 - 4.0 = -3.0
	if netPnL := statsMap["net_pnl"].(float64); netPnL != expectedNetPnL {
		t.Errorf("expected net_pnl=%.2f, got %.2f", expectedNetPnL, netPnL)
	}

	// Test GetFullStats
	fullStats, err := posStore.GetFullStats(traderID)
	if err != nil {
		t.Fatalf("GetFullStats failed: %v", err)
	}

	if fullStats.TotalTrades != 3 {
		t.Errorf("expected fullStats.TotalTrades=3, got %d", fullStats.TotalTrades)
	}
	if fullStats.WinTrades != 1 {
		t.Errorf("expected fullStats.WinTrades=1, got %d", fullStats.WinTrades)
	}
	if fullStats.LossTrades != 2 {
		t.Errorf("expected fullStats.LossTrades=2, got %d", fullStats.LossTrades)
	}
	expectedWinRate := (1.0 / 3.0) * 100.0
	if fullStats.WinRate < expectedWinRate-0.01 || fullStats.WinRate > expectedWinRate+0.01 {
		t.Errorf("expected WinRate=%.2f%%, got %.2f%%", expectedWinRate, fullStats.WinRate)
	}
	if fullStats.TotalPnL != 1.0 { // Gross: 5 + 1 - 5 = 1.0
		t.Errorf("expected TotalPnL(Gross)=1.0, got %.2f", fullStats.TotalPnL)
	}
	if fullStats.TotalFee != 4.0 { // Fee: 1 + 2.5 + 0.5 = 4.0
		t.Errorf("expected TotalFee=4.0, got %.2f", fullStats.TotalFee)
	}
	if fullStats.NetPnL != -3.0 { // Net: 1 - 4 = -3.0
		t.Errorf("expected NetPnL=-3.0, got %.2f", fullStats.NetPnL)
	}
	// AvgWin: only pos1 (net +4) => 4.0
	if fullStats.AvgWin != 4.0 {
		t.Errorf("expected AvgWin=4.0, got %.2f", fullStats.AvgWin)
	}
	// AvgLoss: pos2 (net -1.5) and pos3 (net -5.5) => (1.5 + 5.5) / 2 = 3.5
	if fullStats.AvgLoss != 3.5 {
		t.Errorf("expected AvgLoss=3.5, got %.2f", fullStats.AvgLoss)
	}
	// ProfitFactor: 4.0 / 7.0
	expectedPF := 4.0 / 7.0
	if fullStats.ProfitFactor < expectedPF-0.01 || fullStats.ProfitFactor > expectedPF+0.01 {
		t.Errorf("expected ProfitFactor=%.4f, got %.4f", expectedPF, fullStats.ProfitFactor)
	}

	// Test GetSymbolStats
	symStats, err := posStore.GetSymbolStats(traderID, 10)
	if err != nil {
		t.Fatalf("GetSymbolStats failed: %v", err)
	}
	if len(symStats) != 2 {
		t.Fatalf("expected 2 symbols, got %d", len(symStats))
	}
	// ETH has 1 trade, net -1.5, win_trades=0
	for _, s := range symStats {
		if s.Symbol == "ETHUSDT" {
			if s.WinTrades != 0 {
				t.Errorf("expected ETH WinTrades=0, got %d", s.WinTrades)
			}
			if s.NetPnL != -1.5 {
				t.Errorf("expected ETH NetPnL=-1.5, got %.2f", s.NetPnL)
			}
		}
	}
}
