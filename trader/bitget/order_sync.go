package bitget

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
	bitgetSyncMu    sync.RWMutex
	bitgetSyncState = make(map[string]int64)
)

func resolveBitgetSyncStartMs(exchangeID string, orderStore *store.OrderStore) int64 {
	bitgetSyncMu.Lock()
	defer bitgetSyncMu.Unlock()

	if ts, ok := bitgetSyncState[exchangeID]; ok && ts > 0 {
		return ts
	}
	if orderStore != nil {
		if lastMs, err := orderStore.GetLastFillTimeByExchange(exchangeID); err == nil && lastMs > 0 {
			bitgetSyncState[exchangeID] = lastMs
			return lastMs
		}
	}
	nowMs := time.Now().UTC().UnixMilli()
	bitgetSyncState[exchangeID] = nowMs
	return nowMs
}

func updateBitgetSyncWatermark(exchangeID string, lastMs int64) {
	if lastMs <= 0 {
		return
	}
	bitgetSyncMu.Lock()
	defer bitgetSyncMu.Unlock()
	if lastMs > bitgetSyncState[exchangeID] {
		bitgetSyncState[exchangeID] = lastMs
	}
}

// BitgetTrade represents a trade record from Bitget fill history
type BitgetTrade struct {
	Symbol      string
	TradeID     string
	OrderID     string
	Side        string // buy or sell
	FillPrice   float64
	FillQty     float64
	Fee         float64
	FeeAsset    string
	ExecTime    time.Time
	ProfitLoss  float64
	OrderType   string
	TradeSide   string // buy_single, sell_single, reduce_buy_single, reduce_sell_single, open, close
	OrderAction string // open_long, open_short, close_long, close_short
}

// GetTrades retrieves trade/fill records from Bitget with cursor pagination (up to 5 pages x 100 = 500 trades).
func (t *BitgetTrader) GetTrades(startTime time.Time, limit int) ([]BitgetTrade, error) {
	if limit <= 0 {
		limit = 100
	}
	if limit > 100 {
		limit = 100 // Bitget max limit is 100
	}

	const maxPages = 5
	startMs := int64(0)
	if !startTime.IsZero() {
		startMs = startTime.UnixMilli()
	}

	// Bitget fill structure - supports both one-way and hedge mode
	type BitgetFill struct {
		TradeID    string `json:"tradeId"`
		Symbol     string `json:"symbol"`
		OrderID    string `json:"orderId"`
		Side       string `json:"side"`       // buy, sell
		Price      string `json:"price"`      // Fill price
		BaseVolume string `json:"baseVolume"` // Fill size in base currency
		Profit     string `json:"profit"`     // Realized PnL
		CTime      string `json:"cTime"`      // Fill time (ms)
		TradeSide  string `json:"tradeSide"`  // one-way: buy_single/sell_single, hedge: open/close
		FeeDetail  []struct {
			FeeCoin  string `json:"feeCoin"`
			TotalFee string `json:"totalFee"`
		} `json:"feeDetail"`
	}

	var trades []BitgetTrade
	idLessThan := ""

	for page := 0; page < maxPages; page++ {
		params := map[string]interface{}{
			"productType": "USDT-FUTURES",
			"limit":       fmt.Sprintf("%d", limit),
		}
		if startMs > 0 {
			params["startTime"] = fmt.Sprintf("%d", startMs)
		}
		if idLessThan != "" {
			params["idLessThan"] = idLessThan
		}

		data, err := t.doRequest("GET", "/api/v2/mix/order/fill-history", params)
		if err != nil {
			if page > 0 {
				break
			}
			return nil, fmt.Errorf("failed to get fill history: %w", err)
		}

		// Try parsing as wrapped response first (fillList + endId)
		var wrappedResp struct {
			FillList []BitgetFill `json:"fillList"`
			EndID    string       `json:"endId"`
		}
		var directFills []BitgetFill
		var pageFills []BitgetFill

		if err := json.Unmarshal(data, &wrappedResp); err == nil && wrappedResp.FillList != nil {
			pageFills = wrappedResp.FillList
			logger.Infof("🔍 Bitget: parsed as wrapped format, fillList count: %d", len(pageFills))
		} else {
			if err := json.Unmarshal(data, &directFills); err != nil {
				logger.Infof("⚠️ Bitget fill-history parse failed, raw: %s", string(data))
				if page > 0 {
					break
				}
				return nil, fmt.Errorf("failed to parse fills: %w", err)
			}
			pageFills = directFills
			logger.Infof("🔍 Bitget: parsed as direct array, fills count: %d", len(pageFills))
		}

		if len(pageFills) == 0 {
			break
		}

		hitOlderThanStart := false
		for _, fill := range pageFills {
			fillPrice, _ := strconv.ParseFloat(fill.Price, 64)
			fillQty, _ := strconv.ParseFloat(fill.BaseVolume, 64)
			profit, _ := strconv.ParseFloat(fill.Profit, 64)
			cTime, _ := strconv.ParseInt(fill.CTime, 10, 64)

			if startMs > 0 && cTime < startMs {
				hitOlderThanStart = true
				continue
			}

			// Extract fee from feeDetail array (Bitget V2 API)
			var fee float64
			var feeAsset string
			if len(fill.FeeDetail) > 0 {
				fee, _ = strconv.ParseFloat(fill.FeeDetail[0].TotalFee, 64)
				feeAsset = fill.FeeDetail[0].FeeCoin
			}

			// Determine initial order action from side, tradeSide, and realized PnL.
			// One-way buy_single/sell_single can open or close depending on current position state,
			// so SyncOrdersFromBitget refines those chronologically via resolveOneWayBitgetLegs.
			orderAction := "open_long"
			side := strings.ToLower(fill.Side)
			tradeSide := strings.ToLower(fill.TradeSide)

			switch tradeSide {
			case "reduce_buy_single":
				orderAction = "close_short"
			case "reduce_sell_single":
				orderAction = "close_long"
			case "buy_single":
				if profit != 0 {
					orderAction = "close_short"
				} else {
					orderAction = "open_long"
				}
			case "sell_single":
				if profit != 0 {
					orderAction = "close_long"
				} else {
					orderAction = "open_short"
				}
			case "open":
				if side == "buy" {
					orderAction = "open_long"
				} else {
					orderAction = "open_short"
				}
			case "close":
				if side == "sell" {
					orderAction = "close_long"
				} else {
					orderAction = "close_short"
				}
			default:
				if side == "sell" {
					orderAction = "open_short"
				}
			}

			trades = append(trades, BitgetTrade{
				Symbol:      fill.Symbol,
				TradeID:     fill.TradeID,
				OrderID:     fill.OrderID,
				Side:        fill.Side,
				FillPrice:   fillPrice,
				FillQty:     fillQty,
				Fee:         -fee, // Bitget returns negative fee, convert to positive
				FeeAsset:    feeAsset,
				ExecTime:    time.UnixMilli(cTime).UTC(),
				ProfitLoss:  profit,
				OrderType:   "MARKET",
				TradeSide:   tradeSide,
				OrderAction: orderAction,
			})
		}

		nextEndID := wrappedResp.EndID
		if hitOlderThanStart || len(pageFills) < limit || nextEndID == "" || nextEndID == idLessThan {
			break
		}
		idLessThan = nextEndID
	}

	return trades, nil
}

