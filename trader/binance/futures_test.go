package binance

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"bunnytrade/trader/testutil"
	"bunnytrade/trader/types"
	"github.com/adshao/go-binance/v2/futures"
	"github.com/stretchr/testify/assert"
)

// ============================================================
// 1. BinanceFuturesTestSuite - Inherits base test suite
// ============================================================

// BinanceFuturesTestSuite Binance Futures trader test suite
// Inherits TraderTestSuite and adds Binance Futures specific mock logic
type BinanceFuturesTestSuite struct {
	*testutil.TraderTestSuite // Embeds base test suite
	mockServer                *httptest.Server
}

// NewBinanceFuturesTestSuite Creates Binance Futures test suite
func NewBinanceFuturesTestSuite(t *testing.T) *BinanceFuturesTestSuite {
	// Create mock HTTP server
	mockServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Return different mock responses based on URL path
		path := r.URL.Path

		var respBody interface{}

		switch {
		// Mock GetBalance - /fapi/v2/balance
		case path == "/fapi/v2/balance":
			respBody = []map[string]interface{}{
				{
					"accountAlias":       "test",
					"asset":              "USDT",
					"balance":            "10000.00",
					"crossWalletBalance": "10000.00",
					"crossUnPnl":         "100.50",
					"availableBalance":   "8000.00",
					"maxWithdrawAmount":  "8000.00",
				},
			}

		// Mock GetAccount - /fapi/v2/account
		case path == "/fapi/v2/account":
			respBody = map[string]interface{}{
				"totalWalletBalance":    "10000.00",
				"availableBalance":      "8000.00",
				"totalUnrealizedProfit": "100.50",
				"assets": []map[string]interface{}{
					{
						"asset":                  "USDT",
						"walletBalance":          "10000.00",
						"unrealizedProfit":       "100.50",
						"marginBalance":          "10100.50",
						"maintMargin":            "200.00",
						"initialMargin":          "2000.00",
						"positionInitialMargin":  "2000.00",
						"openOrderInitialMargin": "0.00",
						"crossWalletBalance":     "10000.00",
						"crossUnPnl":             "100.50",
						"availableBalance":       "8000.00",
						"maxWithdrawAmount":      "8000.00",
					},
				},
			}

		// Mock GetPositions - /fapi/v2/positionRisk
		case path == "/fapi/v2/positionRisk":
			respBody = []map[string]interface{}{
				{
					"symbol":           "BTCUSDT",
					"positionAmt":      "0.5",
					"entryPrice":       "50000.00",
					"markPrice":        "50500.00",
					"unRealizedProfit": "250.00",
					"liquidationPrice": "45000.00",
					"leverage":         "10",
					"positionSide":     "LONG",
				},
			}

		// Mock GetMarketPrice - /fapi/v1/ticker/price and /fapi/v2/ticker/price
		case path == "/fapi/v1/ticker/price" || path == "/fapi/v2/ticker/price":
			symbol := r.URL.Query().Get("symbol")
			if symbol == "" {
				// Return all prices
				respBody = []map[string]interface{}{
					{"Symbol": "BTCUSDT", "Price": "50000.00", "Time": 1234567890},
					{"Symbol": "ETHUSDT", "Price": "3000.00", "Time": 1234567890},
				}
			} else if symbol == "INVALIDUSDT" {
				// Return error
				w.WriteHeader(http.StatusBadRequest)
				json.NewEncoder(w).Encode(map[string]interface{}{
					"code": -1121,
					"msg":  "Invalid symbol.",
				})
				return
			} else {
				// Return single price (note: even with symbol parameter, return array)
				price := "50000.00"
				if symbol == "ETHUSDT" {
					price = "3000.00"
				}
				respBody = []map[string]interface{}{
					{
						"Symbol": symbol,
						"Price":  price,
						"Time":   1234567890,
					},
				}
			}

		// Mock ExchangeInfo - /fapi/v1/exchangeInfo
		case path == "/fapi/v1/exchangeInfo":
			respBody = map[string]interface{}{
				"symbols": []map[string]interface{}{
					{
						"symbol":             "BTCUSDT",
						"status":             "TRADING",
						"baseAsset":          "BTC",
						"quoteAsset":         "USDT",
						"pricePrecision":     2,
						"quantityPrecision":  3,
						"baseAssetPrecision": 8,
						"quotePrecision":     8,
						"filters": []map[string]interface{}{
							{
								"filterType": "PRICE_FILTER",
								"minPrice":   "0.01",
								"maxPrice":   "1000000",
								"tickSize":   "0.01",
							},
							{
								"filterType": "LOT_SIZE",
								"minQty":     "0.001",
								"maxQty":     "10000",
								"stepSize":   "0.001",
							},
						},
					},
					{
						"symbol":             "ETHUSDT",
						"status":             "TRADING",
						"baseAsset":          "ETH",
						"quoteAsset":         "USDT",
						"pricePrecision":     2,
						"quantityPrecision":  3,
						"baseAssetPrecision": 8,
						"quotePrecision":     8,
						"filters": []map[string]interface{}{
							{
								"filterType": "PRICE_FILTER",
								"minPrice":   "0.01",
								"maxPrice":   "100000",
								"tickSize":   "0.01",
							},
							{
								"filterType": "LOT_SIZE",
								"minQty":     "0.001",
								"maxQty":     "10000",
								"stepSize":   "0.001",
							},
						},
					},
				},
			}

		// Mock CreateOrder - /fapi/v1/order (POST)
		case path == "/fapi/v1/order" && r.Method == "POST":
			symbol := r.FormValue("symbol")
			if symbol == "" {
				symbol = "BTCUSDT"
			}
			respBody = map[string]interface{}{
				"orderId":       123456,
				"symbol":        symbol,
				"status":        "FILLED",
				"clientOrderId": r.FormValue("newClientOrderId"),
				"price":         r.FormValue("price"),
				"avgPrice":      r.FormValue("price"),
				"origQty":       r.FormValue("quantity"),
				"executedQty":   r.FormValue("quantity"),
				"cumQty":        r.FormValue("quantity"),
				"cumQuote":      "1000.00",
				"timeInForce":   r.FormValue("timeInForce"),
				"type":          r.FormValue("type"),
				"reduceOnly":    r.FormValue("reduceOnly") == "true",
				"side":          r.FormValue("side"),
				"positionSide":  r.FormValue("positionSide"),
				"stopPrice":     r.FormValue("stopPrice"),
				"workingType":   r.FormValue("workingType"),
			}

		// Mock CancelOrder - /fapi/v1/order (DELETE)
		case path == "/fapi/v1/order" && r.Method == "DELETE":
			respBody = map[string]interface{}{
				"orderId": 123456,
				"symbol":  r.URL.Query().Get("symbol"),
				"status":  "CANCELED",
			}

		// Mock ListOpenOrders - /fapi/v1/openOrders
		case path == "/fapi/v1/openOrders":
			respBody = []map[string]interface{}{}

		// Mock CancelAllOrders - /fapi/v1/allOpenOrders (DELETE)
		case path == "/fapi/v1/allOpenOrders" && r.Method == "DELETE":
			respBody = map[string]interface{}{
				"code": 200,
				"msg":  "The operation of cancel all open order is done.",
			}

		// Mock SetLeverage - /fapi/v1/leverage
		case path == "/fapi/v1/leverage":
			// Convert string to integer
			leverageStr := r.FormValue("leverage")
			leverage := 10 // default value
			if leverageStr != "" {
				// Note: here we return an integer directly, not a string
				fmt.Sscanf(leverageStr, "%d", &leverage)
			}
			respBody = map[string]interface{}{
				"leverage":         leverage,
				"maxNotionalValue": "1000000",
				"symbol":           r.FormValue("symbol"),
			}

		// Mock SetMarginType - /fapi/v1/marginType
		case path == "/fapi/v1/marginType":
			respBody = map[string]interface{}{
				"code": 200,
				"msg":  "success",
			}

		// Mock ChangePositionMode - /fapi/v1/positionSide/dual
		case path == "/fapi/v1/positionSide/dual":
			respBody = map[string]interface{}{
				"code": 200,
				"msg":  "success",
			}

		// Mock ServerTime - /fapi/v1/time
		case path == "/fapi/v1/time":
			respBody = map[string]interface{}{
				"serverTime": 1234567890000,
			}

		// Default: empty response
		default:
			respBody = map[string]interface{}{}
		}

		// Serialize response
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(respBody)
	}))

	// Create futures.Client and configure to use mock server
	client := futures.NewClient("test_api_key", "test_secret_key")
	client.BaseURL = mockServer.URL
	client.HTTPClient = mockServer.Client()

	// Create FuturesTrader
	traderInstance := &FuturesTrader{
		client:        client,
		cacheDuration: 0, // disable cache for testing
	}

	// Create base suite
	baseSuite := testutil.NewTraderTestSuite(t, traderInstance)

	return &BinanceFuturesTestSuite{
		TraderTestSuite: baseSuite,
		mockServer:      mockServer,
	}
}

