package market

import (
	"math"
	"os"
	"path/filepath"
	"testing"
)

func TestMetaLGBM_ParityWithPython(t *testing.T) {
	model, err := GetMetaShortModel()
	if err != nil {
		t.Fatalf("GetMetaShortModel failed: %v", err)
	}
	if len(model.GoldenCases) == 0 {
		t.Fatalf("expected golden_cases in meta_short_model.json")
	}

	for i, gc := range model.GoldenCases {
		if len(gc.Features) != MetaFeatureCount {
			t.Fatalf("golden_case[%d] (%s) feature count = %d, want %d", i, gc.Symbol, len(gc.Features), MetaFeatureCount)
		}
		var vec [MetaFeatureCount]float64
		for j, ptr := range gc.Features {
			if ptr == nil {
				vec[j] = math.NaN()
			} else {
				vec[j] = *ptr
			}
		}
		got := model.Predict(vec)
		diff := math.Abs(got - gc.ExpectedProb)
		if diff >= 1e-6 {
			t.Fatalf("golden_case[%d] (%s) parity mismatch: got %.12f, want %.12f (diff=%.3e)", i, gc.Symbol, got, gc.ExpectedProb, diff)
		}
	}
}

func TestMetaLGBM_CustomEnvPath(t *testing.T) {
	tmp := filepath.Join(t.TempDir(), "custom_model.json")
	if err := os.WriteFile(tmp, embeddedMetaShortModelJSON, 0o600); err != nil {
		t.Fatalf("write temp model: %v", err)
	}
	t.Setenv("SHORT_POOL_MODEL_PATH", tmp)

	m, err := GetMetaShortModel()
	if err != nil {
		t.Fatalf("GetMetaShortModel with SHORT_POOL_MODEL_PATH failed: %v", err)
	}
	if m.NumTrees == 0 || m.Threshold <= 0 {
		t.Fatalf("unexpected custom model metadata: %+v", m)
	}
}
