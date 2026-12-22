package gate

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha512"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"

	"bunnytrade/logger"
	"bunnytrade/trader/types"
	"github.com/antihax/optional"
	"github.com/gateio/gateapi-go/v6"
)

// GateTrader implements types.Trader interface for Gate.io Futures
type GateTrader struct {
	apiKey    string
	secretKey string
	client    *gateapi.APIClient
	ctx       context.Context

	// Cache fields
	cachedBalance       map[string]interface{}
	balanceCacheTime    time.Time
	balanceCacheMutex   sync.RWMutex
	cachedPositions     []map[string]interface{}
	positionsCacheTime  time.Time
	positionsCacheMutex sync.RWMutex
	contractsCache      map[string]*gateapi.Contract
	contractsCacheMutex sync.RWMutex
	cacheDuration       time.Duration

	// Margin mode per contract (true = cross margin [default], false = isolated)
	marginModeMu sync.RWMutex
	marginModes  map[string]bool
}

// NewGateTrader creates a new Gate trader instance
func NewGateTrader(apiKey, secretKey string) *GateTrader {
	config := gateapi.NewConfiguration()
	client := gateapi.NewAPIClient(config)

	ctx := context.WithValue(context.Background(),
		gateapi.ContextGateAPIV4,
		gateapi.GateAPIV4{
			Key:    apiKey,
			Secret: secretKey,
		},
	)

	return &GateTrader{
		apiKey:         apiKey,
		secretKey:      secretKey,
		client:         client,
		ctx:            ctx,
		contractsCache: make(map[string]*gateapi.Contract),
		cacheDuration:  15 * time.Second,
		marginModes:    make(map[string]bool),
	}
}

// GetBalance retrieves account balance
func (t *GateTrader) GetBalance() (map[string]interface{}, error) {
	// Check cache
	t.balanceCacheMutex.RLock()
	if t.cachedBalance != nil && time.Since(t.balanceCacheTime) < t.cacheDuration {
		cached := t.cachedBalance
		t.balanceCacheMutex.RUnlock()
		return cached, nil
	}
	t.balanceCacheMutex.RUnlock()

	// Fetch from API
	accounts, _, err := t.client.FuturesApi.ListFuturesAccounts(t.ctx, "usdt")
	if err != nil {
		return nil, fmt.Errorf("failed to get balance: %w", err)
	}

	total, _ := strconv.ParseFloat(accounts.Total, 64)
	available, _ := strconv.ParseFloat(accounts.Available, 64)
	unrealizedPnl, _ := strconv.ParseFloat(accounts.UnrealisedPnl, 64)

	result := map[string]interface{}{
		"totalWalletBalance":    total,
		"availableBalance":      available,
		"totalUnrealizedProfit": unrealizedPnl,
	}

	// Update cache
	t.balanceCacheMutex.Lock()
	t.cachedBalance = result
	t.balanceCacheTime = time.Now()
	t.balanceCacheMutex.Unlock()

	return result, nil
}

// GetPositions retrieves all open positions
func (t *GateTrader) GetPositions() ([]map[string]interface{}, error) {
	// Check cache
	t.positionsCacheMutex.RLock()
	if t.cachedPositions != nil && time.Since(t.positionsCacheTime) < t.cacheDuration {
		cached := t.cachedPositions
		t.positionsCacheMutex.RUnlock()
		return cached, nil
	}
	t.positionsCacheMutex.RUnlock()

	// Fetch from API
	positions, _, err := t.client.FuturesApi.ListPositions(t.ctx, "usdt", nil)
	if err != nil {
		return nil, fmt.Errorf("failed to get positions: %w", err)
	}

	var result []map[string]interface{}
	for _, pos := range positions {
		if pos.Size == 0 {
			continue // Skip empty positions
		}

		entryPrice, _ := strconv.ParseFloat(pos.EntryPrice, 64)
		markPrice, _ := strconv.ParseFloat(pos.MarkPrice, 64)
		liqPrice, _ := strconv.ParseFloat(pos.LiqPrice, 64)
		unrealizedPnl, _ := strconv.ParseFloat(pos.UnrealisedPnl, 64)
		leverage, _ := strconv.ParseFloat(pos.Leverage, 64)

		// Gate returns position size in contracts, need to convert to base currency
		// Each contract = quanto_multiplier base currency
		contractSize := float64(pos.Size)
		if pos.Size < 0 {
			contractSize = float64(-pos.Size)
		}

		// Get quanto_multiplier from contract info to convert contracts to actual quantity
		quantoMultiplier := 1.0
		contract, err := t.getContract(pos.Contract)
		if err == nil && contract != nil {
			qm, _ := strconv.ParseFloat(contract.QuantoMultiplier, 64)
			if qm > 0 {
				quantoMultiplier = qm
			}
		}

		// Convert contract count to actual token quantity
		positionAmt := contractSize * quantoMultiplier

		// Determine side based on position size
		side := "long"
		if pos.Size < 0 {
			side = "short"
		}

		result = append(result, map[string]interface{}{
			"symbol":           pos.Contract,
			"positionAmt":      positionAmt,
			"entryPrice":       entryPrice,
			"markPrice":        markPrice,
			"unRealizedProfit": unrealizedPnl,
			"leverage":         int(leverage),
			"liquidationPrice": liqPrice,
			"side":             side,
		})
	}

	// Update cache
	t.positionsCacheMutex.Lock()
	t.cachedPositions = result
	t.positionsCacheTime = time.Now()
	t.positionsCacheMutex.Unlock()

	return result, nil
}