// Cleanup cleans up resources
func (s *BinanceFuturesTestSuite) Cleanup() {
	if s.mockServer != nil {
		s.mockServer.Close()
	}
	s.TraderTestSuite.Cleanup()
}

// ============================================================
// 2. Run common tests using BinanceFuturesTestSuite
// ============================================================

// TestFuturesTrader_InterfaceCompliance tests interface compliance
func TestFuturesTrader_InterfaceCompliance(t *testing.T) {
	var _ types.Trader = (*FuturesTrader)(nil)
}

// TestFuturesTrader_CommonInterface runs all common interface tests using test suite
func TestFuturesTrader_CommonInterface(t *testing.T) {
	// Create test suite
	suite := NewBinanceFuturesTestSuite(t)
	defer suite.Cleanup()

	// Run all common interface tests
	suite.RunAllTests()
}

// ============================================================
// 3. Binance Futures specific unit tests
// ============================================================

// TestNewFuturesTrader tests creating Binance Futures trader
func TestNewFuturesTrader(t *testing.T) {
	// Create mock HTTP server
	mockServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		path := r.URL.Path

		var respBody interface{}

		switch path {
		case "/fapi/v1/time":
			respBody = map[string]interface{}{
				"serverTime": 1234567890000,
			}
		case "/fapi/v1/positionSide/dual":
			respBody = map[string]interface{}{
				"code": 200,
				"msg":  "success",
			}
		default:
			respBody = map[string]interface{}{}
		}

		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(respBody)
	}))
	defer mockServer.Close()

	// Test successful creation
	t1 := NewFuturesTrader("test_api_key", "test_secret_key", "test_user")

	// Modify client to use mock server
	t1.client.BaseURL = mockServer.URL
	t1.client.HTTPClient = mockServer.Client()

	assert.NotNil(t, t1)
	assert.NotNil(t, t1.client)
	assert.Equal(t, 15*time.Second, t1.cacheDuration)
}

