package bitget

import (
	"bunnytrade/logger"
	"bunnytrade/trader/types"
	"bytes"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Bitget API endpoints (V2)
const (
	bitgetBaseURL          = "https://api.bitget.com"
	bitgetAccountPath      = "/api/v2/mix/account/accounts"
	bitgetPositionPath     = "/api/v2/mix/position/all-position"
	bitgetOrderPath        = "/api/v2/mix/order/place-order"
	bitgetPlaceTPSLPath    = "/api/v2/mix/order/place-tpsl-order"
	bitgetPlanPendingPath  = "/api/v2/mix/order/orders-plan-pending"
	bitgetCancelPlanPath   = "/api/v2/mix/order/cancel-plan-order"
	bitgetLeveragePath     = "/api/v2/mix/account/set-leverage"
	bitgetTickerPath       = "/api/v2/mix/market/ticker"
	bitgetContractsPath    = "/api/v2/mix/market/contracts"
	bitgetCancelOrderPath  = "/api/v2/mix/order/cancel-order"
	bitgetPendingPath      = "/api/v2/mix/order/orders-pending"
	bitgetHistoryPath      = "/api/v2/mix/order/orders-history"
	bitgetMarginModePath   = "/api/v2/mix/account/set-margin-mode"
	bitgetPositionModePath = "/api/v2/mix/account/set-position-mode"
)

// BitgetTrader Bitget futures trader
type BitgetTrader struct {
	apiKey     string
	secretKey  string
	passphrase string
	baseURL    string // defaults to bitgetBaseURL when empty

	// HTTP client
	httpClient *http.Client

	// Position mode tracking (true = hedge_mode, false = one_way_mode)
	posModeMu   sync.RWMutex
	isHedgeMode bool

	// Margin mode cache per symbol ("crossed" or "isolated", defaults to "crossed")
	marginModeMu sync.RWMutex
	marginModes  map[string]string

	// Balance cache
	cachedBalance     map[string]interface{}
	balanceCacheTime  time.Time
	balanceCacheMutex sync.RWMutex

	// Positions cache
	cachedPositions     []map[string]interface{}
	positionsCacheTime  time.Time
	positionsCacheMutex sync.RWMutex

	// Contract info cache
	contractsCache      map[string]*BitgetContract
	contractsCacheTime  time.Time
	contractsCacheMutex sync.RWMutex

	// Cache duration
	cacheDuration time.Duration
}

// BitgetContract Bitget contract info
type BitgetContract struct {
	Symbol         string  // Symbol name
	BaseCoin       string  // Base coin
	QuoteCoin      string  // Quote coin
	MinTradeNum    float64 // Minimum trade amount
	MaxTradeNum    float64 // Maximum trade amount
	SizeMultiplier float64 // Contract size multiplier
	PricePlace     int     // Price decimal places
	PriceEndStep   int     // Minimum tick step in units of 10^-PricePlace
	VolumePlace    int     // Volume decimal places
}

func (t *BitgetTrader) getHedgeMode() bool {
	t.posModeMu.RLock()
	defer t.posModeMu.RUnlock()
	return t.isHedgeMode
}

func (t *BitgetTrader) setHedgeMode(v bool) {
	t.posModeMu.Lock()
	t.isHedgeMode = v
	t.posModeMu.Unlock()
}

func (t *BitgetTrader) getMarginMode(symbol string) string {
	symbol = t.convertSymbol(symbol)
	t.marginModeMu.RLock()
	defer t.marginModeMu.RUnlock()
	if t.marginModes != nil {
		if mode, ok := t.marginModes[symbol]; ok && (mode == "crossed" || mode == "isolated") {
			return mode
		}
	}
	return "crossed"
}

func (t *BitgetTrader) setMarginModeCache(symbol, mode string) {
	if mode != "crossed" && mode != "isolated" {
		return
	}
	symbol = t.convertSymbol(symbol)
	t.marginModeMu.Lock()
	if t.marginModes == nil {
		t.marginModes = make(map[string]string)
	}
	t.marginModes[symbol] = mode
	t.marginModeMu.Unlock()
}

// BitgetResponse Bitget API response
type BitgetResponse struct {
	Code        string          `json:"code"`
	Msg         string          `json:"msg"`
	Data        json.RawMessage `json:"data"`
	RequestTime int64           `json:"requestTime"`
}

// NewBitgetTrader creates a Bitget trader
func NewBitgetTrader(apiKey, secretKey, passphrase string) *BitgetTrader {
	httpClient := &http.Client{
		Timeout:   30 * time.Second,
		Transport: http.DefaultTransport,
	}

	trader := &BitgetTrader{
		apiKey:         apiKey,
		secretKey:      secretKey,
		passphrase:     passphrase,
		httpClient:     httpClient,
		cacheDuration:  15 * time.Second,
		contractsCache: make(map[string]*BitgetContract),
		marginModes:    make(map[string]string),
	}

	// Set one-way position mode (net mode)
	if err := trader.setPositionMode(); err != nil {
		logger.Infof("⚠️ Failed to set Bitget position mode: %v (ignore if already set)", err)
	}

	logger.Infof("🟢 [Bitget] Trader initialized")

	return trader
}

// setPositionMode sets one-way position mode
func (t *BitgetTrader) setPositionMode() error {
	body := map[string]interface{}{
		"productType": "USDT-FUTURES",
		"posMode":     "one_way_mode",
	}

	_, err := t.doRequest("POST", bitgetPositionModePath, body)
	if err != nil {
		if strings.Contains(err.Error(), "same") || strings.Contains(err.Error(), "already") {
			return nil
		}
		return err
	}

	logger.Infof("  ✓ Bitget account switched to one-way position mode")
	return nil
}

// sign generates Bitget API signature
func (t *BitgetTrader) sign(timestamp, method, requestPath, body string) string {
	// Signature = BASE64(HMAC_SHA256(timestamp + method + requestPath + body, secretKey))
	preHash := timestamp + method + requestPath + body
	h := hmac.New(sha256.New, []byte(t.secretKey))
	h.Write([]byte(preHash))
	return base64.StdEncoding.EncodeToString(h.Sum(nil))
}

// doRequest executes HTTP request
func (t *BitgetTrader) doRequest(method, path string, body interface{}) ([]byte, error) {
	var bodyBytes []byte
	var err error
	var queryString string

	if body != nil {
		if method == "GET" {
			// For GET requests, body is query parameters
			if params, ok := body.(map[string]interface{}); ok {
				var parts []string
				for k, v := range params {
					parts = append(parts, fmt.Sprintf("%s=%v", k, v))
				}
				queryString = strings.Join(parts, "&")
				if queryString != "" {
					path = path + "?" + queryString
				}
			}
		} else {
			bodyBytes, err = json.Marshal(body)
			if err != nil {
				return nil, fmt.Errorf("failed to serialize request body: %w", err)
			}
		}
	}

	timestamp := fmt.Sprintf("%d", time.Now().UnixMilli())

	// Signature includes body for POST, nothing for GET (query is in path)
	signBody := ""
	if method != "GET" && bodyBytes != nil {
		signBody = string(bodyBytes)
	}
	signature := t.sign(timestamp, method, path, signBody)

	baseURL := t.baseURL
	if baseURL == "" {
		baseURL = bitgetBaseURL
	}
	url := baseURL + path
	req, err := http.NewRequest(method, url, bytes.NewReader(bodyBytes))
	if err != nil {
		return nil, fmt.Errorf("failed to create request: %w", err)
	}

	req.Header.Set("ACCESS-KEY", t.apiKey)
	req.Header.Set("ACCESS-SIGN", signature)
	req.Header.Set("ACCESS-TIMESTAMP", timestamp)
	req.Header.Set("ACCESS-PASSPHRASE", t.passphrase)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("locale", "en-US")

	resp, err := t.httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("request failed: %w", err)
	}
	defer resp.Body.Close()

	respBody, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("failed to read response: %w", err)
	}

	var bitgetResp BitgetResponse
	if err := json.Unmarshal(respBody, &bitgetResp); err != nil {
		return nil, fmt.Errorf("failed to parse response: %w, body: %s", err, string(respBody))
	}

	if bitgetResp.Code != "00000" {
		return nil, fmt.Errorf("Bitget API error: code=%s, msg=%s", bitgetResp.Code, bitgetResp.Msg)
	}

	return bitgetResp.Data, nil
}

