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
