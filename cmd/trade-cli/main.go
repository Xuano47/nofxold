package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"nofx/cmd/internal/dotenv"
	"nofx/logger"
	"nofx/market"
	"nofx/trader/binance"
	"nofx/trader/gate"
	"nofx/trader/okx"
	tradertypes "nofx/trader/types"
	"os"
	"strings"
)

func main() {
	if len(os.Args) < 2 {
		printUsage()
		os.Exit(1)
	}

	subcmd := os.Args[1]
	rest := os.Args[2:]

	if subcmd == "-h" || subcmd == "--help" || subcmd == "help" {
		printUsage()
		return
	}

	switch subcmd {
	case "init-risk":
		runInitRisk(rest)
	case "account":
		runAccount(rest)
	case "open":
		runOpen(rest)
	case "close":
		runClose(rest)
	case "update-sl":
		runUpdateSL(rest)
	default:
		fmt.Fprintf(os.Stderr, "Unknown subcommand %q\n\n", subcmd)
		printUsage()
		os.Exit(1)
	}
}

func printUsage() {
	fmt.Fprintf(os.Stderr, `Usage: bunny-trade <subcommand> [flags] [args]

Subcommands:
  init-risk   Write user-confirmed risk guardrails to risk.json
  account     Show balance, open positions, and active SL/TP protection
  open        Open a new position (defaults to DRY-RUN; requires --confirm for live execution)
  close       Close an open position (defaults to DRY-RUN; requires --confirm)
  update-sl   Update stop-loss / take-profit of an open position (defaults to DRY-RUN; requires --confirm)

Environment:
  BUNNY_ENV_FILE    Override path to .env file (default ./.env)
  BUNNY_RISK_FILE   Override path to risk.json (default ./risk.json)
  BINANCE_API_KEY / BINANCE_SECRET_KEY
  OKX_API_KEY / OKX_SECRET_KEY / OKX_PASSPHRASE
  GATE_API_KEY / GATE_SECRET_KEY
`)
}

func parseAllowedSymbols(raw string) []string {
	var allowed []string
	for _, s := range strings.Split(raw, ",") {
		s = strings.TrimSpace(s)
		if s == "" {
			continue
		}
		if norm := market.Normalize(s); norm != "" {
			allowed = append(allowed, norm)
		}
	}
	return allowed
}

func resolveRiskPath(flagVal string) string {
	if p := strings.TrimSpace(flagVal); p != "" {
		return p
	}
	return defaultRiskFilePath()
}

func initLogger(verbose bool) {
	if logger.Log == nil {
		return
	}
	if verbose {
		logger.Log.SetOutput(os.Stderr)
	} else {
		logger.Log.SetOutput(io.Discard)
	}
}

func buildTrader(exchange string) (tradertypes.Trader, error) {
	switch strings.ToLower(strings.TrimSpace(exchange)) {
	case "binance":
		key := strings.TrimSpace(os.Getenv("BINANCE_API_KEY"))
		sec := strings.TrimSpace(os.Getenv("BINANCE_SECRET_KEY"))
		if key == "" || sec == "" {
			return nil, fmt.Errorf("BINANCE_API_KEY and BINANCE_SECRET_KEY environment variables are required")
		}
		return binance.NewFuturesTrader(key, sec, "cli"), nil
	case "okx":
		key := strings.TrimSpace(os.Getenv("OKX_API_KEY"))
		sec := strings.TrimSpace(os.Getenv("OKX_SECRET_KEY"))
		pass := strings.TrimSpace(os.Getenv("OKX_PASSPHRASE"))
		if key == "" || sec == "" || pass == "" {
			return nil, fmt.Errorf("OKX_API_KEY, OKX_SECRET_KEY, and OKX_PASSPHRASE environment variables are required")
		}
		return okx.NewOKXTrader(key, sec, pass), nil
	case "gate":
		key := strings.TrimSpace(os.Getenv("GATE_API_KEY"))
		sec := strings.TrimSpace(os.Getenv("GATE_SECRET_KEY"))
		if key == "" || sec == "" {
			return nil, fmt.Errorf("GATE_API_KEY and GATE_SECRET_KEY environment variables are required")
		}
		return gate.NewGateTrader(key, sec), nil
	default:
		return nil, fmt.Errorf("unsupported exchange %q (supported: binance, okx, gate)", exchange)
	}
}