// convertSymbol converts generic symbol to Bitget format
// e.g., BTCUSDT -> BTCUSDT
func (t *BitgetTrader) convertSymbol(symbol string) string {
	// Bitget uses same format as input, just ensure uppercase
	return strings.ToUpper(symbol)
}

// GetBalance gets account balance
func (t *BitgetTrader) GetBalance() (map[string]interface{}, error) {
	// Check cache
	t.balanceCacheMutex.RLock()
	if t.cachedBalance != nil && time.Since(t.balanceCacheTime) < t.cacheDuration {
		t.balanceCacheMutex.RUnlock()
		return t.cachedBalance, nil
	}
	t.balanceCacheMutex.RUnlock()

	params := map[string]interface{}{
		"productType": "USDT-FUTURES",
	}

	data, err := t.doRequest("GET", bitgetAccountPath, params)
	if err != nil {
		return nil, fmt.Errorf("failed to get account balance: %w", err)
	}

	var accounts []struct {
		MarginCoin    string `json:"marginCoin"`
		Available     string `json:"available"`     // Available balance
		AccountEquity string `json:"accountEquity"` // Total equity
		UsdtEquity    string `json:"usdtEquity"`    // USDT equity
		UnrealizedPL  string `json:"unrealizedPL"`  // Unrealized P&L
	}

	if err := json.Unmarshal(data, &accounts); err != nil {
		return nil, fmt.Errorf("failed to parse balance data: %w, raw: %s", err, string(data))
	}

	var totalEquity, availableBalance, unrealizedPnL float64
	for _, acc := range accounts {
		if acc.MarginCoin == "USDT" {
			totalEquity, _ = strconv.ParseFloat(acc.AccountEquity, 64)
			availableBalance, _ = strconv.ParseFloat(acc.Available, 64)
			unrealizedPnL, _ = strconv.ParseFloat(acc.UnrealizedPL, 64)
			logger.Infof("✓ [Bitget] Balance: equity=%.2f, available=%.2f", totalEquity, availableBalance)
			break
		}
	}

	result := map[string]interface{}{
		"totalWalletBalance":    totalEquity - unrealizedPnL,
		"availableBalance":      availableBalance,
		"totalUnrealizedProfit": unrealizedPnL,
		"total_equity":          totalEquity,
	}

	// Update cache
	t.balanceCacheMutex.Lock()
	t.cachedBalance = result
	t.balanceCacheTime = time.Now()
	t.balanceCacheMutex.Unlock()

	return result, nil
}

// GetPositions gets all positions
func (t *BitgetTrader) GetPositions() ([]map[string]interface{}, error) {
	// Check cache
	t.positionsCacheMutex.RLock()
	if t.cachedPositions != nil && time.Since(t.positionsCacheTime) < t.cacheDuration {
		t.positionsCacheMutex.RUnlock()
		return t.cachedPositions, nil
	}
	t.positionsCacheMutex.RUnlock()

	params := map[string]interface{}{
		"productType": "USDT-FUTURES",
		"marginCoin":  "USDT",
	}

	data, err := t.doRequest("GET", bitgetPositionPath, params)
	if err != nil {
		return nil, fmt.Errorf("failed to get positions: %w", err)
	}

	var positions []struct {
		Symbol           string `json:"symbol"`
		HoldSide         string `json:"holdSide"`         // long, short
		PosMode          string `json:"posMode"`          // one_way_mode, hedge_mode
		MarginMode       string `json:"marginMode"`       // crossed, isolated
		OpenPriceAvg     string `json:"openPriceAvg"`     // Average entry price
		MarkPrice        string `json:"markPrice"`        // Mark price
		Total            string `json:"total"`            // Total position size
		Available        string `json:"available"`        // Available to close
		UnrealizedPL     string `json:"unrealizedPL"`     // Unrealized P&L
		Leverage         string `json:"leverage"`         // Leverage
		LiquidationPrice string `json:"liquidationPrice"` // Liquidation price
		MarginSize       string `json:"marginSize"`       // Position margin
		CTime            string `json:"cTime"`            // Create time
		UTime            string `json:"uTime"`            // Update time
	}

	if err := json.Unmarshal(data, &positions); err != nil {
		return nil, fmt.Errorf("failed to parse position data: %w", err)
	}

	var result []map[string]interface{}
	for _, pos := range positions {
		if pos.PosMode == "hedge_mode" {
			t.setHedgeMode(true)
		} else if pos.PosMode == "one_way_mode" {
			t.setHedgeMode(false)
		}
		if pos.MarginMode != "" {
			t.setMarginModeCache(pos.Symbol, pos.MarginMode)
		}
		total, _ := strconv.ParseFloat(pos.Total, 64)
		if total == 0 {
			continue
		}

		entryPrice, _ := strconv.ParseFloat(pos.OpenPriceAvg, 64)
		markPrice, _ := strconv.ParseFloat(pos.MarkPrice, 64)
		unrealizedPnL, _ := strconv.ParseFloat(pos.UnrealizedPL, 64)
		leverage, _ := strconv.ParseFloat(pos.Leverage, 64)
		liqPrice, _ := strconv.ParseFloat(pos.LiquidationPrice, 64)
		cTime, _ := strconv.ParseInt(pos.CTime, 10, 64)
		uTime, _ := strconv.ParseInt(pos.UTime, 10, 64)

		// Normalize side
		side := "long"
		if pos.HoldSide == "short" {
			side = "short"
		}

		posMap := map[string]interface{}{
			"symbol":           pos.Symbol,
			"positionAmt":      total,
			"entryPrice":       entryPrice,
			"markPrice":        markPrice,
			"unRealizedProfit": unrealizedPnL,
			"leverage":         leverage,
			"liquidationPrice": liqPrice,
			"side":             side,
			"createdTime":      cTime,
			"updatedTime":      uTime,
		}
		result = append(result, posMap)
	}

	// Update cache
	t.positionsCacheMutex.Lock()
	t.cachedPositions = result
	t.positionsCacheTime = time.Now()
	t.positionsCacheMutex.Unlock()

	return result, nil
}