// convertSymbol converts symbol format (e.g., BTCUSDT -> BTC_USDT)
func (t *GateTrader) convertSymbol(symbol string) string {
	// If already in correct format
	if strings.Contains(symbol, "_") {
		return symbol
	}
	// Convert BTCUSDT to BTC_USDT
	if strings.HasSuffix(symbol, "USDT") {
		base := strings.TrimSuffix(symbol, "USDT")
		return base + "_USDT"
	}
	return symbol
}

// revertSymbol converts symbol back to standard format (e.g., BTC_USDT -> BTCUSDT)
func (t *GateTrader) revertSymbol(symbol string) string {
	return strings.ReplaceAll(symbol, "_", "")
}

// getContract fetches contract info with caching
func (t *GateTrader) getContract(symbol string) (*gateapi.Contract, error) {
	symbol = t.convertSymbol(symbol)

	// Check cache
	t.contractsCacheMutex.RLock()
	if contract, ok := t.contractsCache[symbol]; ok {
		t.contractsCacheMutex.RUnlock()
		return contract, nil
	}
	t.contractsCacheMutex.RUnlock()

	// Fetch from API
	contract, _, err := t.client.FuturesApi.GetFuturesContract(t.ctx, "usdt", symbol)
	if err != nil {
		return nil, fmt.Errorf("failed to get contract info: %w", err)
	}

	// Update cache
	t.contractsCacheMutex.Lock()
	t.contractsCache[symbol] = &contract
	t.contractsCacheMutex.Unlock()

	return &contract, nil
}

func (t *GateTrader) isCrossMarginMode(symbol string) bool {
	contract := t.convertSymbol(symbol)
	t.marginModeMu.RLock()
	defer t.marginModeMu.RUnlock()
	if t.marginModes != nil {
		if isCross, ok := t.marginModes[contract]; ok {
			return isCross
		}
	}
	return true
}

func (t *GateTrader) setMarginModeCache(symbol string, isCross bool) {
	contract := t.convertSymbol(symbol)
	t.marginModeMu.Lock()
	if t.marginModes == nil {
		t.marginModes = make(map[string]bool)
	}
	t.marginModes[contract] = isCross
	t.marginModeMu.Unlock()
}

// SetLeverage sets leverage (Gate uses leverage="0" + CrossLeverageLimit for cross margin, positive leverage for isolated).
func (t *GateTrader) SetLeverage(symbol string, leverage int) error {
	symbol = t.convertSymbol(symbol)
	isCross := t.isCrossMarginMode(symbol)

	var err error
	if isCross {
		opts := &gateapi.UpdatePositionLeverageOpts{
			CrossLeverageLimit: optional.NewString(fmt.Sprintf("%d", leverage)),
		}
		_, _, err = t.client.FuturesApi.UpdatePositionLeverage(t.ctx, "usdt", symbol, "0", opts)
	} else {
		_, _, err = t.client.FuturesApi.UpdatePositionLeverage(t.ctx, "usdt", symbol, fmt.Sprintf("%d", leverage), nil)
	}
	if err != nil {
		// Gate.io may return error if leverage is already set
		if strings.Contains(err.Error(), "RISK_LIMIT_EXCEEDED") {
			logger.Warnf("  [Gate] Leverage %d exceeds limit for %s", leverage, symbol)
			return nil
		}
		return fmt.Errorf("failed to set leverage: %w", err)
	}

	modeLabel := "cross"
	if !isCross {
		modeLabel = "isolated"
	}
	logger.Infof("  [Gate] Leverage set to %dx (%s) for %s", leverage, modeLabel, symbol)
	return nil
}

// SetMarginMode records margin mode (applied via UpdatePositionLeverage when SetLeverage runs).
func (t *GateTrader) SetMarginMode(symbol string, isCrossMargin bool) error {
	t.setMarginModeCache(symbol, isCrossMargin)
	modeLabel := "cross"
	if !isCrossMargin {
		modeLabel = "isolated"
	}
	logger.Infof("  [Gate] Margin mode set to %s for %s", modeLabel, t.convertSymbol(symbol))
	return nil
}

// OpenLong opens a long position
func (t *GateTrader) OpenLong(symbol string, quantity float64, leverage int) (map[string]interface{}, error) {
	symbol = t.convertSymbol(symbol)

	// Cancel old orders first
	t.CancelAllOrders(symbol)

	// Set leverage
	if err := t.SetLeverage(symbol, leverage); err != nil {
		logger.Warnf("  [Gate] Failed to set leverage: %v", err)
	}

	// Get contract info for size calculation
	contract, err := t.getContract(symbol)
	if err != nil {
		return nil, err
	}

	// Gate uses contract size units (each contract = quanto_multiplier base currency)
	// size = quantity / quanto_multiplier
	quantoMultiplier, _ := strconv.ParseFloat(contract.QuantoMultiplier, 64)
	size := int64(quantity / quantoMultiplier)
	if size <= 0 {
		size = 1
	}

	order := gateapi.FuturesOrder{
		Contract: symbol,
		Size:     size, // Positive for long
		Price:    "0",  // Market order
		Tif:      "ioc",
		Text:     "t-bt",
	}

	logger.Infof("  [Gate] OpenLong: symbol=%s, size=%d, leverage=%d", symbol, size, leverage)

	result, _, err := t.client.FuturesApi.CreateFuturesOrder(t.ctx, "usdt", order, nil)
	if err != nil {
		return nil, fmt.Errorf("failed to open long position: %w", err)
	}

	// Clear cache
	t.clearCache()

	// Parse fill price from result
	fillPrice, _ := strconv.ParseFloat(result.FillPrice, 64)

	logger.Infof("  [Gate] Opened long position: orderId=%d, fillPrice=%.4f", result.Id, fillPrice)

	return map[string]interface{}{
		"orderId":   fmt.Sprintf("%d", result.Id),
		"symbol":    t.revertSymbol(symbol),
		"status":    "FILLED",
		"fillPrice": fillPrice,
		"avgPrice":  fillPrice,
	}, nil
}