type bitgetTradeLeg struct {
	OrderAction  string
	PositionSide string
	Qty          float64
	Fee          float64
	ProfitLoss   float64
}

func resolveOneWayBitgetLegs(trade BitgetTrade, openLongQty, openShortQty float64) []bitgetTradeLeg {
	if trade.TradeSide != "buy_single" && trade.TradeSide != "sell_single" {
		posSide := "LONG"
		if strings.Contains(trade.OrderAction, "short") {
			posSide = "SHORT"
		}
		return []bitgetTradeLeg{{
			OrderAction:  trade.OrderAction,
			PositionSide: posSide,
			Qty:          trade.FillQty,
			Fee:          trade.Fee,
			ProfitLoss:   trade.ProfitLoss,
		}}
	}

	const qtyTol = 1e-8
	if trade.TradeSide == "sell_single" {
		if openLongQty > qtyTol {
			if trade.FillQty > openLongQty+qtyTol {
				leg1Fee := trade.Fee * (openLongQty / trade.FillQty)
				return []bitgetTradeLeg{
					{
						OrderAction:  "close_long",
						PositionSide: "LONG",
						Qty:          openLongQty,
						Fee:          leg1Fee,
						ProfitLoss:   trade.ProfitLoss,
					},
					{
						OrderAction:  "open_short",
						PositionSide: "SHORT",
						Qty:          trade.FillQty - openLongQty,
						Fee:          trade.Fee - leg1Fee,
						ProfitLoss:   0,
					},
				}
			}
			return []bitgetTradeLeg{{
				OrderAction:  "close_long",
				PositionSide: "LONG",
				Qty:          trade.FillQty,
				Fee:          trade.Fee,
				ProfitLoss:   trade.ProfitLoss,
			}}
		}
		if trade.ProfitLoss != 0 {
			return []bitgetTradeLeg{{
				OrderAction:  "close_long",
				PositionSide: "LONG",
				Qty:          trade.FillQty,
				Fee:          trade.Fee,
				ProfitLoss:   trade.ProfitLoss,
			}}
		}
		return []bitgetTradeLeg{{
			OrderAction:  "open_short",
			PositionSide: "SHORT",
			Qty:          trade.FillQty,
			Fee:          trade.Fee,
			ProfitLoss:   trade.ProfitLoss,
		}}
	}

	// buy_single
	if openShortQty > qtyTol {
		if trade.FillQty > openShortQty+qtyTol {
			leg1Fee := trade.Fee * (openShortQty / trade.FillQty)
			return []bitgetTradeLeg{
				{
					OrderAction:  "close_short",
					PositionSide: "SHORT",
					Qty:          openShortQty,
					Fee:          leg1Fee,
					ProfitLoss:   trade.ProfitLoss,
				},
				{
					OrderAction:  "open_long",
					PositionSide: "LONG",
					Qty:          trade.FillQty - openShortQty,
					Fee:          trade.Fee - leg1Fee,
					ProfitLoss:   0,
				},
			}
		}
		return []bitgetTradeLeg{{
			OrderAction:  "close_short",
			PositionSide: "SHORT",
			Qty:          trade.FillQty,
			Fee:          trade.Fee,
			ProfitLoss:   trade.ProfitLoss,
		}}
	}
	if trade.ProfitLoss != 0 {
		return []bitgetTradeLeg{{
			OrderAction:  "close_short",
			PositionSide: "SHORT",
			Qty:          trade.FillQty,
			Fee:          trade.Fee,
			ProfitLoss:   trade.ProfitLoss,
		}}
	}
	return []bitgetTradeLeg{{
		OrderAction:  "open_long",
		PositionSide: "LONG",
		Qty:          trade.FillQty,
		Fee:          trade.Fee,
		ProfitLoss:   trade.ProfitLoss,
	}}
}

