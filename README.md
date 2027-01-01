# NOFX Self-Hosted Edition

**English** | [简体中文](./README.zh-CN.md) | [日本語](./README.ja.md) | [한국어](./README.ko.md)

**This is an AI market-watching system, and it can also be an AI trading system: it checks the market and your trading symbols every N minutes; if you'd like, it can also review your positions and give suggestions, or even place orders for you, reporting back through Telegram or the UI dashboard. A word of caution though: this project is not suited to high-frequency trading, nor to Meme coins heavily manipulated by market makers. Swing trading is recommended, with an AI polling interval of 15-60 minutes. Good luck.**

![Go](https://img.shields.io/badge/backend-Go-00ADD8?logo=go&logoColor=white)
![React](https://img.shields.io/badge/frontend-React-61DAFB?logo=react&logoColor=white)
![Docker](https://img.shields.io/badge/deploy-Docker-2496ED?logo=docker&logoColor=white)
![AGPL-3.0](https://img.shields.io/badge/license-AGPL--3.0-blue)
![Exchanges](https://img.shields.io/badge/exchanges-5-FFA500)

<p align="center">
  <img src="./docs/screenshot-telegram.png" width="560" alt="Telegram market-watching alerts" />
</p>

<p align="center">
  <img src="./docs/screenshot-dryrun.png" width="860" alt="Strategy Dry-Run: live market context injected into the AI prompt via free public feeds" />
</p>

> **Feeding the AI with free public market data, no paid subscriptions required.**
> The screenshot shows the exact live prompt in the Dry-Run view (BTC benchmark & EMA, `DXY / VIX / US10Y` macro risk, `BTC.D` & `ETH/BTC` rotation), all sourced from exchange public APIs and free macro feeds — no real orders placed.

## Highlights

| 🧠 Optional Indicators · Compact K-lines | 📊 Order Flow & Market Barometer |
|:---|:---|
| Pick Full or Compact klines per strategy. Compact mode keeps only the details that matter (last closed bars, EMA at 8 points, Range & position), compacted and re-ordered locally before the AI reads it — far fewer tokens per cycle, and you can switch back to Full anytime. | Multi-TF order flow straight from Binance (1h/15m taker buy/sell delta — the highest-volume exchange), paired with BTC benchmark, US large-cap ETF (QQQ) plus DXY / VIX / US10Y macro barometers so the AI sees the whole tape at a glance. |
| **🛡️ Code-Enforced Re-entry Cooldown** | **📈 Code-Enforced ATR Breakeven & Trailing** |
| No instant flip after a close: code locks new entries on that symbol for the cooldown window (default 15 min, your setting, 0 disables; optional minimum hold duration). Whether to re-enter still stays your call. | When price hits the trigger, the backend pushes the hard stop to breakeven (R-multiple or ATR-multiple trigger); afterwards the ATR chandelier trailing stop takes over and only ratchets in your favor — never waiting on the AI to remember. |
| **🤖 AI Position Scaling · Stop / TP Moves** | **🧠 Position Memory · Context Across Cycles** |
| More than just open/close: the AI can scale into winners (`add_long` / `add_short`), take partial profit (`reduce_long` / `reduce_short`, 10%–90%), and move stop-loss / take-profit in the same decision (`update_stop_loss` can update TP too). Adds still honor single-coin and margin caps — a level of mid-trade position management most AI traders can't do. | Every position pins its entry thesis and rolling status note, so the AI manages adds, reduces and stop moves with full context across cycles instead of forgetting after entry. |

## Screenshots

<table>
<tr>
<td width="50%"><img src="./docs/screenshot-settings.png" width="100%" alt="Compact K-lines, indicator toggles and Binance order flow" /></td>
<td width="50%"><img src="./docs/screenshot-sentiment.png" width="100%" alt="BTC benchmark, BTC/ETH options structure, open interest and funding rate" /></td>
</tr>
<tr>
<td colspan="2"><img src="./docs/screenshot-risk.png" width="100%" alt="Code-enforced re-entry cooldown, minimum hold, auto breakeven and ATR trailing stop" /></td>
</tr>
</table>

*Everything above is toggleable in Strategy Studio — the AI sees exactly what you enable.*

> Originated from [nofx](https://github.com/NoFxAiOS/nofx) (AGPL-3.0), heavily streamlined, refactored, and independently maintained.
>
> ⚠️ **Disclaimer**: This project is fully open-source, with all order execution and risk-control logic transparent in the codebase. Live trading carries real risk—review the code carefully before deploying real funds. The developers assume no responsibility for actual profits or losses. Also note: Short Pool picks are mostly thin-book meme coins with a very high risk of manipulation—use with caution.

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

### ☕ Buy me a coffee

If this project inspires you, tips toward ongoing maintenance are much appreciated:

* **BNB Smart Chain (BSC / BEP-20) Wallet Address**:
  `0x59B7c28c236E6017df28e7F376B84579872A4E33`

* **Or support via the author's referral links**:
  * [OKX Referral Link (Code: `NY53RWAZ`)](https://www.tapfmceaxdw.com/join/NY53RWAZ)
  * [Binance Referral Link (Code: `39835117`)](https://www.bsmkweb.net/register?ref=39835117)

<p align="left">
  <img src="./11.jpg" width="220" alt="Donation QR Code" />
</p>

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

- **Bring Your Own LLM + ~75% Token Savings**: 8 model slots supporting DeepSeek, OpenAI, Claude, Qwen, local Ollama/vLLM, and more (with primary/fallback failover). Indicators are computed locally so only compact market summaries reach the LLM; strategy edits apply live on the next cycle, and a dedicated **Dry-Run** test view lets you validate live prompts and AI decisions without placing orders.
- **Full Position Management & Trade Memory**: Supports opening, scaling in (`add_*`), partial profit-taking (`reduce_*`) with breakeven stop moves, and trailing stop-losses. Each position pins its entry thesis and rolling cycle notes so the AI keeps context across cycles.
- **Keyless Market Intelligence (Zero API Keys)**: Multi-TF order flow, spot-vs-perp divergence, multi-exchange live liquidations, cross-exchange funding & basis, 30-day volume profile, Deribit options data, and macro context (`QQQ`, `DXY`, `VIX`, `US10Y`, `BTC.D`) — all sourced from exchange public APIs and free macro feeds, toggleable in Strategy Studio. No paid market-data subscriptions needed.
- **Hourly ML Short Pool Radar**: Switch between fixed watchlists, an hourly 180-day `4h → 48h` Meta-LGBM short radar, or hybrid mode—complete with `FundGuard` to skip extreme 1h negative-funding traps.
- **Code-Enforced Hard Risk Controls**: Interlocked leverage & single-coin notional caps, mandatory exchange stop-losses on opens and scaling (auto market-closes unprotected exposure if SL placement fails), code-level auto-breakeven and ATR chandelier trailing stops that only ever tighten in your favor, re-entry cooldowns, and price-based drawdown take-profit.
- **Risk-Free AI Market Watch**: Switch a trader to read-only "Watch AI" mode — the AI analyzes the market and gives action suggestions on your schedule but never places an order, never touches your funds, and stays off the leaderboard. No exchange account needed; pair it with Telegram to get action and protection alerts pushed to your phone.
- **Clean Incremental Sync & Trader Isolation**: Resumes cleanly from the last recorded fill across restarts without dragging in old account history; each trader's ledger and config stay isolated and delete cleanly.

---

## Changelog

### v1.10.5 (2026-12-22)
- Fresh cool gray-blue UI palette with subtle header waves.
- Fixed most known bugs; looser stop-loss updates from the AI are now ignored instead of aborting the whole decision cycle.
- More precise indicator values: kline volume now shows USDT turnover, EMA is compressed into one line with distance and slope, and range extremes include bars-ago tags.

### v1.10.2 (2026-12-21)
- **Code-level auto-breakeven + ATR chandelier trailing stop**: no more waiting for the AI to wake up and move the stop by hand. Once price reaches the trigger distance, the program pushes the stop to breakeven on its own; after that an ATR chandelier trail can keep tightening the stop in the favorable direction only. Toggle and tune it in Strategy Studio.
- **Fixed spot/perp basis for 1000x-multiplier symbols across exchanges**: tickers like 1000PEPE or kPEPE encode a 1000/10000/1000000 multiplier, so the perp price sits orders of magnitude away from spot and the basis percentage came out wild. Multipliers are now parsed and aligned properly, and absurd values are auto-suppressed.
- Small fixes: funding rate now shows its real settlement interval (1h/4h/8h), plus a spacing fix in the position line.

### v1.10.1 (2026-12-20)
- Masked secrets in config-update logs and made read-only queries tolerate the brief trader-reload window.
- New strategy creation now ships the updated 4-language default prompt template.

### v1.10.0 (2026-12-20)
- **Position-aware scanning**: active positions poll more frequently than idle ones.
- **Significantly higher AI reply success rate**, though less friendly to API relay providers.
- Stability improvements and bug fixes across exchanges, AI calls, and prompt construction.

### v1.9.5 (2026-12-20)
- Increased `AI_MAX_TOKENS` default to 8000; removed dead config vars.

### v1.9.0 (2026-12-19)
- **Swiss Minimalist Light-Theme Redesign**: Unified the Landing page, Dashboard, AI Traders, and Strategy Studio around a warm-paper light financial theme with larger, clearer typography and cleaner interactions.
- **Single-Container Docker Deployment**: Go now serves both the WebUI and `/api` on one port (still exposed as `3000` on the host), removing the separate Nginx container. The one-click upgrade script cleans up legacy frontend containers automatically; standalone `nofxold.exe` and historical `data/data.db` require no changes.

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
Free public feeds (exchange public APIs + macro feeds)
        ↓
Local indicator engine (compact summaries only, ~75% token saved)
        ↓
Structured prompt → your LLM (primary/fallback failover)
        ↓
Hard risk throttle & SL/leverage guard → exchange execution → clean incremental fill sync
```

---

## Secondary Development & License

- Customize risk rules, prompt schemas, or indicators: [NOFX Development & Contributing Guide (docs/CONTRIBUTING.md)](./docs/CONTRIBUTING.md)
- Licensed under [AGPL-3.0](./LICENSE), inherited from nofx.
