package bitget

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func writeBitgetJSON(t *testing.T, w http.ResponseWriter, code, msg string, data interface{}) {
	t.Helper()
	raw, err := json.Marshal(data)
	if err != nil {
		t.Fatalf("marshal mock response: %v", err)
	}
	resp := map[string]interface{}{
		"code":        code,
		"msg":         msg,
		"requestTime": 1760000000000,
		"data":        json.RawMessage(raw),
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(resp)
}

func newTestBitgetTrader(srv *httptest.Server) *BitgetTrader {
	return &BitgetTrader{
		apiKey:         "test-key",
		secretKey:      "test-secret",
		passphrase:     "test-pass",
		baseURL:        srv.URL,
		httpClient:     srv.Client(),
		contractsCache: make(map[string]*BitgetContract),
		marginModes:    make(map[string]string),
	}
}

func TestBitgetSetStopLossAndTakeProfit_OneWayAndPriceRounding(t *testing.T) {
	var captured []map[string]interface{}
	var capturedPaths []string

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case bitgetContractsPath:
			sym := r.URL.Query().Get("symbol")
			switch sym {
			case "BTCUSDT":
				writeBitgetJSON(t, w, "00000", "success", []map[string]string{{
					"symbol": "BTCUSDT", "baseCoin": "BTC", "quoteCoin": "USDT",
					"minTradeNum": "0.0001", "maxTradeNum": "100", "sizeMultiplier": "0.0001",
					"pricePlace": "1", "priceEndStep": "1", "volumePlace": "4",
				}})
			case "XYZUSDT":
				writeBitgetJSON(t, w, "00000", "success", []map[string]string{{
					"symbol": "XYZUSDT", "baseCoin": "XYZ", "quoteCoin": "USDT",
					"minTradeNum": "1", "maxTradeNum": "10000", "sizeMultiplier": "1",
					"pricePlace": "2", "priceEndStep": "5", "volumePlace": "0",
				}})
			default:
				writeBitgetJSON(t, w, "00000", "success", []map[string]string{})
			}
		case bitgetPlaceTPSLPath:
			raw, _ := io.ReadAll(r.Body)
			var body map[string]interface{}
			if err := json.Unmarshal(raw, &body); err != nil {
				t.Fatalf("decode place-tpsl body: %v", err)
			}
			capturedPaths = append(capturedPaths, r.URL.Path)
			captured = append(captured, body)
			writeBitgetJSON(t, w, "00000", "success", map[string]string{"orderId": "tp-sl-1"})
		default:
			t.Fatalf("unexpected request path: %s", r.URL.Path)
		}
	}))
	defer srv.Close()

	tr := newTestBitgetTrader(srv)

	if err := tr.SetStopLoss("BTCUSDT", "LONG", 0.01, 45123.47); err != nil {
		t.Fatalf("SetStopLoss failed: %v", err)
	}
	if err := tr.SetTakeProfit("XYZUSDT", "SHORT", 10, 1.234); err != nil {
		t.Fatalf("SetTakeProfit failed: %v", err)
	}

	if len(captured) != 2 {
		t.Fatalf("expected 2 TPSL requests, got %d", len(captured))
	}

	sl := captured[0]
	if sl["planType"] != "pos_loss" || sl["holdSide"] != "buy" || sl["triggerPrice"] != "45123.5" || sl["triggerType"] != "mark_price" {
		t.Fatalf("unexpected SL payload: %+v", sl)
	}
	for _, forbidden := range []string{"tradeSide", "marginMode", "side", "size"} {
		if _, exists := sl[forbidden]; exists {
			t.Fatalf("unexpected forbidden field %q in place-tpsl-order payload: %+v", forbidden, sl)
		}
	}

	tp := captured[1]
	if tp["planType"] != "pos_profit" || tp["holdSide"] != "sell" || tp["triggerPrice"] != "1.25" {
		t.Fatalf("unexpected TP payload: %+v", tp)
	}
}

