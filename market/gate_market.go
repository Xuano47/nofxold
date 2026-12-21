package market

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"
)

const gatePublicBaseURL = "https://api.gateio.ws/api/v4/futures/usdt"

var (
	errGateSymbolNotListed      = errors.New("symbol not listed on gate")
	errGateUnsupportedInterval  = errors.New("interval not supported by gate")
	gateUnlistedCache           sync.Map // symbol -> time.Time
	gateHTTPClient              = &http.Client{Timeout: 15 * time.Second}
	gateSupportedKlineIntervals = map[string]bool{
		"1m": true, "5m": true, "15m": true, "30m": true,
		"1h": true, "4h": true, "8h": true, "1d": true,
	}
)

func isGateUnlisted(symbol string) bool {
	v, ok := gateUnlistedCache.Load(symbol)
	if !ok {
		return false
	}
	return time.Since(v.(time.Time)) < unlistedSymbolTTL
}

func markGateUnlisted(symbol string) {
	gateUnlistedCache.Store(symbol, time.Now())
}

// toGateContract converts "BTCUSDT" -> "BTC_USDT".
func toGateContract(symbol string) string {
	s := strings.ToUpper(strings.TrimSpace(symbol))
	if strings.Contains(s, "_") {
		return s
	}
	if strings.HasSuffix(s, "USDT") {
		base := strings.TrimSuffix(s, "USDT")
		return base + "_USDT"
	}
	return s + "_USDT"
}

func gateDoGET(path string) ([]byte, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, gatePublicBaseURL+path, nil)
	if err != nil {
		return nil, err
	}
	resp, err := gateHTTPClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("gate request failed: %w", err)
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if err != nil {
		return nil, fmt.Errorf("gate response read failed: %w", err)
	}

	if resp.StatusCode != http.StatusOK {
		var errBody struct {
			Label   string `json:"label"`
			Message string `json:"message"`
		}
		if json.Unmarshal(body, &errBody) == nil && errBody.Label == "CONTRACT_NOT_FOUND" {
			return nil, fmt.Errorf("%w: %s", errGateSymbolNotListed, errBody.Message)
		}
		return nil, fmt.Errorf("gate HTTP %d", resp.StatusCode)
	}
	return body, nil
}

// getKlinesFromGate fetches futures candlesticks from Gate public API in ascending chronological order.
func getKlinesFromGate(symbol, interval string, limit int) ([]Kline, error) {
	symbol = Normalize(symbol)
	tf := strings.ToLower(strings.TrimSpace(interval))
	if !gateSupportedKlineIntervals[tf] {
		return nil, fmt.Errorf("%w: %s", errGateUnsupportedInterval, interval)
	}
	if isGateUnlisted(symbol) {
		return nil, errGateSymbolNotListed
	}
	if limit <= 0 || limit > 2000 {
		limit = 200
	}

	contract := toGateContract(symbol)
	path := fmt.Sprintf("/candlesticks?contract=%s&interval=%s&limit=%d", contract, tf, limit)
	body, err := gateDoGET(path)
	if err != nil {
		if errors.Is(err, errGateSymbolNotListed) {
			markGateUnlisted(symbol)
		}
		return nil, err
	}

	var rows []struct {
		T   int64  `json:"t"`   // Unix seconds
		O   string `json:"o"`
		H   string `json:"h"`
		L   string `json:"l"`
		C   string `json:"c"`
		V   int64  `json:"v"`   // Contract count
		Sum string `json:"sum"` // Quote volume (USDT)
	}
	if err := json.Unmarshal(body, &rows); err != nil {
		return nil, fmt.Errorf("gate candlesticks decode failed: %w", err)
	}
	if len(rows) == 0 {
		return nil, errors.New("gate returned empty candlesticks")
	}

	// Defensive check for ascending order
	if len(rows) > 1 && rows[0].T > rows[len(rows)-1].T {
		for i, j := 0, len(rows)-1; i < j; i, j = i+1, j-1 {
			rows[i], rows[j] = rows[j], rows[i]
		}
	}

	dur, err := TFDuration(tf)
	if err != nil {
		dur = 15 * time.Minute
	}
	intervalMs := dur.Milliseconds()

	klines := make([]Kline, 0, len(rows))
	for _, r := range rows {
		openPrice, err1 := strconv.ParseFloat(r.O, 64)
		highPrice, err2 := strconv.ParseFloat(r.H, 64)
		lowPrice, err3 := strconv.ParseFloat(r.L, 64)
		closePrice, err4 := strconv.ParseFloat(r.C, 64)
		quoteVol, _ := strconv.ParseFloat(r.Sum, 64)
		if err1 != nil || err2 != nil || err3 != nil || err4 != nil {
			continue
		}
		volBase := float64(r.V)
		if quoteVol > 0 && closePrice > 0 {
			volBase = quoteVol / closePrice
		}
		openTime := r.T * 1000
		klines = append(klines, Kline{
			OpenTime:    openTime,
			Open:        openPrice,
			High:        highPrice,
			Low:         lowPrice,
			Close:       closePrice,
			Volume:      volBase,
			CloseTime:   openTime + intervalMs - 1,
			QuoteVolume: quoteVol,
		})
	}
	if len(klines) == 0 {
		return nil, errors.New("gate candlestick list is unparseable")
	}
	return klines, nil
}

