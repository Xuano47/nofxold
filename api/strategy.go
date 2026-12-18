package api

import (
	"encoding/json"
	"fmt"
	"net/http"
	"bunnytrade/kernel"
	"bunnytrade/logger"
	"bunnytrade/market"
	"bunnytrade/mcp"
	"bunnytrade/store"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

// validateStrategyConfig validates strategy configuration and returns warnings
func validateStrategyConfig(config *store.StrategyConfig) []string {
	var warnings []string

	// External data-provider credentials were removed along with their UI
	// section, so there is no API key left to validate here.

	return warnings
}

// handleGetStrategies Get strategy list
func (s *Server) handleGetStrategies(c *gin.Context) {
	userID := c.GetString("user_id")
	if userID == "" {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "Unauthorized"})
		return
	}

	strategies, err := s.store.Strategy().List(userID)
	if err != nil {
		SafeInternalError(c, "Failed to get strategy list", err)
		return
	}

	// Convert to frontend format
	result := make([]gin.H, 0, len(strategies))
	for _, st := range strategies {
		var config store.StrategyConfig
		json.Unmarshal([]byte(st.Config), &config)
		if config.SystemPrompt == "" {
			config.SystemPrompt = config.GetEffectiveSystemPrompt()
		}

		result = append(result, gin.H{
			"id":             st.ID,
			"name":           st.Name,
			"description":    st.Description,
			"is_active":      st.IsActive,
			"is_default":     st.IsDefault,
			"is_public":      st.IsPublic,
			"config_visible": st.ConfigVisible,
			"config":         config,
			"created_at":     st.CreatedAt,
			"updated_at":     st.UpdatedAt,
		})
	}

	c.JSON(http.StatusOK, gin.H{
		"strategies": result,
	})
}

// handleGetStrategy Get single strategy
func (s *Server) handleGetStrategy(c *gin.Context) {
	userID := c.GetString("user_id")
	strategyID := c.Param("id")

	if userID == "" {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "Unauthorized"})
		return
	}

	strategy, err := s.store.Strategy().Get(userID, strategyID)
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "Strategy not found"})
		return
	}

	var config store.StrategyConfig
	json.Unmarshal([]byte(strategy.Config), &config)
	if config.SystemPrompt == "" {
		config.SystemPrompt = config.GetEffectiveSystemPrompt()
	}

	c.JSON(http.StatusOK, gin.H{
		"id":          strategy.ID,
		"name":        strategy.Name,
		"description": strategy.Description,
		"is_active":   strategy.IsActive,
		"is_default":  strategy.IsDefault,
		"config":      config,
		"created_at":  strategy.CreatedAt,
		"updated_at":  strategy.UpdatedAt,
	})
}

// handleCreateStrategy Create strategy
func (s *Server) handleCreateStrategy(c *gin.Context) {
	userID := c.GetString("user_id")
	if userID == "" {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "Unauthorized"})
		return
	}

	var req struct {
		Name        string               `json:"name" binding:"required"`
		Description string               `json:"description"`
		Config      store.StrategyConfig `json:"config" binding:"required"`
	}

	if err := c.ShouldBindJSON(&req); err != nil {
		SafeBadRequest(c, "Invalid request parameters")
		return
	}

	// Serialize configuration
	configJSON, err := json.Marshal(req.Config)
	if err != nil {
		SafeInternalError(c, "Serialize configuration", err)
		return
	}

	strategy := &store.Strategy{
		ID:          uuid.New().String(),
		UserID:      userID,
		Name:        req.Name,
		Description: req.Description,
		IsActive:    false,
		IsDefault:   false,
		Config:      string(configJSON),
	}

	if err := s.store.Strategy().Create(strategy); err != nil {
		SafeInternalError(c, "Failed to create strategy", err)
		return
	}

	// Validate configuration and collect warnings
	warnings := validateStrategyConfig(&req.Config)

	response := gin.H{
		"id":      strategy.ID,
		"message": "Strategy created successfully",
	}
	if len(warnings) > 0 {
		response["warnings"] = warnings
	}

	c.JSON(http.StatusOK, response)
}

