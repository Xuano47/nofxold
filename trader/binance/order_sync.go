package binance

import (
	"fmt"
	"bunnytrade/logger"
	"bunnytrade/market"
	"bunnytrade/store"
	"bunnytrade/trader/syncctl"
	"bunnytrade/trader/types"
	"sort"
	"strings"
	"sync"
	"time"
)

// syncState stores the last sync time (Unix ms) for incremental sync
var (
	binanceSyncState      = make(map[string]int64) // exchangeID -> lastSyncTimeMs (Unix ms)
	binanceSyncStateMutex sync.RWMutex
)

// SyncOrdersFromBinance syncs Binance Futures trade history to local database
// Uses COMMISSION detection + fromId for efficient incremental sync
// Also creates/updates position records to ensure orders/fills/positions data consistency
func (t *FuturesTrader) SyncOrdersFromBinance(traderID string, exchangeID string, exchangeType string, st *store.Store) error {
	if st == nil {
		return fmt.Errorf("store is nil")
	}

	orderStore := st.Order()

	// Get last sync time (Unix ms) - first try memory, then database, then default
	binanceSyncStateMutex.RLock()
	lastSyncTimeMs, exists := binanceSyncState[exchangeID]
	binanceSyncStateMutex.RUnlock()

	nowMs := time.Now().UTC().UnixMilli()
	if !exists {
		// Try to get last fill time from database (persist across restarts)
		lastFillTimeMs, err := orderStore.GetLastFillTimeByExchange(exchangeID)
		if err == nil && lastFillTimeMs > 0 && lastFillTimeMs <= nowMs {
			// Add 1 second buffer to avoid re-fetching the same fill
			lastSyncTimeMs = lastFillTimeMs + 1000
			logger.Infof("📅 Recovered last sync time from DB: %s (UTC)",
				time.UnixMilli(lastSyncTimeMs).UTC().Format("2006-01-02 15:04:05"))
		} else {
			// No usable watermark: start from now rather than backfilling.
			// A newly created trader must begin with a clean slate — trades that
			// executed before it existed are not its trades. Restarts are still
			// covered: an existing trader's watermark lives in trader_fills, so
			// it resumes incrementally and never skips the downtime window.
			if lastFillTimeMs > nowMs {
				logger.Infof("⚠️ DB sync time %d is in the future (now: %d), ignoring it",
					lastFillTimeMs, nowMs)
			}
			lastSyncTimeMs = nowMs
			// Anchor this baseline in memory. Without it every sync would start
			// from "now" again, leaving a zero-length window that hides every
			// fill landing between two syncs — so a trader with an empty
			// trader_fills could never bootstrap its watermark and would miss
			// its own first trade (and every trade after it).
			binanceSyncStateMutex.Lock()
			binanceSyncState[exchangeID] = lastSyncTimeMs
			binanceSyncStateMutex.Unlock()
			logger.Infof("📅 No usable sync watermark; starting from now (no backfill): %s (UTC)",
				time.UnixMilli(lastSyncTimeMs).UTC().Format("2006-01-02 15:04:05"))
		}
	}

	logger.Infof("🔄 Syncing Binance trades from: %s (UTC) [ms: %d, now: %d]",
		time.UnixMilli(lastSyncTimeMs).UTC().Format("2006-01-02 15:04:05"), lastSyncTimeMs, nowMs)

	// Step 1: Get max trade IDs from local DB for incremental sync
	maxTradeIDs, err := orderStore.GetMaxTradeIDsByExchange(exchangeID)
	if err != nil {
		logger.Infof("  ⚠️ Failed to get max trade IDs: %v, will use time-based query", err)
		maxTradeIDs = make(map[string]int64)
	}

	// Step 2: Detect symbols to sync using multiple methods
	// COMMISSION detection may miss trades (VIP users, BNB discount, 0-fee trades)
	symbolMap := make(map[string]bool)
	lastSyncTime := time.UnixMilli(lastSyncTimeMs) // Convert to time.Time for API calls

	// Method 1: COMMISSION income detection
	commissionSymbols, err := t.GetCommissionSymbols(lastSyncTime)
	if err != nil {
		logger.Infof("  ⚠️ Failed to get commission symbols: %v", err)
	} else {
		logger.Infof("  📋 COMMISSION symbols found: %d - %v", len(commissionSymbols), commissionSymbols)
		for _, s := range commissionSymbols {
			symbolMap[s] = true
		}
	}

	// Method 2: Always include active positions (catches trades that COMMISSION missed)
	positionSymbols := t.getPositionSymbols()
	logger.Infof("  📋 Position symbols found: %d - %v", len(positionSymbols), positionSymbols)
	for _, s := range positionSymbols {
		symbolMap[s] = true
	}

	// Method 3: Include symbols from recent fills in DB (in case some were partially synced)
	recentSymbols, _ := orderStore.GetRecentFillSymbolsByExchange(exchangeID, lastSyncTimeMs)
	logger.Infof("  📋 Recent fill symbols found: %d - %v", len(recentSymbols), recentSymbols)
	for _, s := range recentSymbols {
		symbolMap[s] = true
	}

	// Method 4: ALWAYS query REALIZED_PNL income to find symbols with closed trades
	// This catches trades that COMMISSION missed (VIP users, BNB fee discount)
	// IMPORTANT: Must run always, not just when symbolMap is empty,
	// because a position might be fully closed (no active position) but have PnL
	pnlSymbols, err := t.GetPnLSymbols(lastSyncTime)
	if err != nil {
		logger.Infof("  ⚠️ Failed to get PnL symbols: %v", err)
	} else {
		logger.Infof("  📋 REALIZED_PNL symbols found: %d - %v", len(pnlSymbols), pnlSymbols)
		for _, s := range pnlSymbols {
			symbolMap[s] = true
		}
	}

	var changedSymbols []string
	for s := range symbolMap {
		changedSymbols = append(changedSymbols, s)
	}

	if len(changedSymbols) == 0 {
		logger.Infof("📭 No symbols with new trades to sync")
		// DON'T update lastSyncTime to current time here!
		// Keep using the last actual trade time from DB to avoid creating gaps
		// The lastSyncTimeMs from DB already has +1000ms buffer added
		return nil
	}

	logger.Infof("📊 Found %d symbols with new trades: %v", len(changedSymbols), changedSymbols)

	// Step 3: Query trades for changed symbols using fromId (incremental) or time-based (new symbols)
	var allTrades []types.TradeRecord
	var failedSymbols []string
	apiCalls := 0
	for _, symbol := range changedSymbols {
		var trades []types.TradeRecord
		var queryErr error

		if lastID, ok := maxTradeIDs[symbol]; ok && lastID > 0 {
			// Incremental sync: query from last known trade ID
			trades, queryErr = t.GetTradesForSymbolFromID(symbol, lastID+1, 500)
		} else {
			// New symbol or first sync: query by time
			trades, queryErr = t.GetTradesForSymbol(symbol, lastSyncTime, 500)
		}
		apiCalls++

		if queryErr != nil {
			logger.Infof("  ⚠️ Failed to get trades for %s: %v", symbol, queryErr)
			failedSymbols = append(failedSymbols, symbol)
			continue
		}
		allTrades = append(allTrades, trades...)
	}

	logger.Infof("📥 Received %d trades from Binance (%d API calls)", len(allTrades), apiCalls)

	if len(allTrades) == 0 {
		// No trades returned, but symbols were detected - might be false positive from COMMISSION/PnL detection
		// Don't update lastSyncTime, keep using DB value
		if len(failedSymbols) > 0 {
			logger.Infof("  ⚠️ %d symbols failed: %v", len(failedSymbols), failedSymbols)
		}
		return nil
	}

	// Sort trades by time ASC (oldest first) for proper position building
	sort.Slice(allTrades, func(i, j int) bool {
		ti, tj := allTrades[i].Time.UnixMilli(), allTrades[j].Time.UnixMilli()
		if ti != tj {
			return ti < tj
		}
		return allTrades[i].TradeID < allTrades[j].TradeID
	})

	// Process trades one by one
	positionStore := st.Position()
	posBuilder := store.NewPositionBuilder(positionStore)
	syncedCount := 0

	skippedCount := 0
	for _, trade := range allTrades {
		// Check if trade already exists
		existing, err := orderStore.GetOrderByExchangeID(exchangeID, trade.TradeID)
		if err == nil && existing != nil {
			skippedCount++
			continue // Trade already exists, skip
		}

		// Normalize symbol
		symbol := market.Normalize(trade.Symbol)

		var openLongQty, openShortQty float64
		if posSideUpper := strings.ToUpper(trade.PositionSide); posSideUpper == "" || posSideUpper == "BOTH" {
			if openLongPos, lerr := positionStore.GetOpenPositionBySymbol(traderID, symbol, "LONG"); lerr == nil && openLongPos != nil {
				openLongQty = openLongPos.Quantity
			}
			if openShortPos, serr := positionStore.GetOpenPositionBySymbol(traderID, symbol, "SHORT"); serr == nil && openShortPos != nil {
				openShortQty = openShortPos.Quantity
			}
		}

		legs := resolveBinanceTradeLegs(trade, openLongQty, openShortQty)
		orderAction := legs[0].OrderAction
		positionSide := legs[0].PositionSide

		// Normalize side
		side := strings.ToUpper(trade.Side)

		// Create order record - use Unix milliseconds UTC
		tradeTimeMs := trade.Time.UTC().UnixMilli()
		orderRecord := &store.TraderOrder{
			TraderID:        traderID,
			ExchangeID:      exchangeID,
			ExchangeType:    exchangeType,
			ExchangeOrderID: trade.TradeID,
			Symbol:          symbol,
			Side:            side,
			PositionSide:    positionSide,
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
			ExchangeID:      exchangeID,
			ExchangeType:    exchangeType,
			OrderID:         orderRecord.ID,
			ExchangeOrderID: trade.TradeID,
			ExchangeTradeID: trade.TradeID,
			Symbol:          symbol,
			Side:            side,
			Price:           trade.Price,
			Quantity:        trade.Quantity,
			QuoteQuantity:   trade.Price * trade.Quantity,
			Commission:      trade.Fee,
			CommissionAsset: "USDT",
			RealizedPnL:     trade.RealizedPnL,
			IsMaker:         false,
			CreatedAt:       tradeTimeMs,
		}

		if err := orderStore.CreateFill(fillRecord); err != nil {
			logger.Infof("  ⚠️ Failed to sync fill for trade %s: %v", trade.TradeID, err)
		}

		// Create/update position record using PositionBuilder
		for _, leg := range legs {
			if err := posBuilder.ProcessTrade(
				traderID, exchangeID, exchangeType,
				symbol, leg.PositionSide, leg.OrderAction,
				leg.Qty, trade.Price, leg.Fee, leg.ProfitLoss,
				tradeTimeMs, trade.TradeID,
			); err != nil {
				logger.Infof("  ⚠️ Failed to sync position for trade %s (%s): %v", trade.TradeID, leg.OrderAction, err)
			} else {
				logger.Infof("  📍 Position updated for trade: %s (action: %s, side: %s, qty: %.6f)", trade.TradeID, leg.OrderAction, leg.PositionSide, leg.Qty)
			}
		}

		syncedCount++
		logger.Infof("  ✅ Synced trade: %s %s %s qty=%.6f price=%.6f pnl=%.2f fee=%.6f action=%s time=%s(UTC)",
			trade.TradeID, symbol, side, trade.Quantity, trade.Price, trade.RealizedPnL, trade.Fee, orderAction,
			trade.Time.UTC().Format("01-02 15:04:05"))
	}

	// Update lastSyncTime to the LATEST trade time (not current time!)
	// This ensures next sync starts from where we left off, not from "now"
	// allTrades is already sorted by time ASC, so last element is the latest
	if len(allTrades) > 0 && len(failedSymbols) == 0 {
		latestTradeTimeMs := allTrades[len(allTrades)-1].Time.UTC().UnixMilli()
		binanceSyncStateMutex.Lock()
		binanceSyncState[exchangeID] = latestTradeTimeMs
		binanceSyncStateMutex.Unlock()
		logger.Infof("📅 Updated lastSyncTime to latest trade: %s (UTC)",
			time.UnixMilli(latestTradeTimeMs).UTC().Format("2006-01-02 15:04:05"))
	} else if len(failedSymbols) > 0 {
		logger.Infof("  ⚠️ %d symbols failed, not updating lastSyncTime to retry next time: %v", len(failedSymbols), failedSymbols)
	}

	logger.Infof("✅ Binance order sync completed: %d new trades synced, %d skipped (already exist)", syncedCount, skippedCount)
	return nil
}

