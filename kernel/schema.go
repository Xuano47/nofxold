package kernel

import "strings"

// ============================================================================
// Trading Data Schema - 交易数据字典
// ============================================================================
// 双语数据字典，支持中文和英文
// 确保AI能够100%理解数据格式，无论使用哪种语言
// ============================================================================

const (
	SchemaVersion = "1.0.0"
)

// Language 语言类型
type Language string

const (
	LangChinese Language = "zh-CN"
	LangEnglish Language = "en-US"
)

// ========== 双语字段定义 ==========

// BilingualFieldDef 双语字段定义
type BilingualFieldDef struct {
	NameZH    string // 中文名称
	NameEN    string // English name
	Unit      string // 单位
	FormulaZH string // 中文公式
	FormulaEN string // English formula
	DescZH    string // 中文描述
	DescEN    string // English description
}

// GetName 获取字段名称（根据语言）
func (d BilingualFieldDef) GetName(lang Language) string {
	if lang == LangChinese {
		return d.NameZH
	}
	return d.NameEN
}

// GetFormula 获取公式（根据语言）
func (d BilingualFieldDef) GetFormula(lang Language) string {
	if lang == LangChinese {
		return d.FormulaZH
	}
	return d.FormulaEN
}

// GetDesc 获取描述（根据语言）
func (d BilingualFieldDef) GetDesc(lang Language) string {
	if lang == LangChinese {
		return d.DescZH
	}
	return d.DescEN
}

// ========== 数据字典 ==========

