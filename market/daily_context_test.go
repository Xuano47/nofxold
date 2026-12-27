package market

import (
	"math"
	"strings"
	"testing"
	"time"
)

func makeSyntheticDailyKlines(closes []float64, lowDelta, highDelta float64, startUTC time.Time, includeForming bool) []Kline {
	dayMs := int64(24 * time.Hour / time.Millisecond)
	out := make([]Kline, 0, len(closes)+1)
	for i, c := range closes {
		openMs := startUTC.Add(time.Duration(i) * 24 * time.Hour).UnixMilli()
		out = append(out, Kline{
			OpenTime:  openMs,
			Open:      c,
			High:      c + highDelta,
			Low:       c - lowDelta,
			Close:     c,
			Volume:    1000,
			CloseTime: openMs + dayMs - 1,
		})
	}
	if includeForming {
		i := len(closes)
		openMs := startUTC.Add(time.Duration(i) * 24 * time.Hour).UnixMilli()
		lastClose := closes[len(closes)-1]
		out = append(out, Kline{
			OpenTime:  openMs,
			Open:      lastClose,
			High:      lastClose * 3.0, // Extreme outlier that must be ignored if bar is still forming
			Low:       lastClose * 0.1,
			Close:     lastClose * 2.0,
			Volume:    500,
			CloseTime: openMs + dayMs - 1,
		})
	}
	return out
}

func TestDailyContext_ComputeAndExcludesFormingBar(t *testing.T) {
	start := time.Date(2026, 6, 1, 0, 0, 0, 0, time.UTC)
	closes := make([]float64, 60)
	for i := range closes {
		// Monotonically rising trend so EMA20 and EMA50 slopes are clearly positive.
		closes[i] = 100.0 + float64(i)*2.0
	}

	klines := makeSyntheticDailyKlines(closes, 5.0, 5.0, start, true)
	// nowMs is inside the 61st bar (the forming bar), 2 hours after its open.
	formingOpen := start.Add(60 * 24 * time.Hour)
	nowMs := formingOpen.Add(2 * time.Hour).UnixMilli()

	dc := computeDailyContext(klines, nowMs)
	if dc == nil {
		t.Fatalf("expected non-nil DailyContextData")
	}
	if dc.RangeDays != 30 {
		t.Fatalf("expected RangeDays=30, got %d", dc.RangeDays)
	}

	// Last 30 closed bars: indices 30..59 (closes 160..218), with +-5 low/high => [155, 223].
	// Forming bar outlier (high 654, low 21.8) must be excluded.
	if math.Abs(dc.RangeLow-155.0) > 1e-6 || math.Abs(dc.RangeHigh-223.0) > 1e-6 {
		t.Fatalf("forming bar polluted closed range: got [%.2f ~ %.2f], want [155 ~ 223]", dc.RangeLow, dc.RangeHigh)
	}
	if !dc.HasEMA20 || !dc.HasEMA20Slope || dc.EMA20SlopePct <= 0.3 {
		t.Fatalf("expected positive EMA20 slope, got HasEMA20=%v HasSlope=%v pct=%.3f", dc.HasEMA20, dc.HasEMA20Slope, dc.EMA20SlopePct)
	}
	if !dc.HasEMA50 || !dc.HasEMA50Slope || dc.EMA50SlopePct <= 0.3 {
		t.Fatalf("expected positive EMA50 slope, got HasEMA50=%v HasSlope=%v pct=%.3f", dc.HasEMA50, dc.HasEMA50Slope, dc.EMA50SlopePct)
	}

	expectedLastClosedClose := formingOpen.UnixMilli() - 1
	if dc.LastClosedClose != expectedLastClosedClose {
		t.Fatalf("LastClosedClose mismatch: got %d, want %d", dc.LastClosedClose, expectedLastClosedClose)
	}
}

