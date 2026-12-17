package market

import (
	"strings"
	"testing"
	"time"
)

func TestNormalizeLiqMapSymbol(t *testing.T) {
	tests := []struct {
		input    string
		expected string
	}{
		{"BTCUSDT", "BTC"},
		{"BTC", "BTC"},
		{"eth-usdt", "ETH"},
		{"sol/usdt", "SOL"},
		{"DOGE_USDT", "DOGE"},
		{"ADAUSD", "ADA"},
	}

	for _, tt := range tests {
		res := NormalizeLiqMapSymbol(tt.input)
		if res != tt.expected {
			t.Errorf("NormalizeLiqMapSymbol(%q) = %q, expected %q", tt.input, res, tt.expected)
		}
	}
}

func TestFormatLiquidationMapPrompt(t *testing.T) {
	liq := &LiquidationMapData{
		Symbol:            "BTCUSDT",
		BiasLabel:         "Short squeeze risk", // should not be included in output prompt
		LongTotalUSD:      863_712_000,
		ShortTotalUSD:     1_024_580_000,
		NearestAbovePrice: 83005.75,
		NearestAboveDist:  0.19,
		NearestBelowPrice: 82381.94,
		NearestBelowDist:  -0.56,
		MaxShortPoolUSD:   142_200_000,
		MaxShortPoolPrice: 85456.58,
		MaxShortPoolDist:  3.15,
		MaxLongPoolUSD:    98_500_000,
		MaxLongPoolPrice:  81200.00,
		MaxLongPoolDist:   -2.10,
	}

	output := FormatLiquidationMapPrompt(liq)

	// 1. Must NOT contain subjective "Risk Bias"
	if strings.Contains(output, "Risk Bias") {
		t.Errorf("Output should not contain 'Risk Bias', got:\n%s", output)
	}
	if strings.Contains(output, "Short squeeze risk") {
		t.Errorf("Output should not contain 'Short squeeze risk', got:\n%s", output)
	}

	// 2. Must contain pure objective facts
	if !strings.Contains(output, "Total Volume: Long $863.7M vs Short $1.0B") {
		t.Errorf("Expected Total Volume with compact USD amounts, got:\n%s", output)
	}
	if !strings.Contains(output, "Nearest Liquidation Bands: Above 83005.75 (+0.19%), Below 82381.94 (-0.56%)") {
		t.Errorf("Expected Nearest Liquidation Bands, got:\n%s", output)
	}
	if !strings.Contains(output, "Short Liquidation Pool: 85456.58 (+3.15%, ~$142.2M)") {
		t.Errorf("Expected Short Liquidation Pool, got:\n%s", output)
	}
	if !strings.Contains(output, "Long Liquidation Pool:  81200.00 (-2.10%, ~$98.5M)") {
		t.Errorf("Expected Long Liquidation Pool, got:\n%s", output)
	}
}

func TestLiquidationMapCacheAndStale(t *testing.T) {
	norm := "TESTBTC"
	testData := &LiquidationMapData{
		Symbol:       "TESTBTC",
		LongTotalUSD: 1000,
	}

	// Set cache entry
	liqCacheMutex.Lock()
	liqCache[norm] = &liqCacheEntry{
		data:      testData,
		updatedAt: time.Now(),
	}
	liqCacheMutex.Unlock()

	// Calling GetLiquidationMap with valid cache should return cached data immediately
	res := GetLiquidationMap("TESTBTC", "test_key")
	if res == nil || res.LongTotalUSD != 1000 {
		t.Errorf("Expected cached data, got: %v", res)
	}

	// Clean up
	liqCacheMutex.Lock()
	delete(liqCache, norm)
	liqCacheMutex.Unlock()
}

func TestFormatLiquidationMapPromptAtPrice_BreachedAndLiveDistances(t *testing.T) {
	// Reproduce the exact scenario: snapshot at ~44058 had Below band at 43936.58,
	// then spot dropped to 43883.6 (breaching Below band).
	liq := &LiquidationMapData{
		Symbol:            "BTCUSDT",
		SnapshotPrice:     44058.0,
		AsOfUTC:           "14:20 UTC",
		LongTotalUSD:      500_000_000,
		ShortTotalUSD:     600_000_000,
		NearestAbovePrice: 44179.42,
		NearestAboveDist:  0.28,
		NearestBelowPrice: 43936.58,
		NearestBelowDist:  -0.28,
		MaxShortPoolPrice: 45000.00,
		MaxShortPoolDist:  2.14,
		MaxShortPoolUSD:   120_000_000,
		MaxLongPoolPrice:  43900.00, // also breached at 43883.6
		MaxLongPoolDist:   -0.36,
		MaxLongPoolUSD:    141_000_000,
	}

	output := FormatLiquidationMapPromptAtPrice(liq, 43883.6)

	if !strings.Contains(output, "24H Liquidation Map (ByKaranteli, as of 14:20 UTC, ref 43883.60):") {
		t.Errorf("Expected as_of + live ref header, got:\n%s", output)
	}
	if !strings.Contains(output, "Above 44179.42 (+0.67%)") {
		t.Errorf("Expected live Above distance (+0.67%%), got:\n%s", output)
	}
	if !strings.Contains(output, "Below breached (43936.58) (+0.12%)") {
		t.Errorf("Expected Below breached marker with live distance (+0.12%%), got:\n%s", output)
	}
	if strings.Contains(output, "Below 43936.58") {
		t.Errorf("Must NOT emit stale 'Below 43936.58' when price <= 43936.58, got:\n%s", output)
	}
	if !strings.Contains(output, "Long Liquidation Pool:  43900.00 (+0.04%, ~$141.0M) [breached]") {
		t.Errorf("Expected breached Long Liquidation Pool tag, got:\n%s", output)
	}
}