// SyncOrdersFromBitget syncs Bitget exchange order history to local database
// Also creates/updates position records to ensure orders/fills/positions data consistency
// exchangeID: Exchange account UUID (from exchanges.id)
// exchangeType: Exchange type ("bitget")
func (t *BitgetTrader) SyncOrdersFromBitget(traderID string, exchangeID string, exchangeType string, st *store.Store) error {
	if st == nil {
		return fmt.Errorf("store is nil")
	}

	startMs := resolveBitgetSyncStartMs(exchangeID, st.Order())
	startTime := time.UnixMilli(startMs).UTC()

	logger.Infof("🔄 Syncing Bitget trades from watermark: %s", startTime.Format(time.RFC3339))

	// Use GetTrades method to fetch trade records
	trades, err := t.GetTrades(startTime, 100)
	if err != nil {
		return fmt.Errorf("failed to get trades: %w", err)
	}

	logger.Infof("📥 Received %d trades from Bitget", len(trades))

	// Sort trades by time ASC (oldest first) for proper position building
	sort.Slice(trades, func(i, j int) bool {
		ti, tj := trades[i].ExecTime.UnixMilli(), trades[j].ExecTime.UnixMilli()
		if ti != tj {
			return ti < tj
		}
		return trades[i].TradeID < trades[j].TradeID
	})

	// Process trades one by one (no transaction to avoid deadlock)
	orderStore := st.Order()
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
		if openLongPos, lerr := positionStore.GetOpenPositionBySymbol(traderID, symbol, "LONG"); lerr == nil && openLongPos != nil {
			openLongQty = openLongPos.Quantity
		}
		if openShortPos, serr := positionStore.GetOpenPositionBySymbol(traderID, symbol, "SHORT"); serr == nil && openShortPos != nil {
			openShortQty = openShortPos.Quantity
		}

		legs := resolveOneWayBitgetLegs(trade, openLongQty, openShortQty)
		orderAction := legs[0].OrderAction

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
			PositionSide:    "BOTH", // Bitget uses one-way position mode
			Type:            trade.OrderType,
			OrderAction:     orderAction,
			Quantity:        trade.FillQty,
			Price:           trade.FillPrice,
			Status:          "FILLED",
			FilledQuantity:  trade.FillQty,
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
			Quantity:        trade.FillQty,
			QuoteQuantity:   trade.FillPrice * trade.FillQty,
			Commission:      trade.Fee,
			CommissionAsset: trade.FeeAsset,
			RealizedPnL:     trade.ProfitLoss,
			IsMaker:         false,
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
		logger.Infof("  ✅ Synced trade: %s %s %s qty=%.6f price=%.6f pnl=%.2f fee=%.6f action=%s",
			trade.TradeID, symbol, side, trade.FillQty, trade.FillPrice, trade.ProfitLoss, trade.Fee, orderAction)
	}

	if len(trades) > 0 {
		updateBitgetSyncWatermark(exchangeID, trades[len(trades)-1].ExecTime.UTC().UnixMilli())
	}

	logger.Infof("✅ Bitget order sync completed: %d new trades synced", syncedCount)
	return nil
}

// StartOrderSync starts background order sync task for Bitget
func (t *BitgetTrader) StartOrderSync(traderID string, exchangeID string, exchangeType string, st *store.Store, interval time.Duration) {
	ctx := syncctl.Start(traderID)
	ticker := time.NewTicker(interval)
	go func() {
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				logger.Infof("⏹ Bitget order sync stopped")
				return
			case <-ticker.C:
				if err := t.SyncOrdersFromBitget(traderID, exchangeID, exchangeType, st); err != nil {
					logger.Infof("⚠️  Bitget order sync failed: %v", err)
				}
			}
		}
	}()
	logger.Infof("🔄 Bitget order sync started (interval: %v)", interval)
}
