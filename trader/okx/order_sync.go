package okx

import (
	"encoding/json"
	"fmt"
	"bunnytrade/logger"
	"bunnytrade/market"
	"bunnytrade/store"
	"bunnytrade/trader/syncctl"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

var (
	okxSyncMu    sync.Mutex
	okxSyncState = make(map[string]int64) // exchangeID -> last synced fill timestamp (Unix ms)
)

func resolveOKXSyncStartMs(exchangeID string, orderStore *store.OrderStore) int64 {
	okxSyncMu.Lock()
	defer okxSyncMu.Unlock()

	if ts, ok := okxSyncState[exchangeID]; ok && ts > 0 {
		return ts
	}
	if orderStore != nil {
		if lastMs, err := orderStore.GetLastFillTimeByExchange(exchangeID); err == nil && lastMs > 0 {
			okxSyncState[exchangeID] = lastMs
			return lastMs
		}
	}
	nowMs := time.Now().UTC().UnixMilli()
	okxSyncState[exchangeID] = nowMs
	return nowMs
}

func updateOKXSyncWatermark(exchangeID string, lastMs int64) {
	if lastMs <= 0 {
		return
	}
	okxSyncMu.Lock()
	defer okxSyncMu.Unlock()
	if lastMs > okxSyncState[exchangeID] {
		okxSyncState[exchangeID] = lastMs
	}
}

// OKXTrade represents a trade record from OKX fills history
type OKXTrade struct {
	InstID      string
	Symbol      string
	TradeID     string
	OrderID     string
	Side        string // buy or sell
	PosSide     string // long or short
	FillPrice   float64
	FillQty     float64 // In contracts
	FillQtyBase float64 // In base asset (BTC, ETH, etc)
	Fee         float64
	FeeAsset    string
	ExecTime    time.Time
	IsMaker     bool
	RealizedPnL float64
	OrderType   string
	OrderAction string // open_long, open_short, close_long, close_short
}

// GetTrades retrieves trade/fill records from OKX with cursor pagination (up to 5 pages x 100 = 500 trades).
func (t *OKXTrader) GetTrades(startTime time.Time, limit int) ([]OKXTrade, error) {
	if limit <= 0 {
		limit = 100
	}
	if limit > 100 {
		limit = 100 // OKX max limit is 100
	}

	const maxPages = 5
	startMs := int64(0)
	if !startTime.IsZero() {
		startMs = startTime.UnixMilli()
	}

	var trades []OKXTrade
	afterBillID := ""

	for page := 0; page < maxPages; page++ {
		path := fmt.Sprintf("/api/v5/trade/fills-history?instType=SWAP&limit=%d", limit)
		if startMs > 0 {
			path += fmt.Sprintf("&begin=%d", startMs)
		}
		if afterBillID != "" {
			path += "&after=" + afterBillID
		}

		data, err := t.doRequest("GET", path, nil)
		if err != nil {
			if page > 0 {
				break
			}
			return nil, fmt.Errorf("failed to get fills history: %w", err)
		}

		var fills []struct {
			InstID   string `json:"instId"`   // e.g., "BTC-USDT-SWAP"
			TradeID  string `json:"tradeId"`  // Trade ID
			OrdID    string `json:"ordId"`    // Order ID
			BillID   string `json:"billId"`   // Bill ID
			Side     string `json:"side"`     // buy or sell
			PosSide  string `json:"posSide"`  // long, short, or net
			FillPx   string `json:"fillPx"`   // Fill price
			FillSz   string `json:"fillSz"`   // Fill size (contracts)
			Fee      string `json:"fee"`      // Fee (negative for cost)
			FeeCcy   string `json:"feeCcy"`   // Fee currency
			FillPnl  string `json:"fillPnl"`  // Realized PnL
			Ts       string `json:"ts"`       // Trade timestamp (ms)
			ExecType string `json:"execType"` // T: taker, M: maker
			Tag      string `json:"tag"`      // Order tag
		}

		if err := json.Unmarshal(data, &fills); err != nil {
			return nil, fmt.Errorf("failed to parse fills: %w", err)
		}
		if len(fills) == 0 {
			break
		}

		hitOlderThanStart := false
		for _, fill := range fills {
			fillPrice, _ := strconv.ParseFloat(fill.FillPx, 64)
			fillSz, _ := strconv.ParseFloat(fill.FillSz, 64)
			fee, _ := strconv.ParseFloat(fill.Fee, 64)
			fillPnl, _ := strconv.ParseFloat(fill.FillPnl, 64)
			ts, _ := strconv.ParseInt(fill.Ts, 10, 64)

			if startMs > 0 && ts < startMs {
				hitOlderThanStart = true
				continue
			}

			// Convert symbol: BTC-USDT-SWAP -> BTCUSDT
			symbol := t.convertSymbolBack(fill.InstID)

			// Convert contract count to base asset quantity
			fillQtyBase := fillSz
			inst, err := t.getInstrument(symbol)
			if err == nil && inst.CtVal > 0 {
				fillQtyBase = fillSz * inst.CtVal
			}

			orderAction := "open_long"
			posSide := strings.ToLower(fill.PosSide)
			side := strings.ToLower(fill.Side)

			if posSide == "long" {
				if side == "buy" {
					orderAction = "open_long"
				} else {
					orderAction = "close_long"
				}
			} else if posSide == "short" {
				if side == "sell" {
					orderAction = "open_short"
				} else {
					orderAction = "close_short"
				}
			} else {
				if fillPnl != 0 {
					if side == "buy" {
						orderAction = "close_short"
					} else {
						orderAction = "close_long"
					}
				} else if side == "buy" {
					orderAction = "open_long"
				} else {
					orderAction = "open_short"
				}
			}

			trades = append(trades, OKXTrade{
				InstID:      fill.InstID,
				Symbol:      symbol,
				TradeID:     fill.TradeID,
				OrderID:     fill.OrdID,
				Side:        fill.Side,
				PosSide:     fill.PosSide,
				FillPrice:   fillPrice,
				FillQty:     fillSz,
				FillQtyBase: fillQtyBase,
				Fee:         -fee, // OKX returns negative fee
				FeeAsset:    fill.FeeCcy,
				ExecTime:    time.UnixMilli(ts).UTC(),
				IsMaker:     fill.ExecType == "M",
				RealizedPnL: fillPnl,
				OrderType:   "MARKET",
				OrderAction: orderAction,
			})
		}

		lastBillID := fills[len(fills)-1].BillID
		if hitOlderThanStart || len(fills) < limit || lastBillID == "" || lastBillID == afterBillID {
			break
		}
		afterBillID = lastBillID
	}

	return trades, nil
}

type okxTradeLeg struct {
	OrderAction  string
	PositionSide string
	Qty          float64
	Fee          float64
	ProfitLoss   float64
}

func resolveOKXTradeLegs(trade OKXTrade, openLongQty, openShortQty float64) []okxTradeLeg {
	posSideLower := strings.ToLower(strings.TrimSpace(trade.PosSide))
	if posSideLower == "long" || posSideLower == "short" {
		posSide := "LONG"
		if posSideLower == "short" {
			posSide = "SHORT"
		}
		return []okxTradeLeg{{
			OrderAction:  trade.OrderAction,
			PositionSide: posSide,
			Qty:          trade.FillQtyBase,
			Fee:          trade.Fee,
			ProfitLoss:   trade.RealizedPnL,
		}}
	}

	// net_mode (one-way): infer open vs close from active open positions + realized PnL
	const qtyTol = 1e-8
	sideLower := strings.ToLower(strings.TrimSpace(trade.Side))
	if sideLower == "sell" {
		if openLongQty > qtyTol {
			if trade.FillQtyBase > openLongQty+qtyTol {
				leg1Fee := trade.Fee * (openLongQty / trade.FillQtyBase)
				return []okxTradeLeg{
					{
						OrderAction:  "close_long",
						PositionSide: "LONG",
						Qty:          openLongQty,
						Fee:          leg1Fee,
						ProfitLoss:   trade.RealizedPnL,
					},
					{
						OrderAction:  "open_short",
						PositionSide: "SHORT",
						Qty:          trade.FillQtyBase - openLongQty,
						Fee:          trade.Fee - leg1Fee,
						ProfitLoss:   0,
					},
				}
			}
			return []okxTradeLeg{{
				OrderAction:  "close_long",
				PositionSide: "LONG",
				Qty:          trade.FillQtyBase,
				Fee:          trade.Fee,
				ProfitLoss:   trade.RealizedPnL,
			}}
		}
		if trade.RealizedPnL != 0 {
			return []okxTradeLeg{{
				OrderAction:  "close_long",
				PositionSide: "LONG",
				Qty:          trade.FillQtyBase,
				Fee:          trade.Fee,
				ProfitLoss:   trade.RealizedPnL,
			}}
		}
		return []okxTradeLeg{{
			OrderAction:  "open_short",
			PositionSide: "SHORT",
			Qty:          trade.FillQtyBase,
			Fee:          trade.Fee,
			ProfitLoss:   trade.RealizedPnL,
		}}
	}

	// buy in net_mode
	if openShortQty > qtyTol {
		if trade.FillQtyBase > openShortQty+qtyTol {
			leg1Fee := trade.Fee * (openShortQty / trade.FillQtyBase)
			return []okxTradeLeg{
				{
					OrderAction:  "close_short",
					PositionSide: "SHORT",
					Qty:          openShortQty,
					Fee:          leg1Fee,
					ProfitLoss:   trade.RealizedPnL,
				},
				{
					OrderAction:  "open_long",
					PositionSide: "LONG",
					Qty:          trade.FillQtyBase - openShortQty,
					Fee:          trade.Fee - leg1Fee,
					ProfitLoss:   0,
				},
			}
		}
		return []okxTradeLeg{{
			OrderAction:  "close_short",
			PositionSide: "SHORT",
			Qty:          trade.FillQtyBase,
			Fee:          trade.Fee,
			ProfitLoss:   trade.RealizedPnL,
		}}
	}
	if trade.RealizedPnL != 0 {
		return []okxTradeLeg{{
			OrderAction:  "close_short",
			PositionSide: "SHORT",
			Qty:          trade.FillQtyBase,
			Fee:          trade.Fee,
			ProfitLoss:   trade.RealizedPnL,
		}}
	}
	return []okxTradeLeg{{
		OrderAction:  "open_long",
		PositionSide: "LONG",
		Qty:          trade.FillQtyBase,
		Fee:          trade.Fee,
		ProfitLoss:   trade.RealizedPnL,
	}}
}

// SyncOrdersFromOKX syncs OKX exchange order history to local database using watermark incremental resume.
// Also creates/updates position records to ensure orders/fills/positions data consistency
// exchangeID: Exchange account UUID (from exchanges.id)
// exchangeType: Exchange type ("okx")
func (t *OKXTrader) SyncOrdersFromOKX(traderID string, exchangeID string, exchangeType string, st *store.Store) error {
	if st == nil {
		return fmt.Errorf("store is nil")
	}

	orderStore := st.Order()
	startMs := resolveOKXSyncStartMs(exchangeID, orderStore)
	startTime := time.UnixMilli(startMs).UTC()

	logger.Infof("🔄 Syncing OKX trades from watermark: %s", startTime.Format(time.RFC3339))

	// Use GetTrades method to fetch trade records
	trades, err := t.GetTrades(startTime, 100)
	if err != nil {
		return fmt.Errorf("failed to get trades: %w", err)
	}

	logger.Infof("📥 Received %d trades from OKX", len(trades))

	// Sort trades by time ASC (oldest first) for proper position building
	sort.Slice(trades, func(i, j int) bool {
		ti, tj := trades[i].ExecTime.UnixMilli(), trades[j].ExecTime.UnixMilli()
		if ti != tj {
			return ti < tj
		}
		return trades[i].TradeID < trades[j].TradeID
	})

	// Process trades one by one (no transaction to avoid deadlock)
	positionStore := st.Position()
	posBuilder := store.NewPositionBuilder(positionStore)
	syncedCount := 0

	for _, trade := range trades {
		// Check if trade already exists (use exchangeID which is UUID, not exchange type)
		existing, err := orderStore.GetOrderByExchangeID(exchangeID, trade.TradeID)
		if err == nil && existing != nil {
			continue // Order already exists, skip
		}

		// Normalize symbol
		symbol := market.Normalize(trade.Symbol)

		var openLongQty, openShortQty float64
		if posSideLower := strings.ToLower(strings.TrimSpace(trade.PosSide)); posSideLower != "long" && posSideLower != "short" {
			if openLongPos, lerr := positionStore.GetOpenPositionBySymbol(traderID, symbol, "LONG"); lerr == nil && openLongPos != nil {
				openLongQty = openLongPos.Quantity
			}
			if openShortPos, serr := positionStore.GetOpenPositionBySymbol(traderID, symbol, "SHORT"); serr == nil && openShortPos != nil {
				openShortQty = openShortPos.Quantity
			}
		}

		legs := resolveOKXTradeLegs(trade, openLongQty, openShortQty)
		orderAction := legs[0].OrderAction
		positionSide := legs[0].PositionSide

		// Normalize side for storage
		side := strings.ToUpper(trade.Side)

		// Create order record - use UTC time in milliseconds to avoid timezone issues
		execTimeMs := trade.ExecTime.UTC().UnixMilli()
		orderRecord := &store.TraderOrder{
			TraderID:        traderID,
			ExchangeID:      exchangeID,   // UUID
			ExchangeType:    exchangeType, // Exchange type
			ExchangeOrderID: trade.TradeID,
			Symbol:          symbol,
			Side:            side,
			PositionSide:    positionSide,
			Type:            trade.OrderType,
			OrderAction:     orderAction,
			Quantity:        trade.FillQtyBase,
			Price:           trade.FillPrice,
			Status:          "FILLED",
			FilledQuantity:  trade.FillQtyBase,
			AvgFillPrice:    trade.FillPrice,
			Commission:      trade.Fee,
			FilledAt:        execTimeMs,
			CreatedAt:       execTimeMs,
			UpdatedAt:       execTimeMs,
		}

		// Insert order record
		if err := orderStore.CreateOrder(orderRecord); err != nil {
			logger.Infof("  ⚠️ Failed to sync trade %s: %v", trade.TradeID, err)
			continue
		}

		// Create fill record - use UTC time in milliseconds
		fillRecord := &store.TraderFill{
			TraderID:        traderID,
			ExchangeID:      exchangeID,   // UUID
			ExchangeType:    exchangeType, // Exchange type
			OrderID:         orderRecord.ID,
			ExchangeOrderID: trade.OrderID,
			ExchangeTradeID: trade.TradeID,
			Symbol:          symbol,
			Side:            side,
			Price:           trade.FillPrice,
			Quantity:        trade.FillQtyBase,
			QuoteQuantity:   trade.FillPrice * trade.FillQtyBase,
			Commission:      trade.Fee,
			CommissionAsset: trade.FeeAsset,
			RealizedPnL:     trade.RealizedPnL,
			IsMaker:         trade.IsMaker,
			CreatedAt:       execTimeMs,
		}

		if err := orderStore.CreateFill(fillRecord); err != nil {
			logger.Infof("  ⚠️ Failed to sync fill for trade %s: %v", trade.TradeID, err)
		}

		// Create/update position record using PositionBuilder
		for _, leg := range legs {
			if err := posBuilder.ProcessTrade(
				traderID, exchangeID, exchangeType,
				symbol, leg.PositionSide, leg.OrderAction,
				leg.Qty, trade.FillPrice, leg.Fee, leg.ProfitLoss,
				execTimeMs, trade.TradeID,
			); err != nil {
				logger.Infof("  ⚠️ Failed to sync position for trade %s (%s): %v", trade.TradeID, leg.OrderAction, err)
			} else {
				logger.Infof("  📍 Position updated for trade: %s (action: %s, side: %s, qty: %.6f)", trade.TradeID, leg.OrderAction, leg.PositionSide, leg.Qty)
			}
		}

		syncedCount++
		logger.Infof("  ✅ Synced trade: %s %s %s qty=%.6f price=%.6f fee=%.6f action=%s",
			trade.TradeID, trade.Symbol, side, trade.FillQtyBase, trade.FillPrice, trade.Fee, trade.OrderAction)
	}

	if len(trades) > 0 {
		updateOKXSyncWatermark(exchangeID, trades[len(trades)-1].ExecTime.UTC().UnixMilli())
	}

	logger.Infof("✅ OKX order sync completed: %d new trades synced", syncedCount)
	return nil
}

// StartOrderSync starts background order sync task for OKX
func (t *OKXTrader) StartOrderSync(traderID string, exchangeID string, exchangeType string, st *store.Store, interval time.Duration) {
	ctx := syncctl.Start(traderID)
	ticker := time.NewTicker(interval)
	go func() {
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				logger.Infof("⏹ OKX order sync stopped")
				return
			case <-ticker.C:
				if err := t.SyncOrdersFromOKX(traderID, exchangeID, exchangeType, st); err != nil {
					logger.Infof("⚠️  OKX order sync failed: %v", err)
				}
			}
		}
	}()
	logger.Infof("🔄 OKX order sync started (interval: %v)", interval)
}
