package market

import (
	"math"
	"strings"
	"testing"
	"time"
)

func TestParseDeribitInstrument(t *testing.T) {
	exp, tm, strike, isCall, ok := parseDeribitInstrument("BTC-18DEC26-50000-C")
	if !ok || exp != "18DEC26" || strike != 50000 || !isCall {
		t.Fatalf("unexpected parse result: exp=%s strike=%.1f isCall=%v ok=%v", exp, strike, isCall, ok)
	}
	want := time.Date(2026, time.December, 18, 8, 0, 0, 0, time.UTC)
	if !tm.Equal(want) {
		t.Fatalf("expiry mismatch: got %v, want %v", tm, want)
	}

	// Single-digit day expiry
	exp1, tm1, strike1, isCall1, ok1 := parseDeribitInstrument("ETH-1JAN27-2200-P")
	if !ok1 || exp1 != "1JAN27" || strike1 != 2200 || isCall1 {
		t.Fatalf("unexpected single-digit day parse: exp=%s strike=%.1f isCall=%v ok=%v", exp1, strike1, isCall1, ok1)
	}
	want1 := time.Date(2027, time.January, 1, 8, 0, 0, 0, time.UTC)
	if !tm1.Equal(want1) {
		t.Fatalf("1JAN27 mismatch: got %v, want %v", tm1, want1)
	}

	if _, _, _, _, okBad := parseDeribitInstrument("BTC-INVALID-50000-X"); okBad {
		t.Fatalf("expected invalid instrument to fail")
	}
}

func TestGetDeribitOptionsContext_NonBTCETHReturnsNilImmediately(t *testing.T) {
	if got := GetDeribitOptionsContext("SOLUSDT"); got != nil {
		t.Fatalf("expected nil options context for SOLUSDT, got %+v", got)
	}
	if got := GetDeribitOptionsContext("DOGE"); got != nil {
		t.Fatalf("expected nil options context for DOGE, got %+v", got)
	}
}

