package market

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"bunnytrade/logger"
)

const (
	binanceSpotAPIBase     = "https://api.binance.com"
	spotExchangeInfoTTL    = time.Hour
	spotDivergenceCacheTTL = 30 * time.Second
	spotDeltaNeutralThresh = 2.0 // |delta_ratio%| < 2.0% treated as neutral (not a divergence)
	spotDivergenceFetchLim = 6
	maxSpotPerpBasisPct    = 50.0 // |basis| above this signals misaligned units; suppress display
)

var (
	spotExchMu        sync.RWMutex
	spotExchSymbols   map[string]bool
	spotExchUpdatedAt time.Time

	spotDivCacheMu sync.RWMutex
	spotDivCache   = make(map[string]spotDivCacheEntry)

	spotDivHTTPClient = &http.Client{Timeout: 8 * time.Second}
)

type spotDivCacheEntry struct {
	data      *SpotPerpData
	fetchedAt time.Time
}

func resolveBinanceSpotSymbol(perpSymbol string) string {
	sym := Normalize(perpSymbol)
	spotSet := getCachedBinanceSpotSymbols()
	if len(spotSet) == 0 {
		return ""
	}
	if spotSet[sym] {
		return sym
	}
	prefix, _ := spotMultiplierForPerp(perpSymbol)
	if prefix != "" {
		stripped := strings.TrimPrefix(sym, strings.ToUpper(prefix))
		if stripped != sym && spotSet[stripped] {
			return stripped
		}
	}
	return ""
}

func isUpperASCII(b byte) bool {
	return b >= 'A' && b <= 'Z'
}

// spotMultiplierForPerp parses the contract-size multiplier encoded in a perp
// base-asset prefix, checking longer prefixes first. The k rule is
// intentionally case-sensitive: only a lowercase "k" followed by at least two
// uppercase letters counts (kPEPE -> 1000x, KNCUSDT -> 1x).
func spotMultiplierForPerp(perpSymbol string) (spotBasePrefix string, mult float64) {
	sym := strings.TrimSpace(perpSymbol)
	switch {
	case strings.HasPrefix(sym, "1000000"):
		return "1000000", 1_000_000
	case strings.HasPrefix(sym, "10000"):
		return "10000", 10_000
	case strings.HasPrefix(sym, "1000"):
		return "1000", 1_000
	case strings.HasPrefix(sym, "1M"):
		return "1M", 1_000_000
	case len(sym) >= 3 && sym[0] == 'k' && isUpperASCII(sym[1]) && isUpperASCII(sym[2]):
		return "k", 1_000
	default:
		return "", 1
	}
}