// handleUpdateStrategy Update strategy
func (s *Server) handleUpdateStrategy(c *gin.Context) {
	userID := c.GetString("user_id")
	strategyID := c.Param("id")

	if userID == "" {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "Unauthorized"})
		return
	}

	// Check if it's a system default strategy
	existing, err := s.store.Strategy().Get(userID, strategyID)
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "Strategy not found"})
		return
	}
	if existing.IsDefault {
		c.JSON(http.StatusForbidden, gin.H{"error": "Cannot modify system default strategy"})
		return
	}

	var req struct {
		Name          string               `json:"name"`
		Description   string               `json:"description"`
		Config        store.StrategyConfig `json:"config"`
		IsPublic      bool                 `json:"is_public"`
		ConfigVisible bool                 `json:"config_visible"`
	}

	if err := c.ShouldBindJSON(&req); err != nil {
		SafeBadRequest(c, "Invalid request parameters")
		return
	}

	// Serialize configuration
	configJSON, err := json.Marshal(req.Config)
	if err != nil {
		SafeInternalError(c, "Serialize configuration", err)
		return
	}

	strategy := &store.Strategy{
		ID:            strategyID,
		UserID:        userID,
		Name:          req.Name,
		Description:   req.Description,
		Config:        string(configJSON),
		IsPublic:      req.IsPublic,
		ConfigVisible: req.ConfigVisible,
	}

	if err := s.store.Strategy().Update(strategy); err != nil {
		SafeInternalError(c, "Failed to update strategy", err)
		return
	}

	// Validate configuration and collect warnings
	warnings := validateStrategyConfig(&req.Config)

	response := gin.H{"message": "Strategy updated successfully"}
	if len(warnings) > 0 {
		response["warnings"] = warnings
	}

	c.JSON(http.StatusOK, response)
}

// handleDeleteStrategy Delete strategy
func (s *Server) handleDeleteStrategy(c *gin.Context) {
	userID := c.GetString("user_id")
	strategyID := c.Param("id")

	if userID == "" {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "Unauthorized"})
		return
	}

	if err := s.store.Strategy().Delete(userID, strategyID); err != nil {
		SafeInternalError(c, "Failed to delete strategy", err)
		return
	}

	c.JSON(http.StatusOK, gin.H{"message": "Strategy deleted successfully"})
}

// handleActivateStrategy Activate strategy
func (s *Server) handleActivateStrategy(c *gin.Context) {
	userID := c.GetString("user_id")
	strategyID := c.Param("id")

	if userID == "" {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "Unauthorized"})
		return
	}

	if err := s.store.Strategy().SetActive(userID, strategyID); err != nil {
		SafeInternalError(c, "Failed to activate strategy", err)
		return
	}

	c.JSON(http.StatusOK, gin.H{"message": "Strategy activated successfully"})
}

// handleDuplicateStrategy Duplicate strategy
func (s *Server) handleDuplicateStrategy(c *gin.Context) {
	userID := c.GetString("user_id")
	sourceID := c.Param("id")

	if userID == "" {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "Unauthorized"})
		return
	}

	var req struct {
		Name string `json:"name" binding:"required"`
	}

	if err := c.ShouldBindJSON(&req); err != nil {
		SafeBadRequest(c, "Invalid request parameters")
		return
	}

	newID := uuid.New().String()
	if err := s.store.Strategy().Duplicate(userID, sourceID, newID, req.Name); err != nil {
		SafeInternalError(c, "Failed to duplicate strategy", err)
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"id":      newID,
		"message": "Strategy duplicated successfully",
	})
}

// handleGetActiveStrategy Get currently active strategy
func (s *Server) handleGetActiveStrategy(c *gin.Context) {
	userID := c.GetString("user_id")

	if userID == "" {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "Unauthorized"})
		return
	}

	strategy, err := s.store.Strategy().GetActive(userID)
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "No active strategy"})
		return
	}

	var config store.StrategyConfig
	json.Unmarshal([]byte(strategy.Config), &config)

	c.JSON(http.StatusOK, gin.H{
		"id":          strategy.ID,
		"name":        strategy.Name,
		"description": strategy.Description,
		"is_active":   strategy.IsActive,
		"is_default":  strategy.IsDefault,
		"config":      config,
		"created_at":  strategy.CreatedAt,
		"updated_at":  strategy.UpdatedAt,
	})
}

