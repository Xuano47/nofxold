# NOFX 自托管改造版

[English](./README.md) | **简体中文** | [日本語](./README.ja.md) | [한국어](./README.ko.md)

自托管 AI 量化交易系统：全本地运行 · 不绑官方云端 · 用自己的大模型 API · 代码级硬风控。

> 本项目源自 [nofx](https://github.com/NoFxAiOS/nofx)（AGPL-3.0），经大幅精简与重构后独立维护。
> 
> ⚠️ **免责声明**：项目已完全开源，下单和风控逻辑全部公开在源码里。实盘有风险，使用前请自行核对代码，开发者不对任何实际盈亏负责。

---

### ☕ 请作者喝杯咖啡（Buy me a coffee）

如果这套代码对你的实盘有帮助，欢迎打赏支持持续维护：

* **BNB Smart Chain (BSC / BEP-20) 钱包地址**：
  `0x59B7c28c236E6017df28e7F376B84579872A4E33`

<p align="left">
  <img src="./11.jpg" width="220" alt="捐赠二维码" />
</p>

---

## 快速部署

### 方式 A：Windows 绿色单文件版 `nofxold.exe`（Windows 桌面端推荐，零依赖开箱即用）

- **下载地址**：前往 [GitHub Releases](https://github.com/Xuano47/nofxold/releases/latest) 下载最新的 `nofxold.exe`（可按需对照 `nofxold.exe.sha256` 校验完整性）。
- **直接运行**：把 `nofxold.exe` 放到任意**独立英文文件夹**（如 `D:\nofxold\`，不建议放在硬盘根目录或含中文/空格的路径），**双击即可启动**。
- **自动初始化**：首次启动会在同目录自动生成 `.env`（含随机 JWT / AES / RSA 密钥）和 `data/data.db`，并自动拉起浏览器打开 `http://127.0.0.1:3000`。
- **停止运行**：先在网页端把运行中的交易员点**停止**，再**右键点击系统托盘里的 `nofxold` 图标 → 退出**。
- **升级方式**：从系统托盘图标退出 `nofxold` 后，直接用新版本 `nofxold.exe` 覆盖原文件即可（`.env` 和 `data/data.db` 会自动保留）。
- **注意事项**：由于未购买商业代码签名，Windows SmartScreen 可能会提示未知发布者，点击 **“更多信息 → 仍要运行”** 即可；访问交易所接口仍需电脑具备可直连交易所的网络或代理环境。

---

### 方式 B：一键脚本部署（Docker 版 — Linux / macOS / 24 小时挂机服务器推荐）

#### 🐧 Linux / macOS
```bash
curl -fsSL https://raw.githubusercontent.com/Xuano47/nofxold/merged/install.sh | bash
```
- **安装位置**：默认装到 `~/nofxold`。
- **常用管理**：装完可以直接用全局命令 `nofxold [logs|restart|stop|update|status]`（或在安装目录跑 `./nofxold.sh`）。
- **网络与安全**：大部分交易所的 API 在中国大陆无法直连，请用海外服务器（新加坡/日本节点最稳，香港价格最优）。云服务器（腾讯云/阿里云/AWS 等）记得在安全组放行 `3000` 端口；**强烈建议只对自己的 IP 开白名单**，别向 `0.0.0.0/0` 裸露。

#### 🪟 Windows (PowerShell — Docker 版)
> 如果不想装 Docker，在 Windows 上直接用上面的 **方式 A（`nofxold.exe` 绿色版）** 即可。

按 **Win + R** 输入 **powershell** 回车打开，粘贴执行：
```powershell
irm https://raw.githubusercontent.com/Xuano47/nofxold/merged/install.ps1 | iex
```
> 请用系统自带的 **PowerShell**，别用老的 CMD。
- **前置条件**：仅该 Docker 脚本方式需要提前装好并启动 [Docker Desktop](https://www.docker.com/products/docker-desktop/)（左下角显示绿色 Running）。
- **使用方式**：自动安装到 `%USERPROFILE%\nofxold` 并拉起浏览器打开页面；后续在安装目录运行 `.\nofxold.bat [logs|restart|stop|update|status]` 管理。

---

<details>
<summary>其他部署方式（手动克隆 / 本地源码构建，点击展开）</summary>

### 方式 C：克隆仓库手动部署

```bash
git clone https://github.com/Xuano47/nofxold.git
cd nofxold
./start.sh
```
> `./start.sh` 会自动补齐 `.env` 密钥、拉取最新镜像并启动容器。

### 方式 D：本地源码构建（开发者自测）

```bash
# Docker Compose 本地构建启动
docker compose up -d --build

# 本地交叉编译绿色单文件版 nofxold.exe（输出到 dist/nofxold.exe）
./scripts/build-windows.sh
```

</details>

---

## 核心特性

### 一、AI 决策引擎

1. **用自己的大模型 API（8 个自定义槽位）**：
   - 走标准 OpenAI 兼容接口（POST `/chat/completions`），支持 DeepSeek、OpenAI、Claude、Qwen、本地 Ollama / vLLM 或各类中转。
2. **持仓记忆（Thesis + 状态备注） ⭐ 系统重点**：
   - AI 开仓时必须写一句入场理由（`thesis`，≤35 字），整个持仓期间固定不变，每轮巡检都带给模型看；
   - 观望或移动止损时更新一句状态备注（`status_note`），帮模型保持前后逻辑连贯，不会刚开没几轮就忘了自己为什么进场。
3. **屏蔽历史盈亏干扰**：
   - Prompt 里故意不喂历史胜率、近期平仓盈亏统计，让模型只看当前盘面、账户净值和活着的持仓，少受上一单亏钱后的情绪影响。
4. **主备双模型容灾**：
   - 每个交易员可以配一个备用模型，主模型超时或接口报错时自动切备用重试，不会直接轮空。
5. **策略热更新**：
   - 网页里改完提示词和风控参数点保存，下一轮就生效，不用重启容器。
6. **双档 K 线模式（精简模式省 ~75% Token）**：
   - **精简模式（默认）**：后台依然拉 30~100 根 K 线把 EMA/RSI/MACD/ATR 全算准，但发给模型的表格只保留区间高低点 `Range`、现价所处分位 `Position in Range`、区间涨跌幅以及最近 5 根 K 线，大幅减少模型注意力分散和 API 账单。
   - **完整模式**：需要模型看完整 30~100 根 K 线表格时，可以在策略编辑页随时切换。

---

### 二、订单流分析（Order Flow）

直接用币安 K 线里自带的主动买入成交量算出（非币安交易所交易时也以币安数据作参考，深度更有保障），不靠昂贵的第三方逐笔接口：

* **1h 已收盘净买卖差与比例（`1h_closed_delta`）**：上一根已走完的 1 小时 K 线主动买减去主动卖的净额与占比。
* **15m 近期走势（`15m_closed_delta_3bar`）**：最近 3 根已收盘 15 分钟 K 线的净额序列，看资金是在持续抢筹还是衰竭。
* **未收盘实时预警（`1h_forming_delta` / `15m_forming_delta`）**：单独标出当前还没走完的那根 K 线（带进度百分比 `elapsed`），和已收盘数据分开展示不混用。

---

### 三、数据同步与稳定性

1. **增量水位同步**：
   - 按数据库 `trader_fills` 里记录的最后成交时间断点续传，停机或重启后不会漏单，也不会把建号之前的老成交扫进来污染记录；平仓配对和已实现盈亏统一由 `PositionBuilder` 结算。
2. **交易员数据隔离**：
   - 每个交易员带独立唯一 ID，删交易员时连同其名下的订单、成交、快照和网格记录一起清理；服务启动时自动清理残留孤儿记录。

---

### 四、代码级硬风控（不靠大模型“自觉”）

1. **交易节流（Trade Throttle）**：
   - **防对冲**：同币种已有持仓时直接拒开新仓。
   - **冷静期**：同向平仓后默认冷静 15 分钟（可自定义时长或填 `0` 禁用），减少频繁追涨杀跌；反向反手不限制。
   - **锁仓防洗**：持仓不满 15 分钟不准主动平仓（价格较入场价亏损 `≤ -3%` 或盈利 `≥ +8%` 时例外放行）。
2. **开仓强制带止损**：
   - 没有合法止损价的开仓单直接拦截。
   - **裸仓兜底**：如果交易所挂止损单失败，代码立刻市价平掉刚开的仓位并撤掉残留挂单，不留裸仓。
3. **动态追踪止损**：
   - 支持 `update_stop_loss`：只允许上移多单止损、下移空单止损（只降风险不扩损）。
   - 改单采用先撤旧单再挂新单，失败会自动恢复原止损。
4. **价格基准回撤止盈**：
   - 浮盈达到入场价 `+5%` 以上，且从最高点回吐 `≥ 40%` 时，代码自动触发平仓锁利。按价格涨跌幅算，不会被高杠杆放大误杀。
5. **杠杆与仓位上限互锁**：
   - 支持 1~125X 杠杆配置，开仓前自动同步交易所杠杆。
   - 单币最大名义持仓直接按账户总净值动态换算成 USDT 限额传给模型，并在下单前代码强校验，超额直接拒单。

---

## 更新日志

### v1.4.0 (2026-12-17)
- **三模式标的来源选择器 & 每小时纯机器学习做空推荐池**：新增 `固定交易对` / `做空推荐` / `混合交易对` 三模式切换、AI 暴露名额上限（`1~20`，已有持仓优先占名额）及实时预览刷新接口（`GET /api/short-pool`、`POST /api/short-pool/refresh`）。后台每小时整点（`HH:01 UTC`）全市场扫描并保留近 `6h` 触发，采用纯机器学习 Meta-LGBM 模型（`meta_lgbm.go`：负费率逼空衰竭漏斗 + 18 维价格/OI/现合约比特征），触发后跌超 `6%` 自动降权防追空。
- **全套免 Key 微观结构与宏观上下文升级**：
  - **多周期 CVD 与现合约背离（Spot vs Perp）**：新增已收盘 `4h`/`24h` 累计净主动流（`multi_tf_cvd_closed`）以及币安现货 vs 永续基差、成交占比与买卖方向共振/背离标签（`2%` 阈值）。
  - **多所实时强平流（Liq Flow）**：新增常驻 WebSocket 采集器（Binance `!forceOrder@arr` + OKX `SWAP` + Bybit Top50），按真实采集时长（`cov` / `partial` / `warming`）汇总过去 `1h`/`4h`/`24h` 已发生强平额与事件数。
  - **跨所资金费率对比 & 交割季度基差**：新增 Binance / Bybit / OKX 费率横向对比（`Cross-Exchange Funding`）及币安交割合约基差与年化溢价率（`Quarterly Basis`）。
  - **成交分布（Volume Profile）& 已实现波动率（RV）**：基于 `1h` K 线近似构建近 30 日 `POC` / `VA` / `HVN`，并增加 `1d`/`7d`/`30d` 年化已实现波动率期限结构与 90 日分位；Deribit 隐含/实现比值明确标注为 `DVOL/DeribitHV`。
  - **宏观风险扩展与加密轮动**：`Macro Risk` 扩充至 `QQQ`、`DXY`、`VIX`、`US10Y`（休市自动标 `[closed]`），并新增 `Crypto Rotation`（`BTC.D` 市占率与 `ETH/BTC` 强弱）。
- **Bitget V2 止盈止损与计划委托修复**：切换为 `/api/v2/mix/order/place-tpsl-order`，触发价按合约 `pricePlace`/`priceEndStep` 步长规范化，支持 `40774` 错误回退，并修复计划撤单（`profit_loss` 查询 + `orderIdList`）与未成交识别。

### v1.3.0 (2026-12-14)
- **新增 QQQ / DXY 宏观风险上下文**：免 Key 直连公开行情源，在 `Market Context` 中实时注入纳指 100 ETF（`QQQ`）与美元指数（`DXY`）涨跌（5 分钟缓存 + 1 分钟退避、周末/休市陈旧报价自动过滤，策略面板可自由开关）。
- **新增 Deribit BTC / ETH 期权结构与波动率面**：免 Key 直连 Deribit 公开全链，为 BTC / ETH 提供近期/次远主到期日 `MaxPain` 与 `CallWall/PutWall`、`DVOL`（含 90 日分位与 7 日变化）、`IV/RV`、`25d RR` 偏度及 `Est. GEX`（`Flip` / `Gamma Peaks` / `0-1DTE` 占比），策略面板可开关。
- **已收盘 `Range` 对齐与分周期默认回看优化**：`Range` 区间严格基于已收盘 K 线统计，现价突破不再被夹死在 `0~100%`（允许 `<0%` / `>100%`）；默认启用分周期回看根数（`5m:30 / 15m:30 / 30m:36 / 1h:48 / 4h:60 / 1d:30`），并保持字段约定描述纯客观去偏见。

### v1.2.0 (2026-12-11)
- **Windows 无黑框系统托盘版（`nofxold.exe`）**：采用 `-H=windowsgui` 无控制台构建与纯 Go Win32 原生托盘（`CGO_ENABLED=0`），支持右键打开控制台 / 运行目录 / 今日日志、防重复双击单实例锁、无黑框安全日志（`data/nofx_YYYY-MM-DD.log`）、启动失败原生弹窗提示，以及退出时检测运行中交易员的二次确认提醒。
- **多语言策略路由与默认示例模板打磨**：修复日/韩语策略系统 Schema 路由，统一让 `<reasoning>`、`thesis`、`status_note` 跟随 `<User_Strategy>` 语言；默认开启 `EMA` + `ATR` 指标并将 4 语默认策略模板与引擎实际输入对齐。

### v1.1.0 (2026-12-11)
- **Windows 绿色单文件版 `nofxold.exe`**：内嵌 WebUI 与纯 Go SQLite（`CGO_ENABLED=0`，零 Docker/零依赖）。放到任意目录双击即可自动初始化 `.env` 与 `data/data.db` 并打开 `http://127.0.0.1:3000`；配套新增本地打包脚本（`scripts/build-windows.sh`）与 GitHub Actions 自动发版工作流，原有 Docker / Nginx 部署方式完全不受影响。
- **WebUI 与文档 4 语支持**：界面与 README 全面支持英语、简体中文、日语、韩语（默认英文，顶部支持一键切换语言）。

### v1.04 (2026-11-27)
- **移除前端 K 线图表，直出资金曲线**：删掉 `AdvancedChart` / `ChartTabs` 及 `lightweight-charts` 依赖，交易员详情页直接展示 `EquityChart` 收益曲线，减少无用代码与第三方 K 线报错源。

### v1.03 (2026-11-24)
- **每币种常驻日线背景（1D Context）**：无论主周期选多少分钟，每个币种默认附带一行基于已收盘日线的 30 日区间分位与 EMA20/EMA50 斜率，防止短周期盲人摸象。
- **OKX 日线对齐 UTC**：OKX `1d` K 线改拉 `1Dutc`，与 Binance / Gate 统一按 UTC 00:00 切日线。
- **BTC 大盘参考改用 4h 指标**：顶部 BTC 大盘基准优先取 4h MACD/RSI（未拉取 4h 时自动回退主周期），减少短周期噪音误导。

### v1.02 (2026-11-20)
- **Binance / OKX / Gate 行情各自直连**：交易员选哪个所就拉哪个所的 K 线、资金费率和持仓量 OI，缓存按交易所分开存不串台（配币池前建议先去对应交易所确认有这个合约）。
- **OKX / Gate 订单同步改用断点续传**：新开的交易员不再把过去 24 小时的老账扫进来，停机重启也能接上最后成交时间补齐记录。
- **K 线和订单流标出未收盘状态**：K 线矩阵和 Order Flow 都会单独标出正在走的那根（`forming`），EMA 也只算已收盘 K 线，免得模型拿没走完的形态误判。
- **提示词与防呆优化**：用 XML 标签把规则和输出格式隔开、精简字段说明省 Token，账户与持仓挪到最前面；AI 偶尔把平仓方向写反时代码自动按实际持仓纠偏。
- **启停不卡死**：停掉交易员不再干等正在请求的 AI 接口，重启配置时旧的订单同步线程也不会误伤新实例。

### v1.01
- **同向复入冷静期支持自定义和关闭**：风控面板加上了冷却分钟数设置（默认 15 分钟防追涨杀跌，填 `0` 直接关掉）；反手开仓照样不受限制。
- **一键脚本顺带清旧镜像**：`update` 时自动识别已有容器并清理过期镜像（`image prune`），小鸡 VPS 磁盘不容易爆。

### v1.0
- **自托管重构版发布**：全本地运行、不绑官方云端、8 槽位自定义大模型、代码级硬风控，以及省 ~75% Token 的精简 K 线模式。

---

## 数据流概览

```
数据源
  ├── Binance / OKX / Gate 公开接口 → 各自 K 线、资金费率、持仓量 OI、现合约背离、跨所费率与交割基差
  ├── Binance 1h/15m 成交量 → 多周期订单流 CVD 与每小时 Meta-LGBM 做空推荐池
  ├── Binance / OKX / Bybit WebSocket → 实时强平流（`Liq Flow` 1h/4h/24h）
  ├── 公开宏观与行情接口 → `QQQ`/`DXY`/`VIX`/`US10Y` 宏观风险与 `BTC.D` / `ETH/BTC` 轮动
  ├── Deribit 公开接口 → BTC/ETH 期权 OI 墙、Max Pain、DVOL/DeribitHV、Skew 与 Est. GEX
  └── CoinAnk → 兜底未在直连所覆盖的标的或周期
              │
              ▼
        本地指标计算
        EMA20/EMA50（对齐已收盘）· MACD · RSI7/14 · ATR14 · BOLL(20,2)
              │
              ▼
        精简/完整双档渲染（标出 forming 未收盘 K 线）
              │
              ▼
        XML 结构化 Prompt → 自定义大模型（支持主备切换）
              │
              ▼
   代码级节流与防呆纠偏 → 止损校验与裸仓兜底 → 交易所下单
              │
              ▼
   OrderSync 增量水位同步（带世代守卫）→ PositionBuilder 仓位结算
```

---

## 交易所支持矩阵

| 交易所 | 支持状态 | 同步与行情语义 | 推荐度 |
|---|---|---|---|
| **Binance (币安)** | **完整支持** | 原生行情 + 水位线增量续传 + `PositionBuilder` 仓位构建 | ⭐⭐⭐⭐⭐（首选） |
| **OKX** | **完整支持** | 原生行情 + 水位线增量续传 + `PositionBuilder` 仓位构建 | ⭐⭐⭐⭐⭐ |
| **Gate** | **完整支持** | 原生行情 + 水位线增量续传 + `PositionBuilder` 仓位构建 | ⭐⭐⭐⭐ |
| Bybit | 支持 | 24 小时滑动窗口重扫去重 | ⭐⭐⭐⭐ |
| Bitget | 支持 | 24 小时滑动窗口重扫去重 | ⭐⭐⭐⭐ |
| KuCoin | 支持 | 24 小时滑动窗口重扫去重 | ⭐⭐⭐ |
| Hyperliquid | 支持 | 原生 Agent Wallet 签名 | ⭐⭐⭐⭐ |
| Aster | 支持 | 钱包签名直连 | ⭐⭐⭐ |
| Lighter | 支持 | 仅限主网钱包直连 | ⭐⭐⭐ |

> **提示**：实盘开发与测试以币安合约为主；**Gate 永续原生不支持 `3m` K 线**（会自动回退到兜底源），跑 Gate 时策略周期建议选 `5m` / `15m` / `1h` / `4h`。

### 交易所持仓模式要求（开跑前必看）

不同交易所的合约持仓模式实现不同，启动交易员前请先确认账户处于**空仓**状态并核对对应模式：

- **Bitget**：**必须使用单向持仓（One-Way Mode）**。系统启动时会自动尝试切换 `one_way_mode`，开平仓均按单向持仓参数下单（不兼容双向持仓）；若账户当前有持仓会导致自动切换失败，请先空仓并在 Bitget 合约设置中手动切为单向持仓。
- **Binance**：使用**双向持仓（Hedge Mode）**（启动时自动切换 `DualSide=true`）。
- **OKX**：支持自动识别（默认 `long_short_mode` 双向持仓，兼容 `net_mode` 单向持仓）。
- **Hyperliquid**：原生仅支持单向持仓。

---

## 二次开发

如果需要改底层风控、Prompt 字段约定或指标口径，可以看：
👉 [NOFX 开发与贡献指南（docs/CONTRIBUTING.md）](./docs/CONTRIBUTING.md)

---

## 许可证

本项目遵循 [AGPL-3.0 许可证](./LICENSE)，继承自 nofx。
