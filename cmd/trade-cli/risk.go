package main

import (
	"encoding/json"
	"fmt"
	"math"
	"nofx/market"
	tradertypes "nofx/trader/types"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// RiskConfig defines user-confirmed hard risk guardrails enforced in Go before order execution.
type RiskConfig struct {
	Exchange             string   `json:"exchange"`
	CrossMargin          bool     `json:"cross_margin"`
	MaxLeverage          int      `json:"max_leverage"`
	MinPositionUSD       float64  `json:"min_position_usd"`
	MaxPositionUSD       float64  `json:"max_position_usd"`
	MaxRiskPerTradeUSD   float64  `json:"max_risk_per_trade_usd"`
	MaxPositions         int      `json:"max_positions"`
	AllowDuplicateSymbol bool     `json:"allow_duplicate_symbol"`
	AllowedSymbols       []string `json:"allowed_symbols,omitempty"`
}

// ActivePos summarizes an open exchange position for validation and close/update-sl routing.
type ActivePos struct {
	Symbol        string  `json:"symbol"`
	Side          string  `json:"side"` // "long" or "short"
	Quantity      float64 `json:"quantity"`
	EntryPrice    float64 `json:"entry_price"`
	MarkPrice     float64 `json:"mark_price"`
	UnrealizedPnL float64 `json:"unrealized_pnl"`
	Leverage      float64 `json:"leverage"`
}

// OpenRequest captures validated inputs for opening a position.
type OpenRequest struct {
	Symbol     string
	Side       string // "long" or "short"
	Notional   float64
	RiskUSD    float64
	Leverage   int
	StopLoss   float64
	TakeProfit float64
}

// OpenPlan holds computed sizing and risk metrics ready for dry-run preview or execution.
type OpenPlan struct {
	Symbol          string  `json:"symbol"`
	Side            string  `json:"side"`
	MarkPrice       float64 `json:"mark_price"`
	NotionalUSD     float64 `json:"notional_usd"`
	MarginUSD       float64 `json:"margin_usd"`
	Quantity        float64 `json:"quantity"`
	Leverage        int     `json:"leverage"`
	StopLoss        float64 `json:"stop_loss"`
	TakeProfit      float64 `json:"take_profit,omitempty"`
	StopDistancePct float64 `json:"stop_distance_pct"`
	EstRiskUSD      float64 `json:"est_risk_usd"`
	RiskRewardRatio float64 `json:"risk_reward_ratio,omitempty"`
}

func defaultRiskFilePath() string {
	if p := strings.TrimSpace(os.Getenv("BUNNY_RISK_FILE")); p != "" {
		return p
	}
	home, err := os.UserHomeDir()
	if err != nil || home == "" {
		return "risk.json"
	}
	return filepath.Join(home, ".bunny-trade", "risk.json")
}

func loadRiskConfig(path string) (*RiskConfig, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, fmt.Errorf("risk config not found at %s — ask the user to confirm their limits and run `bunny-trade init-risk ...` first", path)
		}
		return nil, fmt.Errorf("failed to read risk config %s: %w", path, err)
	}
	var cfg RiskConfig
	if err := json.Unmarshal(raw, &cfg); err != nil {
		return nil, fmt.Errorf("invalid JSON in risk config %s: %w", path, err)
	}
	if err := validateRiskConfig(&cfg); err != nil {
		return nil, fmt.Errorf("invalid risk config %s: %w", path, err)
	}
	return &cfg, nil
}

