package market

import (
	"bunnytrade/logger"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/gorilla/websocket"
)

const (
	binanceLiqWSURL = "wss://fstream.binance.com/ws/!forceOrder@arr"
	okxLiqWSURL     = "wss://ws.okx.com/ws/v5/public"
	bybitLiqWSURL   = "wss://stream.bybit.com/v5/public/linear"

	liqFlowMaxWindowMin  = 1440 // 24h rolling minute buckets
	liqFlowSaveInterval  = time.Minute
	liqFlowPingInterval  = 20 * time.Second
	liqFlowReadTimeout   = 45 * time.Second
	liqFlowBybitSubBatch = 10
)

type liqFlowPersistedState struct {
	SavedAt     int64                       `json:"saved_at"`
	SeenMinutes []int64                     `json:"seen_minutes"`
	Buckets     map[string]map[int64]*LiqFlowWindow `json:"buckets"`
}

type liqFlowStore struct {
	mu          sync.RWMutex
	buckets     map[string]map[int64]*LiqFlowWindow
	seenMinutes map[int64]struct{}
	bybitSubSet map[string]bool
	statePath   string
}

func newLiqFlowStore(statePath string) *liqFlowStore {
	return &liqFlowStore{
		buckets:     make(map[string]map[int64]*LiqFlowWindow),
		seenMinutes: make(map[int64]struct{}),
		bybitSubSet: make(map[string]bool),
		statePath:   statePath,
	}
}

var (
	globalLiqStore     = newLiqFlowStore("")
	liqCollectorOnce   sync.Once
	liqCollectorActive atomic.Bool
)

func resolveLiqFlowStatePath() string {
	if env := strings.TrimSpace(os.Getenv("LIQ_FLOW_STATE_PATH")); env != "" {
		return env
	}
	for _, dir := range []string{"./data", "/app/data"} {
		if info, err := os.Stat(dir); err == nil && info.IsDir() {
			return filepath.Join(dir, "liq_flow_state.json")
		}
	}
	return ""
}

// StartLiqFlowCollector launches the 3 background liquidation WS consumers (BN, OKX, BYB)
// and periodic minute-bucket persistence. Safe to call multiple times.
func StartLiqFlowCollector() {
	liqCollectorOnce.Do(func() {
		path := resolveLiqFlowStatePath()
		globalLiqStore.mu.Lock()
		globalLiqStore.statePath = path
		globalLiqStore.mu.Unlock()
		if path != "" {
			if err := globalLiqStore.loadFromDisk(time.Now().UTC()); err != nil && !os.IsNotExist(err) {
				logger.Warnf("⚠️ [LiqFlow] Failed to load state (%s): %v", path, err)
			}
		}
		liqCollectorActive.Store(true)

		go runBinanceLiqWS()
		go runOKXLiqWS()
		go runBybitLiqWS()
		go runLiqFlowHousekeeper()
		logger.Infof("🌊 [LiqFlow] Collector started (BN+OKX+BYB Top50, persist=%q)", path)
	})
}

func (s *liqFlowStore) record(symbol string, isLong bool, usd float64, ts time.Time) {
	if symbol == "" || usd <= 0 {
		return
	}
	symbol = Normalize(symbol)
	m := ts.UTC().Unix() / 60

	s.mu.Lock()
	defer s.mu.Unlock()
	s.seenMinutes[m] = struct{}{}
	symMap, ok := s.buckets[symbol]
	if !ok {
		symMap = make(map[int64]*LiqFlowWindow)
		s.buckets[symbol] = symMap
	}
	w, ok := symMap[m]
	if !ok {
		w = &LiqFlowWindow{}
		symMap[m] = w
	}
	if isLong {
		w.LongUSD += usd
		w.LongEvents++
	} else {
		w.ShortUSD += usd
		w.ShortEvents++
	}
}

func (s *liqFlowStore) touchMinute(ts time.Time) {
	m := ts.UTC().Unix() / 60
	s.mu.Lock()
	s.seenMinutes[m] = struct{}{}
	s.mu.Unlock()
}

