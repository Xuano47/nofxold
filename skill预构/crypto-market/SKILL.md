---
name: crypto-market
description: 加密货币实时行情与盘面分析工具（独立于 Bunny-Trade 主程序）。当用户询问 BTC/ETH/SOL/山寨币行情、走势、支撑阻力、资金流/Order Flow、清算地图、持仓量 OI、资金费率、现货 ETF 净流入、QQQ/DXY 风险偏好或宏观日程时使用。
---

# crypto-market — 加密货币盘面全维度快照助手

本 Skill 封装了从 Bunny-Trade 提取出来的独立静态可执行文件 `bin/bunny-market-*`（零环境依赖，开箱即用），直接产出与实盘策略引擎完全同口径的高信噪比行情快照（多周期 K 线结构 + 1D 日线背景 + Order Flow + OI + 资金费率 + 24H 清算图 + Spot ETF + QQQ/DXY）。

---

## 1. 按当前系统选择二进制

`bin/` 目录下已预编译好三大平台静态可执行文件（先看当前系统选对应文件，无需安装 Go 或 Python）：

| 操作系统 / 架构 | 可执行文件路径 |
|---|---|
| **Windows (x64)** | `<SKILL_DIR>\bin\bunny-market-windows-amd64.exe` |
| **macOS (Apple Silicon)** | `<SKILL_DIR>/bin/bunny-market-darwin-arm64` |
| **Linux (ARM64 / 当前服务器)** | `<SKILL_DIR>/bin/bunny-market-linux-arm64` |

> 若需带上 ByKaranteli 清算图与 ETF/宏观日历，可在**当前工作目录**创建 `.env` 填入 `BYKARANTELI_API_KEY=...`（加载优先级：进程环境变量 > `--env` / `BUNNY_ENV_FILE` > `./.env`），或直接传 `--api-key`。**严禁 AI 读取或打印 `.env` 文件内容。**
> macOS / Linux 若从压缩包解压后报无执行权限，先执行一次 `chmod +x <BIN>`。

---

## 2. 核心调用命令

以下以 `<BIN>` 指代上表对应当前系统的二进制路径：

```bash
# 首轮完整看盘（推荐默认写法：量化 3-bar 模式，15m/1h/4h）
<BIN> BTC SOL ETH

# 同对话后续追问其他币种：复用上下文，跳过重复拉取全局数据
<BIN> DOGE SUI --no-macro --no-risk

# 指定交易所、周期、风格或 JSON 输出
<BIN> BTC --exchange okx --tfs 15m,1h,4h --style quant
<BIN> BTC --json
```

### 常用参数

| 参数 | 默认值 | 说明 |
|---|---|---|
| `[SYMBOL...]` | 必填 | 支持 `BTC`、`ETHUSDT`、`SOL` 等简写，自动标准化 |
| `--exchange` | `binance` | 支持 `binance` / `okx` / `gate` |
| `--tfs` | `15m,1h,4h` | 逗号分隔多周期（`15m,1h,4h,1d`） |
| `--primary` | `1h` | 顶部实时指标主周期 |
| `--count` | `0`（智能默认） | 各周期回看已收盘根数；默认按周期自动取值（`15m:30 / 1h:48 / 4h:60 / 1d:30`，其余 `30`），传正整数时统一覆盖所有周期 |
| `--style` | `quant` | `quant`（3-bar 特征+影线+量比）/ `compact`（5 根精简）/ `full`（完整序列） |
| `--macd` | `false` | 开启 MACD 指标输出（默认关闭） |
| `--rsi` | `false` | 开启 RSI7 / RSI14 指标输出（默认关闭） |
| `--boll` | `false` | 开启布林带（BOLL）指标输出（默认关闭） |
| `--no-macro` | `false` | 跳过 ByKaranteli 全局 ETF 净流入与宏观日历 |
| `--no-risk` | `false` | 跳过 Yahoo 全球 `QQQ` / `DXY` 风险偏好行 |
| `--no-liq` | `false` | 跳过单币 ByKaranteli 24H 清算图 |
| `--no-options` | `false` | 跳过 Deribit 期权数据（仅 BTC/ETH 输出） |
| `--no-btc` | `false` | 跳过顶部 BTC 基准（仅查其他币且不看大盘时使用） |
| `--api-key` | 读 `BYKARANTELI_API_KEY` | 传入 ByKaranteli API Key |
| `--env` | `./.env` | 指定 `.env` 文件路径（也可用 `BUNNY_ENV_FILE` 覆盖） |
| `--json` | `false` | 输出结构化 JSON |
| `--verbose` | `false` | 将内部诊断日志输出到 `stderr` |

