# NOFX Self-Hosted Edition

**English** | [简体中文](./README.zh-CN.md) | [日本語](./README.ja.md) | [한국어](./README.ko.md)

Self-hosted AI quantitative trading system: runs 100% locally · zero cloud lock-in · bring your own LLM API · code-enforced hard risk controls.

> Originated from [nofx](https://github.com/NoFxAiOS/nofx) (AGPL-3.0), heavily streamlined, refactored, and independently maintained.
>
> ⚠️ **Disclaimer**: This project is fully open-source, with all order execution and risk-control logic transparent in the codebase. Live trading carries significant risk—review the source code carefully before deploying real funds. The developers assume no responsibility for any actual profits or losses.

---

### ☕ Buy me a coffee

If this codebase helps your live trading, tips to support ongoing maintenance are greatly appreciated:

* **BNB Smart Chain (BSC / BEP-20) Wallet Address**:
  `0x59B7c28c236E6017df28e7F376B84579872A4E33`

<p align="left">
  <img src="./11.jpg" width="220" alt="Donation QR Code" />
</p>

---

## Quick Deployment

### Option A: Windows Portable Executable (`nofxold.exe`) (Recommended for Windows Desktop — Zero Dependencies)

- **Download**: Get the latest `nofxold.exe` from [GitHub Releases](https://github.com/Xuano47/nofxold/releases/latest) (optional integrity check via `nofxold.exe.sha256`).
- **Run**: Place `nofxold.exe` in a dedicated English-named folder (e.g., `D:\nofxold\`; avoid drive root directories or paths with non-ASCII characters/spaces) and **double-click to launch**.
- **Auto-Initialization**: First launch automatically generates `.env` (random JWT / AES / RSA keys) and `data/data.db` in the same folder, then opens `http://127.0.0.1:3000` in your browser.
- **Stop**: Stop any running traders in the WebUI first, then **right-click the `nofxold` icon in the Windows system tray → Exit**.
- **Upgrade**: Exit `nofxold` from the system tray icon, then overwrite `nofxold.exe` with the new version (your `.env` and `data/data.db` are preserved).
- **Notes**: If Windows Defender SmartScreen flags an unsigned binary, click **More info → Run anyway**. Exchange APIs still require a network or local proxy that can reach the exchange.

---

### Option B: One-Click Script (Docker — Recommended for Linux / macOS / 24/7 VPS)

#### 🐧 Linux / macOS
```bash
curl -fsSL https://raw.githubusercontent.com/Xuano47/nofxold/merged/install.sh | bash
```
- **Install Path**: Installed to `~/nofxold` by default.
- **Management**: Use the global command `nofxold [logs|restart|stop|update|status]` (or run `./nofxold.sh` inside the install directory).
- **Network & Security**: Most exchange APIs are unreachable from Mainland China; deploy on an overseas VPS (Singapore / Tokyo nodes are most stable, Hong Kong offers good pricing). Remember to open port `3000` in your cloud security group (Tencent Cloud / Alibaba Cloud / AWS, etc.). **Strongly recommended to whitelist only your own IP** instead of exposing it to `0.0.0.0/0`.

#### 🪟 Windows (PowerShell — Docker Edition)
> If you prefer zero-Docker usage on Windows, use **Option A (`nofxold.exe`)** above instead.

Press **Win + R**, type **powershell**, press Enter, and run:
```powershell
irm https://raw.githubusercontent.com/Xuano47/nofxold/merged/install.ps1 | iex
```
> Use the built-in **PowerShell**, not legacy CMD.
- **Prerequisites**: Required only for this Docker/script method — install and start [Docker Desktop](https://www.docker.com/products/docker-desktop/) beforehand (ensure the status shows green `Running` in the bottom-left corner).
- **Usage**: Automatically installs to `%USERPROFILE%\nofxold` and opens the WebUI in your browser. Manage later from the install folder with `.\nofxold.bat [logs|restart|stop|update|status]`.

---

<details>
<summary>Other Deployment Methods (Manual Clone / Local Source Build — Click to Expand)</summary>

### Option C: Manual Clone Deployment

```bash
git clone https://github.com/Xuano47/nofxold.git
cd nofxold
./start.sh
```
> `./start.sh` automatically populates `.env` secrets, pulls the latest images, and starts the containers.

### Option D: Local Source Build (Developer Testing)

```bash
# Docker Compose local build
docker compose up -d --build

# Build standalone Windows portable executable locally (outputs dist/nofxold.exe)
./scripts/build-windows.sh
```

</details>

---

## Core Features

### 1. AI Decision Engine

1. **Bring Your Own LLM API (8 Custom Slots)**:
   - Standard OpenAI-compatible `/chat/completions` interface supporting DeepSeek, OpenAI, Claude, Qwen, local Ollama / vLLM, or custom relays.
2. **Position Memory (`thesis` + `status_note`) ⭐ Core Highlight**:
   - Every entry requires a concise entry thesis (`thesis`, ≤ 35 chars) pinned for the life of the position and injected into every scan cycle;
   - During holds or SL updates, the model updates `status_note` to maintain logical continuity across cycles.
3. **Bias-Free Prompting (Historical PnL Isolation)**:
   - Deliberately omits historical win rate and recent closed-trade PnL stats from prompts so decisions reflect current market structure, account equity, and live positions without tilt from prior losses.
4. **Primary / Fallback Model Failover**:
   - Each trader can specify a backup model that automatically takes over if the primary model times out or errors out.
5. **Hot Strategy Reload**:
   - Save prompt edits or risk parameters in the WebUI and they take effect on the very next cycle without restarting containers.
6. **Dual K-Line Rendering Modes (Compact Mode Saves ~75% Tokens)**:
   - **Compact Mode (Default)**: Still fetches 30–100 bars locally to compute exact EMA/RSI/MACD/ATR values, while rendering only `Range` high/low, `Position in Range`, interval return, and the last 5 bars—sharply cutting noise and API costs.
   - **Full Mode**: Switch anytime in Strategy Studio when you want the model to inspect the full 30–100 bar table.

---

### 2. Order Flow Analysis

Derived directly from Binance K-line taker-buy volume (also used as a deep-liquidity reference when trading non-Binance venues), requiring no expensive third-party tick feeds:

* **`1h_closed_delta`**: Net taker buy minus taker sell volume and ratio on the last closed 1h candle.
* **`15m_closed_delta_3bar`**: Net delta sequence across the last 3 closed 15m candles to gauge sustained accumulation vs. exhaustion.
* **`1h_forming_delta` / `15m_forming_delta`**: Live delta for the currently open candle (with `elapsed` progress %), strictly separated from closed-candle metrics.

---

### 3. Data Sync & Isolation

1. **Watermark Incremental Sync**:
   - Resumes cleanly from the latest trade timestamp stored in `trader_fills`, preventing missed fills across restarts and avoiding backfilling pre-creation account history; trade pairing and realized PnL are settled uniformly by `PositionBuilder`.
2. **Per-Trader Data Isolation**:
   - Each trader carries a unique ID; deleting a trader purges its orders, fills, snapshots, and grid records together, with automatic orphan cleanup at startup.

---

### 4. Code-Enforced Hard Risk Controls (Never Relies on LLM "Discipline")

1. **Trade Throttle**:
   - **Anti-hedging**: Rejects opening a new position when a position already exists on the same symbol.
   - **Cooldown**: Defaults to a 15-minute same-direction cooldown after closing (configurable duration, or `0` to disable) to prevent churn; reverse entries are unrestricted.
   - **Anti-whipsaw lock**: Prohibits voluntary closes within 15 minutes of entry (except when unrealized price move hits loss `≤ -3%` or gain `≥ +8%`).
2. **Mandatory Stop-Loss on Entry**:
   - Rejects any open order missing a valid stop-loss price.
   - **Naked-position fallback**: If placing the exchange stop-loss order fails, the engine immediately market-closes the newly opened position and cancels residual orders—never leaving an unprotected position.
3. **Dynamic Trailing Stop-Loss**:
   - Supports `update_stop_loss`: only allows raising stop-loss on longs or lowering stop-loss on shorts (strictly risk-reducing).
   - Modifications cancel the old SL order before placing the new one, automatically restoring the previous SL if placement fails.
4. **Price-Based Drawdown Take-Profit**:
   - Once price gain reaches `≥ +5%` from entry and pulls back `≥ 40%` from peak profit, code automatically closes to lock gains—computed on underlying price change so high leverage doesn't trigger false exits.
5. **Leverage & Position-Cap Interlock**:
   - Supports 1–125x leverage with automatic exchange leverage sync prior to entry.
   - Maximum per-symbol notional value is dynamically converted to USDT from total account equity, passed to the model, and hard-validated in code before order submission.

---

## Changelog

### v1.4.0 (2026-12-17)
- **Hourly Short Pool & 3-Mode Coin Picker**: You can now choose between trading your fixed coin list, an hourly AI Short Pool radar, or a mix of both. Every hour on the hour, the backend scans the market with a built-in ML model to spot overstretched short setups (keeping hits from the last 6 hours), with live scores and rankings visible right in the UI. Coins that already dropped more than 6% after triggering are automatically pushed down so the AI doesn't chase late shorts, and open positions always keep their slots.
- **Richer Market Context (All Keyless)**:
  - Order flow now adds 4h and 24h cumulative taker delta alongside Binance Spot vs Perp comparisons, so the AI can see if futures are pumping while spot is selling.
  - Real-time forced liquidations across Binance, OKX, and Bybit are tracked in the background and summarized over 1h / 4h / 24h windows.
  - Funding rates now compare Binance, Bybit, and OKX side by side, along with Binance quarterly futures premium and annualized basis.
  - Every coin's daily summary now includes a 30-day volume profile (POC / Value Area) and realized volatility, with cleaner Deribit volatility labeling.
  - Macro context expands beyond `QQQ` and `DXY` to include `VIX`, `US10Y` yields, and crypto rotation (`BTC.D` dominance and `ETH/BTC`).
- **Bitget SL/TP & Plan Order Fixes**: Switched Bitget protective orders to the V2 SL/TP and plan-order endpoints with proper price tick rounding. Remember to keep Bitget accounts in One-Way Mode before starting (see notes above).

### v1.3.0 (2026-12-14)
- **QQQ & DXY Macro Context**: Automatically pulls live Nasdaq-100 (`QQQ`) and US Dollar (`DXY`) moves into the market overview with no API keys required—hides itself outside market hours and can be toggled off in Strategy Studio.
- **Deribit BTC / ETH Options Data**: Also keyless—shows Max Pain, Call/Put OI walls, implied volatility skew, and estimated dealer Gamma for BTC and ETH right in the prompt (optional toggle).
- **Real Range Breakouts & Smarter Lookbacks**: Price range percentiles are now measured strictly against closed candles so live breakouts show up clearly above 100% or below 0%, and each timeframe comes with a sensible default candle count out of the box.

### v1.2.0 (2026-12-11)
- **Windowless System Tray App (`nofxold.exe`)**: Double-clicking on Windows no longer pops up a black terminal window—it sits quietly in the system tray with right-click shortcuts to open the WebUI, data folder, or today's logs, prevents accidental double launches, and warns you if traders are still running before exiting.
- **Multi-Language Polish & Default Templates**: Fixed Japanese and Korean strategies so AI explanations follow your strategy language, turned on `EMA` and `ATR` by default, and aligned all 4-language starter templates.

### v1.1.0 (2026-12-11)
- **Windows Portable Single-File App (`nofxold.exe`)**: Drop one executable into any clean English folder and double-click to run—no Docker, Go, or Node.js required. Config and database stay right next to the binary, while existing Docker deployments work unchanged.
- **4-Language WebUI & Docs**: Full support for English (default), Simplified Chinese, Japanese, and Korean with a one-click top switcher.

### v1.04 (2026-11-27)
- **Removed frontend K-line chart in favor of direct equity curve**: Dropped `AdvancedChart` / `ChartTabs` and the `lightweight-charts` dependency; the trader detail page renders `EquityChart` directly, eliminating dead code and third-party chart error sources.

### v1.03 (2026-11-24)
- **Persistent 1D Context per symbol**: Regardless of the primary timeframe, every symbol now includes a 1D closed-candle summary row showing its 30-day range percentile and EMA20/EMA50 slope so short-timeframe models don't lose macro context.
- **OKX daily candles aligned to UTC**: Switched OKX `1d` K-line queries to `1Dutc`, matching Binance / Gate daily closes at UTC 00:00.
- **BTC benchmark switched to 4h indicators**: The top-level BTC market benchmark prioritizes 4h MACD/RSI (falling back to the primary timeframe if 4h is not fetched) to reduce short-timeframe noise.

### v1.02 (2026-11-20)
- **Direct per-exchange market feeds for Binance / OKX / Gate**: Each trader fetches K-lines, funding rates, and open interest (OI) directly from its configured exchange, with caches strictly isolated per exchange (verify contract availability on your chosen exchange before adding symbols).
- **Watermark incremental resume for OKX / Gate order sync**: Newly created traders no longer sweep the past 24 hours of legacy fills, and restarts resume cleanly from the last synced trade timestamp.
- **Explicit `forming` flag for open candles & order flow**: Both the K-line matrix and Order Flow mark the currently developing bar as `forming`, while EMAs are computed strictly on closed bars so models don't misread incomplete candles.
- **Prompt structure & fail-safe fixes**: Separated rules and output schema with XML tags, trimmed field descriptions to save tokens, moved account & position state to the top, and added automatic side-correction when AI reverses a close action.
- **Non-blocking start/stop & restart isolation**: Stopping a trader no longer hangs waiting for in-flight AI API calls, and stale order-sync goroutines cannot interfere with newly restarted trader instances.

### v1.01
- **Configurable & toggleable same-direction re-entry cooldown**: Added a cooldown setting in the risk panel (defaults to 15 minutes to prevent FOMO chasing; set `0` to disable), while reverse-direction entries remain unrestricted.
- **Auto-prune old images on update**: `update` automatically cleans up stale Docker images (`image prune`) so small VPS disks don't fill up.

### v1.0
- **Self-hosted refactored release**: 100% local execution, zero cloud lock-in, 8 custom LLM API slots, code-enforced hard risk controls, and a compact K-line mode saving ~75% tokens.

---

## Data Flow Overview

```
Data Sources
  ├── Binance / OKX / Gate Public APIs → Native K-lines, funding rates, open interest (OI), Spot vs Perp, Cross-Exchange Funding & Quarterly Basis
  ├── Binance 1h/15m Volume → Multi-TF Order Flow CVD & hourly Meta-LGBM Short Pool radar
  ├── Binance / OKX / Bybit WebSockets → Realized Liquidation Flow (`Liq Flow`, 1h/4h/24h)
  ├── Yahoo Finance / Public APIs → Macro Risk (`QQQ`, `DXY`, `VIX`, `US10Y`) & Crypto Rotation (`BTC.D`, `ETH/BTC`)
  ├── Deribit Public API → BTC/ETH Options OI Walls, Max Pain, DVOL/DeribitHV, Skew & Est. GEX
  └── CoinAnk → Fallback for uncovered symbols or timeframes
              │
              ▼
        Local Indicator Engine
        EMA20/EMA50 (closed-aligned) · MACD · RSI7/14 · ATR14 · BOLL(20,2)
              │
              ▼
        Compact / Full Dual Renderer (explicit `forming` candle tags)
              │
              ▼
        XML-Structured Prompt → Custom LLM (with primary/fallback failover)
              │
              ▼
   Code Throttle & Side Sanity Guard → SL Validation & Naked Fallback → Exchange Execution
              │
              ▼
   OrderSync Watermark Resume (with generation guard) → PositionBuilder Settlement
```

---

## Exchange Support Matrix

| Exchange | Status | Sync & Market Data Semantics | Rating |
|---|---|---|---|
| **Binance** | **Full Support** | Native feeds + watermark incremental sync + `PositionBuilder` | ⭐⭐⭐⭐⭐ (Recommended) |
| **OKX** | **Full Support** | Native feeds + watermark incremental sync + `PositionBuilder` | ⭐⭐⭐⭐⭐ |
| **Gate** | **Full Support** | Native feeds + watermark incremental sync + `PositionBuilder` | ⭐⭐⭐⭐ |
| Bybit | Supported | 24h sliding-window rescan with deduplication | ⭐⭐⭐⭐ |
| Bitget | Supported | 24h sliding-window rescan with deduplication | ⭐⭐⭐⭐ |
| KuCoin | Supported | 24h sliding-window rescan with deduplication | ⭐⭐⭐ |
| Hyperliquid | Supported | Native Agent Wallet signing | ⭐⭐⭐⭐ |
| Aster | Supported | Direct wallet-signature integration | ⭐⭐⭐ |
| Lighter | Supported | Mainnet direct wallet integration only | ⭐⭐⭐ |

> **Note**: Live testing primarily targets Binance Futures; **Gate perpetuals do not natively support `3m` K-lines** (automatically falls back to the backup source), so `5m` / `15m` / `1h` / `4h` timeframes are recommended on Gate.

### Exchange Position Mode Requirements (Read Before Starting)

Each exchange implements futures position modes differently. Confirm your account has **no open positions** and matches the mode below before starting a trader:

- **Bitget**: **One-Way Mode (`one_way_mode`) is required**. On startup the engine automatically tries to switch to `one_way_mode`, and entry/close orders use one-way parameters; if open positions block the auto-switch, close all positions first and switch manually in Bitget Futures settings.
- **Binance**: Uses **Hedge Mode** (`DualSide=true`, switched automatically on startup).
- **OKX**: Auto-detects position mode (`long_short_mode` hedge by default, also compatible with `net_mode` one-way).
- **Hyperliquid**: Natively supports One-Way Mode only.

---

## Secondary Development

To customize underlying risk rules, prompt schemas, or indicator definitions, see:
👉 [NOFX Development & Contributing Guide (docs/CONTRIBUTING.md)](./docs/CONTRIBUTING.md)

---

## License

This project is licensed under [AGPL-3.0](./LICENSE), inherited from nofx.
