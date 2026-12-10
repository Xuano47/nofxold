import { Grid, DollarSign, TrendingUp, Shield, Compass } from 'lucide-react'
import { pickLang } from '../../i18n/translations'
import type { GridStrategyConfig } from '../../types'

interface GridConfigEditorProps {
  config: GridStrategyConfig
  onChange: (config: GridStrategyConfig) => void
  disabled?: boolean
  language: string
}

// Default grid config
export const defaultGridConfig: GridStrategyConfig = {
  symbol: 'BTCUSDT',
  grid_count: 10,
  total_investment: 1000,
  leverage: 5,
  upper_price: 0,
  lower_price: 0,
  use_atr_bounds: true,
  atr_multiplier: 2.0,
  distribution: 'gaussian',
  max_drawdown_pct: 15,
  stop_loss_pct: 5,
  daily_loss_limit_pct: 10,
  use_maker_only: true,
  enable_direction_adjust: false,
  direction_bias_ratio: 0.7,
}

export function GridConfigEditor({
  config,
  onChange,
  disabled,
  language,
}: GridConfigEditorProps) {
  const t = (key: string) => {
    const translations: Record<string, { zh: string; en: string; ja: string; ko: string }> = {
      // Section titles
      tradingPair: { zh: '交易设置', en: 'Trading Setup', ja: '取引設定', ko: '거래 설정' },
      gridParameters: { zh: '网格参数', en: 'Grid Parameters', ja: 'グリッドパラメータ', ko: '그리드 파라미터' },
      priceBounds: { zh: '价格边界', en: 'Price Bounds', ja: '価格レンジ上限・下限', ko: '가격 범위 상·하한' },
      riskControl: { zh: '风险控制', en: 'Risk Control', ja: 'リスク管理', ko: '리스크 관리' },

      // Trading pair
      symbol: { zh: '交易对', en: 'Trading Pair', ja: '取引ペア', ko: '거래 페어' },
      symbolDesc: { zh: '选择要进行网格交易的交易对', en: 'Select trading pair for grid trading', ja: 'グリッド取引を行うペアを選択', ko: '그리드 매매를 실행할 거래 페어 선택' },

      // Investment
      totalInvestment: { zh: '投资金额 (USDT)', en: 'Investment (USDT)', ja: '投資金額 (USDT)', ko: '투자 금액 (USDT)' },
      totalInvestmentDesc: { zh: '网格策略的总投资金额', en: 'Total investment for grid strategy', ja: 'グリッド戦略の総投資額', ko: '그리드 전략 총 투자 금액' },
      leverage: { zh: '杠杆倍数', en: 'Leverage', ja: 'レバレッジ倍率', ko: '레버리지 배율' },
      leverageDesc: { zh: '交易使用的杠杆倍数 (1-5)', en: 'Leverage for trading (1-5)', ja: '取引に使用するレバレッジ (1-5)', ko: '거래에 사용할 레버리지 배율 (1-5)' },

      // Grid parameters
      gridCount: { zh: '网格数量', en: 'Grid Count', ja: 'グリッド本数', ko: '그리드 개수' },
      gridCountDesc: { zh: '网格层级数量 (5-50)', en: 'Number of grid levels (5-50)', ja: 'グリッド階層数 (5-50)', ko: '그리드 구간 개수 (5-50)' },
      distribution: { zh: '资金分配方式', en: 'Distribution', ja: '資金配分方式', ko: '자금 배분 방식' },
      distributionDesc: { zh: '网格层级的资金分配方式', en: 'Fund allocation across grid levels', ja: '各グリッド階層への資金配分方式', ko: '각 그리드 구간별 자금 배분 방식' },
      uniform: { zh: '均匀分配', en: 'Uniform', ja: '均等配分', ko: '균등 배분' },
      gaussian: { zh: '高斯分配 (推荐)', en: 'Gaussian (Recommended)', ja: 'ガウス配分（推奨）', ko: '가우시안 배분 (권장)' },
      pyramid: { zh: '金字塔分配', en: 'Pyramid', ja: 'ピラミッド配分', ko: '피라미드 배분' },

      // Price bounds
      useAtrBounds: { zh: '自动计算边界 (ATR)', en: 'Auto-calculate Bounds (ATR)', ja: '境界自動算出 (ATR)', ko: '범위 자동 계산 (ATR)' },
      useAtrBoundsDesc: { zh: '基于 ATR 自动计算网格上下边界', en: 'Auto-calculate bounds based on ATR', ja: 'ATRに基づきグリッド上下限を自動計算', ko: 'ATR 기반으로 그리드 상·하한 자동 계산' },
      atrMultiplier: { zh: 'ATR 倍数', en: 'ATR Multiplier', ja: 'ATR 倍率', ko: 'ATR 배수' },
      atrMultiplierDesc: { zh: '边界距离当前价格的 ATR 倍数', en: 'ATR multiplier for bounds distance', ja: '現在価格からのレンジ幅ATR倍率', ko: '현재 가격 대비 경계 거리 ATR 배수' },
      upperPrice: { zh: '上边界价格', en: 'Upper Price', ja: '上限価格', ko: '상한가' },
      upperPriceDesc: { zh: '网格上边界价格 (0=自动计算)', en: 'Grid upper bound (0=auto)', ja: 'グリッド上限価格（0=自動算出）', ko: '그리드 상한 가격 (0=자동 계산)' },
      lowerPrice: { zh: '下边界价格', en: 'Lower Price', ja: '下限価格', ko: '하한가' },
      lowerPriceDesc: { zh: '网格下边界价格 (0=自动计算)', en: 'Grid lower bound (0=auto)', ja: 'グリッド下限価格（0=自動算出）', ko: '그리드 하한 가격 (0=자동 계산)' },

      // Risk control
      maxDrawdown: { zh: '最大回撤 (%)', en: 'Max Drawdown (%)', ja: '最大ドローダウン (%)', ko: '최대 낙폭 (%)' },
      maxDrawdownDesc: { zh: '触发紧急退出的最大回撤百分比', en: 'Max drawdown before emergency exit', ja: '緊急停止を発動する最大ドローダウン率', ko: '긴급 청산을 발동할 최대 낙폭 비율' },
      stopLoss: { zh: '止损 (%)', en: 'Stop Loss (%)', ja: '損切り (%)', ko: '손절 (%)' },
      stopLossDesc: { zh: '单仓位止损百分比', en: 'Stop loss per position', ja: '単一建玉あたりの損切り割合', ko: '단일 포지션 손절 비율' },
      dailyLossLimit: { zh: '日损失限制 (%)', en: 'Daily Loss Limit (%)', ja: '1日損失上限 (%)', ko: '일일 손실 한도 (%)' },
      dailyLossLimitDesc: { zh: '每日最大亏损百分比', en: 'Maximum daily loss percentage', ja: '1日あたりの最大許容損失率', ko: '일일 최대 허용 손실 비율' },
      useMakerOnly: { zh: '仅使用 Maker 订单', en: 'Maker Only Orders', ja: 'Maker注文のみ使用', ko: 'Maker 주문만 사용' },
      useMakerOnlyDesc: { zh: '使用限价单以降低手续费', en: 'Use limit orders for lower fees', ja: '手数料削減のため指値注文のみを使用', ko: '수수료 절감을 위해 지정가 주문만 사용' },

      // Direction adjustment
      directionAdjust: { zh: '方向自动调整', en: 'Direction Auto-Adjust', ja: '売買方向自動調整', ko: '방향 자동 조정' },
      enableDirectionAdjust: { zh: '启用方向调整', en: 'Enable Direction Adjust', ja: '方向調整を有効化', ko: '방향 조정 활성화' },
      enableDirectionAdjustDesc: { zh: '根据箱体突破自动调整网格方向', en: 'Auto-adjust grid direction based on box breakouts', ja: 'ボックスブレイクに応じてグリッド方向を自動調整', ko: '박스권 돌파에 따라 그리드 방향 자동 조정' },
      directionBiasRatio: { zh: '偏向强度', en: 'Bias Strength', ja: 'バイアス強度', ko: '편향 강도' },
      directionBiasRatioDesc: { zh: '偏多/偏空模式的强度', en: 'Strength for long_bias/short_bias modes', ja: '強気/弱気バイアスモードの傾き強度', ko: '롱/숏 편향 모드의 비중 강도' },
      directionBiasExplain: {
        zh: '偏多模式：X%买 + (100-X)%卖 | 偏空模式：(100-X)%买 + X%卖',
        en: 'Long bias: X% buy + (100-X)% sell | Short bias: (100-X)% buy + X% sell',
        ja: '強気傾き：買 X% + 売 (100-X)% ｜ 弱気傾き：買 (100-X)% + 売 X%',
        ko: '롱 편향: 매수 X% + 매도 (100-X)% | 숏 편향: 매수 (100-X)% + 매도 X%',
      },
      directionExplain: {
        zh: '短期箱体突破 → 偏向，中期箱体突破 → 全仓，价格回归 → 逐步恢复中性',
        en: 'Short box breakout → bias, Mid box breakout → full, Price return → gradually recover to neutral',
        ja: '短期ブレイク→傾き調整、中期ブレイク→片側集中、レンジ回帰→段階的に中立へ復帰',
        ko: '단기 박스권 돌파 → 편향, 중기 박스권 돌파 → 단일 방향 집중, 가격 회귀 → 점진적 중립 복귀',
      },
      directionModes: { zh: '方向模式说明', en: 'Direction Modes', ja: '方向モード説明', ko: '방향 모드 안내' },
      modeNeutral: { zh: '中性：50%买 + 50%卖（默认）', en: 'Neutral: 50% buy + 50% sell (default)', ja: '中立：買50% + 売50%（デフォルト）', ko: '중립: 매수 50% + 매도 50% (기본)' },
      modeLongBias: { zh: '偏多：X%买 + (100-X)%卖', en: 'Long Bias: X% buy + (100-X)% sell', ja: '強気傾き：買X% + 売(100-X)%', ko: '롱 편향: 매수 X% + 매도 (100-X)%' },
      modeLong: { zh: '全多：100%买 + 0%卖', en: 'Long: 100% buy + 0% sell', ja: 'ロング専念：買100% + 売0%', ko: '전액 롱: 매수 100% + 매도 0%' },
      modeShortBias: { zh: '偏空：(100-X)%买 + X%卖', en: 'Short Bias: (100-X)% buy + X% sell', ja: '弱気傾き：買(100-X)% + 売X%', ko: '숏 편향: 매수 (100-X)% + 매도 X%' },
      modeShort: { zh: '全空：0%买 + 100%卖', en: 'Short: 0% buy + 100% sell', ja: 'ショート専念：買0% + 売100%', ko: '전액 숏: 매수 0% + 매도 100%' },
      longBiasLabel: { zh: '偏多 / Long Bias: ', en: 'Long Bias: ', ja: '強気バイアス: ', ko: '롱 편향: ' },
      shortBiasLabel: { zh: '偏空 / Short Bias: ', en: 'Short Bias: ', ja: '弱気バイアス: ', ko: '숏 편향: ' },
      buyWord: { zh: '买', en: 'Buy', ja: '買', ko: '매수' },
      sellWord: { zh: '卖', en: 'Sell', ja: '売', ko: '매도' },
    }
    const entry = translations[key]
    return entry ? pickLang(language, entry) : key
  }

  const updateField = <K extends keyof GridStrategyConfig>(
    key: K,
    value: GridStrategyConfig[K]
  ) => {
    if (!disabled) {
      onChange({ ...config, [key]: value })
    }
  }

  const inputStyle = {
    background: '#FFFFFF',
    border: '1px solid #E2E8F0',
    color: '#0F172A',
  }

  const sectionStyle = {
    background: '#FFFFFF',
    border: '1px solid #E2E8F0',
    boxShadow: '0 1px 2px 0 rgba(0, 0, 0, 0.05)',
  }

  return (
    <div className="space-y-6">
      {/* Trading Setup */}
      <div>
        <div className="flex items-center gap-2 mb-4">
          <DollarSign className="w-5 h-5 text-blue-600" />
          <h3 className="font-semibold text-slate-900">
            {t('tradingPair')}
          </h3>
        </div>

        <div className="grid grid-cols-1 md:grid-cols-3 gap-4">
          {/* Symbol */}
          <div className="p-4 rounded-lg" style={sectionStyle}>
            <label className="block text-sm mb-1" style={{ color: '#0F172A' }}>
              {t('symbol')}
            </label>
            <p className="text-xs mb-2" style={{ color: '#64748B' }}>
              {t('symbolDesc')}
            </p>
            <select
              value={config.symbol}
              onChange={(e) => updateField('symbol', e.target.value)}
              disabled={disabled}
              className="w-full px-3 py-2 rounded"
              style={inputStyle}
            >
              <option value="BTCUSDT">BTC/USDT</option>
              <option value="ETHUSDT">ETH/USDT</option>
              <option value="SOLUSDT">SOL/USDT</option>
              <option value="BNBUSDT">BNB/USDT</option>
              <option value="XRPUSDT">XRP/USDT</option>
              <option value="DOGEUSDT">DOGE/USDT</option>
            </select>
          </div>

          {/* Investment */}
          <div className="p-4 rounded-lg" style={sectionStyle}>
            <label className="block text-sm mb-1" style={{ color: '#0F172A' }}>
              {t('totalInvestment')}
            </label>
            <p className="text-xs mb-2" style={{ color: '#64748B' }}>
              {t('totalInvestmentDesc')}
            </p>
            <input
              type="number"
              value={config.total_investment}
              onChange={(e) => updateField('total_investment', parseFloat(e.target.value) || 1000)}
              disabled={disabled}
              min={100}
              step={100}
              className="w-full px-3 py-2 rounded"
              style={inputStyle}
            />
          </div>

          {/* Leverage */}
          <div className="p-4 rounded-lg" style={sectionStyle}>
            <label className="block text-sm mb-1" style={{ color: '#0F172A' }}>
              {t('leverage')}
            </label>
            <p className="text-xs mb-2" style={{ color: '#64748B' }}>
              {t('leverageDesc')}
            </p>
            <input
              type="number"
              value={config.leverage}
              onChange={(e) => updateField('leverage', parseInt(e.target.value) || 5)}
              disabled={disabled}
              min={1}
              max={5}
              className="w-full px-3 py-2 rounded"
              style={inputStyle}
            />
          </div>
        </div>
      </div>

      {/* Grid Parameters */}
      <div>
        <div className="flex items-center gap-2 mb-4">
          <Grid className="w-5 h-5 text-blue-600" />
          <h3 className="font-semibold text-slate-900">
            {t('gridParameters')}
          </h3>
        </div>

        <div className="grid grid-cols-1 md:grid-cols-2 gap-4">
          {/* Grid Count */}
          <div className="p-4 rounded-lg" style={sectionStyle}>
            <label className="block text-sm mb-1" style={{ color: '#0F172A' }}>
              {t('gridCount')}
            </label>
            <p className="text-xs mb-2" style={{ color: '#64748B' }}>
              {t('gridCountDesc')}
            </p>
            <input
              type="number"
              value={config.grid_count}
              onChange={(e) => updateField('grid_count', parseInt(e.target.value) || 10)}
              disabled={disabled}
              min={5}
              max={50}
              className="w-full px-3 py-2 rounded"
              style={inputStyle}
            />
          </div>

          {/* Distribution */}
          <div className="p-4 rounded-lg" style={sectionStyle}>
            <label className="block text-sm mb-1" style={{ color: '#0F172A' }}>
              {t('distribution')}
            </label>
            <p className="text-xs mb-2" style={{ color: '#64748B' }}>
              {t('distributionDesc')}
            </p>
            <select
              value={config.distribution}
              onChange={(e) => updateField('distribution', e.target.value as 'uniform' | 'gaussian' | 'pyramid')}
              disabled={disabled}
              className="w-full px-3 py-2 rounded"
              style={inputStyle}
            >
              <option value="uniform">{t('uniform')}</option>
              <option value="gaussian">{t('gaussian')}</option>
              <option value="pyramid">{t('pyramid')}</option>
            </select>
          </div>
        </div>
      </div>

      {/* Price Bounds */}
      <div>
        <div className="flex items-center gap-2 mb-4">
          <TrendingUp className="w-5 h-5 text-blue-600" />
          <h3 className="font-semibold text-slate-900">
            {t('priceBounds')}
          </h3>
        </div>

        {/* ATR Toggle */}
        <div className="p-4 rounded-lg mb-4" style={sectionStyle}>
          <div className="flex items-center justify-between">
            <div>
              <label className="block text-sm" style={{ color: '#0F172A' }}>
                {t('useAtrBounds')}
              </label>
              <p className="text-xs" style={{ color: '#64748B' }}>
                {t('useAtrBoundsDesc')}
              </p>
            </div>
            <label className="relative inline-flex items-center cursor-pointer">
              <input
                type="checkbox"
                checked={config.use_atr_bounds}
                onChange={(e) => updateField('use_atr_bounds', e.target.checked)}
                disabled={disabled}
                className="sr-only peer"
              />
              <div className="w-11 h-6 bg-slate-300 peer-focus:outline-none rounded-full peer peer-checked:after:translate-x-full rtl:peer-checked:after:-translate-x-full peer-checked:after:border-white after:content-[''] after:absolute after:top-[2px] after:start-[2px] after:bg-white after:rounded-full after:h-5 after:w-5 after:transition-all peer-checked:bg-blue-600"></div>
            </label>
          </div>
        </div>

        {config.use_atr_bounds ? (
          <div className="p-4 rounded-lg" style={sectionStyle}>
            <label className="block text-sm mb-1" style={{ color: '#0F172A' }}>
              {t('atrMultiplier')}
            </label>
            <p className="text-xs mb-2" style={{ color: '#64748B' }}>
              {t('atrMultiplierDesc')}
            </p>
            <input
              type="number"
              value={config.atr_multiplier}
              onChange={(e) => updateField('atr_multiplier', parseFloat(e.target.value) || 2.0)}
              disabled={disabled}
              min={1}
              max={5}
              step={0.5}
              className="w-32 px-3 py-2 rounded"
              style={inputStyle}
            />
          </div>
        ) : (
          <div className="grid grid-cols-1 md:grid-cols-2 gap-4">
            <div className="p-4 rounded-lg" style={sectionStyle}>
              <label className="block text-sm mb-1" style={{ color: '#0F172A' }}>
                {t('upperPrice')}
              </label>
              <p className="text-xs mb-2" style={{ color: '#64748B' }}>
                {t('upperPriceDesc')}
              </p>
              <input
                type="number"
                value={config.upper_price}
                onChange={(e) => updateField('upper_price', parseFloat(e.target.value) || 0)}
                disabled={disabled}
                min={0}
                step={0.01}
                className="w-full px-3 py-2 rounded"
                style={inputStyle}
              />
            </div>
            <div className="p-4 rounded-lg" style={sectionStyle}>
              <label className="block text-sm mb-1" style={{ color: '#0F172A' }}>
                {t('lowerPrice')}
              </label>
              <p className="text-xs mb-2" style={{ color: '#64748B' }}>
                {t('lowerPriceDesc')}
              </p>
              <input
                type="number"
                value={config.lower_price}
                onChange={(e) => updateField('lower_price', parseFloat(e.target.value) || 0)}
                disabled={disabled}
                min={0}
                step={0.01}
                className="w-full px-3 py-2 rounded"
                style={inputStyle}
              />
            </div>
          </div>
        )}
      </div>

      {/* Risk Control */}
      <div>
        <div className="flex items-center gap-2 mb-4">
          <Shield className="w-5 h-5 text-blue-600" />
          <h3 className="font-semibold text-slate-900">
            {t('riskControl')}
          </h3>
        </div>

        <div className="grid grid-cols-1 md:grid-cols-3 gap-4 mb-4">
          <div className="p-4 rounded-lg" style={sectionStyle}>
            <label className="block text-sm mb-1" style={{ color: '#0F172A' }}>
              {t('maxDrawdown')}
            </label>
            <p className="text-xs mb-2" style={{ color: '#64748B' }}>
              {t('maxDrawdownDesc')}
            </p>
            <input
              type="number"
              value={config.max_drawdown_pct}
              onChange={(e) => updateField('max_drawdown_pct', parseFloat(e.target.value) || 15)}
              disabled={disabled}
              min={5}
              max={50}
              className="w-full px-3 py-2 rounded"
              style={inputStyle}
            />
          </div>

          <div className="p-4 rounded-lg" style={sectionStyle}>
            <label className="block text-sm mb-1" style={{ color: '#0F172A' }}>
              {t('stopLoss')}
            </label>
            <p className="text-xs mb-2" style={{ color: '#64748B' }}>
              {t('stopLossDesc')}
            </p>
            <input
              type="number"
              value={config.stop_loss_pct}
              onChange={(e) => updateField('stop_loss_pct', parseFloat(e.target.value) || 5)}
              disabled={disabled}
              min={1}
              max={20}
              className="w-full px-3 py-2 rounded"
              style={inputStyle}
            />
          </div>

          <div className="p-4 rounded-lg" style={sectionStyle}>
            <label className="block text-sm mb-1" style={{ color: '#0F172A' }}>
              {t('dailyLossLimit')}
            </label>
            <p className="text-xs mb-2" style={{ color: '#64748B' }}>
              {t('dailyLossLimitDesc')}
            </p>
            <input
              type="number"
              value={config.daily_loss_limit_pct}
              onChange={(e) => updateField('daily_loss_limit_pct', parseFloat(e.target.value) || 10)}
              disabled={disabled}
              min={1}
              max={30}
              className="w-full px-3 py-2 rounded"
              style={inputStyle}
            />
          </div>
        </div>

        {/* Maker Only Toggle */}
        <div className="p-4 rounded-lg" style={sectionStyle}>
          <div className="flex items-center justify-between">
            <div>
              <label className="block text-sm" style={{ color: '#0F172A' }}>
                {t('useMakerOnly')}
              </label>
              <p className="text-xs" style={{ color: '#64748B' }}>
                {t('useMakerOnlyDesc')}
              </p>
            </div>
            <label className="relative inline-flex items-center cursor-pointer">
              <input
                type="checkbox"
                checked={config.use_maker_only}
                onChange={(e) => updateField('use_maker_only', e.target.checked)}
                disabled={disabled}
                className="sr-only peer"
              />
              <div className="w-11 h-6 bg-slate-300 peer-focus:outline-none rounded-full peer peer-checked:after:translate-x-full rtl:peer-checked:after:-translate-x-full peer-checked:after:border-white after:content-[''] after:absolute after:top-[2px] after:start-[2px] after:bg-white after:rounded-full after:h-5 after:w-5 after:transition-all peer-checked:bg-blue-600"></div>
            </label>
          </div>
        </div>
      </div>

      {/* Direction Auto-Adjust */}
      <div>
        <div className="flex items-center gap-2 mb-4">
          <Compass className="w-5 h-5 text-blue-600" />
          <h3 className="font-semibold text-slate-900">
            {t('directionAdjust')}
          </h3>
        </div>

        {/* Enable Toggle */}
        <div className="p-4 rounded-lg mb-4" style={sectionStyle}>
          <div className="flex items-center justify-between">
            <div>
              <label className="block text-sm" style={{ color: '#0F172A' }}>
                {t('enableDirectionAdjust')}
              </label>
              <p className="text-xs" style={{ color: '#64748B' }}>
                {t('enableDirectionAdjustDesc')}
              </p>
            </div>
            <label className="relative inline-flex items-center cursor-pointer">
              <input
                type="checkbox"
                checked={config.enable_direction_adjust ?? false}
                onChange={(e) => updateField('enable_direction_adjust', e.target.checked)}
                disabled={disabled}
                className="sr-only peer"
              />
              <div className="w-11 h-6 bg-slate-300 peer-focus:outline-none rounded-full peer peer-checked:after:translate-x-full rtl:peer-checked:after:-translate-x-full peer-checked:after:border-white after:content-[''] after:absolute after:top-[2px] after:start-[2px] after:bg-white after:rounded-full after:h-5 after:w-5 after:transition-all peer-checked:bg-blue-600"></div>
            </label>
          </div>
        </div>

        {config.enable_direction_adjust && (
          <>
            {/* Direction Modes Explanation */}
            <div className="p-4 rounded-lg mb-4 bg-blue-50/70 border border-blue-200">
              <p className="text-xs font-semibold mb-2 text-blue-900">
                📊 {t('directionModes')}
              </p>
              <div className="grid grid-cols-1 md:grid-cols-2 gap-2 text-xs text-slate-700">
                <div>• {t('modeNeutral')}</div>
                <div>• <span className="text-emerald-600 font-medium">{t('modeLongBias')}</span></div>
                <div>• <span className="text-emerald-600 font-medium">{t('modeLong')}</span></div>
                <div>• <span className="text-red-600 font-medium">{t('modeShortBias')}</span></div>
                <div>• <span className="text-red-600 font-medium">{t('modeShort')}</span></div>
              </div>
              <p className="text-xs mt-3 pt-2 border-t border-blue-100 text-slate-600">
                💡 {t('directionExplain')}
              </p>
            </div>

            {/* Bias Strength */}
            <div className="p-4 rounded-lg" style={sectionStyle}>
              <label className="block text-sm mb-1" style={{ color: '#0F172A' }}>
                {t('directionBiasRatio')} (X)
              </label>
              <p className="text-xs mb-1" style={{ color: '#64748B' }}>
                {t('directionBiasRatioDesc')}
              </p>
              <p className="text-xs mb-3 text-blue-600 font-medium">
                {t('directionBiasExplain')}
              </p>
              <div className="flex items-center gap-3">
                <input
                  type="range"
                  value={(config.direction_bias_ratio ?? 0.7) * 100}
                  onChange={(e) => updateField('direction_bias_ratio', parseInt(e.target.value) / 100)}
                  disabled={disabled}
                  min={55}
                  max={90}
                  step={5}
                  className="flex-1 h-2 rounded-lg appearance-none cursor-pointer bg-slate-200"
                />
                <span className="text-sm font-mono w-20 text-right text-blue-600 font-bold">
                  X = {Math.round((config.direction_bias_ratio ?? 0.7) * 100)}%
                </span>
              </div>
              <div className="mt-2 grid grid-cols-2 gap-2 text-xs">
                <div className="p-2 rounded bg-emerald-50 border border-emerald-200">
                  <span className="text-emerald-700 font-medium">{t('longBiasLabel')}</span>
                  <span style={{ color: '#0F172A' }}>
                    {Math.round((config.direction_bias_ratio ?? 0.7) * 100)}% {t('buyWord')} +{' '}
                    {Math.round((1 - (config.direction_bias_ratio ?? 0.7)) * 100)}% {t('sellWord')}
                  </span>
                </div>
                <div className="p-2 rounded bg-red-50 border border-red-200">
                  <span className="text-red-700 font-medium">{t('shortBiasLabel')}</span>
                  <span style={{ color: '#0F172A' }}>
                    {Math.round((1 - (config.direction_bias_ratio ?? 0.7)) * 100)}% {t('buyWord')} +{' '}
                    {Math.round((config.direction_bias_ratio ?? 0.7) * 100)}% {t('sellWord')}
                  </span>
                </div>
              </div>
            </div>
          </>
        )}
      </div>
    </div>
  )
}
