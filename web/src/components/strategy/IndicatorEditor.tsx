import { useState } from 'react'
import { Clock, Activity, TrendingUp, BarChart2, Info, Lock, Eye, EyeOff } from 'lucide-react'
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
  const [showApiKey, setShowApiKey] = useState(false)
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
      quantKlines: { zh: '量化 K 线', en: 'Quant K-lines', ja: 'クオンツK線', ko: '퀀트 캔들' },
      compactTip: {
        zh: '💡 精简模式：每个周期仅保留最近 5 根详细 K 线表格与指标关键值（EMA 均线在各模式下均保持 8 个点位），并提炼价格区间 [Low ~ High] 与当前 Position 分位（以选择的 K 线根数为准）。',
        en: '💡 Compact Mode: Keeps last 5 detailed bar table & key indicators (EMA keeps 8 points in all modes), extracting [Low ~ High] range & Position % (based on selected K-line count).',
        ja: '💡 コンパクトモード：各時間足で直近5本の詳細K線テーブルと主要指標値のみを保持し（EMAは全モードで8点保持）、価格レンジ [Low ~ High] と現在 Position 分位を抽出します。',
        ko: '💡 컴팩트 모드: 각 주기별로 최근 5개의 상세 캔들 표와 주요 지표 값만 유지하고(EMA는 모든 모드에서 8개 포인트 유지), 가격 범위 [Low ~ High]와 현재 Position 백분위를 추출합니다.',
      },
      quantTip: {
        zh: '💡 量化模式：每个周期仅保留最近 3 根 K 线的客观微观特征（区间跨度、实体涨跌幅、上下影线比例、均量比），彻底消除大模型对原始数字表格的算术内耗与近因偏见；保留价格区间 [Low ~ High] 与当前 Position 分位；EMA 均线保持 8 个点位。',
        en: '💡 Quant Mode: Keeps only recent 3 bars objective micro features (range span, body %, upper/lower wicks %, volume vs 20-bar avg), removing arithmetic burden & recency bias; retains [Low ~ High] range & Position %; EMA keeps 8 points.',
        ja: '💡 クオンツモード：各時間足で直近3本の客観的ミクロ特徴量（レンジ幅、実体騰落率、上下ヒゲ比率、20本平均出来高比）のみを保持し、LLMの数値テーブル計算負荷と直近バイアスを排除。価格レンジと Position 分位、EMA 8点は維持されます。',
        ko: '💡 퀀트 모드: 각 주기별로 최근 3개 봉의 객관적 미시 피처(변동폭, 몸통 등락률, 위·아래 꼬리 비율, 20봉 평균 거래량 비)만 유지해 LLM의 숫자 표 연산 부담과 최신 편향을 제거합니다. 가격 범위와 Position 백분위, EMA 8개 포인트는 그대로 유지됩니다.',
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
      liqMap: {
        zh: 'ByKaranteli 情绪与宏观 (清算图 + ETF + 日历)',
        en: 'ByKaranteli Context (LiqMap + ETF + Macro)',
        ja: 'ByKaranteli センチメント＆マクロ (清算マップ + ETF + カレンダー)',
        ko: 'ByKaranteli 심리 및 매크로 (청산맵 + ETF + 캘린더)',
      },
      liqMapDesc: {
        zh: '接入 24H 全网清算密集带、美股现货 ETF 净流向及 FOMC/CPI/NFP 宏观日历',
        en: '24H liquidation bands/pools, US Spot ETF net flows & FOMC/CPI/NFP calendar',
        ja: '24H 全市場清算密集帯・米国現物 ETF 純フロー・FOMC/CPI/NFP マクロカレンダーを取得',
        ko: '24H 전체 시장 청산 밀집대, 미국 현물 ETF 순유입 및 FOMC/CPI/NFP 거시 경제 캘린더 연동',
      },
      liqMapApiKey: { zh: 'ByKaranteli API Key', en: 'ByKaranteli API Key', ja: 'ByKaranteli API Key', ko: 'ByKaranteli API Key' },
      liqMapApiKeyTip: {
        zh: '（免费版每月提供 15,000 次请求）',
        en: '(Free tier: 15,000 req/mo)',
        ja: '（無料プランは月 15,000 リクエストまで）',
        ko: '(무료 플랜 월 15,000회 요청 제공)',
      },
      liqMapApiKeyPlaceholder: {
        zh: '填入 API Key (如 bk_...)',
        en: 'Enter API Key (e.g. bk_...)',
        ja: 'API Key を入力（例: bk_...）',
        ko: 'API Key 입력 (예: bk_...)',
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

  const categoryColors: Record<string, string> = {
    scalp: '#F6465D',
    intraday: '#F0B90B',
    swing: '#0ECB81',
    position: '#60a5fa',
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
      <div className="rounded-xl overflow-hidden bg-white border border-[#E2E8F0] shadow-sm">
        <div className="px-4 py-2.5 flex items-center gap-2 bg-[#F8FAFC] border-b border-[#E2E8F0]">
          <BarChart2 className="w-4 h-4 text-blue-600" />
          <span className="text-sm font-semibold text-slate-900">{t('marketData')}</span>
          <span className="text-xs text-slate-500">- {t('marketDataDesc')}</span>
        </div>

        <div className="p-3 space-y-4">
          {/* Raw Klines - Required, Always On, with Full vs Compact vs Quant Option */}
          {(() => {
            const currentStyle = config.klines.kline_style || (config.klines.compact_mode ? 'compact' : 'full')
            return (
              <div className="p-3 rounded-lg bg-blue-50/70 border border-blue-200 space-y-2">
                <div className="flex flex-col sm:flex-row sm:items-center justify-between gap-3">
                  <div className="flex items-center gap-3">
                    <div className="w-8 h-8 rounded-lg flex items-center justify-center bg-blue-100 flex-shrink-0">
                      <TrendingUp className="w-4 h-4 text-blue-600" />
                    </div>
                    <div>
                      <div className="flex items-center gap-2">
                        <span className="text-sm font-semibold text-slate-900">{t('rawKlines')}</span>
                        <span className="px-1.5 py-0.5 rounded text-[10px] font-medium flex items-center gap-1 bg-blue-100 text-blue-700">
                          <Lock className="w-2.5 h-2.5" />
                          {t('required')}
                        </span>
                      </div>
                      <p className="text-xs mt-0.5 text-slate-500">{t('rawKlinesDesc')}</p>
                    </div>
                  </div>

                  {/* Mode switch: Full vs Compact vs Quant */}
                  <div className="flex items-center bg-white border border-blue-200 rounded-lg p-0.5 text-xs font-medium shadow-sm flex-shrink-0 self-start sm:self-auto">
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
                      className={`px-2.5 py-1 rounded-md transition-colors ${
                        currentStyle === 'full'
                          ? 'bg-blue-600 text-white shadow-sm'
                          : 'text-slate-600 hover:text-slate-900'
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
                      className={`px-2.5 py-1 rounded-md transition-colors ${
                        currentStyle === 'compact'
                          ? 'bg-blue-600 text-white shadow-sm'
                          : 'text-slate-600 hover:text-slate-900'
                      }`}
                    >
                      {t('compactKlines')}
                    </button>
                    <button
                      type="button"
                      onClick={() =>
                        !disabled &&
                        onChange({
                          ...config,
                          klines: { ...config.klines, kline_style: 'quant', compact_mode: true },
                        })
                      }
                      disabled={disabled}
                      className={`px-2.5 py-1 rounded-md transition-colors ${
                        currentStyle === 'quant'
                          ? 'bg-blue-600 text-white shadow-sm'
                          : 'text-slate-600 hover:text-slate-900'
                      }`}
                    >
                      {t('quantKlines')}
                    </button>
                  </div>
                </div>

                {currentStyle === 'compact' && (
                  <p className="text-[11px] text-blue-700 bg-blue-100/60 p-2 rounded-md leading-relaxed border border-blue-200/60">
                    {t('compactTip')}
                  </p>
                )}
                {currentStyle === 'quant' && (
                  <p className="text-[11px] text-indigo-700 bg-indigo-100/70 p-2 rounded-md leading-relaxed border border-indigo-200/70">
                    {t('quantTip')}
                  </p>
                )}
              </div>
            )
          })()}

          {/* Timeframe Selection */}
          <div>
            <div className="flex items-center justify-between mb-2">
              <div className="flex items-center gap-2">
                <Clock className="w-3.5 h-3.5 text-slate-500" />
                <span className="text-xs font-semibold text-slate-800">{t('timeframes')}</span>
              </div>
              <div className="flex items-center gap-2">
                <span className="text-[10px] text-slate-500">{t('klineCount')}:</span>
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
                  className="w-16 px-2 py-1 rounded text-xs text-center bg-white border border-[#E2E8F0] text-slate-900 focus:border-blue-500 focus:outline-none"
                />
              </div>
            </div>
            <p className="text-[10px] mb-2 text-slate-500">{t('timeframesDesc')}</p>

            {/* Timeframe Grid */}
            <div className="space-y-1.5">
              {(['scalp', 'intraday', 'swing', 'position'] as const).map((category) => {
                const categoryTfs = allTimeframes.filter((tf) => tf.category === category)
                return (
                  <div key={category} className="flex items-center gap-2">
                    <span className="text-[10px] w-10 flex-shrink-0 font-medium" style={{ color: categoryColors[category] }}>
                      {t(category)}
                    </span>
                    <div className="flex flex-wrap gap-1">
                      {categoryTfs.map((tf) => {
                        const isSelected = selectedTimeframes.includes(tf.value)
                        const isPrimary = config.klines.primary_timeframe === tf.value
                        return (
                          <button
                            key={tf.value}
                            onClick={() => toggleTimeframe(tf.value)}
                            onDoubleClick={() => setPrimaryTimeframe(tf.value)}
                            disabled={disabled}
                            className={`px-2 py-1 rounded text-xs font-medium transition-all ${
                              isSelected ? '' : 'opacity-60 hover:opacity-100 bg-white'
                            }`}
                            style={{
                              background: isSelected ? `${categoryColors[category]}15` : '#FFFFFF',
                              border: `1px solid ${isSelected ? categoryColors[category] : '#E2E8F0'}`,
                              color: isSelected ? categoryColors[category] : '#64748B',
                              boxShadow: isPrimary ? `0 0 0 2px ${categoryColors[category]}` : undefined,
                            }}
                            title={isPrimary ? `${tf.label} (Primary)` : tf.label}
                          >
                            {tf.label}
                            {isPrimary && <span className="ml-0.5 text-[8px]">★</span>}
                          </button>
                        )
                      })}
                    </div>
                  </div>
                )
              })}
            </div>

            <div className="mt-3 pt-3 border-t border-[#E2E8F0]">
              <div className="flex items-center gap-2 mb-2">
                <span className="text-[10px] font-semibold text-slate-800">{t('perTimeframeCount')}</span>
                <span className="text-[10px] text-slate-500">{t('perTimeframeCountDesc')}</span>
              </div>
              <div className="grid grid-cols-3 gap-1.5">
                {selectedTimeframes.map((tf) => (
                  <div
                    key={tf}
                    className="flex items-center justify-between gap-1 px-2 py-1 rounded bg-[#F8FAFC] border border-[#E2E8F0]"
                  >
                    <span className="text-[10px] font-medium text-slate-600">{tf}</span>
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
                      className="w-12 px-1 py-0.5 rounded text-[10px] text-center bg-white border border-[#E2E8F0] text-slate-900 focus:border-blue-500 focus:outline-none"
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
      <div className="rounded-xl overflow-hidden bg-white border border-[#E2E8F0] shadow-sm">
        <div className="px-4 py-2.5 flex items-center gap-2 bg-[#F8FAFC] border-b border-[#E2E8F0]">
          <Activity className="w-4 h-4 text-emerald-600" />
          <span className="text-sm font-semibold text-slate-900">{t('technicalIndicators')}</span>
          <span className="text-xs text-slate-500">- {t('technicalIndicatorsDesc')}</span>
        </div>

        <div className="p-3">
          {/* Tip */}
          <div className="flex items-start gap-2 mb-3 p-2 rounded bg-emerald-50/60 border border-emerald-200">
            <Info className="w-3.5 h-3.5 mt-0.5 flex-shrink-0 text-emerald-600" />
            <p className="text-[10px] text-emerald-800">{t('aiCanCalculate')}</p>
          </div>

          {/* Indicator Grid */}
          <div className="grid grid-cols-2 gap-2">
            {[
              { key: 'enable_ema', label: 'ema', desc: 'emaDesc', color: '#2563EB', fixedPeriods: '20, 50' },
              { key: 'enable_macd', label: 'macd', desc: 'macdDesc', color: '#8B5CF6', fixedPeriods: '12, 26, 9' },
              { key: 'enable_rsi', label: 'rsi', desc: 'rsiDesc', color: '#DC2626', fixedPeriods: '7, 14' },
              { key: 'enable_atr', label: 'atr', desc: 'atrDesc', color: '#0284C7', fixedPeriods: '14' },
              { key: 'enable_boll', label: 'boll', desc: 'bollDesc', color: '#DB2777', fixedPeriods: '20, 2' },
              { key: 'enable_order_flow', label: 'orderFlow', desc: 'orderFlowDesc', color: '#F59E0B' },
            ].map(({ key, label, desc, color, fixedPeriods }) => (
              <div
                key={key}
                className="p-2.5 rounded-lg transition-all"
                style={{
                  background: config[key as keyof IndicatorConfig] ? `${color}08` : '#FFFFFF',
                  border: `1px solid ${config[key as keyof IndicatorConfig] ? `${color}40` : '#E2E8F0'}`,
                }}
              >
                <div className="flex items-center justify-between mb-1">
                  <div className="flex items-center gap-2">
                    <div className="w-2 h-2 rounded-full" style={{ background: color }} />
                    <span className="text-xs font-semibold text-slate-800">{t(label)}</span>
                  </div>
                  <input
                    type="checkbox"
                    checked={config[key as keyof IndicatorConfig] as boolean || false}
                    onChange={(e) => !disabled && onChange({ ...config, [key]: e.target.checked })}
                    disabled={disabled}
                    className="w-4 h-4 rounded accent-blue-600"
                  />
                </div>
                <p className="text-[10px] mb-1.5 text-slate-500">{t(desc)}</p>
                {fixedPeriods && config[key as keyof IndicatorConfig] && (
                  <div className="flex items-center justify-between gap-1.5 px-2 py-1 rounded text-[10px] bg-slate-50 border border-[#E2E8F0] text-slate-600">
                    <span className="inline-flex items-center gap-1 text-slate-500">
                      <Lock className="w-2.5 h-2.5" />
                      {pickLang(language, { zh: '固定周期', en: 'Fixed', ja: '固定期間', ko: '고정 주기' })}
                    </span>
                    <span className="font-mono font-semibold text-slate-800">{fixedPeriods}</span>
                  </div>
                )}
              </div>
            ))}
          </div>

          {/* Liquidation Map (ByKaranteli) */}
          <div
            className="mt-2.5 p-2.5 rounded-lg transition-all"
            style={{
              background: config.enable_liq_map ? '#8B5CF608' : '#FFFFFF',
              border: `1px solid ${config.enable_liq_map ? '#8B5CF640' : '#E2E8F0'}`,
            }}
          >
            <div className="flex items-center justify-between mb-1">
              <div className="flex items-center gap-2">
                <div className="w-2 h-2 rounded-full" style={{ background: '#8B5CF6' }} />
                <span className="text-xs font-semibold text-slate-800">{t('liqMap')}</span>
                <span className="text-[10px] px-1.5 py-0.5 rounded font-mono font-medium bg-purple-50 text-purple-700 border border-purple-200">
                  ByKaranteli 24H
                </span>
              </div>
              <input
                type="checkbox"
                checked={config.enable_liq_map || false}
                onChange={(e) => !disabled && onChange({ ...config, enable_liq_map: e.target.checked })}
                disabled={disabled}
                className="w-4 h-4 rounded accent-blue-600 cursor-pointer"
              />
            </div>
            <p className="text-[10px] text-slate-500 mb-1.5">{t('liqMapDesc')}</p>
            {config.enable_liq_map && (
              <div className="mt-2 pt-2 border-t border-purple-100/70 flex flex-col gap-1.5">
                <div className="flex items-center justify-between">
                  <label className="text-[10px] font-medium text-slate-700">
                    {t('liqMapApiKey')}
                    <span className="text-[10px] text-slate-400 font-normal ml-1.5">{t('liqMapApiKeyTip')}</span>
                  </label>
                </div>
                <div className="relative flex items-center">
                  <input
                    type={showApiKey ? 'text' : 'password'}
                    value={config.liq_map_api_key || ''}
                    onChange={(e) => !disabled && onChange({ ...config, liq_map_api_key: e.target.value.trim() })}
                    disabled={disabled}
                    placeholder={t('liqMapApiKeyPlaceholder')}
                    className="w-full pl-2.5 pr-8 py-1.5 rounded text-[11px] bg-white border border-[#E2E8F0] text-slate-900 focus:border-purple-500 focus:outline-none placeholder:text-slate-400 font-mono"
                  />
                  <button
                    type="button"
                    onClick={() => setShowApiKey(!showApiKey)}
                    className="absolute right-2 text-slate-400 hover:text-slate-600 focus:outline-none"
                    title={showApiKey
                      ? pickLang(language, { zh: '隐藏', en: 'Hide', ja: '非表示', ko: '숨기기' })
                      : pickLang(language, { zh: '显示', en: 'Show', ja: '表示', ko: '보기' })}
                  >
                    {showApiKey ? <EyeOff className="w-3.5 h-3.5" /> : <Eye className="w-3.5 h-3.5" />}
                  </button>
                </div>
              </div>
            )}
          </div>
        </div>
      </div>

      {/* ============================================ */}
      {/* Section 3: Market Sentiment & Benchmark     */}
      {/* ============================================ */}
      <div className="rounded-xl overflow-hidden bg-white border border-[#E2E8F0] shadow-sm">
        <div className="px-4 py-2.5 flex items-center gap-2 bg-[#F8FAFC] border-b border-[#E2E8F0]">
          <TrendingUp className="w-4 h-4 text-emerald-600" />
          <span className="text-sm font-semibold text-slate-900">{t('marketSentiment')}</span>
          <span className="text-xs text-slate-500">- {t('marketSentimentDesc')}</span>
        </div>

        <div className="p-3 space-y-2">
          {/* BTC Benchmark */}
          <div
            className="p-2.5 rounded-lg transition-all"
            style={{
              background: config.enable_btc_benchmark !== false ? '#F59E0B08' : '#FFFFFF',
              border: `1px solid ${config.enable_btc_benchmark !== false ? '#F59E0B40' : '#E2E8F0'}`,
            }}
          >
            <div className="flex items-center justify-between mb-1">
              <div className="flex items-center gap-2">
                <div className="w-2 h-2 rounded-full" style={{ background: '#F59E0B' }} />
                <span className="text-xs font-semibold text-slate-800">{t('btcBenchmark')}</span>
                <span className="text-[10px] px-1.5 py-0.5 rounded font-mono font-medium bg-amber-50 text-amber-700 border border-amber-200">
                  BTC Benchmark
                </span>
              </div>
              <input
                type="checkbox"
                checked={config.enable_btc_benchmark !== false}
                onChange={(e) => !disabled && onChange({ ...config, enable_btc_benchmark: e.target.checked })}
                disabled={disabled}
                className="w-4 h-4 rounded accent-blue-600 cursor-pointer"
              />
            </div>
            <p className="text-[10px] text-slate-500">{t('btcBenchmarkDesc')}</p>
          </div>

          <div className="grid grid-cols-2 gap-2">
            {[
              { key: 'enable_oi', label: 'oi', desc: 'oiDesc', color: '#059669' },
              { key: 'enable_funding_rate', label: 'fundingRate', desc: 'fundingRateDesc', color: '#D97706' },
            ].map(({ key, label, desc, color }) => (
              <div
                key={key}
                className="p-2.5 rounded-lg transition-all"
                style={{
                  background: config[key as keyof IndicatorConfig] ? `${color}08` : '#FFFFFF',
                  border: `1px solid ${config[key as keyof IndicatorConfig] ? `${color}40` : '#E2E8F0'}`,
                }}
              >
                <div className="flex items-center justify-between mb-1">
                  <div className="flex items-center gap-2">
                    <div className="w-2 h-2 rounded-full" style={{ background: color }} />
                    <span className="text-xs font-semibold text-slate-800">{t(label)}</span>
                  </div>
                  <input
                    type="checkbox"
                    checked={config[key as keyof IndicatorConfig] as boolean || false}
                    onChange={(e) => !disabled && onChange({ ...config, [key]: e.target.checked })}
                    disabled={disabled}
                    className="w-4 h-4 rounded accent-blue-600"
                  />
                </div>
                <p className="text-[10px] text-slate-500">{t(desc)}</p>
              </div>
            ))}
          </div>
        </div>
      </div>
    </div>
  )
}
