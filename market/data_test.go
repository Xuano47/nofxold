package market

import (
	"math"
	"strings"
	"testing"
	"time"
)

// generateTestKlines generates test K-line data
func generateTestKlines(count int) []Kline {
	klines := make([]Kline, count)
	for i := 0; i < count; i++ {
		// Generate simulated price data with some fluctuation
		basePrice := 100.0
		variance := float64(i%10) * 0.5
		open := basePrice + variance
		high := open + 1.0
		low := open - 0.5
		close := open + 0.3
		volume := 1000.0 + float64(i*100)

		klines[i] = Kline{
			OpenTime:  int64(i * 180000), // 3-minute interval
			Open:      open,
			High:      high,
			Low:       low,
			Close:     close,
			Volume:    volume,
			CloseTime: int64((i+1)*180000 - 1),
		}
	}
	return klines
}

// TestCalculateIntradaySeries_VolumeCollection tests Volume data collection
func TestCalculateIntradaySeries_VolumeCollection(t *testing.T) {
	tests := []struct {
		name           string
		klineCount     int
		expectedVolLen int
	}{
		{
			name:           "Normal case - 20 K-lines",
			klineCount:     20,
			expectedVolLen: 10, // Should collect latest 10
		},
		{
			name:           "Exactly 10 K-lines",
			klineCount:     10,
			expectedVolLen: 10,
		},
		{
			name:           "Less than 10 K-lines",
			klineCount:     5,
			expectedVolLen: 5, // Should return all 5
		},
		{
			name:           "More than 10 K-lines",
			klineCount:     30,
			expectedVolLen: 10, // Should only return latest 10
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			klines := generateTestKlines(tt.klineCount)
			data := calculateIntradaySeries(klines)

			if data == nil {
				t.Fatal("calculateIntradaySeries returned nil")
			}

			if len(data.Volume) != tt.expectedVolLen {
				t.Errorf("Volume length = %d, want %d", len(data.Volume), tt.expectedVolLen)
			}

			// Verify Volume data correctness
			if len(data.Volume) > 0 {
				// Calculate expected start index
				start := tt.klineCount - 10
				if start < 0 {
					start = 0
				}

				// Verify first Volume value
				expectedFirstVolume := klines[start].Volume
				if data.Volume[0] != expectedFirstVolume {
					t.Errorf("First volume = %.2f, want %.2f", data.Volume[0], expectedFirstVolume)
				}

				// Verify last Volume value
				expectedLastVolume := klines[tt.klineCount-1].Volume
				lastVolume := data.Volume[len(data.Volume)-1]
				if lastVolume != expectedLastVolume {
					t.Errorf("Last volume = %.2f, want %.2f", lastVolume, expectedLastVolume)
				}
			}
		})
	}
}

// TestCalculateIntradaySeries_VolumeValues tests Volume value correctness
func TestCalculateIntradaySeries_VolumeValues(t *testing.T) {
	klines := []Kline{
		{Close: 100.0, Volume: 1000.0, High: 101.0, Low: 99.0, Open: 100.0},
		{Close: 101.0, Volume: 1100.0, High: 102.0, Low: 100.0, Open: 101.0},
		{Close: 102.0, Volume: 1200.0, High: 103.0, Low: 101.0, Open: 102.0},
		{Close: 103.0, Volume: 1300.0, High: 104.0, Low: 102.0, Open: 103.0},
		{Close: 104.0, Volume: 1400.0, High: 105.0, Low: 103.0, Open: 104.0},
		{Close: 105.0, Volume: 1500.0, High: 106.0, Low: 104.0, Open: 105.0},
		{Close: 106.0, Volume: 1600.0, High: 107.0, Low: 105.0, Open: 106.0},
		{Close: 107.0, Volume: 1700.0, High: 108.0, Low: 106.0, Open: 107.0},
		{Close: 108.0, Volume: 1800.0, High: 109.0, Low: 107.0, Open: 108.0},
		{Close: 109.0, Volume: 1900.0, High: 110.0, Low: 108.0, Open: 109.0},
	}

	data := calculateIntradaySeries(klines)

	expectedVolumes := []float64{1000.0, 1100.0, 1200.0, 1300.0, 1400.0, 1500.0, 1600.0, 1700.0, 1800.0, 1900.0}

	if len(data.Volume) != len(expectedVolumes) {
		t.Fatalf("Volume length = %d, want %d", len(data.Volume), len(expectedVolumes))
	}

	for i, expected := range expectedVolumes {
		if data.Volume[i] != expected {
			t.Errorf("Volume[%d] = %.2f, want %.2f", i, data.Volume[i], expected)
		}
	}
}

