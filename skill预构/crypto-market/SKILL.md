---
name: crypto-market
description: 加密货币实时行情与盘面分析工具（独立于 Bunny-Trade 主程序）。当用户询问 BTC/ETH/SOL/山寨币行情、走势、支撑阻力、资金流/Order Flow、清算地图、持仓量 OI、资金费率、现货 ETF 净流入、QQQ/DXY 风险偏好或宏观日程时使用。
---

# crypto-market — 加密货币盘面全维度快照助手

本 Skill 封装了从 Bunny-Trade 提取出来的独立静态可执行文件 `bin/bunny-market`，直接产出与实盘策略引擎完全同口径的高信噪比行情快照（多周期 K 线结构 + 1D 日线背景 + Order Flow + OI + 资金费率 + 24H 清算图 + Spot ETF + QQQ/DXY）。

---

## 1. 二进制定位

本目录下的可执行文件路径为 `<SKILL_DIR>/bin/bunny-market`（当前预编译为 `linux/arm64` 静态二进制）。

- 若安装到全局 `~/.gemini/config/skills/crypto-market/`，直接运行 `~/.gemini/config/skills/crypto-market/bin/bunny-market`。
- 若需要迁移到 macOS / Windows 桌面端使用，在 Bunny-Trade 源码根目录交叉编译替换 `bin/bunny-market` 即可：
  - **macOS (Apple Silicon)**：`CGO_ENABLED=0 GOOS=darwin GOARCH=arm64 go build -ldflags="-s -w" -o skill预构/crypto-market/bin/bunny-market ./cmd/market-cli`
  - **Windows (x64)**：`CGO_ENABLED=0 GOOS=windows GOARCH=amd64 go build -ldflags="-s -w" -o skill预构/crypto-market/bin/bunny-market.exe ./cmd/market-cli`

---

## 2. 核心调用命令

```bash
# 首轮完整看盘（推荐默认写法：量化 3-bar 模式，15m/1h/4h）
<SKILL_DIR>/bin/bunny-market BTC SOL ETH

# 同对话后续追问其他币种：复用上下文，跳过重复拉取全局数据
<SKILL_DIR>/bin/bunny-market DOGE SUI --no-macro --no-risk

# 指定交易所、周期、风格或 JSON 输出
<SKILL_DIR>/bin/bunny-market BTC --exchange okx --tfs 15m,1h,4h --style quant
<SKILL_DIR>/bin/bunny-market BTC --json
```

### 常用参数

| 参数 | 默认值 | 说明 |
|---|---|---|
| `[SYMBOL...]` | 必填 | 支持 `BTC`、`ETHUSDT`、`SOL` 等简写，自动标准化 |
| `--exchange` | `binance` | 支持 `binance` / `okx` / `gate` |
| `--tfs` | `15m,1h,4h` | 逗号分隔多周期（`15m,1h,4h,1d`） |
| `--primary` | `1h` | 顶部实时指标主周期 |
| `--style` | `quant` | `quant`（3-bar 特征+影线+量比）/ `compact`（5 根精简）/ `full`（完整序列） |
| `--no-macro` | `false` | 跳过 ByKaranteli 全局 ETF 净流入与宏观日历 |
| `--no-risk` | `false` | 跳过 Yahoo 全球 `QQQ` / `DXY` 风险偏好行 |
| `--no-liq` | `false` | 跳过单币 ByKaranteli 24H 清算图 |
| `--no-btc` | `false` | 跳过顶部 BTC 基准（仅查其他币且不看大盘时使用） |
| `--api-key` | 读 `BYKARANTELI_API_KEY` | 传入 ByKaranteli API Key |
| `--json` | `false` | 输出结构化 JSON |

---

## 3. 上下文复用铁律（省配额 & 降延迟）

`bunny-market` 是无状态短命 CLI，不写本地文件缓存；**请直接利用当前对话上下文避免浪费额度**：

1. **全局数据无需每轮重拉**：若你在**当前对话过去 15~30 分钟内**已经拉过一次 `Market Context:`（`Spot ETF Net Flow`、`Macro Calendar`、`QQQ / DXY`、`BTC Benchmark`），同一对话后续追问其他币种时，**务必加上 `--no-macro --no-risk`**（若大盘也没必要重查可再加 `--no-btc`）。
2. **多币合并单次请求**：用户同时问 2~3 个币时，用空格拼在一起一次执行（`bunny-market BTC ETH SOL`），不要拆成三次命令分别跑。
3. **非必要不拉清算图**：仅在需要判断插针边界、强平磁吸池或分析关键支撑阻力时保留清算图；纯看 K 线和资金流趋势时可加 `--no-liq`（未配置 `BYKARANTELI_API_KEY` 时会自动静默跳过）。

---

## 4. 关键字段口径（防误读）

分析输出时必须严格遵守以下字段口径，禁止脑补：

- **已收盘 vs 正在走 (`closed` / `forming`)**：`bar[t-3] ~ bar[t-1]`、`1h_closed_delta`、`15m_closed_delta_3bar`、量比（相对过去 20 根已收盘均值）、`EMA20`/`EMA50` 序列**全部仅含已收盘 K 线**；`forming bar` / `forming_delta` 为当前未收盘 K 线，`elapsed X%` 表示当前 K 线已走完的时间占比（`elapsed` 较低时不要误判缩量或反转定型）。
- **订单流 (`Order Flow`)**：`Taker Delta = 主动买 - 主动卖`（单位 `USDT`）；`delta_ratio` 为净主动成交额占该 K 线总成交额的百分比；数组顺序 `[最旧 → 最新]`。
- **日线背景 (`1D Context`)**：默认提供且**刻意不含 1D ATR**；`Range(30d)` 基于已收盘日线，`pos %` 为实时价格位置（`<0%` 或 `>100%` 会直接标出 `new 30d low/high`），`±%` 为现价相对日线 `EMA20`/`EMA50` 偏离度，`slope↑/→/↓` 分别为 EMA20 3 日 / EMA50 5 日斜率（`<0.3%` 视为走平）。
- **持仓量 (`OI`)**：数值为**标的代币枚数**（不是 USDT 名义价值）。
- **资金费率 (`Funding`)**：每 8h 结算一次；`pct` 为当前费率在其自身 7d/30d 历史中的百分位分位（`0~100%`）。
- **清算图 (`Liquidation Map`)**：`Short Liquidation Pool` 在现价上方（空头强平密集区），`Long Liquidation Pool` 在现价下方（多头强平密集区），`Nearest Bands` 为最近插针敏感带，`Total Volume` 为 24H 全网多空清算量估算。
- **大盘环境 (`Market Context`)**：`BTC Benchmark` 优先展示 4H MACD/RSI；`Macro Risk` 为 `QQQ` 与 `DXY`（美股/汇市休市或过时自动隐藏，看不到说明处于休市期，不是报错）。

---

## 5. 分析输出风格要求

拿到 `bunny-market` 快照后直接给出干脆、明确的多周期研判：
1. **明确表态**：多头 / 空头 / 震荡观望，不给模棱两可的废话；
2. **结构先大后小**：`1D` 定宏观位置与顺逆势 → `4H` 定波段主结构 → `1H/15m + Order Flow + OI/Funding` 找当下动量与关键防线；
3. **关键点位落地**：直接引用快照中的现价、EMA、区间边界或清算密集区作为关键观察位/失效位。
