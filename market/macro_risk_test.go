package market

import (
	"fmt"
	"math"
	"strings"
	"testing"
)

func TestTraditionalRisk_ParseRegularAnd1h(t *testing.T) {
	nowUnix := int64(1797010000)
	// Bars at now-4500 (not chosen since newer >=3600 bar exists), now-3600 (close=600), now-900, now (close=612).
	payload := fmt.Sprintf(`{
		"chart": {
			"result": [{
				"meta": {
					"regularMarketPrice": 612.0,
					"previousClose": 606.0,
					"chartPreviousClose": 590.0,
					"currentTradingPeriod": {
						"pre":     {"start": %d, "end": %d},
						"regular": {"start": %d, "end": %d},
						"post":    {"start": %d, "end": %d}
					}
				},
				"timestamp": [%d, %d, %d, %d],
				"indicators": {
					"quote": [{
						"close": [595.0, 600.0, 608.0, 612.0]
					}]
				}
			}]
		}
	}`,
		nowUnix-20000, nowUnix-10000,
		nowUnix-10000, nowUnix+10000,
		nowUnix+10000, nowUnix+20000,
		nowUnix-4500, nowUnix-3600, nowUnix-900, nowUnix,
	)

	q, err := parseYahooChartQuote([]byte(payload), nowUnix, true)
	if err != nil {
		t.Fatalf("unexpected parse error: %v", err)
	}
	if !q.IsActive || q.Session != "US Regular" {
		t.Fatalf("expected active US Regular, got active=%v session=%q", q.IsActive, q.Session)
	}
	if math.Abs(q.Price-612.0) > 1e-6 {
		t.Fatalf("expected price 612.0, got %v", q.Price)
	}
	// Must use previousClose (606.0), not chartPreviousClose (590.0): (612-606)/606 * 100 = +0.9901%
	if math.Abs(q.Change1d-0.990099) > 1e-3 {
		t.Fatalf("expected Change1d ~0.99%% using previousClose, got %v", q.Change1d)
	}
	// (612-600)/600 * 100 = +2.0%
	if !q.Has1h || math.Abs(q.Change1h-2.0) > 1e-6 {
		t.Fatalf("expected Has1h=true Change1h=2.0, got Has1h=%v Change1h=%v", q.Has1h, q.Change1h)
	}
}

func TestTraditionalRisk_AfterHoursPrefersLatestBarAndGapProtection(t *testing.T) {
	nowUnix := int64(1797030000)
	// Post-market session; regularMarketPrice frozen at 640.57, latest bar is 645.00.
	// Previous bar is 7200s (>5400s) earlier => gap guard disables Has1h.
	payload := fmt.Sprintf(`{
		"chart": {
			"result": [{
				"meta": {
					"regularMarketPrice": 640.57,
					"previousClose": 632.60,
					"currentTradingPeriod": {
						"pre":     {"start": %d, "end": %d},
						"regular": {"start": %d, "end": %d},
						"post":    {"start": %d, "end": %d}
					}
				},
				"timestamp": [%d, %d],
				"indicators": {
					"quote": [{
						"close": [635.0, 645.0]
					}]
				}
			}]
		}
	}`,
		nowUnix-40000, nowUnix-30000,
		nowUnix-30000, nowUnix-5000,
		nowUnix-5000, nowUnix+5000,
		nowUnix-7200, nowUnix-60,
	)

	q, err := parseYahooChartQuote([]byte(payload), nowUnix, true)
	if err != nil {
		t.Fatalf("unexpected parse error: %v", err)
	}
	if !q.IsActive || q.Session != "US After" {
		t.Fatalf("expected active US After, got active=%v session=%q", q.IsActive, q.Session)
	}
	if math.Abs(q.Price-645.0) > 1e-6 {
		t.Fatalf("expected extended hours bar close 645.0 instead of frozen regularMarketPrice, got %v", q.Price)
	}
	if q.Has1h {
		t.Fatalf("expected Has1h=false across >5400s gap, got Change1h=%v", q.Change1h)
	}
}

func TestComputeBTCDominanceChange24h(t *testing.T) {
	// total mcap now=2.4T (+20% vs 2.0T prev); BTC dom now=50% => BTC mcap now=1.2T.
	// BTC 24h +50% => BTC mcap prev=0.8T => prev dom=40% => change +10pp.
	change, ok := computeBTCDominanceChange24h(50, 2_400_000_000_000, 20, 50)
	if !ok || math.Abs(change-10) > 1e-6 {
		t.Fatalf("expected +10pp change, got ok=%v change=%v", ok, change)
	}
	if _, ok := computeBTCDominanceChange24h(0, 1, 0, 0); ok {
		t.Fatal("expected invalid dominance to return false")
	}
}