func runInitRisk(args []string) {
	fs := flag.NewFlagSet("init-risk", flag.ExitOnError)
	var (
		riskPath       = fs.String("risk", "", "Path to risk.json (default ./risk.json or BUNNY_RISK_FILE)")
		envFile        = fs.String("env", "", "Path to .env file (default ./.env or BUNNY_ENV_FILE)")
		exchange       = fs.String("exchange", "", "Exchange: binance, okx, or gate (required)")
		crossMargin    = fs.Bool("cross", true, "Use cross margin (false = isolated)")
		maxLeverage    = fs.Int("max-leverage", 0, "Maximum allowed leverage (required, >=1)")
		minPosUSD      = fs.Float64("min-usd", 12, "Minimum notional per trade in USDT")
		maxPosUSD      = fs.Float64("max-usd", 0, "Maximum notional per trade in USDT (required, >0)")
		maxRiskUSD     = fs.Float64("max-risk-usd", 0, "Maximum loss per trade at stop-loss in USDT (0 disables cap)")
		maxPositions   = fs.Int("max-positions", 0, "Maximum concurrent open positions (required, >=1)")
		allowDuplicate = fs.Bool("allow-duplicate", false, "Allow opening a symbol already held")
		allowedRaw     = fs.String("allowed-symbols", "", "Optional comma-separated whitelist (e.g. BTCUSDT,ETHUSDT)")
		asJSON         = fs.Bool("json", false, "Output JSON")
		verbose        = fs.Bool("verbose", false, "Verbose logs to stderr")
	)
	_ = parseFlagsAnywhere(fs, args)
	initLogger(*verbose)
	if err := dotenv.Load(*envFile); err != nil {
		fatal(err)
	}
	resolvedRisk := resolveRiskPath(*riskPath)

	allowed := parseAllowedSymbols(*allowedRaw)

	cfg := &RiskConfig{
		Exchange:             *exchange,
		CrossMargin:          *crossMargin,
		MaxLeverage:          *maxLeverage,
		MinPositionUSD:       *minPosUSD,
		MaxPositionUSD:       *maxPosUSD,
		MaxRiskPerTradeUSD:   *maxRiskUSD,
		MaxPositions:         *maxPositions,
		AllowDuplicateSymbol: *allowDuplicate,
		AllowedSymbols:       allowed,
	}
	if err := writeRiskConfig(resolvedRisk, cfg); err != nil {
		fatal(err)
	}

	if *asJSON {
		printJSON(map[string]any{"risk_file": resolvedRisk, "config": cfg})
		return
	}
	fmt.Printf("Saved risk config to %s:\n", resolvedRisk)
	fmt.Printf("  Exchange: %s | CrossMargin: %v | MaxLeverage: %dx\n", cfg.Exchange, cfg.CrossMargin, cfg.MaxLeverage)
	fmt.Printf("  Position Notional: [%.2f ~ %.2f] USDT | MaxRiskPerTrade: %.2f USDT\n", cfg.MinPositionUSD, cfg.MaxPositionUSD, cfg.MaxRiskPerTradeUSD)
	fmt.Printf("  MaxPositions: %d | AllowDuplicate: %v | AllowedSymbols: %v\n", cfg.MaxPositions, cfg.AllowDuplicateSymbol, cfg.AllowedSymbols)
}

