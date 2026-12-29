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

type tgLabels struct {
	watchHeader     string
	liveHeader      string
	orderFailHeader string
	liveAlertTag    string
	watchAlertTag   string
	symbol          string
	confidence      string
	fillPrice       string
	refPrice        string
	positionValue   string
	quantity        string
	stopLoss        string
	newStopLoss     string
	takeProfit      string
	newTakeProfit   string
	riskReward      string
	reason          string
	errLabel        string
	detailLabel     string
}

func getTelegramLabels(lang string) tgLabels {
	switch telegram.NormalizeLang(lang) {
	case "zh":
		return tgLabels{
			watchHeader:     "[盯盘建议 · 未下单]",
			liveHeader:      "[实盘已执行]",
			orderFailHeader: "[实盘下单失败]",
			liveAlertTag:    "实盘告警",
			watchAlertTag:   "盯盘告警",
			symbol:          "标的",
			confidence:      "置信度",
			fillPrice:       "成交价",
			refPrice:        "参考价",
			positionValue:   "仓位",
			quantity:        "数量",
			stopLoss:        "止损",
			newStopLoss:     "新止损",
			takeProfit:      "止盈",
			newTakeProfit:   "新止盈",
			riskReward:      "盈亏比",
			reason:          "理由",
			errLabel:        "错误",
			detailLabel:     "详情",
		}
	case "ja":
		return tgLabels{
			watchHeader:     "[監視AI提案・未発注]",
			liveHeader:      "[実取引約定]",
			orderFailHeader: "[発注失敗]",
			liveAlertTag:    "実取引アラート",
			watchAlertTag:   "監視AIアラート",
			symbol:          "銘柄",
			confidence:      "信頼度",
			fillPrice:       "約定価格",
			refPrice:        "参考価格",
			positionValue:   "サイズ",
			quantity:        "数量",
			stopLoss:        "損切",
			newStopLoss:     "新損切",
			takeProfit:      "利確",
			newTakeProfit:   "新利確",
			riskReward:      "R:R",
			reason:          "理由",
			errLabel:        "エラー",
			detailLabel:     "詳細",
		}
	case "ko":
		return tgLabels{
			watchHeader:     "[관망 AI 제안 · 미주문]",
			liveHeader:      "[실거래 체결]",
			orderFailHeader: "[주문 실패]",
			liveAlertTag:    "실거래 경고",
			watchAlertTag:   "관망 AI 경고",
			symbol:          "종목",
			confidence:      "신뢰도",
			fillPrice:       "체결가",
			refPrice:        "참고가",
			positionValue:   "규모",
			quantity:        "수량",
			stopLoss:        "손절",
			newStopLoss:     "새 손절",
			takeProfit:      "익절",
			newTakeProfit:   "새 익절",
			riskReward:      "손익비",
			reason:          "사유",
			errLabel:        "오류",
			detailLabel:     "상세",
		}
	default:
		return tgLabels{
			watchHeader:     "[Watch AI · No Order]",
			liveHeader:      "[Live Executed]",
			orderFailHeader: "[Live Order Failed]",
			liveAlertTag:    "Live Alert",
			watchAlertTag:   "Watch AI Alert",
			symbol:          "Symbol",
			confidence:      "Conf",
			fillPrice:       "Fill",
			refPrice:        "Ref",
			positionValue:   "Size",
			quantity:        "Qty",
			stopLoss:        "SL",
			newStopLoss:     "New SL",
			takeProfit:      "TP",
			newTakeProfit:   "New TP",
			riskReward:      "R:R",
			reason:          "Reason",
			errLabel:        "Error",
			detailLabel:     "Detail",
		}
	}
}

