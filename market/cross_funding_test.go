package market

import (
	"math"
	"strings"
	"testing"
	"time"
)

func TestComputeQuarterlyBasisAndSelection(t *testing.T) {
	now := time.Date(2026, 12, 17, 12, 0, 0, 0, time.UTC)
	near := computeQuarterlyBasis("BTCUSDT_261225", "261225", 45851.28, 45842.39, now)
	if near == nil {
		t.Fatalf("expected valid 261225 quarterly basis")
	}
	if near.DaysToExpiry < 7.0 || near.DaysToExpiry > 8.5 {
		t.Fatalf("unexpected daysToExpiry: %.2f", near.DaysToExpiry)
	}

	tooClose := computeQuarterlyBasis("BTCUSDT_261218", "261218", 45850.0, 45840.0, now) // <1d -> nil
	if tooClose != nil {
		t.Fatalf("expected <=1d expiry to be ignored, got %+v", tooClose)
	}

	far := computeQuarterlyBasis("BTCUSDT_270326", "270326", 46225.43, 45842.53, now)
	picked := pickQuarterlyContract([]*QuarterlyBasisPoint{far, near})
	if picked == nil || picked.Contract != "BTCUSDT_261225" {
		t.Fatalf("expected nearest >=7d contract BTCUSDT_261225, got %+v", picked)
	}
	if math.Abs(far.BasisPct-((46225.43-45842.53)/45842.53*100.0)) > 1e-4 {
		t.Fatalf("unexpected basisPct: %.4f", far.BasisPct)
	}
}

func TestFormatCrossExchangeFundingPrompt(t *testing.T) {
	// 1. 3/3 + quarterly
	out3 := FormatCrossExchangeFundingPrompt(&CrossExchangeFundingData{
		Points: []ExchangeFundingPoint{
			{Exchange: "BN", Rate: 0.000074, IntervalHours: 8},
			{Exchange: "BYB", Rate: 0.000085, IntervalHours: 8},
			{Exchange: "OKX", Rate: 0.000093, IntervalHours: 8},
		},
		Quarterly: &QuarterlyBasisPoint{
			Contract:      "BTCUSDT_270326",
			DaysToExpiry:  99,
			BasisPct:      0.84,
			AnnualizedPct: 3.10,
		},
	})
	for _, want := range []string{
		"Cross-Exchange Funding (3/3): BN +0.0074% | BYB +0.0085% | OKX +0.0093% (spread 0.0019%)",
		"Quarterly Basis (BTCUSDT_270326, 99d): +0.84% (+3.1% ann)",
	} {
		if !strings.Contains(out3, want) {
			t.Fatalf("expected %q in output:\n%s", want, out3)
		}
	}

	// 2. 2/3 with mixed 4h interval tag (omit spread when intervals differ)
	out2 := FormatCrossExchangeFundingPrompt(&CrossExchangeFundingData{
		Points: []ExchangeFundingPoint{
			{Exchange: "BN", Rate: -0.00042, IntervalHours: 4},
			{Exchange: "BYB", Rate: -0.00038, IntervalHours: 8},
		},
	})
	if !strings.Contains(out2, "Cross-Exchange Funding (2/3): BN -0.0420%/4h | BYB -0.0380%") || strings.Contains(out2, "spread") {
		t.Fatalf("unexpected 2/3 mixed-interval output:\n%s", out2)
	}

	// 3. 1/3 single-exchange omits Cross-Exchange Funding line completely
	out1 := FormatCrossExchangeFundingPrompt(&CrossExchangeFundingData{
		Points: []ExchangeFundingPoint{{Exchange: "BN", Rate: 0.0001, IntervalHours: 8}},
	})
	if out1 != "" {
		t.Fatalf("expected empty output for single exchange without quarterly, got %q", out1)
	}
}