func runAccount(args []string) {
	fs := flag.NewFlagSet("account", flag.ExitOnError)
	var (
		riskPath = fs.String("risk", "", "Path to risk.json (default ./risk.json or BUNNY_RISK_FILE)")
		envFile  = fs.String("env", "", "Path to .env file (default ./.env or BUNNY_ENV_FILE)")
		exchange = fs.String("exchange", "", "Override exchange (defaults to risk.json)")
		asJSON   = fs.Bool("json", false, "Output JSON")
		verbose  = fs.Bool("verbose", false, "Verbose logs to stderr")
	)
	_ = parseFlagsAnywhere(fs, args)
	initLogger(*verbose)
	if err := dotenv.Load(*envFile); err != nil {
		fatal(err)
	}
	resolvedRisk := resolveRiskPath(*riskPath)

	cfg, cfgErr := loadRiskConfig(resolvedRisk)
	exch := strings.TrimSpace(*exchange)
	if exch == "" && cfg != nil {
		exch = cfg.Exchange
	}
	if exch == "" {
		fatal(cfgErr)
	}

	tr, err := buildTrader(exch)
	if err != nil {
		fatal(err)
	}

	bal, err := tr.GetBalance()
	if err != nil {
		fatal(fmt.Errorf("failed to get balance: %w", err))
	}
	rawPos, err := tr.GetPositions()
	if err != nil {
		fatal(fmt.Errorf("failed to get positions: %w", err))
	}
	positions := parseActivePositions(rawPos)

	type posWithProtection struct {
		ActivePos
		StopLoss   float64 `json:"stop_loss,omitempty"`
		TakeProfit float64 `json:"take_profit,omitempty"`
	}
	enriched := make([]posWithProtection, 0, len(positions))
	for _, p := range positions {
		var sl, tp float64
		if orders, err := tr.GetOpenOrders(p.Symbol); err == nil {
			sl, tp = findProtectionPrices(orders, p.Side)
		}
		enriched = append(enriched, posWithProtection{ActivePos: p, StopLoss: sl, TakeProfit: tp})
	}

	if *asJSON {
		out := map[string]any{
			"exchange":  exch,
			"balance":   bal,
			"positions": enriched,
		}
		if cfg != nil {
			out["risk_config"] = cfg
		} else if cfgErr != nil {
			out["risk_config_warning"] = cfgErr.Error()
		}
		printJSON(out)
		return
	}

	fmt.Printf("Exchange: %s\n", exch)
	if cfg != nil {
		fmt.Printf("Risk Limits (%s): MaxLev %dx | Size [%.0f~%.0f] USDT | MaxRisk %.0f USDT | MaxPos %d\n",
			resolvedRisk, cfg.MaxLeverage, cfg.MinPositionUSD, cfg.MaxPositionUSD, cfg.MaxRiskPerTradeUSD, cfg.MaxPositions)
	} else if cfgErr != nil {
		fmt.Printf("⚠️  %v\n", cfgErr)
	}
	fmt.Printf("Balance: TotalEquity %.2f | Available %.2f | UnrealizedPnL %+.2f\n",
		toFloat(bal["total_equity"]), toFloat(bal["available_balance"]), toFloat(bal["unrealized_profit"]))

	if len(enriched) == 0 {
		fmt.Println("Positions: None")
		return
	}
	fmt.Printf("Positions (%d):\n", len(enriched))
	for _, p := range enriched {
		fmt.Printf("  - %s %s qty=%.4f entry=%.4f mark=%.4f uPnL=%+.2f lev=%.0fx | SL %.4f | TP %.4f\n",
			p.Symbol, strings.ToUpper(p.Side), p.Quantity, p.EntryPrice, p.MarkPrice, p.UnrealizedPnL, p.Leverage, p.StopLoss, p.TakeProfit)
	}
}

func runOpen(args []string) {
	fs := flag.NewFlagSet("open", flag.ExitOnError)
	var (
		riskPath = fs.String("risk", "", "Path to risk.json (default ./risk.json or BUNNY_RISK_FILE)")
		envFile  = fs.String("env", "", "Path to .env file (default ./.env or BUNNY_ENV_FILE)")
		symbol   = fs.String("symbol", "", "Symbol (e.g. BTC or BTCUSDT)")
		side     = fs.String("side", "", "Direction: long or short")
		usd      = fs.Float64("usd", 0, "Position notional size in USDT")
		riskUSD  = fs.Float64("risk-usd", 0, "Auto-size notional so loss at SL equals this USDT amount")
		leverage = fs.Int("leverage", 0, "Leverage multiplier")
		sl       = fs.Float64("sl", 0, "Mandatory protective stop-loss price")
		tp       = fs.Float64("tp", 0, "Optional take-profit price")
		confirm  = fs.Bool("confirm", false, "Actually execute live order (default is DRY-RUN)")
		asJSON   = fs.Bool("json", false, "Output JSON")
		verbose  = fs.Bool("verbose", false, "Verbose logs to stderr")
	)
	posArgs := parseFlagsAnywhere(fs, args)
	initLogger(*verbose)
	if err := dotenv.Load(*envFile); err != nil {
		fatal(err)
	}
	resolvedRisk := resolveRiskPath(*riskPath)

	sym := strings.TrimSpace(*symbol)
	if sym == "" && len(posArgs) > 0 {
		sym = posArgs[0]
	}

	cfg, err := loadRiskConfig(resolvedRisk)
	if err != nil {
		fatal(err)
	}

	tr, err := buildTrader(cfg.Exchange)
	if err != nil {
		fatal(err)
	}

	normSym := market.Normalize(sym)
	markPrice, err := tr.GetMarketPrice(normSym)
	if err != nil {
		fatal(fmt.Errorf("failed to fetch market price for %s: %w", normSym, err))
	}
	rawPos, err := tr.GetPositions()
	if err != nil {
		fatal(fmt.Errorf("failed to fetch active positions: %w", err))
	}
	activePos := parseActivePositions(rawPos)

	req := OpenRequest{
		Symbol:     normSym,
		Side:       *side,
		Notional:   *usd,
		RiskUSD:    *riskUSD,
		Leverage:   *leverage,
		StopLoss:   *sl,
		TakeProfit: *tp,
	}
	plan, err := validateOpenPlan(req, cfg, markPrice, activePos)
	if err != nil {
		fatal(err)
	}

	if !*confirm {
		if *asJSON {
			printJSON(map[string]any{"dry_run": true, "exchange": cfg.Exchange, "cross_margin": cfg.CrossMargin, "plan": plan})
			return
		}
		fmt.Printf("[DRY-RUN] Validation PASSED (%s, %s, CrossMargin=%v)\n", cfg.Exchange, plan.Symbol, cfg.CrossMargin)
		fmt.Printf("  Side: %s | Leverage: %dx | MarkPrice: %.4f\n", strings.ToUpper(plan.Side), plan.Leverage, plan.MarkPrice)
		fmt.Printf("  Notional: %.2f USDT | Margin: %.2f USDT | Qty: %.6f\n", plan.NotionalUSD, plan.MarginUSD, plan.Quantity)
		fmt.Printf("  StopLoss: %.4f (%.2f%%, max loss ~%.2f USDT)", plan.StopLoss, plan.StopDistancePct, plan.EstRiskUSD)
		if plan.TakeProfit > 0 {
			fmt.Printf(" | TakeProfit: %.4f (R:R %.2f:1)", plan.TakeProfit, plan.RiskRewardRatio)
		}
		fmt.Println("\nRe-run with --confirm after explicit user approval to submit live order.")
		return
	}

	res, err := executeOpen(tr, cfg, plan)
	if err != nil {
		fatal(err)
	}
	if *asJSON {
		printJSON(res)
		return
	}
	fmt.Printf("[LIVE] Opened %s %s | Qty: %.6f | Mark: %.4f | SL: %.4f (active)\n",
		plan.Symbol, strings.ToUpper(plan.Side), plan.Quantity, plan.MarkPrice, plan.StopLoss)
	if warn, ok := res["warning"].(string); ok && warn != "" {
		fmt.Printf("⚠️  %s\n", warn)
	}
}