type gateContractDetail struct {
	FundingRate      string `json:"funding_rate"`
	FundingNextApply int64  `json:"funding_next_apply"`
	FundingInterval  int64  `json:"funding_interval"` // seconds
	PositionSize     int64  `json:"position_size"`
	QuantoMultiplier string `json:"quanto_multiplier"`
}

func fetchGateContractDetail(contract string) (*gateContractDetail, error) {
	body, err := gateDoGET("/contracts/" + contract)
	if err != nil {
		return nil, err
	}
	var detail gateContractDetail
	if err := json.Unmarshal(body, &detail); err != nil {
		return nil, fmt.Errorf("gate contract decode failed: %w", err)
	}
	return &detail, nil
}

func getGateFundingRate(symbol string) (float64, *FundingStats, error) {
	symbol = Normalize(symbol)
	contract := toGateContract(symbol)

	detail, err := fetchGateContractDetail(contract)
	if err != nil {
		return 0, nil, err
	}
	rate, _ := strconv.ParseFloat(detail.FundingRate, 64)
	nextFundingMs := detail.FundingNextApply * 1000
	intervalHours := 8
	if detail.FundingInterval > 0 {
		if h := int(detail.FundingInterval / 3600); h > 0 && h <= 24 {
			intervalHours = h
		}
	}

	histBody, err := gateDoGET(fmt.Sprintf("/funding_rate?contract=%s&limit=%d", contract, fundingHistoryLimit))
	if err != nil {
		return rate, &FundingStats{NextFundingMs: nextFundingMs, FundingIntervalHours: intervalHours}, nil
	}
	var histRows []struct {
		T int64  `json:"t"`
		R string `json:"r"`
	}
	if err := json.Unmarshal(histBody, &histRows); err != nil {
		return rate, &FundingStats{NextFundingMs: nextFundingMs, FundingIntervalHours: intervalHours}, nil
	}
	if len(histRows) > 1 && histRows[0].T > histRows[len(histRows)-1].T {
		for i, j := 0, len(histRows)-1; i < j; i, j = i+1, j-1 {
			histRows[i], histRows[j] = histRows[j], histRows[i]
		}
	}

	rates := make([]float64, 0, len(histRows))
	for _, row := range histRows {
		if v, err := strconv.ParseFloat(row.R, 64); err == nil {
			rates = append(rates, v)
		}
	}
	stats := buildFundingStats(rates, rate, nextFundingMs)
	stats.FundingIntervalHours = intervalHours
	return rate, stats, nil
}

func getGateOpenInterestData(symbol string) (*OIData, error) {
	symbol = Normalize(symbol)
	contract := toGateContract(symbol)

	detail, err := fetchGateContractDetail(contract)
	if err != nil {
		return nil, err
	}
	qm, _ := strconv.ParseFloat(detail.QuantoMultiplier, 64)
	if qm <= 0 {
		qm = 1.0
	}
	latestOI := float64(detail.PositionSize) * qm
	if latestOI <= 0 {
		return nil, fmt.Errorf("gate open interest zero for %s", contract)
	}

	oi := &OIData{Latest: latestOI}

	histBody, err := gateDoGET(fmt.Sprintf("/contract_stats?contract=%s&interval=15m&limit=%d", contract, oiBucketLimit))
	if err != nil {
		return oi, nil
	}
	var histRows []struct {
		Time         int64   `json:"time"`
		OpenInterest float64 `json:"open_interest"`
	}
	if err := json.Unmarshal(histBody, &histRows); err != nil || len(histRows) < 2 {
		return oi, nil
	}
	if histRows[0].Time > histRows[len(histRows)-1].Time {
		for i, j := 0, len(histRows)-1; i < j; i, j = i+1, j-1 {
			histRows[i], histRows[j] = histRows[j], histRows[i]
		}
	}

	values := make([]float64, 0, len(histRows))
	for _, row := range histRows {
		if row.OpenInterest > 0 {
			values = append(values, row.OpenInterest)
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
