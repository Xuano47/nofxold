package mcp

import (
	"testing"
	"time"
)

type openAICompatTestProvider struct {
	name        string
	provider    string
	displayName string
	baseURL     string
	model       string
	customModel string
	customURL   string
	response    string
	newDefault  func() AIClient
	newWithOpts func(...ClientOption) AIClient
}

func openAICompatTestProviders() []openAICompatTestProvider {
	return []openAICompatTestProvider{
		{
			name:        "DeepSeek",
			provider:    ProviderDeepSeek,
			displayName: "DeepSeek",
			baseURL:     DefaultDeepSeekBaseURL,
			model:       DefaultDeepSeekModel,
			customModel: "deepseek-v2",
			customURL:   "https://custom.api.com/v1",
			response:    "DeepSeek AI response",
			newDefault:  NewDeepSeekClient,
			newWithOpts: NewDeepSeekClientWithOptions,
		},
		{
			name:        "Qwen",
			provider:    ProviderQwen,
			displayName: "Qwen",
			baseURL:     DefaultQwenBaseURL,
			model:       DefaultQwenModel,
			customModel: "qwen-plus",
			customURL:   "https://custom.qwen.api.com/v1",
			response:    "Qwen AI response",
			newDefault:  NewQwenClient,
			newWithOpts: NewQwenClientWithOptions,
		},
		{
			name:        "MiniMax",
			provider:    ProviderMiniMax,
			displayName: "MiniMax",
			baseURL:     DefaultMiniMaxBaseURL,
			model:       DefaultMiniMaxModel,
			customModel: "MiniMax-M2.5-highspeed",
			customURL:   "https://api.minimaxi.com/v1",
			response:    "MiniMax AI response",
			newDefault:  NewMiniMaxClient,
			newWithOpts: NewMiniMaxClientWithOptions,
		},
	}
}

func TestOpenAICompatClient_Default(t *testing.T) {
	for _, tc := range openAICompatTestProviders() {
		t.Run(tc.name, func(t *testing.T) {
			client := tc.newDefault()
			if client == nil {
				t.Fatal("client should not be nil")
			}

			compatClient, ok := client.(*OpenAICompatClient)
			if !ok {
				t.Fatalf("client should be *%sClient", tc.name)
			}
			if compatClient.Provider != tc.provider {
				t.Errorf("Provider should be '%s', got '%s'", tc.provider, compatClient.Provider)
			}
			if compatClient.BaseURL != tc.baseURL {
				t.Errorf("BaseURL should be '%s', got '%s'", tc.baseURL, compatClient.BaseURL)
			}
			if compatClient.Model != tc.model {
				t.Errorf("Model should be '%s', got '%s'", tc.model, compatClient.Model)
			}
			if compatClient.logger == nil {
				t.Error("logger should not be nil")
			}
			if compatClient.httpClient == nil {
				t.Error("httpClient should not be nil")
			}
		})
	}
}

func TestOpenAICompatClient_WithOptions(t *testing.T) {
	for _, tc := range openAICompatTestProviders() {
		t.Run(tc.name, func(t *testing.T) {
			mockLogger := NewMockLogger()
			customAPIKey := "sk-custom-key"

			client := tc.newWithOpts(
				WithLogger(mockLogger),
				WithModel(tc.customModel),
				WithAPIKey(customAPIKey),
				WithMaxTokens(4000),
			)

			compatClient := client.(*OpenAICompatClient)
			if compatClient.logger != mockLogger {
				t.Error("logger should be set from option")
			}
			if compatClient.Model != tc.customModel {
				t.Error("Model should be set from option")
			}
			if compatClient.APIKey != customAPIKey {
				t.Error("APIKey should be set from option")
			}
			if compatClient.MaxTokens != 4000 {
				t.Error("MaxTokens should be 4000")
			}
			if compatClient.Provider != tc.provider {
				t.Errorf("Provider should still be '%s'", tc.provider)
			}
			if compatClient.BaseURL != tc.baseURL {
				t.Errorf("BaseURL should still be '%s'", tc.baseURL)
			}
		})
	}
}

func TestOpenAICompatClient_SetAPIKey(t *testing.T) {
	for _, tc := range openAICompatTestProviders() {
		t.Run(tc.name, func(t *testing.T) {
			mockLogger := NewMockLogger()
			client := tc.newWithOpts(WithLogger(mockLogger))
			compatClient := client.(*OpenAICompatClient)

			compatClient.SetAPIKey("sk-test-key-12345678", "", "")

			if compatClient.APIKey != "sk-test-key-12345678" {
				t.Errorf("APIKey should be 'sk-test-key-12345678', got '%s'", compatClient.APIKey)
			}
			if logs := mockLogger.GetLogsByLevel("INFO"); len(logs) == 0 {
				t.Error("should have logged API key setting")
			}
			if compatClient.BaseURL != tc.baseURL {
				t.Error("BaseURL should remain default")
			}
			if compatClient.Model != tc.model {
				t.Error("Model should remain default")
			}
		})
	}
}

