package trader

import (
	"errors"
	"fmt"
	"math"
	"strings"
	"time"

	"bunnytrade/logger"
	"bunnytrade/market"
	"bunnytrade/store"
	binancecommon "github.com/adshao/go-binance/v2/common"
)

// positionCacheInvalidator is implemented by exchange traders that keep a
// short-lived position cache. The protection checks below always verify
// against fresh exchange data, so the cache is invalidated first.
type positionCacheInvalidator interface {
	InvalidatePositionCache()
}

// stopPriceNormalizer is implemented by exchange adapters that know their
// tick/price grid. Protection flows normalize before cancelling the live stop
// so a deterministic precision rejection cannot create a cancel/place gap.
type stopPriceNormalizer interface {
	NormalizeStopPrice(symbol, positionSide string, price float64) float64
}

func normalizeGuardStopPrice(trader Trader, symbol, positionSide string, price float64) float64 {
	if price <= 0 {
		return price
	}
	if normalizer, ok := trader.(stopPriceNormalizer); ok {
		return normalizer.NormalizeStopPrice(symbol, positionSide, price)
	}
	return price
}

// stopPriceRuleInvalidator is implemented by adapters that cache exchange
// price rules (tickSize etc.). A deterministic precision rejection triggers a
// forced refresh before the one self-heal retry.
type stopPriceRuleInvalidator interface {
	InvalidateStopPriceRules(symbol string)
}

func invalidateGuardStopRules(trader Trader, symbol string) {
	if invalidator, ok := trader.(stopPriceRuleInvalidator); ok {
		invalidator.InvalidateStopPriceRules(symbol)
	}
}

// stopPriceRulePreparer is implemented by adapters that can verify an
// authoritative price grid is available BEFORE the protection flow cancels a
// live stop. Without this preflight a tick-resolution failure after cancel
// would also break the restore order, leaving the position naked.
type stopPriceRulePreparer interface {
	EnsureStopPriceRules(symbol string) error
}

func ensureGuardStopRules(trader Trader, symbol string) error {
	if preparer, ok := trader.(stopPriceRulePreparer); ok {
		return preparer.EnsureStopPriceRules(symbol)
	}
	return nil
}

// isDeterministicStopRejection identifies exchange rule errors that cannot be
// fixed by retrying the identical request (notably Binance -1111 precision).
func isDeterministicStopRejection(err error) bool {
	if err == nil {
		return false
	}
	var apiErr *binancecommon.APIError
	if errors.As(err, &apiErr) && apiErr.Code == -1111 {
		return true
	}
	var apiErrValue binancecommon.APIError
	if errors.As(err, &apiErrValue) && apiErrValue.Code == -1111 {
		return true
	}
	msg := strings.ToLower(err.Error())
	return strings.Contains(msg, "code=-1111") ||
		(strings.Contains(msg, "precision is over") && strings.Contains(msg, "maximum defined"))
}

// validateProtectionPrices rejects opens whose stop loss / take profit would be
// placed on the wrong side of the market, before any exposure is created.
func validateProtectionPrices(action string, marketPrice, stopLoss, takeProfit float64) error {
	if marketPrice <= 0 || stopLoss <= 0 {
		return fmt.Errorf("market price and stop loss must be positive")
	}
	switch action {
	case "open_long":
		if stopLoss >= marketPrice {
			return fmt.Errorf("long stop loss %.8f must be below market price %.8f", stopLoss, marketPrice)
		}
		// A missing take profit (0) is allowed — the prompt only recommends one.
		// A provided take profit must sit above the market.
		if takeProfit != 0 && takeProfit <= marketPrice {
			return fmt.Errorf("long take profit %.8f must be above market price %.8f", takeProfit, marketPrice)
		}
	case "open_short":
		if stopLoss <= marketPrice {
			return fmt.Errorf("short stop loss %.8f must be above market price %.8f", stopLoss, marketPrice)
		}
		// A missing take profit (0) is allowed; a provided one must be positive
		// and below the market.
		if takeProfit != 0 && (takeProfit < 0 || takeProfit >= marketPrice) {
			return fmt.Errorf("short take profit %.8f must be positive and below market price %.8f", takeProfit, marketPrice)
		}
	default:
		return fmt.Errorf("unsupported open action %q", action)
	}
	return nil
}

// maxInitialStopAtrMultiple bounds how far the initial stop-loss may sit from
// price, measured in ATR of the configured breakeven/reference timeframe.
// Stops beyond this are rejected as "out-of-range protection" (naked exposure).
const maxInitialStopAtrMultiple = 10.0

// validateInitialStopRange rejects absurdly wide stops that would leave the
// position effectively unprotected. ATR data unavailability never blocks a
// trade; the check is skipped with a warning in that case.
func (at *AutoTrader) validateInitialStopRange(symbol, action string, marketPrice, stopLoss float64) error {
	side := "long"
	if strings.Contains(strings.ToLower(action), "short") {
		side = "short"
	}
	rc, selected := at.breakevenRiskConfig()
	tf := rc.ResolveBreakevenAtrTimeframe(selected)
	atr, err := market.GetATR14(symbol, tf, at.exchange)
	if err != nil || atr <= 0 {
		logger.Warnf("  ⚠ [%s] Skipping initial stop ATR range check for %s (ATR %s unavailable): %v", at.name, symbol, tf, err)
		return nil
	}
	dist := math.Abs(marketPrice - stopLoss)
	if dist > atr*maxInitialStopAtrMultiple {
		return fmt.Errorf("%s %s stop loss distance %.8f exceeds %.1f×ATR(%s)=%.8f; stop is out of reasonable ATR range", symbol, side, dist, maxInitialStopAtrMultiple, tf, atr*maxInitialStopAtrMultiple)
	}
	return nil
}

// effectiveMinRiskReward returns the configured minimum reward/risk floor for
// opens. Falls back to the default strategy config when no strategy engine is
// loaded, mirroring how the kernel builds prompts in that case.
func (at *AutoTrader) effectiveMinRiskReward() float64 {
	if at.strategyEngine != nil {
		return at.strategyEngine.GetRiskControlConfig().MinRiskRewardRatio
	}
	return store.GetDefaultStrategyConfig("en").RiskControl.MinRiskRewardRatio
}

