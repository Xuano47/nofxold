package market

import (
	"encoding/json"
	"fmt"
	"io"
	"math"
	"net/http"
	"strings"
	"sync"
	"time"

	"nofx/logger"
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
	liqCacheTTL        = 20 * time.Minute // 20-minute cache TTL (saves 50% API calls)
	liqStaleTTL        = 2 * time.Hour   // Fallback to stale data up to 2 hours on network error/timeout
	liqNegativeTTL     = 10 * time.Minute
	bykaranteliBaseURL = "https://bykaranteli.com/api/liqmap/public"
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

// GetLiquidationMap fetches and extracts 24H liquidation map data for a symbol.
// Results are cached in memory (TTL 20m) to stay well within API quotas.
// If API fails or times out, it gracefully falls back to stale cache data (up to 2h).
func GetLiquidationMap(symbol string, apiKey string) *LiquidationMapData {
	if apiKey == "" || symbol == "" {
		return nil
	}

	normSymbol := NormalizeLiqMapSymbol(symbol)
	if normSymbol == "" {
		return nil
	}

	// 1. Check cache
	var staleData *LiquidationMapData
	liqCacheMutex.RLock()
	entry, found := liqCache[normSymbol]
	if found {
		if entry.notSupported && time.Since(entry.updatedAt) < liqNegativeTTL {
			liqCacheMutex.RUnlock()
			return nil
		}
		if entry.data != nil {
			if time.Since(entry.updatedAt) < liqCacheTTL {
				liqCacheMutex.RUnlock()
				return entry.data
			}
			// Keep stale candidate for fallback if within liqStaleTTL
			if time.Since(entry.updatedAt) < liqStaleTTL {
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

	data := &LiquidationMapData{
		Symbol:            symbol,
		BiasLabel:         bias,
		LongTotalUSD:      raw.RealLevels.Totals.LongUSD,
		ShortTotalUSD:     raw.RealLevels.Totals.ShortUSD,
		NearestAbovePrice: raw.Highlights.DecisionSummary.NearestAbove.Price,
		NearestAboveDist:  raw.Highlights.DecisionSummary.NearestAbove.DistancePct,
		NearestBelowPrice: raw.Highlights.DecisionSummary.NearestBelow.Price,
		NearestBelowDist:  raw.Highlights.DecisionSummary.NearestBelow.DistancePct,
	}

	// Find the major liquidation pool (highest notional USD) for shorts and longs
	for _, lvl := range raw.RealLevels.Levels {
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

// FormatLiquidationMapPrompt formats liquidation map intelligence into compact prompt text
func FormatLiquidationMapPrompt(liq *LiquidationMapData) string {
	if liq == nil {
		return ""
	}

	var sb strings.Builder
	sb.WriteString("24H Liquidation Map (ByKaranteli):\n")
	sb.WriteString(fmt.Sprintf("  - Total Volume: Long %s vs Short %s\n",
		formatUSDCompact(liq.LongTotalUSD), formatUSDCompact(liq.ShortTotalUSD)))

	if liq.NearestAbovePrice > 0 || liq.NearestBelowPrice > 0 {
		sb.WriteString(fmt.Sprintf("  - Nearest Liquidation Bands: Above %s (%+.2f%%), Below %s (%+.2f%%)\n",
			formatPriceWithDynamicPrecision(liq.NearestAbovePrice), liq.NearestAboveDist,
			formatPriceWithDynamicPrecision(liq.NearestBelowPrice), liq.NearestBelowDist))
	}

	if liq.MaxShortPoolUSD > 0 || liq.MaxLongPoolUSD > 0 {
		sb.WriteString("  - Largest Liquidation Pools:\n")
		if liq.MaxShortPoolUSD > 0 {
			sb.WriteString(fmt.Sprintf("    * Short Liquidation Pool: %s (%+.2f%%, ~%s)\n",
				formatPriceWithDynamicPrecision(liq.MaxShortPoolPrice), liq.MaxShortPoolDist, formatUSDCompact(liq.MaxShortPoolUSD)))
		}
		if liq.MaxLongPoolUSD > 0 {
			sb.WriteString(fmt.Sprintf("    * Long Liquidation Pool:  %s (%+.2f%%, ~%s)\n",
				formatPriceWithDynamicPrecision(liq.MaxLongPoolPrice), liq.MaxLongPoolDist, formatUSDCompact(liq.MaxLongPoolUSD)))
		}
	}

	return strings.TrimRight(sb.String(), "\n")
}