func TestDailyContext_NewCoinDegradation(t *testing.T) {
	start := time.Date(2026, 6, 1, 0, 0, 0, 0, time.UTC)
	nowMs := start.Add(250 * 24 * time.Hour).UnixMilli()

	makeCloses := func(n int) []float64 {
		c := make([]float64, n)
		for i := range c {
			c[i] = 100.0 + float64(i)
		}
		return c
	}

	// <3 days => nil & empty prompt line
	if dc := computeDailyContext(makeSyntheticDailyKlines(makeCloses(2), 1, 1, start, false), nowMs); dc != nil {
		t.Fatalf("expected nil for <3 closed bars, got %+v", dc)
	}

	// 10 days => Range(10d) only, no EMA20/EMA50
	dc10 := computeDailyContext(makeSyntheticDailyKlines(makeCloses(10), 1, 1, start, false), nowMs)
	if dc10 == nil || dc10.RangeDays != 10 || dc10.HasEMA20 || dc10.HasEMA50 {
		t.Fatalf("unexpected 10d degradation: %+v", dc10)
	}
	line10 := FormatDailyContextPromptLine(dc10, 105)
	if !strings.Contains(line10, "Range(10d)") || strings.Contains(line10, "EMA20") || strings.Contains(line10, "EMA50") {
		t.Fatalf("unexpected 10d line: %s", line10)
	}

	// 20 days => EMA20 present without slope
	dc20 := computeDailyContext(makeSyntheticDailyKlines(makeCloses(20), 1, 1, start, false), nowMs)
	if dc20 == nil || dc20.RangeDays != 20 || !dc20.HasEMA20 || dc20.HasEMA20Slope || dc20.HasEMA50 {
		t.Fatalf("unexpected 20d degradation: %+v", dc20)
	}

	// 23 days => EMA20 with 3d slope present
	dc23 := computeDailyContext(makeSyntheticDailyKlines(makeCloses(23), 1, 1, start, false), nowMs)
	if dc23 == nil || !dc23.HasEMA20 || !dc23.HasEMA20Slope || dc23.HasEMA50 {
		t.Fatalf("unexpected 23d degradation: %+v", dc23)
	}

	// 50 days => EMA50 present without 5d slope
	dc50 := computeDailyContext(makeSyntheticDailyKlines(makeCloses(50), 1, 1, start, false), nowMs)
	if dc50 == nil || dc50.RangeDays != 30 || !dc50.HasEMA50 || dc50.HasEMA50Slope {
		t.Fatalf("unexpected 50d degradation: %+v", dc50)
	}

	// 55 days => EMA50 with 5d slope present
	dc55 := computeDailyContext(makeSyntheticDailyKlines(makeCloses(55), 1, 1, start, false), nowMs)
	if dc55 == nil || !dc55.HasEMA50 || !dc55.HasEMA50Slope {
		t.Fatalf("unexpected 55d degradation: %+v", dc55)
	}
}

func TestDailyContext_FormatAndBreakoutAndSlopeDeadzone(t *testing.T) {
	dc := &DailyContextData{
		RangeDays:     30,
		RangeLow:      54200,
		RangeHigh:     71800,
		HasEMA20:      true,
		EMA20:         64800,
		HasEMA20Slope: true,
		EMA20SlopePct: -1.5, // <= -0.3 => slope↓
		HasEMA50:      true,
		EMA50:         67200,
		HasEMA50Slope: true,
		EMA50SlopePct: 0.12, // |pct| < 0.3 => slope→
	}

	// Mid-range (~29%)
	mid := FormatDailyContextPromptLine(dc, 59304)
	if !strings.Contains(mid, "1D Context: Range(30d) [54200.00 ~ 71800.00] (pos 29%)") {
		t.Fatalf("unexpected mid-range output: %s", mid)
	}
	if !strings.Contains(mid, "EMA20 64800.00 (-8.5%, slope↓)") {
		t.Fatalf("expected EMA20 slope↓ and negative dist%%, got: %s", mid)
	}
	if !strings.Contains(mid, "EMA50 67200.00 (-11.8%, slope→)") {
		t.Fatalf("expected EMA50 deadzone slope→, got: %s", mid)
	}
	if strings.Contains(mid, "ATR") {
		t.Fatalf("1D Context must omit 1D ATR, got: %s", mid)
	}

	// Breakout low: large negative (-3%)
	lowBig := FormatDailyContextPromptLine(dc, 53672)
	if !strings.Contains(lowBig, "(pos -3%, new 30d low)") {
		t.Fatalf("expected unclamped negative breakout pos%%, got: %s", lowBig)
	}

	// Breakout low: slight negative (-0.2%)
	lowTiny := FormatDailyContextPromptLine(dc, 54165)
	if !strings.Contains(lowTiny, "(pos -0.2%, new 30d low)") {
		t.Fatalf("expected decimal negative breakout pos%%, got: %s", lowTiny)
	}

	// Breakout high: large positive (104%)
	highBig := FormatDailyContextPromptLine(dc, 72504)
	if !strings.Contains(highBig, "(pos 104%, new 30d high)") {
		t.Fatalf("expected unclamped positive breakout pos%%, got: %s", highBig)
	}

	// Breakout high: slight positive (100.2%)
	highTiny := FormatDailyContextPromptLine(dc, 71835)
	if !strings.Contains(highTiny, "(pos 100.2%, new 30d high)") {
		t.Fatalf("expected decimal positive breakout pos%%, got: %s", highTiny)
	}

	// Exact boundary (equal to RangeLow) should NOT claim "new 30d low"
	exactLow := FormatDailyContextPromptLine(dc, 54200)
	if strings.Contains(exactLow, "new 30d low") || !strings.Contains(exactLow, "(pos 0%)") {
		t.Fatalf("exact RangeLow should show (pos 0%%) without new low tag, got: %s", exactLow)
	}
}

