package market

import (
	"strings"
	"testing"
	"time"
)

func TestParseByKaranteliETFAndEvents(t *testing.T) {
	etfJSON := `{
		"assets": {
			"BTC": {
				"latest_finalized": {"date": "2026-12-18", "net_inflow_usd": 12551830},
				"last_30_days": [
					{"date": "2026-12-16", "net_inflow_usd": -50000000},
					{"date": "2026-12-17", "net_inflow_usd": -89352004},
					{"date": "2026-12-18", "net_inflow_usd": 12551830}
				]
			},
			"ETH": {
				"latest_finalized": {"date": "2026-12-18", "net_inflow_usd": 42999832},
				"last_30_days": [
					{"date": "2026-12-17", "net_inflow_usd": 49286846},
					{"date": "2026-12-18", "net_inflow_usd": 42999832}
				]
			},
			"SOL": {"latest_finalized": {"date": "2026-12-18", "net_inflow_usd": 0}},
			"XRP": {"latest_finalized": {"date": "2026-12-18", "net_inflow_usd": 0}}
		}
	}`
	etfSummary := parseByKaranteliETF([]byte(etfJSON))
	for _, want := range []string{
		"BTC +$12.6M (prev: -$89.4M)",
		"ETH +$43.0M (prev: +$49.3M)",
	} {
		if !strings.Contains(etfSummary, want) {
			t.Fatalf("expected %q in ETF summary: %s", want, etfSummary)
		}
	}
	if strings.Contains(etfSummary, "SOL") || strings.Contains(etfSummary, "XRP") {
		t.Fatalf("zero-flow assets should be omitted: %s", etfSummary)
	}

	now := time.Date(2026, 12, 21, 12, 0, 0, 0, time.UTC)
	eventsJSON := `{
		"next_meeting": {"event_time": "2027-01-27T19:00:00.000Z", "kind": "FOMC", "label": "FOMC statement · January 26-27, 2027"},
		"cpi": {"next_release": null},
		"nfp": {"next_release": null},
		"events": [
			{"event_time": "2026-12-18T13:30:00.000Z", "kind": "NFP", "label": "Employment Situation (jobs report) · November 2026 data"},
			{"event_time": "2026-12-23T13:30:00.000Z", "kind": "CPI", "label": "CPI release · November 2026 data"},
			{"event_time": "2027-01-27T19:00:00.000Z", "kind": "FOMC", "label": "FOMC statement · January 26-27, 2027"},
			{"event_time": "2027-02-05T13:30:00.000Z", "kind": "NFP", "label": "Employment Situation (jobs report) · January 2027 data"},
			{"event_time": "2027-03-10T12:30:00.000Z", "kind": "CPI", "label": "CPI release · February 2027 data"}
		]
	}`
	macroSummary := parseByKaranteliEvents([]byte(eventsJSON), now)
	for _, want := range []string{
		"CPI in 2d (2026-12-23)",
		"FOMC in 37d (2027-01-27)",
		"NFP in 46d (2027-02-05)",
	} {
		if !strings.Contains(macroSummary, want) {
			t.Fatalf("expected %q in macro summary: %s", want, macroSummary)
		}
	}
	if strings.Contains(macroSummary, "2026-12-18") {
		t.Fatalf("past event should be filtered out: %s", macroSummary)
	}
	if strings.Contains(macroSummary, "2027-03-10") {
		t.Fatalf("events beyond the nearest 3 should be truncated: %s", macroSummary)
	}

	rendered := FormatMacroETFContext(&MacroETFContext{
		ETFSummary:   etfSummary,
		MacroSummary: macroSummary,
	})
	if !strings.Contains(rendered, "Spot ETF Net Flow:") || !strings.Contains(rendered, "Macro Calendar:") {
		t.Fatalf("unexpected rendered macro context:\n%s", rendered)
	}
}
