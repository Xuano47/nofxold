package market

import (
	"math"
	"testing"
	"time"
)

func TestComputeVolumeProfile_POCValueAreaHVNs(t *testing.T) {
	const hourMs = int64(time.Hour / time.Millisecond)
	start := int64(1_760_000_000_000)
	nowMs := start + 240*hourMs + 10_000 // 240 closed bars (10d)

	bars := make([]Kline, 0, 240)
	for i := 0; i < 240; i++ {
		ot := start + int64(i)*hourMs
		var lo, hi, qv float64
		switch {
		case i < 120:
			// Main cluster around 100..102 => POC must land ~101
			lo, hi, qv = 100.0, 102.0, 10_000_000
		case i < 180:
			// Secondary HVN around 114..116
			lo, hi, qv = 114.0, 116.0, 4_000_000
		default:
			// Sparse low-volume tail 103..113
			lo, hi, qv = 103.0, 113.0, 500_000
		}
		bars = append(bars, Kline{
			OpenTime:    ot,
			CloseTime:   ot + hourMs - 1,
			Open:        (lo + hi) / 2,
			High:        hi,
			Low:         lo,
			Close:       (lo + hi) / 2,
			QuoteVolume: qv,
		})
	}

	vp := ComputeVolumeProfile(bars, nowMs, 60)
	if vp == nil {
		t.Fatalf("expected non-nil VolumeProfileData")
	}
	if vp.WindowDays != 10 {
		t.Fatalf("expected WindowDays=10, got %d", vp.WindowDays)
	}
	if vp.POC < 99.8 || vp.POC > 102.2 {
		t.Fatalf("expected POC near 100..102 cluster, got %.2f", vp.POC)
	}
	if vp.VAL >= vp.POC || vp.VAH <= vp.POC {
		t.Fatalf("invalid VA ordering: VAL=%.2f POC=%.2f VAH=%.2f", vp.VAL, vp.POC, vp.VAH)
	}
	foundSecondary := false
	for _, h := range vp.HVNs {
		if h >= 113.5 && h <= 116.5 {
			foundSecondary = true
		}
	}
	if !foundSecondary {
		t.Fatalf("expected HVN near 114..116, got %+v", vp.HVNs)
	}
}

func TestComputeRV1dFrom1h(t *testing.T) {
	const hourMs = int64(time.Hour / time.Millisecond)
	start := int64(1_760_000_000_000)
	nowMs := start + 30*hourMs + 10_000

	bars := make([]Kline, 30)
	px := 100.0
	for i := 0; i < 30; i++ {
		if i%2 == 0 {
			px *= math.Exp(0.01)
		} else {
			px *= math.Exp(-0.01)
		}
		bars[i] = Kline{
			OpenTime:  start + int64(i)*hourMs,
			CloseTime: start + int64(i+1)*hourMs - 1,
			Close:     px,
		}
	}
	rv, ok := ComputeRV1dFrom1h(bars, nowMs)
	if !ok || rv <= 0 {
		t.Fatalf("expected positive RV1d, got rv=%.2f ok=%v", rv, ok)
	}
	// Alternating ±1% hourly moves => sample std ~ 1.02% -> annualized ~ sqrt(8760)*1.02% ~ 95.5%
	if rv < 80 || rv > 115 {
		t.Fatalf("unexpected annualized RV1d=%.2f%%", rv)
	}
}