// validateRiskReward rejects an open whose reward/risk measured from the live
// market price falls below minRR. The market price stands in for the fill
// price, which does not exist yet. A missing take profit (0) or a
// non-positive floor disables the check.
func validateRiskReward(action string, marketPrice, stopLoss, takeProfit, minRR float64) error {
	if minRR <= 0 || takeProfit <= 0 || marketPrice <= 0 {
		return nil
	}
	var risk, reward float64
	switch action {
	case "open_long":
		risk = marketPrice - stopLoss
		reward = takeProfit - marketPrice
	case "open_short":
		risk = stopLoss - marketPrice
		reward = marketPrice - takeProfit
	default:
		return nil
	}
	if risk <= 0 || reward <= 0 {
		return fmt.Errorf("stop loss %.8f / take profit %.8f are not on opposite sides of market price %.8f", stopLoss, takeProfit, marketPrice)
	}
	if ratio := reward / risk; ratio < minRR {
		return fmt.Errorf("risk/reward too low for %s: %.2f:1 below %.2f:1 floor [market %.8f stop %.8f target %.8f]", action, ratio, minRR, marketPrice, stopLoss, takeProfit)
	}
	return nil
}

// closeUnprotectedPosition closes a position that was opened without valid
// exchange-side protection, so an unprotected exposure never lingers.
func (at *AutoTrader) closeUnprotectedPosition(symbol, side string, quantity float64, protectionErr error) error {
	logger.Infof("  🚨 %v; emergency-closing %s %s", protectionErr, symbol, side)
	if closeErr := at.emergencyClosePositionAndVerify(symbol, side, quantity); closeErr != nil {
		return fmt.Errorf("%w; emergency close failed: %v", protectionErr, closeErr)
	}
	return fmt.Errorf("%w; opened position was emergency-closed", protectionErr)
}

// emergencyClosePositionAndVerify closes a position and confirms the exchange
// reports it flat, retrying a few times and cleaning up leftover protection
// orders. It never assumes the close succeeded just because the API returned OK.
func (at *AutoTrader) emergencyClosePositionAndVerify(symbol, side string, quantity float64) error {
	var lastErr error
	for attempt := 1; attempt <= 3; attempt++ {
		var err error
		if side == "long" {
			_, err = at.trader.CloseLong(symbol, quantity)
		} else if side == "short" {
			_, err = at.trader.CloseShort(symbol, quantity)
		} else {
			return fmt.Errorf("unknown position direction: %s", side)
		}
		if err != nil {
			lastErr = err
			continue
		}

		positions, err := getFreshPositions(at.trader)
		if err != nil {
			lastErr = fmt.Errorf("verify flat position: %w", err)
			continue
		}

		residual := false
		for _, pos := range positions {
			if market.Normalize(fmt.Sprint(pos["symbol"])) == market.Normalize(symbol) &&
				strings.EqualFold(fmt.Sprint(pos["side"]), side) {
				residual = true
				break
			}
		}
		if residual {
			lastErr = fmt.Errorf("residual %s position remains after close attempt %d", side, attempt)
			continue
		}

		if err := at.trader.CancelAllOrders(symbol); err != nil {
			return fmt.Errorf("position is flat but protection-order cleanup failed: %w", err)
		}
		openOrders, err := at.trader.GetOpenOrders(symbol)
		if err != nil {
			return fmt.Errorf("position is flat but protection-order verification failed: %w", err)
		}
		if len(openOrders) != 0 {
			return fmt.Errorf("position is flat but %d open orders remain for %s", len(openOrders), symbol)
		}
		return nil
	}
	return lastErr
}

// getFreshPositions invalidates any exchange-side position cache before reading
// positions, so verification never reads a stale snapshot.
func getFreshPositions(tr Trader) ([]map[string]interface{}, error) {
	if invalidator, ok := tr.(positionCacheInvalidator); ok {
		invalidator.InvalidatePositionCache()
	}
	return tr.GetPositions()
}

// ============================================================================
// Automatic breakeven guard (REST polling of GetMarketPrice / latest price)
// ============================================================================

const (
	// Hard-coded buffer so the breakeven stop sits slightly on the profitable
	// side of entry (covers fees); intentionally not user-configurable.
	breakevenBufferPct = 0.0015
	// Minimum raw gap between trigger price and breakeven stop as a fraction
	// of entry. The trigger itself stays in Go (polling), but the breakeven
	// stop is exchange-rounded to a tick and must survive tick rounding plus
	// the bid/ask spread at trigger time. If the planned distance cannot clear
	// this pad the guard is not armed; the original hard stop remains in place
	// (fail-safe). Stand-in for an explicit tickSize feed, which the trader
	// layer does not expose.
	breakevenMinGapPct   = 0.0005
	breakevenPollPeriod  = 4 * time.Second
	breakevenMaxAttempts = 3

	// Deterministic exchange rejections (e.g. Binance -1111) first trigger a
	// rule-cache refresh + re-align + one immediate retry. If still rejected,
	// the guard backs off exponentially instead of either spinning every 4s
	// or staying dead until a container restart: 5m, 10m, 20m, 30m, 30m...
	guardRejectBackoffBase = 5 * time.Minute
	guardRejectBackoffMax  = 30 * time.Minute

	// ATR trailing stop (chandelier exit) tuning.
	atrTrailingCacheTTL = 15 * time.Minute
	atrTrailingStepPct  = 0.002
	atrTrailingStepAtr  = 0.15
)

// guardRejectBackoff returns the wait before the next push attempt after the
// count-th consecutive deterministic rejection.
func guardRejectBackoff(count int) time.Duration {
	if count <= 1 {
		return guardRejectBackoffBase
	}
	d := guardRejectBackoffBase
	for i := 1; i < count; i++ {
		d *= 2
		if d >= guardRejectBackoffMax {
			return guardRejectBackoffMax
		}
	}
	return d
}

type breakevenGuard struct {
	Symbol         string
	Side           string // "long" / "short"
	PositionSide   string // "LONG" / "SHORT"
	EntryPrice     float64
	TriggerPrice   float64
	BreakevenPrice float64
	Quantity       float64
	InFlight       bool
	Done           bool

	// Deterministic exchange rule rejections (for example Binance -1111) put
	// the push path on exponential backoff until RetryAfter. Done is never
	// flipped by this state: a failed breakeven stays pending and a failed
	// trailing push keeps tracking peak/ATR, so recovery needs no restart.
	RetryAfter   time.Time
	RejectCount  int
	RejectReason string

	// ATR trailing stop state (active only after Done).
	PeakPrice        float64
	CachedATR        float64
	ATRCachedAt      time.Time
	TrailingInFlight bool
}

// computeChandelierCandidate returns the chandelier trailing-stop candidate:
// long = peak - mult*ATR, short = peak + mult*ATR.
func computeChandelierCandidate(side string, peakPrice, atr, mult float64) (float64, error) {
	if peakPrice <= 0 {
		return 0, fmt.Errorf("peak price must be positive")
	}
	if atr <= 0 {
		return 0, fmt.Errorf("ATR must be positive")
	}
	if mult <= 0 {
		return 0, fmt.Errorf("ATR multiplier must be positive")
	}
	switch {
	case strings.EqualFold(side, "short"):
		return peakPrice + mult*atr, nil
	case strings.EqualFold(side, "long"):
		candidate := peakPrice - mult*atr
		if candidate <= 0 {
			return 0, fmt.Errorf("chandelier candidate %.8f must be positive", candidate)
		}
		return candidate, nil
	default:
		return 0, fmt.Errorf("unsupported side %q", side)
	}
}

