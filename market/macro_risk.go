package market

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"nofx/logger"
	"strings"
	"sync"
	"time"
)

const (
	yahooChartBaseURL           = "https://query1.finance.yahoo.com/v8/finance/chart"
	traditionalRiskCacheTTL     = 5 * time.Minute
	traditionalRiskErrorBackoff = time.Minute
	traditionalRiskMaxStaleSec  = 2 * 3600 // Reject weekend/holiday quotes even if tradingPeriod claims active
)

var traditionalRiskHTTPClient = &http.Client{Timeout: 8 * time.Second}

// TraditionalRiskQuote holds live market metrics for a macro risk proxy (QQQ or DXY).
type TraditionalRiskQuote struct {
	Price    float64
	Change1d float64
	Has1h    bool
	Change1h float64
	Session  string
	IsActive bool
}

// TraditionalRiskContext holds global traditional market risk gauges shared across symbols.
type TraditionalRiskContext struct {
	QQQ       *TraditionalRiskQuote
	DXY       *TraditionalRiskQuote
	FetchedAt time.Time
}

var (
	traditionalRiskMu        sync.Mutex
	traditionalRiskCache     *TraditionalRiskContext
	traditionalRiskCachedAt  time.Time
	traditionalRiskLastErrAt time.Time
)

type yahooChartResponse struct {
	Chart struct {
		Result []struct {
			Meta struct {
				RegularMarketPrice   float64 `json:"regularMarketPrice"`
				RegularMarketTime    int64   `json:"regularMarketTime"`
				PreviousClose        float64 `json:"previousClose"`
				ChartPreviousClose   float64 `json:"chartPreviousClose"`
				CurrentTradingPeriod struct {
					Pre struct {
						Start int64 `json:"start"`
						End   int64 `json:"end"`
					} `json:"pre"`
					Regular struct {
						Start int64 `json:"start"`
						End   int64 `json:"end"`
					} `json:"regular"`
					Post struct {
						Start int64 `json:"start"`
						End   int64 `json:"end"`
					} `json:"post"`
				} `json:"currentTradingPeriod"`
			} `json:"meta"`
			Timestamp  []int64 `json:"timestamp"`
			Indicators struct {
				Quote []struct {
					Close []*float64 `json:"close"`
				} `json:"quote"`
			} `json:"indicators"`
		} `json:"result"`
	} `json:"chart"`
}

func detectYahooSession(periods struct {
	Pre struct {
		Start int64 `json:"start"`
		End   int64 `json:"end"`
	} `json:"pre"`
	Regular struct {
		Start int64 `json:"start"`
		End   int64 `json:"end"`
	} `json:"regular"`
	Post struct {
		Start int64 `json:"start"`
		End   int64 `json:"end"`
	} `json:"post"`
}, nowUnix int64) (string, bool) {
	if periods.Regular.Start > 0 && nowUnix >= periods.Regular.Start && nowUnix < periods.Regular.End {
		return "US Regular", true
	}
	if periods.Pre.Start > 0 && periods.Pre.End > periods.Pre.Start && nowUnix >= periods.Pre.Start && nowUnix < periods.Pre.End {
		return "US Pre", true
	}
	if periods.Post.Start > 0 && periods.Post.End > periods.Post.Start && nowUnix >= periods.Post.Start && nowUnix < periods.Post.End {
		return "US After", true
	}
	return "", false
}

func parseYahooChartQuote(body []byte, nowUnix int64, want1h bool) (*TraditionalRiskQuote, error) {
	var parsed yahooChartResponse
	if err := json.Unmarshal(body, &parsed); err != nil {
		return nil, fmt.Errorf("yahoo chart decode failed: %w", err)
	}
	if len(parsed.Chart.Result) == 0 {
		return nil, fmt.Errorf("yahoo chart returned empty result")
	}
	res := parsed.Chart.Result[0]
	meta := res.Meta

	session, active := detectYahooSession(meta.CurrentTradingPeriod, nowUnix)
	out := &TraditionalRiskQuote{
		Session:  session,
		IsActive: active,
	}
	if !active {
		return out, nil
	}

	type barPoint struct {
		ts    int64
		close float64
	}
	var validBars []barPoint
	if len(res.Indicators.Quote) > 0 {
		closes := res.Indicators.Quote[0].Close
		n := len(res.Timestamp)
		if len(closes) < n {
			n = len(closes)
		}
		validBars = make([]barPoint, 0, n)
		for i := 0; i < n; i++ {
			if closes[i] != nil && *closes[i] > 0 {
				validBars = append(validBars, barPoint{ts: res.Timestamp[i], close: *closes[i]})
			}
		}
	}

	// Guard against misleading weekend/holiday tradingPeriod windows (e.g. DX-Y.NYB on Sundays)
	latestTs := meta.RegularMarketTime
	if len(validBars) > 0 && validBars[len(validBars)-1].ts > latestTs {
		latestTs = validBars[len(validBars)-1].ts
	}
	if latestTs > 0 && nowUnix-latestTs > traditionalRiskMaxStaleSec {
		out.IsActive = false
		out.Session = ""
		return out, nil
	}

	var price float64
	if session == "US Pre" || session == "US After" {
		if len(validBars) > 0 {
			price = validBars[len(validBars)-1].close
		} else {
			price = meta.RegularMarketPrice
		}
	} else {
		price = meta.RegularMarketPrice
		if price <= 0 && len(validBars) > 0 {
			price = validBars[len(validBars)-1].close
		}
	}
	if price <= 0 {
		return nil, fmt.Errorf("yahoo chart missing valid price")
	}
	out.Price = price

	prevClose := meta.PreviousClose
	if prevClose <= 0 {
		prevClose = meta.ChartPreviousClose
	}
	if prevClose > 0 {
		out.Change1d = ((price - prevClose) / prevClose) * 100
	}

	if want1h && len(validBars) >= 2 {
		latestTs := validBars[len(validBars)-1].ts
		for i := len(validBars) - 2; i >= 0; i-- {
			deltaSec := latestTs - validBars[i].ts
			if deltaSec >= 3600 {
				if deltaSec <= 5400 && validBars[i].close > 0 {
					out.Has1h = true
					out.Change1h = ((price - validBars[i].close) / validBars[i].close) * 100
				}
				break
			}
		}
	}

	return out, nil
}