func validateRiskConfig(cfg *RiskConfig) error {
	if cfg == nil {
		return fmt.Errorf("nil risk config")
	}
	cfg.Exchange = strings.ToLower(strings.TrimSpace(cfg.Exchange))
	switch cfg.Exchange {
	case "binance", "okx", "gate":
	default:
		return fmt.Errorf("unsupported exchange %q (allowed: binance, okx, gate)", cfg.Exchange)
	}
	if cfg.MaxLeverage < 1 {
		return fmt.Errorf("max_leverage must be >= 1")
	}
	if cfg.MinPositionUSD <= 0 {
		cfg.MinPositionUSD = 12
	}
	if cfg.MaxPositionUSD <= 0 || cfg.MaxPositionUSD < cfg.MinPositionUSD {
		return fmt.Errorf("max_position_usd (%.2f) must be > 0 and >= min_position_usd (%.2f)", cfg.MaxPositionUSD, cfg.MinPositionUSD)
	}
	if cfg.MaxPositions < 1 {
		return fmt.Errorf("max_positions must be >= 1")
	}
	for i, s := range cfg.AllowedSymbols {
		cfg.AllowedSymbols[i] = market.Normalize(s)
	}
	return nil
}

func writeRiskConfig(path string, cfg *RiskConfig) error {
	if err := validateRiskConfig(cfg); err != nil {
		return err
	}
	if dir := filepath.Dir(path); dir != "" && dir != "." {
		if err := os.MkdirAll(dir, 0700); err != nil {
			return fmt.Errorf("failed to create config dir %s: %w", dir, err)
		}
	}
	data, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')
	return os.WriteFile(path, data, 0600)
}

func parseActivePositions(raw []map[string]interface{}) []ActivePos {
	out := make([]ActivePos, 0, len(raw))
	for _, pos := range raw {
		symStr, _ := pos["symbol"].(string)
		sym := market.Normalize(symStr)
		if sym == "" {
			continue
		}
		amt := toFloat(pos["positionAmt"])
		if amt < 0 {
			amt = -amt
		}
		if amt == 0 {
			continue
		}
		side, _ := pos["side"].(string)
		side = strings.ToLower(strings.TrimSpace(side))
		if side == "" {
			if toFloat(pos["positionAmt"]) < 0 {
				side = "short"
			} else {
				side = "long"
			}
		}
		out = append(out, ActivePos{
			Symbol:        sym,
			Side:          side,
			Quantity:      amt,
			EntryPrice:    toFloat(pos["entryPrice"]),
			MarkPrice:     toFloat(pos["markPrice"]),
			UnrealizedPnL: toFloat(pos["unRealizedProfit"]),
			Leverage:      toFloat(pos["leverage"]),
		})
	}
	return out
}

func toFloat(v interface{}) float64 {
	switch x := v.(type) {
	case float64:
		return x
	case float32:
		return float64(x)
	case int:
		return float64(x)
	case int64:
		return float64(x)
	default:
		return 0
	}
}