// DataDictionary 数据字典：定义所有字段的含义
var DataDictionary = map[string]map[string]BilingualFieldDef{
	"AccountMetrics": {
		"Equity": {
			NameZH:    "总权益",
			NameEN:    "Total Equity",
			Unit:      "USDT",
			FormulaZH: "钱包余额 + 未实现盈亏",
			FormulaEN: "Wallet Balance + Unrealized PnL",
			DescZH:    "账户的实际净值，包含所有持仓的浮动盈亏",
			DescEN:    "Actual account value including all unrealized P&L from positions",
		},
		"Balance": {
			NameZH:    "可用余额",
			NameEN:    "Available Balance",
			Unit:      "USDT",
			FormulaZH: "总权益 - 已用保证金",
			FormulaEN: "Total Equity - Used Margin",
			DescZH:    "可用于开新仓位的资金，不包括已用保证金",
			DescEN:    "Available funds for opening new positions, excluding used margin",
		},
		"PnL": {
			NameZH:    "总盈亏百分比",
			NameEN:    "Total PnL Percentage",
			Unit:      "%",
			FormulaZH: "(总权益 - 初始资金) / 初始资金 × 100",
			FormulaEN: "(Total Equity - Initial Capital) / Initial Capital × 100",
			DescZH:    "自系统启动以来的总收益率，+15.87%表示盈利15.87%",
			DescEN:    "Total return since inception, +15.87% means 15.87% profit",
		},
		"Margin": {
			NameZH:    "保证金使用率",
			NameEN:    "Margin Usage Rate",
			Unit:      "%",
			FormulaZH: "已用保证金合计 / 总权益 × 100",
			FormulaEN: "Total Used Margin / Total Equity × 100",
			DescZH:    "该值越高，账户风险越大；上限以 Hard Constraints 的风控配置为准",
			DescEN:    "Higher value = higher risk; the cap follows the risk-control config in Hard Constraints",
		},
	},

	"TradeMetrics": {
		"Entry": {
			NameZH: "进场价",
			NameEN: "Entry Price",
			Unit:   "USDT",
			DescZH: "开仓时的平均价格",
			DescEN: "Average price when opening position",
		},
		"Exit": {
			NameZH: "出场价",
			NameEN: "Exit Price",
			Unit:   "USDT",
			DescZH: "平仓时的平均价格",
			DescEN: "Average price when closing position",
		},
		"Profit": {
			NameZH:    "已实现盈亏",
			NameEN:    "Realized PnL",
			Unit:      "USDT",
			FormulaZH: "(出场价 - 进场价) / 进场价 × 方向 × 仓位价值",
			FormulaEN: "(Exit Price - Entry Price) / Entry Price × Direction × Position Value",
			DescZH:    "已平仓交易的实际盈亏，包含手续费。正值=盈利，负值=亏损（方向：多单 +1，空单 -1）",
			DescEN:    "Actual profit/loss of closed trades including fees. Positive=profit, Negative=loss (Direction: long +1, short -1)",
		},
		"PnL%": {
			NameZH:    "盈亏百分比",
			NameEN:    "PnL Percentage",
			Unit:      "%",
			FormulaZH: "(出场价 - 进场价) / 进场价 × 方向 × 杠杆 × 100",
			FormulaEN: "(Exit - Entry) / Entry × Direction × Leverage × 100",
			DescZH:    "已平仓交易的收益率，+6.71%表示盈利6.71%（方向：多单 +1，空单 -1）",
			DescEN:    "Return on closed trade, +6.71% means 6.71% profit (Direction: long +1, short -1)",
		},
		"HoldDuration": {
			NameZH: "持仓时长",
			NameEN: "Holding Duration",
			Unit:   "minutes",
			DescZH: "从开仓到平仓的时间。系统最短持仓15分钟；15分钟-4小时=日内，>4小时=波段",
			DescEN: "Time from open to close. System minimum hold is 15min; 15min-4h=intraday, >4h=swing",
		},
	},

	"PositionMetrics": {
		"UnrealizedPnL%": {
			NameZH:    "未实现盈亏百分比",
			NameEN:    "Unrealized PnL Percentage",
			Unit:      "%",
			FormulaZH: "(当前价 - 进场价) / 进场价 × 方向 × 杠杆 × 100",
			FormulaEN: "(Current Price - Entry Price) / Entry Price × Direction × Leverage × 100",
			DescZH:    "当前持仓的浮动盈亏，未平仓前是浮动的",
			DescEN:    "Floating P&L of current position, not realized until closed",
		},
		"PeakPnL%": {
			NameZH: "峰值盈亏百分比",
			NameEN: "Peak PnL Percentage",
			Unit:   "%",
			DescZH: "该持仓曾经达到的峰值未实现盈亏。用于判断是否需要止盈",
			DescEN: "Historical max (peak) unrealized PnL for this position. Used for take-profit decisions",
		},
		"Drawdown": {
			NameZH:    "从峰值回撤",
			NameEN:    "Drawdown from Peak",
			Unit:      "%",
			FormulaZH: "当前盈亏% - 峰值盈亏%",
			FormulaEN: "Current PnL% - Peak PnL%",
			DescZH:    "负值表示正在回撤。例如：峰值+5%，当前+3%，回撤=-2%",
			DescEN:    "Negative = pulling back. E.g., Peak +5%, Current +3%, Drawdown = -2%",
		},
		"Leverage": {
			NameZH: "杠杆倍数",
			NameEN: "Leverage",
			Unit:   "x",
			DescZH: "3x表示价格变动1%，持仓盈亏变动3%。杠杆越高，风险越大",
			DescEN: "3x means 1% price move = 3% position PnL. Higher leverage = higher risk",
		},
		"Margin": {
			NameZH:    "占用保证金",
			NameEN:    "Margin Used",
			Unit:      "USDT",
			FormulaZH: "仓位价值 / 杠杆",
			FormulaEN: "Position Value / Leverage",
			DescZH:    "该仓位锁定的保证金金额",
			DescEN:    "Collateral locked for this position",
		},
		"LiqPrice": {
			NameZH: "强平价格",
			NameEN: "Liquidation Price",
			Unit:   "USDT",
			DescZH: "价格触及此值时会被强制平仓。0.0000表示无爆仓风险",
			DescEN: "Price at which position will be force-closed. 0.0000 = no liquidation risk",
		},
	},

	"MarketData": {
		"Volume": {
			NameZH: "成交量",
			NameEN: "Volume",
			Unit:   "base asset",
			DescZH: "该时间段的交易量",
			DescEN: "Trading volume in this period",
		},
		"OI": {
			NameZH: "持仓量",
			NameEN: "Open Interest",
			Unit:   "base asset",
			DescZH: "当前未平仓代币数量（标的币枚数，非 USDT 名义价值）",
			DescEN: "Current open interest in base asset coin quantity (not USDT notional value)",
		},
		"OIChange": {
			NameZH: "持仓量变化",
			NameEN: "OI Change",
			Unit:   "%",
			DescZH: "持仓量相对 1 小时 / 4 小时 / 24 小时前的变化百分比；24h avg 为近 24 小时均值",
			DescEN: "OI change versus 1h / 4h / 24h ago in percent; 24h avg is the mean of that window",
		},
		"Funding": {
			NameZH: "资金费率",
			NameEN: "Funding Rate",
			Unit:   "% per 8h",
			DescZH: "每 8 小时结算一次；7d/30d pct 为该费率在其自身历史中的分位（0-100）",
			DescEN: "Settles every 8h; 7d/30d pct is where this rate sits within its own history (0-100)",
		},
		"OrderFlow": {
			NameZH: "订单流",
			NameEN: "Order Flow",
			Unit:   "USDT",
			DescZH: "主动买卖净差 (Bar Delta = 主动买 - 主动卖)；1h ratio为净差占总成交额比例；15m trend为近3根15m演变 (从旧到新)",
			DescEN: "Net taker volume (Bar Delta = taker buy - taker sell in USDT); 1h ratio is net delta / quote volume; 15m trend is last 3 bars (oldest → latest)",
		},
		"Range": {
			NameZH: "价格区间与分位",
			NameEN: "Price Range & Position",
			Unit:   "USDT / %",
			DescZH: "所选周期历史K线的高低极值 [Low ~ High]；Position in Range 为现价在区间内的百分比位置 (0%=最低点, 100%=最高点)",
			DescEN: "Price range [Low ~ High] over lookback bars; Position in Range is current price percentage within range (0%=Low, 100%=High)",
		},
	},
}

