# NOFX Self-Hosted Edition

**English** | [简体中文](./README.zh-CN.md) | [日本語](./README.ja.md) | [한국어](./README.ko.md)

Self-hosted AI quantitative trading system: runs 100% locally · zero cloud lock-in · bring your own LLM API · code-enforced hard risk controls.

> Originated from [nofx](https://github.com/NoFxAiOS/nofx) (AGPL-3.0), heavily streamlined, refactored, and independently maintained.
>
> ⚠️ **Disclaimer**: This project is fully open-source, with all order execution and risk-control logic transparent in the codebase. Live trading carries real risk—review the code carefully before deploying real funds. The developers assume no responsibility for actual profits or losses. Also note: Short Pool picks are mostly thin-book meme coins with a very high risk of manipulation—use with caution.

---

### ☕ Buy me a coffee

If this project helps your live trading, tips toward ongoing maintenance are much appreciated:

* **BNB Smart Chain (BSC / BEP-20) Wallet Address**:
  `0x59B7c28c236E6017df28e7F376B84579872A4E33`

<p align="left">
  <img src="./11.jpg" width="220" alt="Donation QR Code" />
</p>

---

## Quick Deployment

### Option A: Windows Portable Executable (`nofxold.exe`) (Recommended for Windows Desktop — Zero Setup)

- **Download**: Grab the latest `nofxold.exe` from [GitHub Releases](https://github.com/Xuano47/nofxold/releases/latest) (optional checksum check via `nofxold.exe.sha256`).
- **Launch**: Put `nofxold.exe` in a clean English folder (like `D:\bunny\`—avoid drive roots or paths with spaces/non-ASCII characters) and **double-click**.
- **First Run**: Automatically creates its local config (`.env`) and database (`data/data.db`) in the same folder, then opens `http://127.0.0.1:3000` in your browser.
- **Stop**: Click **Stop** on running traders in the WebUI first, then **right-click the `nofxold` tray icon → Exit**.
- **Upgrade**: Exit from the system tray and overwrite `nofxold.exe` with the new version (`.env` and your database stay untouched).
- **Notes**: If Windows SmartScreen warns on an unsigned binary, click **More info → Run anyway**. Your PC still needs a network or proxy that can reach your exchange.

---

### Option B: One-Click Script (Docker — Recommended for Linux / macOS / 24/7 VPS)

#### 🐧 Linux / macOS
```bash
curl -fsSL https://raw.githubusercontent.com/Xuano47/nofxold/merged/install.sh | bash
```
- Installed to `~/nofxold` by default; manage anytime with `nofxold [logs|restart|stop|update|status]` (or `./nofxold.sh`).
- **Network & Firewall**: Pick an overseas VPS region that can reach exchange APIs (Singapore/Tokyo are stable, Hong Kong is cost-effective). Open port `3000` in your cloud firewall and **whitelist only your own IP** instead of `0.0.0.0/0`.

#### 🪟 Windows (PowerShell — Docker Edition)
> If you don't want Docker on Windows, just use **Option A (`nofxold.exe`)** above.

Press **Win + R**, type **powershell**, hit Enter, and run:
```powershell
irm https://raw.githubusercontent.com/Xuano47/nofxold/merged/install.ps1 | iex
```
> Use **PowerShell**, not legacy CMD. Requires [Docker Desktop](https://www.docker.com/products/docker-desktop/) running (`Running` green status). Installs to `%USERPROFILE%\nofxold` and manages via `.\nofxold.bat [logs|restart|stop|update|status]`.

---

<details>
<summary>Other Deployment Methods (Manual Clone / Local Source Build — Click to Expand)</summary>

```bash
# Manual clone deployment
git clone https://github.com/Xuano47/nofxold.git && cd nofxold && ./start.sh

# Local Docker Compose build
docker compose up -d --build

# Local cross-build for Windows single-file binary (outputs dist/nofxold.exe)
./scripts/build-windows.sh
```

</details>

---

## Exchange Support Matrix

| Exchange | Status | Notes | Rating |
|---|---|---|---|
| **Binance** | **Full Support** | Direct market feeds + accurate incremental sync | ⭐⭐⭐⭐⭐ (Recommended) |
| **OKX** | **Full Support** | Direct market feeds + accurate incremental sync | ⭐⭐⭐⭐⭐ |
| **Gate** | **Full Support** | Direct market feeds + accurate incremental sync | ⭐⭐⭐⭐ |
| Bitget | Supported | V2 SL/TP & plan-order support | ⭐⭐⭐⭐ |
| Hyperliquid | Supported | Native Agent Wallet signing | ⭐⭐⭐⭐ |

> **Note**: Trading execution supports 5 maintained exchanges: **Binance, OKX, Gate, Bitget, and Hyperliquid**. **Gate perpetuals do not support native `3m` candles** (auto-falls back), so use `5m` / `15m` / `1h` / `4h` on Gate.

### Exchange Position Mode Requirements (Read Before Starting)

Make sure you have **no open positions** and match your exchange's position mode before starting a trader:

- **Binance**: Uses **Hedge Mode** (automatically enabled on startup).
- **OKX**: Supports both modes automatically (prefers Hedge Mode by default, works in One-Way Mode too).
- **Gate**: Uses **One-Way Mode**.
- **Bitget**: Uses **One-Way Mode** (if auto-switch fails, close any open positions and switch manually in Bitget Futures settings).
- **Hyperliquid**: Native **One-Way Mode** only.

---

## Core Features

### 1. AI Decision Engine & Clean Bookkeeping

1. **Position Memory (`thesis` + per-cycle note) ⭐ Core Highlight**:
   - Every new position requires a short entry thesis (≤ 35 chars) that stays pinned for the life of the trade, while the AI updates a rolling status note each cycle so it never loses the plot mid-trade.
2. **Zero Historical PnL Tilt**:
   - Past win rates and recent closed-trade PnL are deliberately kept out of prompts—decisions focus strictly on current market structure, equity, and open positions.
3. **Bring Your Own LLM (8 Slots, Failover & Compact Mode)**:
   - Plug in DeepSeek, OpenAI, Claude, Qwen, local Ollama / vLLM, or any OpenAI-compatible relay, with an optional fallback model if the primary times out.
   - **Compact Mode (Default)** computes indicators over full 30–100 bars locally while sending only price range, position-in-range, net change, and the last 5 candles—cutting ~75% of tokens. Prompt edits take effect on the very next cycle without restarting.
4. **Clean Sync Across Restarts**:
   - Each trader's records are isolated and resume from the last recorded fill, so restarts never double-count fills or drag in pre-bot account history. Deleting a trader cleans up all its records together.

---

### 2. Keyless Market Intelligence & Short Radar

1. **3-Mode Coin Picker & Hourly Short Pool**:
   - Choose between your fixed symbol list, an hourly AI Short Pool radar, or both combined. Every hour on the hour (`HH:01 UTC`), a 180-day `4h → 48h` Meta-LGBM model scans closed 4h bars for overstretched short setups (12h rolling window + `FundGuard` filtering out extreme 1h negative funding rates); coins that already dropped > 6% after triggering are pushed down to avoid chasing late shorts, and open positions keep their slots first.
2. **Order Flow, Spot vs Perp & Live Liquidations**:
   - Combines 15m/1h/4h/24h net taker delta (strictly separating closed bars from live forming bars), Binance spot-vs-perp divergence, and real-time forced liquidations across Binance, OKX, and Bybit (1h / 4h / 24h).
3. **Derivatives, Volume Profile & Macro**:
   - Side-by-side Binance / Bybit / OKX funding rates plus Binance quarterly futures basis, 30-day volume profile (POC / Value Area) + realized volatility on daily context, Deribit BTC/ETH options (Max Pain, OI walls, skew & dealer Gamma), and macro signals (`QQQ`, `DXY`, `VIX`, `US10Y`, `BTC.D`, `ETH/BTC`)—all 100% keyless and toggleable.

---

### 3. Code-Enforced Hard Risk Controls (Never Relies on LLM "Discipline")

1. **Trade Throttle**: Blocks duplicate hedging entries on the same symbol, enforces a configurable post-close cooldown (default 15m, set `0` to disable; reversals allowed), and locks voluntary closes for 15m after entry (unless price hits `≤ -3%` loss or `≥ +8%` gain).
2. **Mandatory Stop-Loss & Naked Fallback**: Every entry must carry a valid stop-loss; if placing the exchange SL fails, the engine immediately market-closes the position instead of leaving it unprotected.
3. **Risk-Reducing Trailing Stop-Loss**: Trailing adjustments only tighten risk (raising SL on longs, lowering on shorts) and automatically restore the previous SL if the replacement fails.
4. **Price-Based Drawdown Take-Profit**: Once price moves `≥ +5%` in favor and pulls back `≥ 40%` from peak, code closes automatically to lock profits—measured on underlying price so leverage doesn't trigger false exits.
5. **Leverage & Position-Cap Interlock**: Syncs 1–125x leverage on the exchange before entry and hard-caps single-symbol notional value against total equity.

---

## Changelog

### v1.8.0 (2026-12-19)
- **AI Position Scaling (`add_*` / `reduce_*`) with Fail-Closed SL/TP Re-Anchoring**: AI can now scale into winning trades (`add_long` / `add_short`) and take partial profits (`reduce_long` / `reduce_short` at 5%–95%, optionally trailing stops to breakeven in the same decision). Merged adds still respect single-coin and margin caps, reduces enforce dust guards, and if re-anchoring the stop-loss to the new total size fails, the remaining position is closed fail-closed instead of being left unprotected.

### v1.7.0 (2026-12-18)
- **Dedicated Strategy Test View (Dry-Run Modal)**: Removed the cramped right-hand preview sidebar so strategy configuration uses the full width, and added a top-bar **Dry-Run** test view that lets you inspect the exact live-market prompt or run a simulated AI decision + risk check (never places real orders).

<details>
<summary>Earlier Releases (v1.0 – v1.6.0)</summary>

### v1.6.0 (2026-12-18)
- **Major Short Pool Upgrade (`180d 4h → 48h` + `FundGuard`)**: Upgraded the built-in Meta-LGBM short radar from 90-day 1h (18 features) to 180-day 4h→48h (27 causal features, factoring fees and hourly funding into net return), stretched the rolling window from 6h to **12h**, and added **`FundGuard`** to skip coins with extreme 1h negative funding rates (`≤ -0.20%`) so shorts don't get bled out before dumping.
- **Execution & Codebase Cleanup**: Removed dead upstream code, tightened position quantity tolerance to `1e-8` for small BTC trades, and fixed incremental order sync + leverage/margin-mode/SL-cleanup edge cases across Binance, OKX, Gate, Bitget, and Hyperliquid.

### v1.5.0 (2026-12-18)
- **Focused on 5 Exchanges (Binance / OKX / Gate / Bitget / Hyperliquid)**: Removed 5 unmaintained exchange adapters (`Bybit`, `KuCoin`, `Aster`, `Lighter`, `Indodax`) along with dead legacy hooks (`ai500`, `oi_top`, `vergex`) and unused Go dependencies.
- **Locked Indicator Periods in Strategy Studio**: Indicator parameters are now fixed in the UI (`EMA 20/50`, `MACD 12/26/9`, `RSI 7/14`, `ATR 14`, `BOLL 20/2.0`, `Order Flow 1h/15m`) to stay in sync with backend calculations and prompt formatting.

### v1.4.1 (2026-12-18)
- **OKX, Gate & Hyperliquid SL/TP Fixes**: Fixed trigger rule checks, price tick rounding, inner order-rejection validation on OKX (preventing silent SL/TP drops), and selective cancellation so updating SL no longer clears TP orders by mistake. Also tightened Gate One-Way Mode notes above.

### v1.4.0 (2026-12-17)
- **Hourly Short Pool & 3-Mode Coin Picker**: Added Fixed / Short Pool / Mixed symbol modes, AI slot caps (`1–20`), and live radar scores with automatic deprioritization if a coin already dropped > 6%.
- **Richer Keyless Market Data**: Added 4h/24h taker delta + Spot-vs-Perp divergence, live Binance/OKX/Bybit liquidation tracking, cross-exchange funding + quarterly futures basis, 30d volume profile & volatility, plus `VIX`, `US10Y`, `BTC.D`, and `ETH/BTC` in macro context.
- **Bitget SL/TP & Plan Order Fix**: Switched to Bitget V2 SL/TP and plan-order endpoints with proper price tick rounding (Bitget requires One-Way Mode).

### v1.3.0 (2026-12-14)
- **QQQ / DXY & Deribit Options (Both Keyless)**: Injected live Nasdaq-100 / US Dollar moves (hidden outside market hours) and BTC/ETH options walls, Max Pain, skew & dealer Gamma (both toggleable).
- **Real Range Breakouts & Smarter Lookbacks**: Range % now tracks closed bars so breakouts above 100% or below 0% show cleanly, with tailored default candle counts per timeframe.

### v1.2.0 (2026-12-11)
- **Windowless System Tray App (`nofxold.exe`)**: Double-clicking sits quietly in the Windows tray with right-click WebUI/folder/log shortcuts, single-instance protection, and a warning before quitting with active traders.
- **Multi-Language Polish**: Fixed Japanese/Korean strategies so AI notes follow your strategy language, with `EMA` and `ATR` enabled by default.

### v1.1.0 (2026-12-11)
- **Windows Portable Single-File (`nofxold.exe`) & 4-Language UI**: Zero-dependency Windows desktop executable alongside full English, Chinese, Japanese, and Korean localization.

### v1.04 (2026-11-27)
- **Direct Equity Curve**: Removed unstable third-party K-line chart widgets so trader details show the equity curve directly.

### v1.03 (2026-11-24)
- **Daily Context & Cleaner Benchmark**: Attached a 1D range/EMA summary to every coin, aligned OKX daily candles to UTC 00:00, and switched the BTC benchmark to 4h indicators.

### v1.02 (2026-11-20)
- **Per-Exchange Direct Feeds & Reliability Fixes**: Direct Binance/OKX/Gate data caches, clean OKX/Gate fill resume, explicit `forming` candle flags, XML prompt separation with close-side sanity check, and non-blocking trader stop/restart.

### v1.01
- **Configurable Re-Entry Cooldown & Auto Image Prune**: Added adjustable cooldown minutes (default 15m, `0` to disable) and automatic Docker cleanup on updates.

### v1.0
- **Initial Self-Hosted Release**: 100% local execution, 8 custom LLM slots, hard risk controls, and token-saving compact candles.

</details>

---

## Data Flow Overview

```
Data Sources
  ├── Binance / OKX / Gate Public APIs → K-lines, OI, Spot vs Perp, Cross-Funding & Quarterly Basis
  ├── Binance 1h/15m Taker Volume → Multi-TF Order Flow & Hourly ML Short Pool Radar
  ├── Binance / OKX / Bybit WebSockets → Live Liquidations (1h / 4h / 24h)
  ├── Public Market & Macro Feeds → QQQ / DXY / VIX / US10Y & BTC.D / ETH/BTC
  ├── Deribit Public API → BTC/ETH Options Max Pain, OI Walls, Skew & Est. GEX
  └── CoinAnk → Fallback for uncovered symbols or timeframes
              │
              ▼
        Local Indicator Engine & Dual Renderer (compact mode marks forming bars)
              │
              ▼
        Structured Prompt → Custom LLM (with primary/fallback failover)
              │
              ▼
   Hard Throttle & SL/Leverage Guard → Exchange Execution → Clean Incremental Fill Sync
```

---

## Secondary Development & License

- Customize risk rules, prompt schemas, or indicators: [NOFX Development & Contributing Guide (docs/CONTRIBUTING.md)](./docs/CONTRIBUTING.md)
- Licensed under [AGPL-3.0](./LICENSE), inherited from nofx.
