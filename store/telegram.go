package store

import (
	"errors"
	"fmt"
	"strings"
	"time"

	"bunnytrade/crypto"

	"gorm.io/gorm"
)

// TelegramConfig stores per-user global Telegram Bot push settings.
type TelegramConfig struct {
	UserID    string                 `gorm:"primaryKey;column:user_id" json:"user_id"`
	Enabled   bool                   `gorm:"column:enabled;default:false" json:"enabled"`
	BotToken  crypto.EncryptedString `gorm:"column:bot_token;default:''" json:"bot_token"`
	ChatID    string                 `gorm:"column:chat_id;default:''" json:"chat_id"`
	APIURL    string                 `gorm:"column:api_url;default:''" json:"api_url"`
	UpdatedAt time.Time              `gorm:"column:updated_at;autoUpdateTime" json:"updated_at"`
}

func (TelegramConfig) TableName() string {
	return "user_telegram_configs"
}

// TelegramStore manages user Telegram notification settings.
type TelegramStore struct {
	db *gorm.DB
}

func NewTelegramStore(db *gorm.DB) *TelegramStore {
	return &TelegramStore{db: db}
}

func (s *TelegramStore) initTables() error {
	if err := s.db.AutoMigrate(&TelegramConfig{}); err != nil {
		return fmt.Errorf("failed to migrate user_telegram_configs table: %w", err)
	}
	return nil
}

// Get retrieves the user's Telegram config, returning an empty disabled struct when none exists.
func (s *TelegramStore) Get(userID string) (*TelegramConfig, error) {
	var cfg TelegramConfig
	err := s.db.Where("user_id = ?", userID).First(&cfg).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return &TelegramConfig{UserID: userID}, nil
	}
	if err != nil {
		return nil, err
	}
	return &cfg, nil
}

// Save creates or updates a user's Telegram config.
// If botToken is empty and clearToken is false, any previously saved encrypted token is preserved.
func (s *TelegramStore) Save(userID string, enabled bool, botToken, chatID, apiURL string, clearToken bool) error {
	existing, err := s.Get(userID)
	if err != nil {
		return err
	}

	finalToken := string(existing.BotToken)
	if clearToken {
		finalToken = ""
	} else if trimmed := strings.TrimSpace(botToken); trimmed != "" {
		finalToken = trimmed
	}

	record := &TelegramConfig{
		UserID:    userID,
		Enabled:   enabled,
		BotToken:  crypto.EncryptedString(finalToken),
		ChatID:    strings.TrimSpace(chatID),
		APIURL:    strings.TrimSpace(apiURL),
		UpdatedAt: time.Now().UTC(),
	}

	return s.db.Save(record).Error
}