// TestCalculateIntradaySeries_ATR14 tests ATR14 calculation
func TestCalculateIntradaySeries_ATR14(t *testing.T) {
	tests := []struct {
		name          string
		klineCount    int
		expectZero    bool
		expectNonZero bool
	}{
		{
			name:          "Sufficient data - 20 K-lines",
			klineCount:    20,
			expectNonZero: true,
		},
		{
			name:          "Exactly 15 K-lines (ATR14 requires at least 15)",
			klineCount:    15,
			expectNonZero: true,
		},
		{
			name:       "Insufficient data - 14 K-lines",
			klineCount: 14,
			expectZero: true,
		},
		{
			name:       "Insufficient data - 10 K-lines",
			klineCount: 10,
			expectZero: true,
		},
		{
			name:       "Insufficient data - 5 K-lines",
			klineCount: 5,
			expectZero: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			klines := generateTestKlines(tt.klineCount)
			data := calculateIntradaySeries(klines)

			if data == nil {
				t.Fatal("calculateIntradaySeries returned nil")
			}

			if tt.expectZero && data.ATR14 != 0 {
				t.Errorf("ATR14 = %.3f, expected 0 (insufficient data)", data.ATR14)
			}

			if tt.expectNonZero && data.ATR14 <= 0 {
				t.Errorf("ATR14 = %.3f, expected > 0", data.ATR14)
			}
		})
	}
}

// TestCalculateATR tests ATR calculation function
func TestCalculateATR(t *testing.T) {
	tests := []struct {
		name       string
		klines     []Kline
		period     int
		expectZero bool
	}{
		{
			name: "Normal calculation - sufficient data",
			klines: []Kline{
				{High: 102.0, Low: 100.0, Close: 101.0},
				{High: 103.0, Low: 101.0, Close: 102.0},
				{High: 104.0, Low: 102.0, Close: 103.0},
				{High: 105.0, Low: 103.0, Close: 104.0},
				{High: 106.0, Low: 104.0, Close: 105.0},
				{High: 107.0, Low: 105.0, Close: 106.0},
				{High: 108.0, Low: 106.0, Close: 107.0},
				{High: 109.0, Low: 107.0, Close: 108.0},
				{High: 110.0, Low: 108.0, Close: 109.0},
				{High: 111.0, Low: 109.0, Close: 110.0},
				{High: 112.0, Low: 110.0, Close: 111.0},
				{High: 113.0, Low: 111.0, Close: 112.0},
				{High: 114.0, Low: 112.0, Close: 113.0},
				{High: 115.0, Low: 113.0, Close: 114.0},
				{High: 116.0, Low: 114.0, Close: 115.0},
			},
			period:     14,
			expectZero: false,
		},
		{
			name: "Insufficient data - equal to period",
			klines: []Kline{
				{High: 102.0, Low: 100.0, Close: 101.0},
				{High: 103.0, Low: 101.0, Close: 102.0},
			},
			period:     2,
			expectZero: true,
		},
		{
			name: "Insufficient data - less than period",
			klines: []Kline{
				{High: 102.0, Low: 100.0, Close: 101.0},
			},
			period:     14,
			expectZero: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			atr := calculateATR(tt.klines, tt.period)

			if tt.expectZero {
				if atr != 0 {
					t.Errorf("calculateATR() = %.3f, expected 0 (insufficient data)", atr)
				}
			} else {
				if atr <= 0 {
					t.Errorf("calculateATR() = %.3f, expected > 0", atr)
				}
			}
		})
	}
}