func validateOpenPlan(req OpenRequest, cfg *RiskConfig, markPrice float64, activePositions []ActivePos) (*OpenPlan, error) {
	if cfg == nil {
		return nil, fmt.Errorf("risk config is required")
	}
	symbol := market.Normalize(req.Symbol)
	if symbol == "" {
		return nil, fmt.Errorf("symbol is required")
	}
	if len(cfg.AllowedSymbols) > 0 {
		allowed := false
		for _, s := range cfg.AllowedSymbols {
			if s == symbol {
				allowed = true
				break
			}
		}
		if !allowed {
			return nil, fmt.Errorf("symbol %s is not in allowed_symbols whitelist (%v)", symbol, cfg.AllowedSymbols)
		}
	}

	side := strings.ToLower(strings.TrimSpace(req.Side))
	if side != "long" && side != "short" {
		return nil, fmt.Errorf("side must be 'long' or 'short', got %q", req.Side)
	}
	if markPrice <= 0 {
		return nil, fmt.Errorf("invalid mark price %.6f for %s", markPrice, symbol)
	}

	// Mandatory protective stop-loss.
	if req.StopLoss <= 0 {
		return nil, fmt.Errorf("stop_loss (--sl) is mandatory when opening a position")
	}
	if side == "long" && req.StopLoss >= markPrice {
		return nil, fmt.Errorf("long stop_loss (%.4f) must be below current price (%.4f)", req.StopLoss, markPrice)
	}
	if side == "short" && req.StopLoss <= markPrice {
		return nil, fmt.Errorf("short stop_loss (%.4f) must be above current price (%.4f)", req.StopLoss, markPrice)
	}
	if req.TakeProfit > 0 {
		if side == "long" && req.TakeProfit <= markPrice {
			return nil, fmt.Errorf("long take_profit (%.4f) must be above current price (%.4f)", req.TakeProfit, markPrice)
		}
		if side == "short" && req.TakeProfit >= markPrice {
			return nil, fmt.Errorf("short take_profit (%.4f) must be below current price (%.4f)", req.TakeProfit, markPrice)
		}
	}

	// Sizing: exactly one of --usd or --risk-usd must be specified.
	if req.Notional > 0 && req.RiskUSD > 0 {
		return nil, fmt.Errorf("specify either --usd or --risk-usd, not both")
	}
	if req.Notional <= 0 && req.RiskUSD <= 0 {
		return nil, fmt.Errorf("position size required: specify either --usd or --risk-usd")
	}

	stopDist := math.Abs(markPrice - req.StopLoss)
	stopDistPct := (stopDist / markPrice) * 100

	notional := req.Notional
	if req.RiskUSD > 0 {
		notional = req.RiskUSD / (stopDist / markPrice)
	}

	if req.Leverage < 1 || req.Leverage > cfg.MaxLeverage {
		return nil, fmt.Errorf("leverage %dx violates risk limit [1x, %dx]", req.Leverage, cfg.MaxLeverage)
	}
	if notional < cfg.MinPositionUSD || notional > cfg.MaxPositionUSD {
		return nil, fmt.Errorf("notional %.2f USDT violates position limit [%.2f, %.2f] USDT", notional, cfg.MinPositionUSD, cfg.MaxPositionUSD)
	}

	estRiskUSD := notional * (stopDist / markPrice)
	if cfg.MaxRiskPerTradeUSD > 0 && estRiskUSD > cfg.MaxRiskPerTradeUSD+1e-6 {
		return nil, fmt.Errorf("estimated risk %.2f USDT exceeds max_risk_per_trade_usd %.2f USDT", estRiskUSD, cfg.MaxRiskPerTradeUSD)
	}

	if len(activePositions) >= cfg.MaxPositions {
		return nil, fmt.Errorf("max_positions limit reached (%d/%d active positions)", len(activePositions), cfg.MaxPositions)
	}
	if !cfg.AllowDuplicateSymbol {
		for _, p := range activePositions {
			if p.Symbol == symbol {
				return nil, fmt.Errorf("active %s position already exists on %s (allow_duplicate_symbol is false)", p.Side, symbol)
			}
		}
	}

	var rrRatio float64
	if req.TakeProfit > 0 && stopDist > 0 {
		rewardDist := math.Abs(req.TakeProfit - markPrice)
		rrRatio = rewardDist / stopDist
	}

	return &OpenPlan{
		Symbol:          symbol,
		Side:            side,
		MarkPrice:       markPrice,
		NotionalUSD:     notional,
		MarginUSD:       notional / float64(req.Leverage),
		Quantity:        notional / markPrice,
		Leverage:        req.Leverage,
		StopLoss:        req.StopLoss,
		TakeProfit:      req.TakeProfit,
		StopDistancePct: stopDistPct,
		EstRiskUSD:      estRiskUSD,
		RiskRewardRatio: rrRatio,
	}, nil
}

func setStopLossWithRetry(tr tradertypes.Trader, symbol, posSide string, qty, stopPrice float64) error {
	var lastErr error
	for attempt := 0; attempt < 3; attempt++ {
		if err := tr.SetStopLoss(symbol, posSide, qty, stopPrice); err == nil {
			return nil
		} else {
			lastErr = err
		}
		if attempt < 2 {
			time.Sleep(300 * time.Millisecond)
		}
	}
	return lastErr
}