// getPositionSymbols returns list of symbols that have active positions
// Used as fallback when COMMISSION detection fails
func (t *FuturesTrader) getPositionSymbols() []string {
	positions, err := t.GetPositions()
	if err != nil {
		return nil
	}

	var symbols []string
	for _, pos := range positions {
		if symbol, ok := pos["symbol"].(string); ok && symbol != "" {
			symbols = append(symbols, symbol)
		}
	}
	return symbols
}

type binanceTradeLeg struct {
	OrderAction  string
	PositionSide string
	Qty          float64
	Fee          float64
	ProfitLoss   float64
}

func resolveBinanceTradeLegs(trade types.TradeRecord, openLongQty, openShortQty float64) []binanceTradeLeg {
	posSideUpper := strings.ToUpper(trade.PositionSide)
	if posSideUpper == "LONG" || posSideUpper == "SHORT" {
		return []binanceTradeLeg{{
			OrderAction:  determineBinanceOrderAction(trade.Side, posSideUpper, trade.RealizedPnL),
			PositionSide: posSideUpper,
			Qty:          trade.Quantity,
			Fee:          trade.Fee,
			ProfitLoss:   trade.RealizedPnL,
		}}
	}

	// One-way mode (BOTH or empty): infer open vs close from current open positions + realizedPnL
	const qtyTol = 1e-8
	sideUpper := strings.ToUpper(trade.Side)
	if sideUpper == "SELL" {
		if openLongQty > qtyTol {
			if trade.Quantity > openLongQty+qtyTol {
				leg1Fee := trade.Fee * (openLongQty / trade.Quantity)
				return []binanceTradeLeg{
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
						Qty:          trade.Quantity - openLongQty,
						Fee:          trade.Fee - leg1Fee,
						ProfitLoss:   0,
					},
				}
			}
			return []binanceTradeLeg{{
				OrderAction:  "close_long",
				PositionSide: "LONG",
				Qty:          trade.Quantity,
				Fee:          trade.Fee,
				ProfitLoss:   trade.RealizedPnL,
			}}
		}
		if trade.RealizedPnL != 0 {
			return []binanceTradeLeg{{
				OrderAction:  "close_long",
				PositionSide: "LONG",
				Qty:          trade.Quantity,
				Fee:          trade.Fee,
				ProfitLoss:   trade.RealizedPnL,
			}}
		}
		return []binanceTradeLeg{{
			OrderAction:  "open_short",
			PositionSide: "SHORT",
			Qty:          trade.Quantity,
			Fee:          trade.Fee,
			ProfitLoss:   trade.RealizedPnL,
		}}
	}

	// BUY in one-way mode
	if openShortQty > qtyTol {
		if trade.Quantity > openShortQty+qtyTol {
			leg1Fee := trade.Fee * (openShortQty / trade.Quantity)
			return []binanceTradeLeg{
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
					Qty:          trade.Quantity - openShortQty,
					Fee:          trade.Fee - leg1Fee,
					ProfitLoss:   0,
				},
			}
		}
		return []binanceTradeLeg{{
			OrderAction:  "close_short",
			PositionSide: "SHORT",
			Qty:          trade.Quantity,
			Fee:          trade.Fee,
			ProfitLoss:   trade.RealizedPnL,
		}}
	}
	if trade.RealizedPnL != 0 {
		return []binanceTradeLeg{{
			OrderAction:  "close_short",
			PositionSide: "SHORT",
			Qty:          trade.Quantity,
			Fee:          trade.Fee,
			ProfitLoss:   trade.RealizedPnL,
		}}
	}
	return []binanceTradeLeg{{
		OrderAction:  "open_long",
		PositionSide: "LONG",
		Qty:          trade.Quantity,
		Fee:          trade.Fee,
		ProfitLoss:   trade.RealizedPnL,
	}}
}