// passesTrailingStep reports whether candidateSL is a valid one-way ratchet
// tightening of the exchange's currentSL, stays on the correct side of the
// current price, and clears the anti-jitter step threshold.
func passesTrailingStep(side string, candidateSL, currentSL, currentPrice, atr float64) bool {
	if candidateSL <= 0 || currentSL <= 0 || currentPrice <= 0 || atr <= 0 {
		return false
	}
	switch {
	case strings.EqualFold(side, "long"):
		if candidateSL <= currentSL || candidateSL >= currentPrice {
			return false
		}
	case strings.EqualFold(side, "short"):
		if candidateSL >= currentSL || candidateSL <= currentPrice {
			return false
		}
	default:
		return false
	}
	minStep := math.Max(atrTrailingStepPct*currentPrice, atrTrailingStepAtr*atr)
	return math.Abs(candidateSL-currentSL) >= minStep
}

func breakevenGuardKey(symbol, side string) string {
	return market.Normalize(symbol) + "_" + strings.ToLower(side)
}

// computeBreakevenLevels derives the trigger price and the breakeven stop
// price from entry and the trigger distance, enforcing the anti-inversion
// rule with a minimum separation pad: the trigger must sit at least
// breakevenMinGapPct*entry beyond the breakeven stop on the favorable side,
// so exchange tick rounding / spread cannot collapse the two onto one tick.
func computeBreakevenLevels(side string, entryPrice, triggerDist float64) (triggerPrice, breakevenPrice float64, err error) {
	if entryPrice <= 0 {
		return 0, 0, fmt.Errorf("entry price must be positive")
	}
	if triggerDist <= 0 {
		return 0, 0, fmt.Errorf("trigger distance must be positive")
	}
	minGap := entryPrice * breakevenMinGapPct
	if strings.EqualFold(side, "short") {
		triggerPrice = entryPrice - triggerDist
		breakevenPrice = entryPrice * (1 - breakevenBufferPct)
		if triggerPrice <= 0 {
			return 0, 0, fmt.Errorf("trigger price %.8f must be positive", triggerPrice)
		}
		if gap := breakevenPrice - triggerPrice; gap < minGap {
			return 0, 0, fmt.Errorf("trigger %.8f is too close to breakeven %.8f (gap %.8f < minimum %.8f: R/ATR distance %.8f vs %.2f%% buffer + %.2f%% safety pad)",
				triggerPrice, breakevenPrice, gap, minGap, triggerDist, breakevenBufferPct*100, breakevenMinGapPct*100)
		}
		return triggerPrice, breakevenPrice, nil
	}
	triggerPrice = entryPrice + triggerDist
	breakevenPrice = entryPrice * (1 + breakevenBufferPct)
	if gap := triggerPrice - breakevenPrice; gap < minGap {
		return 0, 0, fmt.Errorf("trigger %.8f is too close to breakeven %.8f (gap %.8f < minimum %.8f: R/ATR distance %.8f vs %.2f%% buffer + %.2f%% safety pad)",
			triggerPrice, breakevenPrice, gap, minGap, triggerDist, breakevenBufferPct*100, breakevenMinGapPct*100)
	}
	return triggerPrice, breakevenPrice, nil
}

func (at *AutoTrader) breakevenRiskConfig() (store.RiskControlConfig, []string) {
	var selected []string
	if at.config.StrategyConfig != nil {
		selected = at.config.StrategyConfig.Indicators.Klines.SelectedTimeframes
	}
	if at.strategyEngine != nil {
		return at.strategyEngine.GetRiskControlConfig(), selected
	}
	if at.config.StrategyConfig != nil {
		return at.config.StrategyConfig.RiskControl, selected
	}
	def := store.GetDefaultStrategyConfig("en")
	return def.RiskControl, def.Indicators.Klines.SelectedTimeframes
}

// startBreakevenMonitor launches the REST polling loop. It only polls markets
// for active pending guards, and does zero requests while the guard table is empty.
func (at *AutoTrader) startBreakevenMonitor(stopCh <-chan struct{}) {
	at.monitorWg.Add(1)
	go func() {
		defer at.monitorWg.Done()
		logger.Infof("📈 [%s] Started automatic breakeven guard (poll every %v)", at.name, breakevenPollPeriod)
		at.armBreakevenGuardsOnStartup()
		ticker := time.NewTicker(breakevenPollPeriod)
		defer ticker.Stop()
		for {
			select {
			case <-ticker.C:
				at.checkBreakevenGuards()
			case <-stopCh:
				logger.Infof("⏹ [%s] Stopped automatic breakeven guard", at.name)
				return
			}
		}
	}()
}

// armBreakevenGuardsOnStartup rebuilds guards for positions that survived a
// restart. If the exchange stop is already at/beyond breakeven, the guard is
// recorded as done using the exchange-side order as the source of truth.
func (at *AutoTrader) armBreakevenGuardsOnStartup() {
	rc, _ := at.breakevenRiskConfig()
	if !rc.EnableAutoBreakeven {
		return
	}
	positions, err := getFreshPositions(at.trader)
	if err != nil {
		logger.Warnf("  ⚠ [%s] Breakeven startup: failed to read positions: %v", at.name, err)
		return
	}
	ordersBySymbol := make(map[string][]OpenOrder)
	for _, pos := range positions {
		sym := fmt.Sprint(pos["symbol"])
		side, _ := pos["side"].(string)
		side = strings.ToLower(side)
		if side != "long" && side != "short" {
			continue
		}
		key := breakevenGuardKey(sym, side)
		at.breakevenGuardsMutex.RLock()
		_, exists := at.breakevenGuards[key]
		at.breakevenGuardsMutex.RUnlock()
		if exists {
			continue
		}
		orders, ok := ordersBySymbol[market.Normalize(sym)]
		if !ok {
			var oerr error
			orders, oerr = at.trader.GetOpenOrders(sym)
			if oerr != nil {
				logger.Warnf("  ⚠ [%s] Breakeven startup: failed to read open orders for %s: %v", at.name, sym, oerr)
				continue
			}
			ordersBySymbol[market.Normalize(sym)] = orders
		}
		sl, _ := findProtectionPrices(orders, side)
		if sl <= 0 {
			continue
		}
		entryPrice, _ := pos["entryPrice"].(float64)
		qty, _ := pos["positionAmt"].(float64)
		if qty < 0 {
			qty = -qty
		}
		if entryPrice <= 0 || qty <= 0 {
			continue
		}
		breakevenPrice := entryPrice * (1 + breakevenBufferPct)
		if side == "short" {
			breakevenPrice = entryPrice * (1 - breakevenBufferPct)
		}
		alreadySafe := (side == "long" && sl >= breakevenPrice) || (side == "short" && sl <= breakevenPrice)
		if alreadySafe {
			currentPrice, _ := pos["markPrice"].(float64)
			if currentPrice <= 0 {
				currentPrice, _ = at.trader.GetMarketPrice(sym)
			}
			if currentPrice <= 0 {
				currentPrice = entryPrice
			}
			peakPrice := math.Max(entryPrice, currentPrice)
			if side == "short" {
				peakPrice = math.Min(entryPrice, currentPrice)
			}
			at.breakevenGuardsMutex.Lock()
			if at.breakevenGuards == nil {
				at.breakevenGuards = make(map[string]*breakevenGuard)
			}
			at.breakevenGuards[key] = &breakevenGuard{
				Symbol:         sym,
				Side:           side,
				PositionSide:   strings.ToUpper(side),
				EntryPrice:     entryPrice,
				BreakevenPrice: breakevenPrice,
				Quantity:       qty,
				Done:           true,
				PeakPrice:      peakPrice,
			}
			at.breakevenGuardsMutex.Unlock()
			logger.Infof("  💡 [%s] Breakeven startup: %s %s stop %.4f already at/beyond breakeven %.4f, skipping", at.name, sym, side, sl, breakevenPrice)
			continue
		}
		// Use the current exchange stop as the initial risk anchor after restart.
		at.registerBreakevenGuard(sym, side, entryPrice, sl, qty)
	}
}

