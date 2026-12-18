package market

import (
	"context"
	"encoding/json"
	"math"
	"os"
	"testing"
	"time"
)

func buildTestKlines(n int, closePrices []float64) []Kline {
	baseOpen := int64(1_760_000_000_000)
	const bar4Ms = int64(4 * 3_600_000)
	out := make([]Kline, n)
	for i := 0; i < n; i++ {
		c := 100.0
		if i < len(closePrices) {
			c = closePrices[i]
		} else if len(closePrices) > 0 {
			c = closePrices[len(closePrices)-1]
		}
		out[i] = Kline{
			OpenTime:            baseOpen + int64(i)*bar4Ms,
			Open:                c * 0.995,
			High:                c * 1.02,
			Low:                 c * 0.985,
			Close:               c,
			Volume:              1000,
			CloseTime:           baseOpen + int64(i+1)*bar4Ms - 1,
			QuoteVolume:         500_000,
			TakerBuyQuoteVolume: 200_000,
		}
	}
	return out
}

func TestShortPool_DropUnclosedBar(t *testing.T) {
	klines := buildTestKlines(3, nil)
	nowMs := klines[1].CloseTime + 1000 // bar 2 is unclosed
	closed := dropUnclosedBar(klines, nowMs)
	if len(closed) != 2 {
		t.Fatalf("expected 2 closed bars, got %d", len(closed))
	}
}

func TestShortPool_ComputeMetaShortFeatures(t *testing.T) {
	model, err := GetMetaShortModel()
	if err != nil {
		t.Fatalf("GetMetaShortModel: %v", err)
	}

	// Build 25 closed 4h bars with a +22% pump and last-4h -2% pullback
	closes := make([]float64, 25)
	for i := 0; i < 19; i++ {
		closes[i] = 100.0
	}
	for i := 19; i < 24; i++ {
		closes[i] = 122.0
	}
	closes[24] = 119.5 // ~ -2.05% 4h pullback, +19.5% vs 24h ago (idx=18 -> 100.0)

	klines := buildTestKlines(25, closes)
	klines[24].Open = 122.0
	klines[24].High = 124.0
	klines[24].Low = 119.0
	klines[24].TakerBuyQuoteVolume = 180_000 // 36% taker buy

	// 1. Funnel rejection when funding is positive
	_, _, passPos := computeMetaShortFeatures(klines, 0.0, 0.0, metaAuxFeatures{
		FundingRate:      0.0001,
		FundingIntervalH: 8,
		FundingSettledOK: true,
	}, model.FunnelRules)
	if passPos {
		t.Fatalf("expected positive funding to fail funnel")
	}

	// 2. FundGuard rejection when 1h-interval funding <= -0.20%
	_, _, passGuard := computeMetaShortFeatures(klines, 0.0, 0.0, metaAuxFeatures{
		FundingRate:      -0.0025,
		FundingIntervalH: 1,
		FundingSettledOK: true,
	}, model.FunnelRules)
	if passGuard {
		t.Fatalf("expected extreme 1h negative funding to be blocked by FundGuard")
	}

	// 3. Valid negative funding + partial NaNs passes funnel and scores cleanly
	feats, vol24h, passOK := computeMetaShortFeatures(klines, 0.01, 0.0, metaAuxFeatures{
		FundingRate:       -0.0005,
		FundingChg24h:     math.NaN(),
		PremiumClose:      math.NaN(),
		PremiumRetrace24h: math.NaN(),
		OIChg4h:           math.NaN(),
		OIChg24h:          0.15,
		OIDrawdown48h:     math.NaN(),
		VolToOI:           math.NaN(),
		SpotPerpRatio4h:   0.0,
		CumFunding48h:     -0.003,
		FundingRetrace48h: 0.0002,
		FundingIntervalH:  4,
		FundingToCap:      -0.0005 / 0.02,
		DaysSinceListing:  120.0,
		FundingSettledOK:  true,
	}, model.FunnelRules)
	if !passOK {
		t.Fatalf("expected squeeze pullback to pass funnel")
	}
	if vol24h <= 0 {
		t.Fatalf("expected positive vol24hUSD, got %.2f", vol24h)
	}
	if math.Abs(feats[0]-(0.195-0.01)) > 1e-9 {
		t.Fatalf("unexpected rel_btc_24h: %.6f", feats[0])
	}
	if !math.IsNaN(feats[8]) {
		t.Fatalf("expected NaN oi_chg_4h to stay NaN for LightGBM")
	}
	if math.Abs(feats[19]-(0.15-0.195)) > 1e-9 {
		t.Fatalf("unexpected oi_price_div_24h: %.6f", feats[19])
	}
	if feats[23] != 0.0 {
		t.Fatalf("expected is_1h_funding=0.0 for 4h interval, got %.1f", feats[23])
	}
	if math.Abs(feats[25]-120.0) > 1e-9 {
		t.Fatalf("unexpected days_since_listing: %.6f", feats[25])
	}

	score := model.Predict(feats)
	if score <= 0 || score >= 1 || math.IsNaN(score) {
		t.Fatalf("invalid predicted MetaScore: %.6f", score)
	}
}

