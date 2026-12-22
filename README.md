> **维护提醒（约每 7~14 天手动重训一次做空池 Meta-LGBM 模型）**：在非美区宿主机运行 `cd /opt/BunnymarketMCP/backtest && .venv/bin/python exp_short_4h_180d/fetch_180d_4h.py --days 180 && .venv/bin/python train_meta_short_model.py`（基于近 180 天全市场 4h 数据训练并同步导出到 `Bunny-Trade/market/meta_short_model.json` 与 `BunnymarketMCP/BunnymarketMCP/internal/market/meta_short_model.json`，确认 OOF 指标正常后提交推送即可）。

# Bunny-Trade

自托管的 AI 量化交易系统：本地运行、自带 API Key、无强制付费墙、无官方云端依赖。

> 本项目源自 [nofx](https://github.com/NoFxAiOS/nofx)（AGPL-3.0），经过大幅改造后独立演进。

---

## 快速部署

### 方式 A：拉取预构建镜像（推荐，生产环境零编译负载、秒级启动）

本项目已配置 GitHub Actions 自动构建，推送至 GitHub 后云端自动编译并发布至 GHCR 镜像库。
4C4G 等轻量生产机无需执行沉重的 Go/CGO/前端编译，直接拉取现成镜像启动：

```bash
cp .env.example .env
# 编辑 .env：设置 JWT_SECRET / DATA_ENCRYPTION_KEY / RSA_PRIVATE_KEY

# 1. 拉取预构建镜像（私有仓库首次需执行: echo $GITHUB_TOKEN | docker login ghcr.io -u 用户名 --password-stdin）
docker compose pull

# 2. 启动服务（无需本地编译，直接秒级运行）
docker compose up -d
```

### 方式 B：本地源码构建（适合开发环境自定义调试）

```bash
docker compose up -d --build
```

浏览器打开 `http://YOUR_SERVER_IP:3000`（前端页面与 `/api` 同源，均由单容器内的 Go 服务在 `:8080` 提供，compose 将宿主机 `3000` 映射到容器 `8080`）。

常用运维命令：

```bash
docker compose logs -f bunnytrade             # 后端 + 前端（同一容器）日志
docker compose restart bunnytrade             # 重启
docker compose down                           # 停止
docker compose pull && docker compose up -d   # 升级至最新版本（拉取云端新镜像平滑更新）
docker compose up -d --build                  # 改代码后本地重新构建
```

生产环境建议启用 HTTPS（`.env` 中 `TRANSPORT_ENCRYPTION=true`，配合 Cloudflare / Caddy / Nginx 反代）。

### 交易所持仓模式要求（开跑前必看）

不同交易所的合约持仓模式实现不同，启动交易员前请先确认账户处于**空仓**状态并核对对应模式：

- **Bitget**：**必须使用单向持仓（One-Way Mode）**。系统启动时会自动尝试切换 `one_way_mode`，开平仓均按单向持仓参数下单（不兼容双向持仓；支持全仓/逐仓保证金模式跟踪与合约步长精度对齐）；若账户当前有持仓会导致自动切换失败，请先空仓并在 Bitget 合约设置中手动切为单向持仓。
- **Binance**：使用**双向持仓（Hedge Mode）**（启动时自动切换 `DualSide=true`）。
- **OKX**：支持自动识别（默认 `long_short_mode` 双向持仓，兼容 `net_mode` 单向持仓）。
- **Gate.io**：使用**单向持仓**（`ReduceOnly` 平仓与止盈止损模式）。
- **Hyperliquid**：原生仅支持单向持仓。

---

## 核心特性

### 交易执行层

#### 1. 交易节流与风控闸门（Trade Throttle & Risk Safeguard）

在 AI 决策真正下单前执行严格的风控闸门，避免高频噪声交易与仓位失控：

| 规则 | 行为 | 配置来源 |
|---|---|---|
| 同一标的存在持仓 | 拒绝再次开仓（不做对冲，单币单持仓） | 底层规则强制 |
| 平仓冷静期（全向阻断） | 平仓后在冷静期内**所有方向（无论多空）严格锁定**，防止假突破插针与左右挨耳光 | 策略风控配置（可自定义分钟数，默认开启 15 分钟） |
| 最低持仓锁定（可选） | 开启后持仓未满设定时间拒绝平仓，除非价格浮亏 ≤ -3% 或浮盈 ≥ +8% 逃生线 | 策略风控配置（可选开关，**默认关闭**，开启默认 15 分钟） |

> - **全向冷静期**：平仓后不论同向还是反向，均在冷静期内严格阻断。同时 AI Prompt 会在「最近平仓记录」中标注 `[🚨 COOLDOWN]` 标签，形成提示词与代码底层的双重联防。
> - **最低持仓默认关闭**：默认关闭状态下代码 0 拦截、Prompt 0 注入（省约 30 Token），高杠杆下 AI 拥有 100% 自由度的即时止损止盈权；长波段防多动症策略可按需勾选开启。
> - 逃生阈值均为**价格涨跌幅**口径（与杠杆无关），定义在 `trader/auto_trader_throttle.go`。

#### 2. 回撤监控（价格基准）

- 触发条件：价格相对入场价**顺向波动 ≥ +5%**，且从峰值利润**回吐 ≥ 40%** 时自动止盈平仓。
- 采用**价格基准**而非保证金基准 —— 高杠杆下不会再因微小波动误杀盈利单。
- 带入场价为 0 的保护，避免除零。
- 峰值缓存随持仓生命周期管理：每轮巡检清除**已不存在仓位**的峰值记录 —— 止盈/手动平仓的仓位不再把残留峰值泄漏给同标的同向的下一笔持仓（否则提示词会出现虚假的"峰值浮盈"与回撤提示）。

#### 3. 开仓保护与紧急平仓校验

- **止损强制**：未提供止损、或止损方向错误（多单止损 ≥ 现价 / 空单止损 ≤ 现价）→ **拒绝开仓**。
- **止损距离上限**：止损距离超过 `10×ATR14`（按保本参考周期，ATR 不可用时跳过并告警）视为无效保护，拒绝开仓，避免名义上有止损、实际等于裸奔。
- **盈亏比地板（代码强制）**：以现价为入场参考计算 `(止盈−现价)/(现价−止损)`，低于风控面板「最小风险回报比」→ **拒绝开仓**（单决策拒绝，本批其他决策照常执行）。该阈值为入口过滤器而非目标：止盈应放在真实结构位，不够盈亏比宁可放弃或把止损移到失效位，禁止硬拽止盈凑数。
- **止盈可选**：未提供止盈可正常开仓；若提供则方向必须正确，否则拒绝开仓。
- **保护失败兜底**：止损或止盈在交易所下单失败（`SetStopLossClosePosition` 等）时，立即平掉刚开的仓位，并校验交易所已无残留持仓、清理遗留挂单（重试 3 次）。

#### 4. 持仓保护调整（移动止损止盈）

AI 决策新增 `update_stop_loss` 动作：对已持仓标的移动止损（可同时移动止盈）。

- **只降风险**：多单止损只能上移、空单止损只能下移；止损必须始终位于现价正确一侧。
- **换单语义**：先撤销旧单、再挂新单；挂新失败会重试，仍失败则先尝试恢复旧止损，最后兜底按「开仓保护」策略紧急平仓（不留裸仓）。若仓位本就没有止损单，则直接补挂。
- **止盈可选**：与止损在同一条决策中携带；止盈换单失败不影响止损，也不会触发紧急平仓。
- **可见性**：AI 提示词中显示每个持仓的当前 SL/TP 价格；若当前止损价读取失败，该动作整体拒绝（fail-closed，不做任何改动）。
- 受 AI 决策周期约束（每周期检查一次）；不参与交易节流与最短持仓判定。

#### 4.1 自动推保本守卫与 ATR 吊灯移动止损（Auto Breakeven + Chandelier Exit）

除 AI 主动改单外，系统在开仓后由 Go 层后台守卫自动推进交易所止损，不依赖 AI 轮询：

- **自动推保本（新策略默认开启）**：
  - 开仓后登记守卫，后台每 **4 秒**通过 REST 轮询现价（`GetMarketPrice` 最新成交价）；触发距离取 `min(BreakevenR × 初始风险, BreakevenAtrMult × ATR14)`（默认 `R=0.8`、`ATR×1.5`、周期 `5m`，任一乘数为 0 表示关闭对应分量）。
  - 到达触发价后，将交易所止损推到保本价（入场价 ±0.15% 缓冲，触发价与保本价之间额外保留 0.05% 安全垫，防止 tick 四舍五入倒挂）。
  - **交易所挂单是唯一事实基准**：改单前查询交易所当前活跃止损单，若已等于或优于保本价则直接标记完成跳过，绝不反向拉回；只允许单向收紧，失败带退避重试 3 次并明确告警，失败时恢复旧止损；平仓后清理残留保护单。
  - **全交易所 tick 精度收口（方向感知）**：保本价与 ATR 候选价统一按各所权威价格网格对齐（Binance `PRICE_FILTER.tickSize`、OKX `tickSz`、Gate `OrderPriceRound`、Bitget `pricePlace/priceEndStep`、Hyperliquid 有效数字规则），**多头止损向上取、空头止损向下取**——普通四舍五入会放松风控，方向感知对齐只收紧不放宽；撤旧单前先预对齐，杜绝"撤旧单 → 新单精度被拒 → 恢复单也被拒"的裸奔窗口。
  - **确定性精度拒单（如 Binance `-1111`）不永久熔断**：首次拒单先强制刷新该 symbol 规则缓存并按新网格重对齐、立即自愈重试一次；仍失败则按 **5m → 10m → 20m → 30m** 指数退避，成功后计数清零，无需重启即可恢复自动保本。退避期间 peak/ATR 追踪照常更新，恢复时不会拿旧峰值算出松止损；拿不到权威 tick 时 **fail-closed 直接报错**，绝不使用 `0.01` 之类的静默默认值（BTC tick 为 0.1，默认值本身就是雷）。
  - 重启后从交易所持仓与挂单恢复守卫；若止损已在保本位，直接标记完成并用当前价初始化峰值。
- **ATR 吊灯移动止损（默认关闭，仅保本完成后生效）**：
  - 公式：多单 `peakPrice − mult × ATR14`，空单 `peakPrice + mult × ATR14`（`peakPrice` 为持仓以来最高/最低价）；默认倍数 `2.5`、参考周期 `1h`（周期必须来自策略已选 K 线，否则回退到已选最小周期）。
  - **单向棘轮 + 最小步长防抖**：多单仅允许候选价高于交易所当前止损，空单仅允许低于当前止损；变动幅度需达到 `max(0.2% × 现价, 0.15 × ATR)` 才发请求，避免震荡行情频繁改单。
  - ATR 缓存 15 分钟且拉取不持锁；改单前二次读取交易所挂单校验棘轮（AI 若已手动推高止损则自动让路）；检测到原生追踪委托存在时跳过本轮，避免双重止损冲突；失败重试 3 次并恢复旧止损。
  - UI 位于策略风控「ATR 移动止损」卡片，依赖「自动推保本」开启，保本关闭时置灰禁用。
- **代码层原生追踪委托能力保留**（`SetTrailingStop` / `GetTrailingStop`），但系统提示词不再向 AI 暴露 `activation_price` / `callback_ratio` 参数，避免模型自行塞入未经策略授权的追踪单；当前盈利段管理以 ATR 吊灯为主。

#### 5. 策略热重载

每个交易周期从数据库读取策略配置，检测到变更即重建策略引擎，**修改策略提示词/风控后无需重启服务**。注意区分：交易员级参数（模型、轮询间隔等）需先停止交易员再编辑保存并重启实例生效。

#### 6. AI 模型备用链（Fallback）

每个交易员可单独配置一个**备用模型**（交易员配置弹窗 → 「备用模型（可选）」，默认不启用）。主模型调用失败时由备用模型接管，避免"一次调用失败 = 整个周期没有决策"。

- **分流规则**：按失败的**耗时**判断，而不是按错误类型 —— 快速失败（< 30 秒，连接错误 / 429 / 5xx）先对同一模型重试 1 次；慢速失败（超时，约 180 秒）说明供应商侧已退化，直接切换备用模型。
- **空回复也算失败（有条件例外）**：HTTP 200 但正文为空（推理型模型把正文放进 `reasoning_content`，或端点在长等待后返回空）默认没有可执行的决策，因此与调用失败走完全相同的路径 —— 快失败先重试、慢失败切备用；备用也拿不到可用决策时，本周期进入安全等待，决策记录标记为**失败**（`success=0`），不会伪装成"成功"。
- **例外（带 `<decision>` 才采纳）**：`reasoning_content` 里确实含 `<decision>` 块时直接取用（推理模型把整段决策写进该字段的情形）；必须带标签才采纳 —— 否则只复述了提示词里格式示例的思维链会被误当成真实决策，也会让这种"无 JSON"的回复被判定为可用而跳过备用模型。
- **预算约束**：单次 HTTP 超时 180s，主备最坏情况 = 180s + 180s = 360s。因此**客户端内部重试已关闭**（统一 `WithMaxRetries(1)`），重试决策由 `trader/auto_trader.go` 的 `requestDecision()` 独占 —— 否则两层重试叠加会放大最坏耗时。主循环串行执行（见第 21 节动态间隔），一轮调用耗时长只会顺延下一轮，不会发生周期重入。
- **无备用模型时**：行为与改造前一致（慢失败仍重试 1 次），只是重试的位置从客户端移到了调用处。
- **配置来源**：备用模型的 Key / URL / 模型名取自 `ai_models` 表（与主模型同一套映射），下拉里选一个即可，无需重复填写凭证。
- **归因**：每次决策在 `decision_records.ai_model_used` 记录**实际产出决策的模型**，日志中也有 `⚠️ switching to fallback model` / `✅ Decision produced by fallback model`，并显示在决策详情「💭 AI思维链分析」标题旁（模型名非空时），便于日后对比主备模型的决策质量。
- **注意事项**：备用模型必须能输出相同格式（`<reasoning>` + `<decision>` JSON）；不建议主备使用同一家供应商（同一故障域，等于没有备用）。
- **思考型模型预算**：客户端全局固定 `reasoning_effort=medium`（接口不支持时自动去掉该参数重试）；`docker-compose.yml` 硬编码 `AI_MAX_TOKENS=16000`（优先于 `.env`），避免 DeepSeek 等思考型模型把 `max_tokens` 烧在 `reasoning_content` 上导致正文截断为空。响应日志记录 `finish_reason` 与 token 用量便于区分截断和异常。

#### 7. 持仓认知连续性（Agent Memory / 开仓逻辑与轮询状态追踪）

大模型原生是无状态的，在跨周期（持仓数小时至数十小时）交易中容易出现“认知断层”（如上一轮判定缩量回踩支撑继续持有，下一轮却因无关微小杂波草率平仓）。本项目采用轻量双轨认知锚点设计，彻底规避了传统多轮历史会话带来的 Token 暴增与注意力分散：

- **开仓固定锚点（`thesis` / `📌 [Entry reason]`）**：
  - 开仓（`open_long` / `open_short`）时，AI 必须输出一句话驱动理由（≤60字），指明特定的技术形态、关键支撑阻力或多空催化剂。
  - **杜绝负面预设（Negative Priming）**：不强加选择题，且**严禁前置要求写失败/离场条件**，防止模型在后续推演中过度聚焦提前止损条件而草草割肉。
  - **终生固定**：开仓成功后固化为该持仓不可篡改的初始初心锚点，伴随其整个生命周期。
- **轮询动态滚动（`status_note` / `⏱ [Last cycle]`）**：
  - 持仓观望（`hold`）或调整止损（`update_stop_loss`）时，AI 必须用自然语言简述当前的盘面演化进展及下一步盯防/失效边界（≤150字）。
  - **每轮覆盖**：系统每轮以最新一轮的推演结论覆盖旧记录，始终保持极简。
- **User Prompt 动态注入与注意力对齐**：
  - 两条记录动态渲染在 User Prompt 的 `## Current Positions` 该仓位数据行正下方、紧邻该币种的多周期行情数据；每个持仓仅多这两行短文本（字符上限合计 210：`thesis` ≤60 + `status_note` ≤150；实际 Token 数随语言与分词器变化，中文 Token 密度通常高于英文），注意力天然高度集中。
- **风控与生命周期防护**：
  - **拦截不残留**：若开仓决策被代码硬风控（如 15 分钟冷却、保证金超限等）拦截未实际成交，该开仓理由直接作废，不污染持仓记忆。
  - **平仓与删除连坐**：平仓（止损/止盈/手动）后自动销毁内存条目；删除交易员时，SQLite 底层 `decision_records` 级联物理删除，绝不留存孤儿记忆。
  - **跨重启自愈（DB 回溯）**：若服务或交易员实例重启，系统扫描持仓时若发现内存缺失理由，自动从本地 SQLite 历史中秒级回溯找回，确保跨重启认知不丢失。

#### 8. 最近平仓透传与全向冷静期联防（Recent Closed Positions & Cooldown Safeguard）

为平衡大模型的盘面反思能力与防止盲目追单，系统对平仓历史进行了高信噪比提炼与软硬协同联防：

- **精炼透传最近 5 笔平仓记录（Micro Context）**：
  - User Prompt 动态渲染 `## Recent Closed Positions (Last 5)`，仅包含必要的核心事实：标的、方向、开仓价与出场价、盈亏金额与百分比、平仓原因、开仓距今（`Opened: Xm ago`）、实际持仓时长（`Held: Xm`）及平仓距今（`Closed: Xm ago`）。
  - **杜绝冗长历史包袱**：不向 AI 塞入长篇累赘的全局历史胜率或夏普报表，仅提供最近 5 笔微观战局，辅助 AI 识别市场突变（如若连续止损，提示词指引其进行 Trade Reflection，避免在刚止损标的上盲目报复性开仓）。
- **`[🚨 COOLDOWN]` 标签与软硬双重联防**：
  - 若某标的处于平仓冷静期内，该记录末尾自动追加醒目警告标签：`[🚨 COOLDOWN: Xm remaining - DO NOT TRADE]`。
  - AI 指引中明确要求遵守冷却期约束，配合后端 Go 代码的物理全向阻断，形成“模型理解遵守 + 代码底层闸门”的双重闭环。
- **Web UI 最大回撤（Max Drawdown）计算精准化**：
  - 修复底层 `calculateMaxDrawdownFromPnls` 原本写死 `10000.0` 初始资产的缺陷（此前小账户如 ~100 USDT 发生 2~3 USDT 真实回撤时，回撤率被除以 10000 稀释至 0.029%，UI 格式化后直接显示为错误的 `最大回撤: 0.0%`）。
  - 改造为动态查询交易员数据库中的真实 `initial_balance`，确保 Web UI 仪表盘的历史绩效指标（最大回撤、夏普比率、盈利因子）真实可信。

#### 9. 云端自动构建与轻量生产部署（GitHub Actions & GHCR）

针对 4C4G 等轻量云服务器在本地编译 Go/CGO（SQLite 驱动 `mattn/go-sqlite3` 依赖 CGO/gcc）和 Vite + React 前端时可能出现的 CPU 满载、内存耗尽或频繁走 Swap 卡死问题，系统接入了 GitHub Actions 自动化 CI/CD 工作流：

- **自动化云端打包**：推送到 `merged` 或 `main` 分支时，由 GitHub 免费高性能云端服务器自动触发 Docker Buildx 多阶段编译（`web-builder` 阶段构建前端静态资源，`backend-builder` 阶段编译 Go 二进制，运行时合并为**单容器镜像**，由 Go 同时托管 API 与 `web/dist`）。
- **构建层级缓存（GHA Cache）**：配置了云端构建缓存（`cache-from: type=gha`），自动缓存 Go 模块/CGO 构建层与 npm 前端依赖，后续更新通常仅需 1~2 分钟。
- **发布至 GitHub 官方容器源（GHCR）**：编译完成的精简镜像自动推送到 `ghcr.io/<owner>/bunny-trade:latest`，并额外打 `:<commit-sha>` 不可变标签便于回滚定位。
- **生产环境零负载秒级拉取**：生产服务器彻底告别本地编译，只需 `docker compose pull && docker compose up -d` 即可在几秒钟内完成无感平滑升级与启动。

#### 10. 订单流微观盘口分析（Order Flow / Bar Delta，已收盘 + 实时拆分）

传统技术指标（EMA/MACD/RSI）受限于价格平滑滞后性，难以捕捉资金进攻真伪与突破有效性。系统新增了轻量级订单流分析，并对**已收盘**与**正在走（Forming）** K 线做了严格拆分：

- **确认与预警分离**：
  - `1h_closed_delta`（及 `ratio`）：最新一根**已收盘** 1 小时 K 线的主动买卖净差额（USDT 计价）及其占总成交额比例。
  - `1h_forming_delta (elapsed X%)`：当前正在走的 1 小时 K 线实时净差额与周期进度百分比（用于盘中突发异动预警，不污染收盘确认）。
  - `15m_closed_delta_3bar`：最近 3 根**已收盘** 15 分钟 K 线的 Delta 演变序列（按时间正序排列 `[bar[t-3], bar[t-2], bar[t-1]]`）。
  - `15m_forming_delta (elapsed X%)`：当前正在走的 15 分钟 K 线实时净差额与进度百分比。
- **跨交易所补齐**：币安直接从已拉取的 K 线原生提取 `TakerBuyQuoteVolume`；OKX / Gate 等公开 K 线不含主动买入量字段的交易所，自动向币安请求 `1h`（2 根）与 `15m`（4 根）K 线补算（币安未上市标的负向缓存跳过）。
- **全链路贯通**：策略工作台技术指标面板提供独立开关（`enable_order_flow`），并在底层 `DataDictionary` 中配备中英双语释义。

#### 11. 统一交易杠杆与单币持仓上限风控联动

解决此前多处配置分散、山寨与主流币杠杆割裂以及提示词与实际下单杠杆脱节的问题：

- **统一最大杠杆（1~125X）**：风控面板支持 1~125X 自由平滑调节，开仓前由代码统一向交易所发起设置杠杆（`EnsureLeverage`），提示词硬约束区同步透传，杜绝“设置了杠杆但交易所未调整”或“AI 虚构超额杠杆”。
- **风控参数互锁（Clamping）**：单币名义持仓上限倍数（`max_single_position_value_ratio`）与最大交易杠杆强制联动；UI 滑动条自动限制，杜绝单币持仓倍数大于最大交易杠杆的数学倒挂矛盾。
- **动态名义限额透传**：系统在生成 Prompt 硬约束时，根据账户实时总净值（Equity）自动计算并注入各币种单笔最大允许名义价值（USDT），降低 AI 的数学换算心智负担，并在后端代码层执行严格的超额拦截。

#### 12. 通用大模型配置架构（BYOK / OpenAI 兼容协议与 8 槽位平铺）

彻底解除对官方云端服务和特定 AI 供应商的死板绑定，全面拥抱标准的 OpenAI 兼容协议（POST `/chat/completions`）：

- **通用化解耦**：内置 **DeepSeek / OpenAI / Claude / Qwen / Kimi / MiniMax / Gemini / Grok** 预设，也支持本地 Ollama / vLLM 或第三方聚合中转（OneAPI / NewAPI / OpenRouter）等任意 OpenAI 兼容端点。
- **8 槽位平铺架构（Slot 1~8）**：提供 8 个平铺的模型配置插槽，每个插槽支持自定义显示别名（Alias）、API Key、Base URL 与 Model Name，并预置主流模型一键填充模板（OpenAI 兼容客户端实现已收口为表驱动的 `mcp/openai_compat.go`，Claude 独立保留 `mcp/claude_client.go`）。
- **交易员灵活指派**：创建与配置交易员时，主模型与备用模型均平铺展示自定义名称与槽位，单选直达，告别繁琐下拉与多层弹窗。

#### 13. 仪表盘持仓保护价（TP/SL 紧凑合并列）与极简工业化重构

- **持仓实时保护价可视化**：在交易员监控看板的「当前持仓」列表中，将原有分散冗余的止盈价、止损价等多列重构为紧凑的「保护价（止盈/止损）」合并列。绿色直观显示实时止盈价（TP）、红色显示实时止损价（SL），无配置显示极简短横线 `-`，在有限屏幕空间内对持仓风控状态一目了然。
- **MiMo 风格浅色单色界面**：全局采用冷调浅灰背景（`#F4F5F6`）、白卡片、墨黑文字的瑞士极简配色；交易仪表盘顶部信息栏内嵌淡灰色波浪 + 同心圆装饰曲线，曲线严格裁切在顶部信息栏内部（`overflow-hidden`），不铺满页面主体。交易红绿仅用于盈亏语义色，不进入 UI 装饰。

#### 14. K 线多模态呈现体系（完整 / 精简 / 量化模式 · 宏观骨架提炼 + 微观决胜形态）

大模型面对数十根原始 K 线的数字矩阵与长达 30 个连续浮点数的指标数组时，极易陷入严重的“数字噪声迷失”（Lost in the Middle）与注意力稀释，且每轮决策需吞吐大量 Token，导致推理耗时被拉长至 15~25 秒。系统提供了**非破坏性的三档 K 线呈现模式**（可在策略工作室技术指标市场数据中自由切换）：

- **完整 K 线（Full Mode）**：传递所选周期的全量原始 K 线数据矩阵（50~100 根），适合需要长序列原始历史做全局推演的模型。
- **精简 K 线（Compact Mode，5 根表格）**：
  - 提炼该周期的价格区间 `Range (N bars): [Low ~ High]` 与客观数学分位 `Position in Range: xx.x%`；
  - 仅输出**最后 5 根微观 K 线**的 `Time,O,H,L,C,V` 表格，缩减 ~75% Token；
  - **量能基准行 `Volume vs avg (N bars, last closed)`**：最后一根**已收盘** K 线的 USDT 成交额（`Volume × Close`）除以最近 N 根已收盘 K 线成交额均值（`N = min(已收盘根数, 20)`，不足 20 按实际根数标注），与 `V(USDT)` 列同口径；forming 半截量不参与比值，AI 据此判断当前量放在更大窗口里是否异常放量。
- **量化 K 线（Quant Mode，3 根已收盘微观特征 + Forming 实时预警 · 强烈推荐）**：
  - **彻底消灭数字表格**：完全剔除 `Time,O,H,L,C,V` 浮点数矩阵，由后端代码原生计算最近 3 根**已收盘** K 线（`bar[t-3] ~ bar[t-1]`）的纯客观物理与几何特征（3-bar Range 振幅跨度、均量比 `Volume: Xx avg (closed bars only)`、实体涨跌幅 `%`、上下影线比例 `Upper/Lower Wick %`）；
  - **统一量比口径与拆分 Forming Bar**：分子与 20 根均量分母全部只统计已收盘 K 线，杜绝刚开盘前几秒产生 `0.05x` 假缩量；当前正在走的 K 线单独拆为末行 `forming bar (HH:MM, elapsed X%): +Y.YY% | Upper Wick / Lower Wick | Volume so far: Z.ZZx`，让 `1h/4h` 盘中长插针与突发放量依然可见；
  - **根除大模型算术内耗与近因偏见**：与 `15m_closed_delta_3bar` 严格 1:1 时空对齐，同时保留宏观 `Range`、`Position in Range` 与 `ATR14`；
- **指标整齐对齐（Aligned Indicators）**：
  - `EMA20` / `EMA50` 保持 **8 个已收盘关键点**（与 `bar[t-1]` 收盘结构严格对齐；实时值由顶部 `current_ema20` 提供）；
  - `MACD` 与 `RSI7 / RSI14` 数组对齐收缩为 **最后 5 个点**（一眼识破动能衰竭与背离）；
  - `BOLL` 紧凑收缩为当前轨位 `Upper / Middle / Lower`（直接对比现价是否触轨破位）；
  - `ATR14` 与 `订单流 (Order Flow)` 完整保留。
- **平滑非破坏性**：策略工作台提供 `[ 完整 K 线 ]`、`[ 精简 K 线 ]` 与 `[ 量化 K 线 (3根特征) ]` 胶囊式平铺切换，老策略默认 100% 兼容平滑过渡。

#### 15. 提示词数据字段约定与系统级 Prompt 精简（Key Data Conventions & 自主仓位边界）

系统对 System Prompt 做了高信噪比精简与去重，在降低固定 Token 开销的同时消除前后矛盾（不修改 `<User_Strategy>` 内容）：

- **核心口径常驻 + 按需动态拼接**：`kernel/schema.go` 仅常驻保留 `Order Flow`、`Spot vs Perp`、`Liq Flow`、`Liquidation Map`、`current_ema20`、`OI`、`Funding / Cross-Exchange`、`1D Context`、`Volume Profile / RV` 等核心口径；`Options, Deribit`、`Macro Calendar`、`Quarterly Basis`、`BN-only sampled` 由 `SchemaFeatures` 根据当轮快照是否实际包含对应数据动态拼接，无数据时不输出。
- **已移除冗余/过期内容**：整块删除 `<Available_Market_Indicators>`（仅复述快照字段）；删除不言自明的 `量比 (Volume x)`、`closed / forming`、`Entry reason / Last cycle` 条目；删除 `Field_Descriptions` 中 `add_*` / `reduce_*` 的 `status_note recommended` 重复描述（统一保留底部 `status_note (required on hold / update_stop_loss / add_* / reduce_*)`）、旧例子解释行与冗长方向匹配警告；`Re-entry Cooldown` 禁用时不输出无效行，独立 `<Position_Sizing_Guidance>` 区块合并入 `<Code_Enforced>`。
- **移除硬编码信心仓位比例**：System Prompt 不再硬编码“高信心用最大仓位的 80–100%”，只声明 `[Min Position Size, Position Value Limit]` 硬边界，由 AI 结合用户策略自行决定仓位大小；同时放开并兼容全观望输出 `[{"symbol": "ALL", "action": "wait"}]` 与空数组 `[]`。
- **100% 完整保留交易输出规范**：XML 标签（`<reasoning>` / `<decision>`）、JSON 决策格式规范、动作语义与字段要求完全独立且完好无损。原生追踪委托参数（`activation_price` / `callback_ratio`）不再出现在提示词示例与 Schema 中。

#### 16. 24H 清算图集成（24H Liquidation Map / 全网清算热力与大额磁吸池）

传统 K 线与指标仅反映历史价格与成交量，无法洞察衍生品市场中蓄势待发的杠杆踩踏与流动性空洞。系统深度集成了 ByKaranteli 全网多交易所（Multi-Exchange）聚合的 24 小时清算图数据：

- **全网多所聚合（Multi-Venue）**：数据源覆盖币安、Bybit、OKX 等主流头部衍生品交易场所，综合未平仓合约（OI）、实时强平事件与订单薄深度，反映全网维度的宏观筹码与爆仓脆弱点。
- **纯粹客观的数据抽象（极简信噪比，~40 Token）**：严格剔除前端热力图无用像素网格与第三方主观文字评论，向 AI 仅输出纯粹、客观的事实坐标：
  - `Total Volume`：全网多空 24H 强平总量估算对比（`Long vs Short`）。
  - `Nearest Bands`（微观防插针边界）：距离现价最近的上下方第一道清算密集带与距离百分比（0.2%~0.6%），辅助 AI 洞察短线假突破与做市商猎取流动性（Liquidity Hunt）的插针敏感区。
  - `Largest Pools`（宏观流动性磁吸池）：全网单点爆仓量最大、最集中的空头与多头强平价格阶梯（如 `85,456 (+3.15%, ~$142.2M)`），指示潜在的巨额流动性引力与趋势高潮终点。
- **生产级内存缓存与额度保护**：
  - 内置带读写锁的线程安全内存缓存（TTL 10 分钟），正反向缓存结合（自动阻断不支持标的的重复 400 查询），与常规交易轮询节奏匹配，**每月 API 消耗远低于免费版 15,000 次上限**。
  - 8 秒弹性超时与降级容错，网络或外部 API 异常绝不阻塞交易引擎核心决策。
- **全链路 UI 配置与双通道支持**：
  - 策略工坊（Strategy Studio）技术指标面板提供独立开关 `[加入清算图 (24H Liquidation Map)]`；
  - 勾选后展开 API Key 输入框（支持明文/密文切换与配额提示），支持策略专属 Key 与系统环境变量（`BYKARANTELI_API_KEY`）双通道自动回退。

> 💡 **详细说明**：关于 ByKaranteli 平台的完整功能全貌（逐笔强平流、现货 ETF 净申购、期权 Max Pain、官方 MCP Server 等）、免费 Key 申请与架构设计，请参阅专题文档：[docs/BYKARANTELI.md](docs/BYKARANTELI.md)。

#### 17. 统一大盘与宏观风向总览（Market Context：BTC 4h + QQQ/DXY + ETF 与宏观日历）

将所有跨品种全局背景收口在 User Prompt 顶部的统一 `Market Context:` 区块（未开启或无活跃数据时自动精简隐藏），为合约短波段提供“大盘水位与风险偏好”坐标：

- **BTC 基准行 (`BTC Benchmark`)**：输出 BTC 现价与 `24h` 涨跌幅、`1h` / `4h` 涨跌幅，`EMA20 (4h)` 价位、偏离度与斜率（`slope↑/→/↓`），`MACD (4h)` 及方向状态（`expanding↑` / `shrinking↑` 等），以及 `RSI (4h)`；优先读取 `4h` 周期，未开启 `4h` 时自动回退到主周期。
- **传统市场风险偏好 (`Macro Risk`)**：并发接入 Yahoo Finance 公开接口（免 Key）实时拉取 **纳指 ETF `QQQ`（1d + 1h + 美股交易时段标签 `[US Regular]` / `[US Pre]` / `[US After]`）**、**美元指数 `DXY`（1d）**、**`VIX`** 与 **`US10Y`**：
  - 全局 **5 分钟内存缓存**（失败静默退避 1 分钟，绝不阻塞主交易）；扩展时段自动取最新 K 线价格替代冻结的常规收盘价；
  - **休市自动隐藏/标注**：基于 `currentTradingPeriod` 自动识别周末或美国法定节假日，`QQQ` 非活跃时段不渲染，`VIX`/`US10Y` 等休市时标注 `[closed]`；与 `BTC Benchmark` 开关联动，无需额外 UI 开关。
- **加密轮动 (`Crypto Rotation`)**：同步输出 `BTC.D`（附 24h 变化，单位为百分点 `pp`）与 `ETH/BTC`（附 24h 涨跌幅）。
- **现货 ETF 净申赎与宏观日历 (`Spot ETF Net Flow` & `Macro Calendar`)**：复用 ByKaranteli 开关与 Key（30 分钟全局缓存）：
  - ETF 净流量按真实字段 `latest_finalized.net_inflow_usd` 解析，净流量为 `$0` 的币种省略；前一日值从 `last_30_days` 回溯（跳过当日）并以 `(prev: ±$xx.xM)` 附注，方便对比趋势；
  - 宏观日历按真实字段 `event_time` / `kind` / `label` 与 `next_meeting` 解析，过滤历史记录、不再限制仅未来 30 天，按时间排序保留最近 3 个未来事件；`cpi`/`nfp` 的 `next_release` 为 `null` 时安全跳过，无数据自然省略。

#### 18. 每币种常驻日线坐标（1D Context，刻意不给 1D ATR）

每个候选币种与持仓在 `Additional data` 首行默认注入一行 `1D Context`（不受技术指标 K 线勾选限制；若已勾选 `1d` 则直接复用不重复请求）：

- **区间定位与破位识别**：基于 200 根已收盘日线计算 `Range(30d) [Low ~ High]` 与实时位置 `pos %`；盘中突破不截断，直接标出 `(pos -3%, new 30d low)` 或 `(pos 104%, new 30d high)`；刻意不输出 `1D ATR`，防止日内止损被日线波动率拉宽。
- **日线双均线与平盘死区斜率**：输出已收盘 `EMA20`（3 日变化率）/ `EMA50`（5 日变化率）现价偏离度及斜率方向（`|变化率| < 0.3%` 标 `slope→`）；支持新币 4 档平滑降级（`<3d` 隐藏 / `3~19d` 仅区间 / `20~49d` 补 EMA20 / `>=50d` 完整）。
- **UTC 日线对齐与缓存**：OKX `1d` 对齐 `1Dutc`；按 `(exchange, symbol)` 缓存并在日线收盘换日时整段重拉失效（上限 1 小时 TTL）。

#### 19. Deribit 期权结构与波动率曲面（仅 BTC / ETH，免 API Key）

在持仓/候选币种的 `Additional data` 中并发注入 Deribit 公开全链期权数据（**5 分钟内存缓存** + 1 分钟错误退避，仅对 `BTC` / `ETH` 生效，山寨币自动省略）：

- **双层到期结构 (`Front Expiry` & `Next Major`)**：独立计算最近主力周五到期日与之后 OI 规模最大到期日的 `MaxPain`，以及最大 `CallWall` / `PutWall`（附带同侧总 OI 分母与占比，如 `12.0k/30.0k, 40%`）。
- **波动率与偏度 (`Vol & Skew`)**：基于 Black-76 计算 `ATM IV` 与 `25d RR`（`Call 25d IV - Put 25d IV`，直接标注两翼实值），并结合 Deribit 公开 `DVOL` 90 日历史（分位与 7d 百分点变化）及 `DVOL/DeribitHV`（标注 Deribit 原生历史波动率分母）。
- **估算 Gamma 敞口 (`Est. GEX`, dealer-assumption)**：标注快照 `as of HH:MM UTC`、做市商假设下净 GEX、±20% 扫描 `Flip` 价位、Top 2 `Gamma Peaks` 及 `0-1DTE` 绝对 Gamma 占比。
- **零额外 UI 开关**：复用策略面板 `[BTC 大盘风向标 & BTC/ETH 期权]` 开关。

#### 20. 交易标的模式与做空推荐池（Short Pool）

在策略工作台「交易标的」模块提供三档标的来源模式，取代单一静态列表：

- **三档模式切换**：
  - `固定交易对 (static)`：仅交易手动配置的固定列表。
  - `做空推荐 (short_pool)`：仅从后台每小时扫描的币安永续做空雷达池选取候选标的（**不做多**；**做多池：未有灵感，请等更新**）。
  - `混合交易对 (mixed)`：保留手动固定交易对，并将做空推荐池按优先级叠加补位（重复标的自动合并标签与做空信号元数据）。
- **后台无上限 + UI 暴露上限 + 持仓无条件占名额**：
  - 后台内存池保存近 **12 小时**滚动窗口内全部命中标的（不设数量上限，Web UI 通过 `GET /api/short-pool` 与 `POST /api/short-pool/refresh` 可直接查看完整池子）；
  - UI 可配置暴露给 AI 的上限数量 `short_pool_limit`（默认 `5`，范围 `1~20`）；
  - **已持仓标的无条件占用名额**：剩余做空池补位名额 = `max(0, short_pool_limit - 当前持仓数)`；即便池子本轮为空，只要账户存在活跃持仓，交易周期仍照常执行持仓管理与风控（不跳过）。
- **每小时整点扫描（`HH:01 UTC`）+ 180 天 `4h → 48h` Meta-LGBM 打分与 `FundGuard`**：
  - 服务启动后立即异步预热，随后每小时整点过 1 分钟触发（`market/short_pool.go`），拉取已收盘 `4h` K 线并实时刷新现价与降权状态，豁免短线山寨币的 `$15M OI` 门槛限制。
  - **纯 ML Meta-Labeling 选币（`ML逼空衰竭 meta_squeeze_short`）**：基于近 **180 天**全市场币安永续数据训练（目标：48h 内先达 `+12% TP / -5% SL` 且扣除双向 `0.15%` 手续费与逐小时资金费率后净收益 `> 0`）；先通过宽负费率逼空漏斗（24h 相对 BTC `>= +5%`、已结算资金费率 `<= -0.01%`、4h 跌 `<= -0.5%`）并启用 **`FundGuard`** 剔除极端 1 小时结算负费率（`funding_interval_h == 1 && funding_rate <= -0.20%`，避免高额资费磨损），再并发计算 **27 维**严格因果特征（4h Base-18 价格/费率/溢价/OI/现合约比 + 7 维燃料衰竭特征如 `48h OI 回撤` / `48h 累计费率` / `费率回撤` / `结算周期与上限比` + 上市天数与 24h 溢价回撤），由内嵌于 Go 二进制的 **120 棵浅层 LightGBM 决策树（`market/meta_short_model.json`，`max_depth=2`，支持 `SHORT_POOL_MODEL_PATH` 环境变量覆盖、零 Python/CGO 运行时依赖）** 打分，仅保留通过 3 折 48h 净化 OOF `p85` 校准阈值（`>= 0.3013`）的标的并排序。
  - 触发后现价已下跌 `>= 6%` 的标的自动标为 `extended_drop` 并沉底降权防追空，喂给 AI 的标的行直接附带模型评分、触发时间、触发价、已跌幅度、现合约比与 24h 回撤等关键特征摘要。

#### 21. 持仓感知的动态轮询间隔（Position-Aware Dynamic Scan Interval）

固定轮询间隔在空仓时纯属烧 AI 调用，在持仓时又可能盯盘不够紧。系统将扫描间隔拆成两档，由每个交易员按自己的周期风格独立配置（交易员配置弹窗 →「交易参数」）：

- **两档间隔**：
  - **持仓时扫描间隔**（`scan_interval_minutes`，UI 限制 3~60 分钟，默认 3）：存在持仓时使用，决定 AI 移动止损、回撤止盈与持仓复盘的灵敏度。
  - **空仓时扫描间隔**（`idle_scan_interval_minutes`，UI 限制 1~120 分钟，默认 15）：无持仓时自动放慢，显著减少无意义的 AI 调用费用。
- **状态驱动，而非监听开/平仓指令**：每轮周期结束后以交易所真实持仓（`GetPositions()`）判定下一轮间隔。因此 AI 决策平仓、Web UI 手动平仓、交易所端止损/止盈成交后同步器补记、开仓保护失败触发的紧急平仓——四条平仓路径全部自动覆盖，不存在"事件漏监听导致状态位不翻转"的泄漏。
- **调度实现**：主循环由固定 `time.Ticker` 改为每轮结束后按状态 `Reset` 的 `time.Timer`；周期串行执行，一轮耗时再长也只顺延下一轮、不会重入；周期执行报错时保守采用持仓间隔（更快恢复风控响应）。每轮日志打印 `Next AI cycle in Xm0s (open_positions=true/false)` 便于核对实际切换。
- **配置生效与迁移**：与其他交易员配置一致，需先**停止交易员**再编辑保存，然后重新启动（运行中编辑按钮禁用）。SQLite 启动时自动为旧库添加 `idle_scan_interval_minutes` 列，存量交易员该值默认 15 分钟；**PostgreSQL 对已存在的 `traders` 表跳过 AutoMigrate，需手动执行** `ALTER TABLE traders ADD COLUMN idle_scan_interval_minutes INTEGER DEFAULT 15;`。
- **边界提醒**：该间隔只影响 AI 决策频率，**不影响挂在交易所端的止损/止盈条件单**——保命闸门始终在交易所侧；空仓间隔越大，开仓信号的最坏延迟越大（15 分钟档即最坏约 15 分钟才反应），跑短周期策略时应把空仓间隔一并调低。

### 数据与配置层

| 能力 | 说明 |
|---|---|
| 零付费依赖 | 无第三方付费数据源依赖，币种来源为自定义列表与基于币安原生公开接口的做空推荐池；K 线、资金费率与 OI **按交易所路由直连 Binance / OKX / Gate 原生公开接口**（`<exchange>:<symbol>` 缓存隔离），仅未上市或不支持周期回退 CoinAnk 免费中转 |
| 币种来源 | 支持 **`固定交易对` / `做空推荐` / `混合交易对`** 三档（含全局排除列表）；后台每小时按已收盘 `4h` K 线扫描全部币安永续合约（`12h` 滚动窗口不设上限 + `FundGuard`），UI 可配置暴露上限且**当前持仓无条件占名额**（做多池：未有灵感，请等更新） |
| BYOK | **通用 OpenAI 兼容协议接入**：提供 8 槽位平铺选择，支持自定义别名、BaseURL、Model Name 及 API Key，并附带主流厂商一键填充预设模板 |
| 多交易所 | 支持 **Binance、OKX、Gate、Bitget、Hyperliquid**（均已适配强制止损/止盈、精准撤单与合约精度/步长校验；其中 Binance、OKX、Gate 具备原生 K 线/费率/OI、Order Flow 补齐与水位线增量同步） |
| 自定义提示词 | **统一 Markdown 编辑器 + XML 作用域沙盒**：自由排版角色、入场、风控意图，支持纯 Markdown 或自定义 XML 标签；底层自动封装于 `<User_Strategy>` 沙盒内，与系统风控顶层严格隔离，支持热重载 |
| 订单流与现合约背离 | **Order Flow + Spot/Perp + 强平流**：已收盘 + Forming 实时拆分（含 `4h/24h` 闭盘 CVD）；非 `xyz` 标的并发对比币安现货 `1h/4h` K 线（基差%、现合约量比与买卖共识/背离标签，不拉高权重 `aggTrades`）；`1000000*` / `10000*` / `1000*` / `1M*` / `k*` 等带乘数永续合约自动对齐现货价格再算基差，`|basis| > 50%` 时判定口径异常并熔断跳过展示（`spot_vol` / `spot_delta` 本身为 USDT 成交额，不乘乘数）；后台常驻 Binance+OKX+Bybit(Top50) 三所强平 WS 流统计 `1h/4h/24h` 已发生强平（分钟级持久化至 `./data/liq_flow_state.json`，按覆盖集合显式标注 `BN+OKX+BYB` / `BN+OKX` / `BN-only sampled`） |
| 跨所费率与基差 | **Binance / Bybit / OKX 费率对照 + 季度年化基差**：多所上市自动渲染 `(2/3)` / `(3/3)` 费率差值（自动标注 `/4h`、`/1h` 异常结算周期，单所独占不重复输出），主流币附加币安交割合约基差与年化收益（5m 缓存） |
| 清算图分析 | **24H Liquidation Map (ByKaranteli)**：全网多所聚合清算热力，输出多空总量、Nearest 爆仓带、Largest 磁吸池，以及现价上下各最多 6 档显著带分布（含距现价%与同侧累计占比 `cum %`，自动剔除已穿破旧带） |
| 宏观风向 (`Market Context`) | **BTC 基准 + `QQQ`/`DXY`/`VIX`/`US10Y` + 加密轮动 + ETF/日历**：BTC 基准含 `24h` 涨跌幅、`EMA20 (4h)` 斜率与 `MACD (4h)` 方向状态；Yahoo 免费拉取 `QQQ`/`DXY`/`VIX`/`US10Y`（休市自动隐藏或标 `[closed]`）；同步拉取 `BTC.D`（含 24h `pp` 变化）与 `ETH/BTC`；ByKaranteli 提供现货 ETF 净流（零流量省略、附前一日值）与 FOMC/CPI/NFP 日历（最近 3 个未来事件） |
| 日线背景、VP 与波动率 | **1D Context + 30d Volume Profile + RV 期限结构**：已收盘日线算 `Range(30d)` 与 `EMA20`/`EMA50` 斜率；近 30 日 `1h` K 线近似构建 `POC / 70% VA / Top-3 HVN`（1h 缓存）；同步输出 `1d/7d/30d` 年化已实现波动率 `RV` 与 90 日分位 |
| K 线展示模式 | **完整 / 精简 (5根) / 量化 (3根已收盘特征 + Forming 行)**：非破坏性三段开关，量化模式严格区分已收盘与正在走的 K 线，杜绝刚开盘缩量误判 |
| 统一风控联动 | **统一杠杆（1~125X）与持仓倍数互锁**：滑动条自动 clamp 杜绝倒挂，提示词动态计算当前 USDT 名义持仓限额，后端硬核校验 |
| 匿名在线统计 | 零配置无感上报启动与每 24h 匿名活跃心跳（仅包含本地随机 `installation_id` 与系统架构 `os_arch`，**绝不上传任何密钥、余额、币种或交易记录**）；可通过环境变量 `DISABLE_TELEMETRY=true` 完全关闭 |
| 动态轮询间隔 | **持仓/空仓双档间隔**（交易员级配置，默认持仓 3 分钟 / 空仓 15 分钟），每轮按交易所真实持仓切换 Timer，详见第 21 节 |
| 主周期 vs 勾选周期 | **主周期**（策略配置的 `PrimaryTimeframe`，UI 中带 ★ 双击设置）决定 `current_price` / `current_ema20` / `current_macd` / `current_rsi7` 从哪份 K 线计算（提示词中已随字段标注周期，如 `current_ema20 (1h)`；顶部 `BTC Benchmark` 优先用 `4h`，未选 `4h` 时回退主周期）；**勾选周期**（`SelectedTimeframes`）决定提示词里铺开哪些 `=== X Timeframe ===` 数据块。二者独立 —— 改主周期不会改变周期块列表，反之亦然 |

> **Binance / OKX / Gate 均已完整支持**：三大主流交易所均具备原生行情/费率/OI、Order Flow 补齐以及基于水位线的**增量同步 + 分页**；Bitget 与 Hyperliquid 成交同步采用 24 小时窗口去重。

### 数据一致性

交易记录（持仓 / 订单 / 成交 / 决策 / 权益快照）均按**交易员 ID** 归属，相关规则：

- **交易员 ID 含创建时间戳**：交易员被删除后重建，会得到**全新的 ID**；旧 ID 下的历史记录不会归到新交易员名下。
- **删除级联**：删除交易员时，其名下全部交易记录一并删除。
- **启动清理**：服务启动时清理「所属交易员已不存在」的孤儿记录；`traders` 表为空时跳过（全新安装/异常读取时避免误删）。
- **同步器生命周期与代际防护**：`AutoTrader.Stop()` 采用非阻塞停机信号，并通过 `syncctl` 代际令牌（`StopIfGen`）严格绑定所属交易员实例，确保延迟退出的旧实例不会跨代误杀新实例的 `OrderSync`；`handleStartTrader` 在旧循环未退出前拒绝并发重启。
- **平仓原因归因（`close_reason`）**：`PositionBuilder` 平仓时通过 `ResolveCloseReason` 关联 `trader_orders` 的订单类型与动作，精准区分 `stop_loss` / `take_profit` / `ai_close` / `sync`，供 AI 复盘与冷静期风控使用。
- **同步起点（Binance / OKX / Gate）**：判据是**该交易所账户有无同步水位**——水位是 `trader_fills` 中该 `exchange_id` 的最后成交时间，**按账户而非按交易员**。
  - **有水位**（同一交易员重启）→ 从水位**增量续传**（OKX/Gate 均支持最多 500 笔分页续传），不会漏掉停机窗口；
  - **无水位**（该账户从未有成交，或旧交易员的 `trader_fills` 已被级联删除）→ **从当前时刻开始，不回拉历史**。
  - 因此「删掉旧交易员 → 新建」会得到干净的白纸；但**同一账户下并存多个交易员会共享水位**。
  > **约定**：一个交易所账户只挂一个交易员。删除交易员**不会平掉交易所持仓或撤销挂单**，删前请自行清理——否则该持仓之后成交时找不到开仓记录，不会生成历史仓位。
- **平仓记录的产生**：仓位历史读的是 `trader_positions` 中 `status=CLOSED` 的记录，而它**不是由平仓动作直接写入的** —— 任何来源的平仓（AI 决策 / Web UI 一键平仓 / 交易所止损止盈 / App 手动平仓）都靠订单同步器事后补记：
  - 同步器拉到平仓成交 → `PositionBuilder.handleClose` 匹配到对应 `OPEN` 记录 → 写入出场价 / 平仓时间 / 已实现盈亏并置为 `CLOSED`；
  - **匹配不到 `OPEN` 记录则直接跳过**（日志 `No matching open position …, skipping`），这笔平仓不会留下任何历史。
  - 因此平仓要进历史需同时满足三条：① 交易员处于**启动**状态（同步器只在启动时运行）；② 水位线早于该成交；③ 库中存在对应的 `OPEN` 记录（AI 开仓会主动写，同步器发现开仓成交也会补建）。
  - Web UI 的一键平仓对币安**跳过立即写库**（`Close order will be synced by OrderSync, skipping immediate record`），完全依赖上述链路 —— 交易员停着时点平仓，当时不会有记录。
  - **停止 ≠ 重建**：停止期间平仓，重新启动**同一交易员**会从水位线续传并补记；**删除重建**则水位线随 `trader_fills` 级联删除，该笔平仓永久无法追溯。
  > 交易所 trader 接口上仍保留 `GetClosedPnL`（各所已平仓 PnL 列表查询）实现，但当前**全仓库没有任何调用方**，不存在错过同步后的补记兜底 —— 平仓记录一旦错过上述三个条件就无法追溯。

### 提示词分层与 XML 作用域隔离机制（Prompt Sandboxing）

系统提示词采用先进的 **XML 语义容器树（Prompt Sandboxing）** 架构进行分层隔离，修改方式与生效方式完全不同：

| 层级 | 内容 | 修改方式 | 生效方式 |
|---|---|---|---|
| **`<User_Strategy>`（可编辑沙盒）** | 角色定义、入场标准、博弈框架、决策流程（支持纯 Markdown、自定义 XML 或混排） | Web UI 策略工作台或数据库 | 保存后热重载，下个交易周期生效 |
| **`<System_Risk_Constraints>` 等底层保障（不可编辑）** | 数据字典规范（`kernel/schema.go`）、根据实时净值与策略风控动态生成的 Hard Constraints（最大持仓数、单币持仓上限金额、统一最大杠杆、平仓冷静期、最低持仓约束）、技术指标清单及 JSON 输出 Schema | 仅能改源码 | 需重新构建容器（`docker compose up -d --build`） |

**运作机制与隔离优势**：

- **XML 语义沙盒隔离（Prompt Sandboxing）**：系统在组装 System Prompt 时，将用户策略完整封装在独立的 `<User_Strategy>` 容器内。无论用户使用 Markdown 标题（`#`、`##`）、自定义 XML 标签（如 `<System_Persona>`、`<Decision_Pipeline>`）还是自由文本，均被严格限制在策略沙盒域内，彻底杜绝了传统自然语言提示词中“用户策略标题与系统风控标题混淆同级”的层级塌陷问题。
- **顶层风控宪法级权威**：外层的 `<System_Risk_Constraints>`（含 `<Code_Enforced>` 与 `<AI_Guided>`）、`<Output_Protocol>` 高居独立的系统级节点，对模型形成不可动摇的最高优先级约束。
- **统一 Markdown 编辑**：Web UI 现已全面升级为统一的 Markdown 全文编辑器（`SystemPromptEditor`），支持自定义标题与自由排版，右上角提供「重置默认」按钮可一键恢复官方最佳实践模板。
- **平滑兼容旧策略**：若策略仍包含旧版 4 段式分段（`prompt_sections`）或个性化附加提示（`custom_prompt`），系统在加载时会自动拼接转换为完整 Markdown（`GetEffectiveSystemPrompt()`），修改保存后整体固化为单个 `system_prompt` 字段。
- **数据库优先**：新建策略时系统将当时默认模板写入数据库，此后策略仅读数据库副本。若修改代码中的默认模版，仅对**今后新建**的策略生效；已有策略需在 Web UI 中点击「重置默认」或手动编辑保存。

> **风控动态同步**：平仓冷静期与最低持仓限制均已统一由策略风控配置（`RiskControlConfig`）管理，代码节流与提示词硬约束（Hard Constraints）均动态跟随配置生成并支持热重载，无需手动维护两处硬编码。

### 提示词一致性检查清单（改动前必读）

同一个「事实」在本项目里通常存在于 **4 个地方**，改一处忘三处就会产生**静默不一致** —— 不报错、不崩溃，只让 AI 收到错误或缺失的信息，只能靠人恰好读到提示词才会发现（历史上已发生过三次：UI 标注「代码强制」但代码未强制、`Profit` 公式多乘一次杠杆、节流的 15 分钟规则未写进提示词）。

| 位置 | 例子 |
|---|---|
| 代码配置 / 常量 | `RiskControl.MaxMarginUsage = 0.9`；`RiskControl.EnableMinHold`（`store/strategy.go`） |
| 提示词文本 | `Max Total Margin Usage: ≤90% of equity`（`kernel/engine.go` 动态渲染）；节流动态渲染规则 |
| UI 文案 | 「最大保证金使用率（**代码强制**）」（`web/src/components/strategy/RiskControlEditor.tsx`） |
| 数据字段约定 | `kernel/schema.go` 的 `GetSchemaPrompt`（核心字段约定，随提示词发给 AI） |

**改这些地方时逐项对照检查**：

- 改**风控配置字段**（`store/strategy.go` 的 `RiskControlConfig`）→ 提示词是否按新字段渲染（`kernel/engine.go` 的 `BuildSystemPrompt`）；UI 文案是否仍准确，尤其「（代码强制）」四个字必须名副其实
- 改**节流 / 风控逻辑**（`trader/auto_trader_throttle.go`）→ 提示词动态渲染（`kernel/engine.go` 的 `BuildSystemPrompt`）与 UI 风控面板（`RiskControlEditor.tsx`）要保持三位一体同步
- 改**指标计算口径**（`market/data.go`）→ `GetSchemaPrompt` 里的约定描述要同步
- 改**数据字段语义** → 同时更新 `GetSchemaPrompt`，否则 AI 会按错的含义理解数据

---

## 架构概览（数据流）

```
数据源
  ├── Binance / OKX / Gate 原生公开接口 → 按交易员所在交易所直连 K 线、资金费率与 OI（<exchange>:<symbol> 隔离缓存）
  ├── 币安 1h/15m K 线 → 非币安交易所 Order Flow Bar Delta 补算（-1121 负向缓存跳过）
  └── CoinAnk 免费中转 → 未上市标的或不支持周期（如 Gate 3m）的 K 线兜底
              │
              ▼
        本地计算指标 & 已收盘/Forming 拆分
        EMA20/EMA50 · MACD · RSI7/14 · ATR14 · BOLL(20,2)
        已收盘量比 & 实体/上下影线 · Forming 实时预警 · Order Flow Delta
              │
              ▼
        AI Prompt 渲染（<Key_Data_Conventions> + <User_Strategy> + <System_Risk_Constraints>）→ BYOK LLM
              │
              ▼
  交易节流 → 保护校验 → 交易所下单 → 水位线增量同步（stop_loss / take_profit / ai_close）
              └── 后台保本守卫 → ATR 吊灯移动止损（4s 轮询改单，交易所挂单为唯一事实基准）
```

> **注意**：未走完 K 线在 Order Flow 与 Quant 模式下均会与已收盘 K 线严格拆分，避免刚开盘缩量造成误判。

---

## 已知问题

1. **支持交易所与行情/同步机制**
   现正式维护 **5 大交易所**：**Binance、OKX、Gate、Bitget、Hyperliquid**。行情优先直连原生公开接口，仅 Gate 不支持的 `3m` 周期及原生未上架标的回退 CoinAnk 免费中转；Bitget 与 Hyperliquid 的成交同步采用 24 小时窗口去重（Binance/OKX/Gate 为水位线增量同步）。

2. **止损挂单失败会触发“开仓即平仓”**
   开仓后若交易所侧 `SetStopLossClosePosition`（或对应交易所止损接口）因瞬时网络抖动失败，会立即紧急平掉刚开的仓位。若交易所止损接口持续不稳，可能出现“开→即平→再开”的反复，白交手续费与滑点。建议在止损接口可靠的环境使用；可关注日志中 `failed to set mandatory stop loss` 的出现频率。

3. **指标周期为内置固定默认参数（只读展示）**
   策略 UI 的技术指标卡片统一以**只读固定周期**展示后端实际口径：EMA（`20, 50`）、MACD（`12, 26, 9`）、RSI（`7, 14`）、ATR（`14`）、BOLL（`20, 2`）。

---

## 许可证

AGPL-3.0，继承自 nofx。详见 `LICENSE`。