// OpenShort opens a short position
func (t *GateTrader) OpenShort(symbol string, quantity float64, leverage int) (map[string]interface{}, error) {
	symbol = t.convertSymbol(symbol)

	// Cancel old orders first
	t.CancelAllOrders(symbol)

	// Set leverage
	if err := t.SetLeverage(symbol, leverage); err != nil {
		logger.Warnf("  [Gate] Failed to set leverage: %v", err)
	}

	// Get contract info for size calculation
	contract, err := t.getContract(symbol)
	if err != nil {
		return nil, err
	}

	// Gate uses contract size units
	quantoMultiplier, _ := strconv.ParseFloat(contract.QuantoMultiplier, 64)
	size := int64(quantity / quantoMultiplier)
	if size <= 0 {
		size = 1
	}

	order := gateapi.FuturesOrder{
		Contract: symbol,
		Size:     -size, // Negative for short
		Price:    "0",   // Market order
		Tif:      "ioc",
		Text:     "t-bt",
	}

	logger.Infof("  [Gate] OpenShort: symbol=%s, size=%d, leverage=%d", symbol, -size, leverage)

	result, _, err := t.client.FuturesApi.CreateFuturesOrder(t.ctx, "usdt", order, nil)
	if err != nil {
		return nil, fmt.Errorf("failed to open short position: %w", err)
	}

	// Clear cache
	t.clearCache()

	// Parse fill price from result
	fillPrice, _ := strconv.ParseFloat(result.FillPrice, 64)

	logger.Infof("  [Gate] Opened short position: orderId=%d, fillPrice=%.4f", result.Id, fillPrice)

	return map[string]interface{}{
		"orderId":   fmt.Sprintf("%d", result.Id),
		"symbol":    t.revertSymbol(symbol),
		"status":    "FILLED",
		"fillPrice": fillPrice,
		"avgPrice":  fillPrice,
	}, nil
}

// CloseLong closes a long position
func (t *GateTrader) CloseLong(symbol string, quantity float64) (map[string]interface{}, error) {
	symbol = t.convertSymbol(symbol)

	// If quantity is 0, get current position
	if quantity == 0 {
		t.InvalidatePositionCache()
		positions, err := t.GetPositions()
		if err != nil {
			return nil, err
		}
		for _, pos := range positions {
			posSymbol := t.convertSymbol(pos["symbol"].(string))
			if posSymbol == symbol && pos["side"] == "long" {
				quantity = pos["positionAmt"].(float64)
				break
			}
		}
		if quantity == 0 {
			return nil, fmt.Errorf("long position not found for %s", symbol)
		}
	}

	// Get contract info for size calculation
	contract, err := t.getContract(symbol)
	if err != nil {
		return nil, err
	}

	quantoMultiplier, _ := strconv.ParseFloat(contract.QuantoMultiplier, 64)
	size := int64(quantity / quantoMultiplier)
	if size <= 0 {
		size = 1
	}

	// Close long = sell (use ReduceOnly, not Close which requires Size=0)
	order := gateapi.FuturesOrder{
		Contract:   symbol,
		Size:       -size, // Negative to close long
		Price:      "0",
		Tif:        "ioc",
		ReduceOnly: true,
		Text:       "t-bt-close",
	}

	logger.Infof("  [Gate] CloseLong: symbol=%s, size=%d", symbol, -size)

	result, _, err := t.client.FuturesApi.CreateFuturesOrder(t.ctx, "usdt", order, nil)
	if err != nil {
		return nil, fmt.Errorf("failed to close long position: %w", err)
	}

	// Clear cache and cancel leftover SL/TP trigger orders
	t.clearCache()
	if cancelErr := t.CancelAllOrders(symbol); cancelErr != nil {
		logger.Warnf("  ⚠ [Gate] Failed to cancel pending orders after close for %s: %v", symbol, cancelErr)
	}

	// Parse fill price from result
	fillPrice, _ := strconv.ParseFloat(result.FillPrice, 64)

	logger.Infof("  [Gate] Closed long position: orderId=%d, fillPrice=%.4f", result.Id, fillPrice)

	return map[string]interface{}{
		"orderId":   fmt.Sprintf("%d", result.Id),
		"symbol":    t.revertSymbol(symbol),
		"status":    "FILLED",
		"fillPrice": fillPrice,
		"avgPrice":  fillPrice,
	}, nil
}