// getContract gets contract info
func (t *BitgetTrader) getContract(symbol string) (*BitgetContract, error) {
	symbol = t.convertSymbol(symbol)

	// Check cache
	t.contractsCacheMutex.RLock()
	if contract, ok := t.contractsCache[symbol]; ok && time.Since(t.contractsCacheTime) < 5*time.Minute {
		t.contractsCacheMutex.RUnlock()
		return contract, nil
	}
	t.contractsCacheMutex.RUnlock()

	params := map[string]interface{}{
		"productType": "USDT-FUTURES",
		"symbol":      symbol,
	}

	data, err := t.doRequest("GET", bitgetContractsPath, params)
	if err != nil {
		return nil, err
	}

	var contracts []struct {
		Symbol         string `json:"symbol"`
		BaseCoin       string `json:"baseCoin"`
		QuoteCoin      string `json:"quoteCoin"`
		MinTradeNum    string `json:"minTradeNum"`
		MaxTradeNum    string `json:"maxTradeNum"`
		SizeMultiplier string `json:"sizeMultiplier"`
		PricePlace     string `json:"pricePlace"`
		PriceEndStep   string `json:"priceEndStep"`
		VolumePlace    string `json:"volumePlace"`
	}

	if err := json.Unmarshal(data, &contracts); err != nil {
		return nil, err
	}

	// Find matching contract
	for _, c := range contracts {
		if c.Symbol == symbol {
			minTrade, _ := strconv.ParseFloat(c.MinTradeNum, 64)
			maxTrade, _ := strconv.ParseFloat(c.MaxTradeNum, 64)
			sizeMult, _ := strconv.ParseFloat(c.SizeMultiplier, 64)
			pricePlace, _ := strconv.Atoi(c.PricePlace)
			priceEndStep, _ := strconv.Atoi(c.PriceEndStep)
			if priceEndStep <= 0 {
				priceEndStep = 1
			}
			volumePlace, _ := strconv.Atoi(c.VolumePlace)

			contract := &BitgetContract{
				Symbol:         c.Symbol,
				BaseCoin:       c.BaseCoin,
				QuoteCoin:      c.QuoteCoin,
				MinTradeNum:    minTrade,
				MaxTradeNum:    maxTrade,
				SizeMultiplier: sizeMult,
				PricePlace:     pricePlace,
				PriceEndStep:   priceEndStep,
				VolumePlace:    volumePlace,
			}

			// Update cache
			t.contractsCacheMutex.Lock()
			t.contractsCache[symbol] = contract
			t.contractsCacheTime = time.Now()
			t.contractsCacheMutex.Unlock()

			return contract, nil
		}
	}

	return nil, fmt.Errorf("contract info not found: %s", symbol)
}

// SetMarginMode sets margin mode
func (t *BitgetTrader) SetMarginMode(symbol string, isCrossMargin bool) error {
	symbol = t.convertSymbol(symbol)

	marginMode := "isolated"
	if isCrossMargin {
		marginMode = "crossed"
	}

	body := map[string]interface{}{
		"symbol":      symbol,
		"productType": "USDT-FUTURES",
		"marginCoin":  "USDT",
		"marginMode":  marginMode,
	}

	_, err := t.doRequest("POST", bitgetMarginModePath, body)
	if err != nil {
		if strings.Contains(err.Error(), "same") || strings.Contains(err.Error(), "already") {
			t.setMarginModeCache(symbol, marginMode)
			return nil
		}
		if strings.Contains(err.Error(), "position") {
			logger.Infof("  ⚠️ %s has positions, cannot change margin mode", symbol)
			return nil
		}
		return err
	}

	t.setMarginModeCache(symbol, marginMode)
	logger.Infof("  ✓ %s margin mode set to %s", symbol, marginMode)
	return nil
}

// SetLeverage sets leverage
func (t *BitgetTrader) SetLeverage(symbol string, leverage int) error {
	symbol = t.convertSymbol(symbol)

	body := map[string]interface{}{
		"symbol":      symbol,
		"productType": "USDT-FUTURES",
		"marginCoin":  "USDT",
		"leverage":    fmt.Sprintf("%d", leverage),
	}

	_, err := t.doRequest("POST", bitgetLeveragePath, body)
	if err != nil {
		if strings.Contains(err.Error(), "same") {
			return nil
		}
		logger.Infof("  ⚠️ Failed to set %s leverage: %v", symbol, err)
		return err
	}

	logger.Infof("  ✓ %s leverage set to %dx", symbol, leverage)
	return nil
}

// OpenLong opens long position
func (t *BitgetTrader) OpenLong(symbol string, quantity float64, leverage int) (map[string]interface{}, error) {
	symbol = t.convertSymbol(symbol)

	// Cancel old orders first
	t.CancelAllOrders(symbol)

	// Set leverage
	if err := t.SetLeverage(symbol, leverage); err != nil {
		logger.Infof("  ⚠️ Failed to set leverage: %v", err)
	}

	// Format quantity
	qtyStr, err := t.FormatQuantity(symbol, quantity)
	if err != nil {
		return nil, err
	}

	body := map[string]interface{}{
		"symbol":      symbol,
		"productType": "USDT-FUTURES",
		"marginMode":  t.getMarginMode(symbol),
		"marginCoin":  "USDT",
		"side":        "buy",
		"orderType":   "market",
		"size":        qtyStr,
		"clientOid":   genBitgetClientOid(),
	}

	logger.Infof("  📊 Bitget OpenLong: symbol=%s, qty=%s, leverage=%d", symbol, qtyStr, leverage)

	data, err := t.doRequest("POST", bitgetOrderPath, body)
	if err != nil {
		return nil, fmt.Errorf("failed to open long position: %w", err)
	}

	var order struct {
		OrderId   string `json:"orderId"`
		ClientOid string `json:"clientOid"`
	}

	if err := json.Unmarshal(data, &order); err != nil {
		return nil, fmt.Errorf("failed to parse order response: %w", err)
	}

	// Clear cache
	t.clearCache()

	logger.Infof("✓ Bitget opened long position successfully: %s", symbol)

	return map[string]interface{}{
		"orderId": order.OrderId,
		"symbol":  symbol,
		"status":  "FILLED",
	}, nil
}

// OpenShort opens short position
func (t *BitgetTrader) OpenShort(symbol string, quantity float64, leverage int) (map[string]interface{}, error) {
	symbol = t.convertSymbol(symbol)

	// Cancel old orders first
	t.CancelAllOrders(symbol)

	// Set leverage
	if err := t.SetLeverage(symbol, leverage); err != nil {
		logger.Infof("  ⚠️ Failed to set leverage: %v", err)
	}

	// Format quantity
	qtyStr, err := t.FormatQuantity(symbol, quantity)
	if err != nil {
		return nil, err
	}

	body := map[string]interface{}{
		"symbol":      symbol,
		"productType": "USDT-FUTURES",
		"marginMode":  t.getMarginMode(symbol),
		"marginCoin":  "USDT",
		"side":        "sell",
		"orderType":   "market",
		"size":        qtyStr,
		"clientOid":   genBitgetClientOid(),
	}

	logger.Infof("  📊 Bitget OpenShort: symbol=%s, qty=%s, leverage=%d", symbol, qtyStr, leverage)

	data, err := t.doRequest("POST", bitgetOrderPath, body)
	if err != nil {
		return nil, fmt.Errorf("failed to open short position: %w", err)
	}

	var order struct {
		OrderId   string `json:"orderId"`
		ClientOid string `json:"clientOid"`
	}

	if err := json.Unmarshal(data, &order); err != nil {
		return nil, fmt.Errorf("failed to parse order response: %w", err)
	}

	// Clear cache
	t.clearCache()

	logger.Infof("✓ Bitget opened short position successfully: %s", symbol)

	return map[string]interface{}{
		"orderId": order.OrderId,
		"symbol":  symbol,
		"status":  "FILLED",
	}, nil
}

