package trader

import (
	"fmt"
	"math"
	"strings"
	"time"

	"bunnytrade/logger"
	"bunnytrade/market"
	"bunnytrade/store"
	"bunnytrade/telegram"
)

const (
	advisoryTelegramDedupWindow = 1 * time.Hour
	alertTelegramCooldown       = 15 * time.Minute
)

func isActionableNotifyAction(action string) bool {
	switch strings.ToLower(strings.TrimSpace(action)) {
	case "open_long", "open_short", "add_long", "add_short",
		"reduce_long", "reduce_short", "close_long", "close_short",
		"close", "close_position", "update_stop_loss":
		return true
	default:
		return false
	}
}

func advisoryTelegramDedupKey(symbol, action string) string {
	return market.Normalize(strings.TrimSpace(symbol)) + "|" + strings.ToLower(strings.TrimSpace(action))
}

func (at *AutoTrader) shouldSkipAdvisoryTelegram(symbol, action string, now time.Time) bool {
	if at == nil || !at.isAdvisory || !at.config.NotifyDedup1h {
		return false
	}
	key := advisoryTelegramDedupKey(symbol, action)
	at.telegramNotifyMu.Lock()
	defer at.telegramNotifyMu.Unlock()

	if at.advisoryTelegramDedup == nil {
		at.advisoryTelegramDedup = make(map[string]time.Time)
	}
	for k, ts := range at.advisoryTelegramDedup {
		if now.Sub(ts) >= 2*advisoryTelegramDedupWindow {
			delete(at.advisoryTelegramDedup, k)
		}
	}
	if last, exists := at.advisoryTelegramDedup[key]; exists && now.Sub(last) < advisoryTelegramDedupWindow {
		return true
	}
	at.advisoryTelegramDedup[key] = now
	return false
}

func (at *AutoTrader) shouldSkipAlertTelegram(alertKey string, cooldown time.Duration, now time.Time) bool {
	if at == nil {
		return true
	}
	at.telegramNotifyMu.Lock()
	defer at.telegramNotifyMu.Unlock()

	if at.alertTelegramDedup == nil {
		at.alertTelegramDedup = make(map[string]time.Time)
	}
	for k, ts := range at.alertTelegramDedup {
		if now.Sub(ts) >= 2*time.Hour {
			delete(at.alertTelegramDedup, k)
		}
	}
	if last, exists := at.alertTelegramDedup[alertKey]; exists && now.Sub(last) < cooldown {
		return true
	}
	at.alertTelegramDedup[alertKey] = now
	return false
}

func (at *AutoTrader) deliverTelegramHTML(htmlText string) error {
	if at == nil || !at.config.NotifyTelegram || strings.TrimSpace(htmlText) == "" {
		return nil
	}
	if at.telegramSendHook != nil {
		return at.telegramSendHook(htmlText)
	}
	if at.store == nil {
		return nil
	}
	cfg, err := at.store.Telegram().Get(at.userID)
	if err != nil {
		return err
	}
	if cfg == nil || !cfg.Enabled {
		return nil
	}
	token := strings.TrimSpace(string(cfg.BotToken))
	chatID := strings.TrimSpace(cfg.ChatID)
	if token == "" || chatID == "" {
		return nil
	}
	return telegram.SendHTML(token, chatID, cfg.APIURL, htmlText)
}

func (at *AutoTrader) sendTelegramHTMLAsync(htmlText string) {
	if at == nil || !at.config.NotifyTelegram || strings.TrimSpace(htmlText) == "" {
		return
	}
	if at.telegramSendHook != nil {
		if err := at.deliverTelegramHTML(htmlText); err != nil {
			logger.Warnf("⚠️ [%s] Telegram send hook failed: %v", at.name, err)
		}
		return
	}
	go func(name, msg string) {
		if err := at.deliverTelegramHTML(msg); err != nil {
			logger.Warnf("⚠️ [%s] Failed to push Telegram message: %v", name, err)
		}
	}(at.name, htmlText)
}

func formatTelegramPrice(p float64) string {
	if p <= 0 {
		return "-"
	}
	if p >= 1000 {
		return fmt.Sprintf("%.2f", p)
	}
	if p >= 1 {
		return fmt.Sprintf("%.4f", p)
	}
	return fmt.Sprintf("%.6f", p)
}

func formatSignedMovePct(entry, target float64, isLong bool) string {
	if entry <= 0 || target <= 0 {
		return ""
	}
	pct := ((target - entry) / entry) * 100
	if !isLong {
		pct = -pct
	}
	return fmt.Sprintf("%+.2f%%", pct)
}