func determineBinanceOrderAction(side, positionSide string, realizedPnL float64) string {
	side = strings.ToUpper(side)
	positionSide = strings.ToUpper(positionSide)

	switch positionSide {
	case "LONG":
		if side == "BUY" {
			return "open_long"
		}
		return "close_long"
	case "SHORT":
		if side == "SELL" {
			return "open_short"
		}
		return "close_short"
	default:
		if realizedPnL != 0 {
			if side == "BUY" {
				return "close_short"
			}
			return "close_long"
		}
		if side == "BUY" {
			return "open_long"
		}
		return "open_short"
	}
}

// determineOrderAction determines the order action based on trade data.
func (t *FuturesTrader) determineOrderAction(side, positionSide string, realizedPnL float64) string {
	return determineBinanceOrderAction(side, positionSide, realizedPnL)
}

// StartOrderSync starts background order sync task for Binance
func (t *FuturesTrader) StartOrderSync(traderID string, exchangeID string, exchangeType string, st *store.Store, interval time.Duration) {
	ctx := syncctl.Start(traderID)

	// Run first sync immediately
	go func() {
		if ctx.Err() != nil {
			return
		}
		logger.Infof("🔄 Running initial Binance order sync...")
		if err := t.SyncOrdersFromBinance(traderID, exchangeID, exchangeType, st); err != nil {
			logger.Infof("⚠️  Initial Binance order sync failed: %v", err)
		}
	}()

	// Then run periodically
	ticker := time.NewTicker(interval)
	go func() {
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				logger.Infof("⏹ Binance order sync stopped")
				return
			case <-ticker.C:
				if err := t.SyncOrdersFromBinance(traderID, exchangeID, exchangeType, st); err != nil {
					logger.Infof("⚠️  Binance order sync failed: %v", err)
				}
			}
		}
	}()
	logger.Infof("🔄 Binance order sync started (interval: %v)", interval)
}