// TestCalculateATR_TrueRange tests ATR True Range calculation correctness
func TestCalculateATR_TrueRange(t *testing.T) {
	// Create a simple test case, manually calculate expected ATR
	klines := []Kline{
		{High: 50.0, Low: 48.0, Close: 49.0}, // TR = 2.0
		{High: 51.0, Low: 49.0, Close: 50.0}, // TR = max(2.0, 2.0, 1.0) = 2.0
		{High: 52.0, Low: 50.0, Close: 51.0}, // TR = max(2.0, 2.0, 1.0) = 2.0
		{High: 53.0, Low: 51.0, Close: 52.0}, // TR = 2.0
		{High: 54.0, Low: 52.0, Close: 53.0}, // TR = 2.0
	}

	atr := calculateATR(klines, 3)

	// Expected calculation:
	// TR[1] = max(51-49, |51-49|, |49-49|) = 2.0
	// TR[2] = max(52-50, |52-50|, |50-50|) = 2.0
	// TR[3] = max(53-51, |53-51|, |51-51|) = 2.0
	// Initial ATR = (2.0 + 2.0 + 2.0) / 3 = 2.0
	// TR[4] = max(54-52, |54-52|, |52-52|) = 2.0
	// Smoothed ATR = (2.0*2 + 2.0) / 3 = 2.0

	expectedATR := 2.0
	tolerance := 0.01 // Allow small floating point error

	if math.Abs(atr-expectedATR) > tolerance {
		t.Errorf("calculateATR() = %.3f, want approximately %.3f", atr, expectedATR)
	}
}

// TestCalculateIntradaySeries_ConsistencyWithOtherIndicators tests Volume and other indicators consistency
func TestCalculateIntradaySeries_ConsistencyWithOtherIndicators(t *testing.T) {
	klines := generateTestKlines(30)
	data := calculateIntradaySeries(klines)

	// All arrays should exist
	if data.MidPrices == nil {
		t.Error("MidPrices should not be nil")
	}
	if data.Volume == nil {
		t.Error("Volume should not be nil")
	}

	// MidPrices and Volume should have the same length (both latest 10)
	if len(data.MidPrices) != len(data.Volume) {
		t.Errorf("MidPrices length (%d) should equal Volume length (%d)",
			len(data.MidPrices), len(data.Volume))
	}

	// All Volume values should be > 0
	for i, vol := range data.Volume {
		if vol <= 0 {
			t.Errorf("Volume[%d] = %.2f, should be > 0", i, vol)
		}
	}
}

// TestCalculateIntradaySeries_EmptyKlines tests empty K-line data
func TestCalculateIntradaySeries_EmptyKlines(t *testing.T) {
	klines := []Kline{}
	data := calculateIntradaySeries(klines)

	if data == nil {
		t.Fatal("calculateIntradaySeries should not return nil for empty klines")
	}

	// All slices should be empty
	if len(data.MidPrices) != 0 {
		t.Errorf("MidPrices length = %d, want 0", len(data.MidPrices))
	}
	if len(data.Volume) != 0 {
		t.Errorf("Volume length = %d, want 0", len(data.Volume))
	}

	// ATR14 should be 0 (insufficient data)
	if data.ATR14 != 0 {
		t.Errorf("ATR14 = %.3f, want 0", data.ATR14)
	}
}

// TestCalculateIntradaySeries_VolumePrecision tests Volume precision preservation
func TestCalculateIntradaySeries_VolumePrecision(t *testing.T) {
	klines := []Kline{
		{Close: 100.0, Volume: 1234.5678, High: 101.0, Low: 99.0},
		{Close: 101.0, Volume: 9876.5432, High: 102.0, Low: 100.0},
		{Close: 102.0, Volume: 5555.1111, High: 103.0, Low: 101.0},
	}

	data := calculateIntradaySeries(klines)

	expectedVolumes := []float64{1234.5678, 9876.5432, 5555.1111}

	for i, expected := range expectedVolumes {
		if data.Volume[i] != expected {
			t.Errorf("Volume[%d] = %.4f, want %.4f (precision not preserved)",
				i, data.Volume[i], expected)
		}
	}
}

// TestIsStaleData_NormalData tests that normal fluctuating data returns false
func TestIsStaleData_NormalData(t *testing.T) {
	klines := []Kline{
		{Close: 100.0, Volume: 1000},
		{Close: 100.5, Volume: 1200},
		{Close: 99.8, Volume: 900},
		{Close: 100.2, Volume: 1100},
		{Close: 100.1, Volume: 950},
	}

	result := isStaleData(klines, "BTCUSDT")

	if result {
		t.Error("Expected false for normal fluctuating data, got true")
	}
}