// TestCalculatePositionSize tests position size calculation
func TestCalculatePositionSize(t *testing.T) {
	ft := &FuturesTrader{}

	tests := []struct {
		name         string
		balance      float64
		riskPercent  float64
		price        float64
		leverage     int
		wantQuantity float64
	}{
		{
			name:         "normal calculation",
			balance:      10000,
			riskPercent:  2,
			price:        50000,
			leverage:     10,
			wantQuantity: 0.04, // (10000 * 0.02 * 10) / 50000 = 0.04
		},
		{
			name:         "high leverage",
			balance:      10000,
			riskPercent:  1,
			price:        3000,
			leverage:     20,
			wantQuantity: 0.6667, // (10000 * 0.01 * 20) / 3000 = 0.6667
		},
		{
			name:         "low risk",
			balance:      5000,
			riskPercent:  0.5,
			price:        50000,
			leverage:     5,
			wantQuantity: 0.0025, // (5000 * 0.005 * 5) / 50000 = 0.0025
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			quantity := ft.CalculatePositionSize(tt.balance, tt.riskPercent, tt.price, tt.leverage)
			assert.InDelta(t, tt.wantQuantity, quantity, 0.0001, "calculated position size is incorrect")
		})
	}
}

// TestGenClientOrderID tests neutral client order ID generation
func TestGenClientOrderID(t *testing.T) {
	// Test 3 times to ensure each generated ID is unique
	ids := make(map[string]bool)
	for i := 0; i < 3; i++ {
		id := genClientOrderID()

		// Check format
		assert.True(t, strings.HasPrefix(id, "bt-"), "order ID should start with bt-")
		assert.False(t, strings.HasPrefix(id, "x-"), "order ID must not carry an x- broker prefix")

		// Check length (should be <= 32)
		assert.LessOrEqual(t, len(id), 32, "order ID length should not exceed 32 characters")

		// Check uniqueness
		assert.False(t, ids[id], "order ID should be unique")
		ids[id] = true
	}
}