func TestDailyContext_CacheFreshnessAndRollover(t *testing.T) {
	lastClosedClose := time.Date(2026, 11, 23, 23, 59, 59, 999*1e6, time.UTC).UnixMilli()
	fetchedAt := time.Date(2026, 11, 24, 23, 30, 0, 0, time.UTC)

	entry := dailyContextCacheEntry{
		data:      &DailyContextData{RangeDays: 30, LastClosedClose: lastClosedClose},
		fetchedAt: fetchedAt,
	}

	// Still same UTC day, 20 min later => fresh
	if !isDailyContextFresh(entry, fetchedAt.Add(20*time.Minute)) {
		t.Fatalf("expected cache entry to be fresh before daily rollover and 1h TTL")
	}

	// Crosses UTC 00:00 (lastClosedClose + 24h) just 31 min after fetch => invalid immediately
	if isDailyContextFresh(entry, fetchedAt.Add(31*time.Minute)) {
		t.Fatalf("expected cache entry to invalidate immediately on daily bar close rollover")
	}

	// Well inside the same day, >= 1h TTL => invalid
	midDayFetch := time.Date(2026, 11, 24, 10, 0, 0, 0, time.UTC)
	midEntry := dailyContextCacheEntry{
		data:      &DailyContextData{RangeDays: 30, LastClosedClose: lastClosedClose},
		fetchedAt: midDayFetch,
	}
	if isDailyContextFresh(midEntry, midDayFetch.Add(time.Hour)) {
		t.Fatalf("expected cache entry to expire after 1h max TTL")
	}

	// Nil entry expires across UTC date rollover
	nilEntry := dailyContextCacheEntry{data: nil, fetchedAt: fetchedAt}
	if isDailyContextFresh(nilEntry, fetchedAt.Add(31*time.Minute)) {
		t.Fatalf("expected nil cache entry to invalidate across UTC date boundary")
	}
}