func TestBitgetSetStopLoss_HoldSideAutoFallbackToHedgeMode(t *testing.T) {
	var holdSides []string

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case bitgetContractsPath:
			writeBitgetJSON(t, w, "00000", "success", []map[string]string{{
				"symbol": "BTCUSDT", "baseCoin": "BTC", "quoteCoin": "USDT",
				"minTradeNum": "0.0001", "maxTradeNum": "100", "sizeMultiplier": "0.0001",
				"pricePlace": "1", "priceEndStep": "1", "volumePlace": "4",
			}})
		case bitgetPlaceTPSLPath:
			raw, _ := io.ReadAll(r.Body)
			var body map[string]interface{}
			_ = json.Unmarshal(raw, &body)
			hs, _ := body["holdSide"].(string)
			holdSides = append(holdSides, hs)
			if hs == "buy" {
				writeBitgetJSON(t, w, "40774", "holdSide invalid in hedge mode", nil)
				return
			}
			writeBitgetJSON(t, w, "00000", "success", map[string]string{"orderId": "ok-1"})
		default:
			t.Fatalf("unexpected request path: %s", r.URL.Path)
		}
	}))
	defer srv.Close()

	tr := newTestBitgetTrader(srv)

	if err := tr.SetStopLoss("BTCUSDT", "LONG", 0.01, 45000.0); err != nil {
		t.Fatalf("SetStopLoss with hedge fallback failed: %v", err)
	}
	if err := tr.SetTakeProfit("BTCUSDT", "LONG", 0.01, 48000.0); err != nil {
		t.Fatalf("SetTakeProfit after mode detection failed: %v", err)
	}

	want := []string{"buy", "long", "long"}
	if len(holdSides) != len(want) {
		t.Fatalf("expected holdSides %v, got %v", want, holdSides)
	}
	for i := range want {
		if holdSides[i] != want[i] {
			t.Fatalf("step %d: expected holdSide %q, got %q (all=%v)", i, want[i], holdSides[i], holdSides)
		}
	}
}

func TestBitgetCancelPlanOrders_UsesProfitLossQueryAndOrderIdList(t *testing.T) {
	type cancelReq struct {
		OrderID  string
		PlanType string
	}
	var canceled []cancelReq

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case bitgetPlanPendingPath:
			if got := r.URL.Query().Get("planType"); got != "profit_loss" {
				t.Fatalf("expected planType=profit_loss, got %q", got)
			}
			writeBitgetJSON(t, w, "00000", "success", map[string]interface{}{
				"entrustedList": []map[string]string{
					{"orderId": "id-sl-1", "planType": "pos_loss"},
					{"orderId": "id-sl-2", "planType": "loss_plan"},
					{"orderId": "id-tp-1", "planType": "pos_profit"},
				},
			})
		case bitgetCancelPlanPath:
			raw, _ := io.ReadAll(r.Body)
			var body struct {
				PlanType    string              `json:"planType"`
				OrderIdList []map[string]string `json:"orderIdList"`
			}
			if err := json.Unmarshal(raw, &body); err != nil {
				t.Fatalf("decode cancel body: %v", err)
			}
			if len(body.OrderIdList) != 1 {
				t.Fatalf("expected 1 entry in orderIdList, got %+v", body.OrderIdList)
			}
			canceled = append(canceled, cancelReq{
				OrderID:  body.OrderIdList[0]["orderId"],
				PlanType: body.PlanType,
			})
			writeBitgetJSON(t, w, "00000", "success", map[string]interface{}{})
		default:
			t.Fatalf("unexpected request path: %s", r.URL.Path)
		}
	}))
	defer srv.Close()

	tr := newTestBitgetTrader(srv)

	if err := tr.CancelStopLossOrders("BTCUSDT"); err != nil {
		t.Fatalf("CancelStopLossOrders failed: %v", err)
	}
	if len(canceled) != 2 ||
		canceled[0] != (cancelReq{"id-sl-1", "pos_loss"}) ||
		canceled[1] != (cancelReq{"id-sl-2", "loss_plan"}) {
		t.Fatalf("unexpected SL cancellations: %+v", canceled)
	}

	canceled = nil
	if err := tr.CancelTakeProfitOrders("BTCUSDT"); err != nil {
		t.Fatalf("CancelTakeProfitOrders failed: %v", err)
	}
	if len(canceled) != 1 || canceled[0] != (cancelReq{"id-tp-1", "pos_profit"}) {
		t.Fatalf("unexpected TP cancellations: %+v", canceled)
	}
}

