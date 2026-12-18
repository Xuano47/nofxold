package okx

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func writeOKXJSON(t *testing.T, w http.ResponseWriter, code, msg string, data interface{}) {
	t.Helper()
	raw, err := json.Marshal(data)
	if err != nil {
		t.Fatalf("marshal okx data: %v", err)
	}
	resp := map[string]interface{}{
		"code": code,
		"msg":  msg,
		"data": json.RawMessage(raw),
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(resp)
}

func newTestOKXTrader(srv *httptest.Server, posMode string) *OKXTrader {
	return &OKXTrader{
		apiKey:               "k",
		secretKey:            "s",
		passphrase:           "p",
		baseURL:              srv.URL,
		positionMode:         posMode,
		httpClient:           srv.Client(),
		instrumentsCacheTime: time.Now(),
		instrumentsCache: map[string]*OKXInstrument{
			"BTC-USDT-SWAP": {
				InstID: "BTC-USDT-SWAP",
				CtVal:  0.01,
				LotSz:  1,
				TickSz: 0.1,
			},
		},
	}
}

func TestOKXSetStopLossAndTakeProfit_TickRoundingAndSCodeCheck(t *testing.T) {
	var algoBodies []map[string]interface{}
	rejectNext := false

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != okxAlgoOrderPath {
			t.Fatalf("unexpected path: %s", r.URL.Path)
		}
		raw, _ := io.ReadAll(r.Body)
		var body map[string]interface{}
		_ = json.Unmarshal(raw, &body)
		algoBodies = append(algoBodies, body)

		if rejectNext {
			writeOKXJSON(t, w, "0", "", []map[string]string{{
				"algoId": "",
				"sCode":  "51006",
				"sMsg":   "Order price is not within price limit",
			}})
			return
		}
		writeOKXJSON(t, w, "0", "", []map[string]string{{
			"algoId": "algo-1",
			"sCode":  "0",
			"sMsg":   "",
		}})
	}))
	defer srv.Close()

	tr := newTestOKXTrader(srv, "long_short_mode")
	if err := tr.SetStopLoss("BTCUSDT", "LONG", 0.05, 45123.47); err != nil {
		t.Fatalf("SetStopLoss failed: %v", err)
	}
	if algoBodies[0]["slTriggerPx"] != "45123.5" || algoBodies[0]["sz"] != "5" || algoBodies[0]["posSide"] != "long" {
		t.Fatalf("unexpected dual-mode SL body: %+v", algoBodies[0])
	}

	rejectNext = true
	if err := tr.SetStopLoss("BTCUSDT", "LONG", 0.05, 45123.47); err == nil {
		t.Fatalf("expected SetStopLoss to fail when data[0].sCode != 0")
	}

	// net_mode omits posSide and sets reduceOnly=true
	rejectNext = false
	trNet := newTestOKXTrader(srv, "net_mode")
	if err := trNet.SetTakeProfit("BTCUSDT", "SHORT", 0.05, 41000.14); err != nil {
		t.Fatalf("SetTakeProfit net_mode failed: %v", err)
	}
	tp := algoBodies[len(algoBodies)-1]
	if _, hasPosSide := tp["posSide"]; hasPosSide {
		t.Fatalf("net_mode should omit posSide: %+v", tp)
	}
	if tp["reduceOnly"] != true || tp["tpTriggerPx"] != "41000.1" {
		t.Fatalf("unexpected net_mode TP body: %+v", tp)
	}
}

func TestOKXCancelAlgoOrders_SelectiveSLAndTP(t *testing.T) {
	var canceledIDs []string

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case okxAlgoPendingPath:
			writeOKXJSON(t, w, "0", "", []map[string]string{
				{"algoId": "algo-sl", "instId": "BTC-USDT-SWAP", "slTriggerPx": "43000"},
				{"algoId": "algo-tp", "instId": "BTC-USDT-SWAP", "tpTriggerPx": "52000"},
			})
		case okxCancelAlgoPath:
			raw, _ := io.ReadAll(r.Body)
			var reqs []map[string]string
			_ = json.Unmarshal(raw, &reqs)
			for _, req := range reqs {
				canceledIDs = append(canceledIDs, req["algoId"])
			}
			writeOKXJSON(t, w, "0", "", []map[string]string{{"algoId": reqs[0]["algoId"], "sCode": "0", "sMsg": ""}})
		default:
			t.Fatalf("unexpected path: %s", r.URL.Path)
		}
	}))
	defer srv.Close()

	tr := newTestOKXTrader(srv, "long_short_mode")

	if err := tr.CancelStopLossOrders("BTCUSDT"); err != nil {
		t.Fatalf("CancelStopLossOrders failed: %v", err)
	}
	if len(canceledIDs) != 1 || canceledIDs[0] != "algo-sl" {
		t.Fatalf("expected only algo-sl canceled, got %v", canceledIDs)
	}

	canceledIDs = nil
	if err := tr.CancelTakeProfitOrders("BTCUSDT"); err != nil {
		t.Fatalf("CancelTakeProfitOrders failed: %v", err)
	}
	if len(canceledIDs) != 1 || canceledIDs[0] != "algo-tp" {
		t.Fatalf("expected only algo-tp canceled, got %v", canceledIDs)
	}

	canceledIDs = nil
	if err := tr.CancelStopOrders("BTCUSDT"); err != nil {
		t.Fatalf("CancelStopOrders failed: %v", err)
	}
	if len(canceledIDs) != 2 || canceledIDs[0] != "algo-sl" || canceledIDs[1] != "algo-tp" {
		t.Fatalf("expected both algo-sl and algo-tp canceled, got %v", canceledIDs)
	}
}