func fetchYahooQuote(symbol string, nowUnix int64, want1h bool) (*TraditionalRiskQuote, error) {
	url := fmt.Sprintf("%s/%s?interval=15m&range=1d&includePrePost=true", yahooChartBaseURL, symbol)
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "Mozilla/5.0")
	req.Header.Set("Accept", "application/json")

	resp, err := traditionalRiskHTTPClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(io.LimitReader(resp.Body, 2<<20))
	if err != nil {
		return nil, err
	}
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("yahoo HTTP %d", resp.StatusCode)
	}

	return parseYahooChartQuote(body, nowUnix, want1h)
}

// GetTraditionalRiskContext returns globally cached QQQ & DXY risk gauges (5m TTL, 1m error backoff).
func GetTraditionalRiskContext() *TraditionalRiskContext {
	traditionalRiskMu.Lock()
	if traditionalRiskCache != nil && time.Since(traditionalRiskCachedAt) < traditionalRiskCacheTTL {
		cached := traditionalRiskCache
		traditionalRiskMu.Unlock()
		return cached
	}
	if !traditionalRiskLastErrAt.IsZero() && time.Since(traditionalRiskLastErrAt) < traditionalRiskErrorBackoff {
		traditionalRiskMu.Unlock()
		return nil
	}
	traditionalRiskMu.Unlock()

	now := time.Now()
	nowUnix := now.Unix()

	var (
		qqq    *TraditionalRiskQuote
		dxy    *TraditionalRiskQuote
		qqqErr error
		dxyErr error
		wg     sync.WaitGroup
	)
	wg.Add(2)
	go func() {
		defer wg.Done()
		qqq, qqqErr = fetchYahooQuote("QQQ", nowUnix, true)
	}()
	go func() {
		defer wg.Done()
		dxy, dxyErr = fetchYahooQuote("DX-Y.NYB", nowUnix, false)
	}()
	wg.Wait()

	if qqqErr != nil && dxyErr != nil {
		logger.Infof("⚠️ Traditional macro risk fetch failed (QQQ: %v, DXY: %v)", qqqErr, dxyErr)
		traditionalRiskMu.Lock()
		traditionalRiskLastErrAt = time.Now()
		traditionalRiskMu.Unlock()
		return nil
	}

	res := &TraditionalRiskContext{
		QQQ:       qqq,
		DXY:       dxy,
		FetchedAt: now,
	}

	traditionalRiskMu.Lock()
	traditionalRiskCache = res
	traditionalRiskCachedAt = now
	traditionalRiskLastErrAt = time.Time{}
	traditionalRiskMu.Unlock()

	return res
}

// FormatTraditionalRiskContext renders a compact QQQ & DXY line when traditional markets are open.
func FormatTraditionalRiskContext(r *TraditionalRiskContext) string {
	if r == nil {
		return ""
	}
	var parts []string
	if r.QQQ != nil && r.QQQ.IsActive && r.QQQ.Price > 0 {
		if r.QQQ.Has1h {
			parts = append(parts, fmt.Sprintf("QQQ %.2f (1d: %+.2f%%, 1h: %+.2f%%) [%s]",
				r.QQQ.Price, r.QQQ.Change1d, r.QQQ.Change1h, r.QQQ.Session))
		} else {
			parts = append(parts, fmt.Sprintf("QQQ %.2f (1d: %+.2f%%) [%s]",
				r.QQQ.Price, r.QQQ.Change1d, r.QQQ.Session))
		}
	}
	if r.DXY != nil && r.DXY.IsActive && r.DXY.Price > 0 {
		parts = append(parts, fmt.Sprintf("DXY %.2f (1d: %+.2f%%)", r.DXY.Price, r.DXY.Change1d))
	}
	if len(parts) == 0 {
		return ""
	}
	return "  - Macro Risk: " + strings.Join(parts, " | ") + "\n"
}
