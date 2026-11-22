package market

import (
	"strings"
	"testing"
	"time"
)

func TestParseByKaranteliETFAndEvents(t *testing.T) {
	etfJSON := `{
		"assets": {
			"BTC": {"latest_finalized": {"date": "2026-11-20", "net_flow_usd": -582200000}},
			"ETH": {"latest_finalized": {"date": "2026-11-20", "net_flow_usd": 131200000}},
			"SOL": {"provisional": {"date": "2026-11-21", "net_flow_usd": 12400000}}
		}
	}`
	etfSummary := parseByKaranteliETF([]byte(etfJSON))
	if !strings.Contains(etfSummary, "BTC -$582.2M") || !strings.Contains(etfSummary, "ETH +$131.2M") || !strings.Contains(etfSummary, "SOL +$12.4M est") {
		t.Fatalf("unexpected ETF summary: %s", etfSummary)
	}

	now := time.Date(2026, 11, 22, 12, 0, 0, 0, time.UTC)
	eventsJSON := `{
		"cpi": {"next_release": "2026-11-27"},
		"nfp": {"next_release": "2026-12-04"},
		"events": [
			{"name": "FOMC", "date": "2026-12-09"},
			{"name": "PastEvent", "date": "2026-11-20"}
		]
	}`
	macroSummary := parseByKaranteliEvents([]byte(eventsJSON), now)
	if !strings.Contains(macroSummary, "CPI in 5d (2026-11-27)") || !strings.Contains(macroSummary, "FOMC in 17d (2026-12-09)") {
		t.Fatalf("unexpected macro summary: %s", macroSummary)
	}
	if strings.Contains(macroSummary, "PastEvent") {
		t.Fatalf("past event should be filtered out: %s", macroSummary)
	}

	rendered := FormatMacroETFContext(&MacroETFContext{
		ETFSummary:   etfSummary,
		MacroSummary: macroSummary,
	})
	if !strings.Contains(rendered, "Spot ETF Net Flow:") || !strings.Contains(rendered, "Macro Calendar:") {
		t.Fatalf("unexpected rendered macro context:\n%s", rendered)
	}
}