// dataDictionaryOrder fixes the rendering order of each dictionary category.
// Go randomizes map iteration, so ranging over DataDictionary directly would
// emit the fields in a different order on every run; iterating this slice keeps
// the generated prompt stable.
var dataDictionaryOrder = map[string][]string{
	"AccountMetrics":  {"Equity", "Balance", "PnL", "Margin"},
	"TradeMetrics":    {"Entry", "Exit", "Profit", "PnL%", "HoldDuration"},
	"PositionMetrics": {"UnrealizedPnL%", "PeakPnL%", "Drawdown", "Leverage", "Margin", "LiqPrice"},
	"MarketData":      {"Volume", "OI", "OIChange", "Funding", "OrderFlow", "Range"},
}

// renderFieldCategory renders one dictionary category in the fixed order above.
func renderFieldCategory(category string, format func(string, BilingualFieldDef) string) string {
	result := ""
	for _, key := range dataDictionaryOrder[category] {
		if field, ok := DataDictionary[category][key]; ok {
			result += format(key, field)
		}
	}
	return result
}

// ========== 双语规则定义 ==========

// BilingualRuleDef 双语规则定义
type BilingualRuleDef struct {
	Value    interface{} // 规则值
	DescZH   string      // 中文描述
	DescEN   string      // English description
	ReasonZH string      // 中文原因
	ReasonEN string      // English reason
}

// GetDesc 获取描述（根据语言）
func (d BilingualRuleDef) GetDesc(lang Language) string {
	if lang == LangChinese {
		return d.DescZH
	}
	return d.DescEN
}

// GetReason 获取原因（根据语言）
func (d BilingualRuleDef) GetReason(lang Language) string {
	if lang == LangChinese {
		return d.ReasonZH
	}
	return d.ReasonEN
}

// ========== 交易规则 ==========

