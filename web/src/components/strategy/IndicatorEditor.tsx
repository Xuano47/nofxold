import { Clock, Activity, TrendingUp, BarChart2, Info, Lock } from 'lucide-react'
import { pickLang } from '../../i18n/translations'
import type { IndicatorConfig } from '../../types'

interface IndicatorEditorProps {
  config: IndicatorConfig
  onChange: (config: IndicatorConfig) => void
  disabled?: boolean
  language: string
}

// 所有可用时间周期
const allTimeframes = [
  { value: '1m', label: '1m', category: 'scalp' },
  { value: '3m', label: '3m', category: 'scalp' },
  { value: '5m', label: '5m', category: 'scalp' },
  { value: '15m', label: '15m', category: 'intraday' },
  { value: '30m', label: '30m', category: 'intraday' },
  { value: '1h', label: '1h', category: 'intraday' },
  { value: '2h', label: '2h', category: 'swing' },
  { value: '4h', label: '4h', category: 'swing' },
  { value: '6h', label: '6h', category: 'swing' },
  { value: '8h', label: '8h', category: 'swing' },
  { value: '12h', label: '12h', category: 'swing' },
  { value: '1d', label: '1D', category: 'position' },
  { value: '3d', label: '3D', category: 'position' },
  { value: '1w', label: '1W', category: 'position' },
]

