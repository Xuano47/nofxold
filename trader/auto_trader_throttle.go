package trader

import (
	"fmt"
	"nofx/kernel"
	"nofx/logger"
	"nofx/market"
	"nofx/store"
	"strings"
	"time"
)

const (
	// Minimum AI-managed hold. The bypass thresholds are PRICE-move
	// percentages (leverage-independent).
	autopilotMinHoldDuration = 15 * time.Minute
	// Lookback used to locate the most recent open order, so a position's true
	// entry time can be recovered even if the context lacks it.
	autopilotOpenOrderLookback = 24 * time.Hour
	// Re-entering a just-closed symbol was a consistent loss source.
	autopilotReentryCooldown      = 15 * time.Minute
	earlyCloseStopLossBypassPct   = -3.0
	earlyCloseTakeProfitBypassPct = 8.0
)

// usesVergexSignalPolicy reports whether the strategy draws coins from the
// paid Vergex signal source. The free build never uses it, so this is
// effectively always false here; the check is kept so the throttle logic
// stays faithful to the upstream implementation and degrades gracefully.
func (at *AutoTrader) usesVergexSignalPolicy() bool {
	return at != nil &&
		at.config.StrategyConfig != nil &&
		strings.EqualFold(strings.TrimSpace(at.config.StrategyConfig.CoinSource.SourceType), "vergex_signal")
}

// positionPricePnLPct converts the margin-based UnrealizedPnLPct reported for
// a position into the underlying price-move percentage.
func positionPricePnLPct(pos *kernel.PositionInfo) float64 {
	if pos == nil {
		return 0
	}
	if pos.Leverage > 1 {
		return pos.UnrealizedPnLPct / float64(pos.Leverage)
	}
	return pos.UnrealizedPnLPct
}

func isOpenAction(action string) bool {
	switch strings.ToLower(strings.TrimSpace(action)) {
	case "open_long", "open_short":
		return true
	default:
		return false
	}
}

func isCloseAction(action string) bool {
	switch strings.ToLower(strings.TrimSpace(action)) {
	case "close_long", "close_short":
		return true
	default:
		return false
	}
}

func closeActionSide(action string) string {
	switch strings.ToLower(strings.TrimSpace(action)) {
	case "close_long":
		return "long"
	case "close_short":
		return "short"
	default:
		return ""
	}
}

func openActionSide(action string) string {
	switch strings.ToLower(strings.TrimSpace(action)) {
	case "open_long":
		return "long"
	case "open_short":
		return "short"
	default:
		return ""
	}
}

func normalizedDecisionSymbol(symbol string) string {
	return market.Normalize(strings.TrimSpace(symbol))
}

func (at *AutoTrader) tradeThrottleReason(decision kernel.Decision, ctx *kernel.Context, closedThisCycle map[string]string) string {
	if ctx == nil {
		return ""
	}

	switch {
	case isOpenAction(decision.Action):
		return at.openThrottleReason(decision, ctx, closedThisCycle)
	case isCloseAction(decision.Action):
		return at.closeThrottleReason(decision, ctx)
	default:
		return ""
	}
}

func (at *AutoTrader) reentryCooldownDuration() time.Duration {
	if at == nil || at.config.StrategyConfig == nil {
		return autopilotReentryCooldown
	}
	mins := at.config.StrategyConfig.RiskControl.GetEffectiveReentryCooldownMinutes()
	if mins <= 0 {
		return 0
	}
	return time.Duration(mins) * time.Minute
}

func (at *AutoTrader) findRecentClosedPosition(symbol string, since time.Time) *store.TraderPosition {
	if at == nil || at.store == nil {
		return nil
	}
	positions, err := at.store.Position().GetClosedPositions(at.id, 10)
	if err != nil {
		return nil
	}
	sinceMs := since.UTC().UnixMilli()
	for _, pos := range positions {
		if pos == nil || pos.ExitTime < sinceMs {
			continue
		}
		if normalizedDecisionSymbol(pos.Symbol) == symbol {
			return pos
		}
	}
	return nil
}

func (at *AutoTrader) openThrottleReason(decision kernel.Decision, ctx *kernel.Context, closedThisCycle map[string]string) string {
	symbol := normalizedDecisionSymbol(decision.Symbol)
	if symbol == "" {
		return ""
	}

	cooldownDuration := at.reentryCooldownDuration()

	// If closed in this cycle, block all re-entries if cooldown is enabled
	if cooldownDuration > 0 {
		if _, closedNow := closedThisCycle[symbol]; closedNow {
			return fmt.Sprintf("trade throttle: %s was closed this cycle; wait %s before re-entry (all directions locked)", symbol, kernel.FormatDurationHuman(cooldownDuration))
		}
	}

	if pos := findAnyContextPosition(ctx, symbol); pos != nil {
		return fmt.Sprintf("trade throttle: %s already has an open %s position; manage or close it before opening another side", symbol, pos.Side)
	}

	// If closed within cooldown window, block all re-entries (all directions locked)
	if cooldownDuration > 0 && !at.usesVergexSignalPolicy() {
		cutoff := time.Now().Add(-cooldownDuration)
		if order := at.findRecentCloseOrder(symbol, cutoff); order != nil {
			age := time.Since(time.UnixMilli(order.CreatedAt))
			remaining := cooldownDuration - age
			if remaining < 0 {
				remaining = 0
			}
			return fmt.Sprintf("trade throttle: %s was closed %s ago; wait %s before re-entry (all directions locked)", symbol, kernel.FormatDurationHuman(age), kernel.FormatDurationHuman(remaining))
		}
		if pos := at.findRecentClosedPosition(symbol, cutoff); pos != nil {
			age := time.Since(time.UnixMilli(pos.ExitTime))
			remaining := cooldownDuration - age
			if remaining < 0 {
				remaining = 0
			}
			return fmt.Sprintf("trade throttle: %s was closed %s ago; wait %s before re-entry (all directions locked)", symbol, kernel.FormatDurationHuman(age), kernel.FormatDurationHuman(remaining))
		}
	}

	return ""
}