func TestBinanceInvalidatePositionCacheAndClearCache(t *testing.T) {
	posCalls := 0
	mockServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/fapi/v2/positionRisk":
			posCalls++
			_ = json.NewEncoder(w).Encode([]map[string]interface{}{{
				"symbol":           "BTCUSDT",
				"positionAmt":      "0.5",
				"entryPrice":       "50000.00",
				"markPrice":        "50500.00",
				"unRealizedProfit": "250.00",
				"liquidationPrice": "45000.00",
				"leverage":         "10",
				"positionSide":     "LONG",
			}})
		case "/fapi/v1/exchangeInfo":
			_ = json.NewEncoder(w).Encode(map[string]interface{}{
				"symbols": []map[string]interface{}{{
					"symbol":            "BTCUSDT",
					"status":            "TRADING",
					"baseAsset":         "BTC",
					"quoteAsset":        "USDT",
					"pricePrecision":    2,
					"quantityPrecision": 3,
					"filters": []map[string]interface{}{
						{"filterType": "PRICE_FILTER", "minPrice": "0.1", "maxPrice": "1000000", "tickSize": "0.1"},
						{"filterType": "LOT_SIZE", "minQty": "0.001", "maxQty": "1000", "stepSize": "0.001"},
					},
				}},
			})
		case "/fapi/v1/ticker/price", "/fapi/v2/ticker/price":
			_ = json.NewEncoder(w).Encode([]map[string]interface{}{{"symbol": "BTCUSDT", "price": "50000.00"}})
		case "/fapi/v1/leverage":
			_ = json.NewEncoder(w).Encode(map[string]interface{}{"leverage": 10, "maxNotionalValue": "1000000", "symbol": "BTCUSDT"})
		case "/fapi/v1/allOpenOrders":
			_ = json.NewEncoder(w).Encode(map[string]interface{}{"code": 200, "msg": "ok"})
		case "/fapi/v1/order":
			_ = json.NewEncoder(w).Encode(map[string]interface{}{"orderId": 999, "symbol": "BTCUSDT", "status": "FILLED"})
		default:
			_ = json.NewEncoder(w).Encode([]interface{}{})
		}
	}))
	defer mockServer.Close()

	client := futures.NewClient("test-key", "test-secret")
	client.BaseURL = mockServer.URL
	client.HTTPClient = mockServer.Client()

	tr := &FuturesTrader{
		client:        client,
		cacheDuration: 15 * time.Second,
	}

	_, err := tr.GetPositions()
	assert.NoError(t, err)
	_, err = tr.GetPositions()
	assert.NoError(t, err)
	assert.Equal(t, 1, posCalls, "second GetPositions within cacheDuration should hit cache")

	tr.InvalidatePositionCache()
	_, err = tr.GetPositions()
	assert.NoError(t, err)
	assert.Equal(t, 2, posCalls, "InvalidatePositionCache should force fresh /fapi/v2/positionRisk request")

	_, err = tr.OpenLong("BTCUSDT", 0.01, 10)
	assert.NoError(t, err)
	_, err = tr.GetPositions()
	assert.NoError(t, err)
	assert.Equal(t, 3, posCalls, "OpenLong should invalidate cached positions via clearCache")
}

