import { Shield, AlertTriangle } from 'lucide-react'
import { pickLang } from '../../i18n/translations'
import type { RiskControlConfig } from '../../types'

interface RiskControlEditorProps {
  config: RiskControlConfig
  onChange: (config: RiskControlConfig) => void
  disabled?: boolean
  language: string
}

export function RiskControlEditor({
  config,
  onChange,
  disabled,
  language,
}: RiskControlEditorProps) {
  const t = (key: string) => {
    const translations: Record<string, { zh: string; en: string; ja: string; ko: string }> = {
      positionLimits: { zh: '仓位限制', en: 'Position Limits', ja: '建玉制限', ko: '포지션 제한' },
      maxPositions: { zh: '最大持仓数量', en: 'Max Positions', ja: '最大保有ポジション数', ko: '최대 보유 포지션 수' },
      maxPositionsDesc: {
        zh: '同时持有的最大币种数量',
        en: 'Maximum coins held simultaneously',
        ja: '同時に保有できる最大銘柄数',
        ko: '동시에 보유할 수 있는 최대 코인 수',
      },
      tradingLeverage: {
        zh: '交易杠杆（交易所杠杆）',
        en: 'Trading Leverage (Exchange)',
        ja: '取引レバレッジ（取引所設定）',
        ko: '거래 레버리지 (거래소 설정)',
      },
      maxLeverage: {
        zh: '交易杠杆（交易所杠杆）',
        en: 'Trading Leverage (Exchange)',
        ja: '取引レバレッジ（取引所設定）',
        ko: '거래 레버리지 (거래소 설정)',
      },
      maxLeverageDesc: {
        zh: '交易所开仓使用的最大杠杆倍数',
        en: 'Max exchange leverage for opening positions',
        ja: '取引所での新規建玉に適用する最大レバレッジ倍率',
        ko: '거래소 포지션 진입 시 적용할 최대 레버리지 배율',
      },
      positionValueRatio: {
        zh: '单币最大持仓倍数（倍净值）',
        en: 'Max Position Multiplier (x Equity)',
        ja: '単一銘柄の最大建玉倍率（資産比）',
        ko: '종목당 최대 포지션 배수 (순자산 대비)',
      },
      positionValueRatioDesc: {
        zh: '单币最大名义价值 = 账户净值 × 该倍数，由代码强制执行上限',
        en: 'Single position notional value = equity × multiplier, enforced by code',
        ja: '単一銘柄の最大名目価値 = 口座純資産 × 倍率（コード強制上限）',
        ko: '종목당 최대 명목 가치 = 계좌 순자산 × 배수 (코드 강제 상한)',
      },
      maxPositionValueRatio: {
        zh: '单币最大持仓倍数（倍净值）',
        en: 'Max Position Multiplier (x Equity)',
        ja: '単一銘柄の最大建玉倍率（資産比）',
        ko: '종목당 최대 포지션 배수 (순자산 대비)',
      },
      maxPositionValueRatioDesc: {
        zh: '单币最大名义价值 = 账户净值 × 该倍数',
        en: 'Max notional value = equity × this multiplier',
        ja: '最大名目価値 = 口座純資産 × この倍率',
        ko: '최대 명목 가치 = 계좌 순자산 × 이 배수',
      },
      riskParameters: { zh: '风险参数', en: 'Risk Parameters', ja: 'リスクパラメータ', ko: '리스크 파라미터' },
      minRiskReward: { zh: '最小风险回报比', en: 'Min Risk/Reward Ratio', ja: '最小リスクリワード比', ko: '최소 손익비' },
      minRiskRewardDesc: {
        zh: '开仓要求的最低盈亏比',
        en: 'Minimum profit ratio for opening',
        ja: '新規エントリーに求められる最小損益比',
        ko: '진입 시 요구되는 최소 손익 비율',
      },
      maxMarginUsage: {
        zh: '最大保证金使用率（代码强制）',
        en: 'Max Margin Usage (CODE ENFORCED)',
        ja: '最大証拠金使用率（コード強制）',
        ko: '최대 증거금 사용률 (코드 강제)',
      },
      maxMarginUsageDesc: {
        zh: '保证金使用率上限，由代码强制执行',
        en: 'Maximum margin utilization, enforced by code',
        ja: '証拠金使用率の上限（コードで強制執行）',
        ko: '증거금 사용률 상한 (코드에서 강제 적용)',
      },
      reentryCooldown: {
        zh: '同向复入冷静期（代码强制）',
        en: 'Re-entry Cooldown (CODE ENFORCED)',
        ja: '同方向再エントリー冷却時間（コード強制）',
        ko: '동일 방향 재진입 쿨다운 (코드 강제)',
      },
      reentryCooldownDesc: {
        zh: '平仓后同一币种同向再次开仓的冷却分钟数（默认 15，填 0 禁用）',
        en: 'Minutes before reopening same coin & side (default 15, 0 to disable)',
        ja: '決済後に同銘柄・同方向へ再エントリーするまでの待機分数（既定15、0で無効）',
        ko: '청산 후 동일 코인·동일 방향 재진입 대기 시간(분) (기본 15, 0 입력 시 비활성화)',
      },
      entryRequirements: { zh: '开仓要求', en: 'Entry Requirements', ja: 'エントリー要件', ko: '진입 요건' },
      minPositionSize: { zh: '最小开仓金额', en: 'Min Position Size', ja: '最小建玉金額', ko: '최소 진입 금액' },
      minPositionSizeDesc: {
        zh: 'USDT 最小名义价值',
        en: 'Minimum notional value in USDT',
        ja: 'USDT建て最小名目価値',
        ko: 'USDT 기준 최소 명목 가치',
      },
      minConfidence: { zh: '最小信心度', en: 'Min Confidence', ja: '最小確信度', ko: '최소 신뢰도' },
      minConfidenceDesc: {
        zh: 'AI 开仓信心度阈值',
        en: 'AI confidence threshold for entry',
        ja: 'AIエントリー確信度のしきい値',
        ko: 'AI 진입 신뢰도 임계값',
      },
    }
    const entry = translations[key]
    return entry ? pickLang(language, entry) : key
  }

  const updateField = <K extends keyof RiskControlConfig>(
    key: K,
    value: RiskControlConfig[K]
  ) => {
    if (!disabled) {
      onChange({ ...config, [key]: value })
    }
  }

  const currentLeverage = config.max_leverage ?? config.altcoin_max_leverage ?? config.btc_eth_max_leverage ?? 5
  const currentPosRatio = config.max_position_value_ratio ?? config.altcoin_max_position_value_ratio ?? config.btc_eth_max_position_value_ratio ?? 1

  const handleLeverageChange = (val: number) => {
    if (disabled) return
    const newConfig: RiskControlConfig = {
      ...config,
      max_leverage: val,
      btc_eth_max_leverage: val,
      altcoin_max_leverage: val,
    }
    if (currentPosRatio > val) {
      newConfig.max_position_value_ratio = val
      newConfig.btc_eth_max_position_value_ratio = val
      newConfig.altcoin_max_position_value_ratio = val
    }
    onChange(newConfig)
  }

  const handlePosRatioChange = (val: number) => {
    if (disabled) return
    const clampedVal = Math.min(val, currentLeverage)
    onChange({
      ...config,
      max_position_value_ratio: clampedVal,
      btc_eth_max_position_value_ratio: clampedVal,
      altcoin_max_position_value_ratio: clampedVal,
    })
  }

  return (
    <div className="space-y-6">
      {/* Position Limits */}
      <div>
        <div className="flex items-center gap-2 mb-4">
          <Shield className="w-5 h-5 text-blue-600" />
          <h3 className="font-semibold text-slate-900">
            {t('positionLimits')}
          </h3>
        </div>

        <div className="grid grid-cols-1 gap-4 mb-4">
          <div className="p-4 rounded-xl bg-white border border-[#E2E8F0] shadow-sm">
            <label className="block text-sm font-semibold mb-1 text-slate-800">
              {t('maxPositions')}
            </label>
            <p className="text-xs mb-2 text-slate-500">
              {t('maxPositionsDesc')}
            </p>
            <input
              type="number"
              value={config.max_positions ?? 3}
              onChange={(e) =>
                updateField('max_positions', parseInt(e.target.value) || 3)
              }
              disabled={disabled}
              min={1}
              max={10}
              className="w-32 px-3 py-2 rounded-lg bg-white border border-[#E2E8F0] text-slate-900 focus:border-blue-500 focus:outline-none text-sm"
            />
          </div>
        </div>

        {/* Trading Leverage (Exchange) */}
        <div className="grid grid-cols-1 gap-4 mb-4">
          <div className="p-4 rounded-xl bg-white border border-[#E2E8F0] shadow-sm">
            <div className="flex items-center justify-between mb-1">
              <label className="block text-sm font-semibold text-slate-800">
                {t('maxLeverage')}
              </label>
              <span className="font-mono font-bold text-blue-600 text-sm">
                {currentLeverage}x
              </span>
            </div>
            <p className="text-xs mb-2.5 text-slate-500">
              {t('maxLeverageDesc')}
            </p>
            <div className="flex items-center gap-2">
              <input
                type="range"
                value={currentLeverage}
                onChange={(e) => handleLeverageChange(parseInt(e.target.value) || 5)}
                disabled={disabled}
                min={1}
                max={20}
                className="flex-1 accent-blue-600"
              />
            </div>
          </div>
        </div>

        {/* Position Value Ratio (Risk Control - CODE ENFORCED) */}
        <div className="grid grid-cols-1 gap-4">
          <div className="p-4 rounded-xl bg-white border border-emerald-200 shadow-sm">
            <div className="flex items-center justify-between mb-1">
              <div className="flex items-center gap-2">
                <label className="block text-sm font-semibold text-slate-800">
                  {t('maxPositionValueRatio')}
                </label>
                <span className="text-[10px] px-1.5 py-0.5 rounded bg-emerald-50 text-emerald-700 font-semibold border border-emerald-200">
                  {pickLang(language, {
                    zh: '代码强制',
                    en: 'CODE ENFORCED',
                    ja: 'コード強制',
                    ko: '코드 강제',
                  })}
                </span>
              </div>
              <span className="font-mono font-bold text-emerald-600 text-sm">
                {Math.min(currentPosRatio, currentLeverage).toFixed(1)}×{' '}
                {pickLang(language, { zh: '净值', en: 'Equity', ja: '純資産', ko: '순자산' })}
              </span>
            </div>
            <p className="text-xs mb-2.5 text-slate-500">
              {t('maxPositionValueRatioDesc')}
              <span className="text-slate-400 ml-1">
                (
                {pickLang(language, {
                  zh: `受限于当前 ${currentLeverage}x 交易杠杆，上限为 ${currentLeverage}× 净值`,
                  en: `Capped at current ${currentLeverage}x leverage`,
                  ja: `現在の ${currentLeverage}倍 レバレッジにより上限 ${currentLeverage}× 純資産に制限`,
                  ko: `현재 ${currentLeverage}x 레버리지로 인해 상한이 ${currentLeverage}× 순자산으로 제한됨`,
                })}
                )
              </span>
            </p>
            <div className="flex items-center gap-2">
              <input
                type="range"
                value={Math.min(currentPosRatio, currentLeverage)}
                onChange={(e) => handlePosRatioChange(parseFloat(e.target.value) || 1)}
                disabled={disabled}
                min={0.5}
                max={currentLeverage}
                step={0.5}
                className="flex-1 accent-emerald-600"
              />
            </div>
          </div>
        </div>
      </div>

      {/* Risk Parameters */}
      <div>
        <div className="flex items-center gap-2 mb-4">
          <AlertTriangle className="w-5 h-5 text-amber-500" />
          <h3 className="font-semibold text-slate-900">
            {t('riskParameters')}
          </h3>
        </div>

        <div className="grid grid-cols-1 md:grid-cols-3 gap-4">
          <div className="p-4 rounded-xl bg-white border border-[#E2E8F0] shadow-sm">
            <label className="block text-sm font-semibold mb-1 text-slate-800">
              {t('minRiskReward')}
            </label>
            <p className="text-xs mb-2 text-slate-500">
              {t('minRiskRewardDesc')}
            </p>
            <div className="flex items-center">
              <span className="text-slate-500 font-semibold">1:</span>
              <input
                type="number"
                value={config.min_risk_reward_ratio ?? 3}
                onChange={(e) =>
                  updateField('min_risk_reward_ratio', parseFloat(e.target.value) || 3)
                }
                disabled={disabled}
                min={1}
                max={10}
                step={0.5}
                className="w-20 px-3 py-2 rounded-lg bg-white border border-[#E2E8F0] text-slate-900 focus:border-blue-500 focus:outline-none ml-2 text-sm"
              />
            </div>
          </div>

          <div className="p-4 rounded-xl bg-white border border-emerald-200 shadow-sm">
            <label className="block text-sm font-semibold mb-1 text-slate-800">
              {t('maxMarginUsage')}
            </label>
            <p className="text-xs mb-2 text-slate-500">
              {t('maxMarginUsageDesc')}
            </p>
            <div className="flex items-center gap-2">
              <input
                type="range"
                value={(config.max_margin_usage ?? 0.9) * 100}
                onChange={(e) =>
                  updateField('max_margin_usage', parseInt(e.target.value) / 100)
                }
                disabled={disabled}
                min={10}
                max={100}
                className="flex-1 accent-emerald-600"
              />
              <span className="w-12 text-center font-mono font-bold text-emerald-600">
                {Math.round((config.max_margin_usage ?? 0.9) * 100)}%
              </span>
            </div>
          </div>

          <div className="p-4 rounded-xl bg-white border border-emerald-200 shadow-sm">
            <label className="block text-sm font-semibold mb-1 text-slate-800">
              {t('reentryCooldown')}
            </label>
            <p className="text-xs mb-2 text-slate-500">
              {t('reentryCooldownDesc')}
            </p>
            <div className="flex items-center">
              <input
                type="number"
                value={config.reentry_cooldown_minutes ?? 15}
                onChange={(e) => {
                  const val = parseInt(e.target.value)
                  updateField('reentry_cooldown_minutes', isNaN(val) || val < 0 ? 0 : val)
                }}
                disabled={disabled}
                min={0}
                max={1440}
                step={1}
                className="w-20 px-3 py-2 rounded-lg bg-white border border-[#E2E8F0] text-slate-900 focus:border-blue-500 focus:outline-none text-sm"
              />
              <span className="ml-2 text-slate-500 text-xs font-semibold">
                {pickLang(language, {
                  zh: '分钟 (0=关闭)',
                  en: 'min (0=off)',
                  ja: '分 (0=無効)',
                  ko: '분 (0=비활성)',
                })}
              </span>
            </div>
          </div>
        </div>
      </div>

      {/* Entry Requirements */}
      <div>
        <div className="flex items-center gap-2 mb-4">
          <Shield className="w-5 h-5 text-emerald-600" />
          <h3 className="font-semibold text-slate-900">
            {t('entryRequirements')}
          </h3>
        </div>

        <div className="grid grid-cols-2 gap-4">
          <div className="p-4 rounded-xl bg-white border border-[#E2E8F0] shadow-sm">
            <label className="block text-sm font-semibold mb-1 text-slate-800">
              {t('minPositionSize')}
            </label>
            <p className="text-xs mb-2 text-slate-500">
              {t('minPositionSizeDesc')}
            </p>
            <div className="flex items-center">
              <input
                type="number"
                value={config.min_position_size ?? 12}
                onChange={(e) =>
                  updateField('min_position_size', parseFloat(e.target.value) || 12)
                }
                disabled={disabled}
                min={10}
                max={1000}
                className="w-24 px-3 py-2 rounded-lg bg-white border border-[#E2E8F0] text-slate-900 focus:border-blue-500 focus:outline-none text-sm"
              />
              <span className="ml-2 text-slate-500 text-xs font-semibold">
                USDT
              </span>
            </div>
          </div>

          <div className="p-4 rounded-xl bg-white border border-[#E2E8F0] shadow-sm">
            <label className="block text-sm font-semibold mb-1 text-slate-800">
              {t('minConfidence')}
            </label>
            <p className="text-xs mb-2 text-slate-500">
              {t('minConfidenceDesc')}
            </p>
            <div className="flex items-center gap-2">
              <input
                type="range"
                value={config.min_confidence ?? 75}
                onChange={(e) =>
                  updateField('min_confidence', parseInt(e.target.value))
                }
                disabled={disabled}
                min={50}
                max={100}
                className="flex-1 accent-emerald-600"
              />
              <span className="w-12 text-center font-mono font-bold text-emerald-600">
                {config.min_confidence ?? 75}
              </span>
            </div>
          </div>
        </div>
      </div>
    </div>
  )
}
