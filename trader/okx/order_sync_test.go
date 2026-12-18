package okx

import (
	"fmt"
	"math"
	"net/http"
	"net/http/httptest"
	"bunnytrade/store"
	"path/filepath"
	"testing"
	"time"
)

func newOKXFillsTestServer(t *testing.T, fills []map[string]interface{}) *httptest.Server {
	t.Helper()
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/v5/trade/fills-history" {
			t.Fatalf("unexpected path: %s", r.URL.Path)
		}
		writeOKXJSON(t, w, "0", "", fills)
	}))
}

func TestOKXSyncOrders_NetModeShortRoundTrip(t *testing.T) {
	baseTs := time.Now().UTC().UnixMilli() + 1000
	srv := newOKXFillsTestServer(t, []map[string]interface{}{
		{
			"instId":   "DOGE-USDT-SWAP",
			"tradeId":  "okx-open-short",
			"ordId":    "ord-1",
			"billId":   "b-1",
			"side":     "sell",
			"posSide":  "net",
			"fillPx":   "0.10",
			"fillSz":   "10",
			"fee":      "-0.01",
			"feeCcy":   "USDT",
			"fillPnl":  "0",
			"ts":       fmt.Sprintf("%d", baseTs),
			"execType": "T",
		},
		{
			"instId":   "DOGE-USDT-SWAP",
			"tradeId":  "okx-close-short",
			"ordId":    "ord-2",
			"billId":   "b-2",
			"side":     "buy",
			"posSide":  "net",
			"fillPx":   "0.115",
			"fillSz":   "10",
			"fee":      "-0.01",
			"feeCcy":   "USDT",
			"fillPnl":  "-1.5",
			"ts":       fmt.Sprintf("%d", baseTs+1000),
			"execType": "T",
		},
	})
	defer srv.Close()

	tr := newTestOKXTrader(srv, "net_mode")
	tr.instrumentsCache["DOGE-USDT-SWAP"] = &OKXInstrument{InstID: "DOGE-USDT-SWAP", CtVal: 10, LotSz: 1, TickSz: 0.0001}

	st, err := store.New(filepath.Join(t.TempDir(), "okx_net_sync.db"))
	if err != nil {
		t.Fatalf("failed to init store: %v", err)
	}

	traderID := "trader-okx-net"
	if err := tr.SyncOrdersFromOKX(traderID, "ex-okx-net", "okx", st); err != nil {
		t.Fatalf("SyncOrdersFromOKX failed: %v", err)
	}

	openPos, err := st.Position().GetOpenPositions(traderID)
	if err != nil || len(openPos) != 0 {
		t.Fatalf("expected 0 open positions, got=%+v err=%v", openPos, err)
	}

	closed, err := st.Position().GetClosedPositions(traderID, 10)
	if err != nil || len(closed) != 1 {
		t.Fatalf("expected 1 closed position, got=%+v err=%v", closed, err)
	}
	if closed[0].Side != "SHORT" || math.Abs(closed[0].RealizedPnL-(-1.5)) > 1e-6 {
		t.Fatalf("expected closed SHORT with RealizedPnL=-1.5, got=%+v", closed[0])
	}

	orders, err := st.Order().GetTraderOrders(traderID, 10)
	if err != nil {
		t.Fatalf("GetTraderOrders failed: %v", err)
	}
	actions := make(map[string]string, len(orders))
	for _, o := range orders {
		actions[o.ExchangeOrderID] = o.OrderAction
	}
	if actions["okx-open-short"] != "open_short" || actions["okx-close-short"] != "close_short" {
		t.Fatalf("unexpected order actions: %+v", actions)
	}
}

func TestOKXSyncOrders_NetModeOrphanCloseDoesNotCreateOpen(t *testing.T) {
	baseTs := time.Now().UTC().UnixMilli() + 1000
	srv := newOKXFillsTestServer(t, []map[string]interface{}{
		{
			"instId":   "BTC-USDT-SWAP",
			"tradeId":  "okx-orphan-close",
			"ordId":    "ord-9",
			"billId":   "b-9",
			"side":     "buy",
			"posSide":  "net",
			"fillPx":   "50000",
			"fillSz":   "1",
			"fee":      "-0.5",
			"feeCcy":   "USDT",
			"fillPnl":  "-2.0",
			"ts":       fmt.Sprintf("%d", baseTs),
			"execType": "T",
		},
	})
	defer srv.Close()

	tr := newTestOKXTrader(srv, "net_mode")
	st, err := store.New(filepath.Join(t.TempDir(), "okx_orphan_sync.db"))
	if err != nil {
		t.Fatalf("failed to init store: %v", err)
	}

	traderID := "trader-okx-orphan"
	if err := tr.SyncOrdersFromOKX(traderID, "ex-okx-orphan", "okx", st); err != nil {
		t.Fatalf("SyncOrdersFromOKX failed: %v", err)
	}

	openPos, err := st.Position().GetOpenPositions(traderID)
	if err != nil || len(openPos) != 0 {
		t.Fatalf("expected 0 open positions for orphan close, got=%+v err=%v", openPos, err)
	}
	orders, err := st.Order().GetTraderOrders(traderID, 10)
	if err != nil || len(orders) != 1 || orders[0].OrderAction != "close_short" {
		t.Fatalf("expected close_short order action, got=%+v err=%v", orders, err)
	}
}

func TestOKXSyncOrders_HedgeModeBreakevenClose(t *testing.T) {
	srv := newOKXFillsTestServer(t, []map[string]interface{}{
		{
			"instId":   "BTC-USDT-SWAP",
			"tradeId":  "okx-hedge-be",
			"ordId":    "ord-10",
			"billId":   "b-10",
			"side":     "buy",
			"posSide":  "short",
			"fillPx":   "50000",
			"fillSz":   "1",
			"fee":      "-0.5",
			"feeCcy":   "USDT",
			"fillPnl":  "0",
			"ts":       fmt.Sprintf("%d", time.Now().UTC().UnixMilli()+1000),
			"execType": "M",
		},
	})
	defer srv.Close()

	tr := newTestOKXTrader(srv, "long_short_mode")
	trades, err := tr.GetTrades(time.Now().Add(-time.Hour), 100)
	if err != nil {
		t.Fatalf("GetTrades failed: %v", err)
	}
	if len(trades) != 1 || trades[0].OrderAction != "close_short" {
		t.Fatalf("expected close_short in hedge mode breakeven, got %+v", trades)
	}
}
