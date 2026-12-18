package kernel

import (
	"strings"
	"testing"
	"time"

	"bunnytrade/market"
	"bunnytrade/store"
)

func TestCompactKlinesMode(t *testing.T) {
	now := time.Now().Unix() * 1000

	// Create 10 dummy kline bars
	klines := make([]market.KlineBar, 10)
	for i := 0; i < 10; i++ {
		p := 100.0 + float64(i)*10.0 // 100, 110, ..., 190
		klines[i] = market.KlineBar{
			Time:   now + int64(i*60000),
			Open:   p - 2,
			High:   p + 10, // Max will be 190 + 10 = 200
			Low:    p - 10, // Min will be 100 - 10 = 90
			Close:  p,      // Last close will be 190
			Volume: 50.0,
		}
	}
	// Closed bars are indices 0..8 (p=100..180 => Low 90, High 190); index 9 is forming (Close 190, High 200).
	// Closed Range (9 bars): [90 ~ 190]; posPct = (190 - 90) / (190 - 90) * 100 = 100.0%.

	macd := make([]float64, 10)
	rsi7 := make([]float64, 10)
	rsi14 := make([]float64, 10)
	bollUp := make([]float64, 10)
	bollMid := make([]float64, 10)
	bollLow := make([]float64, 10)
	ema20 := make([]float64, 8)
	ema50 := make([]float64, 8)

	for i := 0; i < 10; i++ {
		macd[i] = float64(i) * 0.1
		rsi7[i] = 50.0 + float64(i)
		rsi14[i] = 45.0 + float64(i)
		bollUp[i] = 210.0 + float64(i)
		bollMid[i] = 150.0 + float64(i)
		bollLow[i] = 90.0 + float64(i)
	}
	for i := 0; i < 8; i++ {
		ema20[i] = 160.0 + float64(i)
		ema50[i] = 140.0 + float64(i)
	}

	tfData := &market.TimeframeSeriesData{
		Timeframe:   "15m",
		Klines:      klines,
		EMA20Values: ema20,
		EMA50Values: ema50,
		MACDValues:  macd,
		RSI7Values:  rsi7,
		RSI14Values: rsi14,
		ATR14:       15.5,
		BOLLUpper:   bollUp,
		BOLLMiddle:  bollMid,
		BOLLLower:   bollLow,
	}

	engine := &StrategyEngine{}

	t.Run("CompactMode_Enabled", func(t *testing.T) {
		indicators := store.IndicatorConfig{
			Klines: store.KlineConfig{
				CompactMode: true,
			},
			EnableEMA:  true,
			EnableMACD: true,
			EnableRSI:  true,
			EnableATR:  true,
			EnableBOLL: true,
		}

		var sb strings.Builder
		engine.formatTimeframeSeriesData(&sb, tfData, indicators)
		out := sb.String()

		// 1. Should have Range & Position in Range (strictly over closed bars)
		if !strings.Contains(out, "Range (9 bars): [90 ~ 190] | Position in Range: 100.0%") {
			t.Errorf("Expected Range and Position in Range line, got:\n%s", out)
		}

		// 2. Should have ATR & BOLL (current)
		if !strings.Contains(out, "ATR14: 15.5 | BOLL (current): Upper 219, Middle 159, Lower 99") {
			t.Errorf("Expected compact ATR and BOLL line, got:\n%s", out)
		}

		// 3. Should only have last 5 CSV rows (plus header = 6 lines in CSV block)
		csvLines := 0
		for _, line := range strings.Split(out, "\n") {
			if strings.Count(line, ",") == 5 {
				csvLines++
			}
		}
		if csvLines != 6 { // Header Time,O,H,L,C,V + 5 rows
			t.Errorf("Expected 6 CSV lines (header + 5 bars), got %d lines", csvLines)
		}

		// 4. EMA should remain last 8
		if !strings.Contains(out, "EMA20 (last 8):") {
			t.Errorf("Expected EMA20 (last 8), got:\n%s", out)
		}

		// 5. MACD and RSI should be last 5
		if !strings.Contains(out, "MACD (last 5):") {
			t.Errorf("Expected MACD (last 5), got:\n%s", out)
		}
		if !strings.Contains(out, "RSI7 (last 5):") {
			t.Errorf("Expected RSI7 (last 5), got:\n%s", out)
		}
		if !strings.Contains(out, "RSI14 (last 5):") {
			t.Errorf("Expected RSI14 (last 5), got:\n%s", out)
		}
	})

	t.Run("CompactMode_Disabled_FullMode", func(t *testing.T) {
		indicators := store.IndicatorConfig{
			Klines: store.KlineConfig{
				CompactMode: false,
			},
			EnableEMA:  true,
			EnableMACD: true,
			EnableRSI:  true,
			EnableATR:  true,
			EnableBOLL: true,
		}

		var sb strings.Builder
		engine.formatTimeframeSeriesData(&sb, tfData, indicators)
		out := sb.String()

		// 1. Should NOT have Range summary line
		if strings.Contains(out, "Range (") {
			t.Errorf("Full mode should not contain Range summary line, got:\n%s", out)
		}

		// 2. Should have all 10 CSV rows (+ header = 11 lines)
		csvLines := 0
		for _, line := range strings.Split(out, "\n") {
			if strings.Count(line, ",") == 5 {
				csvLines++
			}
		}
		if csvLines != 11 { // Header + 10 rows
			t.Errorf("Expected 11 CSV lines (header + 10 bars), got %d lines", csvLines)
		}

		// 3. Should have full MACD without "(last 5)"
		if strings.Contains(out, "MACD (last 5)") {
			t.Errorf("Full mode should not contain MACD (last 5), got:\n%s", out)
		}
		if !strings.Contains(out, "MACD: [") {
			t.Errorf("Expected full MACD: [, got:\n%s", out)
		}
	})

	t.Run("QuantMode_Enabled", func(t *testing.T) {
		indicators := store.IndicatorConfig{
			Klines: store.KlineConfig{
				KlineStyle: "quant",
			},
			EnableEMA:  true,
			EnableMACD: true,
			EnableRSI:  true,
			EnableATR:  true,
			EnableBOLL: true,
		}

		var sb strings.Builder
		engine.formatTimeframeSeriesData(&sb, tfData, indicators)
		out := sb.String()

		// 1. Should have Range & Position in Range (strictly over closed bars)
		if !strings.Contains(out, "Range (9 bars): [90 ~ 190] | Position in Range: 100.0%") {
			t.Errorf("Expected Range and Position in Range line, got:\n%s", out)
		}

		// 2. Should have ATR & BOLL (current)
		if !strings.Contains(out, "ATR14: 15.5 | BOLL (current): Upper 219, Middle 159, Lower 99") {
			t.Errorf("Expected compact ATR and BOLL line, got:\n%s", out)
		}

		// 3. Should NOT have any CSV table headers (Time,O,H,L,C,V)
		if strings.Contains(out, "Time,O,H,L,C,V") {
			t.Errorf("Quant mode should not contain CSV header, got:\n%s", out)
		}

		// 4. Should contain Micro Price Action (last 3 closed bars)
		if !strings.Contains(out, "Micro Price Action (last 3 closed bars):") {
			t.Errorf("Expected Micro Price Action section, got:\n%s", out)
		}
		if !strings.Contains(out, "3-bar Range:") {
			t.Errorf("Expected 3-bar Range, got:\n%s", out)
		}
		if !strings.Contains(out, "bar[t-1]") || !strings.Contains(out, "forming bar (") {
			t.Errorf("Expected bar[t-1] and forming bar, got:\n%s", out)
		}

		// 5. EMA should remain last 8
		if !strings.Contains(out, "EMA20 (last 8):") {
			t.Errorf("Expected EMA20 (last 8), got:\n%s", out)
		}

		// 6. MACD and RSI should be last 5
		if !strings.Contains(out, "MACD (last 5):") {
			t.Errorf("Expected MACD (last 5), got:\n%s", out)
		}
	})

	t.Run("Range_Unclamped_LiveBreakout", func(t *testing.T) {
		breakoutBars := make([]market.KlineBar, len(klines))
		copy(breakoutBars, klines)
		breakoutBars[len(breakoutBars)-1].Close = 200.0 // Closed range [90~190], live breakout +10 => 110.0%

		breakoutData := &market.TimeframeSeriesData{
			Timeframe: "15m",
			Klines:    breakoutBars,
		}
		indicators := store.IndicatorConfig{
			Klines: store.KlineConfig{KlineStyle: "quant"},
		}
		var sb strings.Builder
		engine.formatTimeframeSeriesData(&sb, breakoutData, indicators)
		out := sb.String()
		if !strings.Contains(out, "Range (9 bars): [90 ~ 190] | Position in Range: 110.0%") {
			t.Errorf("Expected unclamped breakout Position in Range 110.0%%, got:\n%s", out)
		}
	})
}