func TestComputeAndFormatDeribitOptionsContext(t *testing.T) {
	// Monday 14DEC26 00:00 UTC:
	// - 15DEC26 (Tue, 1.33d): small daily expiry -> skipped for Front Expiry
	// - 18DEC26 (Fri, 4.33d): Front Expiry (MaxPain 48000, CallWall 50000, PutWall 45000)
	// - 25DEC26 (Fri, 11.33d): Next Major Expiry (MaxPain 46000, CallWall 52000, PutWall 44000)
	now := time.Date(2026, time.December, 14, 0, 0, 0, 0, time.UTC)
	spot := 47800.0

	books := []deribitBookSummary{
		// Small non-Friday daily expiry (0.5% of chain OI)
		{InstrumentName: "BTC-15DEC26-48000-C", OpenInterest: 400, MarkIV: 55, UnderlyingPrice: spot, EstimatedDeliveryPrice: spot},
		{InstrumentName: "BTC-15DEC26-47000-P", OpenInterest: 400, MarkIV: 58, UnderlyingPrice: spot, EstimatedDeliveryPrice: spot},

		// Front Expiry: 18DEC26 (Total Call 30000, Total Put 20000; CallWall 50000=12000 (40%), PutWall 45000=10000 (50%))
		{InstrumentName: "BTC-18DEC26-45000-P", OpenInterest: 10000, MarkIV: 63.0, UnderlyingPrice: spot, EstimatedDeliveryPrice: spot},
		{InstrumentName: "BTC-18DEC26-46000-P", OpenInterest: 6000, MarkIV: 61.5, UnderlyingPrice: spot, EstimatedDeliveryPrice: spot},
		{InstrumentName: "BTC-18DEC26-48000-C", OpenInterest: 8000, MarkIV: 59.0, UnderlyingPrice: spot, EstimatedDeliveryPrice: spot},
		{InstrumentName: "BTC-18DEC26-48000-P", OpenInterest: 4000, MarkIV: 59.0, UnderlyingPrice: spot, EstimatedDeliveryPrice: spot},
		{InstrumentName: "BTC-18DEC26-50000-C", OpenInterest: 12000, MarkIV: 56.0, UnderlyingPrice: spot, EstimatedDeliveryPrice: spot},
		{InstrumentName: "BTC-18DEC26-52000-C", OpenInterest: 10000, MarkIV: 55.0, UnderlyingPrice: spot, EstimatedDeliveryPrice: spot},

		// Next Major Expiry: 25DEC26 (distinct MaxPain 46000 and walls 52000/44000)
		{InstrumentName: "BTC-25DEC26-44000-P", OpenInterest: 30000, MarkIV: 64.0, UnderlyingPrice: spot, EstimatedDeliveryPrice: spot},
		{InstrumentName: "BTC-25DEC26-46000-P", OpenInterest: 20000, MarkIV: 61.0, UnderlyingPrice: spot, EstimatedDeliveryPrice: spot},
		{InstrumentName: "BTC-25DEC26-46000-C", OpenInterest: 15000, MarkIV: 60.0, UnderlyingPrice: spot, EstimatedDeliveryPrice: spot},
		{InstrumentName: "BTC-25DEC26-52000-C", OpenInterest: 40000, MarkIV: 54.0, UnderlyingPrice: spot, EstimatedDeliveryPrice: spot},
		{InstrumentName: "BTC-25DEC26-55000-C", OpenInterest: 15000, MarkIV: 53.0, UnderlyingPrice: spot, EstimatedDeliveryPrice: spot},
	}

	// Build 10 daily DVOL candles: 7 days ago = 70.0, latest = 60.0 (lowest in 10d => 10% pct, 7d -10.0pt)
	var dvol [][]float64
	baseTs := float64(now.Add(-9 * 24 * time.Hour).UnixMilli())
	for i := 0; i < 10; i++ {
		ts := baseTs + float64(i*24*3600*1000)
		closeVal := 75.0 - float64(i)
		if i == 2 {
			closeVal = 70.0 // 7d prior to index 9
		}
		if i == 9 {
			closeVal = 60.0
		}
		dvol = append(dvol, []float64{ts, closeVal, closeVal, closeVal, closeVal})
	}
	rv := [][]float64{{baseTs, 50.0}}

	opt := computeDeribitOptionsContext("BTC", books, dvol, rv, now)
	if opt == nil {
		t.Fatalf("expected non-nil OptionsContextData")
	}
	if opt.AsOfUTC != "00:00" {
		t.Fatalf("unexpected AsOfUTC: %s", opt.AsOfUTC)
	}
	if opt.FrontExpiry == nil || opt.FrontExpiry.ExpiryLabel != "18DEC26" {
		t.Fatalf("expected FrontExpiry 18DEC26, got %+v", opt.FrontExpiry)
	}
	if opt.NextMajorExpiry == nil || opt.NextMajorExpiry.ExpiryLabel != "25DEC26" {
		t.Fatalf("expected NextMajorExpiry 25DEC26, got %+v", opt.NextMajorExpiry)
	}

	// Verify Front vs Next Major compute independently (distinct MaxPain and walls)
	if opt.FrontExpiry.MaxPain != 48000 || opt.NextMajorExpiry.MaxPain != 46000 {
		t.Fatalf("expected distinct MaxPain (48000 vs 46000), got %.0f vs %.0f",
			opt.FrontExpiry.MaxPain, opt.NextMajorExpiry.MaxPain)
	}
	if opt.FrontExpiry.CallWallPrice != 50000 || math.Abs(opt.FrontExpiry.CallWallShare-40.0) > 1e-6 {
		t.Fatalf("unexpected Front CallWall: %+v", opt.FrontExpiry)
	}
	if opt.FrontExpiry.PutWallPrice != 45000 || math.Abs(opt.FrontExpiry.PutWallShare-50.0) > 1e-6 {
		t.Fatalf("unexpected Front PutWall: %+v", opt.FrontExpiry)
	}

	// 25d RR: Put IV > Call IV => negative RR25d
	if !opt.Has25dRR || opt.RR25d >= 0 {
		t.Fatalf("expected negative 25d RR (Call < Put IV), got Has=%v RR=%.2f (Call=%.2f Put=%.2f)",
			opt.Has25dRR, opt.RR25d, opt.Call25dIV, opt.Put25dIV)
	}

	// DVOL & IV/RV checks
	if !opt.HasDVOLPct90d || math.Abs(opt.DVOLPct90d-10.0) > 1e-6 {
		t.Fatalf("expected DVOLPct90d=10.0, got %.2f", opt.DVOLPct90d)
	}
	if !opt.HasDVOLChange7d || math.Abs(opt.DVOLChange7d-(-10.0)) > 1e-6 {
		t.Fatalf("expected DVOLChange7d=-10.0, got %.2f", opt.DVOLChange7d)
	}
	if math.Abs(opt.IVRVRatio-1.20) > 1e-6 {
		t.Fatalf("expected IVRVRatio=1.20, got %.3f", opt.IVRVRatio)
	}

	rendered := FormatOptionsContextPrompt(opt)
	for _, want := range []string{
		"Options (Deribit, as of 00:00 UTC, exp 18DEC26 in 4.3d):",
		"Front Expiry (OI 50.0k): MaxPain 48000 | CallWall 50000 (12.0k/30.0k, 40%) | PutWall 45000 (10.0k/20.0k, 50%)",
		"Next Major (25DEC26, 11.3d, OI 120.0k): MaxPain 46000 | CallWall 52000 (40.0k/70.0k, 57%) | PutWall 44000 (30.0k/50.0k, 60%)",
		"ATM IV 59.0% | DVOL 60.0% (90d pct 10%, 7d -10.0pt) | DVOL/DeribitHV 1.20 (HV 50.0%) | 25d RR",
		"Est. GEX (dealer-assumption): Net ",
		"0-1DTE Share ",
	} {
		if !strings.Contains(rendered, want) {
			t.Errorf("expected %q in rendered options block, got:\n%s", want, rendered)
		}
	}
	// Ensure no P/C OI line or subjective advice leaked in
	if strings.Contains(rendered, "P/C OI") {
		t.Errorf("P/C OI should be omitted, got:\n%s", rendered)
	}
}
