package market

import (
	"encoding/json"
	"fmt"
	"io"
	"math"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"bunnytrade/logger"
)

const (
	bykaranteliETFURL    = "https://bykaranteli.com/api/public/etf"
	bykaranteliEventsURL = "https://bykaranteli.com/api/public/events"
	macroCacheTTL        = 30 * time.Minute
	macroStaleTTL        = 2 * time.Hour
)

// MacroETFContext holds compact global ETF net flow and upcoming macro calendar context.
type MacroETFContext struct {
	ETFSummary   string
	MacroSummary string
	UpdatedAt    time.Time
}

var (
	macroCache      *MacroETFContext
	macroCacheMutex sync.RWMutex
)

// GetMacroAndETFContext fetches ByKaranteli global Spot ETF flows and upcoming macro calendar events.
// Results are cached globally for 30 minutes (shared across all symbols, max 2 requests per 30m).
func GetMacroAndETFContext(apiKey string) *MacroETFContext {
	if strings.TrimSpace(apiKey) == "" {
		return nil
	}

	macroCacheMutex.RLock()
	if macroCache != nil && time.Since(macroCache.UpdatedAt) < macroCacheTTL {
		cached := macroCache
		macroCacheMutex.RUnlock()
		return cached
	}
	stale := macroCache
	macroCacheMutex.RUnlock()

	var etfSummary, macroSummary string
	var wg sync.WaitGroup
	wg.Add(2)
	go func() {
		defer wg.Done()
		if body, err := fetchByKaranteliJSON(bykaranteliETFURL, apiKey); err == nil {
			etfSummary = parseByKaranteliETF(body)
		} else {
			logger.Debugf("ByKaranteli ETF fetch failed: %v", err)
		}
	}()
	go func() {
		defer wg.Done()
		if body, err := fetchByKaranteliJSON(bykaranteliEventsURL, apiKey); err == nil {
			macroSummary = parseByKaranteliEvents(body, time.Now().UTC())
		} else {
			logger.Debugf("ByKaranteli events fetch failed: %v", err)
		}
	}()
	wg.Wait()

	if etfSummary == "" && macroSummary == "" {
		if stale != nil && time.Since(stale.UpdatedAt) < macroStaleTTL {
			return stale
		}
		return nil
	}

	ctx := &MacroETFContext{
		ETFSummary:   etfSummary,
		MacroSummary: macroSummary,
		UpdatedAt:    time.Now(),
	}
	macroCacheMutex.Lock()
	macroCache = ctx
	macroCacheMutex.Unlock()
	return ctx
}

// FormatMacroETFContext renders global ETF and macro calendar lines for prompt injection.
func FormatMacroETFContext(m *MacroETFContext) string {
	if m == nil || (m.ETFSummary == "" && m.MacroSummary == "") {
		return ""
	}
	var sb strings.Builder
	if m.ETFSummary != "" {
		sb.WriteString("  - Spot ETF Net Flow: " + m.ETFSummary + "\n")
	}
	if m.MacroSummary != "" {
		sb.WriteString("  - Macro Calendar: " + m.MacroSummary + "\n")
	}
	return sb.String()
}

func fetchByKaranteliJSON(url, apiKey string) ([]byte, error) {
	req, err := http.NewRequest(http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+apiKey)
	req.Header.Set("Accept", "application/json")

	resp, err := liqHTTPClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(io.LimitReader(resp.Body, 2<<20))
	if err != nil {
		return nil, err
	}
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	return body, nil
}