func TestTimeframeSeries_ClosedRangeMatchesDailyContext(t *testing.T) {
	start := time.Date(2026, 6, 1, 0, 0, 0, 0, time.UTC)
	closes := make([]float64, 40)
	for i := range closes {
		closes[i] = 100.0 + float64(i)
	}

	// Build 40 closed bars + 1 trailing forming bar; set a unique spike on closed bar t-30 (index 10).
	klines := makeSyntheticDailyKlines(closes, 5.0, 5.0, start, true)
	klines[10].High = 71490.70

	formingOpen := start.Add(40 * 24 * time.Hour)
	nowMs := formingOpen.Add(2 * time.Hour).UnixMilli()

	dc := computeDailyContext(klines, nowMs)
	if dc == nil {
		t.Fatalf("expected non-nil DailyContextData")
	}
	if math.Abs(dc.RangeHigh-71490.70) > 1e-6 {
		t.Fatalf("expected 1D Context RangeHigh=71490.70, got %.2f", dc.RangeHigh)
	}

	series := calculateTimeframeSeriesAt(klines, "1d", 30, nowMs)
	if len(series.Klines) != 31 {
		t.Fatalf("expected 30 closed + 1 forming = 31 bars, got %d", len(series.Klines))
	}

	closedLow := series.Klines[0].Low
	closedHigh := series.Klines[0].High
	for _, b := range series.Klines[:30] {
		if b.Low < closedLow {
			closedLow = b.Low
		}
		if b.High > closedHigh {
			closedHigh = b.High
		}
	}
	if math.Abs(closedLow-dc.RangeLow) > 1e-6 || math.Abs(closedHigh-dc.RangeHigh) > 1e-6 {
		t.Fatalf("1d series closed range [%.2f ~ %.2f] != 1D Context [%.2f ~ %.2f]", closedLow, closedHigh, dc.RangeLow, dc.RangeHigh)
	}

	// When all bars are closed, strictly return count=30 bars.
	closedOnly := klines[:40]
	seriesClosed := calculateTimeframeSeriesAt(closedOnly, "1d", 30, nowMs)
	if len(seriesClosed.Klines) != 30 {
		t.Fatalf("expected exactly 30 closed bars when no forming bar exists, got %d", len(seriesClosed.Klines))
	}
	if !series.HasTrailingForming || seriesClosed.HasTrailingForming {
		t.Fatalf("expected HasTrailingForming=true/false, got %v/%v", series.HasTrailingForming, seriesClosed.HasTrailingForming)
	}
	if math.Abs(series.ATR14-seriesClosed.ATR14) > 1e-9 {
		t.Fatalf("forming bar polluted ATR14: series=%.6f vs closedOnly=%.6f", series.ATR14, seriesClosed.ATR14)
	}

	// Zero-range newly-opened forming bar (TR=0) must also not shrink ATR14.
	zeroRangeKlines := make([]Kline, len(klines))
	copy(zeroRangeKlines, klines)
	lastClosedPrice := zeroRangeKlines[39].Close
	zeroRangeKlines[40].Open = lastClosedPrice
	zeroRangeKlines[40].High = lastClosedPrice
	zeroRangeKlines[40].Low = lastClosedPrice
	zeroRangeKlines[40].Close = lastClosedPrice
	seriesZeroForming := calculateTimeframeSeriesAt(zeroRangeKlines, "1d", 30, nowMs)
	if math.Abs(seriesZeroForming.ATR14-seriesClosed.ATR14) > 1e-9 {
		t.Fatalf("newly-opened zero-range forming bar shrank ATR14: got %.6f, want %.6f", seriesZeroForming.ATR14, seriesClosed.ATR14)
	}
}

func TestDailyContext_RVTermStructureAndVolumeProfileFormatting(t *testing.T) {
	dc := &DailyContextData{
		RangeDays: 30,
		RangeLow:  50000,
		RangeHigh: 60000,
		VolumeProfile: &VolumeProfileData{
			WindowDays: 30,
			POC:        55000,
			VAL:        52000,
			VAH:        58000,
			HVNs:       []float64{51500, 58500},
		},
		RV: &RVTermStructure{
			RV1d:        48.5,
			HasRV1d:     true,
			RV7d:        52.3,
			HasRV7d:     true,
			RV30d:       61.2,
			HasRV30d:    true,
			RV30dPct90d: 72.0,
			HasRV30dPct: true,
		},
	}

	out := FormatDailyContextPromptLine(dc, 55500)
	for _, want := range []string{
		"1D Context: Range(30d) [50000.00 ~ 60000.00] (pos 55%)",
		"Volume Profile (30d, 1h-approx): POC 55000.00 (+0.9%) | VA [52000.00 ~ 58000.00] (inside VA) | HVN: 51500.00, 58500.00",
		"Realized Vol: 1d 48.5% | 7d 52.3% | 30d 61.2% (90d pct 72%)",
	} {
		if !strings.Contains(out, want) {
			t.Fatalf("expected %q in formatted daily context, got:\n%s", want, out)
		}
	}

	// Verify computeDailyRV computes 7d, 30d, and 90d pct when 130 alternating daily bars are given
	start := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	closes := make([]float64, 130)
	px := 100.0
	for i := range closes {
		if i%2 == 0 {
			px *= 1.02
		} else {
			px *= 0.985
		}
		closes[i] = px
	}
	bars := makeSyntheticDailyKlines(closes, 1.0, 1.0, start, false)
	rv := computeDailyRV(bars)
	if rv == nil || !rv.HasRV7d || !rv.HasRV30d || !rv.HasRV30dPct || rv.RV30d <= 0 {
		t.Fatalf("unexpected computeDailyRV output: %+v", rv)
	}
}
