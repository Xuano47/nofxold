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
	Language  string                 `gorm:"column:language;default:''" json:"language"`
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
	if s.db.Dialector.Name() == "postgres" {
		var tableExists int64
		s.db.Raw(`SELECT COUNT(*) FROM information_schema.tables WHERE table_name = 'user_telegram_configs'`).Scan(&tableExists)
		if tableExists > 0 {
			_ = s.db.Exec(`ALTER TABLE user_telegram_configs ADD COLUMN IF NOT EXISTS language TEXT NOT NULL DEFAULT ''`).Error
			return nil
		}
	}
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
func (s *TelegramStore) Save(userID string, enabled bool, botToken, chatID, apiURL, language string, clearToken bool) error {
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

	finalLang := strings.TrimSpace(language)
	if finalLang == "" {
		finalLang = existing.Language
	}

	record := &TelegramConfig{
		UserID:    userID,
		Enabled:   enabled,
		BotToken:  crypto.EncryptedString(finalToken),
		ChatID:    strings.TrimSpace(chatID),
		APIURL:    strings.TrimSpace(apiURL),
		Language:  finalLang,
		UpdatedAt: time.Now().UTC(),
	}

	return s.db.Save(record).Error
}

// UpdateLanguage updates only the user's preferred notification language (used when switching top-right UI language).
func (s *TelegramStore) UpdateLanguage(userID, language string) error {
	existing, err := s.Get(userID)
	if err != nil {
		return err
	}
	existing.UserID = userID
	existing.Language = strings.TrimSpace(language)
	existing.UpdatedAt = time.Now().UTC()
	return s.db.Save(existing).Error
}