func TestOpenAICompatClient_SetAPIKey_WithCustomURL(t *testing.T) {
	for _, tc := range openAICompatTestProviders() {
		t.Run(tc.name, func(t *testing.T) {
			mockLogger := NewMockLogger()
			client := tc.newWithOpts(WithLogger(mockLogger))
			compatClient := client.(*OpenAICompatClient)

			compatClient.SetAPIKey("sk-test-key-12345678", tc.customURL, "")

			if compatClient.BaseURL != tc.customURL {
				t.Errorf("BaseURL should be '%s', got '%s'", tc.customURL, compatClient.BaseURL)
			}
			logs := mockLogger.GetLogsByLevel("INFO")
			wantFormat := "🔧 [MCP] " + tc.displayName + " using custom BaseURL: %s"
			hasCustomURLLog := false
			for _, log := range logs {
				if log.Format == wantFormat {
					hasCustomURLLog = true
					break
				}
			}
			if !hasCustomURLLog {
				t.Error("should have logged custom BaseURL")
			}
		})
	}
}

func TestOpenAICompatClient_SetAPIKey_WithCustomModel(t *testing.T) {
	for _, tc := range openAICompatTestProviders() {
		t.Run(tc.name, func(t *testing.T) {
			mockLogger := NewMockLogger()
			client := tc.newWithOpts(WithLogger(mockLogger))
			compatClient := client.(*OpenAICompatClient)

			compatClient.SetAPIKey("sk-test-key-12345678", "", tc.customModel)

			if compatClient.Model != tc.customModel {
				t.Errorf("Model should be '%s', got '%s'", tc.customModel, compatClient.Model)
			}
			logs := mockLogger.GetLogsByLevel("INFO")
			wantFormat := "🔧 [MCP] " + tc.displayName + " using custom Model: %s"
			hasCustomModelLog := false
			for _, log := range logs {
				if log.Format == wantFormat {
					hasCustomModelLog = true
					break
				}
			}
			if !hasCustomModelLog {
				t.Error("should have logged custom Model")
			}
		})
	}
}

func TestOpenAICompatClient_CallWithMessages_Success(t *testing.T) {
	for _, tc := range openAICompatTestProviders() {
		t.Run(tc.name, func(t *testing.T) {
			mockHTTP := NewMockHTTPClient()
			mockHTTP.SetSuccessResponse(tc.response)
			mockLogger := NewMockLogger()

			client := tc.newWithOpts(
				WithHTTPClient(mockHTTP.ToHTTPClient()),
				WithLogger(mockLogger),
				WithAPIKey("sk-test-key"),
			)

			result, err := client.CallWithMessages("system prompt", "user prompt")
			if err != nil {
				t.Fatalf("should not error: %v", err)
			}
			if result != tc.response {
				t.Errorf("expected '%s', got '%s'", tc.response, result)
			}

			requests := mockHTTP.GetRequests()
			if len(requests) != 1 {
				t.Fatalf("expected 1 request, got %d", len(requests))
			}
			req := requests[0]
			expectedURL := tc.baseURL + "/chat/completions"
			if req.URL.String() != expectedURL {
				t.Errorf("expected URL '%s', got '%s'", expectedURL, req.URL.String())
			}
			if authHeader := req.Header.Get("Authorization"); authHeader != "Bearer sk-test-key" {
				t.Errorf("expected 'Bearer sk-test-key', got '%s'", authHeader)
			}
			if req.Header.Get("Content-Type") != "application/json" {
				t.Error("Content-Type should be application/json")
			}
		})
	}
}

func TestOpenAICompatClient_Timeout(t *testing.T) {
	for _, tc := range openAICompatTestProviders() {
		t.Run(tc.name, func(t *testing.T) {
			client := tc.newWithOpts(WithTimeout(30 * time.Second))
			compatClient := client.(*OpenAICompatClient)

			if compatClient.httpClient.Timeout != 30*time.Second {
				t.Errorf("expected timeout 30s, got %v", compatClient.httpClient.Timeout)
			}
			client.SetTimeout(60 * time.Second)
			if compatClient.httpClient.Timeout != 60*time.Second {
				t.Errorf("expected timeout 60s after SetTimeout, got %v", compatClient.httpClient.Timeout)
			}
		})
	}
}

func TestOpenAICompatClient_HooksIntegration(t *testing.T) {
	for _, tc := range openAICompatTestProviders() {
		t.Run(tc.name, func(t *testing.T) {
			client := tc.newWithOpts()
			compatClient := client.(*OpenAICompatClient)

			if compatClient.hooks != compatClient {
				t.Errorf("hooks should point to %s client for polymorphism", tc.name)
			}
			url := compatClient.buildUrl()
			expectedURL := tc.baseURL + "/chat/completions"
			if url != expectedURL {
				t.Errorf("expected URL '%s', got '%s'", expectedURL, url)
			}
		})
	}
}