func runClose(args []string) {
	fs := flag.NewFlagSet("close", flag.ExitOnError)
	var (
		riskPath = fs.String("risk", "", "Path to risk.json (default ./risk.json or BUNNY_RISK_FILE)")
		envFile  = fs.String("env", "", "Path to .env file (default ./.env or BUNNY_ENV_FILE)")
		symbol   = fs.String("symbol", "", "Symbol (e.g. BTCUSDT)")
		sideFlag = fs.String("side", "", "Optional side override: long or short")
		qty      = fs.Float64("qty", 0, "Quantity to close (0 = close entire position)")
		confirm  = fs.Bool("confirm", false, "Actually execute close order (default is DRY-RUN)")
		asJSON   = fs.Bool("json", false, "Output JSON")
		verbose  = fs.Bool("verbose", false, "Verbose logs to stderr")
	)
	posArgs := parseFlagsAnywhere(fs, args)
	initLogger(*verbose)
	if err := dotenv.Load(*envFile); err != nil {
		fatal(err)
	}
	resolvedRisk := resolveRiskPath(*riskPath)

	sym := strings.TrimSpace(*symbol)
	if sym == "" && len(posArgs) > 0 {
		sym = posArgs[0]
	}
	normSym := market.Normalize(sym)
	if normSym == "" {
		fatal(fmt.Errorf("symbol is required"))
	}

	cfg, err := loadRiskConfig(resolvedRisk)
	if err != nil {
		fatal(err)
	}
	tr, err := buildTrader(cfg.Exchange)
	if err != nil {
		fatal(err)
	}

	rawPos, err := tr.GetPositions()
	if err != nil {
		fatal(fmt.Errorf("failed to fetch positions: %w", err))
	}
	var target *ActivePos
	for _, p := range parseActivePositions(rawPos) {
		if p.Symbol == normSym && (*sideFlag == "" || strings.EqualFold(p.Side, *sideFlag)) {
			cp := p
			target = &cp
			break
		}
	}
	if target == nil {
		fatal(fmt.Errorf("no open position found for %s", normSym))
	}

	closeQty := *qty
	fullClose := closeQty <= 0 || closeQty >= target.Quantity
	if fullClose {
		closeQty = 0
	}

	if !*confirm {
		if *asJSON {
			printJSON(map[string]any{
				"dry_run":    true,
				"exchange":   cfg.Exchange,
				"symbol":     target.Symbol,
				"side":       target.Side,
				"held_qty":   target.Quantity,
				"close_qty":  closeQty,
				"full_close": fullClose,
				"mark_price": target.MarkPrice,
				"upnl_usdt":  target.UnrealizedPnL,
			})
			return
		}
		fmt.Printf("[DRY-RUN] Close %s %s (%s)\n", target.Symbol, strings.ToUpper(target.Side), cfg.Exchange)
		fmt.Printf("  HeldQty: %.6f | CloseQty: %s | Mark: %.4f | uPnL: %+.2f USDT\n",
			target.Quantity, func() string {
				if fullClose {
					return "ALL"
				}
				return fmt.Sprintf("%.6f", closeQty)
			}(), target.MarkPrice, target.UnrealizedPnL)
		fmt.Println("Re-run with --confirm after explicit user approval to execute.")
		return
	}

	var order map[string]interface{}
	if target.Side == "long" {
		order, err = tr.CloseLong(target.Symbol, closeQty)
	} else {
		order, err = tr.CloseShort(target.Symbol, closeQty)
	}
	if err != nil {
		fatal(fmt.Errorf("close %s %s failed: %w", target.Symbol, target.Side, err))
	}
	if fullClose {
		_ = tr.CancelAllOrders(target.Symbol)
	}

	if *asJSON {
		printJSON(map[string]any{"status": "closed", "symbol": target.Symbol, "side": target.Side, "full_close": fullClose, "order": order})
		return
	}
	fmt.Printf("[LIVE] Closed %s %s (full=%v)\n", target.Symbol, strings.ToUpper(target.Side), fullClose)
}