// CloseLong closes long position
func (t *BitgetTrader) CloseLong(symbol string, quantity float64) (map[string]interface{}, error) {
	symbol = t.convertSymbol(symbol)

	// If quantity is 0, get current position
	if quantity == 0 {
		t.InvalidatePositionCache()
		positions, err := t.GetPositions()
		if err != nil {
			return nil, err
		}
		for _, pos := range positions {
			if pos["symbol"] == symbol && pos["side"] == "long" {
				quantity = pos["positionAmt"].(float64)
				break
			}
		}
		if quantity == 0 {
			return nil, fmt.Errorf("long position not found for %s", symbol)
		}
	}

	// Format quantity
	qtyStr, err := t.FormatQuantity(symbol, quantity)
	if err != nil {
		return nil, err
	}

	body := map[string]interface{}{
		"symbol":      symbol,
		"productType": "USDT-FUTURES",
		"marginMode":  t.getMarginMode(symbol),
		"marginCoin":  "USDT",
		"side":        "sell",
		"orderType":   "market",
		"size":        qtyStr,
		"reduceOnly":  "YES",
		"clientOid":   genBitgetClientOid(),
	}

	logger.Infof("  📊 Bitget CloseLong: symbol=%s, qty=%s", symbol, qtyStr)

	data, err := t.doRequest("POST", bitgetOrderPath, body)
	if err != nil {
		return nil, fmt.Errorf("failed to close long position: %w", err)
	}

	var order struct {
		OrderId string `json:"orderId"`
	}

	if err := json.Unmarshal(data, &order); err != nil {
		return nil, err
	}

	// Clear cache and cancel leftover TP/SL protection orders
	t.clearCache()
	if cancelErr := t.CancelAllOrders(symbol); cancelErr != nil {
		logger.Warnf("  ⚠ [Bitget] Failed to cancel pending orders after close for %s: %v", symbol, cancelErr)
	}

	logger.Infof("✓ Bitget closed long position successfully: %s", symbol)

	return map[string]interface{}{
		"orderId": order.OrderId,
		"symbol":  symbol,
		"status":  "FILLED",
	}, nil
}

// CloseShort closes short position
func (t *BitgetTrader) CloseShort(symbol string, quantity float64) (map[string]interface{}, error) {
	symbol = t.convertSymbol(symbol)

	// If quantity is 0, get current position
	if quantity == 0 {
		t.InvalidatePositionCache()
		positions, err := t.GetPositions()
		if err != nil {
			return nil, err
		}
		for _, pos := range positions {
			if pos["symbol"] == symbol && pos["side"] == "short" {
				quantity = pos["positionAmt"].(float64)
				break
			}
		}
		if quantity == 0 {
			return nil, fmt.Errorf("short position not found for %s", symbol)
		}
	}

	// Ensure quantity is positive
	if quantity < 0 {
		quantity = -quantity
	}

	// Format quantity
	qtyStr, err := t.FormatQuantity(symbol, quantity)
	if err != nil {
		return nil, err
	}

	body := map[string]interface{}{
		"symbol":      symbol,
		"productType": "USDT-FUTURES",
		"marginMode":  t.getMarginMode(symbol),
		"marginCoin":  "USDT",
		"side":        "buy",
		"orderType":   "market",
		"size":        qtyStr,
		"reduceOnly":  "YES",
		"clientOid":   genBitgetClientOid(),
	}

	logger.Infof("  📊 Bitget CloseShort: symbol=%s, qty=%s", symbol, qtyStr)

	data, err := t.doRequest("POST", bitgetOrderPath, body)
	if err != nil {
		return nil, fmt.Errorf("failed to close short position: %w", err)
	}

	var order struct {
		OrderId string `json:"orderId"`
	}

	if err := json.Unmarshal(data, &order); err != nil {
		return nil, err
	}

	// Clear cache and cancel leftover TP/SL protection orders
	t.clearCache()
	if cancelErr := t.CancelAllOrders(symbol); cancelErr != nil {
		logger.Warnf("  ⚠ [Bitget] Failed to cancel pending orders after close for %s: %v", symbol, cancelErr)
	}

	logger.Infof("✓ Bitget closed short position successfully: %s", symbol)

	return map[string]interface{}{
		"orderId": order.OrderId,
		"symbol":  symbol,
		"status":  "FILLED",
	}, nil
}

// GetMarketPrice gets market price
func (t *BitgetTrader) GetMarketPrice(symbol string) (float64, error) {
	symbol = t.convertSymbol(symbol)

	params := map[string]interface{}{
		"symbol":      symbol,
		"productType": "USDT-FUTURES",
	}

	data, err := t.doRequest("GET", bitgetTickerPath, params)
	if err != nil {
		return 0, fmt.Errorf("failed to get price: %w", err)
	}

	var tickers []struct {
		LastPr string `json:"lastPr"`
	}

	if err := json.Unmarshal(data, &tickers); err != nil {
		return 0, err
	}

	if len(tickers) == 0 {
		return 0, fmt.Errorf("no price data received")
	}

	price, err := strconv.ParseFloat(tickers[0].LastPr, 64)
	if err != nil {
		return 0, err
	}

	return price, nil
}

func (t *BitgetTrader) priceTick(contract *BitgetContract) float64 {
	pricePlace := contract.PricePlace
	if pricePlace < 0 {
		pricePlace = 0
	}
	endStep := contract.PriceEndStep
	if endStep <= 0 {
		endStep = 1
	}
	return float64(endStep) / math.Pow10(pricePlace)
}

func (t *BitgetTrader) formatPrice(symbol string, price float64) string {
	contract, err := t.getContract(symbol)
	if err != nil || contract == nil {
		return strconv.FormatFloat(price, 'f', -1, 64)
	}
	tick := t.priceTick(contract)
	return types.FormatTickPrice(types.RoundToTick(price, tick), tick)
}

// NormalizeStopPrice aligns protective stops to Bitget price grid without loosening.
func (t *BitgetTrader) NormalizeStopPrice(symbol, positionSide string, price float64) float64 {
	contract, err := t.getContract(symbol)
	if err != nil || contract == nil {
		return price
	}
	return types.AlignStopPrice(positionSide, price, t.priceTick(contract))
}

func bitgetTPSLHoldSide(positionSide string, hedgeMode bool) string {
	isShort := strings.EqualFold(positionSide, "SHORT")
	if hedgeMode {
		if isShort {
			return "short"
		}
		return "long"
	}
	if isShort {
		return "sell"
	}
	return "buy"
}

func isBitgetHoldSideError(err error) bool {
	if err == nil {
		return false
	}
	msg := strings.ToLower(err.Error())
	for _, kw := range []string{"holdside", "posmode", "position mode", "one-way", "hedge", "40774", "40808"} {
		if strings.Contains(msg, kw) {
			return true
		}
	}
	return false
}

