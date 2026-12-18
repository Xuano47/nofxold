package bitget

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

func newFillHistoryTestServer(t *testing.T, fills []map[string]interface{}) *httptest.Server {
	t.Helper()
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/v2/mix/order/fill-history" {
			t.Fatalf("unexpected path: %s", r.URL.Path)
		}
		writeBitgetJSON(t, w, "00000", "success", map[string]interface{}{
			"fillList": fills,
		})
	}))
}

func TestBitgetSyncOrders_OneWayShortRoundTrip_DOGE(t *testing.T) {
	baseTs := time.Now().UTC().UnixMilli() + 1000
	srv := newFillHistoryTestServer(t, []map[string]interface{}{
		{
			"tradeId":    "t-open-short",
			"symbol":     "DOGEUSDT",
			"orderId":    "ord-1",
			"side":       "sell",
			"price":      "0.04572",
			"baseVolume": "262",
			"profit":     "0",
			"cTime":      fmt.Sprintf("%d", baseTs),
			"tradeSide":  "sell_single",
			"feeDetail":  []map[string]string{{"feeCoin": "USDT", "totalFee": "-0.005"}},
		},
		{
			"tradeId":    "t-close-short-1",
			"symbol":     "DOGEUSDT",
			"orderId":    "ord-2",
			"side":       "buy",
			"price":      "0.04574",
			"baseVolume": "125",
			"profit":     "-0.0025",
			"cTime":      fmt.Sprintf("%d", baseTs+500),
			"tradeSide":  "buy_single",
			"feeDetail":  []map[string]string{{"feeCoin": "USDT", "totalFee": "-0.0025"}},
		},
		{
			"tradeId":    "t-close-short-2",
			"symbol":     "DOGEUSDT",
			"orderId":    "ord-2",
			"side":       "buy",
			"price":      "0.04574",
			"baseVolume": "137",
			"profit":     "-0.00274",
			"cTime":      fmt.Sprintf("%d", baseTs+500),
			"tradeSide":  "buy_single",
			"feeDetail":  []map[string]string{{"feeCoin": "USDT", "totalFee": "-0.0025"}},
		},
	})
	defer srv.Close()

	st, err := store.New(filepath.Join(t.TempDir(), "bitget_sync.db"))
	if err != nil {
		t.Fatalf("failed to init store: %v", err)
	}

	tr := newTestBitgetTrader(srv)
	traderID := "trader-doge"
	exchangeID := "ex-doge"

	if err := tr.SyncOrdersFromBitget(traderID, exchangeID, "bitget", st); err != nil {
		t.Fatalf("SyncOrdersFromBitget failed: %v", err)
	}

	openLong, err := st.Position().GetOpenPositionBySymbol(traderID, "DOGEUSDT", "LONG")
	if err != nil || openLong != nil {
		t.Fatalf("expected no open LONG position, got=%+v err=%v", openLong, err)
	}
	openShort, err := st.Position().GetOpenPositionBySymbol(traderID, "DOGEUSDT", "SHORT")
	if err != nil || openShort != nil {
		t.Fatalf("expected no open SHORT position, got=%+v err=%v", openShort, err)
	}

	closed, err := st.Position().GetClosedPositions(traderID, 10)
	if err != nil {
		t.Fatalf("GetClosedPositions failed: %v", err)
	}
	if len(closed) != 1 {
		t.Fatalf("expected 1 closed position, got %d: %+v", len(closed), closed)
	}
	if closed[0].Side != "SHORT" || closed[0].EntryPrice != 0.04572 || closed[0].ExitPrice != 0.04574 {
		t.Fatalf("unexpected closed position: %+v", closed[0])
	}
	if math.Abs(closed[0].RealizedPnL-(-0.00524)) > 1e-6 {
		t.Fatalf("expected RealizedPnL=-0.00524, got %.8f", closed[0].RealizedPnL)
	}

	orders, err := st.Order().GetTraderOrders(traderID, 10)
	if err != nil {
		t.Fatalf("GetTraderOrders failed: %v", err)
	}
	actionsByTrade := make(map[string]string, len(orders))
	for _, o := range orders {
		actionsByTrade[o.ExchangeOrderID] = o.OrderAction
	}
	if actionsByTrade["t-open-short"] != "open_short" ||
		actionsByTrade["t-close-short-1"] != "close_short" ||
		actionsByTrade["t-close-short-2"] != "close_short" {
		t.Fatalf("unexpected stored order actions: %+v", actionsByTrade)
	}
}