// TestIsStaleData_PriceFreezeWithZeroVolume tests that frozen price + zero volume returns true
func TestIsStaleData_PriceFreezeWithZeroVolume(t *testing.T) {
	klines := []Kline{
		{Close: 100.0, Volume: 0},
		{Close: 100.0, Volume: 0},
		{Close: 100.0, Volume: 0},
		{Close: 100.0, Volume: 0},
		{Close: 100.0, Volume: 0},
	}

	result := isStaleData(klines, "DOGEUSDT")

	if !result {
		t.Error("Expected true for frozen price + zero volume, got false")
	}
}

// TestIsStaleData_PriceFreezeWithVolume tests that frozen price but normal volume returns false
func TestIsStaleData_PriceFreezeWithVolume(t *testing.T) {
	klines := []Kline{
		{Close: 100.0, Volume: 1000},
		{Close: 100.0, Volume: 1200},
		{Close: 100.0, Volume: 900},
		{Close: 100.0, Volume: 1100},
		{Close: 100.0, Volume: 950},
	}

	result := isStaleData(klines, "STABLECOIN")

	if result {
		t.Error("Expected false for frozen price but normal volume (low volatility market), got true")
	}
}

// TestIsStaleData_InsufficientData tests that insufficient data (<5 klines) returns false
func TestIsStaleData_InsufficientData(t *testing.T) {
	klines := []Kline{
		{Close: 100.0, Volume: 0},
		{Close: 100.0, Volume: 0},
		{Close: 100.0, Volume: 0},
	}

	result := isStaleData(klines, "BTCUSDT")

	if result {
		t.Error("Expected false for insufficient data (<5 klines), got true")
	}
}

// TestIsStaleData_ExactlyFiveKlines tests edge case with exactly 5 klines
func TestIsStaleData_ExactlyFiveKlines(t *testing.T) {
	// Stale case: exactly 5 frozen klines with zero volume
	staleKlines := []Kline{
		{Close: 100.0, Volume: 0},
		{Close: 100.0, Volume: 0},
		{Close: 100.0, Volume: 0},
		{Close: 100.0, Volume: 0},
		{Close: 100.0, Volume: 0},
	}

	result := isStaleData(staleKlines, "TESTUSDT")
	if !result {
		t.Error("Expected true for exactly 5 frozen klines with zero volume, got false")
	}

	// Normal case: exactly 5 klines with fluctuation
	normalKlines := []Kline{
		{Close: 100.0, Volume: 1000},
		{Close: 100.1, Volume: 1100},
		{Close: 99.9, Volume: 900},
		{Close: 100.0, Volume: 1000},
		{Close: 100.05, Volume: 950},
	}

	result = isStaleData(normalKlines, "TESTUSDT")
	if result {
		t.Error("Expected false for exactly 5 normal klines, got true")
	}
}

// TestIsStaleData_WithinTolerance tests price changes within tolerance (0.01%)
func TestIsStaleData_WithinTolerance(t *testing.T) {
	// Price changes within 0.01% tolerance should be treated as frozen
	basePrice := 10000.0
	tolerance := 0.0001                        // 0.01%
	smallChange := basePrice * tolerance * 0.5 // Half of tolerance

	klines := []Kline{
		{Close: basePrice, Volume: 1000},
		{Close: basePrice + smallChange, Volume: 1000},
		{Close: basePrice - smallChange, Volume: 1000},
		{Close: basePrice, Volume: 1000},
		{Close: basePrice + smallChange, Volume: 1000},
	}

	result := isStaleData(klines, "BTCUSDT")

	// Should return false because there's normal volume despite tiny price changes
	if result {
		t.Error("Expected false for price within tolerance but with volume, got true")
	}
}

