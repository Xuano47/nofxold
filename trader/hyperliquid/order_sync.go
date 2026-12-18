package hyperliquid

import (
	"fmt"
	"bunnytrade/logger"
	"bunnytrade/market"
	"bunnytrade/store"
	"bunnytrade/trader/syncctl"
	"sort"
	"strings"
	"sync"
	"time"
)

var (
	hlSyncMu    sync.RWMutex
	hlSyncState = make(map[string]int64)
)

func resolveHyperliquidSyncStartMs(exchangeID string, orderStore *store.OrderStore) int64 {
	hlSyncMu.Lock()
	defer hlSyncMu.Unlock()

	if ts, ok := hlSyncState[exchangeID]; ok && ts > 0 {
		return ts
	}
	if orderStore != nil {
		if lastMs, err := orderStore.GetLastFillTimeByExchange(exchangeID); err == nil && lastMs > 0 {
			hlSyncState[exchangeID] = lastMs
			return lastMs
		}
	}
	nowMs := time.Now().UTC().UnixMilli()
	hlSyncState[exchangeID] = nowMs
	return nowMs
}

func updateHyperliquidSyncWatermark(exchangeID string, lastMs int64) {
	if lastMs <= 0 {
		return
	}
	hlSyncMu.Lock()
	defer hlSyncMu.Unlock()
	if lastMs > hlSyncState[exchangeID] {
		hlSyncState[exchangeID] = lastMs
	}
}

// SyncOrdersFromHyperliquid syncs Hyperliquid exchange order history to local database using watermark incremental resume.
// Also creates/updates position records to ensure orders/fills/positions data consistency
// exchangeID: Exchange account UUID (from exchanges.id)
// exchangeType: Exchange type ("hyperliquid")
func (t *HyperliquidTrader) SyncOrdersFromHyperliquid(traderID string, exchangeID string, exchangeType string, st *store.Store) error {
	if st == nil {
		return fmt.Errorf("store is nil")
	}

	orderStore := st.Order()
	startMs := resolveHyperliquidSyncStartMs(exchangeID, orderStore)
	startTime := time.UnixMilli(startMs).UTC()

	logger.Infof("🔄 Syncing Hyperliquid trades from watermark: %s", startTime.Format(time.RFC3339))

	// Use GetTrades method to fetch trade records
	trades, err := t.GetTrades(startTime, 1000)
	if err != nil {
		return fmt.Errorf("failed to get trades: %w", err)
	}

	logger.Infof("📥 Received %d trades from Hyperliquid", len(trades))

	// Sort trades by time ASC (oldest first) for proper position building
	sort.Slice(trades, func(i, j int) bool {
		ti, tj := trades[i].Time.UnixMilli(), trades[j].Time.UnixMilli()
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
		tradeTimeMs := trade.Time.UTC().UnixMilli()
		if startMs > 0 && tradeTimeMs < startMs {
			continue
		}
		// Check if trade already exists (use exchangeID which is UUID, not exchange type)
		existing, err := orderStore.GetOrderByExchangeID(exchangeID, trade.TradeID)
		if err == nil && existing != nil {
			continue // Order already exists, skip
		}

		// Normalize symbol
		symbol := market.Normalize(trade.Symbol)

		// Use order action from trade (parsed from Hyperliquid Dir field)
		// Dir field values: "Open Long", "Open Short", "Close Long", "Close Short"
		orderAction := trade.OrderAction
		positionSide := "LONG"
		if strings.Contains(orderAction, "short") {
			positionSide = "SHORT"
		}

		// Create order record - use Unix milliseconds UTC
		orderRecord := &store.TraderOrder{
				TraderID:        traderID,
				ExchangeID:      exchangeID,   // UUID
				ExchangeType:    exchangeType, // Exchange type
				ExchangeOrderID: trade.TradeID,
				Symbol:          symbol,
				Side:            trade.Side,
				PositionSide:    "BOTH", // Hyperliquid uses one-way position mode
				Type:            "MARKET",
				OrderAction:     orderAction,
				Quantity:        trade.Quantity,
				Price:           trade.Price,
				Status:          "FILLED",
				FilledQuantity:  trade.Quantity,
				AvgFillPrice:    trade.Price,
				Commission:      trade.Fee,
				FilledAt:        tradeTimeMs,
				CreatedAt:       tradeTimeMs,
				UpdatedAt:       tradeTimeMs,
			}

			// Insert order record
			if err := orderStore.CreateOrder(orderRecord); err != nil {
				logger.Infof("  ⚠️ Failed to sync trade %s: %v", trade.TradeID, err)
				continue
			}

			// Create fill record - use Unix milliseconds UTC
			fillRecord := &store.TraderFill{
				TraderID:        traderID,
				ExchangeID:      exchangeID,   // UUID
				ExchangeType:    exchangeType, // Exchange type
				OrderID:         orderRecord.ID,
				ExchangeOrderID: trade.TradeID,
				ExchangeTradeID: trade.TradeID,
				Symbol:          symbol,
				Side:            trade.Side,
				Price:           trade.Price,
				Quantity:        trade.Quantity,
				QuoteQuantity:   trade.Price * trade.Quantity,
				Commission:      trade.Fee,
				CommissionAsset: "USDT",
				RealizedPnL:     trade.RealizedPnL,
				IsMaker:         false, // Hyperliquid GetTrades doesn't provide maker/taker info
				CreatedAt:       tradeTimeMs,
			}

			if err := orderStore.CreateFill(fillRecord); err != nil {
				logger.Infof("  ⚠️ Failed to sync fill for trade %s: %v", trade.TradeID, err)
			}

			// Create/update position record using PositionBuilder
			if err := posBuilder.ProcessTrade(
				traderID, exchangeID, exchangeType,
				symbol, positionSide, orderAction,
				trade.Quantity, trade.Price, trade.Fee, trade.RealizedPnL,
				tradeTimeMs, trade.TradeID,
			); err != nil {
				logger.Infof("  ⚠️ Failed to sync position for trade %s: %v", trade.TradeID, err)
			} else {
				logger.Infof("  📍 Position updated for trade: %s (action: %s, qty: %.6f)", trade.TradeID, orderAction, trade.Quantity)
			}

		syncedCount++
		logger.Infof("  ✅ Synced trade: %s %s %s qty=%.6f price=%.6f pnl=%.2f fee=%.6f action=%s",
			trade.TradeID, symbol, trade.Side, trade.Quantity, trade.Price, trade.RealizedPnL, trade.Fee, orderAction)
	}

	if len(trades) > 0 {
		updateHyperliquidSyncWatermark(exchangeID, trades[len(trades)-1].Time.UTC().UnixMilli())
	}

	logger.Infof("✅ Order sync completed: %d new trades synced", syncedCount)
	return nil
}

// StartOrderSync starts background order sync task
func (t *HyperliquidTrader) StartOrderSync(traderID string, exchangeID string, exchangeType string, st *store.Store, interval time.Duration) {
	ctx := syncctl.Start(traderID)
	ticker := time.NewTicker(interval)
	go func() {
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				logger.Infof("⏹ Hyperliquid order sync stopped")
				return
			case <-ticker.C:
				if err := t.SyncOrdersFromHyperliquid(traderID, exchangeID, exchangeType, st); err != nil {
					logger.Infof("⚠️  Hyperliquid order sync failed: %v", err)
				}
			}
		}
	}()
	logger.Infof("🔄 Hyperliquid order sync started (interval: %v)", interval)
}
