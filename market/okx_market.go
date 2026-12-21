package market

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"bunnytrade/logger"
	"strconv"
	"strings"
	"sync"
	"time"
)

const okxPublicBaseURL = "https://www.okx.com"

var (
	errOKXSymbolNotListed = errors.New("symbol not listed on okx")
	okxUnlistedCache      sync.Map // symbol -> time.Time
	okxHTTPClient         = &http.Client{Timeout: 15 * time.Second}
)

func isOKXUnlisted(symbol string) bool {
	v, ok := okxUnlistedCache.Load(symbol)
	if !ok {
		return false
	}
	return time.Since(v.(time.Time)) < unlistedSymbolTTL
}

func markOKXUnlisted(symbol string) {
	okxUnlistedCache.Store(symbol, time.Now())
}

// toOKXInstID converts "BTCUSDT" -> "BTC-USDT-SWAP".
func toOKXInstID(symbol string) string {
	s := strings.ToUpper(strings.TrimSpace(symbol))
	if strings.Contains(s, "-") {
		return s
	}
	if strings.HasSuffix(s, "USDT") {
		base := strings.TrimSuffix(s, "USDT")
		return base + "-USDT-SWAP"
	}
	return s + "-USDT-SWAP"
}

func baseCoinFromSymbol(symbol string) string {
	s := strings.ToUpper(strings.TrimSpace(symbol))
	if idx := strings.Index(s, "-"); idx > 0 {
		return s[:idx]
	}
	return strings.TrimSuffix(s, "USDT")
}

func toOKXBar(interval string) string {
	tf := strings.ToLower(strings.TrimSpace(interval))
	switch tf {
	case "1d":
		return "1Dutc"
	case "1h", "2h", "4h", "6h", "12h":
		return strings.ToUpper(tf)
	default:
		return tf
	}
}

func okxDoGET(path string) (json.RawMessage, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, okxPublicBaseURL+path, nil)
	if err != nil {
		return nil, err
	}
	resp, err := okxHTTPClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("okx request failed: %w", err)
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if err != nil {
		return nil, fmt.Errorf("okx response read failed: %w", err)
	}

	var envelope struct {
		Code string          `json:"code"`
		Msg  string          `json:"msg"`
		Data json.RawMessage `json:"data"`
	}
	if err := json.Unmarshal(body, &envelope); err != nil {
		if resp.StatusCode != http.StatusOK {
			return nil, fmt.Errorf("okx HTTP %d", resp.StatusCode)
		}
		return nil, fmt.Errorf("okx decode failed: %w", err)
	}
	if envelope.Code == "51001" {
		return nil, fmt.Errorf("%w: %s", errOKXSymbolNotListed, envelope.Msg)
	}
	if envelope.Code != "0" {
		return nil, fmt.Errorf("okx API error %s: %s", envelope.Code, envelope.Msg)
	}
	return envelope.Data, nil
}

// getKlinesFromOKX fetches swap candles from OKX public API in ascending chronological order.
func getKlinesFromOKX(symbol, interval string, limit int) ([]Kline, error) {
	symbol = Normalize(symbol)
	if isOKXUnlisted(symbol) {
		return nil, errOKXSymbolNotListed
	}
	if limit <= 0 || limit > 300 {
		limit = 200
	}

	instID := toOKXInstID(symbol)
	bar := toOKXBar(interval)
	path := fmt.Sprintf("/api/v5/market/candles?instId=%s&bar=%s&limit=%d", instID, bar, limit)
	raw, err := okxDoGET(path)
	if err != nil {
		if errors.Is(err, errOKXSymbolNotListed) {
			markOKXUnlisted(symbol)
		}
		return nil, err
	}

	var rows [][]string
	if err := json.Unmarshal(raw, &rows); err != nil {
		return nil, fmt.Errorf("okx candles decode failed: %w", err)
	}
	if len(rows) == 0 {
		return nil, errors.New("okx returned empty candles")
	}

	dur, err := TFDuration(interval)
	if err != nil {
		dur = 15 * time.Minute
	}
	intervalMs := dur.Milliseconds()

	// OKX returns newest candle at index 0; reverse to ascending time order.
	klines := make([]Kline, 0, len(rows))
	for i := len(rows) - 1; i >= 0; i-- {
		row := rows[i]
		if len(row) < 8 {
			continue
		}
		openTime, err1 := strconv.ParseInt(row[0], 10, 64)
		openPrice, err2 := strconv.ParseFloat(row[1], 64)
		highPrice, err3 := strconv.ParseFloat(row[2], 64)
		lowPrice, err4 := strconv.ParseFloat(row[3], 64)
		closePrice, err5 := strconv.ParseFloat(row[4], 64)
		volBase, _ := strconv.ParseFloat(row[6], 64)  // volCcy (base currency)
		volQuote, _ := strconv.ParseFloat(row[7], 64) // volCcyQuote (USDT)
		if err1 != nil || err2 != nil || err3 != nil || err4 != nil || err5 != nil {
			continue
		}
		klines = append(klines, Kline{
			OpenTime:    openTime,
			Open:        openPrice,
			High:        highPrice,
			Low:         lowPrice,
			Close:       closePrice,
			Volume:      volBase,
			CloseTime:   openTime + intervalMs - 1,
			QuoteVolume: volQuote,
		})
	}
	if len(klines) == 0 {
		return nil, errors.New("okx candle list is unparseable")
	}
	return klines, nil
}