export function IndicatorEditor({
  config,
  onChange,
  disabled,
  language,
}: IndicatorEditorProps) {
  const t = (key: string) => {
    const translations: Record<string, { zh: string; en: string; ja: string; ko: string }> = {
      // Section titles
      marketData: { zh: '市场数据', en: 'Market Data', ja: 'マーケットデータ', ko: '시장 데이터' },
      marketDataDesc: { zh: 'AI 分析所需的核心价格数据', en: 'Core price data for AI analysis', ja: 'AI分析に必要なコア価格データ', ko: 'AI 분석에 필요한 핵심 가격 데이터' },
      technicalIndicators: { zh: '技术指标', en: 'Technical Indicators', ja: 'テクニカル指標', ko: '기술적 지표' },
      technicalIndicatorsDesc: { zh: '可选的技术分析指标，AI 可自行计算', en: 'Optional indicators, AI can calculate them', ja: '任意のテクニカル指標（AIが自動計算可）', ko: '선택적 기술 지표 (AI가 자체 계산 가능)' },
      marketSentiment: { zh: '市场情绪与大盘风向', en: 'Market Sentiment & Benchmark', ja: '市場センチメント＆ベンチマーク', ko: '시장 심리 및 벤치마크' },
      marketSentimentDesc: { zh: 'BTC 大盘风向标、持仓量、资金费率等宏观与情绪数据', en: 'BTC benchmark, OI, funding rate and sentiment data', ja: 'BTC基準・建玉残高・資金調達率などのマクロ＆センチメント指標', ko: 'BTC 벤치마크, 미결제약정, 펀딩비 등 매크로 및 심리 데이터' },
      btcBenchmark: {
        zh: 'BTC 大盘风向标 & BTC/ETH 期权 (Benchmark & Options)',
        en: 'BTC Benchmark & BTC/ETH Options',
        ja: 'BTC ベンチマーク＆BTC/ETH オプション',
        ko: 'BTC 벤치마크 & BTC/ETH 옵션',
      },
      btcBenchmarkDesc: {
        zh: '在提示词头部注入 BTC 基准、QQQ/DXY 宏观风险，并为 BTC/ETH 附带 Deribit 期权结构（OI 墙/IV/GEX）。交易股票代币/合成资产（如 NVDA）或纯独立价格行为时建议关闭。',
        en: 'Injects BTC benchmark, QQQ/DXY macro risk, and BTC/ETH Deribit options structure (OI walls/IV/GEX). Recommended to disable when trading stock tokens/synthetic assets (e.g. NVDA) or pure standalone price action.',
        ja: 'プロンプト先頭に BTC 基準と QQQ/DXY マクロリスクを注入し、BTC/ETH には Deribit オプション構造（OIウォール/IV/GEX）を付与します。株式トークン（NVDA 等）や単独の値動き分析時はオフ推奨。',
        ko: '프롬프트 상단에 BTC 벤치마크와 QQQ/DXY 매크로 리스크를 주입하고 BTC/ETH에는 Deribit 옵션 구조(OI 월/IV/GEX)를 첨부합니다. 주식 토큰(NVDA 등)이나 독립적인 가격 분석 시에는 끄는 것을 권장합니다.',
      },

      // Timeframes
      timeframes: { zh: '时间周期', en: 'Timeframes', ja: '時間足', ko: '타임프레임' },
      timeframesDesc: { zh: '选择 K 线分析周期，★ 为主周期（双击设置）', en: 'Select K-line timeframes, ★ = primary (double-click)', ja: '分析するローソク足を選択、★=メイン時間足（ダブルクリックで設定）', ko: '캔들 분석 주기 선택, ★ = 기본 주기 (더블클릭 설정)' },
      klineCount: { zh: 'K 线数量', en: 'K-line Count', ja: 'ローソク足本数', ko: '캔들 수' },
      perTimeframeCount: { zh: '每周期数量', en: 'Per-timeframe Count', ja: '時間足ごとの本数', ko: '주기별 개수' },
      perTimeframeCountDesc: { zh: '留空则使用上方默认值', en: 'Empty = use the default above', ja: '空欄の場合は上の既定値を使用', ko: '비워 두면 위 기본값 사용' },
      scalp: { zh: '超短', en: 'Scalp', ja: 'スキャル', ko: '스캘핑' },
      intraday: { zh: '日内', en: 'Intraday', ja: 'デイトレ', ko: '단타' },
      swing: { zh: '波段', en: 'Swing', ja: 'スイング', ko: '스윙' },
      position: { zh: '趋势', en: 'Position', ja: 'トレンド', ko: '추세' },

      // Data types
      rawKlines: { zh: 'OHLCV 原始 K 线', en: 'Raw OHLCV K-lines', ja: 'OHLCV 生ローソク足', ko: 'OHLCV 원본 캔들' },
      rawKlinesDesc: { zh: '必须 - 开高低收量原始数据，AI 核心分析依据', en: 'Required - Open/High/Low/Close/Volume data for AI', ja: '必須 - 四本値・出来高の基本データ（AI分析の根拠）', ko: '필수 - 시가·고가·저가·종가·거래량 원본 데이터 (AI 핵심 분석 근거)' },
      required: { zh: '必须', en: 'Required', ja: '必須', ko: '필수' },
      fullKlines: { zh: '完整 K 线', en: 'Full K-lines', ja: 'フルK線', ko: '전체 캔들' },
      compactKlines: { zh: '精简 K 线', en: 'Compact K-lines', ja: 'コンパクトK線', ko: '컴팩트 캔들' },
      compactTip: {
        zh: '💡 精简模式：每个周期保留最近 5 根已收盘 K 线与当前未收盘 forming 行（附最新已收盘成交额均量比），提炼已收盘窗口区间 [Low ~ High] 与现价 Position 分位；ATR14 及各项技术指标均按已收盘口径计算（EMA 浓缩为最新已收盘值、现价偏离度与近 8 根斜率）。',
        en: '💡 Compact Mode: Keeps last 5 closed bars plus the current forming row (with latest closed USDT turnover vs avg), closed-window [Low ~ High] range & live Position %; ATR14 and indicators use closed bars only (EMA is condensed into latest closed value, live distance % & 8-bar slope).',
        ja: '💡 コンパクトモード：各時間足で直近5本の確定足＋現在形成中の forming 行（直近確定足のUSDT出来高平均比付き）、確定足レンジ [Low ~ High] と現在 Position 分位を出力。ATR14 と各指標は確定足基準で算出（EMA は最新確定値・乖離率・直近8本スロープに凝縮）。',
        ko: '💡 컴팩트 모드: 각 주기별 최근 마감된 5개 봉과 현재 진행 중인 forming 행(직전 마감 봉 거래대금 평균비 포함), 마감 봉 기준 [Low ~ High] 범위 및 현재 Position 백분위를 출력합니다. ATR14 및 보조지표는 마감 봉 기준이며 EMA는 최신 마감값·괴리율·최근 8봉 기울기로 요약됩니다.',
      },

      // Indicators
      ema: { zh: 'EMA 均线', en: 'EMA', ja: 'EMA 指数平滑移動平均', ko: 'EMA 지수이동평균' },
      emaDesc: { zh: '指数移动平均线', en: 'Exponential Moving Average', ja: '指数平滑移動平均線', ko: '지수이동평균선' },
      macd: { zh: 'MACD', en: 'MACD', ja: 'MACD', ko: 'MACD' },
      macdDesc: { zh: '异同移动平均线', en: 'Moving Average Convergence Divergence', ja: '移動平均収束拡散手法', ko: '이동평균 수렴·확산 지수' },
      rsi: { zh: 'RSI', en: 'RSI', ja: 'RSI', ko: 'RSI' },
      rsiDesc: { zh: '相对强弱指标', en: 'Relative Strength Index', ja: '相対力指数', ko: '상대강도지수' },
      atr: { zh: 'ATR', en: 'ATR', ja: 'ATR', ko: 'ATR' },
      atrDesc: { zh: '真实波幅均值', en: 'Average True Range', ja: '真の値幅平均（ボラティリティ）', ko: '평균 진폭 (변동성 지표)' },
      boll: { zh: 'BOLL 布林带', en: 'Bollinger Bands', ja: 'ボリンジャーバンド', ko: '볼린저 밴드' },
      bollDesc: { zh: '布林带指标（上中下轨）', en: 'Upper/Middle/Lower Bands', ja: '上限・中央・下限バンド指標', ko: '볼린저 밴드 (상단·중단·하단선)' },
      orderFlow: { zh: '订单流 (Order Flow)', en: 'Order Flow', ja: 'オーダーフロー', ko: '오더플로우 (Order Flow)' },
      orderFlowDesc: {
        zh: '1h/15m 主动买卖差 (Bar Delta，订单流数据基于币安)',
        en: '1h/15m taker buy/sell delta (Order flow data based on Binance)',
        ja: '1h/15m テイカー売買差（Bar Delta、オーダーフローは Binance 基準）',
        ko: '1h/15m 테이커 매수·매도 차 (Bar Delta, 오더플로우 데이터 Binance 기준)',
      },
      orderFlowShortDesc: {
        zh: '15m/5m 短线主动买卖差 (Bar Delta，订单流数据基于币安)',
        en: '15m/5m short-term taker delta (Order flow data based on Binance)',
        ja: '15m/5m 短期テイカー売買差（Bar Delta、オーダーフローは Binance 基準）',
        ko: '15m/5m 단타 테이커 매수·매도 차 (Bar Delta, 오더플로우 데이터 Binance 기준)',
      },
      volume: { zh: '成交量', en: 'Volume', ja: '出来高', ko: '거래량' },
      volumeDesc: { zh: '交易量分析', en: 'Trading volume analysis', ja: '出来高分析', ko: '거래량 분석' },
      oi: { zh: '持仓量', en: 'Open Interest', ja: '建玉残高 (OI)', ko: '미결제약정 (OI)' },
      oiDesc: { zh: '合约未平仓量', en: 'Futures open interest', ja: '先物未決済建玉残高', ko: '선물 미결제약정 규모' },
      fundingRate: { zh: '资金费率', en: 'Funding Rate', ja: '資金調達率 (FR)', ko: '펀딩비 (FR)' },
      fundingRateDesc: { zh: '永续合约资金费率', en: 'Perpetual funding rate', ja: '無期限先物の資金調達率', ko: '무기한 선물 펀딩 비율' },

      // Common settings
      duration: { zh: '周期', en: 'Duration', ja: '期間', ko: '기간' },
      limit: { zh: '数量', en: 'Limit', ja: '本数', ko: '개수' },

      // Tips
      aiCanCalculate: {
        zh: '💡 提示：AI 可自行计算这些指标，开启可减少 AI 计算量',
        en: '💡 Tip: AI can calculate these, enabling reduces AI workload',
        ja: '💡 ヒント：AIがこれらの指標を計算できるため、有効にするとAIの負荷を減らせます',
        ko: '💡 팁: AI가 지표를 직접 계산할 수 있으며, 활성화 시 AI 연산 부하를 줄여줍니다',
      },
    }
    const entry = translations[key]
    return entry ? pickLang(language, entry) : key
  }

  // 获取当前选中的时间周期
  const selectedTimeframes = config.klines.selected_timeframes || [config.klines.primary_timeframe]

  // 切换时间周期选择
  const toggleTimeframe = (tf: string) => {
    if (disabled) return
    const current = [...selectedTimeframes]
    const index = current.indexOf(tf)

    if (index >= 0) {
      if (current.length > 1) {
        current.splice(index, 1)
        const newPrimary = tf === config.klines.primary_timeframe ? current[0] : config.klines.primary_timeframe
        onChange({
          ...config,
          klines: {
            ...config.klines,
            selected_timeframes: current,
            primary_timeframe: newPrimary,
            enable_multi_timeframe: current.length > 1,
          },
        })
      }
    } else {
      current.push(tf)
      onChange({
        ...config,
        klines: {
          ...config.klines,
          selected_timeframes: current,
          enable_multi_timeframe: current.length > 1,
        },
      })
    }
  }

  // 设置主时间周期
  const setPrimaryTimeframe = (tf: string) => {
    if (disabled) return
    onChange({
      ...config,
      klines: {
        ...config.klines,
        primary_timeframe: tf,
      },
    })
  }

  // Ensure enable_raw_klines is always true
  const ensureRawKlines = () => {
    if (!config.enable_raw_klines) {
      onChange({ ...config, enable_raw_klines: true })
    }
  }

  // Call on mount if needed
  if (config.enable_raw_klines === undefined || config.enable_raw_klines === false) {
    ensureRawKlines()
  }

  return (
    <div className="space-y-5">

      {/* ============================================ */}
      {/* Section 1: Market Data (Required)           */}
      {/* ============================================ */}
      <div className="rounded-lg overflow-hidden bg-white border border-[#E5E9EC]">
        <div className="px-4 py-2.5 flex items-center gap-2 bg-[#FAFBFB] border-b border-[#E5E9EC]">
          <BarChart2 className="w-4 h-4 text-[#111827]" />
          <span className="text-sm font-semibold text-[#111827]">{t('marketData')}</span>
          <span className="text-xs text-[#6B7280]">- {t('marketDataDesc')}</span>
        </div>

        <div className="p-3.5 space-y-4">
          {/* Raw Klines - Required, Always On, with Full vs Compact vs Quant Option */}
          {(() => {
            const currentStyle = config.klines.kline_style || (config.klines.compact_mode ? 'compact' : 'full')
            return (
              <div className="p-3 rounded-lg bg-[#FAFBFB] border border-[#E5E9EC] space-y-2.5">
                <div className="flex flex-col sm:flex-row sm:items-center justify-between gap-3">
                  <div className="flex items-center gap-3">
                    <div className="w-8 h-8 rounded-md flex items-center justify-center bg-[#E9EDF1] flex-shrink-0">
                      <TrendingUp className="w-4 h-4 text-[#111827]" />
                    </div>
                    <div>
                      <div className="flex items-center gap-2">
                        <span className="text-sm font-semibold text-[#111827]">{t('rawKlines')}</span>
                        <span className="px-1.5 py-0.5 rounded text-[11px] font-medium flex items-center gap-1 bg-white text-[#6B7280] border border-[#E5E9EC]">
                          <Lock className="w-2.5 h-2.5" />
                          {t('required')}
                        </span>
                      </div>
                      <p className="text-xs mt-0.5 text-[#6B7280]">{t('rawKlinesDesc')}</p>
                    </div>
                  </div>

                  {/* Mode switch: Full vs Compact */}
                  <div className="flex items-center bg-white border border-[#E5E9EC] rounded-md p-0.5 text-xs font-medium flex-shrink-0 self-start sm:self-auto">
                    <button
                      type="button"
                      onClick={() =>
                        !disabled &&
                        onChange({
                          ...config,
                          klines: { ...config.klines, kline_style: 'full', compact_mode: false },
                        })
                      }
                      disabled={disabled}
                      className={`px-2.5 py-1 rounded transition-colors ${
                        currentStyle === 'full'
                          ? 'bg-[#111827] text-white'
                          : 'text-[#6B7280] hover:text-[#111827]'
                      }`}
                    >
                      {t('fullKlines')}
                    </button>
                    <button
                      type="button"
                      onClick={() =>
                        !disabled &&
                        onChange({
                          ...config,
                          klines: { ...config.klines, kline_style: 'compact', compact_mode: true },
                        })
                      }
                      disabled={disabled}
                      className={`px-2.5 py-1 rounded transition-colors ${
                        currentStyle === 'compact'
                          ? 'bg-[#111827] text-white'
                          : 'text-[#6B7280] hover:text-[#111827]'
                      }`}
                    >
                      {t('compactKlines')}
                    </button>
                  </div>
                </div>

                {currentStyle === 'compact' && (
                  <p className="text-xs text-[#6B7280] bg-white p-2.5 rounded-md leading-relaxed border border-[#E5E9EC]">
                    {t('compactTip')}
                  </p>
                )}
              </div>
            )
          })()}

          {/* Timeframe Selection */}
          <div>
            <div className="flex items-center justify-between mb-2">
              <div className="flex items-center gap-2">
                <Clock className="w-3.5 h-3.5 text-[#6B7280]" />
                <span className="text-xs font-semibold text-[#111827]">{t('timeframes')}</span>
              </div>
              <div className="flex items-center gap-2">
                <span className="text-xs text-[#6B7280]">{t('klineCount')}:</span>
                <input
                  type="number"
                  value={config.klines.primary_count}
                  onChange={(e) =>
                    !disabled &&
                    onChange({
                      ...config,
                      klines: { ...config.klines, primary_count: parseInt(e.target.value) || 30 },
                    })
                  }
                  disabled={disabled}
                  min={10}
                  max={200}
                  className="w-16 px-2 py-1 rounded-md text-xs text-center font-mono bg-white border border-[#E5E9EC] text-[#111827] focus:border-[#111827] focus:outline-none"
                />
              </div>
            </div>
            <p className="text-xs mb-2.5 text-[#6B7280]">{t('timeframesDesc')}</p>

            {/* Timeframe Grid */}
            <div className="space-y-2">
              {(['scalp', 'intraday', 'swing', 'position'] as const).map((category) => {
                const categoryTfs = allTimeframes.filter((tf) => tf.category === category)
                return (
                  <div key={category} className="flex items-center gap-2">
                    <span className="text-xs w-12 flex-shrink-0 font-medium text-[#6B7280]">
                      {t(category)}
                    </span>
                    <div className="flex flex-wrap gap-1.5">
                      {categoryTfs.map((tf) => {
                        const isSelected = selectedTimeframes.includes(tf.value)
                        const isPrimary = config.klines.primary_timeframe === tf.value
                        return (
                          <button
                            key={tf.value}
                            type="button"
                            onClick={() => toggleTimeframe(tf.value)}
                            onDoubleClick={() => setPrimaryTimeframe(tf.value)}
                            disabled={disabled}
                            className={`px-2.5 py-1 rounded-md text-xs font-mono font-medium border transition-colors ${
                              isPrimary
                                ? 'bg-[#111827] text-white border-[#111827]'
                                : isSelected
                                  ? 'bg-[#EEF2F5] text-[#111827] border-[#111827]'
                                  : 'bg-white text-[#6B7280] border-[#E5E9EC] hover:border-[#D1D9DF] hover:text-[#111827]'
                            }`}
                            title={isPrimary ? `${tf.label} (Primary)` : tf.label}
                          >
                            {tf.label}
                            {isPrimary && <span className="ml-1 text-[10px]">★</span>}
                          </button>
                        )
                      })}
                    </div>
                  </div>
                )
              })}
            </div>

            <div className="mt-3.5 pt-3 border-t border-[#E5E9EC]">
              <div className="flex items-center gap-2 mb-2">
                <span className="text-xs font-semibold text-[#111827]">{t('perTimeframeCount')}</span>
                <span className="text-xs text-[#6B7280]">{t('perTimeframeCountDesc')}</span>
              </div>
              <div className="grid grid-cols-3 gap-2">
                {selectedTimeframes.map((tf) => (
                  <div
                    key={tf}
                    className="flex items-center justify-between gap-1 px-2.5 py-1.5 rounded-md bg-[#FAFBFB] border border-[#E5E9EC]"
                  >
                    <span className="text-xs font-mono font-medium text-[#6B7280]">{tf}</span>
                    <input
                      type="number"
                      value={config.klines.counts_by_timeframe?.[tf] ?? ''}
                      placeholder={String(config.klines.primary_count)}
                      onChange={(e) => {
                        if (disabled) return
                        const raw = e.target.value
                        const next = { ...(config.klines.counts_by_timeframe || {}) }
                        if (raw === '') {
                          delete next[tf]
                        } else {
                          next[tf] = parseInt(raw) || config.klines.primary_count
                        }
                        onChange({ ...config, klines: { ...config.klines, counts_by_timeframe: next } })
                      }}
                      disabled={disabled}
                      min={10}
                      max={200}
                      className="w-12 px-1 py-0.5 rounded text-xs font-mono text-center bg-white border border-[#E5E9EC] text-[#111827] focus:border-[#111827] focus:outline-none"
                    />
                  </div>
                ))}
              </div>
            </div>
          </div>
        </div>
      </div>

      {/* ============================================ */}
      {/* Section 2: Technical Indicators (Optional)  */}
      {/* ============================================ */}
      <div className="rounded-lg overflow-hidden bg-white border border-[#E5E9EC]">
        <div className="px-4 py-2.5 flex items-center gap-2 bg-[#FAFBFB] border-b border-[#E5E9EC]">
          <Activity className="w-4 h-4 text-[#111827]" />
          <span className="text-sm font-semibold text-[#111827]">{t('technicalIndicators')}</span>
          <span className="text-xs text-[#6B7280]">- {t('technicalIndicatorsDesc')}</span>
        </div>

        <div className="p-3.5">
          {/* Tip */}
          <div className="flex items-start gap-2 mb-3 p-2.5 rounded-md bg-[#FAFBFB] border border-[#E5E9EC]">
            <Info className="w-3.5 h-3.5 mt-0.5 flex-shrink-0 text-[#6B7280]" />
            <p className="text-xs text-[#6B7280]">{t('aiCanCalculate')}</p>
          </div>

          {/* Indicator Grid */}
          <div className="grid grid-cols-2 gap-2.5">
            {[
              { key: 'enable_ema', label: 'ema', desc: 'emaDesc', fixedPeriods: '20, 50' },
              { key: 'enable_macd', label: 'macd', desc: 'macdDesc', fixedPeriods: '12, 26, 9' },
              { key: 'enable_rsi', label: 'rsi', desc: 'rsiDesc', fixedPeriods: '7, 14' },
              { key: 'enable_atr', label: 'atr', desc: 'atrDesc', fixedPeriods: '14' },
              { key: 'enable_boll', label: 'boll', desc: 'bollDesc', fixedPeriods: '20, 2' },
              { key: 'enable_order_flow', label: 'orderFlow', desc: 'orderFlowDesc' },
            ].map(({ key, label, desc, fixedPeriods }) => {
              const enabled = Boolean(config[key as keyof IndicatorConfig])
              const isOrderFlow = key === 'enable_order_flow'
              const orderFlowMode = config.order_flow_mode === '15m_5m' ? '15m_5m' : '1h_15m'
              const resolvedDesc = isOrderFlow && orderFlowMode === '15m_5m' ? 'orderFlowShortDesc' : desc
              return (
                <div
                  key={key}
                  className={`p-3 rounded-lg border transition-colors ${
                    enabled
                      ? 'bg-[#FAFBFB] border-[#111827]'
                      : 'bg-white border-[#E5E9EC]'
                  }`}
                >
                  <div className="flex items-center justify-between mb-1">
                    <div className="flex items-center gap-2">
                      <div className={`w-2 h-2 rounded-full ${enabled ? 'bg-[#111827]' : 'bg-[#D1D9DF]'}`} />
                      <span className="text-xs font-semibold text-[#111827]">{t(label)}</span>
                    </div>
                    <input
                      type="checkbox"
                      checked={enabled}
                      onChange={(e) => !disabled && onChange({ ...config, [key]: e.target.checked })}
                      disabled={disabled}
                      className="w-4 h-4 rounded accent-[#111827] cursor-pointer"
                    />
                  </div>
                  <p className="text-xs mb-1.5 text-[#6B7280]">{t(resolvedDesc)}</p>
                  {fixedPeriods && enabled && (
                    <div className="flex items-center justify-between gap-1.5 px-2 py-1 rounded text-[11px] bg-white border border-[#E5E9EC] text-[#6B7280]">
                      <span className="inline-flex items-center gap-1 text-[#6B7280]">
                        <Lock className="w-2.5 h-2.5" />
                        {pickLang(language, { zh: '固定周期', en: 'Fixed', ja: '固定期間', ko: '고정 주기' })}
                      </span>
                      <span className="font-mono font-semibold text-[#111827]">{fixedPeriods}</span>
                    </div>
                  )}
                  {isOrderFlow && enabled && (
                    <div className="flex items-center bg-white border border-[#E5E9EC] rounded p-0.5 text-[11px] font-medium">
                      <button
                        type="button"
                        disabled={disabled}
                        onClick={() => !disabled && onChange({ ...config, order_flow_mode: '1h_15m' })}
                        className={`flex-1 px-1.5 py-0.5 rounded font-mono transition-colors ${
                          orderFlowMode === '1h_15m'
                            ? 'bg-[#111827] text-white'
                            : 'text-[#6B7280] hover:text-[#111827]'
                        }`}
                      >
                        {pickLang(language, {
                          zh: '1h / 15m 标准',
                          en: '1h / 15m Std',
                          ja: '1h / 15m 標準',
                          ko: '1h / 15m 기본',
                        })}
                      </button>
                      <button
                        type="button"
                        disabled={disabled}
                        onClick={() => !disabled && onChange({ ...config, order_flow_mode: '15m_5m' })}
                        className={`flex-1 px-1.5 py-0.5 rounded font-mono transition-colors ${
                          orderFlowMode === '15m_5m'
                            ? 'bg-[#111827] text-white'
                            : 'text-[#6B7280] hover:text-[#111827]'
                        }`}
                      >
                        {pickLang(language, {
                          zh: '15m / 5m 短线',
                          en: '15m / 5m Scalp',
                          ja: '15m / 5m 短期',
                          ko: '15m / 5m 단타',
                        })}
                      </button>
                    </div>
                  )}
                </div>
              )
            })}
          </div>

        </div>
      </div>

      {/* ============================================ */}
      {/* Section 3: Market Sentiment & Benchmark     */}
      {/* ============================================ */}
      <div className="rounded-lg overflow-hidden bg-white border border-[#E5E9EC]">
        <div className="px-4 py-2.5 flex items-center gap-2 bg-[#FAFBFB] border-b border-[#E5E9EC]">
          <TrendingUp className="w-4 h-4 text-[#111827]" />
          <span className="text-sm font-semibold text-[#111827]">{t('marketSentiment')}</span>
          <span className="text-xs text-[#6B7280]">- {t('marketSentimentDesc')}</span>
        </div>

        <div className="p-3.5 space-y-2.5">
          {/* BTC Benchmark */}
          <div
            className={`p-3 rounded-lg border transition-colors ${
              config.enable_btc_benchmark !== false
                ? 'bg-[#FAFBFB] border-[#111827]'
                : 'bg-white border-[#E5E9EC]'
            }`}
          >
            <div className="flex items-center justify-between mb-1">
              <div className="flex items-center gap-2">
                <div className={`w-2 h-2 rounded-full ${config.enable_btc_benchmark !== false ? 'bg-[#111827]' : 'bg-[#D1D9DF]'}`} />
                <span className="text-xs font-semibold text-[#111827]">{t('btcBenchmark')}</span>
                <span className="text-[11px] px-1.5 py-0.5 rounded font-mono font-medium bg-[#EEF2F5] text-[#6B7280] border border-[#E5E9EC]">
                  BTC Benchmark
                </span>
              </div>
              <input
                type="checkbox"
                checked={config.enable_btc_benchmark !== false}
                onChange={(e) => !disabled && onChange({ ...config, enable_btc_benchmark: e.target.checked })}
                disabled={disabled}
                className="w-4 h-4 rounded accent-[#111827] cursor-pointer"
              />
            </div>
            <p className="text-xs text-[#6B7280]">{t('btcBenchmarkDesc')}</p>
          </div>

          <div className="grid grid-cols-2 gap-2.5">
            {[
              { key: 'enable_oi', label: 'oi', desc: 'oiDesc' },
              { key: 'enable_funding_rate', label: 'fundingRate', desc: 'fundingRateDesc' },
            ].map(({ key, label, desc }) => {
              const enabled = Boolean(config[key as keyof IndicatorConfig])
              return (
                <div
                  key={key}
                  className={`p-3 rounded-lg border transition-colors ${
                    enabled
                      ? 'bg-[#FAFBFB] border-[#111827]'
                      : 'bg-white border-[#E5E9EC]'
                  }`}
                >
                  <div className="flex items-center justify-between mb-1">
                    <div className="flex items-center gap-2">
                      <div className={`w-2 h-2 rounded-full ${enabled ? 'bg-[#111827]' : 'bg-[#D1D9DF]'}`} />
                      <span className="text-xs font-semibold text-[#111827]">{t(label)}</span>
                    </div>
                    <input
                      type="checkbox"
                      checked={enabled}
                      onChange={(e) => !disabled && onChange({ ...config, [key]: e.target.checked })}
                      disabled={disabled}
                      className="w-4 h-4 rounded accent-[#111827] cursor-pointer"
                    />
                  </div>
                  <p className="text-xs text-[#6B7280]">{t(desc)}</p>
                </div>
              )
            })}
          </div>
        </div>
      </div>
    </div>
  )
}
