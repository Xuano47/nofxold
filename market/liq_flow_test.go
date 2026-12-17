package market

import (
	"math"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestLiqFlow_ExchangeParsersAndUnits(t *testing.T) {
	// 1. Binance forceOrder: SELL => Long liquidated
	bnMsg := []byte(`{"e":"forceOrder","o":{"s":"BTCUSDT","S":"SELL","ap":"50000","z":"0.5","T":1797510000000}}`)
	sym, isLong, usd, _, ok := parseBinanceForceOrder(bnMsg)
	if !ok || sym != "BTCUSDT" || !isLong || math.Abs(usd-25000.0) > 1e-6 {
		t.Fatalf("unexpected Binance parse: sym=%s isLong=%v usd=%.2f ok=%v", sym, isLong, usd, ok)
	}

	// 2. OKX liquidation-orders: sz * ctVal * bkPx, canonicalize 1000PEPEUSDT
	okxMsg := []byte(`{"arg":{"channel":"liquidation-orders"},"data":[{"instId":"PEPE-USDT-SWAP","details":[{"bkPx":"0.00001","posSide":"short","side":"buy","sz":"100","ts":"1797510000000"}]}]}`)
	okxCt := map[string]float64{"PEPE-USDT-SWAP": 10000000}
	bnPerps := map[string]float64{"1000PEPEUSDT": 0.0001}
	okxEv := parseOKXLiqEvents(okxMsg, okxCt, bnPerps)
	if len(okxEv) != 1 || okxEv[0].symbol != "1000PEPEUSDT" || okxEv[0].isLong || math.Abs(okxEv[0].usd-10000.0) > 1e-4 {
		t.Fatalf("unexpected OKX parse: %+v", okxEv)
	}

	// 3. Bybit allLiquidation: "Buy" => Long liquidated, "Sell" => Short liquidated
	bybMsg := []byte(`{"topic":"allLiquidation.ETHUSDT","data":[{"T":1797510000000,"s":"ETHUSDT","S":"Buy","v":"2.0","p":"2500"},{"T":1797510001000,"s":"ETHUSDT","S":"Sell","v":"1.0","p":"2600"}]}`)
	bybEv := parseBybitLiqEvents(bybMsg)
	if len(bybEv) != 2 || !bybEv[0].isLong || math.Abs(bybEv[0].usd-5000.0) > 1e-6 || bybEv[1].isLong || math.Abs(bybEv[1].usd-2600.0) > 1e-6 {
		t.Fatalf("unexpected Bybit parse: %+v", bybEv)
	}
}

func TestLiqFlow_WindowAggregationPersistenceAndFormatting(t *testing.T) {
	now := time.Date(2026, 12, 17, 12, 0, 0, 0, time.UTC)
	stateFile := filepath.Join(t.TempDir(), "liq_state.json")
	store := newLiqFlowStore(stateFile)

	store.record("BTCUSDT", true, 1_000_000, now.Add(-10*time.Minute))   // in 1h, 4h, 24h
	store.record("BTCUSDT", false, 4_000_000, now.Add(-20*time.Minute))  // in 1h, 4h, 24h
	store.record("BTCUSDT", true, 2_000_000, now.Add(-2*time.Hour))      // in 4h, 24h
	store.record("BTCUSDT", false, 10_000_000, now.Add(-12*time.Hour))   // in 24h only
	store.record("BTCUSDT", true, 99_000_000, now.Add(-30*time.Hour))    // expired (>24h)

	if err := store.saveToDisk(now); err != nil {
		t.Fatalf("saveToDisk failed: %v", err)
	}

	reloaded := newLiqFlowStore(stateFile)
	if err := reloaded.loadFromDisk(now); err != nil {
		t.Fatalf("loadFromDisk failed: %v", err)
	}
	w1, w4, w24, cov := reloaded.aggregate("BTCUSDT", now)
	if cov != 4 {
		t.Fatalf("expected 4 distinct non-expired seen minutes, got %d", cov)
	}
	if math.Abs(w1.LongUSD-1_000_000) > 1 || math.Abs(w1.ShortUSD-4_000_000) > 1 {
		t.Fatalf("unexpected 1h window: %+v", w1)
	}
	if math.Abs(w4.LongUSD-3_000_000) > 1 || math.Abs(w4.ShortUSD-4_000_000) > 1 {
		t.Fatalf("unexpected 4h window: %+v", w4)
	}
	if math.Abs(w24.LongUSD-3_000_000) > 1 || math.Abs(w24.ShortUSD-14_000_000) > 1 {
		t.Fatalf("unexpected 24h window (30h old bar must be pruned): %+v", w24)
	}

	// Formatting: <1h warming (31m) omits 1h/4h/24h duplicates
	sWarm := FormatLiqFlowPrompt(&LiqFlowSnapshot{
		Symbol:      "BTCUSDT",
		Sources:     []string{"BN", "OKX", "BYB"},
		CoverageMin: 31,
		W1h:         LiqFlowWindow{LongUSD: 229_400, LongEvents: 44},
		W4h:         LiqFlowWindow{LongUSD: 229_400, LongEvents: 44},
		W24h:        LiqFlowWindow{LongUSD: 229_400, LongEvents: 44},
	})
	if sWarm != "Liq Flow (BN+OKX+BYB, cov 31m): 31m L $229.4K (44) vs S $0.0 (0) [100% L] (1h/4h/24h warming)" {
		t.Fatalf("unexpected <1h warming prompt:\n%s", sWarm)
	}

	// Formatting: 100m coverage preserves minutes so 1h vs partial(1h40m) is unambiguous
	s100m := FormatLiqFlowPrompt(&LiqFlowSnapshot{
		Symbol:      "BTCUSDT",
		Sources:     []string{"BN", "OKX", "BYB"},
		CoverageMin: 100,
		W1h:         LiqFlowWindow{LongUSD: 1_100_000, LongEvents: 95},
		W4h:         LiqFlowWindow{LongUSD: 1_500_000, LongEvents: 120},
		W24h:        LiqFlowWindow{LongUSD: 1_500_000, LongEvents: 120},
	})
	if s100m != "Liq Flow (BN+OKX+BYB, cov 1h40m): 1h L $1.1M (95) vs S $0.0 (0) [100% L] | partial(1h40m): L $1.5M / S $0.0 (4h/24h warming)" {
		t.Fatalf("unexpected 100m warming prompt:\n%s", s100m)
	}

	// Formatting: 6h coverage marks 24h as partial
	s6h := FormatLiqFlowPrompt(&LiqFlowSnapshot{
		Symbol:      "BTCUSDT",
		Sources:     []string{"BN", "OKX", "BYB"},
		CoverageMin: 360,
		W1h:         w1,
		W4h:         w4,
		W24h:        w24,
	})
	if !strings.Contains(s6h, "Liq Flow (BN+OKX+BYB, cov 6h): 1h L $1.0M (1) vs S $4.0M (1) [80% S] | 4h: L $3.0M / S $4.0M | 24h(partial 6h): L $3.0M / S $14.0M") {
		t.Fatalf("unexpected 6h partial prompt:\n%s", s6h)
	}

	// Formatting: full 24h coverage omits partial tag
	s24h := FormatLiqFlowPrompt(&LiqFlowSnapshot{
		Symbol:      "BTCUSDT",
		Sources:     []string{"BN", "OKX", "BYB"},
		CoverageMin: 1440,
		W1h:         w1,
		W4h:         w4,
		W24h:        w24,
	})
	if !strings.Contains(s24h, "Liq Flow (BN+OKX+BYB, cov 24h): 1h L $1.0M (1) vs S $4.0M (1) [80% S] | 4h: L $3.0M / S $4.0M | 24h: L $3.0M / S $14.0M") {
		t.Fatalf("unexpected 24h full prompt:\n%s", s24h)
	}

	// Formatting: BN-only zero events
	sBN := FormatLiqFlowPrompt(&LiqFlowSnapshot{
		Symbol:       "MYXUSDT",
		Sources:      []string{"BN"},
		BNOnlySample: true,
		CoverageMin:  45,
	})
	if sBN != "Liq Flow (BN-only sampled, cov 45m): 0 recorded" {
		t.Fatalf("unexpected BN-only zero prompt: %q", sBN)
	}
}