// TestIsStaleData_MixedScenario tests realistic scenario with some history before freeze
func TestIsStaleData_MixedScenario(t *testing.T) {
	// Simulate: normal trading → suddenly freezes
	klines := []Kline{
		{Close: 100.0, Volume: 1000}, // Normal
		{Close: 100.5, Volume: 1200}, // Normal
		{Close: 100.2, Volume: 1100}, // Normal
		{Close: 50.0, Volume: 0},     // Freeze starts
		{Close: 50.0, Volume: 0},     // Frozen
		{Close: 50.0, Volume: 0},     // Frozen
		{Close: 50.0, Volume: 0},     // Frozen
		{Close: 50.0, Volume: 0},     // Frozen (last 5 are all frozen)
	}

	result := isStaleData(klines, "DOGEUSDT")

	// Should detect stale data based on last 5 klines
	if !result {
		t.Error("Expected true for frozen last 5 klines with zero volume, got false")
	}
}

// TestIsStaleData_EmptyKlines tests edge case with empty slice
func TestIsStaleData_EmptyKlines(t *testing.T) {
	klines := []Kline{}

	result := isStaleData(klines, "BTCUSDT")

	if result {
		t.Error("Expected false for empty klines, got true")
	}
}

func TestCalculateDonchian(t *testing.T) {
	// Create test klines with known high/low values
	klines := []Kline{
		{High: 100, Low: 90},
		{High: 105, Low: 88},
		{High: 102, Low: 92},
		{High: 108, Low: 85},
		{High: 103, Low: 91},
	}

	upper, lower := ExportCalculateDonchian(klines, 5)

	if upper != 108 {
		t.Errorf("Expected upper = 108, got %v", upper)
	}
	if lower != 85 {
		t.Errorf("Expected lower = 85, got %v", lower)
	}
}

func TestCalculateDonchian_PartialPeriod(t *testing.T) {
	klines := []Kline{
		{High: 100, Low: 90},
		{High: 105, Low: 88},
	}

	upper, lower := ExportCalculateDonchian(klines, 10)

	// Should use all available klines when period > len(klines)
	if upper != 105 {
		t.Errorf("Expected upper = 105, got %v", upper)
	}
	if lower != 88 {
		t.Errorf("Expected lower = 88, got %v", lower)
	}
}

func TestCalculateDonchian_InvalidPeriod(t *testing.T) {
	klines := []Kline{
		{High: 100, Low: 90},
	}

	// Zero period should return (0, 0)
	upper, lower := ExportCalculateDonchian(klines, 0)
	if upper != 0 || lower != 0 {
		t.Errorf("Expected (0, 0) for zero period, got (%v, %v)", upper, lower)
	}

	// Negative period should return (0, 0)
	upper, lower = ExportCalculateDonchian(klines, -1)
	if upper != 0 || lower != 0 {
		t.Errorf("Expected (0, 0) for negative period, got (%v, %v)", upper, lower)
	}
}

func TestCalculateBoxData(t *testing.T) {
	// Create synthetic kline data
	klines := make([]Kline, 500)
	for i := 0; i < 500; i++ {
		basePrice := 100.0
		klines[i] = Kline{
			High:  basePrice + float64(i%10),
			Low:   basePrice - float64(i%10),
			Close: basePrice,
		}
	}

	box := ExportCalculateBoxData(klines, 100.0)

	if box.ShortUpper == 0 || box.ShortLower == 0 {
		t.Error("Short box should not be zero")
	}
	if box.MidUpper == 0 || box.MidLower == 0 {
		t.Error("Mid box should not be zero")
	}
	if box.LongUpper == 0 || box.LongLower == 0 {
		t.Error("Long box should not be zero")
	}
	if box.CurrentPrice != 100.0 {
		t.Errorf("Expected CurrentPrice = 100.0, got %v", box.CurrentPrice)
	}
}