// registerBreakevenGuard computes the dead-number trigger and arms a guard for
// a freshly opened (or recovered) position. Failures are logged and skipped.
func (at *AutoTrader) registerBreakevenGuard(symbol, side string, entryPrice, initialStopLoss, quantity float64) {
	rc, selected := at.breakevenRiskConfig()
	if !rc.EnableAutoBreakeven {
		return
	}
	if rc.BreakevenR <= 0 && rc.BreakevenAtrMult <= 0 {
		logger.Infof("  ℹ [%s] Breakeven guard disabled for %s %s (both R and ATR multipliers are 0)", at.name, symbol, side)
		return
	}
	if entryPrice <= 0 || initialStopLoss <= 0 {
		logger.Warnf("  ⚠ [%s] Breakeven guard skipped for %s %s: invalid entry %.8f or initial stop %.8f", at.name, symbol, side, entryPrice, initialStopLoss)
		return
	}
	risk := math.Abs(entryPrice - initialStopLoss)
	if risk <= 0 {
		return
	}
	triggerDist := 0.0
	haveDist := false
	if rc.BreakevenR > 0 {
		triggerDist = rc.BreakevenR * risk
		haveDist = true
	}
	if rc.BreakevenAtrMult > 0 {
		tf := rc.ResolveBreakevenAtrTimeframe(selected)
		atr, err := market.GetATR14(symbol, tf, at.exchange)
		if err != nil {
			logger.Warnf("  ⚠ [%s] Breakeven guard ATR fetch failed for %s %s (%s): %v", at.name, symbol, tf, at.exchange, err)
			if !haveDist {
				return
			}
		} else if atr > 0 {
			atrDist := rc.BreakevenAtrMult * atr
			if !haveDist || atrDist < triggerDist {
				triggerDist = atrDist
			}
			haveDist = true
		}
	}
	if !haveDist || triggerDist <= 0 {
		return
	}
	triggerPrice, breakevenPrice, err := computeBreakevenLevels(side, entryPrice, triggerDist)
	if err != nil {
		logger.Infof("  ⚠ [%s] Breakeven guard skipped for %s %s: %v", at.name, symbol, side, err)
		return
	}
	key := breakevenGuardKey(symbol, side)
	at.breakevenGuardsMutex.Lock()
	if at.breakevenGuards == nil {
		at.breakevenGuards = make(map[string]*breakevenGuard)
	}
	at.breakevenGuards[key] = &breakevenGuard{
		Symbol:         symbol,
		Side:           side,
		PositionSide:   strings.ToUpper(side),
		EntryPrice:     entryPrice,
		TriggerPrice:   triggerPrice,
		BreakevenPrice: breakevenPrice,
		Quantity:       quantity,
	}
	at.breakevenGuardsMutex.Unlock()
	logger.Infof("  🛡️ [%s] Breakeven guard armed for %s %s: entry=%.4f R=%.4f trigger=%.4f breakeven=%.4f",
		at.name, symbol, side, entryPrice, risk, triggerPrice, breakevenPrice)
}

// checkBreakevenGuards polls GetMarketPrice for pending guards, reconciles
// closed positions, and triggers a one-shot push to breakeven.
func (at *AutoTrader) checkBreakevenGuards() {
	at.breakevenGuardsMutex.RLock()
	if len(at.breakevenGuards) == 0 {
		at.breakevenGuardsMutex.RUnlock()
		return
	}
	now := time.Now()
	pending := make([]breakevenGuard, 0, len(at.breakevenGuards))
	trailingPending := make([]breakevenGuard, 0, len(at.breakevenGuards))
	for _, g := range at.breakevenGuards {
		if g == nil {
			continue
		}
		// Backoff gates only new pushes. Done trailing guards stay in the
		// trailing set regardless of RetryAfter so peak/ATR keep updating.
		if !g.Done && !g.InFlight && !now.Before(g.RetryAfter) {
			pending = append(pending, *g)
		} else if g.Done && !g.TrailingInFlight {
			trailingPending = append(trailingPending, *g)
		}
	}
	at.breakevenGuardsMutex.RUnlock()

	positions, err := getFreshPositions(at.trader)
	if err != nil {
		logger.Warnf("  ⚠ [%s] Breakeven guard: failed to read positions, skipping tick: %v", at.name, err)
		return
	}
	activeSides := make(map[string]bool)
	activeSymbols := make(map[string]bool)
	for _, pos := range positions {
		sym := fmt.Sprint(pos["symbol"])
		side, _ := pos["side"].(string)
		amt, _ := pos["positionAmt"].(float64)
		if amt < 0 {
			amt = -amt
		}
		if amt <= 0 {
			continue
		}
		ns := market.Normalize(sym)
		activeSides[ns+"|"+strings.ToLower(side)] = true
		activeSymbols[ns] = true
	}

	// Remove guards whose position is gone (positionAmt > 0 -> 0).
	var removed []*breakevenGuard
	at.breakevenGuardsMutex.Lock()
	for key, g := range at.breakevenGuards {
		if g == nil {
			delete(at.breakevenGuards, key)
			continue
		}
		if !activeSides[market.Normalize(g.Symbol)+"|"+strings.ToLower(g.Side)] {
			removed = append(removed, g)
			delete(at.breakevenGuards, key)
		}
	}
	at.breakevenGuardsMutex.Unlock()
	for _, g := range removed {
		logger.Infof("  🧹 [%s] Breakeven guard removed for closed position %s %s", at.name, g.Symbol, g.Side)
		at.cleanupResidualOrdersOnClose(g, activeSymbols)
	}

	for _, g := range pending {
		if !activeSides[market.Normalize(g.Symbol)+"|"+strings.ToLower(g.Side)] {
			continue
		}
		price, perr := at.trader.GetMarketPrice(g.Symbol)
		if perr != nil || price <= 0 {
			logger.Warnf("  ⚠ [%s] Breakeven guard: failed to get market price for %s: %v", at.name, g.Symbol, perr)
			continue
		}
		hit := (g.Side == "long" && price >= g.TriggerPrice) || (g.Side == "short" && price <= g.TriggerPrice)
		if !hit {
			continue
		}
		key := breakevenGuardKey(g.Symbol, g.Side)
		at.breakevenGuardsMutex.Lock()
		cur, ok := at.breakevenGuards[key]
		if !ok || cur == nil || cur.Done || cur.InFlight {
			at.breakevenGuardsMutex.Unlock()
			continue
		}
		cur.InFlight = true
		guardCopy := *cur
		at.breakevenGuardsMutex.Unlock()
		logger.Infof("  🚀 [%s] Breakeven trigger hit for %s %s: price=%.4f trigger=%.4f → pushing stop to %.4f",
			at.name, g.Symbol, g.Side, price, g.TriggerPrice, g.BreakevenPrice)
		go at.executeBreakevenPush(key, guardCopy)
	}

	if len(trailingPending) > 0 {
		at.checkAtrTrailingGuards(trailingPending, activeSides)
	}
}