func parseByKaranteliETF(body []byte) string {
	var root map[string]any
	if err := json.Unmarshal(body, &root); err != nil {
		return ""
	}
	assets, _ := root["assets"].(map[string]any)
	if len(assets) == 0 {
		return ""
	}

	order := []string{"BTC", "ETH", "SOL", "XRP"}
	parts := make([]string, 0, len(order))
	latestDate := ""

	for _, sym := range order {
		rawAsset, ok := assets[sym].(map[string]any)
		if !ok {
			continue
		}
		block := asMap(rawAsset["latest_finalized"])
		tag := ""
		if len(block) == 0 {
			block = asMap(rawAsset["provisional"])
			tag = " est"
		}
		if len(block) == 0 {
			continue
		}
		flow, hasFlow := firstFloatField(block, etfFlowKeys...)
		if !hasFlow || flow == 0 {
			continue
		}
		blockDate := firstStringField(block, etfDateKeys...)
		if latestDate == "" && blockDate != "" {
			latestDate = blockDate
		}
		part := fmt.Sprintf("%s %s%s", sym, formatSignedUSDCompact(flow), tag)
		if prevFlow, hasPrev := extractPreviousETFFlow(rawAsset, block, blockDate, flow); hasPrev {
			part += fmt.Sprintf(" (prev: %s)", formatSignedUSDCompact(prevFlow))
		}
		parts = append(parts, part)
	}

	if len(parts) == 0 {
		return ""
	}
	out := strings.Join(parts, " | ")
	if latestDate != "" {
		out += fmt.Sprintf(" (as of %s)", latestDate)
	}
	return out
}

var (
	etfFlowKeys = []string{"net_flow_usd", "net_inflow_usd", "total_net_flow_usd", "flow_usd", "net_flow", "total_usd", "net_usd"}
	etfDateKeys = []string{"date", "trade_date", "as_of", "session_date"}
)

func extractPreviousETFFlow(rawAsset, currentBlock map[string]any, currentDate string, currentFlow float64) (float64, bool) {
	if v, ok := firstFloatField(currentBlock, "prev_net_flow_usd", "previous_net_flow_usd", "prior_net_flow_usd", "prev_net_inflow_usd", "previous_flow_usd", "prev_flow_usd"); ok {
		return v, true
	}
	for _, key := range []string{"previous_finalized", "prev_finalized", "previous", "prev"} {
		if prevBlock := asMap(rawAsset[key]); len(prevBlock) > 0 {
			if v, ok := firstFloatField(prevBlock, etfFlowKeys...); ok {
				return v, true
			}
		}
	}
	for _, key := range []string{"history", "daily", "flows", "data"} {
		arr, ok := rawAsset[key].([]any)
		if !ok {
			continue
		}
		for _, item := range arr {
			m := asMap(item)
			if len(m) == 0 {
				continue
			}
			d := firstStringField(m, etfDateKeys...)
			if d != "" && currentDate != "" && d == currentDate {
				continue
			}
			v, ok := firstFloatField(m, etfFlowKeys...)
			if !ok {
				continue
			}
			if d == "" && currentDate == "" && v == currentFlow {
				continue
			}
			return v, true
		}
	}
	if arr, ok := rawAsset["last_30_days"].([]any); ok {
		for i := len(arr) - 1; i >= 0; i-- {
			m := asMap(arr[i])
			if len(m) == 0 {
				continue
			}
			d := firstStringField(m, etfDateKeys...)
			if d != "" && currentDate != "" && d >= currentDate {
				continue
			}
			if v, ok := firstFloatField(m, etfFlowKeys...); ok {
				return v, true
			}
		}
	}
	return 0, false
}

type upcomingEvent struct {
	name     string
	dateStr  string
	daysLeft int
}