// CloseShort closes a short position
func (t *GateTrader) CloseShort(symbol string, quantity float64) (map[string]interface{}, error) {
	symbol = t.convertSymbol(symbol)

	// If quantity is 0, get current position
	if quantity == 0 {
		t.InvalidatePositionCache()
		positions, err := t.GetPositions()
		if err != nil {
			return nil, err
		}
		for _, pos := range positions {
			posSymbol := t.convertSymbol(pos["symbol"].(string))
			if posSymbol == symbol && pos["side"] == "short" {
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

	// Get contract info for size calculation
	contract, err := t.getContract(symbol)
	if err != nil {
		return nil, err
	}

	quantoMultiplier, _ := strconv.ParseFloat(contract.QuantoMultiplier, 64)
	size := int64(quantity / quantoMultiplier)
	if size <= 0 {
		size = 1
	}

	// Close short = buy (use ReduceOnly, not Close which requires Size=0)
	order := gateapi.FuturesOrder{
		Contract:   symbol,
		Size:       size, // Positive to close short
		Price:      "0",
		Tif:        "ioc",
		ReduceOnly: true,
		Text:       "t-bt-close",
	}

	logger.Infof("  [Gate] CloseShort: symbol=%s, size=%d", symbol, size)

	result, _, err := t.client.FuturesApi.CreateFuturesOrder(t.ctx, "usdt", order, nil)
	if err != nil {
		return nil, fmt.Errorf("failed to close short position: %w", err)
	}

	// Clear cache and cancel leftover SL/TP trigger orders
	t.clearCache()
	if cancelErr := t.CancelAllOrders(symbol); cancelErr != nil {
		logger.Warnf("  ⚠ [Gate] Failed to cancel pending orders after close for %s: %v", symbol, cancelErr)
	}

	// Parse fill price from result
	fillPrice, _ := strconv.ParseFloat(result.FillPrice, 64)

	logger.Infof("  [Gate] Closed short position: orderId=%d, fillPrice=%.4f", result.Id, fillPrice)

	return map[string]interface{}{
		"orderId":   fmt.Sprintf("%d", result.Id),
		"symbol":    t.revertSymbol(symbol),
		"status":    "FILLED",
		"fillPrice": fillPrice,
		"avgPrice":  fillPrice,
	}, nil
}

// GetMarketPrice gets the current market price
func (t *GateTrader) GetMarketPrice(symbol string) (float64, error) {
	symbol = t.convertSymbol(symbol)

	opts := &gateapi.ListFuturesTickersOpts{
		Contract: optional.NewString(symbol),
	}

	tickers, _, err := t.client.FuturesApi.ListFuturesTickers(t.ctx, "usdt", opts)
	if err != nil {
		return 0, fmt.Errorf("failed to get market price: %w", err)
	}

	if len(tickers) == 0 {
		return 0, fmt.Errorf("no ticker data for %s", symbol)
	}

	price, _ := strconv.ParseFloat(tickers[0].Last, 64)
	return price, nil
}

func formatGatePrice(contract *gateapi.Contract, price float64) string {
	if contract == nil || strings.TrimSpace(contract.OrderPriceRound) == "" {
		return strconv.FormatFloat(price, 'f', -1, 64)
	}
	tick, err := strconv.ParseFloat(strings.TrimSpace(contract.OrderPriceRound), 64)
	if err != nil || tick <= 0 {
		return strconv.FormatFloat(price, 'f', -1, 64)
	}
	return types.FormatTickPrice(types.RoundToTick(price, tick), tick)
}

// NormalizeStopPrice aligns protective stops to Gate OrderPriceRound.
func (t *GateTrader) NormalizeStopPrice(symbol, positionSide string, price float64) float64 {
	contractName := t.convertSymbol(symbol)
	contract, err := t.getContract(contractName)
	if err != nil || contract == nil {
		return price
	}
	tick, err := strconv.ParseFloat(strings.TrimSpace(contract.OrderPriceRound), 64)
	if err != nil || tick <= 0 {
		return price
	}
	return types.AlignStopPrice(positionSide, price, tick)
}

func formatGateStopPrice(contract *gateapi.Contract, positionSide string, price float64) string {
	if contract == nil || strings.TrimSpace(contract.OrderPriceRound) == "" {
		return strconv.FormatFloat(price, 'f', -1, 64)
	}
	tick, err := strconv.ParseFloat(strings.TrimSpace(contract.OrderPriceRound), 64)
	if err != nil || tick <= 0 {
		return strconv.FormatFloat(price, 'f', -1, 64)
	}
	aligned := types.AlignStopPrice(positionSide, price, tick)
	return types.FormatTickPrice(aligned, tick)
}

// classifyGateTriggerOrder determines SL vs TP using both closing direction and Gate V4 Rule
// (Rule=1 means price >= trigger, Rule=2 means price <= trigger).
func classifyGateTriggerOrder(order gateapi.FuturesPriceTriggeredOrder) (orderType string, isSL bool, isTP bool) {
	isLongClose := order.Initial.Size < 0 || strings.EqualFold(order.Initial.AutoSize, "close_long")
	isShortClose := order.Initial.Size > 0 || strings.EqualFold(order.Initial.AutoSize, "close_short")
	switch {
	case isLongClose:
		if order.Trigger.Rule == 1 {
			return "TAKE_PROFIT_MARKET", false, true
		}
		return "STOP_MARKET", true, false
	case isShortClose:
		if order.Trigger.Rule == 2 {
			return "TAKE_PROFIT_MARKET", false, true
		}
		return "STOP_MARKET", true, false
	default:
		if order.Trigger.Rule == 1 {
			return "TAKE_PROFIT_MARKET", false, true
		}
		return "STOP_MARKET", true, false
	}
}

// SetStopLoss sets a stop loss order
func (t *GateTrader) SetStopLoss(symbol string, positionSide string, quantity, stopPrice float64) error {
	symbol = t.convertSymbol(symbol)

	contract, err := t.getContract(symbol)
	if err != nil {
		return err
	}

	quantoMultiplier, _ := strconv.ParseFloat(contract.QuantoMultiplier, 64)
	size := int64(quantity / quantoMultiplier)
	if size <= 0 {
		size = 1
	}

	// Gate V4 trigger Rule: 1 = >= triggerPrice, 2 = <= triggerPrice.
	// Closing a LONG position requires negative size & Rule=2 (triggers on drop <= stopPrice).
	// Closing a SHORT position requires positive size & Rule=1 (triggers on rise >= stopPrice).
	rule := int32(2)
	if strings.ToUpper(positionSide) == "SHORT" {
		rule = 1
	} else {
		size = -size
	}
	priceStr := formatGateStopPrice(contract, positionSide, stopPrice)

	// Omit Close:true when specifying non-zero Size (Gate V4 requires Size=0 with Close=true).
	trigger := gateapi.FuturesPriceTriggeredOrder{
		Initial: gateapi.FuturesInitialOrder{
			Contract:   symbol,
			Size:       size,
			Price:      "0", // Market order
			Tif:        "ioc",
			ReduceOnly: true,
		},
		Trigger: gateapi.FuturesPriceTrigger{
			StrategyType: 0, // Price trigger
			PriceType:    0, // Latest price
			Price:        priceStr,
			Rule:         rule,
		},
	}

	_, _, err = t.client.FuturesApi.CreatePriceTriggeredOrder(t.ctx, "usdt", trigger)
	if err != nil {
		return fmt.Errorf("failed to set stop loss: %w", err)
	}

	logger.Infof("  [Gate] Stop loss set: %s @ %s", symbol, priceStr)
	return nil
}

// SetStopLossClosePosition places a close-position style stop (Close=true, Size=0,
// AutoSize=close_long/close_short) bound to the whole position.
func (t *GateTrader) SetStopLossClosePosition(symbol string, positionSide string, stopPrice float64) error {
	contractName := t.convertSymbol(symbol)
	contract, err := t.getContract(contractName)
	if err != nil {
		return err
	}
	isShort := strings.EqualFold(positionSide, "SHORT")
	rule := int32(2)
	autoSize := "close_long"
	if isShort {
		rule = 1
		autoSize = "close_short"
	}
	trigger := gateapi.FuturesPriceTriggeredOrder{
		Initial: gateapi.FuturesInitialOrder{
			Contract:   contractName,
			Size:       0,
			Price:      "0",
			Tif:        "ioc",
			Close:      true,
			AutoSize:   autoSize,
			ReduceOnly: true,
		},
		Trigger: gateapi.FuturesPriceTrigger{
			StrategyType: 0,
			PriceType:    0, // Latest price
			Price:        formatGateStopPrice(contract, positionSide, stopPrice),
			Rule:         rule,
		},
	}
	if _, _, err := t.client.FuturesApi.CreatePriceTriggeredOrder(t.ctx, "usdt", trigger); err != nil {
		return fmt.Errorf("failed to set close-position stop loss: %w", err)
	}
	logger.Infof("  [Gate] Close-position stop loss set: %s @ %s", contractName, formatGatePrice(contract, stopPrice))
	return nil
}

// SupportsTrailingStop reports Gate's native trail order API support.
func (t *GateTrader) SupportsTrailingStop() bool { return true }

// gateRawRequest performs a signed Gate API v4 request.
func (t *GateTrader) gateRawRequest(method, path string, query url.Values, body interface{}) ([]byte, error) {
	base := strings.TrimRight(t.client.GetConfig().BasePath, "/")
	rawQuery := ""
	if query != nil {
		rawQuery = query.Encode()
	}
	fullURL := base + path
	if rawQuery != "" {
		fullURL += "?" + rawQuery
	}
	parsed, err := url.Parse(fullURL)
	if err != nil {
		return nil, err
	}
	var payload []byte
	if body != nil {
		payload, err = json.Marshal(body)
		if err != nil {
			return nil, err
		}
	}
	hashed := sha512.Sum512(payload)
	hashedPayload := hex.EncodeToString(hashed[:])
	timestamp := strconv.FormatInt(time.Now().Unix(), 10)
	unescapedQuery, err := url.QueryUnescape(parsed.RawQuery)
	if err != nil {
		return nil, err
	}
	msg := fmt.Sprintf("%s\n%s\n%s\n%s\n%s", method, parsed.Path, unescapedQuery, hashedPayload, timestamp)
	mac := hmac.New(sha512.New, []byte(t.secretKey))
	mac.Write([]byte(msg))
	sign := hex.EncodeToString(mac.Sum(nil))

	httpReq, err := http.NewRequest(method, fullURL, bytes.NewReader(payload))
	if err != nil {
		return nil, err
	}
	if body != nil {
		httpReq.Header.Set("Content-Type", "application/json")
	}
	httpReq.Header.Set("KEY", t.apiKey)
	httpReq.Header.Set("SIGN", sign)
	httpReq.Header.Set("Timestamp", timestamp)
	resp, err := http.DefaultClient.Do(httpReq)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode >= 400 {
		return nil, fmt.Errorf("gate raw %s %s failed (%d): %s", method, path, resp.StatusCode, string(data))
	}
	return data, nil
}

type gateTrailOrder struct {
	ID              json.Number `json:"id"`
	Contract        string      `json:"contract"`
	Amount          string      `json:"amount"`
	IsGte           bool        `json:"is_gte"`
	ActivationPrice string      `json:"activation_price"`
	PriceOffset     string      `json:"price_offset"`
	Status          string      `json:"status"`
	SideLabel       string      `json:"side_label"`
	PositionSide    string      `json:"position_side_output"`
	Text            string      `json:"text"`
}

func (o gateTrailOrder) isShortClose() bool {
	if o.Amount != "" {
		if amt, err := strconv.ParseFloat(o.Amount, 64); err == nil && amt != 0 {
			return amt > 0 // closing a short buys (positive amount)
		}
	}
	label := strings.ToLower(o.SideLabel + " " + o.PositionSide)
	return strings.Contains(label, "short")
}

// parseGatePriceOffset converts Gate's "0.1%" or "0.1" representation into a decimal fraction.
func parseGatePriceOffset(s string) float64 {
	s = strings.TrimSpace(s)
	if s == "" {
		return 0
	}
	mult := 1.0
	if strings.HasSuffix(s, "%") {
		s = strings.TrimSuffix(s, "%")
		mult = 0.01
	}
	v, err := strconv.ParseFloat(s, 64)
	if err != nil {
		return 0
	}
	return v * mult
}

// GetTrailingStop returns the active trail order for the position side.
func (t *GateTrader) GetTrailingStop(symbol string, positionSide string) (*types.TrailingStopOrder, error) {
	contractName := t.convertSymbol(symbol)
	body, err := t.gateRawRequest(http.MethodGet, "/futures/usdt/autoorder/v1/trail/list", url.Values{
		"contract":    {contractName},
		"is_finished": {"false"},
	}, nil)
	if err != nil {
		return nil, fmt.Errorf("failed to query trailing stop: %w", err)
	}
	var resp struct {
		Data struct {
			Orders []gateTrailOrder `json:"orders"`
		} `json:"data"`
		Orders []gateTrailOrder `json:"orders"`
	}
	if err := json.Unmarshal(body, &resp); err != nil {
		return nil, fmt.Errorf("failed to parse trailing stop response: %w", err)
	}
	orders := resp.Data.Orders
	if len(orders) == 0 {
		orders = resp.Orders
	}
	wantShort := strings.EqualFold(positionSide, "SHORT")
	for _, o := range orders {
		if o.Status != "" && !strings.EqualFold(o.Status, "open") {
			continue
		}
		if o.isShortClose() != wantShort {
			continue
		}
		activation, _ := strconv.ParseFloat(o.ActivationPrice, 64)
		amount, _ := strconv.ParseFloat(o.Amount, 64)
		qty := math.Abs(amount)
		if contract, cerr := t.getContract(contractName); cerr == nil && contract != nil {
			if qm, qerr := strconv.ParseFloat(contract.QuantoMultiplier, 64); qerr == nil && qm > 0 {
				qty = math.Abs(amount) * qm
			}
		}
		return &types.TrailingStopOrder{
			OrderID:         o.ID.String(),
			Symbol:          symbol,
			PositionSide:    strings.ToUpper(positionSide),
			ActivationPrice: activation,
			CallbackRatio:   parseGatePriceOffset(o.PriceOffset),
			Quantity:        qty,
			Status:          o.Status,
		}, nil
	}
	return nil, nil
}

// SetTrailingStop places a native Gate trail order.
func (t *GateTrader) SetTrailingStop(symbol string, positionSide string, quantity, activationPrice, callbackRatio float64) error {
	if callbackRatio <= 0 {
		return fmt.Errorf("trailing stop callback ratio must be positive")
	}
	contractName := t.convertSymbol(symbol)
	contract, err := t.getContract(contractName)
	if err != nil {
		return err
	}
	qm, _ := strconv.ParseFloat(contract.QuantoMultiplier, 64)
	if qm <= 0 {
		qm = 1
	}
	size := int64(math.Round(quantity / qm))
	if size <= 0 {
		return fmt.Errorf("invalid trailing stop quantity %.8f", quantity)
	}
	isShort := strings.EqualFold(positionSide, "SHORT")
	amount := size
	if !isShort {
		amount = -size
	}
	reqBody := map[string]interface{}{
		"contract":         contractName,
		"amount":           strconv.FormatInt(amount, 10),
		"activation_price": formatGatePrice(contract, activationPrice),
		"is_gte":           !isShort,
		"price_type":       1, // latest price
		"price_offset":     fmt.Sprintf("%.4f%%", callbackRatio*100),
		"reduce_only":      true,
	}
	if _, err := t.gateRawRequest(http.MethodPost, "/futures/usdt/autoorder/v1/trail/create", nil, reqBody); err != nil {
		return fmt.Errorf("failed to set trailing stop: %w", err)
	}
	logger.Infof("  [Gate] Trailing stop set: %s activation=%.4f callback=%.2f%%", contractName, activationPrice, callbackRatio*100)
	return nil
}

// UpdateTrailingStop updates the active trail order with tighter parameters.
func (t *GateTrader) UpdateTrailingStop(symbol string, positionSide string, activationPrice, callbackRatio float64) error {
	if callbackRatio <= 0 {
		return fmt.Errorf("trailing stop callback ratio must be positive")
	}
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
	contractName := t.convertSymbol(symbol)
	contract, err := t.getContract(contractName)
	if err != nil {
		return err
	}
	reqBody := map[string]interface{}{
		"id":               json.Number(existing.OrderID),
		"activation_price": formatGatePrice(contract, activationPrice),
		"price_type":       1,
		"price_offset":     fmt.Sprintf("%.4f%%", callbackRatio*100),
	}
	if _, err := t.gateRawRequest(http.MethodPost, "/futures/usdt/autoorder/v1/trail/update", nil, reqBody); err != nil {
		return fmt.Errorf("failed to update trailing stop: %w", err)
	}
	return nil
}

// CancelTrailingStop stops the active trail order for the position side.
func (t *GateTrader) CancelTrailingStop(symbol string, positionSide string) error {
	existing, err := t.GetTrailingStop(symbol, positionSide)
	if err != nil {
		return err
	}
	if existing == nil {
		return nil
	}
	reqBody := map[string]interface{}{
		"id": json.Number(existing.OrderID),
	}
	if _, err := t.gateRawRequest(http.MethodPost, "/futures/usdt/autoorder/v1/trail/stop", nil, reqBody); err != nil {
		return fmt.Errorf("failed to cancel trailing stop: %w", err)
	}
	return nil
}

// SetTakeProfit sets a take profit order
func (t *GateTrader) SetTakeProfit(symbol string, positionSide string, quantity, takeProfitPrice float64) error {
	symbol = t.convertSymbol(symbol)

	contract, err := t.getContract(symbol)
	if err != nil {
		return err
	}

	quantoMultiplier, _ := strconv.ParseFloat(contract.QuantoMultiplier, 64)
	size := int64(quantity / quantoMultiplier)
	if size <= 0 {
		size = 1
	}

	// Gate V4 trigger Rule: 1 = >= triggerPrice, 2 = <= triggerPrice.
	// Closing a LONG position requires negative size & Rule=1 (triggers on rise >= takeProfitPrice).
	// Closing a SHORT position requires positive size & Rule=2 (triggers on drop <= takeProfitPrice).
	rule := int32(1)
	if strings.ToUpper(positionSide) == "SHORT" {
		rule = 2
	} else {
		size = -size
	}
	priceStr := formatGatePrice(contract, takeProfitPrice)

	trigger := gateapi.FuturesPriceTriggeredOrder{
		Initial: gateapi.FuturesInitialOrder{
			Contract:   symbol,
			Size:       size,
			Price:      "0", // Market order
			Tif:        "ioc",
			ReduceOnly: true,
		},
		Trigger: gateapi.FuturesPriceTrigger{
			StrategyType: 0, // Price trigger
			PriceType:    0, // Latest price
			Price:        priceStr,
			Rule:         rule,
		},
	}

	_, _, err = t.client.FuturesApi.CreatePriceTriggeredOrder(t.ctx, "usdt", trigger)
	if err != nil {
		return fmt.Errorf("failed to set take profit: %w", err)
	}

	logger.Infof("  [Gate] Take profit set: %s @ %s", symbol, priceStr)
	return nil
}

// CancelStopLossOrders cancels stop loss orders
func (t *GateTrader) CancelStopLossOrders(symbol string) error {
	return t.cancelTriggerOrders(symbol, "stop_loss")
}

// CancelTakeProfitOrders cancels take profit orders
func (t *GateTrader) CancelTakeProfitOrders(symbol string) error {
	return t.cancelTriggerOrders(symbol, "take_profit")
}

// cancelTriggerOrders cancels trigger orders of a specific type ("stop_loss", "take_profit", or "" for all)
func (t *GateTrader) cancelTriggerOrders(symbol string, orderType string) error {
	symbol = t.convertSymbol(symbol)

	opts := &gateapi.ListPriceTriggeredOrdersOpts{
		Contract: optional.NewString(symbol),
	}

	orders, _, err := t.client.FuturesApi.ListPriceTriggeredOrders(t.ctx, "usdt", "open", opts)
	if err != nil {
		return err
	}

	var firstErr error
	for _, order := range orders {
		_, isSL, isTP := classifyGateTriggerOrder(order)
		switch orderType {
		case "stop_loss":
			if !isSL {
				continue
			}
		case "take_profit":
			if !isTP {
				continue
			}
		}

		_, _, cancelErr := t.client.FuturesApi.CancelPriceTriggeredOrder(t.ctx, "usdt", fmt.Sprintf("%d", order.Id))
		if cancelErr != nil {
			logger.Warnf("  [Gate] Failed to cancel trigger order %d: %v", order.Id, cancelErr)
			if firstErr == nil {
				firstErr = cancelErr
			}
		}
	}

	return firstErr
}

// CancelAllOrders cancels all pending orders for a symbol
func (t *GateTrader) CancelAllOrders(symbol string) error {
	symbol = t.convertSymbol(symbol)
	var firstErr error

	// Cancel regular orders
	_, _, err := t.client.FuturesApi.CancelFuturesOrders(t.ctx, "usdt", symbol, nil)
	if err != nil {
		// Ignore if no orders to cancel
		if !strings.Contains(err.Error(), "ORDER_NOT_FOUND") {
			logger.Warnf("  [Gate] Error canceling orders: %v", err)
			firstErr = err
		}
	}

	// Cancel trigger orders
	if trigErr := t.cancelTriggerOrders(symbol, ""); trigErr != nil && firstErr == nil {
		firstErr = trigErr
	}

	return firstErr
}

// CancelStopOrders cancels all stop orders (stop loss and take profit)
func (t *GateTrader) CancelStopOrders(symbol string) error {
	return t.cancelTriggerOrders(symbol, "")
}

// FormatQuantity formats quantity to correct precision
func (t *GateTrader) FormatQuantity(symbol string, quantity float64) (string, error) {
	contract, err := t.getContract(symbol)
	if err != nil {
		return fmt.Sprintf("%.4f", quantity), nil
	}

	// Gate uses quanto_multiplier for contract size
	quantoMultiplier, _ := strconv.ParseFloat(contract.QuantoMultiplier, 64)
	if quantoMultiplier > 0 {
		// Calculate number of contracts
		numContracts := quantity / quantoMultiplier
		return fmt.Sprintf("%.0f", math.Floor(numContracts)), nil
	}

	return fmt.Sprintf("%.4f", quantity), nil
}

// GetOrderStatus gets the status of an order
func (t *GateTrader) GetOrderStatus(symbol string, orderID string) (map[string]interface{}, error) {
	symbol = t.convertSymbol(symbol)

	order, _, err := t.client.FuturesApi.GetFuturesOrder(t.ctx, "usdt", orderID)
	if err != nil {
		return nil, fmt.Errorf("failed to get order status: %w", err)
	}

	fillPrice, _ := strconv.ParseFloat(order.FillPrice, 64)
	tkFee, _ := strconv.ParseFloat(order.Tkfr, 64)
	mkFee, _ := strconv.ParseFloat(order.Mkfr, 64)
	totalFee := tkFee + mkFee

	// Get quanto_multiplier to convert contracts to actual quantity
	quantoMultiplier := 1.0
	contract, contractErr := t.getContract(symbol)
	if contractErr == nil && contract != nil {
		qm, _ := strconv.ParseFloat(contract.QuantoMultiplier, 64)
		if qm > 0 {
			quantoMultiplier = qm
		}
	}

	// Map status
	status := "NEW"
	switch order.Status {
	case "finished":
		if order.FinishAs == "filled" {
			status = "FILLED"
		} else if order.FinishAs == "cancelled" {
			status = "CANCELED"
		} else {
			status = "CLOSED"
		}
	case "open":
		status = "NEW"
	}

	side := "BUY"
	if order.Size < 0 {
		side = "SELL"
	}

	// Convert contract count to actual token quantity
	executedQty := math.Abs(float64(order.Size-order.Left)) * quantoMultiplier

	return map[string]interface{}{
		"orderId":     orderID,
		"symbol":      t.revertSymbol(symbol),
		"status":      status,
		"avgPrice":    fillPrice,
		"executedQty": executedQty,
		"side":        side,
		"type":        order.Tif,
		"time":        int64(order.CreateTime * 1000),
		"updateTime":  int64(order.FinishTime * 1000),
		"commission":  totalFee,
	}, nil
}

// GetClosedPnL retrieves closed position PnL records
func (t *GateTrader) GetClosedPnL(startTime time.Time, limit int) ([]types.ClosedPnLRecord, error) {
	if limit <= 0 {
		limit = 100
	}
	if limit > 100 {
		limit = 100
	}

	opts := &gateapi.ListPositionCloseOpts{
		Limit: optional.NewInt32(int32(limit)),
		From:  optional.NewInt64(startTime.Unix()),
	}

	closedPositions, _, err := t.client.FuturesApi.ListPositionClose(t.ctx, "usdt", opts)
	if err != nil {
		return nil, fmt.Errorf("failed to get closed positions: %w", err)
	}

	records := make([]types.ClosedPnLRecord, 0, len(closedPositions))
	for _, pos := range closedPositions {
		pnl, _ := strconv.ParseFloat(pos.Pnl, 64)

		record := types.ClosedPnLRecord{
			Symbol:      t.revertSymbol(pos.Contract),
			Side:        pos.Side,
			RealizedPnL: pnl,
			ExitTime:    time.Unix(int64(pos.Time), 0).UTC(),
			CloseType:   "unknown",
		}

		records = append(records, record)
	}

	return records, nil
}

// GetOpenOrders gets open/pending orders
func (t *GateTrader) GetOpenOrders(symbol string) ([]types.OpenOrder, error) {
	symbol = t.convertSymbol(symbol)

	opts := &gateapi.ListFuturesOrdersOpts{
		Contract: optional.NewString(symbol),
	}

	orders, _, err := t.client.FuturesApi.ListFuturesOrders(t.ctx, "usdt", "open", opts)
	if err != nil {
		return nil, fmt.Errorf("failed to get open orders: %w", err)
	}

	// Get quanto_multiplier to convert contracts to actual quantity
	quantoMultiplier := 1.0
	contract, err := t.getContract(symbol)
	if err == nil && contract != nil {
		qm, _ := strconv.ParseFloat(contract.QuantoMultiplier, 64)
		if qm > 0 {
			quantoMultiplier = qm
		}
	}

	var result []types.OpenOrder
	for _, order := range orders {
		price, _ := strconv.ParseFloat(order.Price, 64)

		side := "BUY"
		if order.Size < 0 {
			side = "SELL"
		}

		// Convert contract count to actual token quantity
		quantity := math.Abs(float64(order.Size)) * quantoMultiplier

		result = append(result, types.OpenOrder{
			OrderID:      fmt.Sprintf("%d", order.Id),
			Symbol:       t.revertSymbol(order.Contract),
			Side:         side,
			PositionSide: "BOTH",
			Type:         "LIMIT",
			Price:        price,
			Quantity:     quantity,
			Status:       "NEW",
		})
	}

	// Also get trigger orders
	triggerOpts := &gateapi.ListPriceTriggeredOrdersOpts{
		Contract: optional.NewString(symbol),
	}

	triggerOrders, _, err := t.client.FuturesApi.ListPriceTriggeredOrders(t.ctx, "usdt", "open", triggerOpts)
	if err == nil {
		for _, order := range triggerOrders {
			triggerPrice, _ := strconv.ParseFloat(order.Trigger.Price, 64)

			side := "BUY"
			if order.Initial.Size < 0 {
				side = "SELL"
			}

			orderType, _, _ := classifyGateTriggerOrder(order)

			// Convert contract count to actual token quantity
			quantity := math.Abs(float64(order.Initial.Size)) * quantoMultiplier

			result = append(result, types.OpenOrder{
				OrderID:      fmt.Sprintf("%d", order.Id),
				Symbol:       t.revertSymbol(order.Initial.Contract),
				Side:         side,
				PositionSide: "BOTH",
				Type:         orderType,
				StopPrice:    triggerPrice,
				Quantity:     quantity,
				Status:       "NEW",
			})
		}
	}

	return result, nil
}

// InvalidatePositionCache clears cached positions so the next GetPositions call fetches fresh data.
func (t *GateTrader) InvalidatePositionCache() {
	t.positionsCacheMutex.Lock()
	t.cachedPositions = nil
	t.positionsCacheTime = time.Time{}
	t.positionsCacheMutex.Unlock()
}

// clearCache clears all caches
func (t *GateTrader) clearCache() {
	t.balanceCacheMutex.Lock()
	t.cachedBalance = nil
	t.balanceCacheTime = time.Time{}
	t.balanceCacheMutex.Unlock()

	t.InvalidatePositionCache()
}

// Ensure GateTrader implements Trader interface
var _ types.Trader = (*GateTrader)(nil)
