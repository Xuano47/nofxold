package market

import (
	"math"
	"strings"
	"testing"
	"time"
)

func makeSpotPerpBars(startOpen int64, n int, stepMs int64, closePx, qvol, tbRatio float64, includeForming bool) []Kline {
	out := make([]Kline, 0, n+1)
	for i := 0; i < n; i++ {
		ot := startOpen + int64(i)*stepMs
		out = append(out, Kline{
			OpenTime:            ot,
			CloseTime:           ot + stepMs - 1,
			Open:                closePx,
			High:                closePx * 1.01,
			Low:                 closePx * 0.99,
			Close:               closePx,
			QuoteVolume:         qvol,
			TakerBuyQuoteVolume: qvol * tbRatio,
		})
	}
	if includeForming {
		ot := startOpen + int64(n)*stepMs
		out = append(out, Kline{
			OpenTime:            ot,
			CloseTime:           ot + stepMs - 1,
			Close:               closePx,
			QuoteVolume:         qvol * 0.2,
			TakerBuyQuoteVolume: qvol * 0.1,
		})
	}
	return out
}

func TestComputeSpotPerpDivergence_DivergenceAndAlignment(t *testing.T) {
	const hourMs = int64(time.Hour / time.Millisecond)
	start := int64(1_760_000_000_000)
	nowMs := start + 5*hourMs + 10_000 // bar index 5 is forming, 0..4 closed

	// 4h perp: all buying (+10% ratio), 4h spot: all selling (-10% ratio) -> div_perp_buy_spot_sell
	perp := makeSpotPerpBars(start, 5, hourMs, 50100, 100_000_000, 0.55, true)
	spot := makeSpotPerpBars(start, 5, hourMs, 50000, 40_000_000, 0.45, true)

	sp := ComputeSpotPerpDivergence("BTCUSDT", 50100, perp, spot, nowMs)
	if sp == nil {
		t.Fatalf("expected non-nil SpotPerpData")
	}
	if math.Abs(sp.PerpSpotBasisPct-0.2) > 1e-6 {
		t.Fatalf("expected basis +0.2%%, got %.6f", sp.PerpSpotBasisPct)
	}
	if math.Abs(sp.SpotPerpVolRatio1-40.0) > 1e-6 || !sp.Has4h || math.Abs(sp.SpotPerpVolRatio4-40.0) > 1e-6 {
		t.Fatalf("unexpected spot/perp vol ratio: 1h=%.2f 4h=%.2f", sp.SpotPerpVolRatio1, sp.SpotPerpVolRatio4)
	}
	if sp.Aligned1h != "div_perp_buy_spot_sell" || sp.Aligned4h != "div_perp_buy_spot_sell" {
		t.Fatalf("expected div_perp_buy_spot_sell, got 1h=%q 4h=%q", sp.Aligned1h, sp.Aligned4h)
	}
	if math.Abs(sp.PerpDelta1hRatio-10.0) > 1e-6 || math.Abs(sp.PerpDelta4hRatio-10.0) > 1e-6 {
		t.Fatalf("expected perp delta ratios +10.0%%, got 1h=%.4f 4h=%.4f", sp.PerpDelta1hRatio, sp.PerpDelta4hRatio)
	}

	out := FormatSpotPerpPrompt(sp)
	if !strings.Contains(out, "Spot vs Perp (BTCUSDT, closed 1h/4h):") ||
		!strings.Contains(out, "vs perp +10.00M (+10.0%) [div_perp_buy_spot_sell]") ||
		!strings.Contains(out, "vs perp +40.00M (+10.0%) [div_perp_buy_spot_sell]") {
		t.Fatalf("unexpected prompt formatting:\n%s", out)
	}

	// Neutral zone check when |spotRatio| < 2%
	spotNeutral := makeSpotPerpBars(start, 5, hourMs, 50000, 40_000_000, 0.505, false) // +1% ratio < 2%
	spNeu := ComputeSpotPerpDivergence("BTCUSDT", 50000, perp, spotNeutral, nowMs)
	if spNeu == nil || spNeu.Aligned1h != "neutral" {
		t.Fatalf("expected neutral below 2%% threshold, got %+v", spNeu)
	}
}