func emergencyClosePosition(tr tradertypes.Trader, symbol, side string, slErr error) error {
	var closeErr error
	if side == "long" {
		_, closeErr = tr.CloseLong(symbol, 0)
	} else {
		_, closeErr = tr.CloseShort(symbol, 0)
	}
	_ = tr.CancelAllOrders(symbol)
	if closeErr != nil {
		return fmt.Errorf("CRITICAL: mandatory stop-loss failed (%v) AND emergency close failed (%v) for %s %s — check exchange immediately", slErr, closeErr, symbol, side)
	}
	return fmt.Errorf("mandatory stop-loss failed (%v); executed emergency close for %s %s so position was not left unprotected", slErr, symbol, side)
}

func executeOpen(tr tradertypes.Trader, cfg *RiskConfig, plan *OpenPlan) (map[string]any, error) {
	if err := tr.SetMarginMode(plan.Symbol, cfg.CrossMargin); err != nil {
		// Margin mode may already match on exchange; continue safely.
	}

	var (
		order map[string]interface{}
		err   error
	)
	if plan.Side == "long" {
		order, err = tr.OpenLong(plan.Symbol, plan.Quantity, plan.Leverage)
	} else {
		order, err = tr.OpenShort(plan.Symbol, plan.Quantity, plan.Leverage)
	}
	if err != nil {
		return nil, fmt.Errorf("open %s %s failed: %w", plan.Symbol, plan.Side, err)
	}

	posSide := strings.ToUpper(plan.Side)
	if slErr := setStopLossWithRetry(tr, plan.Symbol, posSide, plan.Quantity, plan.StopLoss); slErr != nil {
		return nil, emergencyClosePosition(tr, plan.Symbol, plan.Side, slErr)
	}

	result := map[string]any{
		"status":         "opened",
		"plan":           plan,
		"order":          order,
		"stop_loss_set":  true,
		"take_profit_set": false,
	}

	if plan.TakeProfit > 0 {
		if tpErr := tr.SetTakeProfit(plan.Symbol, posSide, plan.Quantity, plan.TakeProfit); tpErr != nil {
			result["warning"] = fmt.Sprintf("position opened with active stop-loss, but take-profit failed: %v", tpErr)
		} else {
			result["take_profit_set"] = true
		}
	}

	return result, nil
}

func findProtectionPrices(orders []tradertypes.OpenOrder, side string) (sl, tp float64) {
	isLong := strings.EqualFold(side, "long")
	for _, o := range orders {
		if o.StopPrice <= 0 {
			continue
		}
		if ps := strings.ToUpper(o.PositionSide); ps != "" && ps != "BOTH" && !strings.EqualFold(ps, side) {
			continue
		}
		t := strings.ToUpper(o.Type)
		switch {
		case strings.Contains(t, "TAKE_PROFIT"):
			if tp == 0 || (isLong && o.StopPrice < tp) || (!isLong && o.StopPrice > tp) {
				tp = o.StopPrice
			}
		case strings.Contains(t, "STOP"):
			if sl == 0 || (isLong && o.StopPrice > sl) || (!isLong && o.StopPrice < sl) {
				sl = o.StopPrice
			}
		}
	}
	return sl, tp
}

// UpdateSLPlan represents validated protection updates prior to execution.
type UpdateSLPlan struct {
	Symbol     string  `json:"symbol"`
	Side       string  `json:"side"`
	Quantity   float64 `json:"quantity"`
	MarkPrice  float64 `json:"mark_price"`
	OldSL      float64 `json:"old_sl"`
	OldTP      float64 `json:"old_tp"`
	NewSL      float64 `json:"new_sl,omitempty"`
	NewTP      float64 `json:"new_tp,omitempty"`
	AllowWiden bool    `json:"allow_widen"`
}

