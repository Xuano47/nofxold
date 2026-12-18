package market

import (
	"encoding/json"
	"fmt"
	"io"
	"math"
	"net/http"
	"sort"
	"strings"
	"sync"
	"time"

	"bunnytrade/logger"
)

// ByKaranteli API raw response structure
type bykaranteliResponse struct {
	OK     bool   `json:"ok"`
	Symbol string `json:"symbol"`
	Error  string `json:"error,omitempty"`
	Stats  struct {
		LastPrice float64 `json:"last_price"`
		BiasLabel string  `json:"bias_label"`
	} `json:"stats"`
	RealLevels struct {
		Totals struct {
			LongUSD  float64 `json:"long_usd"`
			ShortUSD float64 `json:"short_usd"`
		} `json:"totals"`
		Levels []struct {
			Price       float64 `json:"price"`
			Side        string  `json:"side"`
			NotionalUSD float64 `json:"notional_usd"`
			DistancePct float64 `json:"distance_pct"`
		} `json:"levels"`
	} `json:"real_levels"`
	Highlights struct {
		DecisionSummary struct {
			CurrentBias  string `json:"current_bias"`
			NearestAbove struct {
				Price       float64 `json:"price"`
				DistancePct float64 `json:"distance_pct"`
			} `json:"nearest_above"`
			NearestBelow struct {
				Price       float64 `json:"price"`
				DistancePct float64 `json:"distance_pct"`
			} `json:"nearest_below"`
		} `json:"decision_summary"`
	} `json:"highlights"`
}

type liqCacheEntry struct {
	data         *LiquidationMapData
	updatedAt    time.Time
	notSupported bool
}

var (
	liqCache      = make(map[string]*liqCacheEntry)
	liqCacheMutex sync.RWMutex
	liqHTTPClient = &http.Client{
		Timeout: 8 * time.Second,
	}
)

const (
	liqCacheTTL          = 20 * time.Minute // 20-minute cache TTL (saves 50% API calls)
	liqStaleTTL          = 2 * time.Hour    // Fallback to stale data up to 2 hours on network error/timeout
	liqNegativeTTL       = 10 * time.Minute
	liqRefreshCooldown   = 2 * time.Minute // Min age before price drift/breach triggers early refresh
	liqDriftThresholdPct = 1.0             // Early refresh if spot drifted >= 1% from SnapshotPrice
	bykaranteliBaseURL   = "https://bykaranteli.com/api/liqmap/public"
)

// NormalizeLiqMapSymbol normalizes exchange trading pair symbols to ByKaranteli base symbol
// e.g. "BTCUSDT" -> "BTC", "ETH-USDT" -> "ETH", "SOL/USDT" -> "SOL"
func NormalizeLiqMapSymbol(symbol string) string {
	s := strings.ToUpper(strings.TrimSpace(symbol))
	s = strings.ReplaceAll(s, "/", "")
	s = strings.ReplaceAll(s, "-", "")
	s = strings.ReplaceAll(s, "_", "")
	if strings.HasSuffix(s, "USDT") {
		s = strings.TrimSuffix(s, "USDT")
	} else if strings.HasSuffix(s, "USD") {
		s = strings.TrimSuffix(s, "USD")
	}
	return s
}

func shouldRefreshLiqCache(entry *liqCacheEntry, currentPrice float64, now time.Time) bool {
	if entry == nil || entry.data == nil {
		return true
	}
	elapsed := now.Sub(entry.updatedAt)
	if elapsed >= liqCacheTTL {
		return true
	}
	if currentPrice <= 0 || elapsed < liqRefreshCooldown {
		return false
	}
	if entry.data.SnapshotPrice > 0 {
		driftPct := math.Abs((currentPrice-entry.data.SnapshotPrice)/entry.data.SnapshotPrice) * 100
		if driftPct >= liqDriftThresholdPct {
			return true
		}
	}
	if entry.data.NearestAbovePrice > 0 && currentPrice >= entry.data.NearestAbovePrice {
		return true
	}
	if entry.data.NearestBelowPrice > 0 && currentPrice <= entry.data.NearestBelowPrice {
		return true
	}
	return false
}

// GetLiquidationMap fetches and extracts 24H liquidation map data for a symbol.
// Results are cached in memory (TTL 20m) to stay well within API quotas.
// If API fails or times out, it gracefully falls back to stale cache data (up to 2h).
func GetLiquidationMap(symbol string, apiKey string) *LiquidationMapData {
	return GetLiquidationMapAtPrice(symbol, apiKey, 0)
}