// checkAtrTrailingGuards evaluates the ATR chandelier trailing stop for guards
// whose breakeven push is already done. It updates the tracked peak price,
// refreshes the cached ATR on a 15-minute TTL (outside the lock), and spawns
// an async push when the candidate clears the ratchet and anti-jitter step.
func (at *AutoTrader) checkAtrTrailingGuards(candidates []breakevenGuard, activeSides map[string]bool) {
	rc, selected := at.breakevenRiskConfig()
	if !rc.EnableAtrTrailing || rc.AtrTrailingMult <= 0 {
		return
	}
	tf := rc.ResolveAtrTrailingTimeframe(selected)
	for _, g := range candidates {
		if !activeSides[market.Normalize(g.Symbol)+"|"+strings.ToLower(g.Side)] {
			continue
		}
		key := breakevenGuardKey(g.Symbol, g.Side)
		price, perr := at.trader.GetMarketPrice(g.Symbol)
		if perr != nil || price <= 0 {
			logger.Warnf("  ⚠ [%s] ATR trailing: failed to get market price for %s: %v", at.name, g.Symbol, perr)
			continue
		}

		at.breakevenGuardsMutex.Lock()
		cur := at.breakevenGuards[key]
		if cur == nil || !cur.Done || cur.TrailingInFlight {
			at.breakevenGuardsMutex.Unlock()
			continue
		}
		if cur.PeakPrice <= 0 {
			if cur.Side == "short" {
				cur.PeakPrice = math.Min(cur.EntryPrice, price)
			} else {
				cur.PeakPrice = math.Max(cur.EntryPrice, price)
			}
		} else if cur.Side == "short" {
			if price < cur.PeakPrice {
				cur.PeakPrice = price
			}
		} else if price > cur.PeakPrice {
			cur.PeakPrice = price
		}
		peak := cur.PeakPrice
		cachedATR := cur.CachedATR
		cachedAt := cur.ATRCachedAt
		at.breakevenGuardsMutex.Unlock()

		atr := cachedATR
		if atr <= 0 || time.Since(cachedAt) >= atrTrailingCacheTTL {
			fetched, ferr := market.GetATR14(g.Symbol, tf, at.exchange)
			if ferr != nil || fetched <= 0 {
				logger.Warnf("  ⚠ [%s] ATR trailing: failed to fetch ATR14 for %s (%s): %v", at.name, g.Symbol, tf, ferr)
				continue
			}
			atr = fetched
			at.breakevenGuardsMutex.Lock()
			if live := at.breakevenGuards[key]; live != nil {
				live.CachedATR = fetched
				live.ATRCachedAt = time.Now()
			}
			at.breakevenGuardsMutex.Unlock()
		}

		candidate, cerr := computeChandelierCandidate(g.Side, peak, atr, rc.AtrTrailingMult)
		if cerr != nil {
			logger.Warnf("  ⚠ [%s] ATR trailing: candidate rejected for %s %s: %v", at.name, g.Symbol, g.Side, cerr)
			continue
		}
		candidate = normalizeGuardStopPrice(at.trader, g.Symbol, g.PositionSide, candidate)
		orders, oerr := at.trader.GetOpenOrders(g.Symbol)
		if oerr != nil {
			logger.Warnf("  ⚠ [%s] ATR trailing: failed to read open orders for %s: %v", at.name, g.Symbol, oerr)
			continue
		}
		currentSL, _ := findProtectionPrices(orders, g.Side)
		if currentSL > 0 && !passesTrailingStep(g.Side, candidate, currentSL, price, atr) {
			continue
		}

		at.breakevenGuardsMutex.Lock()
		cur = at.breakevenGuards[key]
		if cur == nil || !cur.Done || cur.TrailingInFlight {
			at.breakevenGuardsMutex.Unlock()
			continue
		}
		if time.Now().Before(cur.RetryAfter) {
			// Peak/ATR above are already updated; only the push is gated.
			at.breakevenGuardsMutex.Unlock()
			continue
		}
		cur.TrailingInFlight = true
		guardCopy := *cur
		at.breakevenGuardsMutex.Unlock()
		logger.Infof("  🪝 [%s] ATR trailing candidate for %s %s: peak=%.4f atr=%.4f (%.2fx) stop %.4f → %.4f",
			at.name, g.Symbol, g.Side, peak, atr, rc.AtrTrailingMult, currentSL, candidate)
		go at.executeTrailingPush(key, guardCopy, candidate, price, atr)
	}
}

// markGuardBackoff records a consecutive deterministic rejection and arms
// exponential backoff. Done is intentionally left untouched. It returns the
// applied backoff duration (0 when the guard has vanished).
func (at *AutoTrader) markGuardBackoff(key string, reason error) time.Duration {
	at.breakevenGuardsMutex.Lock()
	defer at.breakevenGuardsMutex.Unlock()
	cur := at.breakevenGuards[key]
	if cur == nil {
		return 0
	}
	cur.InFlight = false
	cur.TrailingInFlight = false
	cur.RejectCount++
	backoff := guardRejectBackoff(cur.RejectCount)
	cur.RetryAfter = time.Now().Add(backoff)
	if reason != nil {
		cur.RejectReason = reason.Error()
	}
	return backoff
}