func TestBitgetGetOpenOrders_ClassifiesBothPosProfitAndProfitPlan(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case bitgetPendingPath:
			writeBitgetJSON(t, w, "00000", "success", map[string]interface{}{"entrustedList": []interface{}{}})
		case bitgetPlanPendingPath:
			writeBitgetJSON(t, w, "00000", "success", map[string]interface{}{
				"entrustedList": []map[string]string{
					{"orderId": "o1", "symbol": "BTCUSDT", "side": "sell", "posSide": "long", "planType": "pos_profit", "triggerPrice": "50000", "size": "0.1"},
					{"orderId": "o2", "symbol": "BTCUSDT", "side": "sell", "posSide": "long", "planType": "profit_plan", "triggerPrice": "51000", "size": "0.1"},
					{"orderId": "o3", "symbol": "BTCUSDT", "side": "sell", "posSide": "long", "planType": "pos_loss", "triggerPrice": "42000", "size": "0.1"},
				},
			})
		default:
			t.Fatalf("unexpected request path: %s", r.URL.Path)
		}
	}))
	defer srv.Close()

	tr := newTestBitgetTrader(srv)
	orders, err := tr.GetOpenOrders("BTCUSDT")
	if err != nil {
		t.Fatalf("GetOpenOrders failed: %v", err)
	}
	if len(orders) != 3 {
		t.Fatalf("expected 3 orders, got %d", len(orders))
	}
	if orders[0].Type != "TAKE_PROFIT_MARKET" || orders[1].Type != "TAKE_PROFIT_MARKET" || orders[2].Type != "STOP_MARKET" {
		t.Fatalf("unexpected order type classification: %+v", orders)
	}
}

func TestBitgetFormatQuantity_SizeMultiplierAndMinTradeNum(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != bitgetContractsPath {
			t.Fatalf("unexpected request path: %s", r.URL.Path)
		}
		switch r.URL.Query().Get("symbol") {
		case "PEPEUSDT":
			writeBitgetJSON(t, w, "00000", "success", []map[string]string{{
				"symbol": "PEPEUSDT", "baseCoin": "PEPE", "quoteCoin": "USDT",
				"minTradeNum": "10", "maxTradeNum": "1000000", "sizeMultiplier": "10",
				"pricePlace": "6", "priceEndStep": "1", "volumePlace": "0",
			}})
		case "ETHUSDT":
			writeBitgetJSON(t, w, "00000", "success", []map[string]string{{
				"symbol": "ETHUSDT", "baseCoin": "ETH", "quoteCoin": "USDT",
				"minTradeNum": "0.001", "maxTradeNum": "1000", "sizeMultiplier": "0.001",
				"pricePlace": "2", "priceEndStep": "1", "volumePlace": "3",
			}})
		default:
			t.Fatalf("unexpected symbol query: %s", r.URL.Query().Get("symbol"))
		}
	}))
	defer srv.Close()

	tr := newTestBitgetTrader(srv)

	if got, err := tr.FormatQuantity("PEPEUSDT", 27.9); err != nil || got != "20" {
		t.Fatalf("PEPEUSDT 27.9 => got=%q err=%v, want \"20\", nil", got, err)
	}
	if got, err := tr.FormatQuantity("PEPEUSDT", 30.0); err != nil || got != "30" {
		t.Fatalf("PEPEUSDT 30.0 => got=%q err=%v, want \"30\", nil", got, err)
	}
	if _, err := tr.FormatQuantity("PEPEUSDT", 5); err == nil {
		t.Fatalf("expected minTradeNum error for PEPEUSDT qty=5")
	}
	if got, err := tr.FormatQuantity("ETHUSDT", 0.003); err != nil || got != "0.003" {
		t.Fatalf("ETHUSDT 0.003 => got=%q err=%v, want \"0.003\", nil", got, err)
	}
	if got, err := tr.FormatQuantity("ETHUSDT", 0.0039); err != nil || got != "0.003" {
		t.Fatalf("ETHUSDT 0.0039 => got=%q err=%v, want \"0.003\", nil", got, err)
	}
}

