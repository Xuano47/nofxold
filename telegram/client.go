package telegram

import (
	"bytes"
	"encoding/json"
	"fmt"
	"html"
	"io"
	"net/http"
	"strings"
	"time"
)

const DefaultAPIBaseURL = "https://api.telegram.org"

var defaultHTTPClient = &http.Client{
	Timeout: 10 * time.Second,
}

type sendMessagePayload struct {
	ChatID                string `json:"chat_id"`
	Text                  string `json:"text"`
	ParseMode             string `json:"parse_mode,omitempty"`
	DisableWebPagePreview bool   `json:"disable_web_page_preview"`
}

type telegramAPIResponse struct {
	OK          bool   `json:"ok"`
	Description string `json:"description"`
	ErrorCode   int    `json:"error_code"`
}

// NormalizeLang normalizes a language code to "zh", "en", "ja", or "ko" (defaults to "en").
func NormalizeLang(lang string) string {
	l := strings.ToLower(strings.TrimSpace(lang))
	switch {
	case strings.HasPrefix(l, "zh"):
		return "zh"
	case strings.HasPrefix(l, "ja"):
		return "ja"
	case strings.HasPrefix(l, "ko"):
		return "ko"
	case strings.HasPrefix(l, "en"):
		return "en"
	default:
		return ""
	}
}

// FormatTestMessageHTML returns a localized HTML test message for Telegram verification.
func FormatTestMessageHTML(lang, nowStr string) string {
	switch NormalizeLang(lang) {
	case "zh":
		return fmt.Sprintf(
			"🔔 <b>Bunny-Trade 电报通知连接成功</b>\n时间: <code>%s</code>\n已开启电报推送的实盘动作、风控保护与盯盘建议将实时推送至此处。",
			EscapeHTML(nowStr),
		)
	case "ja":
		return fmt.Sprintf(
			"🔔 <b>Bunny-Trade Telegram通知の接続に成功しました</b>\n時刻: <code>%s</code>\n実取引の約定、リスク保護、および監視AIの提案がここにリアルタイム配信されます。",
			EscapeHTML(nowStr),
		)
	case "ko":
		return fmt.Sprintf(
			"🔔 <b>Bunny-Trade 텔레그램 알림 연결 성공</b>\n시간: <code>%s</code>\n실거래 체결, 리스크 보호 및 관망 AI 제안이 이곳으로 실시간 전송됩니다.",
			EscapeHTML(nowStr),
		)
	default:
		return fmt.Sprintf(
			"🔔 <b>Bunny-Trade Telegram Alerts Connected</b>\nTime: <code>%s</code>\nLive trade executions, risk-protection triggers, and Watch AI suggestions will be delivered here in real time.",
			EscapeHTML(nowStr),
		)
	}
}

// EscapeHTML safely escapes dynamic text for Telegram HTML parse mode.
func EscapeHTML(s string) string {
	return html.EscapeString(s)
}

// MaskToken masks a Telegram bot token for UI display.
func MaskToken(token string) string {
	token = strings.TrimSpace(token)
	if token == "" {
		return ""
	}
	if len(token) <= 10 {
		return "****"
	}
	return token[:5] + "****" + token[len(token)-4:]
}

// SendHTML sends an HTML-formatted message to a Telegram chat via Bot API.
func SendHTML(botToken, chatID, apiBaseURL, htmlText string) error {
	botToken = strings.TrimSpace(botToken)
	chatID = strings.TrimSpace(chatID)
	if botToken == "" {
		return fmt.Errorf("telegram bot_token is empty")
	}
	if chatID == "" {
		return fmt.Errorf("telegram chat_id is empty")
	}

	base := strings.TrimRight(strings.TrimSpace(apiBaseURL), "/")
	if base == "" {
		base = DefaultAPIBaseURL
	}

	endpoint := fmt.Sprintf("%s/bot%s/sendMessage", base, botToken)
	bodyBytes, err := json.Marshal(sendMessagePayload{
		ChatID:                chatID,
		Text:                  htmlText,
		ParseMode:             "HTML",
		DisableWebPagePreview: true,
	})
	if err != nil {
		return fmt.Errorf("marshal telegram payload: %w", err)
	}

	req, err := http.NewRequest(http.MethodPost, endpoint, bytes.NewReader(bodyBytes))
	if err != nil {
		return fmt.Errorf("build telegram request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")

	resp, err := defaultHTTPClient.Do(req)
	if err != nil {
		return fmt.Errorf("send telegram request failed: %w", err)
	}
	defer resp.Body.Close()

	respBytes, _ := io.ReadAll(io.LimitReader(resp.Body, 8192))
	var apiResp telegramAPIResponse
	if len(respBytes) > 0 {
		_ = json.Unmarshal(respBytes, &apiResp)
	}

	if resp.StatusCode < 200 || resp.StatusCode >= 300 || !apiResp.OK {
		desc := strings.TrimSpace(apiResp.Description)
		if desc == "" {
			desc = strings.TrimSpace(string(respBytes))
		}
		if desc == "" {
			desc = resp.Status
		}
		return fmt.Errorf("telegram API error (status %d): %s", resp.StatusCode, desc)
	}
	return nil
}
