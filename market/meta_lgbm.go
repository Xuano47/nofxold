package market

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"math"
	"os"
	"strings"
	"sync"
)

//go:embed meta_short_model.json
var embeddedMetaShortModelJSON []byte

// MetaFeatureCount is the exact number of causal features expected by Meta-LGBM.
const MetaFeatureCount = 27

// ExpectedMetaFeatures defines the exact feature order matching train_meta_short_model.py.
var ExpectedMetaFeatures = [MetaFeatureCount]string{
	// Base-18 (4h)
	"rel_btc_24h",
	"rel_btc_4h",
	"ret_4h",
	"high_24h_drawdown",
	"max_pump_48h",
	"funding_rate",
	"funding_chg_24h",
	"premium_close",
	"oi_chg_4h",
	"oi_chg_24h",
	"vol_to_oi",
	"taker_buy_ratio_4h",
	"taker_buy_ratio_12h",
	"vol_ratio_4h",
	"spot_perp_ratio_4h",
	"upper_wick_4h",
	"vol_compress",
	"log_vol_24h",
	// G1 Fuel Exhaustion (7)
	"oi_drawdown_48h",
	"oi_price_div_24h",
	"cum_funding_48h",
	"funding_retrace_48h",
	"funding_interval_h",
	"is_1h_funding",
	"funding_to_cap",
	// Live-exact DNA & Premium Exhaustion (2)
	"days_since_listing",
	"premium_retrace_24h",
}

// FunnelRulesConfig mirrors the wide causal pre-filter and FundGuard learned with the model.
type FunnelRulesConfig struct {
	MinRelBTC24h       float64 `json:"min_rel_btc_24h"`
	MaxFundingRate     float64 `json:"max_funding_rate"`
	MaxRet4h           float64 `json:"max_ret_4h"`
	FundGuardIntervalH int     `json:"fund_guard_interval_h"`
	FundGuardMaxRate   float64 `json:"fund_guard_max_rate"`
}

// MetaTreeNode represents either a leaf or binary split node in a LightGBM tree.
type MetaTreeNode struct {
	LeafValue    *float64      `json:"leaf_value,omitempty"`
	SplitFeature int           `json:"split_feature,omitempty"`
	Threshold    float64       `json:"threshold,omitempty"`
	DefaultLeft  bool          `json:"default_left,omitempty"`
	MissingType  string        `json:"missing_type,omitempty"`
	Left         *MetaTreeNode `json:"left,omitempty"`
	Right        *MetaTreeNode `json:"right,omitempty"`
}

// MetaGoldenCase stores a real Python-verified feature vector & expected probability.
type MetaGoldenCase struct {
	Symbol       string     `json:"symbol"`
	OpenTime     int64      `json:"open_time"`
	Features     []*float64 `json:"features"`
	ExpectedProb float64    `json:"expected_prob"`
}

// MetaShortModel holds an exported LightGBM binary classifier ready for pure-Go scoring.
type MetaShortModel struct {
	ModelVersion        string            `json:"model_version"`
	TrainedAt           string            `json:"trained_at"`
	Objective           string            `json:"objective"`
	Threshold           float64           `json:"threshold"`
	ThresholdPercentile float64           `json:"threshold_percentile"`
	FunnelRules         FunnelRulesConfig `json:"funnel_rules"`
	SampleCount         int               `json:"sample_count"`
	SymbolCount         int               `json:"symbol_count"`
	PositiveRate        float64           `json:"positive_rate"`
	FeatureNames        []string          `json:"feature_names"`
	NumTrees            int               `json:"num_trees"`
	Trees               []*MetaTreeNode   `json:"trees"`
	GoldenCases         []MetaGoldenCase  `json:"golden_cases"`
}

var (
	embeddedModelOnce sync.Once
	embeddedModel     *MetaShortModel
	embeddedModelErr  error
)

// GetMetaShortModel returns the active Meta-LGBM model.
// If SHORT_POOL_MODEL_PATH is set, it loads from that JSON file; otherwise it uses the embedded binary model.
func GetMetaShortModel() (*MetaShortModel, error) {
	customPath := strings.TrimSpace(os.Getenv("SHORT_POOL_MODEL_PATH"))
	if customPath != "" {
		raw, err := os.ReadFile(customPath)
		if err != nil {
			return nil, fmt.Errorf("read SHORT_POOL_MODEL_PATH (%s): %w", customPath, err)
		}
		return ParseMetaShortModel(raw)
	}

	embeddedModelOnce.Do(func() {
		embeddedModel, embeddedModelErr = ParseMetaShortModel(embeddedMetaShortModelJSON)
	})
	return embeddedModel, embeddedModelErr
}

// ParseMetaShortModel decodes and validates a Meta-LGBM JSON artifact.
func ParseMetaShortModel(raw []byte) (*MetaShortModel, error) {
	var m MetaShortModel
	if err := json.Unmarshal(raw, &m); err != nil {
		return nil, fmt.Errorf("unmarshal meta_short_model.json: %w", err)
	}
	if len(m.FeatureNames) != MetaFeatureCount {
		return nil, fmt.Errorf("expected %d feature names, got %d", MetaFeatureCount, len(m.FeatureNames))
	}
	for i, want := range ExpectedMetaFeatures {
		if m.FeatureNames[i] != want {
			return nil, fmt.Errorf("feature[%d] mismatch: got %q, want %q", i, m.FeatureNames[i], want)
		}
	}
	if len(m.Trees) == 0 {
		return nil, fmt.Errorf("meta_short_model.json has 0 trees")
	}
	if m.Threshold <= 0 || m.Threshold >= 1 {
		return nil, fmt.Errorf("invalid model threshold %.6f", m.Threshold)
	}
	return &m, nil
}

// Predict computes the LightGBM sigmoid probability for a single 18-feature vector.
// Missing features should be passed as math.NaN().
func (m *MetaShortModel) Predict(features [MetaFeatureCount]float64) float64 {
	if m == nil || len(m.Trees) == 0 {
		return 0
	}
	rawScore := 0.0
	for _, tree := range m.Trees {
		rawScore += evalMetaTree(tree, &features)
	}
	return 1.0 / (1.0 + math.Exp(-rawScore))
}

func evalMetaTree(node *MetaTreeNode, feats *[MetaFeatureCount]float64) float64 {
	for node != nil {
		if node.LeafValue != nil {
			return *node.LeafValue
		}
		if node.SplitFeature < 0 || node.SplitFeature >= MetaFeatureCount {
			return 0
		}
		v := feats[node.SplitFeature]
		var goLeft bool
		if math.IsNaN(v) {
			if node.MissingType == "Zero" {
				goLeft = 0.0 <= node.Threshold
			} else {
				goLeft = node.DefaultLeft
			}
		} else {
			goLeft = v <= node.Threshold
		}
		if goLeft {
			node = node.Left
		} else {
			node = node.Right
		}
	}
	return 0
}