// GetLiquidationMapAtPrice fetches 24H liquidation map data and triggers an early
// cache refresh (after liqRefreshCooldown) when live price drifts >= 1% or breaches nearest bands.
func GetLiquidationMapAtPrice(symbol string, apiKey string, currentPrice float64) *LiquidationMapData {
	if apiKey == "" || symbol == "" {
		return nil
	}

	normSymbol := NormalizeLiqMapSymbol(symbol)
	if normSymbol == "" {
		return nil
	}

	// 1. Check cache
	var staleData *LiquidationMapData
	now := time.Now()
	liqCacheMutex.RLock()
	entry, found := liqCache[normSymbol]
	if found {
		if entry.notSupported && now.Sub(entry.updatedAt) < liqNegativeTTL {
			liqCacheMutex.RUnlock()
			return nil
		}
		if entry.data != nil {
			if !shouldRefreshLiqCache(entry, currentPrice, now) {
				liqCacheMutex.RUnlock()
				return entry.data
			}
			// Keep stale candidate for fallback if within liqStaleTTL
			if now.Sub(entry.updatedAt) < liqStaleTTL {
				staleData = entry.data
			}
		}
	}
	liqCacheMutex.RUnlock()

	// 2. Fetch from ByKaranteli API
	apiURL := fmt.Sprintf("%s?symbol=%s", bykaranteliBaseURL, normSymbol)
	req, err := http.NewRequest(http.MethodGet, apiURL, nil)
	if err != nil {
		logger.Infof("⚠️  [LiqMap] Failed to create request for %s: %v", normSymbol, err)
		return staleData
	}

	req.Header.Set("Authorization", "Bearer "+apiKey)
	req.Header.Set("Accept", "application/json")

	resp, err := liqHTTPClient.Do(req)
	if err != nil {
		logger.Infof("⚠️  [LiqMap] Request error for %s: %v (falling back to stale data: %v)", normSymbol, err, staleData != nil)
		return staleData
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		logger.Infof("⚠️  [LiqMap] Read body error for %s: %v", normSymbol, err)
		return staleData
	}

	if resp.StatusCode == http.StatusBadRequest {
		// Mark as unsupported symbol to prevent repeating 400 calls
		liqCacheMutex.Lock()
		liqCache[normSymbol] = &liqCacheEntry{
			updatedAt:    time.Now(),
			notSupported: true,
		}
		liqCacheMutex.Unlock()
		logger.Infof("ℹ️  [LiqMap] %s is not supported by ByKaranteli (400)", normSymbol)
		return nil
	}

	if resp.StatusCode != http.StatusOK {
		logger.Infof("⚠️  [LiqMap] API returned status %d for %s: %s (falling back to stale data: %v)", resp.StatusCode, normSymbol, string(body), staleData != nil)
		return staleData
	}

	var raw bykaranteliResponse
	if err := json.Unmarshal(body, &raw); err != nil {
		logger.Infof("⚠️  [LiqMap] Failed to parse JSON for %s: %v", normSymbol, err)
		return staleData
	}

	if !raw.OK {
		logger.Infof("⚠️  [LiqMap] API response not ok for %s: %s", normSymbol, raw.Error)
		return staleData
	}

	// 3. Extract core intelligence
	bias := raw.Highlights.DecisionSummary.CurrentBias
	if bias == "" {
		bias = raw.Stats.BiasLabel
	}

	snapshotPrice := raw.Stats.LastPrice
	if snapshotPrice <= 0 && currentPrice > 0 {
		snapshotPrice = currentPrice
	}

	data := &LiquidationMapData{
		Symbol:            symbol,
		BiasLabel:         bias,
		SnapshotPrice:     snapshotPrice,
		AsOfUTC:           time.Now().UTC().Format("15:04 UTC"),
		LongTotalUSD:      raw.RealLevels.Totals.LongUSD,
		ShortTotalUSD:     raw.RealLevels.Totals.ShortUSD,
		NearestAbovePrice: raw.Highlights.DecisionSummary.NearestAbove.Price,
		NearestAboveDist:  raw.Highlights.DecisionSummary.NearestAbove.DistancePct,
		NearestBelowPrice: raw.Highlights.DecisionSummary.NearestBelow.Price,
		NearestBelowDist:  raw.Highlights.DecisionSummary.NearestBelow.DistancePct,
	}

	// Find the major liquidation pool (highest notional USD) for shorts and longs,
	// and retain all non-zero bands for multi-band density distribution rendering.
	levels := make([]LiquidationLevel, 0, len(raw.RealLevels.Levels))
	for _, lvl := range raw.RealLevels.Levels {
		if lvl.Price > 0 && lvl.NotionalUSD > 0 {
			levels = append(levels, LiquidationLevel{
				Price:       lvl.Price,
				Side:        lvl.Side,
				NotionalUSD: lvl.NotionalUSD,
			})
		}
		if lvl.Side == "short" {
			if lvl.NotionalUSD > data.MaxShortPoolUSD {
				data.MaxShortPoolUSD = lvl.NotionalUSD
				data.MaxShortPoolPrice = lvl.Price
				data.MaxShortPoolDist = lvl.DistancePct
			}
		} else if lvl.Side == "long" {
			if lvl.NotionalUSD > data.MaxLongPoolUSD {
				data.MaxLongPoolUSD = lvl.NotionalUSD
				data.MaxLongPoolPrice = lvl.Price
				data.MaxLongPoolDist = lvl.DistancePct
			}
		}
	}
	data.Levels = levels

	// 4. Update cache
	liqCacheMutex.Lock()
	liqCache[normSymbol] = &liqCacheEntry{
		data:      data,
		updatedAt: time.Now(),
	}
	liqCacheMutex.Unlock()

	return data
}