func TestBitgetMarginMode_TracksSetMarginModeAndPositions(t *testing.T) {
	var orderBodies []map[string]interface{}

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case bitgetMarginModePath:
			writeBitgetJSON(t, w, "00000", "success", map[string]string{})
		case bitgetPendingPath:
			writeBitgetJSON(t, w, "00000", "success", map[string]interface{}{"entrustedList": []interface{}{}})
		case bitgetPlanPendingPath:
			writeBitgetJSON(t, w, "00000", "success", map[string]interface{}{"entrustedList": []interface{}{}})
		case bitgetLeveragePath:
			writeBitgetJSON(t, w, "00000", "success", map[string]string{})
		case bitgetContractsPath:
			sym := r.URL.Query().Get("symbol")
			writeBitgetJSON(t, w, "00000", "success", []map[string]string{{
				"symbol": sym, "baseCoin": "COIN", "quoteCoin": "USDT",
				"minTradeNum": "0.001", "maxTradeNum": "1000", "sizeMultiplier": "0.001",
				"pricePlace": "2", "priceEndStep": "1", "volumePlace": "3",
			}})
		case bitgetPositionPath:
			writeBitgetJSON(t, w, "00000", "success", []map[string]string{{
				"symbol": "ETHUSDT", "holdSide": "long", "posMode": "one_way_mode",
				"marginMode": "isolated", "openPriceAvg": "3000", "markPrice": "3050",
				"total": "0.5", "available": "0.5", "unrealizedPL": "25",
				"leverage": "5", "liquidationPrice": "2500", "cTime": "1760000000000", "uTime": "1760000001000",
			}})
		case bitgetOrderPath:
			raw, _ := io.ReadAll(r.Body)
			var body map[string]interface{}
			if err := json.Unmarshal(raw, &body); err != nil {
				t.Fatalf("decode place-order body: %v", err)
			}
			orderBodies = append(orderBodies, body)
			writeBitgetJSON(t, w, "00000", "success", map[string]string{"orderId": "ord-1", "clientOid": "c-1"})
		default:
			t.Fatalf("unexpected request path: %s", r.URL.Path)
		}
	}))
	defer srv.Close()

	tr := newTestBitgetTrader(srv)

	if err := tr.SetMarginMode("BTCUSDT", false); err != nil {
		t.Fatalf("SetMarginMode BTCUSDT isolated failed: %v", err)
	}
	if _, err := tr.OpenLong("BTCUSDT", 0.01, 5); err != nil {
		t.Fatalf("OpenLong BTCUSDT failed: %v", err)
	}
	if _, err := tr.GetPositions(); err != nil {
		t.Fatalf("GetPositions failed: %v", err)
	}
	if _, err := tr.CloseLong("ETHUSDT", 0); err != nil {
		t.Fatalf("CloseLong ETHUSDT failed: %v", err)
	}
	if _, err := tr.OpenShort("SOLUSDT", 1.0, 3); err != nil {
		t.Fatalf("OpenShort SOLUSDT failed: %v", err)
	}

	if len(orderBodies) != 3 {
		t.Fatalf("expected 3 order calls, got %d", len(orderBodies))
	}
	if orderBodies[0]["symbol"] != "BTCUSDT" || orderBodies[0]["marginMode"] != "isolated" {
		t.Fatalf("BTCUSDT OpenLong expected isolated, got %+v", orderBodies[0])
	}
	if orderBodies[1]["symbol"] != "ETHUSDT" || orderBodies[1]["marginMode"] != "isolated" {
		t.Fatalf("ETHUSDT CloseLong expected isolated, got %+v", orderBodies[1])
	}
	if orderBodies[2]["symbol"] != "SOLUSDT" || orderBodies[2]["marginMode"] != "crossed" {
		t.Fatalf("SOLUSDT OpenShort expected default crossed, got %+v", orderBodies[2])
	}
}

