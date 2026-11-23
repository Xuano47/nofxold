package market

import (
	"os"
	"testing"
)

func TestOKXAndGateHelpers(t *testing.T) {
	if got := toOKXInstID("BTCUSDT"); got != "BTC-USDT-SWAP" {
		t.Fatalf("toOKXInstID: want BTC-USDT-SWAP, got %s", got)
	}
	if got := baseCoinFromSymbol("ETHUSDT"); got != "ETH" {
		t.Fatalf("baseCoinFromSymbol: want ETH, got %s", got)
	}
	if got := toOKXBar("4h"); got != "4H" {
		t.Fatalf("toOKXBar(4h): want 4H, got %s", got)
	}
	if got := toOKXBar("15m"); got != "15m" {
		t.Fatalf("toOKXBar(15m): want 15m, got %s", got)
	}
	if got := toOKXBar("1d"); got != "1Dutc" {
		t.Fatalf("toOKXBar(1d): want 1Dutc, got %s", got)
	}
	if got := toGateContract("SOLUSDT"); got != "SOL_USDT" {
		t.Fatalf("toGateContract: want SOL_USDT, got %s", got)
	}
	if got := marketCacheKey("OKX", "btcusdt"); got != "okx:BTCUSDT" {
		t.Fatalf("marketCacheKey: want okx:BTCUSDT, got %s", got)
	}
	if got := marketCacheKey("", "ethusdt"); got != "binance:ETHUSDT" {
		t.Fatalf("marketCacheKey default: want binance:ETHUSDT, got %s", got)
	}
}

func TestGetOKXMarketLive(t *testing.T) {
	if os.Getenv("NOFX_LIVE_TEST") != "1" {
		t.Skip("set NOFX_LIVE_TEST=1 to run live OKX public market smoke test")
	}

	klines, err := getKlinesFromOKX("BTCUSDT", "15m", 10)
	if err != nil {
		t.Fatalf("getKlinesFromOKX failed: %v", err)
	}
	if len(klines) < 2 || klines[0].OpenTime >= klines[len(klines)-1].OpenTime {
		t.Fatalf("expected ascending OKX klines, got len=%d", len(klines))
	}

	rate, stats, err := getOKXFundingRate("BTCUSDT")
	if err != nil {
		t.Fatalf("getOKXFundingRate failed: %v", err)
	}
	if stats == nil {
		t.Fatal("expected non-nil OKX funding stats")
	}
	t.Logf("OKX BTCUSDT funding=%.6f%% 7dSamples=%d", rate*100, stats.Samples7d)

	oi, err := getOKXOpenInterestData("BTCUSDT")
	if err != nil {
		t.Fatalf("getOKXOpenInterestData failed: %v", err)
	}
	if oi.Latest <= 0 {
		t.Fatalf("expected positive OKX OI, got %+v", oi)
	}
	t.Logf("OKX BTCUSDT OI=%.2f samples=%d 1h=%+.2f%%", oi.Latest, oi.Samples, oi.Change1hPct)
}

func TestGetGateMarketLive(t *testing.T) {
	if os.Getenv("NOFX_LIVE_TEST") != "1" {
		t.Skip("set NOFX_LIVE_TEST=1 to run live Gate public market smoke test")
	}

	klines, err := getKlinesFromGate("BTCUSDT", "15m", 10)
	if err != nil {
		t.Fatalf("getKlinesFromGate failed: %v", err)
	}
	if len(klines) < 2 || klines[0].OpenTime >= klines[len(klines)-1].OpenTime {
		t.Fatalf("expected ascending Gate klines, got len=%d", len(klines))
	}

	rate, stats, err := getGateFundingRate("BTCUSDT")
	if err != nil {
		t.Fatalf("getGateFundingRate failed: %v", err)
	}
	if stats == nil {
		t.Fatal("expected non-nil Gate funding stats")
	}
	t.Logf("Gate BTCUSDT funding=%.6f%% 7dSamples=%d", rate*100, stats.Samples7d)

	oi, err := getGateOpenInterestData("BTCUSDT")
	if err != nil {
		t.Fatalf("getGateOpenInterestData failed: %v", err)
	}
	if oi.Latest <= 0 {
		t.Fatalf("expected positive Gate OI, got %+v", oi)
	}
	t.Logf("Gate BTCUSDT OI=%.2f samples=%d 1h=%+.2f%%", oi.Latest, oi.Samples, oi.Change1hPct)
}