// TradingRules 交易规则定义
var TradingRules = struct {
	RiskManagement  map[string]BilingualRuleDef
	EntrySignals    map[string]BilingualRuleDef
	ExitSignals     map[string]BilingualRuleDef
	PositionControl map[string]BilingualRuleDef
}{
	RiskManagement: map[string]BilingualRuleDef{
		"MaxMarginUsage": {
			Value:    0.30,
			DescZH:   "保证金使用率不得超过30%",
			DescEN:   "Margin usage must not exceed 30%",
			ReasonZH: "保留70%的资金应对极端行情和追加保证金",
			ReasonEN: "Reserve 70% capital for extreme market conditions and margin calls",
		},
		"MaxPositionLoss": {
			Value:    -0.05,
			DescZH:   "单个持仓亏损达到-5%时必须止损",
			DescEN:   "Must stop-loss when single position loss reaches -5%",
			ReasonZH: "避免单笔交易造成过大损失",
			ReasonEN: "Prevent excessive loss from single trade",
		},
		"MaxDailyLoss": {
			Value:    -0.10,
			DescZH:   "单日亏损达到-10%时停止交易",
			DescEN:   "Stop trading when daily loss reaches -10%",
			ReasonZH: "防止情绪化交易导致连续亏损",
			ReasonEN: "Prevent emotional trading leading to consecutive losses",
		},
		"PositionSizeLimit": {
			Value:    0.15,
			DescZH:   "单个仓位不得超过总权益的15%",
			DescEN:   "Single position must not exceed 15% of total equity",
			ReasonZH: "避免过度集中风险",
			ReasonEN: "Avoid excessive risk concentration",
		},
	},

	EntrySignals: map[string]BilingualRuleDef{
		"VolumeSpike": {
			Value:    2.0,
			DescZH:   "成交量是平均值的2倍以上时考虑进场",
			DescEN:   "Consider entry when volume is 2x above average",
			ReasonZH: "放量突破通常意味着强趋势",
			ReasonEN: "Volume breakout usually indicates strong trend",
		},
		"OIChangeThreshold": {
			Value:    0.02,
			DescZH:   "持仓量1小时内变化超过2%视为显著变化",
			DescEN:   "OI change >2% in 1 hour is considered significant",
			ReasonZH: "大额资金进出会导致持仓量显著变化",
			ReasonEN: "Large capital flows cause significant OI changes",
		},
	},

	ExitSignals: map[string]BilingualRuleDef{
		"TrailingStop": {
			Value:    0.30,
			DescZH:   "当盈亏从峰值回撤30%时平仓止盈",
			DescEN:   "Close position when PnL pulls back 30% from peak",
			ReasonZH: "锁定大部分利润止盈，避免盈利回吐。例如：峰值+5%，回撤到+3.5%时平仓止盈",
			ReasonEN: "Lock in most profits, avoid profit giveback. E.g., Peak +5%, close at +3.5%",
		},
		"StopLoss": {
			Value:    -0.05,
			DescZH:   "硬止损设置在-5%",
			DescEN:   "Hard stop-loss at -5%",
			ReasonZH: "严格控制单笔最大损失",
			ReasonEN: "Strictly control maximum single-trade loss",
		},
	},

	PositionControl: map[string]BilingualRuleDef{
		"ScaleIn": {
			Value:    map[string]interface{}{"enabled": true, "max_additions": 2, "price_requirement": 0.01},
			DescZH:   "只在盈利仓位上加仓，最多加2次，价格需比平均成本高1%",
			DescEN:   "Only add to winning positions, max 2 additions, price must be 1% above avg cost",
			ReasonZH: "顺势加仓，不追亏损",
			ReasonEN: "Add to winners, never average down losers",
		},
		"ScaleOut": {
			Value: []map[string]interface{}{
				{"pnl": 0.03, "close_pct": 0.33},
				{"pnl": 0.05, "close_pct": 0.50},
				{"pnl": 0.08, "close_pct": 1.00},
			},
			DescZH:   "分批止盈：盈利3%时平33%，5%时平50%，8%时全平",
			DescEN:   "Scale-out: Close 33% at +3%, 50% at +5%, 100% at +8%",
			ReasonZH: "在保证利润的同时让盈利奔跑",
			ReasonEN: "Lock profits while letting winners run",
		},
	},
}

// ========== OI解读 ==========

// OIInterpretation OI变化的市场解读（双语）
type OIInterpretationType struct {
	OIUp_PriceUp struct {
		ZH string
		EN string
	}
	OIUp_PriceDown struct {
		ZH string
		EN string
	}
	OIDown_PriceUp struct {
		ZH string
		EN string
	}
	OIDown_PriceDown struct {
		ZH string
		EN string
	}
}

var OIInterpretation = OIInterpretationType{
	OIUp_PriceUp: struct {
		ZH string
		EN string
	}{
		ZH: "强多头趋势（新多单开仓，资金流入做多）",
		EN: "Strong bullish trend (new longs opening, capital flowing into long positions)",
	},
	OIUp_PriceDown: struct {
		ZH string
		EN string
	}{
		ZH: "强空头趋势（新空单开仓，资金流入做空）",
		EN: "Strong bearish trend (new shorts opening, capital flowing into short positions)",
	},
	OIDown_PriceUp: struct {
		ZH string
		EN string
	}{
		ZH: "空头平仓（空头止损离场，可能出现反转）",
		EN: "Shorts covering (shorts stopped out, potential reversal)",
	},
	OIDown_PriceDown: struct {
		ZH string
		EN string
	}{
		ZH: "多头平仓（多头止损离场，可能出现反转）",
		EN: "Longs closing (longs stopped out, potential reversal)",
	},
}

// ========== 常见错误 ==========

// CommonMistake 常见错误定义
type CommonMistake struct {
	ErrorZH   string
	ErrorEN   string
	ExampleZH string
	ExampleEN string
	CorrectZH string
	CorrectEN string
}

