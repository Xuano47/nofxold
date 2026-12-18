package market

import (
	"bunnytrade/logger"
	"math"
	"sort"
	"sync"
	"time"
)

const (
	vpDefaultBins      = 60
	vpMaxHours         = 720 // 30d
	vpMinHours         = 72  // at least 3d of 1h bars
	vpValueAreaShare   = 0.70
	vpMaxHVNs          = 3
	vpHourMs           = int64(time.Hour / time.Millisecond)
	vpMaxCacheTTL      = time.Hour
	rvHoursPerYear     = 24.0 * 365.0
	rv1dMinBars        = 25 // 24 closed 1h log returns
)

type vpCacheEntry struct {
	vp        *VolumeProfileData
	rv1d      float64
	hasRV1d   bool
	fetchedAt time.Time
}

var vp1hCache sync.Map // marketCacheKey(exchange, symbol) -> vpCacheEntry

// ComputeVolumeProfile approximates multi-day (up to 30d) Volume Profile from closed 1h OHLCV bars.
func ComputeVolumeProfile(klines1h []Kline, nowMs int64, numBins int) *VolumeProfileData {
	closed, _, _ := splitClosedAndForming(klines1h, nowMs)
	if len(closed) < vpMinHours {
		return nil
	}
	if len(closed) > vpMaxHours {
		closed = closed[len(closed)-vpMaxHours:]
	}
	if numBins <= 0 {
		numBins = vpDefaultBins
	}

	minLow := closed[0].Low
	maxHigh := closed[0].High
	for _, b := range closed[1:] {
		if b.Low > 0 && b.Low < minLow {
			minLow = b.Low
		}
		if b.High > maxHigh {
			maxHigh = b.High
		}
	}
	if minLow <= 0 || maxHigh <= minLow {
		return nil
	}

	step := (maxHigh - minLow) / float64(numBins)
	if step <= 0 {
		return nil
	}

	bins := make([]float64, numBins)
	totalVol := 0.0
	for _, b := range closed {
		vol := b.QuoteVolume
		if vol <= 0 && b.Volume > 0 && b.Close > 0 {
			vol = b.Volume * b.Close
		}
		if vol <= 0 {
			continue
		}
		lo := math.Max(minLow, b.Low)
		hi := math.Min(maxHigh, b.High)
		if hi < lo {
			hi = lo
		}
		totalVol += vol

		if hi == lo {
			idx := int((lo - minLow) / step)
			if idx >= numBins {
				idx = numBins - 1
			} else if idx < 0 {
				idx = 0
			}
			bins[idx] += vol
			continue
		}

		firstBin := int(math.Floor((lo - minLow) / step))
		lastBin := int(math.Floor((hi - minLow) / step))
		if firstBin < 0 {
			firstBin = 0
		}
		if lastBin >= numBins {
			lastBin = numBins - 1
		}
		barSpan := hi - lo
		for i := firstBin; i <= lastBin; i++ {
			binStart := minLow + float64(i)*step
			binEnd := binStart + step
			overlap := math.Min(hi, binEnd) - math.Max(lo, binStart)
			if overlap > 0 {
				bins[i] += vol * (overlap / barSpan)
			}
		}
	}
	if totalVol <= 0 {
		return nil
	}

	pocIdx := 0
	for i := 1; i < numBins; i++ {
		if bins[i] > bins[pocIdx] {
			pocIdx = i
		}
	}
	poc := minLow + (float64(pocIdx)+0.5)*step

	// Expand 70% Value Area greedily outward from POC.
	left, right := pocIdx, pocIdx
	acc := bins[pocIdx]
	target := totalVol * vpValueAreaShare
	for acc < target && (left > 0 || right < numBins-1) {
		leftVol := -1.0
		if left > 0 {
			leftVol = bins[left-1]
		}
		rightVol := -1.0
		if right < numBins-1 {
			rightVol = bins[right+1]
		}
		if rightVol > leftVol {
			right++
			acc += bins[right]
		} else if leftVol >= 0 {
			left--
			acc += bins[left]
		} else {
			break
		}
	}
	val := minLow + float64(left)*step
	vah := minLow + float64(right+1)*step

	// Extract up to 3 distinct secondary High Volume Nodes spaced away from POC and each other.
	type peak struct {
		idx int
		vol float64
	}
	var peaks []peak
	for i := 1; i < numBins-1; i++ {
		if bins[i] <= 0 {
			continue
		}
		if bins[i] >= bins[i-1] && bins[i] >= bins[i+1] {
			diff := i - pocIdx
			if diff < 0 {
				diff = -diff
			}
			if diff <= 2 {
				continue
			}
			peaks = append(peaks, peak{idx: i, vol: bins[i]})
		}
	}
	sort.Slice(peaks, func(i, j int) bool {
		if peaks[i].vol != peaks[j].vol {
			return peaks[i].vol > peaks[j].vol
		}
		return peaks[i].idx < peaks[j].idx
	})

	var hvns []float64
	var pickedIdx []int
	for _, p := range peaks {
		if len(hvns) >= vpMaxHVNs {
			break
		}
		tooClose := false
		for _, prev := range pickedIdx {
			d := p.idx - prev
			if d < 0 {
				d = -d
			}
			if d < 3 {
				tooClose = true
				break
			}
		}
		if tooClose {
			continue
		}
		pickedIdx = append(pickedIdx, p.idx)
		hvns = append(hvns, minLow+(float64(p.idx)+0.5)*step)
	}
	sort.Float64s(hvns)

	days := len(closed) / 24
	if days < 3 {
		days = 3
	}

	return &VolumeProfileData{
		WindowDays:      days,
		POC:             poc,
		VAH:             vah,
		VAL:             val,
		HVNs:            hvns,
		LastClosedClose: closed[len(closed)-1].CloseTime,
	}
}

