package market

import (
	"fmt"
	"math"
	"bunnytrade/logger"
	"strings"
	"sync"
	"time"
)

const (
	dailyContextFetchLimit         = 200
	dailyContextRangeMaxDays       = 30
	dailyContextMinDays            = 3
	dailyContextEMA20SlopeLag      = 3
	dailyContextEMA50SlopeLag      = 5
	dailyContextSlopeFlatThreshold = 0.3
	dailyContextMaxCacheTTL        = time.Hour
	dailyContextDayMs              = int64(24 * time.Hour / time.Millisecond)
	dailyRVDaysPerYear             = 365.0
)

type dailyContextCacheEntry struct {
	data      *DailyContextData
	fetchedAt time.Time
}

var dailyContextCache sync.Map // marketCacheKey(exchange, symbol) -> dailyContextCacheEntry

func isDailyContextFresh(entry dailyContextCacheEntry, now time.Time) bool {
	if now.Sub(entry.fetchedAt) >= dailyContextMaxCacheTTL {
		return false
	}
	if entry.data != nil && entry.data.LastClosedClose > 0 {
		return now.UnixMilli() < entry.data.LastClosedClose+dailyContextDayMs
	}
	return now.UTC().Format("2006-01-02") == entry.fetchedAt.UTC().Format("2006-01-02")
}

func computeClosedEMASeries(bars []Kline, period int) []float64 {
	if period <= 0 || len(bars) < period {
		return nil
	}
	sum := 0.0
	for i := 0; i < period; i++ {
		sum += bars[i].Close
	}
	ema := sum / float64(period)
	out := make([]float64, 0, len(bars)-period+1)
	out = append(out, ema)

	multiplier := 2.0 / float64(period+1)
	for i := period; i < len(bars); i++ {
		ema = (bars[i].Close-ema)*multiplier + ema
		out = append(out, ema)
	}
	return out
}

func computeDailyContext(klines []Kline, nowMs int64) *DailyContextData {
	closed := klines
	if len(closed) > 0 && closed[len(closed)-1].CloseTime > 0 && closed[len(closed)-1].CloseTime > nowMs {
		closed = closed[:len(closed)-1]
	}
	if len(closed) < dailyContextMinDays {
		return nil
	}

	rangeDays := len(closed)
	if rangeDays > dailyContextRangeMaxDays {
		rangeDays = dailyContextRangeMaxDays
	}

	window := closed[len(closed)-rangeDays:]
	rangeLow := window[0].Low
	rangeHigh := window[0].High
	for _, b := range window[1:] {
		if b.Low < rangeLow {
			rangeLow = b.Low
		}
		if b.High > rangeHigh {
			rangeHigh = b.High
		}
	}

	dc := &DailyContextData{
		RangeDays:       rangeDays,
		RangeLow:        rangeLow,
		RangeHigh:       rangeHigh,
		LastClosedClose: closed[len(closed)-1].CloseTime,
	}

	if series20 := computeClosedEMASeries(closed, 20); len(series20) > 0 {
		dc.HasEMA20 = true
		dc.EMA20 = series20[len(series20)-1]
		if len(series20) > dailyContextEMA20SlopeLag {
			if prev := series20[len(series20)-1-dailyContextEMA20SlopeLag]; prev > 0 {
				dc.HasEMA20Slope = true
				dc.EMA20SlopePct = ((dc.EMA20 - prev) / prev) * 100
			}
		}
	}

	if series50 := computeClosedEMASeries(closed, 50); len(series50) > 0 {
		dc.HasEMA50 = true
		dc.EMA50 = series50[len(series50)-1]
		if len(series50) > dailyContextEMA50SlopeLag {
			if prev := series50[len(series50)-1-dailyContextEMA50SlopeLag]; prev > 0 {
				dc.HasEMA50Slope = true
				dc.EMA50SlopePct = ((dc.EMA50 - prev) / prev) * 100
			}
		}
	}

	dc.RV = computeDailyRV(closed)
	return dc
}