func parseByKaranteliEvents(body []byte, nowUTC time.Time) string {
	var root map[string]any
	if err := json.Unmarshal(body, &root); err != nil {
		return ""
	}

	todayUTC := time.Date(nowUTC.Year(), nowUTC.Month(), nowUTC.Day(), 0, 0, 0, 0, time.UTC)
	seen := make(map[string]bool)
	var upcoming []upcomingEvent

	addEvent := func(name, dateRaw string) {
		name = strings.TrimSpace(name)
		dateRaw = strings.TrimSpace(dateRaw)
		if name == "" || dateRaw == "" {
			return
		}
		t, dateStr, ok := parseEventDate(dateRaw)
		if !ok {
			return
		}
		days := int(math.Round(t.Sub(todayUTC).Hours() / 24.0))
		if days < 0 {
			return
		}
		key := strings.ToUpper(name) + ":" + dateStr
		if seen[key] {
			return
		}
		seen[key] = true
		upcoming = append(upcoming, upcomingEvent{name: name, dateStr: dateStr, daysLeft: days})
	}

	// Top-level CPI / NFP / FOMC next_release objects
	for _, pair := range []struct {
		key   string
		label string
	}{
		{"fomc", "FOMC"},
		{"cpi", "CPI"},
		{"nfp", "NFP"},
	} {
		if sub := asMap(root[pair.key]); len(sub) > 0 {
			addEvent(pair.label, firstStringField(sub, "next_release", "next_date", "date"))
		}
	}
	if d := firstStringField(root, "next_fomc", "fomc_next_release"); d != "" {
		addEvent("FOMC", d)
	}
	if nextMeeting := asMap(root["next_meeting"]); len(nextMeeting) > 0 {
		name := firstStringField(nextMeeting, "kind", "label", "event", "name")
		addEvent(name, firstStringField(nextMeeting, "event_time", "date"))
	}

	// Calendar list under "events"
	if evList, ok := root["events"].([]any); ok {
		for _, item := range evList {
			m := asMap(item)
			if len(m) == 0 {
				continue
			}
			name := firstStringField(m, "kind", "event", "name", "title", "type")
			if name == "" {
				name = firstStringField(m, "label")
			}
			dateStr := firstStringField(m, "event_time", "date", "release_date", "scheduled_at", "timestamp")
			addEvent(name, dateStr)
		}
	}

	if len(upcoming) == 0 {
		return ""
	}
	sort.Slice(upcoming, func(i, j int) bool {
		if upcoming[i].daysLeft != upcoming[j].daysLeft {
			return upcoming[i].daysLeft < upcoming[j].daysLeft
		}
		return upcoming[i].name < upcoming[j].name
	})
	if len(upcoming) > 3 {
		upcoming = upcoming[:3]
	}
	parts := make([]string, 0, len(upcoming))
	for _, ev := range upcoming {
		switch {
		case ev.daysLeft == 0:
			parts = append(parts, fmt.Sprintf("%s TODAY (%s)", ev.name, ev.dateStr))
		case ev.daysLeft < 0:
			parts = append(parts, fmt.Sprintf("%s %dd ago (%s)", ev.name, -ev.daysLeft, ev.dateStr))
		default:
			parts = append(parts, fmt.Sprintf("%s in %dd (%s)", ev.name, ev.daysLeft, ev.dateStr))
		}
	}
	return strings.Join(parts, " | ")
}

func asMap(v any) map[string]any {
	m, _ := v.(map[string]any)
	return m
}

func firstFloatField(m map[string]any, keys ...string) (float64, bool) {
	for _, k := range keys {
		val, ok := m[k]
		if !ok || val == nil {
			continue
		}
		switch x := val.(type) {
		case float64:
			return x, true
		case int64:
			return float64(x), true
		case string:
			if f, err := strconv.ParseFloat(strings.TrimSpace(x), 64); err == nil {
				return f, true
			}
		}
	}
	return 0, false
}

func firstStringField(m map[string]any, keys ...string) string {
	for _, k := range keys {
		if s, ok := m[k].(string); ok && strings.TrimSpace(s) != "" {
			return strings.TrimSpace(s)
		}
	}
	return ""
}

func parseEventDate(raw string) (time.Time, string, bool) {
	raw = strings.TrimSpace(raw)
	if len(raw) >= 10 {
		if t, err := time.Parse("2006-01-02", raw[:10]); err == nil {
			return t.UTC(), raw[:10], true
		}
	}
	if t, err := time.Parse(time.RFC3339, raw); err == nil {
		d := t.UTC().Format("2006-01-02")
		day := time.Date(t.UTC().Year(), t.UTC().Month(), t.UTC().Day(), 0, 0, 0, 0, time.UTC)
		return day, d, true
	}
	return time.Time{}, "", false
}

func formatSignedUSDCompact(val float64) string {
	sign := "+"
	if val < 0 {
		sign = "-"
	} else if val == 0 {
		return "$0"
	}
	return sign + formatUSDCompact(math.Abs(val))
}