// formatUSDCompact formats USD amount into compact string ($123.4M, $1.2B, $45.6K)
func formatUSDCompact(val float64) string {
	abs := math.Abs(val)
	sign := ""
	if val < 0 {
		sign = "-"
	}

	if abs >= 1_000_000_000 {
		return fmt.Sprintf("%s$%.1fB", sign, abs/1_000_000_000)
	} else if abs >= 1_000_000 {
		return fmt.Sprintf("%s$%.1fM", sign, abs/1_000_000)
	} else if abs >= 1_000 {
		return fmt.Sprintf("%s$%.1fK", sign, abs/1_000)
	}
	return fmt.Sprintf("%s$%.1f", sign, abs)
}

func liveDistPct(targetPrice, currentPrice, fallbackDist float64) float64 {
	if currentPrice > 0 && targetPrice > 0 {
		return (targetPrice - currentPrice) / currentPrice * 100
	}
	return fallbackDist
}

func formatNearestBand(label string, price, fallbackDist, currentPrice float64, wantAbove bool) string {
	if price <= 0 {
		return ""
	}
	dist := liveDistPct(price, currentPrice, fallbackDist)
	priceStr := formatPriceWithDynamicPrecision(price)
	breached := currentPrice > 0 && ((wantAbove && price <= currentPrice) || (!wantAbove && price >= currentPrice))
	if breached {
		return fmt.Sprintf("%s breached (%s) (%+.2f%%)", label, priceStr, dist)
	}
	return fmt.Sprintf("%s %s (%+.2f%%)", label, priceStr, dist)
}

// FormatLiquidationMapPrompt formats liquidation map intelligence into compact prompt text
func FormatLiquidationMapPrompt(liq *LiquidationMapData) string {
	return FormatLiquidationMapPromptAtPrice(liq, 0)
}

