# ByKaranteli 衍生品与全网流动性数据平台全面指南

> **定位**：本文档旨在全面介绍 **ByKaranteli** 平台的底层架构、数据源优势、完整功能矩阵、API 规格以及在 **Bunny-Trade (NOFX)** 系统中的工程实践与未来扩展规划。

---

## 1. 平台概述与核心优势

**ByKaranteli**（官网：[bykaranteli.com](https://bykaranteli.com)）是一个专注于**加密货币衍生品、全网流动性分布、机构资金流向与另类数据（Alt-Data）**的高性能专业分析平台。

### 核心优势与特色
1. **全网多所聚合（Multi-Venue Aggregation）**  
   绝非单一交易所（如仅限币安或仅限 OKX）的局部视角，而是深度打通 Binance、Bybit、OKX、Gate、HTX、Hyperliquid、Kraken 等头部中心化与去中心化衍生品市场，提供全市场视角的流动性全貌。
2. **预测型模型与微观拟合（Modeled Liquidity Clusters）**  
   利用全网未平仓合约（OI）、逐笔真实强平事件、动态杠杆倍数分布（5x~125x）及多所订单薄深度，精确推演全网资金的潜在强平价格阶梯。
3. **极高开发者友好度（Developer-First）**  
   * **免费公共层（Free Tier）**：提供每月 **15,000 次**免费 API 调用配额，零门槛接入；
   * **按需付费（Pay-as-you-go via x402）**：高级接口支持链上小额支付（Solana / Base 上的 USDC），按调用次数计费，无死板月费订阅；
   * **AI 原生集成（MCP Server）**：官方维护基于 Model Context Protocol 的 `bykaranteli-mcp`，内置 67 个预制工具，直接赋能 Cursor、Claude、自研 Agent 实时查盘。

---

## 2. ByKaranteli 全功能矩阵解析

ByKaranteli 的核心能力涵盖以下五大业务板块：

```
                      ┌────────────────────────────────────────┐
                      │          ByKaranteli 数据生态          │
                      └──────────────────┬─────────────────────┘
                                         │
     ┌───────────────────┬───────────────┼───────────────┬──────────────────┐
     ▼                   ▼               ▼               ▼                  ▼
【清算全景套件】    【机构与 ETF 流向】 【期权市场透视】 【跨所衍生品指标】   【AI 原生基础设施】
 ├─ 24H 清算地图     ├─ BTC 现货 ETF     ├─ Max Pain 最大痛点 ├─ 全网聚合 OI      └─ MCP Server (67 Tools)
 ├─ 逐笔强平明细     └─ ETH 现货 ETF     ├─ Put/Call Ratio   └─ 跨所预测费率
 └─ 巨鲸爆仓榜                           └─ DVOL 隐含波动率
```

### 2.1 清算全景套件（Liquidation Suite）

清算是加密合约市场最剧烈的流动性释放过程。ByKaranteli 提供了从“事前预测”到“事后复盘”的全链条追踪：

* **① 24H 多交易所清算地图（24H Multi-Venue Liquidation Map，当前系统已集成）**
  * **机制**：基于过去 24 小时的仓位累积与加权杠杆，生成离散的价格阶梯热力池。
  * **微观防插针边界（Nearest Bands）**：距离现价 0.2%~0.8% 的高倍杠杆密集区，往往是做市商算法“插针打止损”的高发带。
  * **宏观流动性引力池（Largest Pools）**：堆积数千万至数亿美元的巨额爆仓峰值，往往对大体量资金形成“流动性磁吸（Price Magnet）”，成为阶段行情的终极目标位。
* **② 实时逐笔真实爆仓流（Real-time Raw Liquidations）**
  * **机制**：毫秒级抓取各交易所实际被撮合成交的强平单（包含时间戳、成交价、清算币数、爆仓方向）。
  * **实战价值**：地图是“预测可能在哪里爆”，而逐笔流是“正在发生真实踩踏”。当出现连续秒级巨额多头强平时，代表正在发生多杀多踩踏。
* **③ 巨鲸爆仓排行榜（Liquidation Leaderboard）**
  * **机制**：对全网单笔爆仓金额进行历史排位与大单筛选（例如单笔强平 > $1M 甚至 > $10M 的超级深水炸弹）。
  * **实战价值**：大户与巨鲸的被迫出清往往对应着趋势级别的“情绪极限竭尽点”。

### 2.2 宏观与机构资金流（Institutional & ETF Flows）

* **BTC & ETH 现货 ETF 净流入/净流出（Spot ETF Net Flows）**
  * **机制**：追踪美国贝莱德（BlackRock IBIT）、富达（Fidelity FBTC）等全部现货 ETF 的每日净申购、净赎回份额与资金规模（以百万美元为单位）。
  * **实战价值**：当前加密市场中，美股交易时段的 ETF 净买盘对 BTC 定价拥有极高权重。若日内技术指标震荡甚至偏空，但 ETF 呈现连续大幅净流入，盲目追空容易遭遇华尔街开盘后的无情逼空。

### 2.3 期权市场透视（Options Analytics）

* **最大痛点（Max Pain）**
  * **机制**：统计 Deribit 等主流期权市场上全部未平仓合约，计算在哪个到期交割价格下，买方亏损最大、卖方（做市商与庄家）获利最丰厚。
  * **实战价值**：在每周五下午或月末交割日前夕，现货价格往往会受到“最大痛点”的强烈牵引。
* **看跌/看涨比率（Put/Call Ratio, PCR）**
  * **机制**：衡量专业机构资金在期权端购买认跌保护的比例。PCR 异常飙高往往代表市场避险恐慌见顶。
* **隐含波动率指数（DVOL / Implied Volatility）**
  * **机制**：度量期权衍生品市场预期的未来 30 天年化波动率，是评估当前属于“低波动酝酿期”还是“高波动变盘期”的核心指标。

### 2.4 跨交易所衍生品指标聚合（Cross-Exchange Derivatives）

* **全网聚合持仓量（Aggregated Open Interest）**：跨所整合币安、Bybit、OKX、Hyperliquid 等全部平台真实的未平仓合约总额，消除单所被搬砖套利分流的盲区。
* **跨交易所资金费率对比与套利扫描**：实时比对各大交易平台的费率偏差与结算倒计时。

### 2.5 AI 原生基础设施（MCP Server）

ByKaranteli 针对现代 AI 辅助交易生态开发了专门的 Model Context Protocol 适配服务：
* 官方包：`bykaranteli-mcp`
* 提供 **67 个原子工具**（Tools），覆盖从 `get_liqmap_levels`、`get_raw_liquidations` 到 `get_etf_flows` 等全系功能；
* 任何支持 MCP 的客户端（如 Claude Desktop、Cursor、自定义 Agent 运行时）均可即插即用调用。

---

## 3. API 规格、申请指引与额度管理

### 3.1 免费获取 API Key 流程

1. 访问 [ByKaranteli 官网](https://bykaranteli.com)；
2. 注册并登录个人账号；
3. 进入 **Developer / API Keys** 页面；
4. 点击 **Create API Key** 生成访问令牌（格式类似于 `bk_live_xxxx...`）；
5. 妥善保存并在 Bunny-Trade 系统中配置。

### 3.2 免费额度与计费策略

| 类别 | 规格 / 规则 | 适用场景 |
| :--- | :--- | :--- |
| **免费层（Free Tier）** | **15,000 次 / 月** 免费调用额度 | 完全满足中频交易策略及日内多币种 10 分钟缓存轮询需求 |
| **重置周期** | 每月 1 号重置配额 | 自动刷新 |
| **付费高级层（x402）** | 链上小额支付（USDC on Solana / Base） | 适合需要毫秒级逐笔爆仓流、超高频抓取或海量数据回测的机构用户 |

### 3.3 接口规范（以 24H 清算地图为例）

* **Endpoint**: `GET https://bykaranteli.com/api/liqmap/public?symbol={symbol}`
* **Headers**: `Authorization: Bearer {YOUR_API_KEY}`
* **请求参数**:
  * `symbol`: 标的基础代币名（系统已做自动规范化，传 `BTC`、`ETH`、`SOL`，无需带 `USDT` 后缀）
* **核心响应结构示例**:
```json
{
  "ok": true,
  "stats": {
    "bias_label": "Long flush risk"
  },
  "real_levels": {
    "totals": {
      "long_usd": 863712000,
      "short_usd": 1024580000
    },
    "levels": [
      {
        "price": 85456.58,
        "side": "short",
        "notional_usd": 142200000,
        "distance_pct": 3.15
      }
    ]
  },
  "highlights": {
    "decision_summary": {
      "nearest_above": { "price": 83005.75, "distance_pct": 0.19 },
      "nearest_below": { "price": 82381.94, "distance_pct": -0.56 }
    }
  }
}
```

---

## 4. Bunny-Trade (NOFX) 中的工程实践

在当前的 Bunny-Trade 系统中，我们将 ByKaranteli 的数据接入贯彻了**极简、高可用、低开销与非侵入**原则：

```
[UI 界面配置] (开启开关 + 填入 Key)
      │
      ▼
[API 层持久化] (存储至 strategy.json，密码框密文脱敏)
      │
      ▼
[市场数据引擎 market/bykaranteli.go]
  ├── ① 10 分钟内存读写锁缓存 (RWMutex Cache) ──> 月请求极度节省
  ├── ② 400 错误负向缓存 (Negative Cache) ──────> 阻断不支持币种无效重刷
  ├── ③ 8 秒弹性超时与降级 (Fallback) ──────────> 网络异常绝不卡顿主行情
  └── ④ 120 个价格切片毫秒级提取 ─────────────> 算出多空最大峰值池
      │
      ▼
[纯净文本提示词注入 kernel/engine.go] (~40 Tokens 纯事实注入)
```

### 1. 极致节省配额的缓存设计
* 系统的决策周期通常为 10 分钟一次，后端的 `liqMapCache` 设置了严格的 **10 分钟 TTL 读写锁缓存**；
* **单币种月度消耗**：$6 \text{ 次/小时} \times 24 \text{ 小时} \times 30 \text{ 天} \approx 4,320 \text{ 次}$；
* 即使同时监控 3 个候选标的，也仅在 13,000 次以内，**完全覆盖在 15,000 次的免费月配额以内**，不会产生任何额外开销。

### 2. 负向缓存与弹性容灾
* **防刷机制**：对于部分非主流山寨币种（接口返回 400 不支持），引擎记录负向缓存（10 分钟），避免后续无谓轮询；
* **优雅降级**：API 请求设置 8 秒超时，若遇接口抖动或凭证错误，自动打印日志并跳过注入，保障核心 K 线行情与技术分析流程绝对不受阻。

### 3. 数据降噪与 Token 压缩
* 原始 JSON 响应包含 864 个单元格和 120 个离散切片，直接输入模型会导致数千 Token 浪费；
* 本地 Go 代码在微秒级完成遍历，仅提取**上方/下方最近密集带**和**多头/空头最大爆仓峰值池**；
* 最终渲染为纯事实的 4 行文本（约 40 Tokens）：
```markdown
24H Liquidation Map (ByKaranteli):
  - Risk Bias: Long flush risk | Total Volume: Long $863.7M vs Short $1024.6M
  - Nearest Liquidation Bands: Above 83005.75 (+0.19%), Below 82381.94 (-0.56%)
  - Largest Liquidation Pools:
    * Short Liquidation Pool: 85456.58 (+3.15%, ~$142.2M)
    * Long Liquidation Pool:  74824.56 (-9.68%, ~$127.9M)
```

---

## 5. 未来扩展建议与路线图（Roadmap）

随着未来交易策略与 Agent 智商的演进，ByKaranteli 提供了丰富的升级后备库：

1. **ETF 净流入宏观过滤器（ETF Net Flows Filter）**  
   * **建议场景**：针对 BTC / ETH 的大周期或日内震荡策略；
   * **价值**：将美股每日 ETF 净流入数据注入给宏观判定模块，在大额净流入背景下自动提高做空门槛，过滤虚假突破。
2. **期权到期日最大痛点磁吸（Options Max Pain Tracker）**  
   * **建议场景**：每周四至周五的结算期定性；
   * **价值**：当现货价格偏离期权最大痛点超 3%~5% 且临近交割时，为 Agent 提供反向回归或减仓对冲参考。
3. **真实爆仓踩踏警报（Raw Liquidation Spike Alert）**  
   * **建议场景**：极端行情下的“左侧抄底/摸顶”保护；
   * **价值**：在发生秒级千万美元连续爆仓时提示模型“市场正处于被动踩踏出清阶段，勿盲目徒手接飞刀”。

---

## 6. 常见问题解答（FAQ）

**Q1：如果不配置 API Key 会影响系统正常交易吗？**  
* **答**：完全不会。清算地图属于可选增强模块。如果不配置 Key 或关闭开关，系统会自动跳过清算地图拉取，仅基于基础 K 线、持仓量（OI）、资金费率和订单流 Delta 进行纯净决策。

**Q2：为什么清算地图显示的价格和币安单所不太一致？**  
* **答**：因为 ByKaranteli 是 **Multi-Venue（全网多所聚合）** 数据。它的清算池融合了 Binance、Bybit、OKX 等全网大盘流动性，反映的是整个加密衍生品市场的系统性风险，而非币安单个深度池。

**Q3：我的 API Key 会泄露吗？**  
* **答**：不会。前端输入框采用密码模式脱敏，API Key 仅保存在本地后端的策略配置文件或环境变量（`BYKARANTELI_API_KEY`）中，且仅用于向 ByKaranteli 官方发送授权 HTTPS 请求。