func formatActionLabel(action string) string {
	switch strings.ToLower(strings.TrimSpace(action)) {
	case "open_long":
		return "做多入场 (OPEN LONG)"
	case "open_short":
		return "做空入场 (OPEN SHORT)"
	case "add_long":
		return "顺势加多 (ADD LONG)"
	case "add_short":
		return "顺势加空 (ADD SHORT)"
	case "reduce_long":
		return "多单减仓 (REDUCE LONG)"
	case "reduce_short":
		return "空单减仓 (REDUCE SHORT)"
	case "close_long":
		return "平多离场 (CLOSE LONG)"
	case "close_short":
		return "平空离场 (CLOSE SHORT)"
	case "update_stop_loss":
		return "上移/调整止损 (TRAIL SL)"
	default:
		return strings.ToUpper(action)
	}
}

func formatDecisionActionTelegramHTML(traderName string, isAdvisory bool, cycle int, act store.DecisionAction) string {
	actLower := strings.ToLower(strings.TrimSpace(act.Action))
	isOpenOrAdd := strings.HasPrefix(actLower, "open_") || strings.HasPrefix(actLower, "add_")
	isLong := strings.Contains(actLower, "long")

	header := fmt.Sprintf("🔵 <b>[实盘已执行] %s</b>", telegram.EscapeHTML(traderName))
	if isAdvisory {
		header = fmt.Sprintf("👁️ <b>[盯盘建议 · 未下单] %s</b>", telegram.EscapeHTML(traderName))
	} else if isOpenOrAdd {
		header = fmt.Sprintf("🟢 <b>[实盘已执行] %s</b>", telegram.EscapeHTML(traderName))
	}

	var b strings.Builder
	b.WriteString(header)
	if cycle > 0 {
		b.WriteString(fmt.Sprintf("  <i>#%d</i>", cycle))
	}
	b.WriteString("\n")

	b.WriteString(fmt.Sprintf("标的: <code>%s</code> · <b>%s</b>",
		telegram.EscapeHTML(act.Symbol),
		telegram.EscapeHTML(formatActionLabel(actLower)),
	))
	if isOpenOrAdd && act.Leverage > 0 {
		b.WriteString(fmt.Sprintf(" · <code>%dx</code>", act.Leverage))
	}
	if act.Confidence > 0 {
		b.WriteString(fmt.Sprintf(" · 置信度 <code>%d%%</code>", act.Confidence))
	}
	b.WriteString("\n")

	if isOpenOrAdd {
		priceLabel := "成交价"
		if isAdvisory {
			priceLabel = "参考价"
		}
		var metrics []string
		if act.Price > 0 {
			metrics = append(metrics, fmt.Sprintf("%s: <code>%s</code>", priceLabel, formatTelegramPrice(act.Price)))
		}
		if act.Quantity > 0 {
			metrics = append(metrics, fmt.Sprintf("数量: <code>%.4f</code>", act.Quantity))
		}
		if len(metrics) > 0 {
			b.WriteString(strings.Join(metrics, " | ") + "\n")
		}

		var protection []string
		if act.StopLoss > 0 {
			slStr := formatTelegramPrice(act.StopLoss)
			if pct := formatSignedMovePct(act.Price, act.StopLoss, isLong); pct != "" {
				slStr += " (" + pct + ")"
			}
			protection = append(protection, fmt.Sprintf("止损: <code>%s</code>", slStr))
		}
		if act.TakeProfit > 0 {
			tpStr := formatTelegramPrice(act.TakeProfit)
			if pct := formatSignedMovePct(act.Price, act.TakeProfit, isLong); pct != "" {
				tpStr += " (" + pct + ")"
			}
			protection = append(protection, fmt.Sprintf("止盈: <code>%s</code>", tpStr))
		}
		if act.Price > 0 && act.StopLoss > 0 && act.TakeProfit > 0 {
			risk := math.Abs(act.Price - act.StopLoss)
			reward := math.Abs(act.TakeProfit - act.Price)
			if risk > 0 {
				protection = append(protection, fmt.Sprintf("盈亏比: <code>1:%.1f</code>", reward/risk))
			}
		}
		if len(protection) > 0 {
			b.WriteString(strings.Join(protection, " | ") + "\n")
		}
	} else {
		var details []string
		if act.Price > 0 {
			label := "成交价"
			if isAdvisory {
				label = "参考价"
			}
			details = append(details, fmt.Sprintf("%s: <code>%s</code>", label, formatTelegramPrice(act.Price)))
		}
		if act.Quantity > 0 {
			details = append(details, fmt.Sprintf("数量: <code>%.4f</code>", act.Quantity))
		}
		if act.StopLoss > 0 {
			details = append(details, fmt.Sprintf("新止损: <code>%s</code>", formatTelegramPrice(act.StopLoss)))
		}
		if act.TakeProfit > 0 {
			details = append(details, fmt.Sprintf("止盈: <code>%s</code>", formatTelegramPrice(act.TakeProfit)))
		}
		if len(details) > 0 {
			b.WriteString(strings.Join(details, " | ") + "\n")
		}
	}

	if reason := strings.TrimSpace(act.Reasoning); reason != "" {
		b.WriteString(fmt.Sprintf("理由: %s", telegram.EscapeHTML(reason)))
	}
	return strings.TrimSpace(b.String())
}