func TestBitgetGetOpenOrders_MapsHoldSideAndInvalidatePositionCache(t *testing.T) {
	posCalls := 0

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case bitgetPendingPath:
			writeBitgetJSON(t, w, "00000", "success", map[string]interface{}{"entrustedList": []interface{}{}})
		case bitgetPlanPendingPath:
			writeBitgetJSON(t, w, "00000", "success", map[string]interface{}{
				"entrustedList": []map[string]string{
					{"orderId": "o1", "symbol": "BTCUSDT", "side": "sell", "holdSide": "buy", "planType": "pos_loss", "triggerPrice": "42000", "size": "0.1"},
					{"orderId": "o2", "symbol": "BTCUSDT", "side": "buy", "holdSide": "short", "planType": "pos_profit", "triggerPrice": "38000", "size": "0.1"},
				},
			})
		case bitgetPositionPath:
			posCalls++
			writeBitgetJSON(t, w, "00000", "success", []map[string]string{{
				"symbol": "BTCUSDT", "holdSide": "long", "posMode": "one_way_mode",
				"marginMode": "crossed", "openPriceAvg": "50000", "markPrice": "50100",
				"total": "0.1", "available": "0.1", "unrealizedPL": "10",
				"leverage": "5", "liquidationPrice": "40000", "cTime": "1760000000000", "uTime": "1760000001000",
			}})
		default:
			t.Fatalf("unexpected request path: %s", r.URL.Path)
		}
	}))
	defer srv.Close()

	tr := newTestBitgetTrader(srv)
	tr.cacheDuration = 15 * time.Second

	orders, err := tr.GetOpenOrders("BTCUSDT")
	if err != nil {
		t.Fatalf("GetOpenOrders failed: %v", err)
	}
	if len(orders) != 2 {
		t.Fatalf("expected 2 orders, got %d", len(orders))
	}
	if orders[0].PositionSide != "BOTH" || orders[1].PositionSide != "SHORT" {
		t.Fatalf("unexpected PositionSide mapping: %+v", orders)
	}

	if _, err := tr.GetPositions(); err != nil {
		t.Fatalf("first GetPositions failed: %v", err)
	}
	if _, err := tr.GetPositions(); err != nil {
		t.Fatalf("second (cached) GetPositions failed: %v", err)
	}
	if posCalls != 1 {
		t.Fatalf("expected 1 GetPositions HTTP call before invalidation, got %d", posCalls)
	}

	tr.InvalidatePositionCache()
	if _, err := tr.GetPositions(); err != nil {
		t.Fatalf("third GetPositions after invalidation failed: %v", err)
	}
	if posCalls != 2 {
		t.Fatalf("expected 2 GetPositions HTTP calls after InvalidatePositionCache, got %d", posCalls)
	}
}