func runUpdateSL(args []string) {
	fs := flag.NewFlagSet("update-sl", flag.ExitOnError)
	var (
		riskPath   = fs.String("risk", "", "Path to risk.json (default ./risk.json or BUNNY_RISK_FILE)")
		envFile    = fs.String("env", "", "Path to .env file (default ./.env or BUNNY_ENV_FILE)")
		symbol     = fs.String("symbol", "", "Symbol (e.g. BTCUSDT)")
		sl         = fs.Float64("sl", 0, "New stop-loss price")
		tp         = fs.Float64("tp", 0, "New take-profit price")
		allowWiden = fs.Bool("allow-widen", false, "Allow loosening existing stop-loss")
		confirm    = fs.Bool("confirm", false, "Actually update protection orders (default is DRY-RUN)")
		asJSON     = fs.Bool("json", false, "Output JSON")
		verbose    = fs.Bool("verbose", false, "Verbose logs to stderr")
	)
	posArgs := parseFlagsAnywhere(fs, args)
	initLogger(*verbose)
	if err := dotenv.Load(*envFile); err != nil {
		fatal(err)
	}
	resolvedRisk := resolveRiskPath(*riskPath)

	sym := strings.TrimSpace(*symbol)
	if sym == "" && len(posArgs) > 0 {
		sym = posArgs[0]
	}

	cfg, err := loadRiskConfig(resolvedRisk)
	if err != nil {
		fatal(err)
	}
	tr, err := buildTrader(cfg.Exchange)
	if err != nil {
		fatal(err)
	}

	plan, err := prepareUpdateSL(tr, sym, *sl, *tp, *allowWiden)
	if err != nil {
		fatal(err)
	}

	if !*confirm {
		if *asJSON {
			printJSON(map[string]any{"dry_run": true, "exchange": cfg.Exchange, "plan": plan})
			return
		}
		fmt.Printf("[DRY-RUN] Update Protection %s %s (%s)\n", plan.Symbol, strings.ToUpper(plan.Side), cfg.Exchange)
		fmt.Printf("  Qty: %.6f | Mark: %.4f | Old SL/TP: %.4f / %.4f -> New SL/TP: %.4f / %.4f\n",
			plan.Quantity, plan.MarkPrice, plan.OldSL, plan.OldTP, plan.NewSL, plan.NewTP)
		fmt.Println("Re-run with --confirm after explicit user approval to execute.")
		return
	}

	res, err := executeUpdateSL(tr, plan)
	if err != nil {
		fatal(err)
	}
	if *asJSON {
		printJSON(res)
		return
	}
	fmt.Printf("[LIVE] Updated protection for %s %s (SL: %.4f, TP: %.4f)\n",
		plan.Symbol, strings.ToUpper(plan.Side), plan.NewSL, plan.NewTP)
}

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

func printJSON(v any) {
	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")
	if err := enc.Encode(v); err != nil {
		fatal(err)
	}
}

func fatal(err error) {
	fmt.Fprintf(os.Stderr, "Error: %v\n", err)
	os.Exit(1)
}