var CommonMistakes = []CommonMistake{
	{
		ErrorZH:   "混淆已实现盈亏和未实现盈亏",
		ErrorEN:   "Confusing realized and unrealized P&L",
		ExampleZH: "将历史交易的盈亏与当前持仓的盈亏相加",
		ExampleEN: "Adding historical trade P&L with current position P&L",
		CorrectZH: "已实现盈亏已经计入账户余额，不应重复计算",
		CorrectEN: "Realized P&L is already included in account balance, don't double count",
	},
	{
		ErrorZH:   "忽略杠杆对盈亏的影响",
		ErrorEN:   "Ignoring leverage's impact on P&L",
		ExampleZH: "价格涨1%，认为盈利1%",
		ExampleEN: "Price up 1%, thinking profit is 1%",
		CorrectZH: "3x杠杆时，价格涨1%，实际盈利约3%",
		CorrectEN: "With 3x leverage, 1% price move = ~3% P&L",
	},
	{
		ErrorZH:   "不理解Peak PnL的重要性",
		ErrorEN:   "Not understanding Peak PnL's importance",
		ExampleZH: "只关注当前PnL，不关注回撤",
		ExampleEN: "Only watching current PnL, ignoring drawdown",
		CorrectZH: "当前PnL接近Peak PnL时，应考虑止盈以锁定利润",
		CorrectEN: "When current PnL near Peak PnL, consider taking profit to lock in gains",
	},
	{
		ErrorZH:   "忽略持仓量(OI)变化",
		ErrorEN:   "Ignoring Open Interest changes",
		ExampleZH: "只看价格K线，不看资金流向",
		ExampleEN: "Only watching price candles, not capital flows",
		CorrectZH: "结合OI变化判断趋势的真实性和持续性",
		CorrectEN: "Use OI changes to validate trend authenticity and sustainability",
	},
}

// ========== Prompt生成函数 ==========

// SchemaFeatures describes which optional data actually appears in the current snapshot.
type SchemaFeatures struct {
	Options        bool   // snapshot includes BTC/ETH Deribit options data
	MacroCalendar  bool   // snapshot includes macro calendar countdown
	QuarterlyBasis bool   // snapshot includes Binance quarterly basis
	BNOnlySampled  bool   // snapshot includes BN-only sampled Liq Flow
	KlineStyle     string // active K-line style: "", "full", or "compact"
	OrderFlowMode  string // active Order Flow mode: "1h_15m" (default) or "15m_5m" (short-term)
}

// GetSchemaPrompt 生成Schema说明文本，用于AI Prompt。
// 可选字段说明按当前快照实际出现的数据动态拼接。
func GetSchemaPrompt(lang Language, features ...SchemaFeatures) string {
	var f SchemaFeatures
	if len(features) > 0 {
		f = features[0]
	}
	if lang == LangChinese {
		return getSchemaPromptZH(f)
	}
	return getSchemaPromptEN(f)
}