// clearGuardBackoff wipes rejection state after a successful push.
func (at *AutoTrader) clearGuardBackoff(key string) {
	at.breakevenGuardsMutex.Lock()
	if cur := at.breakevenGuards[key]; cur != nil {
		cur.RejectCount = 0
		cur.RetryAfter = time.Time{}
		cur.RejectReason = ""
	}
	at.breakevenGuardsMutex.Unlock()
}

// selfHealStopRules performs the one allowed self-heal round after a
// deterministic rejection: drop cached exchange rules, re-fetch via the next
// normalizer call, and re-align the guard's target prices. It reports whether
// this was the first rejection (caller retries once) or the self-heal was
// already spent (caller arms backoff).
func (at *AutoTrader) selfHealStopRules(g *breakevenGuard, candidateSL *float64, used *bool) bool {
	if *used {
		return false
	}
	*used = true
	invalidateGuardStopRules(at.trader, g.Symbol)
	g.BreakevenPrice = normalizeGuardStopPrice(at.trader, g.Symbol, g.PositionSide, g.BreakevenPrice)
	if candidateSL != nil {
		*candidateSL = normalizeGuardStopPrice(at.trader, g.Symbol, g.PositionSide, *candidateSL)
	}
	logger.Warnf("  🩹 [%s] Deterministic stop rejection for %s %s; force-refreshed price rules and re-aligned target (breakeven %.4f), retrying once",
		at.name, g.Symbol, g.Side, g.BreakevenPrice)
	return true
}

// executeTrailingPush runs asynchronously. It re-reads exchange state, enforces
// the one-way ratchet and anti-jitter step against fresh data, skips when a
// native trailing stop is active, and always clears TrailingInFlight so the
// guard keeps tracking on the next tick.
func (at *AutoTrader) executeTrailingPush(key string, g breakevenGuard, candidateSL, currentPrice, atr float64) {
	defer func() {
		at.breakevenGuardsMutex.Lock()
		if cur := at.breakevenGuards[key]; cur != nil {
			cur.TrailingInFlight = false
		}
		at.breakevenGuardsMutex.Unlock()
	}()

	// Align before any cancel so an invalid generated tick cannot open a
	// cancel-old/place-failed/restore loop.
	g.BreakevenPrice = normalizeGuardStopPrice(at.trader, g.Symbol, g.PositionSide, g.BreakevenPrice)
	candidateSL = normalizeGuardStopPrice(at.trader, g.Symbol, g.PositionSide, candidateSL)

	var lastErr error
	selfHealed := false
	for attempt := 1; attempt <= breakevenMaxAttempts; attempt++ {
		orders, err := at.trader.GetOpenOrders(g.Symbol)
		if err != nil {
			lastErr = fmt.Errorf("read open orders: %w", err)
			waitTrailingRetry(attempt)
			continue
		}
		// Never cancel the live stop before the exchange price grid is confirmed.
		if perr := ensureGuardStopRules(at.trader, g.Symbol); perr != nil {
			lastErr = fmt.Errorf("prepare stop price rules: %w", perr)
			waitTrailingRetry(attempt)
			continue
		}
		currentSL, _ := findProtectionPrices(orders, g.Side)
		if currentSL <= 0 {
			// The exchange stop went missing (e.g. a previous restore failed or
			// the order was cancelled manually). Re-anchor at the better of the
			// chandelier candidate and the breakeven floor so the position is
			// never left naked and never regresses below breakeven.
			target := candidateSL
			if g.Side == "long" && g.BreakevenPrice > target && g.BreakevenPrice < currentPrice {
				target = g.BreakevenPrice
			}
			if g.Side == "short" && g.BreakevenPrice > 0 && g.BreakevenPrice < target && g.BreakevenPrice > currentPrice {
				target = g.BreakevenPrice
			}
			if !isValidSLForSide(g.Side, target, currentPrice) {
				logger.Warnf("  ⚠ [%s] ATR trailing: %s %s has no exchange stop and re-anchor target %.4f is invalid for price %.4f, skipping",
					at.name, g.Symbol, g.Side, target, currentPrice)
				return
			}
			if serr := at.trader.SetStopLossClosePosition(g.Symbol, g.PositionSide, target); serr != nil {
				lastErr = fmt.Errorf("re-anchor missing stop: %w", serr)
				if isDeterministicStopRejection(serr) {
					if at.selfHealStopRules(&g, &candidateSL, &selfHealed) {
						attempt = 0 // fresh retry budget after the rule refresh
						continue
					}
					backoff := at.markGuardBackoff(key, lastErr)
					logger.Errorf("  🚨 ALERT [%s] ATR trailing re-anchor still rejected after rule refresh for %s %s: %v; backing off %s",
						at.name, g.Symbol, g.Side, lastErr, backoff)
					return
				}
				waitTrailingRetry(attempt)
				continue
			}
			at.clearGuardBackoff(key)
			logger.Infof("  🛠️ [%s] ATR trailing re-anchored missing stop for %s %s @ %.4f (breakeven floor %.4f, candidate %.4f)",
				at.name, g.Symbol, g.Side, target, g.BreakevenPrice, candidateSL)
			return
		}
		if !passesTrailingStep(g.Side, candidateSL, currentSL, currentPrice, atr) {
			logger.Infof("  ⏭️ [%s] ATR trailing skipped for %s %s: exchange stop %.4f is already at/better than candidate %.4f (or step too small)",
				at.name, g.Symbol, g.Side, currentSL, candidateSL)
			return
		}
		if at.trader.SupportsTrailingStop() {
			ts, terr := at.trader.GetTrailingStop(g.Symbol, g.PositionSide)
			if terr != nil {
				lastErr = fmt.Errorf("read trailing stop: %w", terr)
				waitTrailingRetry(attempt)
				continue
			}
			if ts != nil {
				logger.Infof("  ⏭️ [%s] ATR trailing skipped for %s %s: native trailing stop is active", at.name, g.Symbol, g.Side)
				return
			}
		}
		if cerr := func() error {
			if hasOpp, oerr := at.hasOppositeOpenPosition(g.Symbol, g.Side); oerr != nil {
				return fmt.Errorf("check opposite position before cancel: %w", oerr)
			} else if hasOpp {
				return fmt.Errorf("refusing symbol-wide CancelStopLossOrders: opposite position exists on %s (hedge lock detected)", g.Symbol)
			}
			return at.trader.CancelStopLossOrders(g.Symbol)
		}(); cerr != nil {
			lastErr = fmt.Errorf("cancel old stop: %w", cerr)
			waitTrailingRetry(attempt)
			continue
		}
		if serr := at.trader.SetStopLossClosePosition(g.Symbol, g.PositionSide, candidateSL); serr != nil {
			lastErr = fmt.Errorf("place trailing stop: %w", serr)
			if rerr := at.trader.SetStopLossClosePosition(g.Symbol, g.PositionSide, currentSL); rerr != nil {
				logger.Errorf("  🚨 [%s] Failed to restore previous stop %.4f for %s: %v", at.name, currentSL, g.Symbol, rerr)
			} else {
				logger.Warnf("  ↩️ [%s] Restored previous stop %.4f for %s after trailing push failed", at.name, currentSL, g.Symbol)
			}
			if isDeterministicStopRejection(serr) {
				if at.selfHealStopRules(&g, &candidateSL, &selfHealed) {
					attempt = 0 // fresh retry budget after the rule refresh
					continue
				}
				backoff := at.markGuardBackoff(key, lastErr)
				logger.Errorf("  🚨 ALERT [%s] ATR trailing push still rejected after rule refresh for %s %s: %v; backing off %s, restored stop %.4f remains exchange-side",
					at.name, g.Symbol, g.Side, lastErr, backoff, currentSL)
				return
			}
			waitTrailingRetry(attempt)
			continue
		}
		at.clearGuardBackoff(key)
		logger.Infof("  🪝 [%s] ATR trailing stop tightened for %s %s: %.4f → %.4f (peak=%.4f atr=%.4f)",
			at.name, g.Symbol, g.Side, currentSL, candidateSL, g.PeakPrice, atr)
		at.notifyProtectionEventOnTelegram(
			"🪝 [ATR移动止损上移]",
			g.Symbol,
			g.Side,
			fmt.Sprintf("止损 %s → %s (峰值 %s)", formatTelegramPrice(currentSL), formatTelegramPrice(candidateSL), formatTelegramPrice(g.PeakPrice)),
			false,
			"",
		)
		return
	}
	if isDeterministicStopRejection(lastErr) {
		backoff := at.markGuardBackoff(key, lastErr)
		logger.Errorf("  🚨 ALERT [%s] ATR trailing push backed off for %s %s after persistent deterministic rejection (target %.4f): %v; next attempt in %s",
			at.name, g.Symbol, g.Side, candidateSL, lastErr, backoff)
		at.notifyProtectionEventOnTelegram("🚨 [ATR移动止损被拒]", g.Symbol, g.Side, lastErr.Error(), true, "trail_err|"+g.Symbol)
		return
	}
	logger.Errorf("  🚨 ALERT [%s] ATR trailing push FAILED for %s %s after %d attempts (target %.4f): %v; guard remains armed and will retry",
		at.name, g.Symbol, g.Side, breakevenMaxAttempts, candidateSL, lastErr)
	at.notifyProtectionEventOnTelegram("🚨 [ATR移动止损失败]", g.Symbol, g.Side, lastErr.Error(), true, "trail_err|"+g.Symbol)
}