---

## 3. 上下文复用铁律（省配额 & 降延迟）

`bunny-market` 是无状态短命 CLI，不写本地文件缓存；**请直接利用当前对话上下文避免浪费额度**：

1. **全局数据无需每轮重拉**：若你在**当前对话过去 15~30 分钟内**已经拉过一次 `Market Context:`（`Spot ETF Net Flow`、`Macro Calendar`、`QQQ / DXY`、`BTC Benchmark`），同一对话后续追问其他币种时，**务必加上 `--no-macro --no-risk`**（若大盘也没必要重查可再加 `--no-btc`）。
2. **多币合并单次请求**：用户同时问 2~3 个币时，用空格拼在一起一次执行（`bunny-market BTC ETH SOL`），不要拆成三次命令分别跑。
3. **按需拉取清算图**：不需要单币清算图数据时可加 `--no-liq` 减少 API 请求（未配置 `BYKARANTELI_API_KEY` 时自动跳过）。

---

## 4. 字段口径说明

以下为输出各字段的数据来源与计算口径：

- **已收盘 vs 正在走 (`closed` / `forming`)**：`bar[t-3] ~ bar[t-1]`、`1h_closed_delta`、`15m_closed_delta_3bar`、量比（相对过去 20 根已收盘均值）、`EMA20`/`EMA50` 序列**全部仅含已收盘 K 线**；`forming bar` / `forming_delta` 为当前未收盘 K 线，`elapsed X%` 表示当前 K 线已走完的时间占比。
- **订单流 (`Order Flow`)**：`Taker Delta = 主动买 - 主动卖`（单位 `USDT`）；`delta_ratio` 为净主动成交额占该 K 线总成交额的百分比；数组顺序 `[最旧 → 最新]`。
- **区间与分位 (`Range (N bars)` / `Position in Range`)**：最近 `N` 根**已收盘** K 线滚动窗口的含影线高低极值 `[Low ~ High]`（随新 K 线收盘滚动更新，`--tfs ...1d` 下与 `1D Context: Range(30d)` 同口径）；`Position in Range` 为实时现价相对该窗口的百分比位置（超出窗口极值时直接显示 `<0%` 或 `>100%`）。
- **日线背景 (`1D Context`)**：默认提供且**刻意不含 1D ATR**；`Range(30d)` 基于已收盘日线，`pos %` 为实时价格位置（`<0%` 或 `>100%` 会直接标出 `new 30d low/high`），`±%` 为现价相对日线 `EMA20`/`EMA50` 偏离度，`slope↑/→/↓` 分别为 EMA20 3 日 / EMA50 5 日斜率（`<0.3%` 视为走平）。
- **持仓量 (`OI`)**：数值为**标的代币枚数**（不是 USDT 名义价值）。
- **资金费率 (`Funding`)**：每 8h 结算一次；`pct` 为当前费率在其自身 7d/30d 历史中的百分位分位（`0~100%`）。
- **清算图 (`Liquidation Map`)**：`Short Liquidation Pool` 与 `Long Liquidation Pool` 分别为现价上方/下方估算名义金额（Notional USD）最大的强平集中池；`Nearest Bands` 为上游 API 直接返回的距现价最近上下清算带（不含资金量字段，随上游快照刷新实时变动）；`Total Volume` 为 24H 全网多空清算量估算。
- **期权数据 (`Options`, Deribit)**：仅 BTC/ETH 输出，免 Key 拉取 Deribit 公开接口；`Front Expiry`（最近主力周五）与 `Next Major`（之后 OI 最大到期日）给出 `MaxPain`、最大 `CallWall/PutWall`（括号内为 `墙 OI / 同侧总 OI, 占比%`）；`Vol & Skew` 给出 `ATM IV`、`DVOL`（90 日分位与 7 日百分点变化）、`IV/RV` 及 `25d RR`（`25d Call IV - 25d Put IV`）；`Est. GEX` 基于“做市商净多 Call、净空 Put”假设估算，含 `Flip`、`Gamma Peaks` 及 `0-1DTE` 绝对 Gamma 占比。
- **大盘环境 (`Market Context`)**：`BTC Benchmark` 为 BTC 现价及 1h/4h 涨跌幅（开启 `--macd` / `--rsi` 时附带 4H 对应值）；`Macro Risk` 为 `QQQ` 与 `DXY`（美股/汇市休市或过时自动隐藏，看不到说明处于休市期，不是报错）。