func TestTraditionalRisk_WeekendClosedAndFormatting(t *testing.T) {
	nowUnix := int64(1797200000) // After post.End
	payload := fmt.Sprintf(`{
		"chart": {
			"result": [{
				"meta": {
					"regularMarketPrice": 640.57,
					"previousClose": 632.60,
					"currentTradingPeriod": {
						"pre":     {"start": %d, "end": %d},
						"regular": {"start": %d, "end": %d},
						"post":    {"start": %d, "end": %d}
					}
				}
			}]
		}
	}`,
		nowUnix-60000, nowUnix-50000,
		nowUnix-50000, nowUnix-30000,
		nowUnix-30000, nowUnix-10000,
	)

	q, err := parseYahooChartQuote([]byte(payload), nowUnix, true)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if q.IsActive {
		t.Fatalf("expected closed market to be inactive")
	}

	if got := FormatTraditionalRiskContext(&TraditionalRiskContext{QQQ: q, DXY: q}); got != "" {
		t.Fatalf("expected empty string when both closed, got %q", got)
	}

	// Both active formatting
	both := FormatTraditionalRiskContext(&TraditionalRiskContext{
		QQQ: &TraditionalRiskQuote{Price: 633.93, Change1d: -0.65, Has1h: true, Change1h: -0.30, Session: "US Regular", IsActive: true},
		DXY: &TraditionalRiskQuote{Price: 104.82, Change1d: 0.41, IsActive: true},
	})
	wantBoth := "  - Macro Risk: QQQ 633.93 (1d: -0.65%, 1h: -0.30%) [US Regular] | DXY 104.82 (1d: +0.41%)\n"
	if both != wantBoth {
		t.Fatalf("unexpected formatting:\ngot:  %q\nwant: %q", both, wantBoth)
	}

	// Mixed: QQQ closed, DXY open
	dxyOnly := FormatTraditionalRiskContext(&TraditionalRiskContext{
		QQQ: q,
		DXY: &TraditionalRiskQuote{Price: 105.10, Change1d: -0.25, IsActive: true},
	})
	if !strings.Contains(dxyOnly, "DXY 105.10 (1d: -0.25%)") || strings.Contains(dxyOnly, "QQQ") {
		t.Fatalf("expected DXY only when QQQ closed, got %q", dxyOnly)
	}
}

func TestTraditionalRisk_StaleTimestampTreatedAsClosed(t *testing.T) {
	nowUnix := int64(1797200000)
	staleTime := nowUnix - 36*3600 // Friday close, >2h stale on Sunday
	payload := fmt.Sprintf(`{
		"chart": {
			"result": [{
				"meta": {
					"regularMarketPrice": 105.49,
					"regularMarketTime": %d,
					"previousClose": 105.50,
					"currentTradingPeriod": {
						"pre":     {"start": %d, "end": %d},
						"regular": {"start": %d, "end": %d},
						"post":    {"start": %d, "end": %d}
					}
				},
				"timestamp": [%d],
				"indicators": {
					"quote": [{
						"close": [105.49]
					}]
				}
			}]
		}
	}`,
		staleTime,
		nowUnix-10000, nowUnix-10000,
		nowUnix-10000, nowUnix+10000, // regular claims active right now
		nowUnix+10000, nowUnix+10000,
		staleTime,
	)

	q, err := parseYahooChartQuote([]byte(payload), nowUnix, false)
	if err != nil {
		t.Fatalf("unexpected parse error: %v", err)
	}
	if q.IsActive || q.Session != "" {
		t.Fatalf("expected stale quote to be marked closed, got active=%v session=%q", q.IsActive, q.Session)
	}
	if got := FormatTraditionalRiskContext(&TraditionalRiskContext{DXY: q}); got != "" {
		t.Fatalf("expected empty prompt output for stale DXY, got %q", got)
	}
}

func TestTraditionalRisk_VIXUS10YAndCryptoRotation(t *testing.T) {
	nowUnix := int64(1797200000)
	payload := fmt.Sprintf(`{
		"chart": {
			"result": [{
				"meta": {
					"regularMarketPrice": 22.15,
					"regularMarketTime": %d,
					"previousClose": 21.00,
					"currentTradingPeriod": {
						"pre":     {"start": %d, "end": %d},
						"regular": {"start": %d, "end": %d},
						"post":    {"start": %d, "end": %d}
					}
				}
			}]
		}
	}`,
		nowUnix-10000, // >2h stale -> IsActive=false, still retains price with [closed]
		nowUnix-60000, nowUnix-50000,
		nowUnix-50000, nowUnix-30000,
		nowUnix-30000, nowUnix-10000,
	)

	vix, err := parseYahooIndexQuote([]byte(payload), nowUnix)
	if err != nil {
		t.Fatalf("parseYahooIndexQuote error: %v", err)
	}
	if vix.IsActive || math.Abs(vix.Price-22.15) > 1e-6 {
		t.Fatalf("expected closed VIX 22.15, got %+v", vix)
	}

	out := FormatTraditionalRiskContext(&TraditionalRiskContext{
		QQQ:   &TraditionalRiskQuote{Price: 630.0, Change1d: -0.5, Session: "US Regular", IsActive: true},
		VIX:   vix,
		US10Y: &TraditionalRiskQuote{Price: 4.32, Change1d: 1.2, IsActive: true},
		CryptoMacro: &CryptoMacroQuote{
			BTCDominance:    58.42,
			BTCDChange24h:   -0.35,
			HasBTCD:         true,
			HasBTCDChange:   true,
			ETHBTC:          0.03134,
			ETHBTCChange24h: 0.19,
			HasETHBTC:       true,
		},
	})
	for _, want := range []string{
		"VIX 22.15 (1d: +5.48%) [closed]",
		"US10Y 4.32% (1d: +1.20%)",
		"  - Crypto Rotation: BTC.D 58.42% (24h: -0.35pp) | ETH/BTC 0.03134 (24h: +0.19%)",
	} {
		if !strings.Contains(out, want) {
			t.Fatalf("expected %q in macro output:\n%s", want, out)
		}
	}
}