func waitTrailingRetry(attempt int) {
	if attempt < breakevenMaxAttempts {
		time.Sleep(time.Duration(attempt) * 400 * time.Millisecond)
	}
}

// cleanupResidualOrdersOnClose cancels leftover conditional orders after a
// position is fully flat. If the opposite side is still open we skip the
// symbol-wide cancel to avoid stripping the other leg's protection.
func (at *AutoTrader) cleanupResidualOrdersOnClose(g *breakevenGuard, activeSymbols map[string]bool) {
	if activeSymbols[market.Normalize(g.Symbol)] {
		logger.Infof("  ⚠ [%s] Skipping residual-order cleanup for %s: opposite/same symbol still has an open position", at.name, g.Symbol)
		return
	}
	if err := at.trader.CancelStopOrders(g.Symbol); err != nil {
		logger.Warnf("  ⚠ [%s] Failed to clean residual stop orders for %s: %v", at.name, g.Symbol, err)
	}
	if at.trader.SupportsTrailingStop() {
		// Sweep every side alias: hedge mode stores LONG/SHORT, while one-way
		// (net/BOTH) mode orders normalize to BOTH or NET (e.g. Bitget) and a
		// LONG/SHORT-only query filters them out and leaks the order. BOTH is a
		// wildcard in the exchange GetTrailingStop adapters; each call cancels
		// the first match, so in hedge mode the remaining explicit-side calls
		// clean the other leg.
		for _, posSide := range []string{"BOTH", "LONG", "SHORT"} {
			if err := at.trader.CancelTrailingStop(g.Symbol, posSide); err != nil {
				logger.Warnf("  ⚠ [%s] Failed to clean residual %s trailing order for %s: %v", at.name, posSide, g.Symbol, err)
			}
		}
	}
}

