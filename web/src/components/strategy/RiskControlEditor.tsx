import { useEffect } from 'react'
import { Shield, AlertTriangle, Clock, TrendingDown } from 'lucide-react'
import { pickLang } from '../../i18n/translations'
import type { RiskControlConfig } from '../../types'

interface RiskControlEditorProps {
  config: RiskControlConfig
  onChange: (config: RiskControlConfig) => void
  disabled?: boolean
  language: string
  selectedTimeframes?: string[]
}

const TIMEFRAME_ORDER: Record<string, number> = {
  '1m': 1, '3m': 3, '5m': 5, '15m': 15, '30m': 30,
  '1h': 60, '2h': 120, '4h': 240, '6h': 360, '12h': 720, '1d': 1440,
}

export function RiskControlEditor({
  config,
  onChange,
  disabled,
  language,
  selectedTimeframes,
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
      // Trading leverage (exchange leverage)
      tradingLeverage: { zh: '交易杠杆（交易所杠杆）', en: 'Trading Leverage (Exchange)', ja: '取引レバレッジ（取引所設定）', ko: '거래 레버리지 (거래소)' },
      maxLeverage: { zh: '交易杠杆（交易所杠杆）', en: 'Trading Leverage (Exchange)', ja: '取引レバレッジ（取引所設定）', ko: '거래 레버리지 (거래소)' },
      maxLeverageDesc: {
        zh: '交易所开仓使用的最大杠杆倍数',
        en: 'Max exchange leverage for opening positions',
        ja: '取引所での新規建玉に適用する最大レバレッジ倍率',
        ko: '거래소 포지션 진입 시 적용할 최대 레버리지 배율',
      },
      // Position value ratio (risk control) - CODE ENFORCED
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
      reentryCooldown: { zh: '平仓冷静期', en: 'Re-entry Cooldown', ja: '決済後クールダウン', ko: '청산 후 쿨다운' },
      enableCooldown: {
        zh: '启用平仓冷静期（代码强制）',
        en: 'Enable Re-entry Cooldown (CODE ENFORCED)',
        ja: '決済後クールダウンを有効化（コード強制）',
        ko: '재진입 쿨다운 활성화 (코드 강제)',
      },
      enableCooldownDesc: {
        zh: '平仓后在冷静期内全向禁止重新开仓，防止假突破插针与左右挨耳光',
        en: 'Lock all re-entries on a closed symbol during cooldown to prevent whipsaws',
        ja: '決済後のクールダウン期間中は同銘柄への再エントリーを全方向でロックし、ダマシ・往復ビンタを防ぎます',
        ko: '청산 후 쿨다운 기간 동안 해당 종목의 모든 방향 재진입을 잠가 휩쏘 손실을 방지합니다',
      },
      cooldownDuration: { zh: '冷静期时长', en: 'Cooldown Duration', ja: 'クールダウン時間', ko: '쿨다운 시간' },
      cooldownDurationDesc: {
        zh: '平仓后锁定新开仓的等待分钟数（默认 15 分钟）',
        en: 'Minutes to lock new entries after closing (default: 15 min)',
        ja: '決済後に新規エントリーをロックする待機分数（既定: 15分）',
        ko: '청산 후 신규 진입을 잠그는 대기 분 수 (기본: 15분)',
      },
      minHoldDuration: { zh: '最低持仓锁定', en: 'Minimum Hold Duration', ja: '最小保有期間ロック', ko: '최소 보유 시간 잠금' },
      enableMinHold: {
        zh: '启用开仓最低持仓限制（代码强制）',
        en: 'Enable Minimum Hold Duration (CODE ENFORCED)',
        ja: '最小保有時間制限を有効化（コード強制）',
        ko: '최소 보유 시간 제한 활성화 (코드 강제)',
      },
      enableMinHoldDesc: {
        zh: '开仓后未达到设定时间禁止平仓，防止频繁开平磨损手续费（除非触发 -3% 止损或 +8% 止盈逃生线）',
        en: 'Prohibit closing before minimum hold time to prevent whipsaws (bypassed if price loss <= -3% or profit >= +8%)',
        ja: 'エントリー後、設定時間に達するまで決済を禁止し手数料摩耗を防ぎます（-3%損切りまたは+8%利確エスケープ時は例外）',
        ko: '진입 후 설정 시간 전까지 청산을 금지해 잦은 매매 수수료 손실을 방지합니다 (-3% 손절 또는 +8% 익절 예외)',
      },
      minHoldTime: { zh: '最低持仓时长', en: 'Minimum Hold Time', ja: '最小保有時間', ko: '최소 보유 시간' },
      minHoldTimeDesc: {
        zh: '开仓后强制锁定的持仓分钟数（默认 15 分钟）',
        en: 'Minutes position must be held before closing (default: 15 min)',
        ja: '決済可能になるまでの強制保有分数（既定: 15分）',
        ko: '청산 전까지 강제로 유지해야 하는 보유 분 수 (기본: 15분)',
      },
      autoBreakeven: { zh: '自动推保本', en: 'Auto Breakeven', ja: '自動建値移動', ko: '자동 본전 이동' },
      enableAutoBreakeven: {
        zh: '启用自动推保本（代码强制）',
        en: 'Enable Auto Breakeven (CODE ENFORCED)',
        ja: '自動建値移動を有効化（コード強制）',
        ko: '자동 본전 이동 활성화 (코드 강제)',
      },
      enableAutoBreakevenDesc: {
        zh: '价格达到触发距离后，后台自动把硬止损推到保本价（入场价 ± 0.15%）；推完后交权给 AI',
        en: 'When price reaches the trigger distance, the backend moves the hard stop to breakeven (entry ± 0.15%), then hands control back to the AI',
        ja: '価格がトリガー距離に達すると、バックエンドがハードストップを建値（エントリー ± 0.15%）へ自動移動します',
        ko: '가격이 트리거 거리에 도달하면 백엔드가 하드 스탑을 본전(진입가 ± 0.15%)으로 자동 이동합니다',
      },
      breakevenR: {
        zh: 'R 倍数触发',
        en: 'R Multiplier Trigger',
        ja: 'R 倍率トリガー',
        ko: 'R 배수 트리거',
      },
      breakevenRDesc: {
        zh: '触发距离 = R × 初始风险(0 表示不启用)',
        en: 'Trigger distance = R × initial risk (0 disables)',
        ja: 'トリガー距離 = R × 初期リスク（0 で無効）',
        ko: '트리거 거리 = R × 초기 리스크 (0이면 비활성)',
      },
      breakevenAtrMult: {
        zh: 'ATR 倍数触发',
        en: 'ATR Multiplier Trigger',
        ja: 'ATR 倍率トリガー',
        ko: 'ATR 배수 트리거',
      },
      breakevenAtrMultDesc: {
        zh: '触发距离 = ATR × 倍数(0 表示不启用)',
        en: 'Trigger distance = ATR × multiplier (0 disables)',
        ja: 'トリガー距離 = ATR × 倍率（0 で無効）',
        ko: '트리거 거리 = ATR × 배수 (0이면 비활성)',
      },
      breakevenAtrTimeframe: {
        zh: 'ATR 参考周期',
        en: 'ATR Timeframe',
        ja: 'ATR 参照時間足',
        ko: 'ATR 기준 주기',
      },
      breakevenAtrTimeframeDesc: {
        zh: '仅可选当前策略已勾选的 K 线周期',
        en: 'Limited to K-line timeframes enabled in this strategy',
        ja: 'この戦略で選択済みの K 線時間足のみ選択可能',
        ko: '이 전략에서 선택한 K라인 주기만 선택 가능',
      },
      atrTrailing: { zh: 'ATR 移动止损', en: 'ATR Trailing Stop', ja: 'ATR トレーリングストップ', ko: 'ATR 트레일링 스탑' },
      enableAtrTrailing: {
        zh: '启用 ATR 移动止损（代码强制，保本后接管）',
        en: 'Enable ATR Trailing Stop (CODE ENFORCED, takes over after breakeven)',
        ja: 'ATR トレーリングストップを有効化（コード強制、建値移動後に引き継ぎ）',
        ko: 'ATR 트레일링 스탑 활성화 (코드 강제, 본전 이동 후 인계)',
      },
      enableAtrTrailingDesc: {
        zh: '保本完成后，以持仓以来极值价 ± ATR × 倍数 作为吊灯止损，只允许单向收紧',
        en: 'After breakeven completes, trails a chandelier stop at peak ± ATR × multiplier (one-way ratchet only)',
        ja: '建値移動の完了後、保有中の極値 ± ATR × 倍率 を吊り下げストップとして設定（一方向のみ締め付け）',
        ko: '본전 이동 완료 후 보유 중 극값 ± ATR × 배수로 샹들리에 스탑을 추적하며 단방향으로만 조여집니다',
      },
      atrTrailingMult: { zh: 'ATR 倍数', en: 'ATR Multiplier', ja: 'ATR 倍率', ko: 'ATR 배수' },
      atrTrailingMultDesc: {
        zh: '吊灯止损距离 = ATR × 倍数（默认 2.5）',
        en: 'Chandelier distance = ATR × multiplier (default 2.5)',
        ja: '吊り下げストップ距離 = ATR × 倍率（既定 2.5）',
        ko: '샹들리에 거리 = ATR × 배수 (기본 2.5)',
      },
      atrTrailingTimeframe: { zh: 'ATR 参考周期', en: 'ATR Timeframe', ja: 'ATR 参照時間足', ko: 'ATR 기준 주기' },
      atrTrailingTimeframeDesc: {
        zh: '仅可选当前策略已勾选的 K 线周期',
        en: 'Limited to K-line timeframes enabled in this strategy',
        ja: 'この戦略で選択済みの K 線時間足のみ選択可能',
        ko: '이 전략에서 선택한 K라인 주기만 선택 가능',
      },
      atrTrailingRequiresBreakeven: {
        zh: '依赖自动推保本先完成',
        en: 'Requires Auto Breakeven to complete first',
        ja: '自動建値移動の完了が必要',
        ko: '자동 본전 이동 완료 후 활성화',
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

  const breakevenTimeframes = (selectedTimeframes && selectedTimeframes.length > 0
    ? selectedTimeframes
    : ['5m', '15m', '1h', '4h']
  )
    .slice()
    .sort((a, b) => (TIMEFRAME_ORDER[a] ?? 9999) - (TIMEFRAME_ORDER[b] ?? 9999))
  const effectiveBreakevenTf =
    config.breakeven_atr_timeframe && breakevenTimeframes.includes(config.breakeven_atr_timeframe)
      ? config.breakeven_atr_timeframe
      : breakevenTimeframes[0] ?? '5m'
  const defaultAtrTrailingTf = breakevenTimeframes.includes('1h')
    ? '1h'
    : breakevenTimeframes[0] ?? '1h'
  const effectiveAtrTrailingTf =
    config.atr_trailing_timeframe && breakevenTimeframes.includes(config.atr_trailing_timeframe)
      ? config.atr_trailing_timeframe
      : defaultAtrTrailingTf

  useEffect(() => {
    if (disabled) return
    const patch: Partial<RiskControlConfig> = {}
    if (
      config.enable_auto_breakeven &&
      config.breakeven_atr_timeframe &&
      !breakevenTimeframes.includes(config.breakeven_atr_timeframe)
    ) {
      patch.breakeven_atr_timeframe = breakevenTimeframes[0] ?? '5m'
    }
    if (
      config.enable_atr_trailing &&
      config.atr_trailing_timeframe &&
      !breakevenTimeframes.includes(config.atr_trailing_timeframe)
    ) {
      patch.atr_trailing_timeframe = defaultAtrTrailingTf
    }
    if (Object.keys(patch).length > 0) {
      onChange({ ...config, ...patch })
    }
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [
    selectedTimeframes?.join(','),
    config.enable_auto_breakeven,
    config.enable_atr_trailing,
    config.breakeven_atr_timeframe,
    config.atr_trailing_timeframe,
    disabled,
  ])

  const handleAutoBreakevenToggle = (enabled: boolean) => {
    if (disabled) return
    if (enabled) {
      onChange({
        ...config,
        enable_auto_breakeven: true,
        breakeven_r: config.breakeven_r ?? 0.8,
        breakeven_atr_multiplier: config.breakeven_atr_multiplier ?? 1.5,
        breakeven_atr_timeframe: effectiveBreakevenTf,
      })
    } else {
      onChange({ ...config, enable_auto_breakeven: false, enable_atr_trailing: false })
    }
  }

  const handleAtrTrailingToggle = (enabled: boolean) => {
    if (disabled || !config.enable_auto_breakeven) return
    if (enabled) {
      onChange({
        ...config,
        enable_atr_trailing: true,
        atr_trailing_multiplier:
          config.atr_trailing_multiplier && config.atr_trailing_multiplier > 0
            ? config.atr_trailing_multiplier
            : 2.5,
        atr_trailing_timeframe: effectiveAtrTrailingTf,
      })
    } else {
      updateField('enable_atr_trailing', false)
    }
  }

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
        <div className="flex items-center gap-2 mb-3">
          <Shield className="w-4 h-4 text-[#111827]" />
          <h3 className="text-sm font-semibold text-[#111827]">
            {t('positionLimits')}
          </h3>
        </div>

        <div className="grid grid-cols-1 gap-3 mb-3">
          <div className="p-4 rounded-lg bg-white border border-[#E5E9EC]">
            <label className="block text-sm font-semibold mb-1 text-[#111827]">
              {t('maxPositions')}
            </label>
            <p className="text-xs mb-2 text-[#6B7280]">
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
              className="w-32 px-3 py-2 rounded-md bg-white border border-[#E5E9EC] text-[#111827] font-mono focus:border-[#111827] focus:outline-none text-sm"
            />
          </div>
        </div>

        {/* Trading Leverage (Exchange) */}
        <div className="grid grid-cols-1 gap-3 mb-3">
          <div className="p-4 rounded-lg bg-white border border-[#E5E9EC]">
            <div className="flex items-center justify-between mb-1">
              <label className="block text-sm font-semibold text-[#111827]">
                {t('maxLeverage')}
              </label>
              <span className="font-mono font-bold text-[#111827] text-sm">
                {currentLeverage}x
              </span>
            </div>
            <p className="text-xs mb-2.5 text-[#6B7280]">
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
                className="flex-1 accent-[#111827]"
              />
            </div>
          </div>
        </div>

        {/* Position Value Ratio (Risk Control - CODE ENFORCED) */}
        <div className="grid grid-cols-1 gap-3">
          <div className="p-4 rounded-lg bg-white border border-[#E5E9EC]">
            <div className="flex items-center justify-between mb-1">
              <div className="flex items-center gap-2">
                <label className="block text-sm font-semibold text-[#111827]">
                  {t('maxPositionValueRatio')}
                </label>
                <span className="text-[11px] px-1.5 py-0.5 rounded bg-[#EEF2F5] text-[#111827] font-semibold border border-[#D1D9DF]">
                  {pickLang(language, {
                    zh: '代码强制',
                    en: 'CODE ENFORCED',
                    ja: 'コード強制',
                    ko: '코드 강제',
                  })}
                </span>
              </div>
              <span className="font-mono font-bold text-[#111827] text-sm">
                {Math.min(currentPosRatio, currentLeverage).toFixed(1)}×{' '}
                {pickLang(language, { zh: '净值', en: 'Equity', ja: '純資産', ko: '순자산' })}
              </span>
            </div>
            <p className="text-xs mb-2.5 text-[#6B7280]">
              {t('maxPositionValueRatioDesc')}
              <span className="text-[#6B7280] ml-1">
                ({pickLang(language, {
                  zh: `受限于当前 ${currentLeverage}x 交易杠杆，上限为 ${currentLeverage}× 净值`,
                  en: `Capped at current ${currentLeverage}x leverage`,
                  ja: `現在の取引レバレッジ ${currentLeverage}x により上限 ${currentLeverage}× 純資産に制限`,
                  ko: `현재 거래 레버리지 ${currentLeverage}x에 따라 최대 ${currentLeverage}× 순자산으로 제한`,
                })})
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
                className="flex-1 accent-[#111827]"
              />
            </div>
          </div>
        </div>
      </div>

      {/* Risk Parameters */}
      <div>
        <div className="flex items-center gap-2 mb-3">
          <AlertTriangle className="w-4 h-4 text-[#A16207]" />
          <h3 className="text-sm font-semibold text-[#111827]">
            {t('riskParameters')}
          </h3>
        </div>

        <div className="grid grid-cols-2 gap-3">
          <div className="p-4 rounded-lg bg-white border border-[#E5E9EC]">
            <label className="block text-sm font-semibold mb-1 text-[#111827]">
              {t('minRiskReward')}
            </label>
            <p className="text-xs mb-2 text-[#6B7280]">
              {t('minRiskRewardDesc')}
            </p>
            <div className="flex items-center">
              <span className="text-[#6B7280] font-semibold font-mono">1:</span>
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
                className="w-20 px-3 py-2 rounded-md bg-white border border-[#E5E9EC] text-[#111827] font-mono focus:border-[#111827] focus:outline-none ml-2 text-sm"
              />
            </div>
          </div>

          <div className="p-4 rounded-lg bg-white border border-[#E5E9EC]">
            <label className="block text-sm font-semibold mb-1 text-[#111827]">
              {t('maxMarginUsage')}
            </label>
            <p className="text-xs mb-2 text-[#6B7280]">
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
                className="flex-1 accent-[#111827]"
              />
              <span className="w-12 text-center font-mono font-bold text-[#111827] text-sm">
                {Math.round((config.max_margin_usage ?? 0.9) * 100)}%
              </span>
            </div>
          </div>
        </div>
      </div>

      {/* Entry Requirements */}
      <div>
        <div className="flex items-center gap-2 mb-3">
          <Shield className="w-4 h-4 text-[#111827]" />
          <h3 className="text-sm font-semibold text-[#111827]">
            {t('entryRequirements')}
          </h3>
        </div>

        <div className="grid grid-cols-2 gap-3">
          <div className="p-4 rounded-lg bg-white border border-[#E5E9EC]">
            <label className="block text-sm font-semibold mb-1 text-[#111827]">
              {t('minPositionSize')}
            </label>
            <p className="text-xs mb-2 text-[#6B7280]">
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
                className="w-24 px-3 py-2 rounded-md bg-white border border-[#E5E9EC] text-[#111827] font-mono focus:border-[#111827] focus:outline-none text-sm"
              />
              <span className="ml-2 text-[#6B7280] text-xs font-mono font-semibold">
                USDT
              </span>
            </div>
          </div>

          <div className="p-4 rounded-lg bg-white border border-[#E5E9EC]">
            <label className="block text-sm font-semibold mb-1 text-[#111827]">
              {t('minConfidence')}
            </label>
            <p className="text-xs mb-2 text-[#6B7280]">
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
                className="flex-1 accent-[#111827]"
              />
              <span className="w-12 text-center font-mono font-bold text-[#111827] text-sm">
                {config.min_confidence ?? 75}
              </span>
            </div>
          </div>
        </div>
      </div>

      {/* Re-entry Cooldown */}
      <div>
        <div className="flex items-center gap-2 mb-3">
          <Clock className="w-4 h-4 text-[#111827]" />
          <h3 className="text-sm font-semibold text-[#111827]">
            {t('reentryCooldown')}
          </h3>
        </div>

        <div className="p-4 rounded-lg bg-white border border-[#E5E9EC]">
          <div className="flex items-center justify-between mb-1">
            <div className="pr-4">
              <label className="text-sm font-semibold text-[#111827]">
                {t('enableCooldown')}
              </label>
              <p className="text-xs text-[#6B7280] mt-0.5">
                {t('enableCooldownDesc')}
              </p>
            </div>
            <input
              type="checkbox"
              checked={config.enable_reentry_cooldown ?? true}
              onChange={(e) => updateField('enable_reentry_cooldown', e.target.checked)}
              disabled={disabled}
              className="w-4 h-4 rounded accent-[#111827] cursor-pointer flex-shrink-0"
            />
          </div>

          {(config.enable_reentry_cooldown ?? true) && (
            <div className="mt-3 pt-3 border-t border-[#E5E9EC] flex items-center justify-between">
              <div className="pr-4">
                <span className="text-xs font-semibold text-[#111827]">{t('cooldownDuration')}</span>
                <p className="text-xs text-[#6B7280] mt-0.5">{t('cooldownDurationDesc')}</p>
              </div>
              <div className="flex items-center gap-1.5 flex-shrink-0">
                <input
                  type="number"
                  value={config.reentry_cooldown_minutes ?? 15}
                  onChange={(e) =>
                    updateField('reentry_cooldown_minutes', Math.max(1, parseInt(e.target.value) || 15))
                  }
                  disabled={disabled}
                  min={1}
                  max={120}
                  className="w-20 px-2.5 py-1.5 rounded-md bg-white border border-[#E5E9EC] text-[#111827] focus:border-[#111827] focus:outline-none text-sm text-center font-mono font-semibold"
                />
                <span className="text-xs text-[#6B7280] font-mono">min</span>
              </div>
            </div>
          )}
        </div>
      </div>

      {/* Minimum Hold Duration */}
      <div>
        <div className="flex items-center gap-2 mb-3">
          <Clock className="w-4 h-4 text-[#111827]" />
          <h3 className="text-sm font-semibold text-[#111827]">
            {t('minHoldDuration')}
          </h3>
        </div>

        <div className="p-4 rounded-lg bg-white border border-[#E5E9EC]">
          <div className="flex items-center justify-between mb-1">
            <div className="pr-4">
              <label className="text-sm font-semibold text-[#111827]">
                {t('enableMinHold')}
              </label>
              <p className="text-xs text-[#6B7280] mt-0.5">
                {t('enableMinHoldDesc')}
              </p>
            </div>
            <input
              type="checkbox"
              checked={config.enable_min_hold ?? false}
              onChange={(e) => updateField('enable_min_hold', e.target.checked)}
              disabled={disabled}
              className="w-4 h-4 rounded accent-[#111827] cursor-pointer flex-shrink-0"
            />
          </div>

          {(config.enable_min_hold ?? false) && (
            <div className="mt-3 pt-3 border-t border-[#E5E9EC] flex items-center justify-between">
              <div className="pr-4">
                <span className="text-xs font-semibold text-[#111827]">{t('minHoldTime')}</span>
                <p className="text-xs text-[#6B7280] mt-0.5">{t('minHoldTimeDesc')}</p>
              </div>
              <div className="flex items-center gap-1.5 flex-shrink-0">
                <input
                  type="number"
                  value={config.min_hold_minutes ?? 15}
                  onChange={(e) =>
                    updateField('min_hold_minutes', Math.max(1, parseInt(e.target.value) || 15))
                  }
                  disabled={disabled}
                  min={1}
                  max={120}
                  className="w-20 px-2.5 py-1.5 rounded-md bg-white border border-[#E5E9EC] text-[#111827] focus:border-[#111827] focus:outline-none text-sm text-center font-mono font-semibold"
                />
                <span className="text-xs text-[#6B7280] font-mono">min</span>
              </div>
            </div>
          )}
        </div>
      </div>

      {/* Auto Breakeven */}
      <div>
        <div className="flex items-center gap-2 mb-3">
          <Clock className="w-4 h-4 text-[#111827]" />
          <h3 className="text-sm font-semibold text-[#111827]">
            {t('autoBreakeven')}
          </h3>
        </div>

        <div className="p-4 rounded-lg bg-white border border-[#E5E9EC]">
          <div className="flex items-center justify-between mb-1">
            <div className="pr-4">
              <label className="text-sm font-semibold text-[#111827]">
                {t('enableAutoBreakeven')}
              </label>
              <p className="text-xs text-[#6B7280] mt-0.5">
                {t('enableAutoBreakevenDesc')}
              </p>
            </div>
            <input
              type="checkbox"
              checked={config.enable_auto_breakeven ?? false}
              onChange={(e) => handleAutoBreakevenToggle(e.target.checked)}
              disabled={disabled}
              className="w-4 h-4 rounded accent-[#111827] cursor-pointer flex-shrink-0"
            />
          </div>

          {config.enable_auto_breakeven && (
            <div className="mt-3 pt-3 border-t border-[#E5E9EC] grid grid-cols-3 gap-3">
              <div>
                <label className="block text-xs font-semibold text-[#111827] mb-1">
                  {t('breakevenR')}
                </label>
                <p className="text-[11px] text-[#6B7280] mb-1.5">{t('breakevenRDesc')}</p>
                <input
                  type="number"
                  value={config.breakeven_r ?? 0.8}
                  onChange={(e) =>
                    updateField(
                      'breakeven_r',
                      e.target.value === '' ? 0 : Math.max(0, parseFloat(e.target.value) || 0)
                    )
                  }
                  disabled={disabled}
                  min={0}
                  max={5}
                  step={0.1}
                  className="w-full px-2.5 py-1.5 rounded-md bg-white border border-[#E5E9EC] text-[#111827] focus:border-[#111827] focus:outline-none text-sm font-mono"
                />
              </div>
              <div>
                <label className="block text-xs font-semibold text-[#111827] mb-1">
                  {t('breakevenAtrMult')}
                </label>
                <p className="text-[11px] text-[#6B7280] mb-1.5">{t('breakevenAtrMultDesc')}</p>
                <input
                  type="number"
                  value={config.breakeven_atr_multiplier ?? 1.5}
                  onChange={(e) =>
                    updateField(
                      'breakeven_atr_multiplier',
                      e.target.value === '' ? 0 : Math.max(0, parseFloat(e.target.value) || 0)
                    )
                  }
                  disabled={disabled}
                  min={0}
                  max={10}
                  step={0.1}
                  className="w-full px-2.5 py-1.5 rounded-md bg-white border border-[#E5E9EC] text-[#111827] focus:border-[#111827] focus:outline-none text-sm font-mono"
                />
              </div>
              <div>
                <label className="block text-xs font-semibold text-[#111827] mb-1">
                  {t('breakevenAtrTimeframe')}
                </label>
                <p className="text-[11px] text-[#6B7280] mb-1.5">{t('breakevenAtrTimeframeDesc')}</p>
                <select
                  value={effectiveBreakevenTf}
                  onChange={(e) => updateField('breakeven_atr_timeframe', e.target.value)}
                  disabled={disabled}
                  className="w-full px-2.5 py-1.5 rounded-md bg-white border border-[#E5E9EC] text-[#111827] focus:border-[#111827] focus:outline-none text-sm font-mono"
                >
                  {breakevenTimeframes.map((tf) => (
                    <option key={tf} value={tf}>
                      {tf}
                    </option>
                  ))}
                </select>
              </div>
            </div>
          )}
        </div>
      </div>

      {/* ATR Trailing Stop */}
      <div>
        <div className="flex items-center gap-2 mb-3">
          <TrendingDown className="w-4 h-4 text-[#111827]" />
          <h3 className="text-sm font-semibold text-[#111827]">
            {t('atrTrailing')}
          </h3>
        </div>

        <div
          className={`p-4 rounded-lg bg-white border border-[#E5E9EC] ${
            config.enable_auto_breakeven ? '' : 'opacity-60'
          }`}
        >
          <div className="flex items-center justify-between mb-1">
            <div className="pr-4">
              <label
                className={`text-sm font-semibold ${
                  config.enable_auto_breakeven ? 'text-[#111827]' : 'text-[#6B7280]'
                }`}
              >
                {t('enableAtrTrailing')}
              </label>
              <p className="text-xs text-[#6B7280] mt-0.5">
                {t('enableAtrTrailingDesc')}
              </p>
              {!config.enable_auto_breakeven && (
                <p className="text-[11px] text-[#B45309] mt-1">
                  {t('atrTrailingRequiresBreakeven')}
                </p>
              )}
            </div>
            <input
              type="checkbox"
              checked={config.enable_atr_trailing ?? false}
              onChange={(e) => handleAtrTrailingToggle(e.target.checked)}
              disabled={disabled || !config.enable_auto_breakeven}
              className="w-4 h-4 rounded accent-[#111827] cursor-pointer flex-shrink-0 disabled:cursor-not-allowed"
            />
          </div>

          {config.enable_auto_breakeven && config.enable_atr_trailing && (
            <div className="mt-3 pt-3 border-t border-[#E5E9EC] grid grid-cols-2 gap-3">
              <div>
                <label className="block text-xs font-semibold text-[#111827] mb-1">
                  {t('atrTrailingMult')}
                </label>
                <p className="text-[11px] text-[#6B7280] mb-1.5">{t('atrTrailingMultDesc')}</p>
                <input
                  type="number"
                  value={config.atr_trailing_multiplier ?? 2.5}
                  onChange={(e) =>
                    updateField(
                      'atr_trailing_multiplier',
                      e.target.value === '' ? 0 : Math.max(0, parseFloat(e.target.value) || 0)
                    )
                  }
                  disabled={disabled}
                  min={0.5}
                  max={10}
                  step={0.1}
                  className="w-full px-2.5 py-1.5 rounded-md bg-white border border-[#E5E9EC] text-[#111827] focus:border-[#111827] focus:outline-none text-sm font-mono"
                />
              </div>
              <div>
                <label className="block text-xs font-semibold text-[#111827] mb-1">
                  {t('atrTrailingTimeframe')}
                </label>
                <p className="text-[11px] text-[#6B7280] mb-1.5">{t('atrTrailingTimeframeDesc')}</p>
                <select
                  value={effectiveAtrTrailingTf}
                  onChange={(e) => updateField('atr_trailing_timeframe', e.target.value)}
                  disabled={disabled}
                  className="w-full px-2.5 py-1.5 rounded-md bg-white border border-[#E5E9EC] text-[#111827] focus:border-[#111827] focus:outline-none text-sm font-mono"
                >
                  {breakevenTimeframes.map((tf) => (
                    <option key={tf} value={tf}>
                      {tf}
                    </option>
                  ))}
                </select>
              </div>
            </div>
          )}
        </div>
      </div>
    </div>
  )
}
