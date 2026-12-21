package mcp

import "net/http"

const (
	ProviderDeepSeek       = "deepseek"
	DefaultDeepSeekBaseURL = "https://api.deepseek.com/v1"
	DefaultDeepSeekModel   = "deepseek-chat"

	ProviderQwen       = "qwen"
	DefaultQwenBaseURL = "https://dashscope.aliyuncs.com/compatible-mode/v1"
	DefaultQwenModel   = "qwen3-max"

	ProviderMiniMax       = "minimax"
	DefaultMiniMaxBaseURL = "https://api.minimax.io/v1"
	DefaultMiniMaxModel   = "MiniMax-M2.5"

	ProviderGemini       = "gemini"
	DefaultGeminiBaseURL = "https://generativelanguage.googleapis.com/v1beta/openai"
	DefaultGeminiModel   = "gemini-3-pro-preview"

	ProviderKimi       = "kimi"
	DefaultKimiBaseURL = "https://api.moonshot.ai/v1" // Global endpoint (use api.moonshot.cn for China)
	DefaultKimiModel   = "moonshot-v1-auto"

	ProviderOpenAI       = "openai"
	DefaultOpenAIBaseURL = "https://api.openai.com/v1"
	DefaultOpenAIModel   = "gpt-5.4"

	ProviderGrok       = "grok"
	DefaultGrokBaseURL = "https://api.x.ai/v1"
	DefaultGrokModel   = "grok-3-latest"
)

// openAICompatSpec describes one OpenAI-compatible provider preset.
type openAICompatSpec struct {
	Provider    string
	DisplayName string
	BaseURL     string
	Model       string
}

var openAICompatSpecs = map[string]openAICompatSpec{
	ProviderDeepSeek: {ProviderDeepSeek, "DeepSeek", DefaultDeepSeekBaseURL, DefaultDeepSeekModel},
	ProviderQwen:     {ProviderQwen, "Qwen", DefaultQwenBaseURL, DefaultQwenModel},
	ProviderMiniMax:  {ProviderMiniMax, "MiniMax", DefaultMiniMaxBaseURL, DefaultMiniMaxModel},
	ProviderGemini:   {ProviderGemini, "Gemini", DefaultGeminiBaseURL, DefaultGeminiModel},
	ProviderKimi:     {ProviderKimi, "Kimi", DefaultKimiBaseURL, DefaultKimiModel},
	ProviderOpenAI:   {ProviderOpenAI, "OpenAI", DefaultOpenAIBaseURL, DefaultOpenAIModel},
	ProviderGrok:     {ProviderGrok, "Grok", DefaultGrokBaseURL, DefaultGrokModel},
}

// OpenAICompatClient is the shared client implementation for OpenAI-compatible providers.
type OpenAICompatClient struct {
	*Client
	displayName string
}

// Type aliases keep the provider-specific concrete type names for backward compatibility.
type (
	DeepSeekClient = OpenAICompatClient
	QwenClient     = OpenAICompatClient
	MiniMaxClient  = OpenAICompatClient
	GeminiClient   = OpenAICompatClient
	KimiClient     = OpenAICompatClient
	OpenAIClient   = OpenAICompatClient
	GrokClient     = OpenAICompatClient
)

func newOpenAICompatClient(provider string, opts ...ClientOption) AIClient {
	spec := openAICompatSpecs[provider]
	presetOpts := []ClientOption{
		WithProvider(spec.Provider),
		WithModel(spec.Model),
		WithBaseURL(spec.BaseURL),
	}
	allOpts := append(presetOpts, opts...)
	baseClient := NewClient(allOpts...).(*Client)
	compatClient := &OpenAICompatClient{
		Client:      baseClient,
		displayName: spec.DisplayName,
	}
	baseClient.hooks = compatClient
	return compatClient
}

func (c *OpenAICompatClient) SetAPIKey(apiKey string, customURL string, customModel string) {
	c.APIKey = apiKey
	name := c.displayName
	if name == "" {
		name = c.Provider
	}

	if len(apiKey) > 8 {
		c.logger.Infof("🔧 [MCP] "+name+" API Key: %s...%s", apiKey[:4], apiKey[len(apiKey)-4:])
	}
	if customURL != "" {
		c.BaseURL = customURL
		c.logger.Infof("🔧 [MCP] "+name+" using custom BaseURL: %s", customURL)
	} else {
		c.logger.Infof("🔧 [MCP] "+name+" using default BaseURL: %s", c.BaseURL)
	}
	if customModel != "" {
		c.Model = customModel
		c.logger.Infof("🔧 [MCP] "+name+" using custom Model: %s", customModel)
	} else {
		c.logger.Infof("🔧 [MCP] "+name+" using default Model: %s", c.Model)
	}
}

func (c *OpenAICompatClient) setAuthHeader(reqHeaders http.Header) {
	c.Client.setAuthHeader(reqHeaders)
}

// NewDeepSeekClient creates DeepSeek client (backward compatible)
//
// Deprecated: Recommend using NewDeepSeekClientWithOptions for better flexibility
func NewDeepSeekClient() AIClient { return NewDeepSeekClientWithOptions() }

func NewDeepSeekClientWithOptions(opts ...ClientOption) AIClient {
	return newOpenAICompatClient(ProviderDeepSeek, opts...)
}

// NewQwenClient creates Qwen client (backward compatible)
//
// Deprecated: Recommend using NewQwenClientWithOptions for better flexibility
func NewQwenClient() AIClient { return NewQwenClientWithOptions() }

func NewQwenClientWithOptions(opts ...ClientOption) AIClient {
	return newOpenAICompatClient(ProviderQwen, opts...)
}

// NewMiniMaxClient creates MiniMax client (backward compatible)
func NewMiniMaxClient() AIClient { return NewMiniMaxClientWithOptions() }

func NewMiniMaxClientWithOptions(opts ...ClientOption) AIClient {
	return newOpenAICompatClient(ProviderMiniMax, opts...)
}

// NewGeminiClient creates Gemini client (backward compatible)
func NewGeminiClient() AIClient { return NewGeminiClientWithOptions() }

func NewGeminiClientWithOptions(opts ...ClientOption) AIClient {
	return newOpenAICompatClient(ProviderGemini, opts...)
}

// NewKimiClient creates Kimi (Moonshot) client (backward compatible)
func NewKimiClient() AIClient { return NewKimiClientWithOptions() }

func NewKimiClientWithOptions(opts ...ClientOption) AIClient {
	return newOpenAICompatClient(ProviderKimi, opts...)
}

// NewOpenAIClient creates OpenAI client (backward compatible)
func NewOpenAIClient() AIClient { return NewOpenAIClientWithOptions() }

func NewOpenAIClientWithOptions(opts ...ClientOption) AIClient {
	return newOpenAICompatClient(ProviderOpenAI, opts...)
}

// NewGrokClient creates Grok client (backward compatible)
func NewGrokClient() AIClient { return NewGrokClientWithOptions() }

func NewGrokClientWithOptions(opts ...ClientOption) AIClient {
	return newOpenAICompatClient(ProviderGrok, opts...)
}
