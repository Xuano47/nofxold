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
	if !strings.Contains(output, "Largest Pools: Short 85456.58 (+3.15%, ~$142.2M) | Long 81200.00 (-2.10%, ~$98.5M)") {
		t.Errorf("Expected single-line Largest Pools, got:\n%s", output)
	}

	// 3. Auxiliary-only guard must be present, anchoring ladders must be gone
	if !strings.Contains(output, "[auxiliary magnet reference only, not an entry trigger]") {
		t.Errorf("Expected auxiliary-only guard in header, got:\n%s", output)
	}
	if strings.Contains(output, "Nearest Liquidation Bands") {
		t.Errorf("Nearest bands must not be emitted, got:\n%s", output)
	}
	if strings.Contains(output, "Density") {
		t.Errorf("Density ladder must not be emitted, got:\n%s", output)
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
	// then spot dropped to 43883.6 (breaching Below band AND the Long pool at 43900).
	liq := &LiquidationMapData{
		Symbol:            "BTCUSDT",
		SnapshotPrice:     44058.0,
		AsOfUTC:           "14:20 UTC",
		LongTotalUSD:      500_000_000,
		ShortTotalUSD:     600_000_000,
		MaxShortPoolPrice: 45000.00,
		MaxShortPoolDist:  2.14,
		MaxShortPoolUSD:   120_000_000,
		MaxLongPoolPrice:  43900.00, // breached at 43883.6 (price dropped below it)
		MaxLongPoolDist:   -0.36,
		MaxLongPoolUSD:    141_000_000,
	}

	output := FormatLiquidationMapPromptAtPrice(liq, 43883.6)

	if !strings.Contains(output, "24H Liquidation Map (ByKaranteli, snapshot 14:20 UTC, live ref 43883.60) [auxiliary magnet reference only, not an entry trigger]:") {
		t.Errorf("Expected snapshot + live ref header, got:\n%s", output)
	}
	// Long pool at 43900 lies ABOVE the live ref 43883.6 now: signed distance must be +0.04%,
	// and the tag must state crossing direction (crossed down) to remove the sign/state clash.
	if !strings.Contains(output, "Long 43900.00 (+0.04%, ~$141.0M) [breached: crossed down, not a magnet]") {
		t.Errorf("Expected breached Long pool with crossed-down tag, got:\n%s", output)
	}
	// Short pool at 45000 is untouched by 43883.6: no breached tag, live distance +2.54%.
	if !strings.Contains(output, "Short 45000.00 (+2.54%, ~$120.0M)") {
		t.Errorf("Expected unbreached Short pool with live distance, got:\n%s", output)
	}
	if strings.Contains(output, "[breached]") && !strings.Contains(output, "[breached: crossed") {
		t.Errorf("Bare [breached] tag without crossing direction must not appear, got:\n%s", output)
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

// TestFormatLiquidationMapPromptAtPrice_NoDensityLadder ensures Levels are never rendered.
// The density ladder was removed on purpose: a dense list of precise estimate prices anchors
// the model into writing scripts around every level. Levels are still parsed (for cache
// invalidation / future use) but must stay out of the prompt.
func TestFormatLiquidationMapPromptAtPrice_NoDensityLadder(t *testing.T) {
	liq := &LiquidationMapData{
		Symbol:            "BTCUSDT",
		SnapshotPrice:     45759.0,
		AsOfUTC:           "14:20 UTC",
		LongTotalUSD:      400_000_000,
		ShortTotalUSD:     300_000_000,
		MaxShortPoolPrice: 47000.00,
		MaxShortPoolDist:  2.71,
		MaxShortPoolUSD:   99_000_000,
		MaxLongPoolPrice:  45500.00,
		MaxLongPoolDist:   -0.57,
		MaxLongPoolUSD:    150_000_000,
		Levels: []LiquidationLevel{
			{Price: 46200, Side: "short", NotionalUSD: 100_000_000},
			{Price: 46500, Side: "short", NotionalUSD: 200_000_000},
			{Price: 45900, Side: "long", NotionalUSD: 50_000_000},
			{Price: 45500, Side: "long", NotionalUSD: 150_000_000},
		},
	}

	out := FormatLiquidationMapPromptAtPrice(liq, 46000.0)

	for _, forbidden := range []string{"Above Density", "Below Density", "46200.00", "46500.00", "45900.00", "cum "} {
		if strings.Contains(out, forbidden) {
			t.Errorf("density ladder content %q must not appear in prompt:\n%s", forbidden, out)
		}
	}
	if !strings.Contains(out, "Largest Pools: Short 47000.00 (+2.17%, ~$99.0M) | Long 45500.00 (-1.09%, ~$150.0M)") {
		t.Errorf("expected only largest pools to survive, got:\n%s", out)
	}
}