func TestCalculateOrderFlow(t *testing.T) {
	// 1. Test nil / empty inputs
	if of := CalculateOrderFlow(nil, nil); of != nil {
		t.Errorf("Expected nil for empty klines, got %v", of)
	}

	// 2. Normal case with taker data
	klines1h := []Kline{
		{
			QuoteVolume:         10_000_000,
			TakerBuyQuoteVolume:  6_500_000, // buy 6.5M, sell 3.5M -> delta +3.0M (+30%)
		},
	}
	klines15m := []Kline{
		{
			QuoteVolume:         1_000_000,
			TakerBuyQuoteVolume:   460_000, // buy 460K, sell 540K -> delta -80K
		},
		{
			QuoteVolume:         1_000_000,
			TakerBuyQuoteVolume:   395_000, // buy 395K, sell 605K -> delta -210K
		},
		{
			QuoteVolume:         1_000_000,
			TakerBuyQuoteVolume:   565_000, // buy 565K, sell 435K -> delta +130K
		},
	}

	of := CalculateOrderFlow(klines1h, klines15m)
	if of == nil {
		t.Fatal("Expected non-nil OrderFlowData")
	}

	if of.Latest1hDeltaUSDT != 3_000_000 {
		t.Errorf("Expected 1h delta 3000000, got %f", of.Latest1hDeltaUSDT)
	}
	if of.Latest1hDeltaRatio != 30.0 {
		t.Errorf("Expected 1h delta ratio 30.0%%, got %f", of.Latest1hDeltaRatio)
	}
	if of.Latest15mDeltaUSDT != 130_000 {
		t.Errorf("Expected 15m latest delta 130000, got %f", of.Latest15mDeltaUSDT)
	}
	if len(of.Trend15mDeltaUSDT) != 3 {
		t.Fatalf("Expected 3 trend bars, got %d", len(of.Trend15mDeltaUSDT))
	}
	if of.Trend15mDeltaUSDT[0] != -80_000 || of.Trend15mDeltaUSDT[1] != -210_000 || of.Trend15mDeltaUSDT[2] != 130_000 {
		t.Errorf("Unexpected trend values: %v", of.Trend15mDeltaUSDT)
	}

	// 3. Test prompt formatting
	prompt := FormatOrderFlowPrompt(of)
	if !strings.Contains(prompt, "1h_closed_delta: +3.00M USDT (ratio +30.0%)") {
		t.Errorf("Prompt missing formatted 1h closed delta: %s", prompt)
	}
	if !strings.Contains(prompt, "15m_closed_delta_3bar: [-80.0K, -210.0K, +130.0K] (oldest → latest, all closed)") {
		t.Errorf("Prompt missing formatted closed 3bar trend: %s", prompt)
	}

	// 4. Unclosed trailing bar (CloseTime in the future) must be split into forming fields
	now := time.Now()
	open1h := now.Add(-18 * time.Minute).UnixMilli()
	close1h := now.Add(42 * time.Minute).UnixMilli()
	open15m := now.Add(-3 * time.Minute).UnixMilli()
	close15m := now.Add(12 * time.Minute).UnixMilli()
	pastClose := now.Add(-5 * time.Minute).UnixMilli()
	ofSplit := CalculateOrderFlow(
		[]Kline{
			{QuoteVolume: 10_000_000, TakerBuyQuoteVolume: 6_000_000, CloseTime: pastClose},
			{QuoteVolume: 200_000, TakerBuyQuoteVolume: 50_000, OpenTime: open1h, CloseTime: close1h},
		},
		[]Kline{
			{QuoteVolume: 1_000_000, TakerBuyQuoteVolume: 400_000, CloseTime: pastClose},
			{QuoteVolume: 1_000_000, TakerBuyQuoteVolume: 700_000, CloseTime: pastClose},
			{QuoteVolume: 1_000_000, TakerBuyQuoteVolume: 450_000, CloseTime: pastClose},
			{QuoteVolume: 50_000, TakerBuyQuoteVolume: 10_000, OpenTime: open15m, CloseTime: close15m},
		},
	)
	if ofSplit == nil {
		t.Fatal("Expected non-nil OrderFlowData when closed and forming bars exist")
	}
	if ofSplit.Latest1hDeltaUSDT != 2_000_000 || !ofSplit.HasForming1h || ofSplit.Forming1hDeltaUSDT != -100_000 {
		t.Errorf("Unexpected 1h split order flow: %+v", ofSplit)
	}
	if ofSplit.Latest15mDeltaUSDT != -100_000 || !ofSplit.HasForming15m || ofSplit.Forming15mDeltaUSDT != -30_000 {
		t.Errorf("Unexpected 15m split order flow: %+v", ofSplit)
	}
	splitPrompt := FormatOrderFlowPrompt(ofSplit)
	if !strings.Contains(splitPrompt, "1h_forming_delta: -100.0K USDT (elapsed ") || !strings.Contains(splitPrompt, "15m_forming_delta: -30.0K USDT (elapsed ") {
		t.Errorf("Expected forming delta lines in prompt, got:\n%s", splitPrompt)
	}

	// 5. Missing 1h klines must NOT emit a fake "1h_closed_delta: 0 USDT"
	ofOnly15m := CalculateOrderFlow(nil, klines15m)
	if ofOnly15m == nil {
		t.Fatal("Expected non-nil OrderFlowData when only 15m klines exist")
	}
	only15mPrompt := FormatOrderFlowPrompt(ofOnly15m)
	if strings.Contains(only15mPrompt, "1h_closed_delta") {
		t.Errorf("Expected missing 1h data to omit 1h_closed_delta instead of fake 0, got:\n%s", only15mPrompt)
	}

	// 6. Short-term 15m/5m mode calculation & prompt formatting
	open5m := now.Add(-2 * time.Minute).UnixMilli()
	close5m := now.Add(3 * time.Minute).UnixMilli()
	klines15mShort := []Kline{
		{QuoteVolume: 1_000_000, TakerBuyQuoteVolume: 600_000, CloseTime: pastClose}, // +200K
		{QuoteVolume: 1_000_000, TakerBuyQuoteVolume: 550_000, CloseTime: pastClose}, // +100K
		{QuoteVolume: 1_000_000, TakerBuyQuoteVolume: 400_000, CloseTime: pastClose}, // -200K
		{QuoteVolume: 2_000_000, TakerBuyQuoteVolume: 1_400_000, CloseTime: pastClose}, // +800K (+40.0%) -> 4-bar 1h sum = +900K / 5.0M = +18.0%
		{QuoteVolume: 400_000, TakerBuyQuoteVolume: 300_000, OpenTime: open15m, CloseTime: close15m}, // forming +200K
	}
	klines5mShort := []Kline{
		{QuoteVolume: 500_000, TakerBuyQuoteVolume: 200_000, CloseTime: pastClose}, // -100K
		{QuoteVolume: 500_000, TakerBuyQuoteVolume: 320_000, CloseTime: pastClose}, // +140K
		{QuoteVolume: 500_000, TakerBuyQuoteVolume: 380_000, CloseTime: pastClose}, // +260K
		{QuoteVolume: 100_000, TakerBuyQuoteVolume: 75_000, OpenTime: open5m, CloseTime: close5m}, // forming +50K
	}
	ofShort := CalculateOrderFlowWith5m(nil, klines15mShort, klines5mShort)
	if ofShort == nil {
		t.Fatal("Expected non-nil short-term OrderFlowData")
	}
	shortPrompt := FormatOrderFlowPromptWithMode(ofShort, "15m_5m")
	for _, want := range []string{
		"Order Flow (15m/5m short-term, taker buy - taker sell, USDT net volume):",
		"15m_closed_delta: +800.0K USDT (ratio +40.0%)",
		"15m_forming_delta: +200.0K USDT (elapsed ",
		"5m_closed_delta_3bar: [-100.0K, +140.0K, +260.0K] (oldest → latest, all closed)",
		"5m_forming_delta: +50.0K USDT (elapsed ",
		"multi_tf_cvd_closed: 1h +900.0K (+18.0%)",
	} {
		if !strings.Contains(shortPrompt, want) {
			t.Errorf("Short-term order flow prompt missing %q, got:\n%s", want, shortPrompt)
		}
	}
}

func TestFormatFundingPromptLineInterval(t *testing.T) {
	if got := FormatFundingPromptLine(0.00005, &FundingStats{FundingIntervalHours: 4}); !strings.HasPrefix(got, "Funding: 0.00500%/4h") {
		t.Errorf("4h interval label wrong: %s", got)
	}
	if got := FormatFundingPromptLine(0.00005, &FundingStats{FundingIntervalHours: 1}); !strings.HasPrefix(got, "Funding: 0.00500%/1h") {
		t.Errorf("1h interval label wrong: %s", got)
	}
	if got := FormatFundingPromptLine(0.00005, &FundingStats{}); !strings.HasPrefix(got, "Funding: 0.00500%/8h") {
		t.Errorf("default 8h interval label wrong: %s", got)
	}
	if got := FormatFundingPromptLine(0.00005, nil); !strings.HasPrefix(got, "Funding: 0.00500%/8h") {
		t.Errorf("nil stats default label wrong: %s", got)
	}
}