func prepareUpdateSL(tr tradertypes.Trader, symbol string, newSL, newTP float64, allowWiden bool) (*UpdateSLPlan, error) {
	symbol = market.Normalize(symbol)
	if symbol == "" {
		return nil, fmt.Errorf("symbol is required")
	}
	if newSL <= 0 && newTP <= 0 {
		return nil, fmt.Errorf("specify --sl and/or --tp to update")
	}

	rawPos, err := tr.GetPositions()
	if err != nil {
		return nil, fmt.Errorf("failed to fetch positions: %w", err)
	}
	var target *ActivePos
	for _, p := range parseActivePositions(rawPos) {
		if p.Symbol == symbol {
			cp := p
			target = &cp
			break
		}
	}
	if target == nil {
		return nil, fmt.Errorf("no open position found for %s", symbol)
	}

	markPrice := target.MarkPrice
	if markPrice <= 0 {
		if mp, err := tr.GetMarketPrice(symbol); err == nil {
			markPrice = mp
		}
	}

	orders, err := tr.GetOpenOrders(symbol)
	if err != nil {
		return nil, fmt.Errorf("cannot read current protection orders: %w", err)
	}
	oldSL, oldTP := findProtectionPrices(orders, target.Side)

	if newSL > 0 {
		if markPrice > 0 {
			if target.Side == "long" && newSL >= markPrice {
				return nil, fmt.Errorf("long stop_loss (%.4f) must be below current price (%.4f)", newSL, markPrice)
			}
			if target.Side == "short" && newSL <= markPrice {
				return nil, fmt.Errorf("short stop_loss (%.4f) must be above current price (%.4f)", newSL, markPrice)
			}
		}
		if !allowWiden && oldSL > 0 {
			if target.Side == "long" && newSL < oldSL {
				return nil, fmt.Errorf("tighten-only guard: long SL %.4f cannot move below existing SL %.4f (pass --allow-widen to override)", newSL, oldSL)
			}
			if target.Side == "short" && newSL > oldSL {
				return nil, fmt.Errorf("tighten-only guard: short SL %.4f cannot move above existing SL %.4f (pass --allow-widen to override)", newSL, oldSL)
			}
		}
	}

	if newTP > 0 && markPrice > 0 {
		if target.Side == "long" && newTP <= markPrice {
			return nil, fmt.Errorf("long take_profit (%.4f) must be above current price (%.4f)", newTP, markPrice)
		}
		if target.Side == "short" && newTP >= markPrice {
			return nil, fmt.Errorf("short take_profit (%.4f) must be below current price (%.4f)", newTP, markPrice)
		}
	}

	return &UpdateSLPlan{
		Symbol:     symbol,
		Side:       target.Side,
		Quantity:   target.Quantity,
		MarkPrice:  markPrice,
		OldSL:      oldSL,
		OldTP:      oldTP,
		NewSL:      newSL,
		NewTP:      newTP,
		AllowWiden: allowWiden,
	}, nil
}

func executeUpdateSL(tr tradertypes.Trader, plan *UpdateSLPlan) (map[string]any, error) {
	posSide := strings.ToUpper(plan.Side)

	if plan.NewSL > 0 {
		if err := tr.CancelStopLossOrders(plan.Symbol); err != nil {
			return nil, fmt.Errorf("failed to cancel existing stop-loss (position still protected at old SL): %w", err)
		}
		if slErr := setStopLossWithRetry(tr, plan.Symbol, posSide, plan.Quantity, plan.NewSL); slErr != nil {
			// Restore previous SL before giving up.
			if plan.OldSL > 0 {
				if restErr := setStopLossWithRetry(tr, plan.Symbol, posSide, plan.Quantity, plan.OldSL); restErr == nil {
					return nil, fmt.Errorf("new stop-loss failed (%v); restored previous SL %.4f", slErr, plan.OldSL)
				}
			}
			return nil, emergencyClosePosition(tr, plan.Symbol, plan.Side, slErr)
		}
	}

	if plan.NewTP > 0 {
		if err := tr.CancelTakeProfitOrders(plan.Symbol); err != nil {
			return nil, fmt.Errorf("failed to cancel existing take-profit: %w", err)
		}
		if err := tr.SetTakeProfit(plan.Symbol, posSide, plan.Quantity, plan.NewTP); err != nil {
			return nil, fmt.Errorf("failed to set new take-profit %.4f: %w", plan.NewTP, err)
		}
	}

	return map[string]any{
		"status": "updated",
		"plan":   plan,
	}, nil
}
