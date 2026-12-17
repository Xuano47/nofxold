package bitget

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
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