func (s *liqFlowStore) prune(now time.Time) {
	cutoffMin := now.UTC().Unix()/60 - liqFlowMaxWindowMin
	s.mu.Lock()
	defer s.mu.Unlock()
	for m := range s.seenMinutes {
		if m < cutoffMin {
			delete(s.seenMinutes, m)
		}
	}
	for sym, symMap := range s.buckets {
		for m := range symMap {
			if m < cutoffMin {
				delete(symMap, m)
			}
		}
		if len(symMap) == 0 {
			delete(s.buckets, sym)
		}
	}
}

func (s *liqFlowStore) saveToDisk(now time.Time) error {
	s.prune(now)

	s.mu.RLock()
	path := s.statePath
	if path == "" {
		s.mu.RUnlock()
		return nil
	}
	seen := make([]int64, 0, len(s.seenMinutes))
	for m := range s.seenMinutes {
		seen = append(seen, m)
	}
	bucketsCopy := make(map[string]map[int64]*LiqFlowWindow, len(s.buckets))
	for sym, symMap := range s.buckets {
		inner := make(map[int64]*LiqFlowWindow, len(symMap))
		for m, w := range symMap {
			wCopy := *w
			inner[m] = &wCopy
		}
		bucketsCopy[sym] = inner
	}
	s.mu.RUnlock()

	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	data, err := json.Marshal(liqFlowPersistedState{
		SavedAt:     now.UTC().Unix(),
		SeenMinutes: seen,
		Buckets:     bucketsCopy,
	})
	if err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

func (s *liqFlowStore) loadFromDisk(now time.Time) error {
	s.mu.RLock()
	path := s.statePath
	s.mu.RUnlock()
	if path == "" {
		return nil
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	var st liqFlowPersistedState
	if err := json.Unmarshal(raw, &st); err != nil {
		return err
	}
	cutoffMin := now.UTC().Unix()/60 - liqFlowMaxWindowMin

	s.mu.Lock()
	defer s.mu.Unlock()
	for _, m := range st.SeenMinutes {
		if m >= cutoffMin {
			s.seenMinutes[m] = struct{}{}
		}
	}
	for sym, symMap := range st.Buckets {
		for m, w := range symMap {
			if m < cutoffMin || w == nil {
				continue
			}
			dstMap, ok := s.buckets[sym]
			if !ok {
				dstMap = make(map[int64]*LiqFlowWindow)
				s.buckets[sym] = dstMap
			}
			wCopy := *w
			dstMap[m] = &wCopy
		}
	}
	return nil
}

func (s *liqFlowStore) aggregate(symbol string, now time.Time) (w1h, w4h, w24h LiqFlowWindow, covMin int) {
	nowMin := now.UTC().Unix() / 60
	c1 := nowMin - 60
	c4 := nowMin - 240
	c24 := nowMin - liqFlowMaxWindowMin

	s.mu.RLock()
	defer s.mu.RUnlock()

	for m := range s.seenMinutes {
		if m >= c24 {
			covMin++
		}
	}
	if covMin == 0 {
		covMin = 1
	}

	if symMap, ok := s.buckets[Normalize(symbol)]; ok {
		for m, w := range symMap {
			if m < c24 {
				continue
			}
			w24h.LongUSD += w.LongUSD
			w24h.ShortUSD += w.ShortUSD
			w24h.LongEvents += w.LongEvents
			w24h.ShortEvents += w.ShortEvents
			if m >= c4 {
				w4h.LongUSD += w.LongUSD
				w4h.ShortUSD += w.ShortUSD
				w4h.LongEvents += w.LongEvents
				w4h.ShortEvents += w.ShortEvents
			}
			if m >= c1 {
				w1h.LongUSD += w.LongUSD
				w1h.ShortUSD += w.ShortUSD
				w1h.LongEvents += w.LongEvents
				w1h.ShortEvents += w.ShortEvents
			}
		}
	}
	return
}

func (s *liqFlowStore) setBybitSubscribed(syms []string) {
	m := make(map[string]bool, len(syms))
	for _, sym := range syms {
		m[sym] = true
	}
	s.mu.Lock()
	s.bybitSubSet = m
	s.mu.Unlock()
}

func (s *liqFlowStore) hasBybitSub(symbol string) bool {
	s.mu.RLock()
	ok := s.bybitSubSet[symbol]
	s.mu.RUnlock()
	return ok
}

// GetLiqFlowSnapshot builds the rolling 1h/4h/24h liquidation summary for a symbol,
// annotating the exact exchanges covering it so callers never confuse missing feeds with zero activity.
func GetLiqFlowSnapshot(symbol string, isXyzAsset bool) *LiqFlowSnapshot {
	if isXyzAsset || !liqCollectorActive.Load() {
		return nil
	}
	norm := Normalize(symbol)

	bnPerps, _ := getBinancePremiumSnapshot()
	okxMap := getOKXSwapRegistry()

	var sources []string
	if _, ok := bnPerps[norm]; ok {
		sources = append(sources, "BN")
	}
	if resolveOKXSwapInstID(norm, okxMap) != "" {
		sources = append(sources, "OKX")
	}
	if globalLiqStore.hasBybitSub(norm) {
		sources = append(sources, "BYB")
	} else {
		// Fall back to checking Top50 list if WS hasn't populated the subset yet
		_, top50 := getBybitTickersSnapshot()
		for _, s := range top50 {
			if s == norm {
				sources = append(sources, "BYB")
				break
			}
		}
	}
	if len(sources) == 0 {
		return nil
	}

	w1h, w4h, w24h, covMin := globalLiqStore.aggregate(norm, time.Now().UTC())
	return &LiqFlowSnapshot{
		Symbol:       norm,
		Sources:      sources,
		BNOnlySample: len(sources) == 1 && sources[0] == "BN",
		CoverageMin:  covMin,
		W1h:          w1h,
		W4h:          w4h,
		W24h:         w24h,
	}
}

func runLiqFlowHousekeeper() {
	ticker := time.NewTicker(liqFlowSaveInterval)
	defer ticker.Stop()
	for range ticker.C {
		now := time.Now().UTC()
		globalLiqStore.touchMinute(now)
		if err := globalLiqStore.saveToDisk(now); err != nil {
			logger.Warnf("⚠️ [LiqFlow] Save state failed: %v", err)
		}
	}
}

func runBinanceLiqWS() {
	backoff := 2 * time.Second
	for {
		t0 := time.Now()
		err := consumeBinanceLiqStream()
		if time.Since(t0) > time.Minute {
			backoff = 2 * time.Second
		}
		logger.Infof("⚠️ [LiqFlow-BN] Disconnected: %v (reconnecting in %s)", err, backoff)
		time.Sleep(backoff)
		if backoff < 30*time.Second {
			backoff *= 2
		}
	}
}

func consumeBinanceLiqStream() error {
	conn, _, err := websocket.DefaultDialer.Dial(binanceLiqWSURL, nil)
	if err != nil {
		return err
	}
	defer conn.Close()
	globalLiqStore.touchMinute(time.Now().UTC())

	for {
		_ = conn.SetReadDeadline(time.Now().Add(90 * time.Second))
		_, msg, err := conn.ReadMessage()
		if err != nil {
			return err
		}
		sym, isLong, usd, ts, ok := parseBinanceForceOrder(msg)
		if ok {
			globalLiqStore.record(sym, isLong, usd, ts)
		}
	}
}

func parseBinanceForceOrder(msg []byte) (symbol string, isLong bool, usd float64, ts time.Time, ok bool) {
	var payload struct {
		Event string `json:"e"`
		Order struct {
			Symbol      string `json:"s"`
			Side        string `json:"S"` // SELL => Long liquidated; BUY => Short liquidated
			Price       string `json:"p"`
			AvgPrice    string `json:"ap"`
			Qty         string `json:"q"`
			LastFilled  string `json:"l"`
			AccumFilled string `json:"z"`
			TradeTime   int64  `json:"T"`
		} `json:"o"`
	}
	if err := json.Unmarshal(msg, &payload); err != nil || payload.Event != "forceOrder" {
		return "", false, 0, time.Time{}, false
	}
	sym := Normalize(payload.Order.Symbol)
	if !strings.HasSuffix(sym, "USDT") {
		return "", false, 0, time.Time{}, false
	}
	sideUpper := strings.ToUpper(payload.Order.Side)
	if sideUpper == "SELL" {
		isLong = true
	} else if sideUpper == "BUY" {
		isLong = false
	} else {
		return "", false, 0, time.Time{}, false
	}

	px, _ := strconv.ParseFloat(payload.Order.AvgPrice, 64)
	if px <= 0 {
		px, _ = strconv.ParseFloat(payload.Order.Price, 64)
	}
	qty, _ := strconv.ParseFloat(payload.Order.AccumFilled, 64)
	if qty <= 0 {
		qty, _ = strconv.ParseFloat(payload.Order.LastFilled, 64)
	}
	if qty <= 0 {
		qty, _ = strconv.ParseFloat(payload.Order.Qty, 64)
	}
	usd = px * qty
	if usd <= 0 {
		return "", false, 0, time.Time{}, false
	}
	if payload.Order.TradeTime > 0 {
		ts = time.UnixMilli(payload.Order.TradeTime).UTC()
	} else {
		ts = time.Now().UTC()
	}
	return sym, isLong, usd, ts, true
}

func runOKXLiqWS() {
	backoff := 2 * time.Second
	for {
		t0 := time.Now()
		err := consumeOKXLiqStream()
		if time.Since(t0) > time.Minute {
			backoff = 2 * time.Second
		}
		logger.Infof("⚠️ [LiqFlow-OKX] Disconnected: %v (reconnecting in %s)", err, backoff)
		time.Sleep(backoff)
		if backoff < 30*time.Second {
			backoff *= 2
		}
	}
}

func consumeOKXLiqStream() error {
	conn, _, err := websocket.DefaultDialer.Dial(okxLiqWSURL, nil)
	if err != nil {
		return err
	}
	defer conn.Close()

	sub := map[string]interface{}{
		"op":   "subscribe",
		"args": []map[string]string{{"channel": "liquidation-orders", "instType": "SWAP"}},
	}
	if err := conn.WriteJSON(sub); err != nil {
		return err
	}
	globalLiqStore.touchMinute(time.Now().UTC())

	done := make(chan struct{})
	defer close(done)
	var writeMu sync.Mutex
	go func() {
		ticker := time.NewTicker(liqFlowPingInterval)
		defer ticker.Stop()
		for {
			select {
			case <-done:
				return
			case <-ticker.C:
				writeMu.Lock()
				_ = conn.WriteMessage(websocket.TextMessage, []byte("ping"))
				writeMu.Unlock()
			}
		}
	}()

	for {
		_ = conn.SetReadDeadline(time.Now().Add(liqFlowReadTimeout))
		_, msg, err := conn.ReadMessage()
		if err != nil {
			return err
		}
		if string(msg) == "pong" {
			continue
		}
		okxMap := getOKXSwapRegistry()
		bnPerps, _ := getBinancePremiumSnapshot()
		for _, ev := range parseOKXLiqEvents(msg, okxMap, bnPerps) {
			globalLiqStore.record(ev.symbol, ev.isLong, ev.usd, ev.ts)
		}
	}
}

type parsedLiqEvent struct {
	symbol string
	isLong bool
	usd    float64
	ts     time.Time
}

func canonicalOKXSymbol(instID string, bnPerps map[string]float64) string {
	if !strings.HasSuffix(instID, "-USDT-SWAP") {
		return ""
	}
	base := strings.TrimSuffix(instID, "-USDT-SWAP")
	sym := Normalize(base + "USDT")
	if len(bnPerps) > 0 {
		if _, ok := bnPerps[sym]; !ok {
			if _, ok1000 := bnPerps["1000"+sym]; ok1000 {
				return "1000" + sym
			}
		}
	}
	return sym
}

func parseOKXLiqEvents(msg []byte, okxCtValMap, bnPerps map[string]float64) []parsedLiqEvent {
	var payload struct {
		Event string `json:"event"`
		Data  []struct {
			InstID  string `json:"instId"`
			Details []struct {
				BkPx    string `json:"bkPx"`
				PosSide string `json:"posSide"`
				Side    string `json:"side"`
				Sz      string `json:"sz"`
				Ts      string `json:"ts"`
			} `json:"details"`
		} `json:"data"`
	}
	if err := json.Unmarshal(msg, &payload); err != nil || payload.Event != "" || len(payload.Data) == 0 {
		return nil
	}

	var out []parsedLiqEvent
	for _, block := range payload.Data {
		ctVal := okxCtValMap[block.InstID]
		if ctVal <= 0 {
			continue
		}
		sym := canonicalOKXSymbol(block.InstID, bnPerps)
		if sym == "" {
			continue
		}
		for _, d := range block.Details {
			px, e1 := strconv.ParseFloat(d.BkPx, 64)
			sz, e2 := strconv.ParseFloat(d.Sz, 64)
			if e1 != nil || e2 != nil || px <= 0 || sz <= 0 {
				continue
			}
			var isLong bool
			switch strings.ToLower(d.PosSide) {
			case "long":
				isLong = true
			case "short":
				isLong = false
			default: // "net" mode falls back to forced order execution side
				isLong = strings.ToLower(d.Side) == "sell"
			}
			ts := time.Now().UTC()
			if ms, err := strconv.ParseInt(d.Ts, 10, 64); err == nil && ms > 0 {
				ts = time.UnixMilli(ms).UTC()
			}
			out = append(out, parsedLiqEvent{
				symbol: sym,
				isLong: isLong,
				usd:    sz * ctVal * px,
				ts:     ts,
			})
		}
	}
	return out
}

func runBybitLiqWS() {
	backoff := 2 * time.Second
	for {
		t0 := time.Now()
		err := consumeBybitLiqStream()
		if time.Since(t0) > time.Minute {
			backoff = 2 * time.Second
		}
		logger.Infof("⚠️ [LiqFlow-BYB] Disconnected: %v (reconnecting in %s)", err, backoff)
		time.Sleep(backoff)
		if backoff < 30*time.Second {
			backoff *= 2
		}
	}
}

func consumeBybitLiqStream() error {
	_, top50 := getBybitTickersSnapshot()
	if len(top50) == 0 {
		return fmt.Errorf("bybit top50 empty")
	}

	conn, _, err := websocket.DefaultDialer.Dial(bybitLiqWSURL, nil)
	if err != nil {
		return err
	}
	defer conn.Close()

	for i := 0; i < len(top50); i += liqFlowBybitSubBatch {
		end := i + liqFlowBybitSubBatch
		if end > len(top50) {
			end = len(top50)
		}
		args := make([]string, 0, end-i)
		for _, sym := range top50[i:end] {
			args = append(args, "allLiquidation."+sym)
		}
		if err := conn.WriteJSON(map[string]interface{}{"op": "subscribe", "args": args}); err != nil {
			return err
		}
	}
	globalLiqStore.setBybitSubscribed(top50)
	globalLiqStore.touchMinute(time.Now().UTC())

	done := make(chan struct{})
	defer close(done)
	var writeMu sync.Mutex
	go func() {
		ticker := time.NewTicker(liqFlowPingInterval)
		defer ticker.Stop()
		for {
			select {
			case <-done:
				return
			case <-ticker.C:
				writeMu.Lock()
				_ = conn.WriteJSON(map[string]string{"op": "ping"})
				writeMu.Unlock()
			}
		}
	}()

	for {
		_ = conn.SetReadDeadline(time.Now().Add(liqFlowReadTimeout))
		_, msg, err := conn.ReadMessage()
		if err != nil {
			return err
		}
		for _, ev := range parseBybitLiqEvents(msg) {
			globalLiqStore.record(ev.symbol, ev.isLong, ev.usd, ev.ts)
		}
	}
}

func parseBybitLiqEvents(msg []byte) []parsedLiqEvent {
	var payload struct {
		Topic string `json:"topic"`
		Data  []struct {
			Symbol string `json:"s"`
			Side   string `json:"S"` // Bybit: "Buy" => Long liquidated; "Sell" => Short liquidated
			Size   string `json:"v"`
			Price  string `json:"p"`
			TimeMs int64  `json:"T"`
		} `json:"data"`
	}
	if err := json.Unmarshal(msg, &payload); err != nil || !strings.HasPrefix(payload.Topic, "allLiquidation.") || len(payload.Data) == 0 {
		return nil
	}
	out := make([]parsedLiqEvent, 0, len(payload.Data))
	for _, d := range payload.Data {
		sym := Normalize(d.Symbol)
		if !strings.HasSuffix(sym, "USDT") {
			continue
		}
		var isLong bool
		switch d.Side {
		case "Buy":
			isLong = true
		case "Sell":
			isLong = false
		default:
			continue
		}
		v, e1 := strconv.ParseFloat(d.Size, 64)
		p, e2 := strconv.ParseFloat(d.Price, 64)
		if e1 != nil || e2 != nil || v <= 0 || p <= 0 {
			continue
		}
		ts := time.Now().UTC()
		if d.TimeMs > 0 {
			ts = time.UnixMilli(d.TimeMs).UTC()
		}
		out = append(out, parsedLiqEvent{
			symbol: sym,
			isLong: isLong,
			usd:    v * p,
			ts:     ts,
		})
	}
	return out
}

func formatCoverageDur(minutes int) string {
	if minutes <= 0 {
		return "0m"
	}
	if minutes < 60 {
		return fmt.Sprintf("%dm", minutes)
	}
	if minutes >= 1440 {
		return "24h"
	}
	hours := minutes / 60
	rem := minutes % 60
	if rem == 0 {
		return fmt.Sprintf("%dh", hours)
	}
	return fmt.Sprintf("%dh%dm", hours, rem)
}

// FormatLiqFlowPrompt renders realized forced liquidation flows with explicit exchange scope & coverage window.
func FormatLiqFlowPrompt(lf *LiqFlowSnapshot) string {
	if lf == nil || len(lf.Sources) == 0 {
		return ""
	}
	srcLabel := strings.Join(lf.Sources, "+")
	if lf.BNOnlySample {
		srcLabel = "BN-only sampled"
	}
	covStr := formatCoverageDur(lf.CoverageMin)

	if lf.W24h.LongEvents == 0 && lf.W24h.ShortEvents == 0 {
		return fmt.Sprintf("Liq Flow (%s, cov %s): 0 recorded", srcLabel, covStr)
	}

	return fmt.Sprintf("Liq Flow (%s, cov %s): %s", srcLabel, covStr, formatLiqFlowWindows(lf, covStr))
}

func formatLiqFlowWindows(lf *LiqFlowSnapshot, covStr string) string {
	dom1h := ""
	tot1h := lf.W1h.LongUSD + lf.W1h.ShortUSD
	if tot1h > 0 {
		if lf.W1h.ShortUSD >= lf.W1h.LongUSD {
			dom1h = fmt.Sprintf(" [%.0f%% S]", (lf.W1h.ShortUSD/tot1h)*100.0)
		} else {
			dom1h = fmt.Sprintf(" [%.0f%% L]", (lf.W1h.LongUSD/tot1h)*100.0)
		}
	}

	cov := lf.CoverageMin
	switch {
	case cov < 60:
		return fmt.Sprintf("%s L %s (%d) vs S %s (%d)%s (1h/4h/24h warming)",
			covStr,
			formatUSDCompact(lf.W1h.LongUSD), lf.W1h.LongEvents,
			formatUSDCompact(lf.W1h.ShortUSD), lf.W1h.ShortEvents,
			dom1h)
	case cov < 240:
		base := fmt.Sprintf("1h L %s (%d) vs S %s (%d)%s",
			formatUSDCompact(lf.W1h.LongUSD), lf.W1h.LongEvents,
			formatUSDCompact(lf.W1h.ShortUSD), lf.W1h.ShortEvents,
			dom1h)
		if cov >= 90 {
			return fmt.Sprintf("%s | partial(%s): L %s / S %s (4h/24h warming)",
				base, covStr,
				formatUSDCompact(lf.W24h.LongUSD), formatUSDCompact(lf.W24h.ShortUSD))
		}
		return base + " (4h/24h warming)"
	case cov < 1440:
		return fmt.Sprintf("1h L %s (%d) vs S %s (%d)%s | 4h: L %s / S %s | 24h(partial %s): L %s / S %s",
			formatUSDCompact(lf.W1h.LongUSD), lf.W1h.LongEvents,
			formatUSDCompact(lf.W1h.ShortUSD), lf.W1h.ShortEvents,
			dom1h,
			formatUSDCompact(lf.W4h.LongUSD), formatUSDCompact(lf.W4h.ShortUSD),
			covStr,
			formatUSDCompact(lf.W24h.LongUSD), formatUSDCompact(lf.W24h.ShortUSD))
	default:
		return fmt.Sprintf("1h L %s (%d) vs S %s (%d)%s | 4h: L %s / S %s | 24h: L %s / S %s",
			formatUSDCompact(lf.W1h.LongUSD), lf.W1h.LongEvents,
			formatUSDCompact(lf.W1h.ShortUSD), lf.W1h.ShortEvents,
			dom1h,
			formatUSDCompact(lf.W4h.LongUSD), formatUSDCompact(lf.W4h.ShortUSD),
			formatUSDCompact(lf.W24h.LongUSD), formatUSDCompact(lf.W24h.ShortUSD))
	}
}
