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
      marketSentiment: { zh: '市场情绪', en: 'Market Sentiment', ja: '市場センチメント', ko: '시장 심리' },
      marketSentimentDesc: { zh: '持仓量、资金费率等市场情绪数据', en: 'OI, funding rate and market sentiment data', ja: '建玉残高・資金調達率などのセンチメント指標', ko: '미결제약정, 펀딩비 등 시장 심리 지표' },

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
      klineMode: { zh: 'K 线呈现模式', en: 'K-line Presentation Mode', ja: 'ローソク足表示モード', ko: '캔들 표시 모드' },
      klineModeDesc: { zh: '控制注入 Prompt 的 K 线数据精细度', en: 'Control K-line granularity injected into prompt', ja: 'プロンプトへ注入するローソク足データの粒度を調整', ko: '프롬프트에 주입되는 캔들 데이터의 정밀도 제어' },
      compactMode: { zh: '精简模式 (推荐)', en: 'Compact Mode (Recommended)', ja: 'コンパクトモード（推奨）', ko: '컴팩트 모드 (권장)' },
      compactModeDesc: {
        zh: '提炼价格区间与数学分位，仅输出最新 5 根微观 K 线，缩减 ~75% Token 并保留极值',
        en: 'Extracts range & quantile, outputs last 5 bars, saves ~75% tokens',
        ja: '価格レンジと分位点を抽出し直近5本のみ出力（トークン約75%削減）',
        ko: '가격 범위와 분위수를 추출해 최근 5개 봉만 출력 (토큰 약 75% 절감)',
      },
      fullMode: { zh: '完整模式', en: 'Full Mode', ja: 'フルモード', ko: '전체 모드' },
      fullModeDesc: {
        zh: '输出所选周期的全量 K 线矩阵 (30~100 根)，适合需要长序列原始历史做全局推演',
        en: 'Outputs full K-line matrix (30~100 bars) for long-sequence global reasoning',
        ja: '選択した時間足の全量マトリクス (30〜100本) を出力（長系列の全体推論向け）',
        ko: '선택한 주기의 전체 캔들 매트릭스(30~100개) 출력 (장기 시계열 전체 추론용)',
      },
      fullData: { zh: '全量矩阵', en: 'Full Matrix', ja: '全量マトリクス', ko: '전체 매트릭스' },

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
        zh: '1h/15m/4h/24h 主动买卖净流 + 现合约背离 + 实时多所强平流',
        en: '1h/15m/4h/24h taker delta + Spot vs Perp divergence + Live Liq Flow',
        ja: '1h/15m/4h/24h テイカー純売買 + 現物先物乖離 + リアルタイム清算フロー',
        ko: '1h/15m/4h/24h 테이커 순델타 + 현물·선물 괴리 + 실시간 강제청산 플로우',
      },
      volume: { zh: '成交量', en: 'Volume', ja: '出来高', ko: '거래량' },
      volumeDesc: { zh: '交易量分析', en: 'Trading volume analysis', ja: '出来高分析', ko: '거래량 분석' },
      oi: { zh: '持仓量', en: 'Open Interest', ja: '建玉残高 (OI)', ko: '미결제약정 (OI)' },
      oiDesc: { zh: '合约未平仓量', en: 'Futures open interest', ja: '先物未決済建玉残高', ko: '선물 미결제약정 규모' },
      fundingRate: { zh: '资金费率', en: 'Funding Rate', ja: '資金調達率 (FR)', ko: '펀딩비 (FR)' },
      fundingRateDesc: {
        zh: '永续资金费率、BN/BYB/OKX 跨所对比与交割季度基差',
        en: 'Perpetual funding rate, BN/BYB/OKX cross-exchange spread & quarterly basis',
        ja: '無期限資金調達率、BN/BYB/OKX 取引所間比較・四半期ベーシス',
        ko: '무기한 펀딩비, BN/BYB/OKX 거래소 간 스프레드 및 분기물 베이시스',
      },
      macroRisk: {
        zh: '宏观风险 (QQQ/DXY/VIX/US10Y + 轮动)',
        en: 'Macro Risk (QQQ/DXY/VIX/US10Y + Rotation)',
        ja: 'マクロリスク (QQQ/DXY/VIX/US10Y + ローテーション)',
        ko: '매크로 리스크 (QQQ/DXY/VIX/US10Y + 로테이션)',
      },
      macroRiskDesc: {
        zh: 'QQQ、DXY、VIX、美债10Y与 BTC.D / ETH/BTC 轮动（免 Key，休市标注）',
        en: 'QQQ, DXY, VIX, US10Y plus BTC.D / ETH/BTC rotation (keyless)',
        ja: 'QQQ・DXY・VIX・米10年債と BTC.D / ETH/BTC ローテーション（キー不要）',
        ko: 'QQQ·DXY·VIX·미국 10년물 및 BTC.D / ETH/BTC 로테이션 (키 불필요)',
      },
      deribitOptions: { zh: 'Deribit BTC/ETH 期权', en: 'Deribit BTC/ETH Options', ja: 'Deribit BTC/ETH オプション', ko: 'Deribit BTC/ETH 옵션' },
      deribitOptionsDesc: {
        zh: 'OI 墙、最大痛点、DVOL / IV-RV / 25d Skew 与 Est. GEX（仅 BTC/ETH）',
        en: 'OI walls, Max Pain, DVOL / IV-RV / 25d Skew & Est. GEX (BTC/ETH only)',
        ja: 'OIウォール・Max Pain・DVOL / IV-RV / 25d Skew・Est. GEX（BTC/ETHのみ）',
        ko: 'OI 월·Max Pain·DVOL / IV-RV / 25d Skew 및 Est. GEX (BTC/ETH 전용)',
      },

      // Common settings
      duration: { zh: '周期', en: 'Duration', ja: '期間', ko: '기간' },
      limit: { zh: '数量', en: 'Limit', ja: '本数', ko: '개수' },

      // Tips
      aiCanCalculate: {
        zh: '💡 提示：指标采用行业标准参数预计算，开启后直接注入上下文供 AI 决策',
        en: '💡 Tip: Indicators are pre-calculated with industry-standard parameters and injected into context for AI',
        ja: '💡 ヒント：各指標は標準パラメータで事前計算され、AIの判断コンテキストへ直接注入されます',
        ko: '💡 팁: 지표는 업계 표준 파라미터로 사전 계산되어 AI 판단 컨텍스트에 직접 주입됩니다',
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
          {/* Raw Klines - Required, Always On */}
          <div className="flex items-center justify-between p-3 rounded-lg bg-blue-50/70 border border-blue-200">
            <div className="flex items-center gap-3">
              <div className="w-8 h-8 rounded-lg flex items-center justify-center bg-blue-100">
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
            <input
              type="checkbox"
              checked={true}
              disabled={true}
              className="w-5 h-5 rounded accent-blue-600 cursor-not-allowed"
            />
          </div>

          {/* Kline Presentation Mode (Full vs Compact) */}
          <div className="p-3 rounded-lg bg-[#F8FAFC] border border-[#E2E8F0]">
            <div className="flex items-center justify-between mb-2">
              <div className="flex items-center gap-1.5">
                <span className="text-xs font-semibold text-slate-800">{t('klineMode')}</span>
                <span className="text-[10px] text-slate-500">- {t('klineModeDesc')}</span>
              </div>
            </div>
            <div className="grid grid-cols-2 gap-2">
              <button
                type="button"
                onClick={() => !disabled && onChange({ ...config, kline_mode: 'compact' })}
                disabled={disabled}
                className={`p-2.5 rounded-lg text-left border transition-all ${
                  (config.kline_mode || 'full') === 'compact'
                    ? 'bg-blue-50/70 border-blue-500 ring-1 ring-blue-500 shadow-sm'
                    : 'bg-white border-[#E2E8F0] hover:border-slate-300'
                }`}
              >
                <div className="flex items-center justify-between mb-1">
                  <span className={`text-xs font-bold ${
                    (config.kline_mode || 'full') === 'compact' ? 'text-blue-900' : 'text-slate-800'
                  }`}>
                    {t('compactMode')}
                  </span>
                  <span className="text-[10px] font-medium px-1.5 py-0.5 rounded bg-emerald-100 text-emerald-700">
                    -75% Token
                  </span>
                </div>
                <p className="text-[10px] text-slate-500 leading-relaxed">
                  {t('compactModeDesc')}
                </p>
              </button>

              <button
                type="button"
                onClick={() => !disabled && onChange({ ...config, kline_mode: 'full' })}
                disabled={disabled}
                className={`p-2.5 rounded-lg text-left border transition-all ${
                  (config.kline_mode || 'full') === 'full'
                    ? 'bg-blue-50/70 border-blue-500 ring-1 ring-blue-500 shadow-sm'
                    : 'bg-white border-[#E2E8F0] hover:border-slate-300'
                }`}
              >
                <div className="flex items-center justify-between mb-1">
                  <span className={`text-xs font-bold ${
                    (config.kline_mode || 'full') === 'full' ? 'text-blue-900' : 'text-slate-800'
                  }`}>
                    {t('fullMode')}
                  </span>
                  <span className="text-[10px] font-medium px-1.5 py-0.5 rounded bg-slate-100 text-slate-600">
                    {t('fullData')}
                  </span>
                </div>
                <p className="text-[10px] text-slate-500 leading-relaxed">
                  {t('fullModeDesc')}
                </p>
              </button>
            </div>
          </div>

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
              { key: 'enable_ema', label: 'ema', desc: 'emaDesc', color: '#2563EB', params: '20, 50' },
              { key: 'enable_macd', label: 'macd', desc: 'macdDesc', color: '#8B5CF6', params: '12, 26, 9' },
              { key: 'enable_rsi', label: 'rsi', desc: 'rsiDesc', color: '#DC2626', params: '7, 14' },
              { key: 'enable_atr', label: 'atr', desc: 'atrDesc', color: '#0284C7', params: '14' },
              { key: 'enable_boll', label: 'boll', desc: 'bollDesc', color: '#DB2777', params: '20, 2.0' },
              { key: 'enable_order_flow', label: 'orderFlow', desc: 'orderFlowDesc', color: '#F59E0B', params: '1h, 15m' },
            ].map(({ key, label, desc, color, params }) => (
              <div
                key={key}
                className="p-2.5 rounded-lg transition-all"
                style={{
                  background: config[key as keyof IndicatorConfig] ? `${color}08` : '#FFFFFF',
                  border: `1px solid ${config[key as keyof IndicatorConfig] ? `${color}40` : '#E2E8F0'}`,
                }}
              >
                <div className="flex items-center justify-between mb-1.5">
                  <div className="flex items-center gap-1.5 min-w-0">
                    <div className="w-2 h-2 rounded-full flex-shrink-0" style={{ background: color }} />
                    <span className="text-xs font-semibold text-slate-800 truncate">{t(label)}</span>
                    <span className="inline-flex items-center gap-1 text-[10px] font-mono px-1.5 py-0.5 rounded bg-slate-100 text-slate-500 border border-slate-200 flex-shrink-0">
                      <Lock className="w-2.5 h-2.5" />
                      {params}
                    </span>
                  </div>
                  <input
                    type="checkbox"
                    checked={config[key as keyof IndicatorConfig] as boolean || false}
                    onChange={(e) => !disabled && onChange({ ...config, [key]: e.target.checked })}
                    disabled={disabled}
                    className="w-4 h-4 rounded accent-blue-600 flex-shrink-0 ml-2"
                  />
                </div>
                <p className="text-[10px] text-slate-500 leading-relaxed">{t(desc)}</p>
              </div>
            ))}
          </div>
        </div>
      </div>

      {/* ============================================ */}
      {/* Section 3: Market Sentiment                 */}
      {/* ============================================ */}
      <div className="rounded-xl overflow-hidden bg-white border border-[#E2E8F0] shadow-sm">
        <div className="px-4 py-2.5 flex items-center gap-2 bg-[#F8FAFC] border-b border-[#E2E8F0]">
          <TrendingUp className="w-4 h-4 text-emerald-600" />
          <span className="text-sm font-semibold text-slate-900">{t('marketSentiment')}</span>
          <span className="text-xs text-slate-500">- {t('marketSentimentDesc')}</span>
        </div>

        <div className="p-3">
          <div className="grid grid-cols-2 gap-2">
            {[
              { key: 'enable_oi', label: 'oi', desc: 'oiDesc', color: '#059669', defaultOn: false },
              { key: 'enable_funding_rate', label: 'fundingRate', desc: 'fundingRateDesc', color: '#D97706', defaultOn: false },
              { key: 'enable_macro_risk', label: 'macroRisk', desc: 'macroRiskDesc', color: '#2563EB', defaultOn: true },
              { key: 'enable_deribit_options', label: 'deribitOptions', desc: 'deribitOptionsDesc', color: '#7C3AED', defaultOn: true },
            ].map(({ key, label, desc, color, defaultOn }) => {
              const rawVal = config[key as keyof IndicatorConfig] as boolean | undefined
              const isChecked = defaultOn ? rawVal !== false : Boolean(rawVal)
              return (
                <div
                  key={key}
                  className="p-2.5 rounded-lg transition-all"
                  style={{
                    background: isChecked ? `${color}08` : '#FFFFFF',
                    border: `1px solid ${isChecked ? `${color}40` : '#E2E8F0'}`,
                  }}
                >
                  <div className="flex items-center justify-between mb-1">
                    <div className="flex items-center gap-2">
                      <div className="w-2 h-2 rounded-full" style={{ background: color }} />
                      <span className="text-xs font-semibold text-slate-800">{t(label)}</span>
                    </div>
                    <input
                      type="checkbox"
                      checked={isChecked}
                      onChange={(e) => !disabled && onChange({ ...config, [key]: e.target.checked })}
                      disabled={disabled}
                      className="w-4 h-4 rounded accent-blue-600"
                    />
                  </div>
                  <p className="text-[10px] text-slate-500">{t(desc)}</p>
                </div>
              )
            })}
          </div>
        </div>
      </div>
    </div>
  )
}