func (t *BitgetTrader) placeTPSLOrder(symbol, positionSide, planType string, triggerPrice float64) error {
	symbol = t.convertSymbol(symbol)
	priceStr := t.formatPrice(symbol, triggerPrice)
	hedgeMode := t.getHedgeMode()

	buildBody := func(holdSide string) map[string]interface{} {
		return map[string]interface{}{
			"planType":     planType,
			"symbol":       symbol,
			"productType":  "USDT-FUTURES",
			"marginCoin":   "USDT",
			"triggerPrice": priceStr,
			"triggerType":  "mark_price",
			"holdSide":     holdSide,
			"clientOid":    genBitgetClientOid(),
		}
	}

	holdSide := bitgetTPSLHoldSide(positionSide, hedgeMode)
	_, err := t.doRequest("POST", bitgetPlaceTPSLPath, buildBody(holdSide))
	if err != nil && isBitgetHoldSideError(err) {
		altHedge := !hedgeMode
		altHoldSide := bitgetTPSLHoldSide(positionSide, altHedge)
		if _, retryErr := t.doRequest("POST", bitgetPlaceTPSLPath, buildBody(altHoldSide)); retryErr == nil {
			t.setHedgeMode(altHedge)
			logger.Infof("  ✓ [Bitget] Auto-detected hedgeMode=%v for TPSL holdSide=%s (%s)", altHedge, altHoldSide, symbol)
			return nil
		}
	}
	return err
}

// SetStopLoss sets stop loss order using Bitget V2 place-tpsl-order
func (t *BitgetTrader) SetStopLoss(symbol string, positionSide string, quantity, stopPrice float64) error {
	stopPrice = t.NormalizeStopPrice(symbol, positionSide, stopPrice)
	if err := t.placeTPSLOrder(symbol, positionSide, "pos_loss", stopPrice); err != nil {
		return fmt.Errorf("failed to set stop loss: %w", err)
	}
	logger.Infof("  ✓ [Bitget] Stop loss set: %s @ %s", t.convertSymbol(symbol), t.formatPrice(symbol, stopPrice))
	return nil
}

// SetTakeProfit sets take profit order using Bitget V2 place-tpsl-order
func (t *BitgetTrader) SetTakeProfit(symbol string, positionSide string, quantity, takeProfitPrice float64) error {
	if err := t.placeTPSLOrder(symbol, positionSide, "pos_profit", takeProfitPrice); err != nil {
		return fmt.Errorf("failed to set take profit: %w", err)
	}
	logger.Infof("  ✓ [Bitget] Take profit set: %s @ %s", t.convertSymbol(symbol), t.formatPrice(symbol, takeProfitPrice))
	return nil
}

// SetStopLossClosePosition delegates to SetStopLoss: Bitget pos_loss plan orders
// always close the whole position regardless of quantity.
func (t *BitgetTrader) SetStopLossClosePosition(symbol string, positionSide string, stopPrice float64) error {
	return t.SetStopLoss(symbol, positionSide, 0, stopPrice)
}

// SupportsTrailingStop reports Bitget native moving_plan support.
func (t *BitgetTrader) SupportsTrailingStop() bool { return true }

func (t *BitgetTrader) closePositionQty(symbol, positionSide string) (float64, error) {
	positions, err := t.GetPositions()
	if err != nil {
		return 0, err
	}
	wantSide := strings.ToLower(positionSide)
	contractSymbol := t.convertSymbol(symbol)
	for _, p := range positions {
		sym, _ := p["symbol"].(string)
		side, _ := p["side"].(string)
		if !strings.EqualFold(sym, contractSymbol) || !strings.EqualFold(side, wantSide) {
			continue
		}
		if amt, ok := p["positionAmt"].(float64); ok && math.Abs(amt) > 0 {
			return math.Abs(amt), nil
		}
	}
	return 0, fmt.Errorf("no open position for %s %s", symbol, positionSide)
}

// SetTrailingStop places a Bitget moving_plan trailing stop.
// callbackRatio is a decimal fraction (0.01 = 1%); Bitget's rangeRate expects a percent number.
func (t *BitgetTrader) SetTrailingStop(symbol string, positionSide string, quantity, activationPrice, callbackRatio float64) error {
	if callbackRatio <= 0 {
		return fmt.Errorf("trailing stop callback ratio must be positive")
	}
	if activationPrice <= 0 {
		return fmt.Errorf("trailing stop activation price must be positive")
	}
	if quantity <= 0 {
		var err error
		quantity, err = t.closePositionQty(symbol, positionSide)
		if err != nil {
			return err
		}
	}
	sizeStr, err := t.FormatQuantity(symbol, quantity)
	if err != nil {
		return err
	}
	contractSymbol := t.convertSymbol(symbol)
	priceStr := t.formatPrice(symbol, activationPrice)
	hedgeMode := t.getHedgeMode()
	rangeRate := strconv.FormatFloat(callbackRatio*100, 'f', 4, 64)

	buildBody := func(holdSide string) map[string]interface{} {
		return map[string]interface{}{
			"planType":     "moving_plan",
			"symbol":       contractSymbol,
			"productType":  "USDT-FUTURES",
			"marginCoin":   "USDT",
			"triggerPrice": priceStr,
			"triggerType":  "fill_price",
			"holdSide":     holdSide,
			"size":         sizeStr,
			"rangeRate":    rangeRate,
			"clientOid":    genBitgetClientOid(),
		}
	}

	holdSide := bitgetTPSLHoldSide(positionSide, hedgeMode)
	_, err = t.doRequest("POST", bitgetPlaceTPSLPath, buildBody(holdSide))
	if err != nil && isBitgetHoldSideError(err) {
		altHedge := !hedgeMode
		altHoldSide := bitgetTPSLHoldSide(positionSide, altHedge)
		if _, retryErr := t.doRequest("POST", bitgetPlaceTPSLPath, buildBody(altHoldSide)); retryErr == nil {
			t.setHedgeMode(altHedge)
			logger.Infof("  ✓ [Bitget] Auto-detected hedgeMode=%v for moving_plan holdSide=%s (%s)", altHedge, altHoldSide, contractSymbol)
			return nil
		}
	}
	if err != nil {
		return fmt.Errorf("failed to set trailing stop: %w", err)
	}
	logger.Infof("  ✓ [Bitget] Trailing stop set: %s activation=%s callback=%.2f%%", contractSymbol, priceStr, callbackRatio*100)
	return nil
}

// GetTrailingStop returns the active moving_plan order for the side.
func (t *BitgetTrader) GetTrailingStop(symbol string, positionSide string) (*types.TrailingStopOrder, error) {
	params := map[string]interface{}{
		"productType": "USDT-FUTURES",
		"planType":    "moving_plan",
		"symbol":      t.convertSymbol(symbol),
	}
	data, err := t.doRequest("GET", bitgetPlanPendingPath, params)
	if err != nil {
		return nil, fmt.Errorf("failed to query trailing stop: %w", err)
	}
	var resp struct {
		EntrustedList []struct {
			OrderId      string `json:"orderId"`
			Symbol       string `json:"symbol"`
			HoldSide     string `json:"holdSide"`
			PosSide      string `json:"posSide"`
			PlanType     string `json:"planType"`
			TriggerPrice string `json:"triggerPrice"`
			RangeRate    string `json:"rangeRate"`
			Size         string `json:"size"`
			PlanStatus   string `json:"planStatus"`
		} `json:"entrustedList"`
	}
	if err := json.Unmarshal(data, &resp); err != nil {
		return nil, fmt.Errorf("failed to parse trailing stop response: %w", err)
	}
	want := strings.ToUpper(positionSide)
	hedgeMode := t.getHedgeMode()
	for _, o := range resp.EntrustedList {
		if o.PlanType != "" && o.PlanType != "moving_plan" {
			continue
		}
		orderSide := normalizeBitgetPositionSide(o.HoldSide, o.PosSide, hedgeMode)
		if want != "" && want != "BOTH" && orderSide != want {
			continue
		}
		activation, _ := strconv.ParseFloat(o.TriggerPrice, 64)
		ratePct, _ := strconv.ParseFloat(o.RangeRate, 64)
		qty, _ := strconv.ParseFloat(o.Size, 64)
		return &types.TrailingStopOrder{
			OrderID:         o.OrderId,
			Symbol:          symbol,
			PositionSide:    orderSide,
			ActivationPrice: activation,
			CallbackRatio:   ratePct / 100.0,
			Quantity:        qty,
			Status:          o.PlanStatus,
		}, nil
	}
	return nil, nil
}

