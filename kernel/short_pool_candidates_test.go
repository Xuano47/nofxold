package kernel

import (
	"bunnytrade/market"
	"bunnytrade/store"
	"strings"
	"testing"
	"time"
)

func setupShortPoolFixture(t *testing.T) {
	t.Helper()
	now := time.Date(2026, 12, 16, 15, 0, 0, 0, time.UTC)
	market.SetShortPoolSnapshotForTest(&market.ShortPoolSnapshot{
		UpdatedAt:      now,
		NextUpdateAt:   now.Add(time.Hour),
		WindowHours:    12,
		ScannedCount:   40,
		ModelVersion:   "meta_lgbm_v2_4h_test",
		ModelThreshold: 0.301332,
		Candidates: []market.ShortPoolCandidate{
			{
				Symbol:             "SQUEEZE1USDT",
				Strategy:           market.ShortPoolStrategyMetaSqueeze,
				StrategyLabel:      "ML逼空衰竭",
				MetaScore:          0.421,
				TriggeredAt:        now,
				TriggerPrice:       1.2345,
				CurrentPrice:       1.2200,
				ChangeSincePct:     -1.17,
				RelBTC24hPct:       18.4,
				RelBTC4hPct:        3.1,
				SpotPerpRatio4hPct: 12.5,
				High24hDrawdownPct: -4.2,
				FundingRatePct:     -0.045,
				OIChg4hPct:         5.1,
				OIChg24hPct:        14.8,
				TakerBuy1hPct:      41.2,
			},
			{
				Symbol:         "EXCLUDEDUSDT",
				Strategy:       market.ShortPoolStrategyMetaSqueeze,
				StrategyLabel:  "ML逼空衰竭",
				MetaScore:      0.398,
				TriggeredAt:    now,
				TriggerPrice:   2.0,
				CurrentPrice:   1.98,
				ChangeSincePct: -1.0,
			},
			{
				Symbol:         "WEAK2USDT",
				Strategy:       market.ShortPoolStrategyMetaSqueeze,
				StrategyLabel:  "ML逼空衰竭",
				MetaScore:      0.372,
				TriggeredAt:    now,
				TriggerPrice:   0.50,
				CurrentPrice:   0.495,
				ChangeSincePct: -1.0,
				OIChg4hPct:     6.2,
			},
			{
				Symbol:         "EXTRA3USDT",
				Strategy:       market.ShortPoolStrategyMetaSqueeze,
				StrategyLabel:  "ML逼空衰竭",
				MetaScore:      0.450,
				TriggeredAt:    now.Add(-time.Hour),
				TriggerPrice:   3.0,
				CurrentPrice:   2.75,
				ChangeSincePct: -8.33,
				ExtendedDrop:   true,
			},
		},
	})
	t.Cleanup(func() { market.SetShortPoolSnapshotForTest(nil) })
}

func TestShortPool_GetCandidateCoinsWithPositions(t *testing.T) {
	setupShortPoolFixture(t)

	// 1. short_pool mode with limit=3 and 1 open position -> 2 remaining short slots, excluded skipped
	cfg := store.GetDefaultStrategyConfig("zh")
	cfg.CoinSource = store.CoinSourceConfig{
		SourceType:     "short_pool",
		ShortPoolLimit: 3,
		ExcludedCoins:  []string{"EXCLUDEDUSDT"},
	}
	eng := NewStrategyEngine(&cfg)

	got, err := eng.GetCandidateCoinsWithPositions([]string{"SQUEEZE1USDT"})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	// Limit=3, activePos=1 => 2 short slots; SQUEEZE1USDT is already a position, EXCLUDEDUSDT excluded => WEAK2USDT + EXTRA3USDT
	if len(got) != 2 || got[0].Symbol != "WEAK2USDT" || got[1].Symbol != "EXTRA3USDT" {
		t.Fatalf("unexpected short_pool candidates: %+v", got)
	}

	// 2. Positions >= limit -> 0 short pool additions
	gotFull, err := eng.GetCandidateCoinsWithPositions([]string{"BTCUSDT", "ETHUSDT", "SOLUSDT"})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(gotFull) != 0 {
		t.Fatalf("expected 0 candidates when positions >= limit, got %d", len(gotFull))
	}

	// 3. mixed mode -> static kept + non-duplicate short pool up to remaining slots, static overlap inherits ShortPoolMeta
	cfg.CoinSource = store.CoinSourceConfig{
		SourceType:     "mixed",
		StaticCoins:    []string{"BTCUSDT", "WEAK2USDT"},
		ShortPoolLimit: 3,
		ExcludedCoins:  []string{"EXCLUDEDUSDT"},
	}
	engMixed := NewStrategyEngine(&cfg)
	gotMixed, err := engMixed.GetCandidateCoinsWithPositions([]string{"ETHUSDT"}) // limit=3, pos=1 -> 2 short slots
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	// Static: BTCUSDT, WEAK2USDT (inherits ShortPoolMeta); plus 2 short slots: SQUEEZE1USDT, EXTRA3USDT
	if len(gotMixed) != 4 {
		t.Fatalf("expected 4 mixed candidates, got %d: %+v", len(gotMixed), gotMixed)
	}
	if gotMixed[1].Symbol != "WEAK2USDT" || !hasSource(gotMixed[1].Sources, "static") || !hasSource(gotMixed[1].Sources, "short_pool") || gotMixed[1].ShortPoolMeta == nil {
		t.Fatalf("expected WEAK2USDT to merge static + short_pool metadata: %+v", gotMixed[1])
	}
	if gotMixed[2].Symbol != "SQUEEZE1USDT" || gotMixed[3].Symbol != "EXTRA3USDT" {
		t.Fatalf("unexpected mixed tail: %+v", gotMixed[2:])
	}

	// 4. static mode ignores short pool completely
	cfg.CoinSource.SourceType = "static"
	engStatic := NewStrategyEngine(&cfg)
	gotStatic, err := engStatic.GetCandidateCoinsWithPositions(nil)
	if err != nil || len(gotStatic) != 2 || gotStatic[0].Symbol != "BTCUSDT" {
		t.Fatalf("unexpected static candidates: %+v, err=%v", gotStatic, err)
	}
}

func TestShortPool_PromptRenderingIncludesMetaLine(t *testing.T) {
	setupShortPoolFixture(t)

	cfg := store.GetDefaultStrategyConfig("zh")
	cfg.CoinSource = store.CoinSourceConfig{
		SourceType:     "short_pool",
		ShortPoolLimit: 2,
	}
	eng := NewStrategyEngine(&cfg)
	cands, err := eng.GetCandidateCoinsWithPositions(nil)
	if err != nil || len(cands) == 0 {
		t.Fatalf("expected candidates, got err=%v len=%d", err, len(cands))
	}

	ctx := &Context{
		CurrentTime:    "2026-12-16 15:01:00 UTC",
		Account:        AccountInfo{TotalEquity: 1000, AvailableBalance: 1000},
		CandidateCoins: cands,
		MarketDataMap: map[string]*market.Data{
			cands[0].Symbol: {Symbol: cands[0].Symbol, CurrentPrice: 1.22},
		},
	}
	prompt := eng.BuildUserPrompt(ctx)
	if !strings.Contains(prompt, "(Short Pool: ML逼空衰竭)") {
		t.Fatalf("expected short pool source tag in prompt:\n%s", prompt)
	}
	if !strings.Contains(prompt, "[Short Pool ML] ML逼空衰竭 (score: 42.1%) | Triggered 15:00 UTC @") {
		t.Fatalf("expected factual short pool metadata line in prompt:\n%s", prompt)
	}
}
