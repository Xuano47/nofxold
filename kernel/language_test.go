package kernel

import (
	"bunnytrade/store"
	"strings"
	"testing"
)

func TestStrategyEngineGetLanguage(t *testing.T) {
	tests := []struct {
		name     string
		language string
		prompt   string
		want     Language
	}{
		{
			name:     "explicit zh",
			language: "zh",
			prompt:   "English prompt",
			want:     LangChinese,
		},
		{
			name:     "explicit zh-CN mixed case",
			language: "zh-CN",
			prompt:   "English prompt",
			want:     LangChinese,
		},
		{
			name:     "explicit en",
			language: "en",
			prompt:   "中文提示词",
			want:     LangEnglish,
		},
		{
			name:     "explicit en-US",
			language: "en-US",
			prompt:   "中文提示词",
			want:     LangEnglish,
		},
		{
			name:     "explicit ja with kanji and kana",
			language: "ja",
			prompt:   "# 役割定義\nあなたはプロトレーダーです",
			want:     LangEnglish,
		},
		{
			name:     "explicit ko with hangul",
			language: "ko",
			prompt:   "# 역할 정의\n전문 트레이더입니다",
			want:     LangEnglish,
		},
		{
			name:     "fallback empty language chinese prompt",
			language: "",
			prompt:   "# 角色定义\n你是专业交易员",
			want:     LangChinese,
		},
		{
			name:     "fallback empty language english prompt",
			language: "",
			prompt:   "# Role Definition\nYou are a trader",
			want:     LangEnglish,
		},
		{
			name:     "fallback empty language japanese prompt with kanji and kana",
			language: "",
			prompt:   "# 役割定義\nリスク管理を徹底する",
			want:     LangEnglish,
		},
		{
			name:     "fallback empty language korean prompt with hanja and hangul",
			language: "",
			prompt:   "# 역할 정의\n韓國 가상자산 트레이더",
			want:     LangEnglish,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			cfg := &store.StrategyConfig{
				Language:     tc.language,
				SystemPrompt: tc.prompt,
			}
			engine := NewStrategyEngine(cfg)
			if got := engine.GetLanguage(); got != tc.want {
				t.Fatalf("GetLanguage() = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestBuildSystemPromptLanguageExamples(t *testing.T) {
	for _, lang := range []string{"en", "ja", "ko"} {
		t.Run("non_zh_"+lang, func(t *testing.T) {
			cfg := store.GetDefaultStrategyConfig("en")
			cfg.Language = lang
			engine := NewStrategyEngine(&cfg)
			prompt := engine.BuildSystemPrompt(1000, "")

			if !strings.Contains(prompt, "4h downtrend, 1h rejected at EMA20") {
				t.Fatalf("expected English JSON example for language %q", lang)
			}
			if !strings.Contains(prompt, "same language as <User_Strategy>") {
				t.Fatalf("expected user-strategy language guidance for language %q", lang)
			}
			if strings.Contains(prompt, "4h空头排列") || strings.Contains(prompt, "当前演化") {
				t.Fatalf("unexpected Chinese example leaked into %q prompt", lang)
			}
		})
	}

	t.Run("zh", func(t *testing.T) {
		cfg := store.GetDefaultStrategyConfig("zh")
		cfg.Language = "zh"
		engine := NewStrategyEngine(&cfg)
		prompt := engine.BuildSystemPrompt(1000, "")

		if !strings.Contains(prompt, "4h空头排列，1h反抽EMA20受阻") {
			t.Fatalf("expected Chinese JSON example for zh prompt")
		}
		if !strings.Contains(prompt, "same language as <User_Strategy>") {
			t.Fatalf("expected user-strategy language guidance for zh prompt")
		}
	})
}