func formatActionLabelLang(action, lang string) string {
	act := strings.ToLower(strings.TrimSpace(action))
	switch telegram.NormalizeLang(lang) {
	case "zh":
		switch act {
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
			return "移动止损 (TRAIL SL)"
		}
	case "ja":
		switch act {
		case "open_long":
			return "ロング新規 (OPEN LONG)"
		case "open_short":
			return "ショート新規 (OPEN SHORT)"
		case "add_long":
			return "ロング追撃 (ADD LONG)"
		case "add_short":
			return "ショート追撃 (ADD SHORT)"
		case "reduce_long":
			return "ロング部分決済 (REDUCE LONG)"
		case "reduce_short":
			return "ショート部分決済 (REDUCE SHORT)"
		case "close_long":
			return "ロング全決済 (CLOSE LONG)"
		case "close_short":
			return "ショート全決済 (CLOSE SHORT)"
		case "update_stop_loss":
			return "損切更新 (TRAIL SL)"
		}
	case "ko":
		switch act {
		case "open_long":
			return "롱 진입 (OPEN LONG)"
		case "open_short":
			return "숏 진입 (OPEN SHORT)"
		case "add_long":
			return "롱 추가 (ADD LONG)"
		case "add_short":
			return "숏 추가 (ADD SHORT)"
		case "reduce_long":
			return "롱 부분청산 (REDUCE LONG)"
		case "reduce_short":
			return "숏 부분청산 (REDUCE SHORT)"
		case "close_long":
			return "롱 전량청산 (CLOSE LONG)"
		case "close_short":
			return "숏 전량청산 (CLOSE SHORT)"
		case "update_stop_loss":
			return "손절가 조정 (TRAIL SL)"
		}
	default:
		switch act {
		case "open_long":
			return "OPEN LONG"
		case "open_short":
			return "OPEN SHORT"
		case "add_long":
			return "ADD LONG"
		case "add_short":
			return "ADD SHORT"
		case "reduce_long":
			return "REDUCE LONG"
		case "reduce_short":
			return "REDUCE SHORT"
		case "close_long":
			return "CLOSE LONG"
		case "close_short":
			return "CLOSE SHORT"
		case "update_stop_loss":
			return "TRAIL SL"
		}
	}
	return strings.ToUpper(action)
}

func formatUpdateProtectionLabelLang(hasSL, hasTP bool, lang string) string {
	switch telegram.NormalizeLang(lang) {
	case "zh":
		switch {
		case hasSL && hasTP:
			return "调整止损/止盈 (UPDATE SL/TP)"
		case !hasSL && hasTP:
			return "调整止盈 (UPDATE TP)"
		default:
			return "移动止损 (TRAIL SL)"
		}
	case "ja":
		switch {
		case hasSL && hasTP:
			return "損切・利確更新 (UPDATE SL/TP)"
		case !hasSL && hasTP:
			return "利確更新 (UPDATE TP)"
		default:
			return "損切更新 (TRAIL SL)"
		}
	case "ko":
		switch {
		case hasSL && hasTP:
			return "손절·익절 조정 (UPDATE SL/TP)"
		case !hasSL && hasTP:
			return "익절가 조정 (UPDATE TP)"
		default:
			return "손절가 조정 (TRAIL SL)"
		}
	default:
		switch {
		case hasSL && hasTP:
			return "UPDATE SL/TP"
		case !hasSL && hasTP:
			return "UPDATE TP"
		default:
			return "TRAIL SL"
		}
	}
}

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

func (at *AutoTrader) resolveTelegramLanguage() string {
	if at != nil && at.telegramLangOverride != "" {
		if norm := telegram.NormalizeLang(at.telegramLangOverride); norm != "" {
			return norm
		}
	}
	if at != nil && at.store != nil {
		if cfg, err := at.store.Telegram().Get(at.userID); err == nil && cfg != nil {
			if norm := telegram.NormalizeLang(cfg.Language); norm != "" {
				return norm
			}
		}
	}
	if at != nil && at.strategyEngine != nil {
		if norm := telegram.NormalizeLang(string(at.strategyEngine.GetLanguage())); norm != "" {
			return norm
		}
	}
	return "en"
}