// CancelTrailingStop cancels active moving_plan orders for the side.
func (t *BitgetTrader) CancelTrailingStop(symbol string, positionSide string) error {
	symbol = t.convertSymbol(symbol)
	params := map[string]interface{}{
		"symbol":      symbol,
		"productType": "USDT-FUTURES",
		"planType":    "moving_plan",
	}
	data, err := t.doRequest("GET", bitgetPlanPendingPath, params)
	if err != nil {
		return err
	}
	var orders struct {
		EntrustedList []struct {
			OrderId  string `json:"orderId"`
			HoldSide string `json:"holdSide"`
			PosSide  string `json:"posSide"`
			PlanType string `json:"planType"`
		} `json:"entrustedList"`
	}
	if err := json.Unmarshal(data, &orders); err != nil {
		return err
	}
	want := strings.ToUpper(positionSide)
	hedgeMode := t.getHedgeMode()
	var firstErr error
	for _, order := range orders.EntrustedList {
		if order.PlanType != "" && order.PlanType != "moving_plan" {
			continue
		}
		orderSide := normalizeBitgetPositionSide(order.HoldSide, order.PosSide, hedgeMode)
		if want != "" && want != "BOTH" && orderSide != want {
			continue
		}
		body := map[string]interface{}{
			"symbol":      symbol,
			"productType": "USDT-FUTURES",
			"marginCoin":  "USDT",
			"planType":    "moving_plan",
			"orderIdList": []map[string]string{{"orderId": order.OrderId}},
		}
		if _, cancelErr := t.doRequest("POST", bitgetCancelPlanPath, body); cancelErr != nil && firstErr == nil {
			firstErr = cancelErr
		}
	}
	return firstErr
}

// UpdateTrailingStop replaces the active moving_plan with a tighter one.
func (t *BitgetTrader) UpdateTrailingStop(symbol string, positionSide string, activationPrice, callbackRatio float64) error {
	existing, err := t.GetTrailingStop(symbol, positionSide)
	if err != nil {
		return err
	}
	if existing == nil {
		return fmt.Errorf("no active trailing stop found to update for %s %s", symbol, positionSide)
	}
	if activationPrice <= 0 {
		activationPrice = existing.ActivationPrice
	}
	qty := existing.Quantity
	if qty <= 0 {
		qty, err = t.closePositionQty(symbol, positionSide)
		if err != nil {
			return err
		}
	}
	if err := t.CancelTrailingStop(symbol, positionSide); err != nil {
		return fmt.Errorf("failed to replace trailing stop (cancel failed): %w", err)
	}
	if err := t.SetTrailingStop(symbol, positionSide, qty, activationPrice, callbackRatio); err != nil {
		if rerr := t.SetTrailingStop(symbol, positionSide, qty, existing.ActivationPrice, existing.CallbackRatio); rerr != nil {
			logger.Errorf("  🚨 Failed to restore previous Bitget trailing stop for %s: %v", symbol, rerr)
		}
		return fmt.Errorf("failed to replace trailing stop: %w", err)
	}
	return nil
}

// CancelStopLossOrders cancels stop loss orders
func (t *BitgetTrader) CancelStopLossOrders(symbol string) error {
	return t.cancelPlanOrders(symbol, "loss")
}

// CancelTakeProfitOrders cancels take profit orders
func (t *BitgetTrader) CancelTakeProfitOrders(symbol string) error {
	return t.cancelPlanOrders(symbol, "profit")
}

// cancelPlanOrders queries pending TP/SL plan orders (profit_loss) and cancels matching ones.
func (t *BitgetTrader) cancelPlanOrders(symbol string, kind string) error {
	symbol = t.convertSymbol(symbol)

	params := map[string]interface{}{
		"symbol":      symbol,
		"productType": "USDT-FUTURES",
		"planType":    "profit_loss",
	}

	data, err := t.doRequest("GET", bitgetPlanPendingPath, params)
	if err != nil {
		return err
	}

	var orders struct {
		EntrustedList []struct {
			OrderId  string `json:"orderId"`
			PlanType string `json:"planType"`
		} `json:"entrustedList"`
	}

	if err := json.Unmarshal(data, &orders); err != nil {
		return err
	}

	var firstErr error
	for _, order := range orders.EntrustedList {
		switch kind {
		case "loss":
			if order.PlanType != "pos_loss" && order.PlanType != "loss_plan" {
				continue
			}
		case "profit":
			if order.PlanType != "pos_profit" && order.PlanType != "profit_plan" {
				continue
			}
		}

		body := map[string]interface{}{
			"symbol":      symbol,
			"productType": "USDT-FUTURES",
			"marginCoin":  "USDT",
			"planType":    order.PlanType,
			"orderIdList": []map[string]string{
				{"orderId": order.OrderId},
			},
		}
		if _, cancelErr := t.doRequest("POST", bitgetCancelPlanPath, body); cancelErr != nil {
			logger.Warnf("[Bitget] Failed to cancel plan order %s (%s): %v", order.OrderId, order.PlanType, cancelErr)
			if firstErr == nil {
				firstErr = cancelErr
			}
		}
	}

	return firstErr
}

// CancelAllOrders cancels all pending orders
func (t *BitgetTrader) CancelAllOrders(symbol string) error {
	symbol = t.convertSymbol(symbol)

	// Get pending orders
	params := map[string]interface{}{
		"symbol":      symbol,
		"productType": "USDT-FUTURES",
	}

	data, err := t.doRequest("GET", bitgetPendingPath, params)
	if err != nil {
		return err
	}

	var orders struct {
		EntrustedList []struct {
			OrderId string `json:"orderId"`
		} `json:"entrustedList"`
	}

	if err := json.Unmarshal(data, &orders); err != nil {
		return err
	}

	var firstErr error

	// Cancel each order
	for _, order := range orders.EntrustedList {
		body := map[string]interface{}{
			"symbol":      symbol,
			"productType": "USDT-FUTURES",
			"marginCoin":  "USDT",
			"orderId":     order.OrderId,
		}
		if _, cancelErr := t.doRequest("POST", bitgetCancelOrderPath, body); cancelErr != nil && firstErr == nil {
			firstErr = cancelErr
		}
	}

	// Also cancel TP/SL plan orders
	if planErr := t.cancelPlanOrders(symbol, "all"); planErr != nil && firstErr == nil {
		firstErr = planErr
	}

	return firstErr
}