func TestBitgetSyncOrders_OneWayLongRoundTripBreakeven(t *testing.T) {
	baseTs := time.Now().UTC().UnixMilli() + 1000
	srv := newFillHistoryTestServer(t, []map[string]interface{}{
		{
			"tradeId":    "l-open",
			"symbol":     "BTCUSDT",
			"orderId":    "o1",
			"side":       "buy",
			"price":      "100",
			"baseVolume": "10",
			"profit":     "0",
			"cTime":      fmt.Sprintf("%d", baseTs),
			"tradeSide":  "buy_single",
		},
		{
			"tradeId":    "l-close",
			"symbol":     "BTCUSDT",
			"orderId":    "o2",
			"side":       "sell",
			"price":      "100",
			"baseVolume": "10",
			"profit":     "0",
			"cTime":      fmt.Sprintf("%d", baseTs+1000),
			"tradeSide":  "sell_single",
		},
	})
	defer srv.Close()

	st, err := store.New(filepath.Join(t.TempDir(), "bitget_long_sync.db"))
	if err != nil {
		t.Fatalf("failed to init store: %v", err)
	}

	tr := newTestBitgetTrader(srv)
	traderID := "trader-long"
	if err := tr.SyncOrdersFromBitget(traderID, "ex-long", "bitget", st); err != nil {
		t.Fatalf("SyncOrdersFromBitget failed: %v", err)
	}

	openPos, err := st.Position().GetOpenPositions(traderID)
	if err != nil || len(openPos) != 0 {
		t.Fatalf("expected 0 open positions, got=%+v err=%v", openPos, err)
	}
	closed, err := st.Position().GetClosedPositions(traderID, 10)
	if err != nil || len(closed) != 1 || closed[0].Side != "LONG" {
		t.Fatalf("expected 1 closed LONG position, got=%+v err=%v", closed, err)
	}
}

func TestBitgetSyncOrders_OneWayOrphanCloseShortDoesNotCreateOpenLong(t *testing.T) {
	srv := newFillHistoryTestServer(t, []map[string]interface{}{
		{
			"tradeId":    "orphan-close",
			"symbol":     "DOGEUSDT",
			"orderId":    "o-orphan",
			"side":       "buy",
			"price":      "0.04574",
			"baseVolume": "262",
			"profit":     "-0.00524",
			"cTime":      fmt.Sprintf("%d", time.Now().UTC().UnixMilli()+1000),
			"tradeSide":  "buy_single",
		},
	})
	defer srv.Close()

	st, err := store.New(filepath.Join(t.TempDir(), "bitget_orphan_sync.db"))
	if err != nil {
		t.Fatalf("failed to init store: %v", err)
	}

	tr := newTestBitgetTrader(srv)
	traderID := "trader-orphan"
	if err := tr.SyncOrdersFromBitget(traderID, "ex-orphan", "bitget", st); err != nil {
		t.Fatalf("SyncOrdersFromBitget failed: %v", err)
	}

	openPos, err := st.Position().GetOpenPositions(traderID)
	if err != nil || len(openPos) != 0 {
		t.Fatalf("expected 0 open positions (no phantom LONG), got=%+v err=%v", openPos, err)
	}
	orders, err := st.Order().GetTraderOrders(traderID, 10)
	if err != nil || len(orders) != 1 || orders[0].OrderAction != "close_short" {
		t.Fatalf("expected close_short order action, got=%+v err=%v", orders, err)
	}
}