// executeBreakevenPush runs asynchronously. It verifies the exchange-side stop
// first (never loosens an already-better stop), pushes breakeven with bounded
// retries, and leaves the guard retryable when every attempt fails.
func (at *AutoTrader) executeBreakevenPush(key string, g breakevenGuard) {
	markDone := func() {
		at.breakevenGuardsMutex.Lock()
		if cur := at.breakevenGuards[key]; cur != nil {
			cur.Done = true
			cur.InFlight = false
			cur.RejectCount = 0
			cur.RetryAfter = time.Time{}
			cur.RejectReason = ""
		}
		at.breakevenGuardsMutex.Unlock()
	}
	markRetry := func() {
		at.breakevenGuardsMutex.Lock()
		if cur := at.breakevenGuards[key]; cur != nil {
			cur.InFlight = false
		}
		at.breakevenGuardsMutex.Unlock()
	}

	// Align the breakeven target to the exchange tick before reading/cancelling
	// the live stop. Long rounds up and short rounds down, so alignment only
	// tightens risk.
	g.BreakevenPrice = normalizeGuardStopPrice(at.trader, g.Symbol, g.PositionSide, g.BreakevenPrice)

	isBetterOrEqual := func(currentSL float64) bool {
		if currentSL <= 0 {
			return false
		}
		if g.Side == "long" {
			return currentSL >= g.BreakevenPrice
		}
		return currentSL <= g.BreakevenPrice
	}

	var lastErr error
	selfHealed := false
	for attempt := 1; attempt <= breakevenMaxAttempts; attempt++ {
		orders, err := at.trader.GetOpenOrders(g.Symbol)
		if err != nil {
			lastErr = fmt.Errorf("read open orders: %w", err)
		} else if perr := ensureGuardStopRules(at.trader, g.Symbol); perr != nil {
			// Keep the old stop untouched when the price grid cannot be confirmed.
			lastErr = fmt.Errorf("prepare stop price rules: %w", perr)
		} else {
			currentSL, _ := findProtectionPrices(orders, g.Side)
			if isBetterOrEqual(currentSL) {
				logger.Infof("  ⏭️ [%s] Breakeven guard: %s %s exchange stop %.4f is already at/better than breakeven %.4f, skipping",
					at.name, g.Symbol, g.Side, currentSL, g.BreakevenPrice)
				markDone()
				return
			}
			// No verified amend API / dual-closePosition support: fall back to
			// cancel-old then place-new, restoring the old level on failure.
			if currentSL > 0 {
				if hasOpp, oerr := at.hasOppositeOpenPosition(g.Symbol, g.Side); oerr != nil {
					lastErr = fmt.Errorf("check opposite position before cancel: %w", oerr)
				} else if hasOpp {
					lastErr = fmt.Errorf("refusing symbol-wide CancelStopLossOrders: opposite position exists on %s (hedge lock detected)", g.Symbol)
				} else if cerr := at.trader.CancelStopLossOrders(g.Symbol); cerr != nil {
					lastErr = fmt.Errorf("cancel old stop: %w", cerr)
				} else if serr := at.trader.SetStopLossClosePosition(g.Symbol, g.PositionSide, g.BreakevenPrice); serr != nil {
					lastErr = fmt.Errorf("place breakeven stop: %w", serr)
					if rerr := at.trader.SetStopLossClosePosition(g.Symbol, g.PositionSide, currentSL); rerr != nil {
						logger.Errorf("  🚨 [%s] Failed to restore previous stop %.4f for %s: %v", at.name, currentSL, g.Symbol, rerr)
					} else {
						logger.Warnf("  ↩️ [%s] Restored previous stop %.4f for %s after breakeven push failed", at.name, currentSL, g.Symbol)
					}
					if isDeterministicStopRejection(serr) {
						if at.selfHealStopRules(&g, nil, &selfHealed) {
							attempt = 0 // fresh retry budget after the rule refresh
							continue
						}
						backoff := at.markGuardBackoff(key, lastErr)
						logger.Errorf("  🚨 ALERT [%s] Breakeven push still rejected after rule refresh for %s %s: %v; backing off %s, restored stop %.4f remains exchange-side",
							at.name, g.Symbol, g.Side, lastErr, backoff, currentSL)
						return
					}
				} else {
					logger.Warnf("  ⚠ [%s] Breakeven stop pushed for %s %s: %.4f → %.4f (fallback cancel-old/place-new; amend API / dual-order path not verified)",
						at.name, g.Symbol, g.Side, currentSL, g.BreakevenPrice)
					markDone()
					at.notifyProtectionEventOnTelegram(
						"🛡️ [自动推保本已生效]",
						g.Symbol,
						g.Side,
						fmt.Sprintf("止损已从 %s 推至保本位 %s", formatTelegramPrice(currentSL), formatTelegramPrice(g.BreakevenPrice)),
						false,
						"",
					)
					return
				}
			} else {
				if serr := at.trader.SetStopLossClosePosition(g.Symbol, g.PositionSide, g.BreakevenPrice); serr != nil {
					lastErr = fmt.Errorf("place breakeven stop (no existing stop): %w", serr)
					if isDeterministicStopRejection(serr) {
						if at.selfHealStopRules(&g, nil, &selfHealed) {
							attempt = 0 // fresh retry budget after the rule refresh
							continue
						}
						backoff := at.markGuardBackoff(key, lastErr)
						logger.Errorf("  🚨 ALERT [%s] Breakeven push still rejected after rule refresh for %s %s with no prior stop to restore: %v; backing off %s",
							at.name, g.Symbol, g.Side, lastErr, backoff)
						at.notifyProtectionEventOnTelegram("🚨 [自动推保本被拒]", g.Symbol, g.Side, lastErr.Error(), true, "be_err|"+g.Symbol)
						return
					}
				} else {
					logger.Infof("  ✅ [%s] Breakeven stop placed for %s %s @ %.4f", at.name, g.Symbol, g.Side, g.BreakevenPrice)
					markDone()
					at.notifyProtectionEventOnTelegram(
						"🛡️ [自动推保本已生效]",
						g.Symbol,
						g.Side,
						fmt.Sprintf("已挂入保本止损 %s", formatTelegramPrice(g.BreakevenPrice)),
						false,
						"",
					)
					return
				}
			}
		}
		if attempt < breakevenMaxAttempts {
			time.Sleep(time.Duration(attempt) * 400 * time.Millisecond)
		}
	}
	if isDeterministicStopRejection(lastErr) {
		backoff := at.markGuardBackoff(key, lastErr)
		logger.Errorf("  🚨 ALERT [%s] Breakeven push backed off for %s %s after persistent deterministic rejection (trigger %.4f, target %.4f): %v; next attempt in %s",
			at.name, g.Symbol, g.Side, g.TriggerPrice, g.BreakevenPrice, lastErr, backoff)
		at.notifyProtectionEventOnTelegram("🚨 [自动推保本被拒]", g.Symbol, g.Side, lastErr.Error(), true, "be_err|"+g.Symbol)
		return
	}
	logger.Errorf("  🚨 ALERT [%s] Breakeven push FAILED for %s %s after %d attempts (trigger %.4f, target %.4f): %v; guard remains armed and will retry",
		at.name, g.Symbol, g.Side, breakevenMaxAttempts, g.TriggerPrice, g.BreakevenPrice, lastErr)
	at.notifyProtectionEventOnTelegram("🚨 [自动推保本失败]", g.Symbol, g.Side, lastErr.Error(), true, "be_err|"+g.Symbol)
	markRetry()
}

// hasOppositeOpenPosition checks fresh exchange positions for an open leg on
// the opposite side of the same symbol. Our software forbids dual-side opens,
// so this guards symbol-wide CancelStopLossOrders against manual hedge locks.
func (at *AutoTrader) hasOppositeOpenPosition(symbol, side string) (bool, error) {
	positions, err := getFreshPositions(at.trader)
	if err != nil {
		return false, err
	}
	wantNorm := market.Normalize(symbol)
	mySide := strings.ToLower(strings.TrimSpace(side))
	for _, pos := range positions {
		if market.Normalize(fmt.Sprint(pos["symbol"])) != wantNorm {
			continue
		}
		amt, _ := pos["positionAmt"].(float64)
		if amt < 0 {
			amt = -amt
		}
		if amt <= 0 {
			continue
		}
		posSide := strings.ToLower(strings.TrimSpace(fmt.Sprint(pos["side"])))
		if posSide != "" && posSide != mySide {
			return true, nil
		}
	}
	return false, nil
}

// removeBreakevenGuard removes the guard for a closed position.
func (at *AutoTrader) removeBreakevenGuard(symbol, side string) {
	key := breakevenGuardKey(symbol, side)
	at.breakevenGuardsMutex.Lock()
	delete(at.breakevenGuards, key)
	at.breakevenGuardsMutex.Unlock()
}