func getOKXFundingRate(symbol string) (float64, *FundingStats, error) {
	symbol = Normalize(symbol)
	instID := toOKXInstID(symbol)

	raw, err := okxDoGET("/api/v5/public/funding-rate?instId=" + instID)
	if err != nil {
		return 0, nil, err
	}
	var currentRows []struct {
		FundingRate     string `json:"fundingRate"`
		FundingTime     string `json:"fundingTime"`
		NextFundingTime string `json:"nextFundingTime"`
	}
	if err := json.Unmarshal(raw, &currentRows); err != nil || len(currentRows) == 0 {
		return 0, nil, fmt.Errorf("okx funding-rate empty for %s", instID)
	}
	rate, _ := strconv.ParseFloat(currentRows[0].FundingRate, 64)
	nextFundingMs, _ := strconv.ParseInt(currentRows[0].FundingTime, 10, 64)

	intervalHours := 8
	ft, e1 := strconv.ParseInt(currentRows[0].FundingTime, 10, 64)
	nft, e2 := strconv.ParseInt(currentRows[0].NextFundingTime, 10, 64)
	if e1 == nil && e2 == nil && nft > ft {
		if h := int((nft - ft + 1_800_000) / 3_600_000); h > 0 && h <= 24 {
			intervalHours = h
		}
	}

	histRaw, err := okxDoGET(fmt.Sprintf("/api/v5/public/funding-rate-history?instId=%s&limit=%d", instID, fundingHistoryLimit))
	if err != nil {
		logger.Debugf("okx funding history fetch skipped for %s: %v", instID, err)
		return rate, &FundingStats{NextFundingMs: nextFundingMs, FundingIntervalHours: intervalHours}, nil
	}
	var histRows []struct {
		FundingRate string `json:"fundingRate"`
	}
	if err := json.Unmarshal(histRaw, &histRows); err != nil {
		return rate, &FundingStats{NextFundingMs: nextFundingMs, FundingIntervalHours: intervalHours}, nil
	}

	// OKX returns newest first; reverse to ascending order before slicing 7d/30d.
	rates := make([]float64, 0, len(histRows))
	for i := len(histRows) - 1; i >= 0; i-- {
		if v, err := strconv.ParseFloat(histRows[i].FundingRate, 64); err == nil {
			rates = append(rates, v)
		}
	}
	stats := buildFundingStats(rates, rate, nextFundingMs)
	stats.FundingIntervalHours = intervalHours
	return rate, stats, nil
}

func getOKXOpenInterestData(symbol string) (*OIData, error) {
	symbol = Normalize(symbol)
	instID := toOKXInstID(symbol)

	raw, err := okxDoGET("/api/v5/public/open-interest?instType=SWAP&instId=" + instID)
	if err != nil {
		return nil, err
	}
	var oiRows []struct {
		OiCcy string `json:"oiCcy"`
	}
	if err := json.Unmarshal(raw, &oiRows); err != nil || len(oiRows) == 0 {
		return nil, fmt.Errorf("okx open-interest empty for %s", instID)
	}
	latestOI, _ := strconv.ParseFloat(oiRows[0].OiCcy, 64)
	if latestOI <= 0 {
		return nil, fmt.Errorf("okx open-interest zero for %s", instID)
	}

	oi := &OIData{Latest: latestOI}

	// Fetch 15m OI history across coin contracts for 1h/4h/24h relative % changes.
	// Do not mix rubik all-contract OI into Avg24h since Latest is USDT-margined swap oiCcy.
	baseCoin := baseCoinFromSymbol(symbol)
	histRaw, err := okxDoGET(fmt.Sprintf("/api/v5/rubik/stat/contracts/open-interest-volume?ccy=%s&period=15m", baseCoin))
	if err != nil {
		return oi, nil
	}
	var histRows [][]string
	if err := json.Unmarshal(histRaw, &histRows); err != nil || len(histRows) < 2 {
		return oi, nil
	}

	// Rubik returns newest first; reverse to ascending time order.
	values := make([]float64, 0, len(histRows))
	for i := len(histRows) - 1; i >= 0; i-- {
		if len(histRows[i]) < 2 {
			continue
		}
		if v, err := strconv.ParseFloat(histRows[i][1], 64); err == nil && v > 0 {
			values = append(values, v)
		}
	}
	if len(values) >= 2 {
		oi.Change1hPct = oiChangeAgo(values, 1)
		oi.Change4hPct = oiChangeAgo(values, 4)
		oi.Change24hPct = oiChangeAgo(values, 24)
		oi.Samples = len(values)
	}
	return oi, nil
}