// isAdvisoryEntryOrAddAction returns true ONLY for new-entry and scale-in
// advisories (`open_*` / `add_*`). All position-management and exit advisories
// (`update_stop_loss`, `reduce_*`, `close_*`) bypass the 1-hour cooldown and
// push every cycle until the user acts on their exchange position.
func isAdvisoryEntryOrAddAction(action string) bool {
	switch strings.ToLower(strings.TrimSpace(action)) {
	case "open_long", "open_short", "add_long", "add_short":
		return true
	default:
		return false
	}
}

func (at *AutoTrader) shouldSkipAdvisoryTelegram(symbol, action string, now time.Time) bool {
	if at == nil || !at.isAdvisory || !at.config.NotifyDedup1h || !isAdvisoryEntryOrAddAction(action) {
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

func formatTelegramUSDT(usdt float64) string {
	if usdt >= 10 {
		return fmt.Sprintf("%.1f USDT", usdt)
	}
	return fmt.Sprintf("%.2f USDT", usdt)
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

func formatDecisionActionTelegramHTML(traderName string, isAdvisory bool, cycle int, act store.DecisionAction, lang string) string {
	L := getTelegramLabels(lang)
	actLower := strings.ToLower(strings.TrimSpace(act.Action))
	isOpenOrAdd := strings.HasPrefix(actLower, "open_") || strings.HasPrefix(actLower, "add_")
	isLong := strings.Contains(actLower, "long")

	header := fmt.Sprintf("🔵 <b>%s %s</b>", telegram.EscapeHTML(L.liveHeader), telegram.EscapeHTML(traderName))
	if isAdvisory {
		header = fmt.Sprintf("👁️ <b>%s %s</b>", telegram.EscapeHTML(L.watchHeader), telegram.EscapeHTML(traderName))
	} else if isOpenOrAdd {
		header = fmt.Sprintf("🟢 <b>%s %s</b>", telegram.EscapeHTML(L.liveHeader), telegram.EscapeHTML(traderName))
	}

	var b strings.Builder
	b.WriteString(header)
	if cycle > 0 {
		b.WriteString(fmt.Sprintf("  <i>#%d</i>", cycle))
	}
	b.WriteString("\n")

	actionLabel := formatActionLabelLang(actLower, lang)
	if actLower == "update_stop_loss" {
		actionLabel = formatUpdateProtectionLabelLang(act.StopLoss > 0, act.TakeProfit > 0, lang)
	}
	b.WriteString(fmt.Sprintf("%s: <code>%s</code> · <b>%s</b>",
		telegram.EscapeHTML(L.symbol),
		telegram.EscapeHTML(act.Symbol),
		telegram.EscapeHTML(actionLabel),
	))
	if isOpenOrAdd && act.Leverage > 0 {
		b.WriteString(fmt.Sprintf(" · <code>%dx</code>", act.Leverage))
	}
	if act.Confidence > 0 {
		b.WriteString(fmt.Sprintf(" · %s <code>%d%%</code>", telegram.EscapeHTML(L.confidence), act.Confidence))
	}
	b.WriteString("\n")

	priceLabel := L.fillPrice
	if isAdvisory {
		priceLabel = L.refPrice
	}

	if isOpenOrAdd {
		var metrics []string
		if act.Price > 0 {
			metrics = append(metrics, fmt.Sprintf("%s: <code>%s</code>", telegram.EscapeHTML(priceLabel), formatTelegramPrice(act.Price)))
		}
		if act.Price > 0 && act.Quantity > 0 {
			metrics = append(metrics, fmt.Sprintf("%s: <code>%s</code>", telegram.EscapeHTML(L.positionValue), formatTelegramUSDT(act.Price*act.Quantity)))
		} else if act.Quantity > 0 {
			metrics = append(metrics, fmt.Sprintf("%s: <code>%.4f</code>", telegram.EscapeHTML(L.quantity), act.Quantity))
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
			protection = append(protection, fmt.Sprintf("%s: <code>%s</code>", telegram.EscapeHTML(L.stopLoss), slStr))
		}
		if act.TakeProfit > 0 {
			tpStr := formatTelegramPrice(act.TakeProfit)
			if pct := formatSignedMovePct(act.Price, act.TakeProfit, isLong); pct != "" {
				tpStr += " (" + pct + ")"
			}
			protection = append(protection, fmt.Sprintf("%s: <code>%s</code>", telegram.EscapeHTML(L.takeProfit), tpStr))
		}
		if act.Price > 0 && act.StopLoss > 0 && act.TakeProfit > 0 {
			risk := math.Abs(act.Price - act.StopLoss)
			reward := math.Abs(act.TakeProfit - act.Price)
			if risk > 0 {
				protection = append(protection, fmt.Sprintf("%s: <code>1:%.1f</code>", telegram.EscapeHTML(L.riskReward), reward/risk))
			}
		}
		if len(protection) > 0 {
			b.WriteString(strings.Join(protection, " | ") + "\n")
		}
	} else {
		var details []string
		if act.Price > 0 {
			details = append(details, fmt.Sprintf("%s: <code>%s</code>", telegram.EscapeHTML(priceLabel), formatTelegramPrice(act.Price)))
		}
		if act.Price > 0 && act.Quantity > 0 {
			details = append(details, fmt.Sprintf("%s: <code>%s</code>", telegram.EscapeHTML(L.positionValue), formatTelegramUSDT(act.Price*act.Quantity)))
		} else if act.Quantity > 0 {
			details = append(details, fmt.Sprintf("%s: <code>%.4f</code>", telegram.EscapeHTML(L.quantity), act.Quantity))
		}
		if act.StopLoss > 0 {
			details = append(details, fmt.Sprintf("%s: <code>%s</code>", telegram.EscapeHTML(L.newStopLoss), formatTelegramPrice(act.StopLoss)))
		}
		if act.TakeProfit > 0 {
			tpLabel := L.takeProfit
			if actLower == "update_stop_loss" {
				tpLabel = L.newTakeProfit
			}
			details = append(details, fmt.Sprintf("%s: <code>%s</code>", telegram.EscapeHTML(tpLabel), formatTelegramPrice(act.TakeProfit)))
		}
		if len(details) > 0 {
			b.WriteString(strings.Join(details, " | ") + "\n")
		}
	}

	if reason := strings.TrimSpace(act.Reasoning); reason != "" {
		b.WriteString(fmt.Sprintf("%s: %s", telegram.EscapeHTML(L.reason), telegram.EscapeHTML(reason)))
	}
	return strings.TrimSpace(b.String())
}

// notifyDecisionActionOnTelegram evaluates filters/dedup and dispatches Telegram notification for a decision action.
func (at *AutoTrader) notifyDecisionActionOnTelegram(act store.DecisionAction, cycle int, now time.Time) {
	if at == nil || !at.config.NotifyTelegram {
		return
	}

	lang := at.resolveTelegramLanguage()
	L := getTelegramLabels(lang)

	if act.Success {
		if !isActionableNotifyAction(act.Action) || act.NoOp {
			return // wait, hold, and no-op live protection checks are always silent
		}
		if at.shouldSkipAdvisoryTelegram(act.Symbol, act.Action, now) {
			logger.Infof("  🔕 [%s] Telegram advisory push skipped (1h anti-repeat cooldown): %s %s", at.name, act.Symbol, act.Action)
			return
		}
		msg := formatDecisionActionTelegramHTML(at.name, at.isAdvisory, cycle, act, lang)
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
			"🚨 <b>%s %s</b>\n%s: <code>%s</code> · <b>%s</b>\n%s: %s",
			telegram.EscapeHTML(L.orderFailHeader),
			telegram.EscapeHTML(at.name),
			telegram.EscapeHTML(L.symbol),
			telegram.EscapeHTML(act.Symbol),
			telegram.EscapeHTML(act.Action),
			telegram.EscapeHTML(L.errLabel),
			telegram.EscapeHTML(act.Error),
		)
		at.sendTelegramHTMLAsync(msg)
	}
}

// notifyDrawdownCloseOnTelegram pushes localized profit-drawdown close notifications.
func (at *AutoTrader) notifyDrawdownCloseOnTelegram(symbol, side string, pricePnLPct, drawdownPct float64, closeErr error) {
	if at == nil || at.isAdvisory || !at.config.NotifyTelegram {
		return
	}
	if closeErr != nil && at.shouldSkipAlertTelegram("dd_close_err|"+symbol+"|"+side, alertTelegramCooldown, time.Now()) {
		return
	}
	lang := at.resolveTelegramLanguage()
	L := getTelegramLabels(lang)
	var badge, detail string
	switch lang {
	case "zh":
		if closeErr != nil {
			badge = "🚨 [回撤保护平仓失败]"
			detail = fmt.Sprintf("币价顺向 %.2f%% 后回吐 %.1f%%，自动平仓失败: %v", pricePnLPct, drawdownPct, closeErr)
		} else {
			badge = "🛡️ [回撤保护已平仓]"
			detail = fmt.Sprintf("币价顺向 %.2f%% 后峰值回吐 %.1f%%，已自动市价平仓锁利", pricePnLPct, drawdownPct)
		}
	case "ja":
		if closeErr != nil {
			badge = "🚨 [ドローダウン保護決済失敗]"
			detail = fmt.Sprintf("価格+%.2f%%後のピーク比%.1f%%反落による自動決済に失敗: %v", pricePnLPct, drawdownPct, closeErr)
		} else {
			badge = "🛡️ [ドローダウン保護決済完了]"
			detail = fmt.Sprintf("価格+%.2f%%後のピーク比%.1f%%反落により成行決済で利益確保しました", pricePnLPct, drawdownPct)
		}
	case "ko":
		if closeErr != nil {
			badge = "🚨 [수익 반납 보호 청산 실패]"
			detail = fmt.Sprintf("가격 +%.2f%% 진행 후 고점 대비 %.1f%% 반납 자동 청산 실패: %v", pricePnLPct, drawdownPct, closeErr)
		} else {
			badge = "🛡️ [수익 반납 보호 청산 완료]"
			detail = fmt.Sprintf("가격 +%.2f%% 진행 후 고점 대비 %.1f%% 반납되어 시장가로 자동 익절했습니다", pricePnLPct, drawdownPct)
		}
	default:
		if closeErr != nil {
			badge = "🚨 [Drawdown Guard Close Failed]"
			detail = fmt.Sprintf("Price moved +%.2f%% then gave back %.1f%%; emergency close failed: %v", pricePnLPct, drawdownPct, closeErr)
		} else {
			badge = "🛡️ [Drawdown Guard Closed]"
			detail = fmt.Sprintf("Price moved +%.2f%% then gave back %.1f%% from peak; closed at market to lock profit", pricePnLPct, drawdownPct)
		}
	}
	msg := fmt.Sprintf(
		"%s <b>%s</b>\n%s: <code>%s</code> (%s)\n%s",
		telegram.EscapeHTML(badge),
		telegram.EscapeHTML(at.name),
		telegram.EscapeHTML(L.symbol),
		telegram.EscapeHTML(symbol),
		telegram.EscapeHTML(strings.ToUpper(side)),
		telegram.EscapeHTML(detail),
	)
	at.sendTelegramHTMLAsync(msg)
}

// notifyBreakevenOnTelegram pushes localized automatic breakeven stop events.
func (at *AutoTrader) notifyBreakevenOnTelegram(symbol, side string, prevSL, breakevenPrice float64, pushErr error, rejected bool) {
	if at == nil || at.isAdvisory || !at.config.NotifyTelegram {
		return
	}
	if pushErr != nil && at.shouldSkipAlertTelegram("be_err|"+symbol, alertTelegramCooldown, time.Now()) {
		return
	}
	lang := at.resolveTelegramLanguage()
	L := getTelegramLabels(lang)
	var badge, detail string
	switch lang {
	case "zh":
		if pushErr != nil {
			if rejected {
				badge = "🚨 [自动推保本被拒]"
			} else {
				badge = "🚨 [自动推保本失败]"
			}
			detail = pushErr.Error()
		} else {
			badge = "🛡️ [自动推保本已生效]"
			if prevSL > 0 {
				detail = fmt.Sprintf("止损已从 %s 推至保本位 %s", formatTelegramPrice(prevSL), formatTelegramPrice(breakevenPrice))
			} else {
				detail = fmt.Sprintf("已挂入保本止损 %s", formatTelegramPrice(breakevenPrice))
			}
		}
	case "ja":
		if pushErr != nil {
			if rejected {
				badge = "🚨 [自動建値ストップ拒否]"
			} else {
				badge = "🚨 [自動建値ストップ失敗]"
			}
			detail = pushErr.Error()
		} else {
			badge = "🛡️ [自動建値ストップ完了]"
			if prevSL > 0 {
				detail = fmt.Sprintf("損切を %s から建値 %s に移動しました", formatTelegramPrice(prevSL), formatTelegramPrice(breakevenPrice))
			} else {
				detail = fmt.Sprintf("建値損切 %s を発注しました", formatTelegramPrice(breakevenPrice))
			}
		}
	case "ko":
		if pushErr != nil {
			if rejected {
				badge = "🚨 [자동 본절 이동 거부됨]"
			} else {
				badge = "🚨 [자동 본절 이동 실패]"
			}
			detail = pushErr.Error()
		} else {
			badge = "🛡️ [자동 본절 스탑 적용]"
			if prevSL > 0 {
				detail = fmt.Sprintf("손절가를 %s → 본절가 %s 로 이동했습니다", formatTelegramPrice(prevSL), formatTelegramPrice(breakevenPrice))
			} else {
				detail = fmt.Sprintf("본절 손절가 %s 주문을 등록했습니다", formatTelegramPrice(breakevenPrice))
			}
		}
	default:
		if pushErr != nil {
			if rejected {
				badge = "🚨 [Auto-Breakeven Rejected]"
			} else {
				badge = "🚨 [Auto-Breakeven Failed]"
			}
			detail = pushErr.Error()
		} else {
			badge = "🛡️ [Auto-Breakeven Armed]"
			if prevSL > 0 {
				detail = fmt.Sprintf("Stop loss moved %s → breakeven %s", formatTelegramPrice(prevSL), formatTelegramPrice(breakevenPrice))
			} else {
				detail = fmt.Sprintf("Breakeven stop loss placed at %s", formatTelegramPrice(breakevenPrice))
			}
		}
	}
	msg := fmt.Sprintf(
		"%s <b>%s</b>\n%s: <code>%s</code> (%s)\n%s",
		telegram.EscapeHTML(badge),
		telegram.EscapeHTML(at.name),
		telegram.EscapeHTML(L.symbol),
		telegram.EscapeHTML(symbol),
		telegram.EscapeHTML(strings.ToUpper(side)),
		telegram.EscapeHTML(detail),
	)
	at.sendTelegramHTMLAsync(msg)
}

// notifyTrailingStopOnTelegram pushes localized ATR trailing stop events.
func (at *AutoTrader) notifyTrailingStopOnTelegram(symbol, side string, prevSL, newSL, peakPrice float64, pushErr error, rejected bool) {
	if at == nil || at.isAdvisory || !at.config.NotifyTelegram {
		return
	}
	if pushErr != nil && at.shouldSkipAlertTelegram("trail_err|"+symbol, alertTelegramCooldown, time.Now()) {
		return
	}
	lang := at.resolveTelegramLanguage()
	L := getTelegramLabels(lang)
	var badge, detail string
	switch lang {
	case "zh":
		if pushErr != nil {
			if rejected {
				badge = "🚨 [ATR移动止损被拒]"
			} else {
				badge = "🚨 [ATR移动止损失败]"
			}
			detail = pushErr.Error()
		} else {
			badge = "🪝 [ATR移动止损上移]"
			detail = fmt.Sprintf("止损 %s → %s (峰值 %s)", formatTelegramPrice(prevSL), formatTelegramPrice(newSL), formatTelegramPrice(peakPrice))
		}
	case "ja":
		if pushErr != nil {
			if rejected {
				badge = "🚨 [ATRトレーリング拒否]"
			} else {
				badge = "🚨 [ATRトレーリング失敗]"
			}
			detail = pushErr.Error()
		} else {
			badge = "🪝 [ATRトレーリング更新]"
			detail = fmt.Sprintf("損切 %s → %s (ピーク %s)", formatTelegramPrice(prevSL), formatTelegramPrice(newSL), formatTelegramPrice(peakPrice))
		}
	case "ko":
		if pushErr != nil {
			if rejected {
				badge = "🚨 [ATR 트레일링 거부됨]"
			} else {
				badge = "🚨 [ATR 트레일링 실패]"
			}
			detail = pushErr.Error()
		} else {
			badge = "🪝 [ATR 트레일링 스탑 갱신]"
			detail = fmt.Sprintf("손절가 %s → %s (고점 %s)", formatTelegramPrice(prevSL), formatTelegramPrice(newSL), formatTelegramPrice(peakPrice))
		}
	default:
		if pushErr != nil {
			if rejected {
				badge = "🚨 [ATR Trailing Rejected]"
			} else {
				badge = "🚨 [ATR Trailing Failed]"
			}
			detail = pushErr.Error()
		} else {
			badge = "🪝 [ATR Trailing Tightened]"
			detail = fmt.Sprintf("Stop loss %s → %s (peak %s)", formatTelegramPrice(prevSL), formatTelegramPrice(newSL), formatTelegramPrice(peakPrice))
		}
	}
	msg := fmt.Sprintf(
		"%s <b>%s</b>\n%s: <code>%s</code> (%s)\n%s",
		telegram.EscapeHTML(badge),
		telegram.EscapeHTML(at.name),
		telegram.EscapeHTML(L.symbol),
		telegram.EscapeHTML(symbol),
		telegram.EscapeHTML(strings.ToUpper(side)),
		telegram.EscapeHTML(detail),
	)
	at.sendTelegramHTMLAsync(msg)
}

func formatCycleStageLabel(stageKey, lang string) string {
	switch telegram.NormalizeLang(lang) {
	case "zh":
		if stageKey == "context" {
			return "上下文拉取失败"
		}
		return "AI决策调用失败"
	case "ja":
		if stageKey == "context" {
			return "コンテキスト取得失敗"
		}
		return "AI呼び出し失敗"
	case "ko":
		if stageKey == "context" {
			return "컨텍스트 조회 실패"
		}
		return "AI 호출 실패"
	default:
		if stageKey == "context" {
			return "Context Fetch Failed"
		}
		return "AI Decision Failed"
	}
}

// notifyCycleErrorOnTelegram alerts on fatal cycle failures (e.g. exchange API key error or primary+fallback AI outage).
func (at *AutoTrader) notifyCycleErrorOnTelegram(stageKey string, err error) {
	if at == nil || !at.config.NotifyTelegram || err == nil {
		return
	}
	if at.shouldSkipAlertTelegram("cycle_err|"+stageKey, 30*time.Minute, time.Now()) {
		return
	}
	lang := at.resolveTelegramLanguage()
	L := getTelegramLabels(lang)
	modeTag := L.liveAlertTag
	if at.isAdvisory {
		modeTag = L.watchAlertTag
	}
	stageLabel := formatCycleStageLabel(stageKey, lang)
	msg := fmt.Sprintf(
		"⚠️ <b>[%s · %s] %s</b>\n%s: %s",
		telegram.EscapeHTML(modeTag),
		telegram.EscapeHTML(stageLabel),
		telegram.EscapeHTML(at.name),
		telegram.EscapeHTML(L.detailLabel),
		telegram.EscapeHTML(err.Error()),
	)
	at.sendTelegramHTMLAsync(msg)
}