// getSchemaPromptZH 生成中文Prompt（精简高效约定）
func getSchemaPromptZH(f SchemaFeatures) string {
	prompt := "# 📖 数据字段约定\n\n"
	if strings.EqualFold(f.OrderFlowMode, "15m_5m") {
		prompt += "- **订单流 (Order Flow, 15m/5m 短线)**: 主动买卖净成交额 (Taker Delta = 主动买 - 主动卖, USDT)；展示 `15m` 最新已收盘/未收盘净差与 `5m` 近 3 根演变及未收盘实时流；`multi_tf_cvd_closed` 为基于已收盘 `15m` 滚动聚合的 `1h` / `4h` 累计净主动流；趋势数组顺序为 [最旧 → 最新]\n"
	} else {
		prompt += "- **订单流 (Order Flow)**: 主动买卖净成交额 (Taker Delta = 主动买 - 主动卖, USDT)；`multi_tf_cvd_closed` 为已收盘 `4h` / `24h` 累计净主动流；趋势数组顺序为 [最旧 → 最新]\n"
	}
	prompt += "- **现合约背离 (Spot vs Perp)**: 对比币安现货与永续在同批已收盘 `1h/4h` K 线下的基差（`(永续-现货)/现货`）、现货占永续成交比及买卖方向标签（`aligned_buy`/`aligned_sell` 共振，或 `div_perp_buy_spot_sell`/`div_spot_buy_perp_sell` 背离）\n"
	liqLine := "- **实时强平流 (Liq Flow)**: 基于后台常驻 WebSocket（Binance `!forceOrder@arr` + OKX `SWAP` + Bybit Top50 `allLiquidation`）聚合过去已发生的强平美元额与事件数；括号显式标注参与统计的交易所集合与真实采集时长（`cov`），未满 1h/4h/24h 的窗口仅展示实际覆盖或标 `partial / warming` 绝不虚报完整窗口；缺所币种省略未覆盖所"
	if f.BNOnlySampled {
		liqLine += "（`BN-only sampled` 代表币安单所 1条/秒 限频抽样）"
	}
	prompt += liqLine + "\n"
	prompt += "- **清算图 (Liquidation Map)**: 第三方模型估算的 24h 强平分布，**仅作辅助滤网/磁铁参考，不得作为开仓触发条件**；`Total Volume` 表达多空待爆杠杆倾斜，`Short/Long Largest Pool` 为上方/下方估算名义金额最大的单个强平集中池；`[breached: crossed up/down]` 表示实时价已穿过该快照估算池位（池子可能已部分/全部消耗），**不得再当作支撑/阻力/反转位**；小币种/低流动性标的已自动不出图\n"
	prompt += "- **实时均值 (current_ema20)**: 为包含未收盘 K 线的实时值（已收盘 `EMA20`/`EMA50` 序列仅包含已收盘 K 线）\n"
	prompt += "- **持仓量 (OI)**: 标的代币数量（单位为代币枚数，如 57万即 57万枚 BNB，非 USDT 名义价值）\n"
	fundingLine := "- **资金费率与跨所基差 (Funding / Cross-Exchange)**: 费率 pct 为自身历史百分位（0~100%）；`Cross-Exchange Funding (X/3)` 横向对比 Binance/Bybit/OKX 费率及差值（`spread`，仅在多所同时上市且展示时省略未覆盖所；非 8h 结算附 `/4h` 或 `/1h`）"
	if f.QuarterlyBasis {
		fundingLine += "；`Quarterly Basis` 为币安交割合约基差及年化溢价率"
	}
	prompt += fundingLine + "\n"
	if f.KlineStyle != "full" {
		prompt += "- **价格区间与分位 (Range)**: 最近 N 根已收盘 K 线滚动窗口的含影线高低极值 [Low ~ High]（`(Nb)` 表示该极值距最新已收盘 K 线的根数，同价取最近一次触及；随新 K 线收盘滚动更新）；Position in Range 为现价相对该窗口的百分比位置（超出窗口极值时显示 <0% 或 >100%）\n"
	}
	if f.KlineStyle == "" || f.KlineStyle == "compact" {
		prompt += "- **精简 K 线量能 (Compact Mode)**: 表格展示最近 5 根已收盘 K 线及末尾未收盘 `forming` 行；`Volume vs avg (N bars, last closed)` 为最后一根已收盘 K 线的 USDT 成交额（`Volume × Close`）相对最近 N 根已收盘 K 线成交额均值（N≤20）的倍数，与 `V(USDT)` 列同口径；`forming` 行不参与该比值\n"
	}
	prompt += "- **峰值盈亏与回撤 (Peak PnL / Drawdown)**: 该持仓历史达到的最高浮盈%及当前从峰值的回落幅度\n"
	prompt += "- **平仓原因 (Reason)**: `stop_loss`（止损触发）/ `take_profit`（止盈触发）/ `ai_close`（AI 主动平仓）/ `sync`（交易所同步平仓，无法归类时兜底）\n"
	marketLine := "- **大盘与宏观背景 (Market Context)**: `BTC Benchmark` 为全市场大盘参考（非候选开单标的，周期见行内标签）；`Macro Risk` 为 `QQQ`、`DXY`、`VIX`、`US10Y` 实时涨跌（休市时段自动隐藏或标注 `[closed]`）；`Crypto Rotation` 为 `BTC.D`（市占率）与 `ETH/BTC`（轮动强弱）"
	if f.MacroCalendar {
		marketLine += "；`Macro Calendar` 为 FOMC/CPI/NFP 预定日程倒计时"
	}
	prompt += marketLine + "\n"
	prompt += "- **日线背景 (1D Context)**: 每币种默认提供，基于已收盘日线的 30 日区间与 EMA20/EMA50（刻意不给 1D ATR）；`pos %` 为现价相对已收盘 30 日区间的位置（<0% 或 >100% 表示盘中创区间新低/新高），`±%` 为现价相对该 EMA 的偏离度，`slope↑/→/↓` 为均线斜率（EMA20 看 3 日、EMA50 看 5 日，变化率 <0.3% 视为走平）\n"
	prompt += "- **成交分布与波动率 (Volume Profile / RV)**: `Volume Profile` 由近 30 日已收盘 `1h` 成交额近似构建，给出 `POC`（筹码重心）、`VA [VAL ~ VAH]`（70% 价值区）与次高成交密集节点 `HVN`；`Realized Vol` 给出年化已实现波动率期限结构 `1d / 7d / 30d` 及 `30d` 近 90 日分位\n"
	if f.Options {
		prompt += "- **期权数据 (Options, Deribit)**: 仅 BTC/ETH 输出，来源 Deribit 公开全链；`Front Expiry` / `Next Major` 为最近主周五到期日与次远最大 OI 到期日的 `MaxPain`、最大 `CallWall/PutWall`（含该行权价 OI 占同侧总 OI 比例）；`DVOL` 附带 90 日分位与 7 日变动（百分点），`DVOL/DeribitHV` 为 `DVOL` 与 Deribit 原生历史波动率（`HV`，与币安收盘对数收益率 `Realized Vol` 区分）的比值，`25d RR = Call 25d IV - Put 25d IV`；`Est. GEX` 基于“做市商净多 Call、净空 Put”假设估算，含 `Flip`、`Gamma Peaks` 及 `0-1DTE` 绝对 Gamma 占比\n"
	}
	prompt += "*(常规交易所字段如总权益 Equity、可用余额 Balance、杠杆 Leverage、占用保证金 Margin、强平价 Liq Price 等均遵循标准口径)*\n"
	return prompt
}