func TestBitgetGetOpenOrders_OneWayNetPosSideAndZeroDedicatedField(t *testing.T) {
	var seenPlanSymbol string

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case bitgetPendingPath:
			writeBitgetJSON(t, w, "00000", "success", map[string]interface{}{"entrustedList": []interface{}{}})
		case bitgetPlanPendingPath:
			seenPlanSymbol = r.URL.Query().Get("symbol")
			writeBitgetJSON(t, w, "00000", "success", map[string]interface{}{
				"entrustedList": []map[string]string{
					{"orderId": "o1", "symbol": "BTCUSDT", "side": "sell", "posSide": "net", "holdSide": "sell", "planType": "pos_loss", "stopLossTriggerPrice": "0", "triggerPrice": "42000", "size": "0.1"},
					{"orderId": "o2", "symbol": "BTCUSDT", "side": "buy", "posSide": "short", "holdSide": "short", "planType": "pos_profit", "triggerPrice": "38000", "size": "0.1"},
					{"orderId": "o3", "symbol": "BTCUSDT", "side": "sell", "posSide": "net", "planType": "profit_loss", "stopLossTriggerPrice": "41500", "stopSurplusTriggerPrice": "49500", "size": "0.1"},
				},
			})
		default:
			t.Fatalf("unexpected request path: %s", r.URL.Path)
		}
	}))
	defer srv.Close()

	tr := newTestBitgetTrader(srv)
	orders, err := tr.GetOpenOrders("BTCUSDT")
	if err != nil {
		t.Fatalf("GetOpenOrders failed: %v", err)
	}
	if seenPlanSymbol != "BTCUSDT" {
		t.Fatalf("expected orders-plan-pending symbol=BTCUSDT, got %q", seenPlanSymbol)
	}
	if len(orders) != 4 {
		t.Fatalf("expected 4 orders (o1, o2, o3_sl, o3_tp), got %d: %+v", len(orders), orders)
	}
	if orders[0].PositionSide != "BOTH" || orders[0].Type != "STOP_MARKET" || orders[0].StopPrice != 42000 {
		t.Fatalf("o1 unexpected: %+v", orders[0])
	}
	if orders[1].PositionSide != "SHORT" || orders[1].Type != "TAKE_PROFIT_MARKET" || orders[1].StopPrice != 38000 {
		t.Fatalf("o2 unexpected: %+v", orders[1])
	}
	if orders[2].PositionSide != "BOTH" || orders[2].Type != "STOP_MARKET" || orders[2].StopPrice != 41500 {
		t.Fatalf("o3 SL unexpected: %+v", orders[2])
	}
	if orders[3].PositionSide != "BOTH" || orders[3].Type != "TAKE_PROFIT_MARKET" || orders[3].StopPrice != 49500 {
		t.Fatalf("o3 TP unexpected: %+v", orders[3])
	}
}

func TestBitgetCloseLong_CancelsProtectionOrdersAndPropagatesCancelErr(t *testing.T) {
	cancelPlanCalls := 0
	failCancelPlan := false

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case bitgetContractsPath:
			writeBitgetJSON(t, w, "00000", "success", []map[string]string{{
				"symbol": "BTCUSDT", "baseCoin": "BTC", "quoteCoin": "USDT",
				"minTradeNum": "0.0001", "maxTradeNum": "100", "sizeMultiplier": "0.0001",
				"pricePlace": "1", "priceEndStep": "1", "volumePlace": "4",
			}})
		case bitgetOrderPath:
			writeBitgetJSON(t, w, "00000", "success", map[string]string{"orderId": "close-1"})
		case bitgetPendingPath:
			writeBitgetJSON(t, w, "00000", "success", map[string]interface{}{"entrustedList": []interface{}{}})
		case bitgetPlanPendingPath:
			writeBitgetJSON(t, w, "00000", "success", map[string]interface{}{
				"entrustedList": []map[string]string{
					{"orderId": "sl-99", "planType": "pos_loss"},
				},
			})
		case bitgetCancelPlanPath:
			cancelPlanCalls++
			if failCancelPlan {
				writeBitgetJSON(t, w, "40001", "cancel plan failed", nil)
				return
			}
			writeBitgetJSON(t, w, "00000", "success", map[string]interface{}{})
		default:
			t.Fatalf("unexpected request path: %s", r.URL.Path)
		}
	}))
	defer srv.Close()

	tr := newTestBitgetTrader(srv)
	if _, err := tr.CloseLong("BTCUSDT", 0.01); err != nil {
		t.Fatalf("CloseLong failed: %v", err)
	}
	if cancelPlanCalls != 1 {
		t.Fatalf("expected CloseLong to cancel leftover plan orders once, got %d", cancelPlanCalls)
	}

	failCancelPlan = true
	if err := tr.CancelAllOrders("BTCUSDT"); err == nil {
		t.Fatalf("expected CancelAllOrders to propagate cancel-plan error")
	}
}