func getCachedBinanceSpotSymbols() map[string]bool {
	spotExchMu.RLock()
	if len(spotExchSymbols) > 0 && time.Since(spotExchUpdatedAt) < spotExchangeInfoTTL {
		out := spotExchSymbols
		spotExchMu.RUnlock()
		return out
	}
	spotExchMu.RUnlock()

	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, binanceSpotAPIBase+"/api/v3/exchangeInfo?symbolStatus=TRADING", nil)
	if err != nil {
		return nil
	}
	resp, err := spotDivHTTPClient.Do(req)
	if err != nil {
		return nil
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil
	}

	var info struct {
		Symbols []struct {
			Symbol     string `json:"symbol"`
			Status     string `json:"status"`
			QuoteAsset string `json:"quoteAsset"`
		} `json:"symbols"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 32<<20)).Decode(&info); err != nil {
		return nil
	}

	out := make(map[string]bool, len(info.Symbols))
	for _, s := range info.Symbols {
		if s.Status == "TRADING" && s.QuoteAsset == "USDT" {
			out[s.Symbol] = true
		}
	}

	spotExchMu.Lock()
	spotExchSymbols = out
	spotExchUpdatedAt = time.Now()
	spotExchMu.Unlock()
	return out
}

func fetchBinanceSpot1hKlines(spotSymbol string, limit int) ([]Kline, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()

	url := fmt.Sprintf("%s/api/v3/klines?symbol=%s&interval=1h&limit=%d", binanceSpotAPIBase, spotSymbol, limit)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	resp, err := spotDivHTTPClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if err != nil {
		return nil, err
	}
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("spot klines HTTP %d", resp.StatusCode)
	}

	var raw [][]interface{}
	if err := json.Unmarshal(body, &raw); err != nil {
		return nil, err
	}

	out := make([]Kline, 0, len(raw))
	for _, item := range raw {
		if len(item) < 11 {
			continue
		}
		openTimeF, ok0 := item[0].(float64)
		closeTimeF, ok6 := item[6].(float64)
		if !ok0 || !ok6 {
			continue
		}
		parseF := func(v interface{}) float64 {
			switch x := v.(type) {
			case string:
				f, _ := strconv.ParseFloat(x, 64)
				return f
			case float64:
				return x
			default:
				return 0
			}
		}
		out = append(out, Kline{
			OpenTime:            int64(openTimeF),
			Open:                parseF(item[1]),
			High:                parseF(item[2]),
			Low:                 parseF(item[3]),
			Close:               parseF(item[4]),
			Volume:              parseF(item[5]),
			CloseTime:           int64(closeTimeF),
			QuoteVolume:         parseF(item[7]),
			TakerBuyBaseVolume:  parseF(item[9]),
			TakerBuyQuoteVolume: parseF(item[10]),
		})
	}
	return out, nil
}

// FetchSpotPerpDivergence retrieves Binance spot 1h klines (zero aggTrades) and compares
// spot vs perp volume, basis, and taker delta against perpKlines1h.
func FetchSpotPerpDivergence(symbol string, perpCurrentPrice float64, perpKlines1h []Kline) *SpotPerpData {
	spotSym := resolveBinanceSpotSymbol(symbol)
	if spotSym == "" || len(perpKlines1h) == 0 {
		return nil
	}

	prefix, multiplier := spotMultiplierForPerp(symbol)
	if prefix != "" {
		stripped := strings.TrimPrefix(Normalize(symbol), strings.ToUpper(prefix))
		if stripped != spotSym {
			multiplier = 1
		}
	}
	cacheKey := Normalize(symbol) + "|" + spotSym

	now := time.Now()
	spotDivCacheMu.RLock()
	entry, ok := spotDivCache[cacheKey]
	spotDivCacheMu.RUnlock()
	if ok && now.Sub(entry.fetchedAt) < spotDivergenceCacheTTL {
		if entry.data == nil {
			return nil
		}
		cp := *entry.data
		if perpCurrentPrice > 0 && cp.SpotPrice > 0 {
			scale := cp.SpotMultiplier
			if scale <= 0 {
				scale = 1
			}
			scaledSpot := cp.SpotPrice * scale
			cp.PerpSpotBasisPct = (perpCurrentPrice - scaledSpot) / scaledSpot * 100
			cp.BasisSuppressed = math.Abs(cp.PerpSpotBasisPct) > maxSpotPerpBasisPct
			if cp.BasisSuppressed {
				logger.Warnf("Spot vs Perp basis anomaly for %s: %+.2f%% (perp %.8f vs scaled spot %.8f ×%.0f), suppressing basis",
					cp.SpotSymbol, cp.PerpSpotBasisPct, perpCurrentPrice, cp.SpotPrice, scale)
			}
		}
		return &cp
	}

	spotKlines, err := fetchBinanceSpot1hKlines(spotSym, spotDivergenceFetchLim)
	if err != nil || len(spotKlines) == 0 {
		return nil
	}

	res := ComputeSpotPerpDivergence(spotSym, multiplier, perpCurrentPrice, perpKlines1h, spotKlines, now.UnixMilli())
	spotDivCacheMu.Lock()
	spotDivCache[cacheKey] = spotDivCacheEntry{data: res, fetchedAt: now}
	spotDivCacheMu.Unlock()
	return res
}

// ComputeSpotPerpDivergence computes pure spot/perp basis, volume share, and delta alignment.
// spotMultiplier scales the spot price to the perp contract's base unit (e.g. 1000 for 1000PEPEUSDT);
// volume and delta figures are already USDT notional and are never scaled.
func ComputeSpotPerpDivergence(spotSymbol string, spotMultiplier, perpCurrentPrice float64, perpKlines1h, spotKlines1h []Kline, nowMs int64) *SpotPerpData {
	if len(perpKlines1h) == 0 || len(spotKlines1h) == 0 {
		return nil
	}
	if spotMultiplier <= 0 {
		spotMultiplier = 1
	}

	spotLatest := spotKlines1h[len(spotKlines1h)-1].Close
	if spotLatest <= 0 {
		return nil
	}
	perpPx := perpCurrentPrice
	if perpPx <= 0 {
		perpPx = perpKlines1h[len(perpKlines1h)-1].Close
	}
	scaledSpot := spotLatest * spotMultiplier
	basisPct := (perpPx - scaledSpot) / scaledSpot * 100
	basisSuppressed := math.Abs(basisPct) > maxSpotPerpBasisPct
	if basisSuppressed {
		logger.Warnf("Spot vs Perp basis anomaly for %s: %+.2f%% (perp %.8f vs scaled spot %.8f ×%.0f), suppressing basis",
			spotSymbol, basisPct, perpPx, spotLatest, spotMultiplier)
	}

	closedPerp, _, _ := splitClosedAndForming(perpKlines1h, nowMs)
	closedSpot, _, _ := splitClosedAndForming(spotKlines1h, nowMs)
	if len(closedPerp) == 0 || len(closedSpot) == 0 {
		return nil
	}

	spotByOpen := make(map[int64]Kline, len(closedSpot))
	for _, b := range closedSpot {
		spotByOpen[b.OpenTime] = b
	}

	latestPerp := closedPerp[len(closedPerp)-1]
	latestSpot, has1hMatch := spotByOpen[latestPerp.OpenTime]
	if !has1hMatch {
		return nil
	}

	perp1hDelta, perp1hRatio, okP1 := calcKlineDelta(latestPerp)
	spot1hDelta, spot1hRatio, okS1 := calcKlineDelta(latestSpot)
	if !okP1 || !okS1 || latestPerp.QuoteVolume <= 0 {
		return nil
	}

	out := &SpotPerpData{
		SpotSymbol:        spotSymbol,
		SpotPrice:         spotLatest,
		SpotMultiplier:    spotMultiplier,
		PerpSpotBasisPct:  basisPct,
		BasisSuppressed:   basisSuppressed,
		SpotVol1hUSD:      latestSpot.QuoteVolume,
		SpotPerpVolRatio1: (latestSpot.QuoteVolume / latestPerp.QuoteVolume) * 100,
		SpotDelta1hUSDT:   spot1hDelta,
		SpotDelta1hRatio:  spot1hRatio,
		PerpDelta1hUSDT:   perp1hDelta,
		PerpDelta1hRatio:  perp1hRatio,
		Aligned1h:         classifySpotPerpAlignment(spot1hRatio, perp1hRatio),
	}

	if len(closedPerp) >= 4 {
		last4Perp := closedPerp[len(closedPerp)-4:]
		last4Spot := make([]Kline, 0, 4)
		allMatched := true
		var perp4hVol, spot4hVol float64
		for _, pb := range last4Perp {
			sb, ok := spotByOpen[pb.OpenTime]
			if !ok {
				allMatched = false
				break
			}
			last4Spot = append(last4Spot, sb)
			perp4hVol += pb.QuoteVolume
			spot4hVol += sb.QuoteVolume
		}
		if allMatched && perp4hVol > 0 {
			pDelta4, pRatio4, okP4 := aggregateClosedDelta(last4Perp)
			sDelta4, sRatio4, okS4 := aggregateClosedDelta(last4Spot)
			if okP4 && okS4 {
				out.Has4h = true
				out.SpotVol4hUSD = spot4hVol
				out.SpotPerpVolRatio4 = (spot4hVol / perp4hVol) * 100
				out.SpotDelta4hUSDT = sDelta4
				out.SpotDelta4hRatio = sRatio4
				out.PerpDelta4hUSDT = pDelta4
				out.PerpDelta4hRatio = pRatio4
				out.Aligned4h = classifySpotPerpAlignment(sRatio4, pRatio4)
			}
		}
	}

	return out
}

func classifySpotPerpAlignment(spotRatioPct, perpRatioPct float64) string {
	if math.Abs(spotRatioPct) < spotDivergenceNeutral() || math.Abs(perpRatioPct) < spotDivergenceNeutral() {
		return "neutral"
	}
	if spotRatioPct > 0 && perpRatioPct > 0 {
		return "aligned_buy"
	}
	if spotRatioPct < 0 && perpRatioPct < 0 {
		return "aligned_sell"
	}
	if perpRatioPct > 0 && spotRatioPct < 0 {
		return "div_perp_buy_spot_sell"
	}
	return "div_spot_buy_perp_sell"
}

func spotDivergenceNeutral() float64 {
	return spotDeltaNeutralThresh
}

// FormatSpotPerpPrompt formats compact Spot vs Perp basis, volume share, and delta alignment lines.
func FormatSpotPerpPrompt(sp *SpotPerpData) string {
	if sp == nil {
		return ""
	}
	var sb strings.Builder
	spotLabel := fmt.Sprintf("%s %s", sp.SpotSymbol, formatPriceWithDynamicPrecision(sp.SpotPrice))
	if sp.SpotMultiplier > 1 {
		scaledSpot := sp.SpotPrice * sp.SpotMultiplier
		spotLabel = fmt.Sprintf("%s(×%.0f) %s", sp.SpotSymbol, sp.SpotMultiplier, formatPriceWithDynamicPrecision(scaledSpot))
	}
	basisPart := ""
	if !sp.BasisSuppressed {
		basisPart = fmt.Sprintf("basis: %+.3f%% (spot %s) | ", sp.PerpSpotBasisPct, spotLabel)
	}
	sb.WriteString(fmt.Sprintf("Spot vs Perp (%s, closed 1h/4h):\n", sp.SpotSymbol))
	if sp.Has4h {
		sb.WriteString(fmt.Sprintf("  %sspot_vol: 1h %s (%.1f%% of perp), 4h %s (%.1f%% of perp)\n",
			basisPart,
			formatUSDCompact(sp.SpotVol1hUSD), sp.SpotPerpVolRatio1,
			formatUSDCompact(sp.SpotVol4hUSD), sp.SpotPerpVolRatio4))
		sb.WriteString(fmt.Sprintf("  1h_delta: spot %s (%+.1f%%) vs perp %s (%+.1f%%) [%s] | 4h_delta: spot %s (%+.1f%%) vs perp %s (%+.1f%%) [%s]",
			FormatCompactUSDT(sp.SpotDelta1hUSDT), sp.SpotDelta1hRatio,
			FormatCompactUSDT(sp.PerpDelta1hUSDT), sp.PerpDelta1hRatio, sp.Aligned1h,
			FormatCompactUSDT(sp.SpotDelta4hUSDT), sp.SpotDelta4hRatio,
			FormatCompactUSDT(sp.PerpDelta4hUSDT), sp.PerpDelta4hRatio, sp.Aligned4h))
	} else {
		sb.WriteString(fmt.Sprintf("  %sspot_vol_1h: %s (%.1f%% of perp)\n",
			basisPart,
			formatUSDCompact(sp.SpotVol1hUSD), sp.SpotPerpVolRatio1))
		sb.WriteString(fmt.Sprintf("  1h_delta: spot %s (%+.1f%%) vs perp %s (%+.1f%%) [%s]",
			FormatCompactUSDT(sp.SpotDelta1hUSDT), sp.SpotDelta1hRatio,
			FormatCompactUSDT(sp.PerpDelta1hUSDT), sp.PerpDelta1hRatio, sp.Aligned1h))
	}
	return sb.String()
}