func (at *AutoTrader) closeThrottleReason(decision kernel.Decision, ctx *kernel.Context) string {
	// Vergex positions are closed by the direction state machine. A changed or
	// vanished board signal must exit immediately, independent of hold duration.
	if at.usesVergexSignalPolicy() {
		return ""
	}

	minHoldMins := 0
	if at != nil && at.config.StrategyConfig != nil {
		minHoldMins = at.config.StrategyConfig.RiskControl.GetEffectiveMinHoldMinutes()
	}
	if minHoldMins <= 0 {
		return ""
	}
	minHoldDuration := time.Duration(minHoldMins) * time.Minute

	symbol := normalizedDecisionSymbol(decision.Symbol)
	side := closeActionSide(decision.Action)
	if symbol == "" || side == "" {
		return ""
	}

	pos := findContextPosition(ctx, symbol, side)
	pnlPct := 0.0
	entryTime := int64(0)
	if pos != nil {
		pnlPct = positionPricePnLPct(pos)
		entryTime = pos.UpdateTime
	}

	if order := at.findRecentOpenOrder(symbol, side, time.Now().Add(-autopilotOpenOrderLookback)); order != nil && order.CreatedAt > entryTime {
		entryTime = order.CreatedAt
	}
	if entryTime <= 0 {
		return ""
	}

	heldFor := time.Since(time.UnixMilli(entryTime))
	if heldFor < 0 {
		heldFor = 0
	}
	// Held long enough: the AI is free to close.
	if heldFor >= minHoldDuration {
		return ""
	}

	// Do not block true risk exits or unusually strong take-profit exits.
	if pnlPct <= earlyCloseStopLossBypassPct || pnlPct >= earlyCloseTakeProfitBypassPct {
		return ""
	}

	remaining := minHoldDuration - heldFor
	return fmt.Sprintf(
		"trade throttle: %s %s has only been held for %s with price PnL %.2f%%; min AI-managed hold is %s unless price loss <= %.1f%% or price profit >= %.1f%%; wait about %s",
		symbol,
		side,
		roundDuration(heldFor),
		pnlPct,
		roundDuration(minHoldDuration),
		earlyCloseStopLossBypassPct,
		earlyCloseTakeProfitBypassPct,
		roundDuration(remaining),
	)
}

func findContextPosition(ctx *kernel.Context, symbol string, side string) *kernel.PositionInfo {
	if ctx == nil {
		return nil
	}
	for i := range ctx.Positions {
		pos := &ctx.Positions[i]
		if normalizedDecisionSymbol(pos.Symbol) == symbol && strings.EqualFold(pos.Side, side) {
			return pos
		}
	}
	return nil
}

func findAnyContextPosition(ctx *kernel.Context, symbol string) *kernel.PositionInfo {
	if ctx == nil {
		return nil
	}
	for i := range ctx.Positions {
		pos := &ctx.Positions[i]
		if normalizedDecisionSymbol(pos.Symbol) == symbol {
			return pos
		}
	}
	return nil
}

func (at *AutoTrader) recentOrders(limit int) ([]*store.TraderOrder, error) {
	if at == nil || at.store == nil {
		return nil, nil
	}
	return at.store.Order().GetTraderOrders(at.id, limit)
}

func (at *AutoTrader) findRecentCloseOrder(symbol string, since time.Time) *store.TraderOrder {
	orders, err := at.recentOrders(100)
	if err != nil {
		logger.Warnf("⚠️ Trade throttle could not read recent close orders: %v", err)
		return nil
	}
	sinceMs := since.UTC().UnixMilli()
	for _, order := range orders {
		if order == nil || order.CreatedAt < sinceMs || isCanceledOrder(order) {
			continue
		}
		if normalizedDecisionSymbol(order.Symbol) == symbol && isCloseAction(order.OrderAction) {
			return order
		}
	}
	return nil
}

func (at *AutoTrader) findRecentOpenOrder(symbol string, side string, since time.Time) *store.TraderOrder {
	orders, err := at.recentOrders(100)
	if err != nil {
		logger.Warnf("⚠️ Trade throttle could not read recent open orders: %v", err)
		return nil
	}
	sinceMs := since.UTC().UnixMilli()
	for _, order := range orders {
		if order == nil || order.CreatedAt < sinceMs || isCanceledOrder(order) {
			continue
		}
		if normalizedDecisionSymbol(order.Symbol) == symbol &&
			strings.EqualFold(openActionSide(order.OrderAction), side) {
			return order
		}
	}
	return nil
}

func isCanceledOrder(order *store.TraderOrder) bool {
	status := strings.ToUpper(strings.TrimSpace(order.Status))
	return status == "CANCELED" || status == "CANCELLED" || status == "REJECTED" || status == "EXPIRED"
}

func roundDuration(d time.Duration) string {
	if d < time.Minute {
		return "0m"
	}
	return d.Round(time.Minute).String()
}