func TestShortPool_MergeAndSortExtendedDrop(t *testing.T) {
	now := time.Date(2026, 12, 16, 15, 1, 0, 0, time.UTC)
	existing := map[string]ShortPoolCandidate{
		"EXPIREDUSDT": {
			Symbol:       "EXPIREDUSDT",
			Strategy:     ShortPoolStrategyMetaSqueeze,
			TriggeredAt:  now.Add(-13 * time.Hour),
			TriggerPrice: 10.0,
			CurrentPrice: 9.9,
			MetaScore:    0.60,
		},
		"ALREADYDUMPEDUSDT": {
			Symbol:         "ALREADYDUMPEDUSDT",
			Strategy:       ShortPoolStrategyMetaSqueeze,
			StrategyLabel:  shortPoolStrategyLabel,
			MetaScore:      0.55,
			TriggeredAt:    now.Add(-4 * time.Hour),
			TriggerPrice:   10.0,
			CurrentPrice:   9.2, // -8% -> ExtendedDrop
			ChangeSincePct: -8.0,
		},
	}

	incoming := []ShortPoolCandidate{
		{
			Symbol:        "LOWSCOREUSDT",
			Strategy:      ShortPoolStrategyMetaSqueeze,
			StrategyLabel: shortPoolStrategyLabel,
			MetaScore:     0.32,
			TriggeredAt:   now,
			TriggerPrice:  2.0,
			CurrentPrice:  1.99,
		},
		{
			Symbol:        "HIGHSCOREUSDT",
			Strategy:      ShortPoolStrategyMetaSqueeze,
			StrategyLabel: shortPoolStrategyLabel,
			MetaScore:     0.49,
			TriggeredAt:   now,
			TriggerPrice:  5.0,
			CurrentPrice:  4.95,
		},
	}

	livePrices := map[string]float64{
		"ALREADYDUMPEDUSDT": 9.1,
		"HIGHSCOREUSDT":     4.92,
		"LOWSCOREUSDT":      1.98,
	}

	got := mergeShortPoolWindow(existing, incoming, livePrices, now, shortPoolWindow)
	if len(got) != 3 {
		t.Fatalf("expected 3 active candidates after expiry prune, got %d", len(got))
	}
	if got[0].Symbol != "HIGHSCOREUSDT" || got[1].Symbol != "LOWSCOREUSDT" || got[2].Symbol != "ALREADYDUMPEDUSDT" {
		t.Fatalf("unexpected sort order (highest MetaScore first, ExtendedDrop last): %+v", got)
	}
	if !got[2].ExtendedDrop || got[0].ExtendedDrop {
		t.Fatalf("unexpected ExtendedDrop flags: got[0]=%v got[2]=%v", got[0].ExtendedDrop, got[2].ExtendedDrop)
	}

	// Ensure snapshot JSON marshals cleanly (no NaNs/Inf in exported struct fields)
	snap := ShortPoolSnapshot{
		UpdatedAt:      now,
		NextUpdateAt:   nextHourlyScanTime(now),
		WindowHours:    12,
		ModelVersion:   "meta_lgbm_v2_4h_test",
		ModelThreshold: 0.301332,
		Candidates:     got,
	}
	if _, err := json.Marshal(snap); err != nil {
		t.Fatalf("json.Marshal snapshot failed: %v", err)
	}
}

func TestShortPool_LiveSmoke(t *testing.T) {
	if os.Getenv("NOFX_LIVE_TEST") != "1" {
		t.Skip("skipping live Binance test without NOFX_LIVE_TEST=1")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 35*time.Second)
	defer cancel()

	snap, err := ScanShortPoolOnce(ctx)
	if err != nil {
		t.Fatalf("ScanShortPoolOnce live failed: %v", err)
	}
	if snap.ModelVersion == "" || snap.ModelThreshold <= 0 {
		t.Fatalf("expected model metadata in snapshot: %+v", snap)
	}
	t.Logf("Live Meta-LGBM Short Pool: version=%s thr=%.4f stage2=%d candidates=%d",
		snap.ModelVersion, snap.ModelThreshold, snap.ScannedCount, len(snap.Candidates))
}