func TestShouldRefreshLiqCache_DriftAndBreachCooldown(t *testing.T) {
	now := time.Now()
	entry := &liqCacheEntry{
		updatedAt: now.Add(-3 * time.Minute),
		data: &LiquidationMapData{
			SnapshotPrice:     44058.0,
			NearestAbovePrice: 44179.42,
			NearestBelowPrice: 43936.58,
		},
	}

	// Within cooldown (< 2m), even a big drift or breach does not force refresh.
	freshEntry := &liqCacheEntry{
		updatedAt: now.Add(-30 * time.Second),
		data:      entry.data,
	}
	if shouldRefreshLiqCache(freshEntry, 43000.0, now) {
		t.Errorf("Expected false within 2m cooldown")
	}

	// After cooldown: price inside bands and < 1% drift stays cached.
	if shouldRefreshLiqCache(entry, 44050.0, now) {
		t.Errorf("Expected false when inside bands with <1%% drift")
	}

	// After cooldown: >= 1% drift forces refresh.
	if !shouldRefreshLiqCache(entry, 44510.0, now) {
		t.Errorf("Expected true when drift >= 1%% after cooldown")
	}

	// After cooldown: breaching NearestBelowPrice forces refresh even with < 1% drift.
	if !shouldRefreshLiqCache(entry, 43883.6, now) {
		t.Errorf("Expected true when NearestBelowPrice is breached after cooldown")
	}

	// After cooldown: breaching NearestAbovePrice forces refresh even with < 1% drift.
	if !shouldRefreshLiqCache(entry, 44180.0, now) {
		t.Errorf("Expected true when NearestAbovePrice is breached after cooldown")
	}
}

func TestFormatLiquidationMapPromptAtPrice_DensityDistribution(t *testing.T) {
	liq := &LiquidationMapData{
		Symbol:        "BTCUSDT",
		SnapshotPrice: 45759.0,
		LongTotalUSD:  400_000_000,
		ShortTotalUSD: 300_000_000,
		Levels: []LiquidationLevel{
			// Above currentPrice (46000)
			{Price: 45800, Side: "short", NotionalUSD: 90_000_000},  // breached at 46000 => excluded from Above Density
			{Price: 46100, Side: "short", NotionalUSD: 1_000_000},   // <1.5% dust of remaining short notional (400M) => skipped
			{Price: 46200, Side: "short", NotionalUSD: 100_000_000}, // first significant above (25% cum)
			{Price: 46500, Side: "short", NotionalUSD: 200_000_000}, // second (75% cum)
			{Price: 47000, Side: "short", NotionalUSD: 99_000_000},  // third (100% cum)
			// Below currentPrice (46000)
			{Price: 45900, Side: "long", NotionalUSD: 50_000_000},  // nearest below (25% cum)
			{Price: 45500, Side: "long", NotionalUSD: 150_000_000}, // second (100% cum)
		},
	}

	out := FormatLiquidationMapPromptAtPrice(liq, 46000.0)
	if strings.Contains(out, "45800.00") {
		t.Fatalf("breached level 45800 should not appear in Above Density:\n%s", out)
	}
	if strings.Contains(out, "46100.00") {
		t.Fatalf("dust level 46100 (<1.5%%) should be skipped when >=3 significant bands exist:\n%s", out)
	}
	if !strings.Contains(out, "Above Density (Short Liqs): 46200.00 (+0.43%, $100.0M, cum 25%) | 46500.00 (+1.09%, $200.0M, cum 75%) | 47000.00 (+2.17%, $99.0M, cum 100%)") {
		t.Fatalf("unexpected Above Density output:\n%s", out)
	}
	if !strings.Contains(out, "Below Density (Long Liqs):  45900.00 (-0.22%, $50.0M, cum 25%) | 45500.00 (-1.09%, $150.0M, cum 100%)") {
		t.Fatalf("unexpected Below Density output:\n%s", out)
	}
}