func TestBitgetSyncOrders_OneWayPositionFlipAndReduceSingle(t *testing.T) {
	baseTs := time.Now().UTC().UnixMilli() + 1000
	srv := newFillHistoryTestServer(t, []map[string]interface{}{
		{
			"tradeId":    "flip-1",
			"symbol":     "SOLUSDT",
			"orderId":    "f1",
			"side":       "buy",
			"price":      "1.0",
			"baseVolume": "100",
			"profit":     "0",
			"cTime":      fmt.Sprintf("%d", baseTs),
			"tradeSide":  "buy_single",
		},
		{
			"tradeId":    "flip-2",
			"symbol":     "SOLUSDT",
			"orderId":    "f2",
			"side":       "sell",
			"price":      "1.1",
			"baseVolume": "150",
			"profit":     "10",
			"cTime":      fmt.Sprintf("%d", baseTs+1000),
			"tradeSide":  "sell_single",
		},
		{
			"tradeId":    "r1",
			"symbol":     "XRPUSDT",
			"orderId":    "r1",
			"side":       "buy",
			"price":      "0.5",
			"baseVolume": "10",
			"profit":     "1",
			"cTime":      fmt.Sprintf("%d", baseTs+2000),
			"tradeSide":  "reduce_buy_single",
		},
		{
			"tradeId":    "r2",
			"symbol":     "XRPUSDT",
			"orderId":    "r2",
			"side":       "sell",
			"price":      "0.6",
			"baseVolume": "10",
			"profit":     "2",
			"cTime":      fmt.Sprintf("%d", baseTs+3000),
			"tradeSide":  "reduce_sell_single",
		},
	})
	defer srv.Close()

	tr := newTestBitgetTrader(srv)
	trades, err := tr.GetTrades(time.Now().Add(-time.Hour), 100)
	if err != nil {
		t.Fatalf("GetTrades failed: %v", err)
	}
	if len(trades) != 4 || trades[2].OrderAction != "close_short" || trades[3].OrderAction != "close_long" {
		t.Fatalf("expected reduce_buy_single=close_short and reduce_sell_single=close_long, got %+v", trades)
	}

	st, err := store.New(filepath.Join(t.TempDir(), "bitget_flip_sync.db"))
	if err != nil {
		t.Fatalf("failed to init store: %v", err)
	}

	traderID := "trader-flip"
	if err := tr.SyncOrdersFromBitget(traderID, "ex-flip", "bitget", st); err != nil {
		t.Fatalf("SyncOrdersFromBitget failed: %v", err)
	}

	closed, err := st.Position().GetClosedPositions(traderID, 10)
	if err != nil || len(closed) != 1 {
		t.Fatalf("expected 1 closed LONG position, got=%+v err=%v", closed, err)
	}
	if closed[0].Side != "LONG" || math.Abs(closed[0].RealizedPnL-10.0) > 1e-6 {
		t.Fatalf("unexpected closed LONG position: %+v", closed[0])
	}

	openShort, err := st.Position().GetOpenPositionBySymbol(traderID, "SOLUSDT", "SHORT")
	if err != nil || openShort == nil {
		t.Fatalf("expected open SHORT position after flip, got=%+v err=%v", openShort, err)
	}
	if math.Abs(openShort.Quantity-50.0) > 1e-6 || math.Abs(openShort.EntryPrice-1.1) > 1e-6 {
		t.Fatalf("unexpected open SHORT position: %+v", openShort)
	}
	if got := fmt.Sprintf("%.1f", openShort.Quantity); got != "50.0" {
		t.Fatalf("unexpected formatted qty %s", got)
	}
}

func TestBitgetSyncOrders_WatermarkSkipsPreExistingFills(t *testing.T) {
	oldTs := time.Now().Add(-2 * time.Hour).UTC().UnixMilli()
	srv := newFillHistoryTestServer(t, []map[string]interface{}{
		{
			"tradeId":    "stale-fill-1",
			"symbol":     "BTCUSDT",
			"orderId":    "old-1",
			"side":       "buy",
			"price":      "50000",
			"baseVolume": "0.1",
			"profit":     "0",
			"cTime":      fmt.Sprintf("%d", oldTs),
			"tradeSide":  "buy_single",
		},
	})
	defer srv.Close()

	st, err := store.New(filepath.Join(t.TempDir(), "bitget_watermark.db"))
	if err != nil {
		t.Fatalf("failed to init store: %v", err)
	}

	tr := newTestBitgetTrader(srv)
	traderID := "trader-wm"
	if err := tr.SyncOrdersFromBitget(traderID, "ex-wm-fresh", "bitget", st); err != nil {
		t.Fatalf("SyncOrdersFromBitget failed: %v", err)
	}

	orders, err := st.Order().GetTraderOrders(traderID, 10)
	if err != nil || len(orders) != 0 {
		t.Fatalf("expected pre-existing fills older than trader start to be skipped, got=%+v err=%v", orders, err)
	}
}