func computeDailyRV(closed []Kline) *RVTermStructure {
	if len(closed) < 8 {
		return nil
	}
	rv := &RVTermStructure{}
	if v7, ok := calcAnnualizedLogReturnRV(closed[len(closed)-8:], dailyRVDaysPerYear); ok {
		rv.RV7d = v7
		rv.HasRV7d = true
	}
	if len(closed) >= 31 {
		if v30, ok := calcAnnualizedLogReturnRV(closed[len(closed)-31:], dailyRVDaysPerYear); ok {
			rv.RV30d = v30
			rv.HasRV30d = true

			// Compute 90d percentile rank using trailing rolling 30d windows when >= 60 daily bars exist.
			maxStart := len(closed) - 31
			minStart := maxStart - 90
			if minStart < 0 {
				minStart = 0
			}
			var samples []float64
			for s := minStart; s <= maxStart; s++ {
				if val, okW := calcAnnualizedLogReturnRV(closed[s:s+31], dailyRVDaysPerYear); okW {
					samples = append(samples, val)
				}
			}
			if len(samples) >= 30 {
				leCount := 0
				for _, sv := range samples {
					if sv <= v30 {
						leCount++
					}
				}
				rv.RV30dPct90d = (float64(leCount) / float64(len(samples))) * 100.0
				rv.HasRV30dPct = true
			}
		}
	}
	if !rv.HasRV7d && !rv.HasRV30d {
		return nil
	}
	return rv
}

func cloneDailyContext(dc *DailyContextData) *DailyContextData {
	if dc == nil {
		return nil
	}
	out := *dc
	if dc.RV != nil {
		rvCopy := *dc.RV
		out.RV = &rvCopy
	}
	return &out
}

func getDailyContextWithExchange(symbol, exchange string, isXyzAsset bool, existing1d []Kline) *DailyContextData {
	return getDailyContextWith1h(symbol, exchange, isXyzAsset, existing1d, nil)
}

func getDailyContextWith1h(symbol, exchange string, isXyzAsset bool, existing1d, existing1h []Kline) *DailyContextData {
	symbol = Normalize(symbol)
	exchange = normalizeMarketExchange(exchange)
	now := time.Now()
	cacheKey := marketCacheKey(exchange, symbol)

	var base *DailyContextData
	if len(existing1d) > 0 {
		base = computeDailyContext(existing1d, now.UnixMilli())
		dailyContextCache.Store(cacheKey, dailyContextCacheEntry{data: base, fetchedAt: now})
	} else if cached, ok := dailyContextCache.Load(cacheKey); ok {
		entry := cached.(dailyContextCacheEntry)
		if isDailyContextFresh(entry, now) {
			base = entry.data
		}
	}

	if base == nil && len(existing1d) == 0 {
		klines, err := getKlinesWithFallback(symbol, "1d", exchange, dailyContextFetchLimit)
		if err != nil {
			logger.Infof("⚠️ Failed to get %s 1d context (%s): %v", symbol, exchange, err)
		} else {
			base = computeDailyContext(klines, now.UnixMilli())
			dailyContextCache.Store(cacheKey, dailyContextCacheEntry{data: base, fetchedAt: now})
		}
	}

	vp, rv1d, hasRV1d := getVolumeProfileAndRV1d(symbol, exchange, isXyzAsset, existing1h)
	if base == nil && vp == nil && !hasRV1d {
		return nil
	}

	out := cloneDailyContext(base)
	if out == nil {
		out = &DailyContextData{}
	}
	if vp != nil {
		out.VolumeProfile = vp
	}
	if hasRV1d {
		if out.RV == nil {
			out.RV = &RVTermStructure{}
		}
		out.RV.RV1d = rv1d
		out.RV.HasRV1d = true
	}
	return out
}

func formatDailyEMA(label string, emaVal, currentPrice float64, hasSlope bool, slopePct float64) string {
	valStr := formatPriceWithDynamicPrecision(emaVal)
	var details []string
	if emaVal > 0 && currentPrice > 0 {
		distPct := ((currentPrice - emaVal) / emaVal) * 100
		details = append(details, fmt.Sprintf("%+.1f%%", distPct))
	}
	if hasSlope {
		slopeStr := "slope→"
		if slopePct >= dailyContextSlopeFlatThreshold {
			slopeStr = "slope↑"
		} else if slopePct <= -dailyContextSlopeFlatThreshold {
			slopeStr = "slope↓"
		}
		details = append(details, slopeStr)
	}
	if len(details) == 0 {
		return fmt.Sprintf("%s %s", label, valStr)
	}
	return fmt.Sprintf("%s %s (%s)", label, valStr, strings.Join(details, ", "))
}