// ComputeRV1dFrom1h computes 24h annualized realized volatility (%) from the last 24 closed 1h log returns.
func ComputeRV1dFrom1h(klines1h []Kline, nowMs int64) (float64, bool) {
	closed, _, _ := splitClosedAndForming(klines1h, nowMs)
	if len(closed) < rv1dMinBars {
		return 0, false
	}
	return calcAnnualizedLogReturnRV(closed[len(closed)-rv1dMinBars:], rvHoursPerYear)
}

func calcAnnualizedLogReturnRV(bars []Kline, periodsPerYear float64) (float64, bool) {
	if len(bars) < 3 {
		return 0, false
	}
	rets := make([]float64, 0, len(bars)-1)
	sum := 0.0
	for i := 1; i < len(bars); i++ {
		if bars[i-1].Close <= 0 || bars[i].Close <= 0 {
			return 0, false
		}
		r := math.Log(bars[i].Close / bars[i-1].Close)
		rets = append(rets, r)
		sum += r
	}
	if len(rets) < 2 {
		return 0, false
	}
	mean := sum / float64(len(rets))
	varSq := 0.0
	for _, r := range rets {
		d := r - mean
		varSq += d * d
	}
	variance := varSq / float64(len(rets)-1)
	return math.Sqrt(variance*periodsPerYear) * 100.0, true
}

func getVolumeProfileAndRV1d(symbol, exchange string, isXyzAsset bool, existing1h []Kline) (*VolumeProfileData, float64, bool) {
	symbol = Normalize(symbol)
	exchange = normalizeMarketExchange(exchange)
	cacheKey := marketCacheKey(exchange, symbol)
	now := time.Now()
	nowMs := now.UnixMilli()

	// Prefer fresher caller 1h klines for 1d RV when available (zero extra network calls).
	freshRV1d, hasFreshRV1d := ComputeRV1dFrom1h(existing1h, nowMs)

	if cached, ok := vp1hCache.Load(cacheKey); ok {
		entry := cached.(vpCacheEntry)
		if now.Sub(entry.fetchedAt) < vpMaxCacheTTL && entry.vp != nil && entry.vp.LastClosedClose > 0 && nowMs < entry.vp.LastClosedClose+vpHourMs {
			if hasFreshRV1d {
				return entry.vp, freshRV1d, true
			}
			return entry.vp, entry.rv1d, entry.hasRV1d
		}
	}

	var k1h []Kline
	if len(existing1h) >= vpMaxHours {
		k1h = existing1h
	} else {
		var err error
		k1h, err = getKlinesWithFallback(symbol, "1h", exchange, vpMaxHours+1)
		if err != nil {
			logger.Infof("⚠️ Failed to get %s 1h history for Volume Profile (%s): %v", symbol, exchange, err)
			if isXyzAsset {
				return nil, freshRV1d, hasFreshRV1d
			}
			return nil, freshRV1d, hasFreshRV1d
		}
	}

	vp := ComputeVolumeProfile(k1h, nowMs, vpDefaultBins)
	rv1d, hasRV1d := freshRV1d, hasFreshRV1d
	if !hasRV1d {
		rv1d, hasRV1d = ComputeRV1dFrom1h(k1h, nowMs)
	}
	if vp != nil {
		vp1hCache.Store(cacheKey, vpCacheEntry{
			vp:        vp,
			rv1d:      rv1d,
			hasRV1d:   hasRV1d,
			fetchedAt: now,
		})
	}
	return vp, rv1d, hasRV1d
}
