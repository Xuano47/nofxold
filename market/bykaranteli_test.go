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