// FormatLiquidationMapPromptAtPrice formats liquidation map intelligence using currentPrice
// to recompute live distances and flag bands/pools already breached since the snapshot.
func FormatLiquidationMapPromptAtPrice(liq *LiquidationMapData, currentPrice float64) string {
	if liq == nil {
		return ""
	}

	var sb strings.Builder
	var meta []string
	if liq.AsOfUTC != "" {
		meta = append(meta, "as of "+liq.AsOfUTC)
	}
	refPrice := currentPrice
	if refPrice <= 0 {
		refPrice = liq.SnapshotPrice
	}
	if refPrice > 0 {
		meta = append(meta, "ref "+formatPriceWithDynamicPrecision(refPrice))
	}
	if len(meta) > 0 {
		sb.WriteString(fmt.Sprintf("24H Liquidation Map (ByKaranteli, %s):\n", strings.Join(meta, ", ")))
	} else {
		sb.WriteString("24H Liquidation Map (ByKaranteli):\n")
	}

	sb.WriteString(fmt.Sprintf("  - Total Volume: Long %s vs Short %s\n",
		formatUSDCompact(liq.LongTotalUSD), formatUSDCompact(liq.ShortTotalUSD)))

	if liq.NearestAbovePrice > 0 || liq.NearestBelowPrice > 0 {
		var bands []string
		if s := formatNearestBand("Above", liq.NearestAbovePrice, liq.NearestAboveDist, currentPrice, true); s != "" {
			bands = append(bands, s)
		}
		if s := formatNearestBand("Below", liq.NearestBelowPrice, liq.NearestBelowDist, currentPrice, false); s != "" {
			bands = append(bands, s)
		}
		if len(bands) > 0 {
			sb.WriteString(fmt.Sprintf("  - Nearest Liquidation Bands: %s\n", strings.Join(bands, ", ")))
		}
	}

	if liq.MaxShortPoolUSD > 0 || liq.MaxLongPoolUSD > 0 {
		sb.WriteString("  - Largest Liquidation Pools:\n")
		if liq.MaxShortPoolUSD > 0 {
			shortDist := liveDistPct(liq.MaxShortPoolPrice, currentPrice, liq.MaxShortPoolDist)
			breachedTag := ""
			if currentPrice > 0 && liq.MaxShortPoolPrice > 0 && currentPrice >= liq.MaxShortPoolPrice {
				breachedTag = " [breached]"
			}
			sb.WriteString(fmt.Sprintf("    * Short Liquidation Pool: %s (%+.2f%%, ~%s)%s\n",
				formatPriceWithDynamicPrecision(liq.MaxShortPoolPrice), shortDist, formatUSDCompact(liq.MaxShortPoolUSD), breachedTag))
		}
		if liq.MaxLongPoolUSD > 0 {
			longDist := liveDistPct(liq.MaxLongPoolPrice, currentPrice, liq.MaxLongPoolDist)
			breachedTag := ""
			if currentPrice > 0 && liq.MaxLongPoolPrice > 0 && currentPrice <= liq.MaxLongPoolPrice {
				breachedTag = " [breached]"
			}
			sb.WriteString(fmt.Sprintf("    * Long Liquidation Pool:  %s (%+.2f%%, ~%s)%s\n",
				formatPriceWithDynamicPrecision(liq.MaxLongPoolPrice), longDist, formatUSDCompact(liq.MaxLongPoolUSD), breachedTag))
		}
	}

	if len(liq.Levels) > 0 && refPrice > 0 {
		if aboveStr := formatLiqDensitySide(liq.Levels, refPrice, true, 6); aboveStr != "" {
			sb.WriteString(fmt.Sprintf("  - Above Density (Short Liqs): %s\n", aboveStr))
		}
		if belowStr := formatLiqDensitySide(liq.Levels, refPrice, false, 6); belowStr != "" {
			sb.WriteString(fmt.Sprintf("  - Below Density (Long Liqs):  %s\n", belowStr))
		}
	}

	return strings.TrimRight(sb.String(), "\n")
}

func formatLiqDensitySide(levels []LiquidationLevel, refPrice float64, wantAbove bool, maxBands int) string {
	type bandItem struct {
		price    float64
		distPct  float64
		notional float64
		cumPct   float64
	}

	side := make([]LiquidationLevel, 0, len(levels)/2)
	sideTotal := 0.0
	for _, lvl := range levels {
		if lvl.Price <= 0 || lvl.NotionalUSD <= 0 {
			continue
		}
		if wantAbove && lvl.Side == "short" && lvl.Price > refPrice {
			side = append(side, lvl)
			sideTotal += lvl.NotionalUSD
		} else if !wantAbove && lvl.Side == "long" && lvl.Price < refPrice {
			side = append(side, lvl)
			sideTotal += lvl.NotionalUSD
		}
	}
	if len(side) == 0 || sideTotal <= 0 {
		return ""
	}

	sort.Slice(side, func(i, j int) bool {
		if wantAbove {
			return side[i].Price < side[j].Price
		}
		return side[i].Price > side[j].Price
	})

	// Walk outward from refPrice so cumulative % reflects liquidation mass cleared up to each level.
	all := make([]bandItem, 0, len(side))
	significant := make([]bandItem, 0, len(side))
	cum := 0.0
	minSig := sideTotal * 0.015
	for _, lvl := range side {
		cum += lvl.NotionalUSD
		item := bandItem{
			price:    lvl.Price,
			distPct:  (lvl.Price - refPrice) / refPrice * 100,
			notional: lvl.NotionalUSD,
			cumPct:   (cum / sideTotal) * 100,
		}
		all = append(all, item)
		if lvl.NotionalUSD >= minSig {
			significant = append(significant, item)
		}
	}

	chosen := significant
	if len(chosen) < 3 {
		chosen = all
	}
	if len(chosen) > maxBands {
		chosen = chosen[:maxBands]
	}

	parts := make([]string, len(chosen))
	for i, b := range chosen {
		parts[i] = fmt.Sprintf("%s (%+.2f%%, %s, cum %.0f%%)",
			formatPriceWithDynamicPrecision(b.price), b.distPct, formatUSDCompact(b.notional), b.cumPct)
	}
	return strings.Join(parts, " | ")
}
