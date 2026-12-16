package market

import (
	"context"
	"math"
	"os"
	"testing"
	"time"
)

func makeClosed1hKlines(baseOpenMs int64, closes []float64, quoteVols []float64, takerBuyRatios []float64) []Kline {
	out := make([]Kline, len(closes))
	for i := range closes {
		qv := 1_000_000.0
		if i < len(quoteVols) && quoteVols[i] > 0 {
			qv = quoteVols[i]
		}
		tbRatio := 0.50
		if i < len(takerBuyRatios) {
			tbRatio = takerBuyRatios[i]
		}
		openMs := baseOpenMs + int64(i)*3_600_000
		out[i] = Kline{
			OpenTime:            openMs,
			Open:                closes[i],
			High:                closes[i] * 1.01,
			Low:                 closes[i] * 0.99,
			Close:               closes[i],
			CloseTime:           openMs + 3_599_999,
			QuoteVolume:         qv,
			TakerBuyQuoteVolume: qv * tbRatio,
		}
	}
	return out
}

func TestShortPool_EvalSqueezeExhaustion(t *testing.T) {
	base := time.Date(2026, 12, 16, 0, 0, 0, 0, time.UTC).UnixMilli()
	closes := make([]float64, 26)
	ratios := make([]float64, 26)
	for i := 0; i < 25; i++ {
		closes[i] = 100.0 + float64(i)*0.6 // ~114.4 at idx 24
		ratios[i] = 0.55
	}
	// idx 25: up +12% over idx 1 (100.6 -> 112.67), 1h drop -1.5% (114.4 -> 112.68), takerBuy=42%
	closes[25] = closes[24] * 0.980 // -2.0% 1h drop
	ratios[25] = 0.42

	klines := makeClosed1hKlines(base, closes, nil, ratios)
	// BTC flat (0% 24h), settled funding -0.05% -> triggers
	ok, cand := evalSqueezeExhaustion("TESTUSDT", klines, 0.0, 0.0, -0.0005, 5_000_000)
	if !ok {
		t.Fatalf("expected squeeze_exhaustion to trigger")
	}
	if cand.Strategy != "squeeze_exhaustion" || cand.Symbol != "TESTUSDT" {
		t.Fatalf("unexpected candidate metadata: %+v", cand)
	}
	if math.Abs(cand.FundingRatePct-(-0.05)) > 1e-6 {
		t.Fatalf("unexpected funding rate pct: %v", cand.FundingRatePct)
	}

	// Funding slightly positive -> must NOT trigger
	if okPos, _ := evalSqueezeExhaustion("TESTUSDT", klines, 0.0, 0.0, 0.0001, 5_000_000); okPos {
		t.Fatalf("expected positive funding to reject squeeze_exhaustion")
	}
}

func TestShortPool_EvalWeakNewShort(t *testing.T) {
	base := time.Date(2026, 12, 16, 0, 0, 0, 0, time.UTC).UnixMilli()
	closes := make([]float64, 26)
	qvols := make([]float64, 26)
	ratios := make([]float64, 26)
	for i := 0; i < 26; i++ {
		closes[i] = 100.0
		qvols[i] = 1_000_000.0
		ratios[i] = 0.48
	}
	// Last 4 bars (idx 22..25): weak vs BTC, takerSell dominant (42%), 1h drop -1.5%, 2.5x volume
	closes[22] = 99.0
	closes[23] = 98.0
	closes[24] = 97.5
	closes[25] = 95.8 // vs idx 21 (100.0) = -4.2%; vs idx 24 = -1.74%
	qvols[25] = 2_500_000.0
	ratios[22], ratios[23], ratios[24], ratios[25] = 0.42, 0.42, 0.42, 0.40

	klines := makeClosed1hKlines(base, closes, qvols, ratios)
	ok, cand := evalWeakNewShort("WEAKUSDT", klines, 0.0, 0.0, 0.05, 0.0001, 10_000_000)
	if !ok {
		t.Fatalf("expected weak_new_short to trigger")
	}
	if cand.Strategy != "weak_new_short" || cand.VolRatio1h < 2.0 || cand.OIChg4hPct < 4.0 {
		t.Fatalf("unexpected weak candidate: %+v", cand)
	}

	// OI declining (-5%) means long flush rather than new short -> must NOT trigger
	if okFlush, _ := evalWeakNewShort("WEAKUSDT", klines, 0.0, 0.0, -0.05, 0.0001, 10_000_000); okFlush {
		t.Fatalf("expected negative OI change to reject weak_new_short")
	}
}

func TestShortPool_MergeWindowExpiryAndSort(t *testing.T) {
	now := time.Date(2026, 12, 16, 14, 1, 0, 0, time.UTC)
	existing := map[string]ShortPoolCandidate{
		"EXPIREDUSDT": {
			Symbol:       "EXPIREDUSDT",
			Strategy:     "squeeze_exhaustion",
			TriggeredAt:  now.Add(-7 * time.Hour),
			TriggerPrice: 10.0,
		},
		"EXTENDEDUSDT": {
			Symbol:       "EXTENDEDUSDT",
			Strategy:     "squeeze_exhaustion",
			TriggeredAt:  now.Add(-2 * time.Hour),
			TriggerPrice: 100.0,
			RankScore:    25.0,
		},
	}
	incoming := []ShortPoolCandidate{
		{
			Symbol:       "WEAKUSDT",
			Strategy:     "weak_new_short",
			TriggeredAt:  now.Add(-1 * time.Minute),
			TriggerPrice: 50.0,
			RankScore:    8.0,
		},
		{
			Symbol:       "FRESHUSDT",
			Strategy:     "squeeze_exhaustion",
			TriggeredAt:  now.Add(-1 * time.Minute),
			TriggerPrice: 20.0,
			RankScore:    15.0,
		},
	}
	livePrices := map[string]float64{
		"EXTENDEDUSDT": 92.0, // -8% since trigger -> ExtendedDrop=true -> sorted last!
		"WEAKUSDT":     49.5, // -1%
		"FRESHUSDT":    19.8, // -1%
	}

	merged := mergeShortPoolWindow(existing, incoming, livePrices, now, 6*time.Hour)
	if len(merged) != 3 {
		t.Fatalf("expected 3 active candidates after 6h pruning, got %d", len(merged))
	}
	// Expected priority: FRESHUSDT (non-extended squeeze) -> WEAKUSDT (non-extended weak) -> EXTENDEDUSDT (-8% extended drop)
	if merged[0].Symbol != "FRESHUSDT" || merged[1].Symbol != "WEAKUSDT" || merged[2].Symbol != "EXTENDEDUSDT" {
		t.Fatalf("unexpected priority sort order: %+v", merged)
	}
	if !merged[2].ExtendedDrop || math.Abs(merged[2].ChangeSincePct-(-8.0)) > 1e-6 {
		t.Fatalf("expected EXTENDEDUSDT to have ExtendedDrop=true and -8%% change, got %+v", merged[2])
	}
}

func TestShortPool_LiveSmoke(t *testing.T) {
	if os.Getenv("NOFX_LIVE_TEST") != "1" {
		t.Skip("set NOFX_LIVE_TEST=1 to run live Binance Short Pool scan")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	snap, err := ScanShortPoolOnce(ctx)
	if err != nil {
		t.Fatalf("live ScanShortPoolOnce failed: %v", err)
	}
	if snap.ScannedCount == 0 {
		t.Fatalf("expected non-zero stage-2 scanned symbols")
	}
	t.Logf("live short pool scanned=%d candidates=%d updated=%s", snap.ScannedCount, len(snap.Candidates), snap.UpdatedAt.Format(time.RFC3339))
}