// handleGetDefaultStrategyConfig Get default strategy configuration template
func (s *Server) handleGetDefaultStrategyConfig(c *gin.Context) {
	// Get language from query parameter, default to "en"
	lang := c.Query("lang")
	if lang != "zh" {
		lang = "en"
	}

	// Return default configuration with i18n support
	defaultConfig := store.GetDefaultStrategyConfig(lang)
	c.JSON(http.StatusOK, defaultConfig)
}

// handlePreviewPrompt Preview prompt generated by strategy
func (s *Server) handlePreviewPrompt(c *gin.Context) {
	userID := c.GetString("user_id")
	if userID == "" {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "Unauthorized"})
		return
	}

	var req struct {
		Config          store.StrategyConfig `json:"config" binding:"required"`
		AccountEquity   float64              `json:"account_equity"`
		PromptVariant   string               `json:"prompt_variant"`
	}

	if err := c.ShouldBindJSON(&req); err != nil {
		SafeBadRequest(c, "Invalid request parameters")
		return
	}

	// Use default values
	if req.AccountEquity <= 0 {
		req.AccountEquity = 1000.0 // Default simulated account equity
	}
	if req.PromptVariant == "" {
		req.PromptVariant = "balanced"
	}

	// Create strategy engine to build prompt
	engine := kernel.NewStrategyEngine(&req.Config)

	// Build system prompt (using built-in method from strategy engine)
	systemPrompt := engine.BuildSystemPrompt(
		req.AccountEquity,
		req.PromptVariant,
	)

	c.JSON(http.StatusOK, gin.H{
		"system_prompt":  systemPrompt,
		"prompt_variant": req.PromptVariant,
		"config_summary": gin.H{
			"coin_source":      req.Config.CoinSource.SourceType,
			"primary_tf":    req.Config.Indicators.Klines.PrimaryTimeframe,
			"max_leverage":  req.Config.RiskControl.GetMaxLeverage(),
			"max_positions": req.Config.RiskControl.MaxPositions,
		},
	})
}

// handleStrategyTestRun AI test run (does not execute trades, only returns AI analysis results)
func (s *Server) handleStrategyTestRun(c *gin.Context) {
	userID := c.GetString("user_id")
	if userID == "" {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "Unauthorized"})
		return
	}

	var req struct {
		Config        store.StrategyConfig `json:"config" binding:"required"`
		AccountEquity float64              `json:"account_equity"`
		AIModelID     string               `json:"ai_model_id"`
		RunRealAI     bool                 `json:"run_real_ai"`
	}

	if err := c.ShouldBindJSON(&req); err != nil {
		SafeBadRequest(c, "Invalid request parameters")
		return
	}

	equity := req.AccountEquity
	if equity <= 0 {
		equity = 1000.0
	}

	engine := kernel.NewStrategyEngine(&req.Config)

	candidates, err := engine.GetCandidateCoins()
	if err != nil {
		logger.Errorf("[API Error] Failed to get candidate coins: %v", err)
		c.JSON(http.StatusInternalServerError, gin.H{
			"error":       "Failed to get candidate coins",
			"ai_response": "",
		})
		return
	}

	testContext := &kernel.Context{
		CurrentTime:    time.Now().UTC().Format("2006-01-02 15:04:05 UTC"),
		RuntimeMinutes: 0,
		CallCount:      1,
		Account: kernel.AccountInfo{
			TotalEquity:      equity,
			AvailableBalance: equity,
		},
		Positions:      []kernel.PositionInfo{},
		CandidateCoins: candidates,
		PromptVariant:  "balanced",
		MarketDataMap:  make(map[string]*market.Data),
	}

	if req.RunRealAI && req.AIModelID != "" {
		aiClient, clientErr := s.buildTestAIClient(userID, req.AIModelID)
		if clientErr != nil {
			_ = kernel.FetchMarketDataWithStrategy(testContext, engine)
			c.JSON(http.StatusOK, gin.H{
				"system_prompt":     engine.BuildSystemPrompt(equity, "balanced"),
				"user_prompt":       engine.BuildUserPrompt(testContext),
				"candidate_count":   len(candidates),
				"candidates":        candidates,
				"validation_passed": false,
				"ai_error":          clientErr.Error(),
				"ai_response":       fmt.Sprintf("❌ AI client init failed: %s", clientErr.Error()),
			})
			return
		}

		decision, aiErr := kernel.GetFullDecisionWithStrategy(testContext, aiClient, engine, "balanced")
		if decision != nil {
			errMsg := ""
			if aiErr != nil {
				errMsg = aiErr.Error()
			}
			c.JSON(http.StatusOK, gin.H{
				"duration_ms":       decision.AIRequestDurationMs,
				"system_prompt":     decision.SystemPrompt,
				"user_prompt":       decision.UserPrompt,
				"candidate_count":   len(candidates),
				"candidates":        candidates,
				"cot_trace":         decision.CoTTrace,
				"decisions":         decision.Decisions,
				"safe_fallback":     decision.SafeFallback,
				"validation_passed": aiErr == nil,
				"ai_error":          errMsg,
				"ai_response":       decision.RawResponse,
			})
			return
		}

		// GetFullDecisionWithStrategy failed before creating decision (e.g. API error); still expose full live prompt.
		if len(testContext.MarketDataMap) == 0 && len(candidates) > 0 {
			_ = kernel.FetchMarketDataWithStrategy(testContext, engine)
		}
		errMsg := "AI call failed"
		if aiErr != nil {
			errMsg = aiErr.Error()
		}
		c.JSON(http.StatusOK, gin.H{
			"system_prompt":     engine.BuildSystemPrompt(equity, "balanced"),
			"user_prompt":       engine.BuildUserPrompt(testContext),
			"candidate_count":   len(candidates),
			"candidates":        candidates,
			"validation_passed": false,
			"ai_error":          errMsg,
			"ai_response":       fmt.Sprintf("❌ AI call failed: %s", errMsg),
		})
		return
	}

	// Prompt-only inspection mode: fetch the exact full live market context without calling AI.
	if err := kernel.FetchMarketDataWithStrategy(testContext, engine); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{
			"error": "Failed to fetch live market data: " + err.Error(),
		})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"system_prompt":     engine.BuildSystemPrompt(equity, "balanced"),
		"user_prompt":       engine.BuildUserPrompt(testContext),
		"candidate_count":   len(candidates),
		"candidates":        candidates,
		"validation_passed": true,
		"note":              "Prompt built with full live market context (AI not called)",
	})
}