// getSchemaPromptEN 生成英文Prompt（精简高效约定）
func getSchemaPromptEN(f SchemaFeatures) string {
	prompt := "# 📖 Key Data Conventions\n\n"
	if strings.EqualFold(f.OrderFlowMode, "15m_5m") {
		prompt += "- **Order Flow (15m/5m Short-Term)**: Net taker volume (buy - sell in USDT); reports latest `15m` closed/forming delta, `5m` 3-bar trend + forming delta, and `multi_tf_cvd_closed` aggregating trailing closed `1h` and `4h` net delta (from closed `15m` bars); trend array is ordered [oldest → latest]\n"
	} else {
		prompt += "- **Order Flow**: Net taker volume (buy - sell in USDT); `multi_tf_cvd_closed` aggregates trailing closed `4h` and `24h` net delta; trend array is ordered [oldest → latest]\n"
	}
	prompt += "- **Spot vs Perp**: Compares Binance spot vs perp basis (`(perp-spot)/spot`), spot/perp volume share, and delta alignment (`aligned_buy`, `aligned_sell`, `div_perp_buy_spot_sell`, `div_spot_buy_perp_sell`)\n"
	liqLine := "- **Realized Liq Flow (`Liq Flow`)**: Rolling executed liquidations aggregated via live WebSockets (Binance `!forceOrder@arr`, OKX `SWAP`, Bybit Top50); parenthetical lists covered exchanges and actual collection window (`cov`), omitting or flagging `partial`/`warming` for windows shorter than `cov` instead of repeating incomplete numbers"
	if f.BNOnlySampled {
		liqLine += " (`BN-only sampled` reflects Binance's 1/s per-symbol stream throttle)"
	}
	prompt += liqLine + "\n"
	prompt += "- **Liquidation Map**: third-party estimate of 24h forced-liquidation distribution — **auxiliary magnet reference only, never an entry trigger**; `Total Volume` shows long/short leveraged-tilt about to be flushed; `Short/Long Largest Pool` is the single largest estimated notional cluster above/below spot; `[breached: crossed up/down]` means the live price has already crossed that snapshot-estimated pool level (it may be partially/fully consumed) and must not be reused as support/resistance; thin/low-liquidity coins are automatically suppressed\n"
	prompt += "- **Live EMA (current_ema20)**: Real-time value including the currently forming bar (whereas `EMA20`/`EMA50` series cover closed bars only)\n"
	prompt += "- **Open Interest (OI)**: Base asset coin quantity (e.g. number of coins, NOT USDT notional value)\n"
	fundingLine := "- **Funding Rate & Cross-Exchange Basis**: Primary funding shows settlement interval and 7d/30d historical percentile; `Cross-Exchange Funding (X/3)` compares BN/BYB/OKX for multi-listed coins (with `/4h` or `/1h` tags for non-8h intervals)"
	if f.QuarterlyBasis {
		fundingLine += "; `Quarterly Basis` reports Binance dated futures basis and annualized yield"
	}
	prompt += fundingLine + "\n"
	if f.KlineStyle != "full" {
		prompt += "- **Price Range & Position (Range)**: High/low wick extremes [Low ~ High] over the rolling window of the last N closed bars (`(Nb)` tags show how many closed bars ago the extreme was set, latest touch wins on ties; shifts as new bars close); Position in Range is live price percentage vs that closed window (<0% or >100% when live price is outside the window)\n"
	}
	if f.KlineStyle == "" || f.KlineStyle == "compact" {
		prompt += "- **Compact Mode Volume**: Table shows the last 5 closed bars plus any trailing `forming` bar; `Volume vs avg (N bars, last closed)` is the latest closed bar's USDT turnover (`Volume × Close`) divided by the average turnover of the last N closed bars (N≤20), same basis as the `V(USDT)` column; the `forming` bar is excluded from the ratio\n"
	}
	prompt += "- **Peak PnL & Drawdown**: Historical max unrealized PnL% of active position, and pullback from peak\n"
	prompt += "- **Close Reason (Reason)**: `stop_loss` (stop-loss hit) / `take_profit` (take-profit hit) / `ai_close` (AI-initiated close) / `sync` (exchange sync fallback when unattributed)\n"
	marketLine := "- **Market Context**: `BTC Benchmark` is the broad market reference (not a candidate signal; timeframes labeled inline); `Macro Risk` reports `QQQ`, `DXY`, `VIX`, and `US10Y` (`[closed]` outside US hours); `Crypto Rotation` reports `BTC.D` dominance and `ETH/BTC`"
	if f.MacroCalendar {
		marketLine += "; `Macro Calendar` covers FOMC/CPI/NFP countdowns"
	}
	prompt += marketLine + "\n"
	prompt += "- **1D Context**: Provided per coin by default from closed daily bars (30d range and EMA20/EMA50; intentionally omits 1D ATR); `pos %` is live price position vs the closed 30d range (<0% or >100% flags a new range low/high), `±%` is live price distance from that EMA, and `slope↑/→/↓` is EMA slope (3d for EMA20, 5d for EMA50; |change| <0.3% is flat)\n"
	prompt += "- **Volume Profile & RV**: `Volume Profile` approximates 30d volume distribution from 1h candles (`POC`, 70% `VA [VAL ~ VAH]`, top-3 `HVN`); `Realized Vol` reports annualized `1d / 7d / 30d` RV and 90d percentile rank\n"
	if f.Options {
		prompt += "- **Options (Deribit)**: BTC/ETH only from Deribit public market data; `Front Expiry` (nearest material Friday) and `Next Major` (largest OI after front) report `MaxPain`, `CallWall`/`PutWall` with side OI share; `Vol & Skew` includes `ATM IV`, `DVOL` (90d percentile & 7d pt change), `DVOL/DeribitHV` (using Deribit's native `HV`, distinct from Binance close-to-close `Realized Vol`), and `25d RR` (`Call 25d IV - Put 25d IV`); `Est. GEX` assumes dealer net long Calls / net short Puts, reporting `Flip`, top `Gamma Peaks`, and `0-1DTE` absolute gamma share\n"
	}
	prompt += "*(Standard exchange fields such as Equity, Balance, Leverage, Margin, and Liquidation Price follow standard specifications)*\n"
	return prompt
}

// formatFieldDefZH 格式化中文字段定义
func formatFieldDefZH(key string, field BilingualFieldDef) string {
	result := "- **" + key + "**（" + field.NameZH + "）: " + field.DescZH
	if field.FormulaZH != "" {
		result += " | 公式: `" + field.FormulaZH + "`"
	}
	if field.Unit != "" {
		result += " | 单位: " + field.Unit
	}
	result += "\n"
	return result
}

// formatFieldDefEN 格式化英文字段定义
func formatFieldDefEN(key string, field BilingualFieldDef) string {
	result := "- **" + key + "** (" + field.NameEN + "): " + field.DescEN
	if field.FormulaEN != "" {
		result += " | Formula: `" + field.FormulaEN + "`"
	}
	if field.Unit != "" {
		result += " | Unit: " + field.Unit
	}
	result += "\n"
	return result
}