func TestFuturesStopPriceTickAlignment(t *testing.T) {
	fresh := func(tick float64) priceTickCacheEntry {
		return priceTickCacheEntry{tickSize: tick, fetchedAt: time.Now()}
	}
	tr := &FuturesTrader{
		priceTickCache: map[string]priceTickCacheEntry{
			"ETHUSDT":      fresh(0.01),
			"1000PEPEUSDT": fresh(0.0001),
		},
	}

	assert.Equal(t, 1480.00, tr.NormalizeStopPrice("ETHUSDT", "SHORT", 1480.0067))
	assert.Equal(t, 1480.01, tr.NormalizeStopPrice("ETHUSDT", "LONG", 1480.0067))

	stopShort, err := tr.formatAlignedStopPrice("ETHUSDT", "SHORT", 1480.0067)
	assert.NoError(t, err)
	assert.Equal(t, "1480.00", stopShort)
	stopLong, err := tr.formatAlignedStopPrice("ETHUSDT", "LONG", 1480.0067)
	assert.NoError(t, err)
	assert.Equal(t, "1480.01", stopLong)
	pepeShort, err := tr.formatAlignedStopPrice("1000PEPEUSDT", "SHORT", 0.01234)
	assert.NoError(t, err)
	assert.Equal(t, "0.0123", pepeShort)
	pepeLong, err := tr.formatAlignedStopPrice("1000PEPEUSDT", "LONG", 0.01234)
	assert.NoError(t, err)
	assert.Equal(t, "0.0124", pepeLong)
	trigger, err := tr.formatAlignedTriggerPrice("ETHUSDT", 1480.0067)
	assert.NoError(t, err)
	assert.Equal(t, "1480.01", trigger)
}

func TestFuturesGetPriceTickFailsClosedAndInvalidates(t *testing.T) {
	var infoCalls int
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/fapi/v1/exchangeInfo" {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		infoCalls++
		// getPriceTick fetches the full exchangeInfo payload and filters locally.
		_, _ = w.Write([]byte(`{"symbols":[{"symbol":"BTCUSDT","filters":[{"filterType":"PRICE_FILTER","tickSize":"0.1"}]}]}`))
	}))
	defer server.Close()

	client := futures.NewClient("test-key", "test-secret")
	client.BaseURL = server.URL
	client.HTTPClient = server.Client()
	tr := &FuturesTrader{
		client:         client,
		priceTickCache: make(map[string]priceTickCacheEntry),
	}

	// Unknown symbol must error instead of silently falling back to 0.01.
	_, err := tr.getPriceTick("BTCUSDT")
	assert.NoError(t, err) // warm once via the known path
	_, err = tr.getPriceTick("GHOSTUSDT")
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "PRICE_FILTER.tickSize not found")

	// Cached fresh entry is served without another HTTP call.
	callsBefore := infoCalls
	tick, err := tr.getPriceTick("BTCUSDT")
	assert.NoError(t, err)
	assert.Equal(t, 0.1, tick)
	assert.Equal(t, callsBefore, infoCalls)

	// Invalidation forces a re-fetch.
	tr.InvalidateStopPriceRules("BTCUSDT")
	tick, err = tr.getPriceTick("BTCUSDT")
	assert.NoError(t, err)
	assert.Equal(t, 0.1, tick)
	assert.Equal(t, callsBefore+1, infoCalls)
}

func TestFuturesSetStopLossSubmitsTickAlignedTrigger(t *testing.T) {
	var gotTrigger string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/fapi/v1/algoOrder" {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		gotTrigger = r.URL.Query().Get("triggerPrice")
		if gotTrigger == "" {
			_ = r.ParseForm()
			gotTrigger = r.Form.Get("triggerPrice")
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"algoId":1,"algoStatus":"NEW"}`))
	}))
	defer server.Close()

	client := futures.NewClient("test-key", "test-secret")
	client.BaseURL = server.URL
	client.HTTPClient = server.Client()
	tr := &FuturesTrader{
		client: client,
		priceTickCache: map[string]priceTickCacheEntry{
			"ETHUSDT": {tickSize: 0.01, fetchedAt: time.Now()},
		},
	}

	err := tr.SetStopLossClosePosition("ETHUSDT", "SHORT", 1480.0067)
	assert.NoError(t, err)
	assert.Equal(t, "1480.00", gotTrigger)
}