// buildTestAIClient builds an AI client configured with 1 retry for fast white-box strategy dry-runs.
func (s *Server) buildTestAIClient(userID, modelID string) (mcp.AIClient, error) {
	model, err := s.store.AIModel().Get(userID, modelID)
	if err != nil {
		return nil, fmt.Errorf("failed to get AI model: %w", err)
	}
	if !model.Enabled {
		return nil, fmt.Errorf("AI model %s is not enabled", model.Name)
	}
	if model.APIKey == "" {
		return nil, fmt.Errorf("AI model %s is missing API Key", model.Name)
	}

	one := mcp.WithMaxRetries(1)
	var aiClient mcp.AIClient
	switch model.Provider {
	case "qwen":
		aiClient = mcp.NewQwenClientWithOptions(one)
	case "deepseek":
		aiClient = mcp.NewDeepSeekClientWithOptions(one)
	case "claude":
		aiClient = mcp.NewClaudeClientWithOptions(one)
	case "openai":
		aiClient = mcp.NewOpenAIClientWithOptions(one)
	case "kimi":
		aiClient = mcp.NewKimiClientWithOptions(one)
	case "gemini":
		aiClient = mcp.NewGeminiClientWithOptions(one)
	case "grok":
		aiClient = mcp.NewGrokClientWithOptions(one)
	case "minimax":
		aiClient = mcp.NewMiniMaxClientWithOptions(one)
	default:
		aiClient = mcp.NewClient(one)
	}

	aiClient.SetAPIKey(string(model.APIKey), model.CustomAPIURL, model.CustomModelName)
	return aiClient, nil
}

// handleGetShortPool returns the current unlimited 6h rolling Short Pool snapshot.
func (s *Server) handleGetShortPool(c *gin.Context) {
	c.JSON(http.StatusOK, market.GetShortPoolSnapshot())
}

// handleRefreshShortPool triggers an immediate Short Pool scan (with 30s cooldown protection).
func (s *Server) handleRefreshShortPool(c *gin.Context) {
	c.JSON(http.StatusOK, market.RefreshShortPoolNow())
}