// notifyDecisionActionOnTelegram evaluates filters/dedup and dispatches Telegram notification for a decision action.
func (at *AutoTrader) notifyDecisionActionOnTelegram(act store.DecisionAction, cycle int, now time.Time) {
	if at == nil || !at.config.NotifyTelegram {
		return
	}

	if act.Success {
		if !isActionableNotifyAction(act.Action) {
			return // wait and hold are always silent
		}
		if at.shouldSkipAdvisoryTelegram(act.Symbol, act.Action, now) {
			logger.Infof("  🔕 [%s] Telegram advisory push skipped (1h anti-repeat cooldown): %s %s", at.name, act.Symbol, act.Action)
			return
		}
		msg := formatDecisionActionTelegramHTML(at.name, at.isAdvisory, cycle, act)
		at.sendTelegramHTMLAsync(msg)
		return
	}

	// Execution failure alert (for live traders, skip routine trade-throttle blocks)
	if !at.isAdvisory && act.Error != "" && !strings.HasPrefix(act.Error, "trade throttle:") {
		alertKey := "exec_err|" + market.Normalize(act.Symbol) + "|" + strings.ToLower(act.Action)
		if at.shouldSkipAlertTelegram(alertKey, alertTelegramCooldown, now) {
			return
		}
		msg := fmt.Sprintf(
			"🚨 <b>[实盘下单失败] %s</b>\n标的: <code>%s</code> · <b>%s</b>\n错误: %s",
			telegram.EscapeHTML(at.name),
			telegram.EscapeHTML(act.Symbol),
			telegram.EscapeHTML(act.Action),
			telegram.EscapeHTML(act.Error),
		)
		at.sendTelegramHTMLAsync(msg)
	}
}

// notifyProtectionEventOnTelegram dispatches a live risk-protection event (breakeven, trailing stop, drawdown close).
func (at *AutoTrader) notifyProtectionEventOnTelegram(titleBadge, symbol, side, detail string, isError bool, alertKey string) {
	if at == nil || at.isAdvisory || !at.config.NotifyTelegram {
		return
	}
	if isError && alertKey != "" {
		if at.shouldSkipAlertTelegram(alertKey, alertTelegramCooldown, time.Now()) {
			return
		}
	}
	msg := fmt.Sprintf(
		"%s <b>%s</b>\n标的: <code>%s</code> (%s)\n%s",
		titleBadge,
		telegram.EscapeHTML(at.name),
		telegram.EscapeHTML(symbol),
		telegram.EscapeHTML(strings.ToUpper(side)),
		telegram.EscapeHTML(detail),
	)
	at.sendTelegramHTMLAsync(msg)
}

// notifyCycleErrorOnTelegram alerts on fatal cycle failures (e.g. exchange API key error or primary+fallback AI outage).
func (at *AutoTrader) notifyCycleErrorOnTelegram(stage string, err error) {
	if at == nil || !at.config.NotifyTelegram || err == nil {
		return
	}
	if at.shouldSkipAlertTelegram("cycle_err|"+stage, 30*time.Minute, time.Now()) {
		return
	}
	modeTag := "实盘告警"
	if at.isAdvisory {
		modeTag = "盯盘告警"
	}
	msg := fmt.Sprintf(
		"⚠️ <b>[%s · %s] %s</b>\n详情: %s",
		modeTag,
		telegram.EscapeHTML(stage),
		telegram.EscapeHTML(at.name),
		telegram.EscapeHTML(err.Error()),
	)
	at.sendTelegramHTMLAsync(msg)
}