// FormatDailyContextPromptLine formats per-coin closed 1D range, EMA context, 30d Volume Profile, and RV term structure.
func FormatDailyContextPromptLine(dc *DailyContextData, currentPrice float64) string {
	if dc == nil {
		return ""
	}

	var lines []string
	if dc.RangeDays >= dailyContextMinDays && dc.RangeLow > 0 && dc.RangeHigh > 0 {
		lowStr := formatPriceWithDynamicPrecision(dc.RangeLow)
		highStr := formatPriceWithDynamicPrecision(dc.RangeHigh)
		rangePart := fmt.Sprintf("Range(%dd) [%s ~ %s]", dc.RangeDays, lowStr, highStr)

		if dc.RangeHigh > dc.RangeLow && currentPrice > 0 {
			posPct := ((currentPrice - dc.RangeLow) / (dc.RangeHigh - dc.RangeLow)) * 100
			posInt := int(math.Round(posPct))
			switch {
			case currentPrice < dc.RangeLow:
				if posInt >= 0 {
					rangePart += fmt.Sprintf(" (pos %.1f%%, new %dd low)", posPct, dc.RangeDays)
				} else {
					rangePart += fmt.Sprintf(" (pos %d%%, new %dd low)", posInt, dc.RangeDays)
				}
			case currentPrice > dc.RangeHigh:
				if posInt <= 100 {
					rangePart += fmt.Sprintf(" (pos %.1f%%, new %dd high)", posPct, dc.RangeDays)
				} else {
					rangePart += fmt.Sprintf(" (pos %d%%, new %dd high)", posInt, dc.RangeDays)
				}
			default:
				rangePart += fmt.Sprintf(" (pos %d%%)", posInt)
			}
		}

		parts := []string{rangePart}
		if dc.HasEMA20 && dc.EMA20 > 0 {
			parts = append(parts, formatDailyEMA("EMA20", dc.EMA20, currentPrice, dc.HasEMA20Slope, dc.EMA20SlopePct))
		}
		if dc.HasEMA50 && dc.EMA50 > 0 {
			parts = append(parts, formatDailyEMA("EMA50", dc.EMA50, currentPrice, dc.HasEMA50Slope, dc.EMA50SlopePct))
		}
		lines = append(lines, "1D Context: "+strings.Join(parts, " | "))
	}

	if dc.VolumeProfile != nil && dc.VolumeProfile.POC > 0 {
		vp := dc.VolumeProfile
		pocStr := formatPriceWithDynamicPrecision(vp.POC)
		if currentPrice > 0 {
			distPct := ((currentPrice - vp.POC) / vp.POC) * 100
			pocStr += fmt.Sprintf(" (%+.1f%%)", distPct)
		}
		vaPos := ""
		if currentPrice > 0 && vp.VAH > vp.VAL {
			switch {
			case currentPrice > vp.VAH:
				vaPos = " (above VAH)"
			case currentPrice < vp.VAL:
				vaPos = " (below VAL)"
			default:
				vaPos = " (inside VA)"
			}
		}
		vpLine := fmt.Sprintf("Volume Profile (%dd, 1h-approx): POC %s | VA [%s ~ %s]%s",
			vp.WindowDays, pocStr,
			formatPriceWithDynamicPrecision(vp.VAL),
			formatPriceWithDynamicPrecision(vp.VAH),
			vaPos)
		if len(vp.HVNs) > 0 {
			hvnStrs := make([]string, len(vp.HVNs))
			for i, h := range vp.HVNs {
				hvnStrs[i] = formatPriceWithDynamicPrecision(h)
			}
			vpLine += " | HVN: " + strings.Join(hvnStrs, ", ")
		}
		lines = append(lines, vpLine)
	}

	if dc.RV != nil {
		var rvParts []string
		if dc.RV.HasRV1d {
			rvParts = append(rvParts, fmt.Sprintf("1d %.1f%%", dc.RV.RV1d))
		}
		if dc.RV.HasRV7d {
			rvParts = append(rvParts, fmt.Sprintf("7d %.1f%%", dc.RV.RV7d))
		}
		if dc.RV.HasRV30d {
			if dc.RV.HasRV30dPct {
				rvParts = append(rvParts, fmt.Sprintf("30d %.1f%% (90d pct %.0f%%)", dc.RV.RV30d, dc.RV.RV30dPct90d))
			} else {
				rvParts = append(rvParts, fmt.Sprintf("30d %.1f%%", dc.RV.RV30d))
			}
		}
		if len(rvParts) > 0 {
			lines = append(lines, "Realized Vol: "+strings.Join(rvParts, " | "))
		}
	}

	return strings.Join(lines, "\n")
}
