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
