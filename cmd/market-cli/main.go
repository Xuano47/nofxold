package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"nofx/cmd/internal/dotenv"
	"nofx/kernel"
	"nofx/logger"
	"nofx/market"
	"nofx/store"
	"os"
	"strings"
	"sync"
	"time"
)

func main() {
	fs := flag.NewFlagSet("bunny-market", flag.ExitOnError)
	var (
		exchange = fs.String("exchange", "binance", "Exchange data source: binance, okx, gate")
		tfsRaw   = fs.String("tfs", "15m,1h,4h", "Comma-separated timeframes")
		primary  = fs.String("primary", "1h", "Primary timeframe for top-level indicators")
		count    = fs.Int("count", 0, "Override K-line lookback count for all timeframes (0 = per-TF defaults: 15m:30, 1h:48, 4h:60, 1d:30; fallback 30)")
		style    = fs.String("style", "quant", "K-line display style: quant, compact, full")
		withMACD = fs.Bool("macd", false, "Include MACD indicator")
		withRSI  = fs.Bool("rsi", false, "Include RSI7/RSI14 indicators")
		withBOLL = fs.Bool("boll", false, "Include Bollinger Bands (BOLL) indicator")
		noLiq    = fs.Bool("no-liq", false, "Skip per-coin ByKaranteli 24H Liquidation Map")
		noMacro  = fs.Bool("no-macro", false, "Skip ByKaranteli global Spot ETF & Macro Calendar")
		noRisk   = fs.Bool("no-risk", false, "Skip global QQQ/DXY Yahoo macro risk line")
		noBTC     = fs.Bool("no-btc", false, "Skip top BTC Benchmark when BTCUSDT is not requested")
		noOptions = fs.Bool("no-options", false, "Skip Deribit BTC/ETH options context")
		apiKey    = fs.String("api-key", "", "ByKaranteli API key (defaults to BYKARANTELI_API_KEY)")
		envFile  = fs.String("env", "", "Path to .env file (default ./.env or BUNNY_ENV_FILE)")
		asJSON   = fs.Bool("json", false, "Output raw structured JSON instead of prompt snapshot")
		verbose  = fs.Bool("verbose", false, "Send internal diagnostic logs to stderr")
	)
	fs.Usage = func() {
		fmt.Fprintf(os.Stderr, "Usage: bunny-market [flags] SYMBOL [SYMBOL...]\n\nFlags:\n")
		fs.PrintDefaults()
	}

	rawArgs := parseFlagsAnywhere(fs, os.Args[1:])
	if len(rawArgs) == 0 {
		fs.Usage()
		os.Exit(1)
	}

	if logger.Log != nil {
		if *verbose {
			logger.Log.SetOutput(os.Stderr)
		} else {
			logger.Log.SetOutput(io.Discard)
		}
	}

	if err := dotenv.Load(*envFile); err != nil {
		fmt.Fprintf(os.Stderr, "Error loading env file: %v\n", err)
		os.Exit(1)
	}

	symbols := make([]string, 0, len(rawArgs))
	seen := make(map[string]bool, len(rawArgs))
	for _, raw := range rawArgs {
		s := market.Normalize(raw)
		if s == "" || seen[s] {
			continue
		}
		seen[s] = true
		symbols = append(symbols, s)
	}
	if len(symbols) == 0 {
		fmt.Fprintln(os.Stderr, "Error: no valid symbols provided")
		os.Exit(1)
	}

	var timeframes []string
	for _, tf := range strings.Split(*tfsRaw, ",") {
		tf = strings.TrimSpace(tf)
		if tf != "" {
			timeframes = append(timeframes, tf)
		}
	}
	if len(timeframes) == 0 {
		timeframes = []string{"15m", "1h", "4h"}
	}

	resolvedKey := strings.TrimSpace(*apiKey)
	if resolvedKey == "" {
		resolvedKey = strings.TrimSpace(os.Getenv("BYKARANTELI_API_KEY"))
	}

	cfg := store.GetDefaultStrategyConfig("zh")
	cfg.Indicators.Klines.SelectedTimeframes = timeframes
	cfg.Indicators.Klines.PrimaryTimeframe = *primary
	cfg.Indicators.Klines.KlineStyle = *style
	cfg.Indicators.EnableOI = true
	cfg.Indicators.EnableFundingRate = true
	cfg.Indicators.EnableOrderFlow = true
	cfg.Indicators.EnableEMA = true
	cfg.Indicators.EnableATR = true
	cfg.Indicators.EnableMACD = *withMACD
	cfg.Indicators.EnableRSI = *withRSI
	cfg.Indicators.EnableBOLL = *withBOLL
	if *noBTC {
		bFalse := false
		cfg.Indicators.EnableBTCBenchmark = &bFalse
	}
	if resolvedKey != "" && (!*noLiq || !*noMacro) {
		cfg.Indicators.EnableLiqMap = true
		cfg.Indicators.LiqMapAPIKey = resolvedKey
	}

	defaultCount := 30
	var countsByTF map[string]int
	if *count > 0 {
		defaultCount = *count
	} else {
		countsByTF = store.DefaultTimeframeCounts()
	}

	var (
		mu              sync.Mutex
		wg              sync.WaitGroup
		marketMap       = make(map[string]*market.Data, len(symbols)+1)
		traditionalRisk *market.TraditionalRiskContext
		macroETF        *market.MacroETFContext
		errs            []string
	)

	// Fetch requested symbols concurrently.
	for _, sym := range symbols {
		wg.Add(1)
		go func(s string) {
			defer wg.Done()
			d, err := market.GetWithTimeframeCountsForExchange(s, *exchange, timeframes, *primary, countsByTF, defaultCount)
			if err != nil {
				mu.Lock()
				errs = append(errs, fmt.Sprintf("%s: %v", s, err))
				mu.Unlock()
				return
			}
			if resolvedKey != "" && !*noLiq {
				d.LiquidationMap = market.GetLiquidationMapAtPrice(s, resolvedKey, d.CurrentPrice)
			}
			if !*noOptions {
				d.OptionsContext = market.GetDeribitOptionsContext(s)
			}
			mu.Lock()
			marketMap[s] = d
			mu.Unlock()
		}(sym)
	}

	// Fetch BTC benchmark if enabled and not already requested.
	if !*noBTC && !seen["BTCUSDT"] && !seen["BTC"] {
		wg.Add(1)
		go func() {
			defer wg.Done()
			d, err := market.GetWithTimeframeCountsForExchange("BTCUSDT", *exchange, timeframes, *primary, countsByTF, defaultCount)
			if err == nil && d != nil {
				mu.Lock()
				marketMap["BTCUSDT"] = d
				mu.Unlock()
			}
		}()
	}

	if !*noRisk {
		wg.Add(1)
		go func() {
			defer wg.Done()
			traditionalRisk = market.GetTraditionalRiskContext()
		}()
	}

	if resolvedKey != "" && !*noMacro {
		wg.Add(1)
		go func() {
			defer wg.Done()
			macroETF = market.GetMacroAndETFContext(resolvedKey)
		}()
	}

	wg.Wait()

	candidates := make([]kernel.CandidateCoin, 0, len(symbols))
	for _, s := range symbols {
		if marketMap[s] != nil {
			candidates = append(candidates, kernel.CandidateCoin{Symbol: s})
		}
	}
	if len(candidates) == 0 {
		fmt.Fprintf(os.Stderr, "Error: failed to fetch market data (%s)\n", strings.Join(errs, "; "))
		os.Exit(1)
	}
	for _, e := range errs {
		fmt.Fprintf(os.Stderr, "Warning: %s\n", e)
	}

	nowUTC := time.Now().UTC().Format("2006-01-02 15:04:05 UTC")

	if *asJSON {
		selectedData := make(map[string]*market.Data, len(candidates))
		for _, c := range candidates {
			selectedData[c.Symbol] = marketMap[c.Symbol]
		}
		payload := map[string]any{
			"time":     nowUTC,
			"exchange": *exchange,
			"market_context": map[string]any{
				"btc_benchmark":    marketMap["BTCUSDT"],
				"traditional_risk": traditionalRisk,
				"macro_etf":        macroETF,
			},
			"symbols": selectedData,
		}
		enc := json.NewEncoder(os.Stdout)
		enc.SetIndent("", "  ")
		if err := enc.Encode(payload); err != nil {
			fmt.Fprintf(os.Stderr, "Error encoding JSON: %v\n", err)
			os.Exit(1)
		}
		return
	}

	ctx := &kernel.Context{
		CurrentTime:     nowUTC,
		CandidateCoins:  candidates,
		MarketDataMap:   marketMap,
		TraditionalRisk: traditionalRisk,
		MacroETF:        macroETF,
	}

	eng := kernel.NewStrategyEngine(&cfg)
	fmt.Print(eng.BuildMarketSnapshot(ctx))
}

// parseFlagsAnywhere lets callers place flags before, between, or after positional symbols.
func parseFlagsAnywhere(fs *flag.FlagSet, args []string) []string {
	type boolFlagger interface {
		IsBoolFlag() bool
	}
	var flagArgs, posArgs []string
	for i := 0; i < len(args); i++ {
		arg := args[i]
		if arg == "--" {
			posArgs = append(posArgs, args[i+1:]...)
			break
		}
		if len(arg) > 1 && arg[0] == '-' {
			flagArgs = append(flagArgs, arg)
			if !strings.Contains(arg, "=") {
				name := strings.TrimLeft(arg, "-")
				if f := fs.Lookup(name); f != nil {
					if bf, ok := f.Value.(boolFlagger); !ok || !bf.IsBoolFlag() {
						if i+1 < len(args) {
							i++
							flagArgs = append(flagArgs, args[i])
						}
					}
				}
			}
			continue
		}
		posArgs = append(posArgs, arg)
	}
	_ = fs.Parse(flagArgs)
	return append(posArgs, fs.Args()...)
}