func TestOKXMarginModeAndLeverageByPositionMode(t *testing.T) {
	type levCall struct {
		InstID  string `json:"instId"`
		Lever   string `json:"lever"`
		MgnMode string `json:"mgnMode"`
		PosSide string `json:"posSide"`
	}
	var levCalls []levCall
	var orderBodies []map[string]interface{}
	var algoBodies []map[string]interface{}

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case okxLeveragePath:
			raw, _ := io.ReadAll(r.Body)
			var req levCall
			if err := json.Unmarshal(raw, &req); err != nil {
				t.Fatalf("decode leverage body: %v", err)
			}
			levCalls = append(levCalls, req)
			writeOKXJSON(t, w, "0", "", []map[string]string{{"instId": req.InstID, "lever": req.Lever}})
		case okxPendingOrdersPath, okxAlgoPendingPath:
			writeOKXJSON(t, w, "0", "", []interface{}{})
		case okxOrderPath:
			raw, _ := io.ReadAll(r.Body)
			var body map[string]interface{}
			_ = json.Unmarshal(raw, &body)
			orderBodies = append(orderBodies, body)
			writeOKXJSON(t, w, "0", "", []map[string]string{{"ordId": "ord-1", "clOrdId": "c1", "sCode": "0", "sMsg": ""}})
		case okxAlgoOrderPath:
			raw, _ := io.ReadAll(r.Body)
			var body map[string]interface{}
			_ = json.Unmarshal(raw, &body)
			algoBodies = append(algoBodies, body)
			writeOKXJSON(t, w, "0", "", []map[string]string{{"algoId": "alg-1", "sCode": "0", "sMsg": ""}})
		default:
			t.Fatalf("unexpected path: %s", r.URL.Path)
		}
	}))
	defer srv.Close()

	addExtraInstruments := func(tr *OKXTrader) {
		tr.instrumentsCache["ETH-USDT-SWAP"] = &OKXInstrument{InstID: "ETH-USDT-SWAP", CtVal: 0.1, LotSz: 1, TickSz: 0.1}
		tr.instrumentsCache["SOL-USDT-SWAP"] = &OKXInstrument{InstID: "SOL-USDT-SWAP", CtVal: 1, LotSz: 1, TickSz: 0.01}
	}

	// 1. long_short_mode + isolated => SetLeverage sends 2 requests with posSide=long/short, OpenLong & SetStopLoss send tdMode=isolated
	trHedge := newTestOKXTrader(srv, "long_short_mode")
	addExtraInstruments(trHedge)
	if err := trHedge.SetMarginMode("BTCUSDT", false); err != nil {
		t.Fatalf("SetMarginMode BTCUSDT isolated failed: %v", err)
	}
	if _, err := trHedge.OpenLong("BTCUSDT", 0.05, 10); err != nil {
		t.Fatalf("OpenLong BTCUSDT failed: %v", err)
	}
	if err := trHedge.SetStopLoss("BTCUSDT", "LONG", 0.05, 45000); err != nil {
		t.Fatalf("SetStopLoss BTCUSDT failed: %v", err)
	}
	if len(levCalls) != 2 ||
		levCalls[0].MgnMode != "isolated" || levCalls[0].PosSide != "long" ||
		levCalls[1].MgnMode != "isolated" || levCalls[1].PosSide != "short" {
		t.Fatalf("expected 2 isolated hedge set-leverage calls, got %+v", levCalls)
	}
	if len(orderBodies) != 1 || orderBodies[0]["tdMode"] != "isolated" {
		t.Fatalf("expected OpenLong tdMode=isolated, got %+v", orderBodies)
	}
	if len(algoBodies) != 1 || algoBodies[0]["tdMode"] != "isolated" {
		t.Fatalf("expected SetStopLoss tdMode=isolated, got %+v", algoBodies)
	}

	// 2. net_mode + isolated => SetLeverage sends 1 request WITHOUT posSide
	levCalls = nil
	trNet := newTestOKXTrader(srv, "net_mode")
	addExtraInstruments(trNet)
	if err := trNet.SetMarginMode("ETHUSDT", false); err != nil {
		t.Fatalf("SetMarginMode ETHUSDT isolated failed: %v", err)
	}
	if err := trNet.SetLeverage("ETHUSDT", 5); err != nil {
		t.Fatalf("SetLeverage ETHUSDT net_mode failed: %v", err)
	}
	if len(levCalls) != 1 || levCalls[0].MgnMode != "isolated" || levCalls[0].PosSide != "" {
		t.Fatalf("expected 1 isolated net_mode set-leverage without posSide, got %+v", levCalls)
	}

	// 3. cross margin => SetLeverage sends 1 request with mgnMode=cross and NO posSide, OpenLong sends tdMode=cross
	levCalls = nil
	orderBodies = nil
	if err := trHedge.SetMarginMode("SOLUSDT", true); err != nil {
		t.Fatalf("SetMarginMode SOLUSDT cross failed: %v", err)
	}
	if _, err := trHedge.OpenLong("SOLUSDT", 2, 7); err != nil {
		t.Fatalf("OpenLong SOLUSDT failed: %v", err)
	}
	if len(levCalls) != 1 || levCalls[0].MgnMode != "cross" || levCalls[0].PosSide != "" {
		t.Fatalf("expected 1 cross set-leverage without posSide, got %+v", levCalls)
	}
	if len(orderBodies) != 1 || orderBodies[0]["tdMode"] != "cross" {
		t.Fatalf("expected OpenLong tdMode=cross, got %+v", orderBodies)
	}
}