// CancelStopOrders cancels stop loss and take profit orders
func (t *BitgetTrader) CancelStopOrders(symbol string) error {
	return t.cancelPlanOrders(symbol, "all")
}

// FormatQuantity formats quantity aligned to contract SizeMultiplier and validates MinTradeNum.
func (t *BitgetTrader) FormatQuantity(symbol string, quantity float64) (string, error) {
	if quantity <= 0 {
		return "", fmt.Errorf("invalid quantity %.8f for %s", quantity, symbol)
	}

	contract, err := t.getContract(symbol)
	if err != nil || contract == nil {
		return fmt.Sprintf("%.4f", quantity), nil
	}

	volumePlace := contract.VolumePlace
	if volumePlace < 0 {
		volumePlace = 0
	}

	step := contract.SizeMultiplier
	if step <= 0 {
		step = math.Pow10(-volumePlace)
	}

	adjusted := math.Floor((quantity+1e-12)/step) * step
	if contract.MinTradeNum > 0 && adjusted+1e-12 < contract.MinTradeNum {
		return "", fmt.Errorf("quantity %.8f (aligned %.8f) below minTradeNum %.8f for %s", quantity, adjusted, contract.MinTradeNum, symbol)
	}

	return fmt.Sprintf("%.*f", volumePlace, adjusted), nil
}

// GetOrderStatus gets order status
func (t *BitgetTrader) GetOrderStatus(symbol string, orderID string) (map[string]interface{}, error) {
	symbol = t.convertSymbol(symbol)

	params := map[string]interface{}{
		"symbol":      symbol,
		"productType": "USDT-FUTURES",
		"orderId":     orderID,
	}

	data, err := t.doRequest("GET", "/api/v2/mix/order/detail", params)
	if err != nil {
		return nil, fmt.Errorf("failed to get order status: %w", err)
	}

	var order struct {
		OrderId    string `json:"orderId"`
		State      string `json:"state"`      // filled, canceled, partially_filled, new
		PriceAvg   string `json:"priceAvg"`   // Average fill price
		BaseVolume string `json:"baseVolume"` // Filled quantity
		Fee        string `json:"fee"`        // Fee
		Side       string `json:"side"`
		OrderType  string `json:"orderType"`
		CTime      string `json:"cTime"`
		UTime      string `json:"uTime"`
	}

	if err := json.Unmarshal(data, &order); err != nil {
		return nil, err
	}

	avgPrice, _ := strconv.ParseFloat(order.PriceAvg, 64)
	fillQty, _ := strconv.ParseFloat(order.BaseVolume, 64)
	fee, _ := strconv.ParseFloat(order.Fee, 64)
	cTime, _ := strconv.ParseInt(order.CTime, 10, 64)
	uTime, _ := strconv.ParseInt(order.UTime, 10, 64)

	// Status mapping
	statusMap := map[string]string{
		"filled":           "FILLED",
		"new":              "NEW",
		"partially_filled": "PARTIALLY_FILLED",
		"canceled":         "CANCELED",
	}

	status := statusMap[order.State]
	if status == "" {
		status = order.State
	}

	return map[string]interface{}{
		"orderId":     order.OrderId,
		"symbol":      symbol,
		"status":      status,
		"avgPrice":    avgPrice,
		"executedQty": fillQty,
		"side":        order.Side,
		"type":        order.OrderType,
		"time":        cTime,
		"updateTime":  uTime,
		"commission":  -fee,
	}, nil
}

// GetClosedPnL retrieves closed position PnL records
func (t *BitgetTrader) GetClosedPnL(startTime time.Time, limit int) ([]types.ClosedPnLRecord, error) {
	if limit <= 0 {
		limit = 100
	}
	if limit > 100 {
		limit = 100
	}

	params := map[string]interface{}{
		"productType": "USDT-FUTURES",
		"startTime":   fmt.Sprintf("%d", startTime.UnixMilli()),
		"limit":       fmt.Sprintf("%d", limit),
	}

	data, err := t.doRequest("GET", "/api/v2/mix/position/history-position", params)
	if err != nil {
		return nil, fmt.Errorf("failed to get positions history: %w", err)
	}

	var resp struct {
		List []struct {
			Symbol          string `json:"symbol"`
			HoldSide        string `json:"holdSide"`
			OpenPriceAvg    string `json:"openPriceAvg"`
			ClosePriceAvg   string `json:"closePriceAvg"`
			CloseVol        string `json:"closeVol"`
			AchievedProfits string `json:"achievedProfits"`
			TotalFee        string `json:"totalFee"`
			Leverage        string `json:"leverage"`
			CTime           string `json:"cTime"`
			UTime           string `json:"uTime"`
		} `json:"list"`
	}

	if err := json.Unmarshal(data, &resp); err != nil {
		return nil, fmt.Errorf("failed to parse response: %w", err)
	}

	records := make([]types.ClosedPnLRecord, 0, len(resp.List))
	for _, pos := range resp.List {
		record := types.ClosedPnLRecord{
			Symbol: pos.Symbol,
			Side:   pos.HoldSide,
		}

		record.EntryPrice, _ = strconv.ParseFloat(pos.OpenPriceAvg, 64)
		record.ExitPrice, _ = strconv.ParseFloat(pos.ClosePriceAvg, 64)
		record.Quantity, _ = strconv.ParseFloat(pos.CloseVol, 64)
		record.RealizedPnL, _ = strconv.ParseFloat(pos.AchievedProfits, 64)
		fee, _ := strconv.ParseFloat(pos.TotalFee, 64)
		record.Fee = -fee
		lev, _ := strconv.ParseFloat(pos.Leverage, 64)
		record.Leverage = int(lev)

		cTime, _ := strconv.ParseInt(pos.CTime, 10, 64)
		uTime, _ := strconv.ParseInt(pos.UTime, 10, 64)
		record.EntryTime = time.UnixMilli(cTime).UTC()
		record.ExitTime = time.UnixMilli(uTime).UTC()

		record.CloseType = "unknown"
		records = append(records, record)
	}

	return records, nil
}

// InvalidatePositionCache clears the cached positions so the next GetPositions call fetches fresh data.
func (t *BitgetTrader) InvalidatePositionCache() {
	t.positionsCacheMutex.Lock()
	t.cachedPositions = nil
	t.positionsCacheTime = time.Time{}
	t.positionsCacheMutex.Unlock()
}

// clearCache clears all caches
func (t *BitgetTrader) clearCache() {
	t.balanceCacheMutex.Lock()
	t.cachedBalance = nil
	t.balanceCacheMutex.Unlock()

	t.InvalidatePositionCache()
}

// genBitgetClientOid generates unique client order ID
func genBitgetClientOid() string {
	timestamp := time.Now().UnixNano() % 10000000000000
	rand := time.Now().Nanosecond() % 100000
	return fmt.Sprintf("nofx%d%05d", timestamp, rand)
}

// GetOpenOrders gets all open/pending orders for a symbol
func (t *BitgetTrader) GetOpenOrders(symbol string) ([]types.OpenOrder, error) {
	symbol = t.convertSymbol(symbol)
	var result []types.OpenOrder

	// 1. Get pending limit orders
	params := map[string]interface{}{
		"symbol":      symbol,
		"productType": "USDT-FUTURES",
	}

	data, err := t.doRequest("GET", bitgetPendingPath, params)
	if err != nil {
		logger.Warnf("[Bitget] Failed to get pending orders: %v", err)
	}
	if err == nil && data != nil {
		var orders struct {
			EntrustedList []struct {
				OrderId   string `json:"orderId"`
				Symbol    string `json:"symbol"`
				Side      string `json:"side"`      // buy/sell
				TradeSide string `json:"tradeSide"` // open/close
				PosSide   string `json:"posSide"`   // long/short
				OrderType string `json:"orderType"` // limit/market
				Price     string `json:"price"`
				Size      string `json:"size"`
				State     string `json:"state"`
			} `json:"entrustedList"`
		}
		if err := json.Unmarshal(data, &orders); err == nil {
			for _, order := range orders.EntrustedList {
				price, _ := strconv.ParseFloat(order.Price, 64)
				quantity, _ := strconv.ParseFloat(order.Size, 64)

				// Convert side to standard format
				side := strings.ToUpper(order.Side)
				positionSide := normalizeBitgetPositionSide("", order.PosSide, t.getHedgeMode())

				result = append(result, types.OpenOrder{
					OrderID:      order.OrderId,
					Symbol:       symbol,
					Side:         side,
					PositionSide: positionSide,
					Type:         strings.ToUpper(order.OrderType),
					Price:        price,
					StopPrice:    0,
					Quantity:     quantity,
					Status:       "NEW",
				})
			}
		}
	}

	// 2. Get pending plan orders (stop-loss/take-profit)
	// Bitget V2 API requires planType parameter: profit_loss for SL/TP orders
	planParams := map[string]interface{}{
		"productType": "USDT-FUTURES",
		"planType":    "profit_loss",
	}
	if symbol != "" {
		planParams["symbol"] = symbol
	}

	planData, err := t.doRequest("GET", "/api/v2/mix/order/orders-plan-pending", planParams)
	if err != nil {
		logger.Warnf("[Bitget] Failed to get plan orders: %v", err)
	}
	if err == nil && planData != nil {
		var planOrders struct {
			EntrustedList []struct {
				OrderId                 string `json:"orderId"`
				Symbol                  string `json:"symbol"`
				Side                    string `json:"side"`
				HoldSide                string `json:"holdSide"`
				PosSide                 string `json:"posSide"`
				PlanType                string `json:"planType"` // pos_loss, pos_profit
				TriggerPrice            string `json:"triggerPrice"`
				StopLossTriggerPrice    string `json:"stopLossTriggerPrice"`
				StopSurplusTriggerPrice string `json:"stopSurplusTriggerPrice"`
				Size                    string `json:"size"`
				PlanStatus              string `json:"planStatus"`
			} `json:"entrustedList"`
		}
		if err := json.Unmarshal(planData, &planOrders); err != nil {
			logger.Warnf("[Bitget] Failed to parse plan orders: %v, raw=%s", err, string(planData))
		} else {
			hedgeMode := t.getHedgeMode()
			for _, order := range planOrders.EntrustedList {
				// Filter by symbol if specified
				if symbol != "" && order.Symbol != symbol {
					continue
				}

				quantity, _ := strconv.ParseFloat(order.Size, 64)
				side := strings.ToUpper(order.Side)
				positionSide := normalizeBitgetPositionSide(order.HoldSide, order.PosSide, hedgeMode)
				slDedicated := parsePositiveBitgetPrice(order.StopLossTriggerPrice)
				tpDedicated := parsePositiveBitgetPrice(order.StopSurplusTriggerPrice)

				logger.Infof("  [Bitget] plan order: symbol=%s planType=%s posSide=%s holdSide=%s -> positionSide=%s trigger=%s sl=%s tp=%s",
					order.Symbol, order.PlanType, order.PosSide, order.HoldSide, positionSide, order.TriggerPrice, order.StopLossTriggerPrice, order.StopSurplusTriggerPrice)

				if order.PlanType == "pos_profit" || order.PlanType == "profit_plan" {
					triggerPrice := parsePositiveBitgetPrice(order.StopSurplusTriggerPrice, order.TriggerPrice)
					result = append(result, types.OpenOrder{
						OrderID:      order.OrderId,
						Symbol:       order.Symbol,
						Side:         side,
						PositionSide: positionSide,
						Type:         "TAKE_PROFIT_MARKET",
						Price:        0,
						StopPrice:    triggerPrice,
						Quantity:     quantity,
						Status:       "NEW",
					})
				} else if order.PlanType == "pos_loss" || order.PlanType == "loss_plan" {
					triggerPrice := parsePositiveBitgetPrice(order.StopLossTriggerPrice, order.TriggerPrice)
					result = append(result, types.OpenOrder{
						OrderID:      order.OrderId,
						Symbol:       order.Symbol,
						Side:         side,
						PositionSide: positionSide,
						Type:         "STOP_MARKET",
						Price:        0,
						StopPrice:    triggerPrice,
						Quantity:     quantity,
						Status:       "NEW",
					})
				} else if slDedicated > 0 || tpDedicated > 0 {
					if slDedicated > 0 {
						result = append(result, types.OpenOrder{
							OrderID:      order.OrderId + "_sl",
							Symbol:       order.Symbol,
							Side:         side,
							PositionSide: positionSide,
							Type:         "STOP_MARKET",
							Price:        0,
							StopPrice:    slDedicated,
							Quantity:     quantity,
							Status:       "NEW",
						})
					}
					if tpDedicated > 0 {
						result = append(result, types.OpenOrder{
							OrderID:      order.OrderId + "_tp",
							Symbol:       order.Symbol,
							Side:         side,
							PositionSide: positionSide,
							Type:         "TAKE_PROFIT_MARKET",
							Price:        0,
							StopPrice:    tpDedicated,
							Quantity:     quantity,
							Status:       "NEW",
						})
					}
				} else {
					triggerPrice := parsePositiveBitgetPrice(order.TriggerPrice)
					result = append(result, types.OpenOrder{
						OrderID:      order.OrderId,
						Symbol:       order.Symbol,
						Side:         side,
						PositionSide: positionSide,
						Type:         "STOP_MARKET",
						Price:        0,
						StopPrice:    triggerPrice,
						Quantity:     quantity,
						Status:       "NEW",
					})
				}
			}
		}
	}

	logger.Infof("✓ BITGET GetOpenOrders: found %d open orders for %s", len(result), symbol)
	return result, nil
}

func parsePositiveBitgetPrice(candidates ...string) float64 {
	for _, raw := range candidates {
		s := strings.TrimSpace(raw)
		if s == "" {
			continue
		}
		if v, err := strconv.ParseFloat(s, 64); err == nil && v > 0 {
			return v
		}
	}
	return 0
}

func normalizeBitgetPositionSide(holdSide, posSide string, hedgeMode bool) string {
	hs := strings.ToLower(strings.TrimSpace(holdSide))
	ps := strings.ToLower(strings.TrimSpace(posSide))

	if hs == "net" || ps == "net" {
		return "BOTH"
	}
	if hs == "long" || ps == "long" {
		return "LONG"
	}
	if hs == "short" || ps == "short" {
		return "SHORT"
	}
	if !hedgeMode {
		return "BOTH"
	}

	raw := hs
	if raw == "" {
		raw = ps
	}
	switch raw {
	case "buy":
		return "LONG"
	case "sell":
		return "SHORT"
	default:
		return strings.ToUpper(raw)
	}
}
