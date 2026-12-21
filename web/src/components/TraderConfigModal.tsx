import { useState, useEffect } from 'react'
import type { AIModel, Exchange, CreateTraderRequest, Strategy } from '../types'
import { useLanguage } from '../contexts/LanguageContext'
import { t, pickLang } from '../i18n/translations'
import { toast } from 'sonner'
import { Pencil, Plus, X as IconX, Sparkles, ExternalLink, UserPlus } from 'lucide-react'
import { httpClient } from '../lib/httpClient'
import { getModelDetailDisplayName } from './traders/utils'

// 提取下划线后面的名称部分
function getShortName(fullName: string): string {
  const parts = fullName.split('_')
  return parts.length > 1 ? parts[parts.length - 1] : fullName
}

// 交易所官网链接配置
const EXCHANGE_REGISTRATION_LINKS: Record<string, { url: string; hasReferral?: boolean }> = {
  binance: { url: 'https://www.binance.com' },
  okx: { url: 'https://www.okx.com' },
  bitget: { url: 'https://www.bitget.com' },
  gate: { url: 'https://www.gate.io' },
  hyperliquid: { url: 'https://app.hyperliquid.xyz' },
}

import type { TraderConfigData } from '../types'

// 表单内部状态类型
interface FormState {
  trader_id?: string
  trader_name: string
  ai_model: string
  fallback_ai_model: string
  exchange_id: string
  strategy_id: string
  is_cross_margin: boolean
  show_in_competition: boolean
  scan_interval_minutes: number
  idle_scan_interval_minutes: number
  initial_balance?: number
}

interface TraderConfigModalProps {
  isOpen: boolean
  onClose: () => void
  traderData?: TraderConfigData | null
  isEditMode?: boolean
  availableModels?: AIModel[]
  availableExchanges?: Exchange[]
  onSave?: (data: CreateTraderRequest) => Promise<void>
}

export function TraderConfigModal({
  isOpen,
  onClose,
  traderData,
  isEditMode = false,
  availableModels = [],
  availableExchanges = [],
  onSave,
}: TraderConfigModalProps) {
  const { language } = useLanguage()
  const [formData, setFormData] = useState<FormState>({
    trader_name: '',
    ai_model: '',
    fallback_ai_model: '',
    exchange_id: '',
    strategy_id: '',
    is_cross_margin: true,
    show_in_competition: true,
    scan_interval_minutes: 3,
    idle_scan_interval_minutes: 15,
  })
  const [isSaving, setIsSaving] = useState(false)
  const [strategies, setStrategies] = useState<Strategy[]>([])
  const [isFetchingBalance, setIsFetchingBalance] = useState(false)
  const [balanceFetchError, setBalanceFetchError] = useState<string>('')

  // 获取用户的策略列表
  useEffect(() => {
    const fetchStrategies = async () => {
      try {
        const result = await httpClient.get<{ strategies: Strategy[] }>('/api/strategies')
        if (result.success && result.data?.strategies) {
          const strategyList = result.data.strategies
          setStrategies(strategyList)
          // 如果没有选择策略，默认选中第一个策略
          if (!formData.strategy_id && !isEditMode && strategyList.length > 0) {
            setFormData(prev => ({ ...prev, strategy_id: strategyList[0].id }))
          }
        }
      } catch (error) {
        console.error('Failed to fetch strategies:', error)
      }
    }
    if (isOpen) {
      fetchStrategies()
    }
  }, [isOpen])

  useEffect(() => {
    if (traderData) {
      setFormData({
        ...traderData,
        strategy_id: traderData.strategy_id || '',
        fallback_ai_model: traderData.fallback_ai_model || '',
        show_in_competition: traderData.show_in_competition ?? true,
        idle_scan_interval_minutes: traderData.idle_scan_interval_minutes ?? 15,
      })
    } else if (!isEditMode) {
      setFormData({
        trader_name: '',
        ai_model: availableModels[0]?.id || '',
        fallback_ai_model: '',
        exchange_id: availableExchanges[0]?.id || '',
        strategy_id: '',
        is_cross_margin: true,
        show_in_competition: true,
        scan_interval_minutes: 3,
        idle_scan_interval_minutes: 15,
      })
    }
  }, [traderData, isEditMode, availableModels, availableExchanges])

  if (!isOpen) return null

  const handleInputChange = (field: keyof FormState, value: any) => {
    setFormData((prev) => ({ ...prev, [field]: value }))
  }

  const handleFetchCurrentBalance = async () => {
    if (!isEditMode || !traderData?.trader_id) {
       setBalanceFetchError(t('fetchBalanceEditModeOnly', language))
      return
    }

    setIsFetchingBalance(true)
    setBalanceFetchError('')

    try {
      const result = await httpClient.get<{
        total_equity?: number
        balance?: number
      }>(`/api/account?trader_id=${traderData.trader_id}`)

      if (result.success && result.data) {
        const currentBalance =
          result.data.total_equity || result.data.balance || 0
        setFormData((prev) => ({ ...prev, initial_balance: currentBalance }))
        toast.success(t('balanceFetched', language))
      } else {
        throw new Error(result.message || t('balanceFetchFailed', language))
      }
    } catch (error) {
      console.error(t('balanceFetchFailed', language) + ':', error)
       setBalanceFetchError(t('balanceFetchNetworkError', language))
    } finally {
      setIsFetchingBalance(false)
    }
  }

  const handleSave = async () => {
    if (!onSave) return

    setIsSaving(true)
    try {
      const saveData: CreateTraderRequest = {
        name: formData.trader_name,
        ai_model_id: formData.ai_model,
        fallback_ai_model_id: formData.fallback_ai_model,
        exchange_id: formData.exchange_id,
        strategy_id: formData.strategy_id,
        is_cross_margin: formData.is_cross_margin,
        show_in_competition: formData.show_in_competition,
        scan_interval_minutes: formData.scan_interval_minutes,
        idle_scan_interval_minutes: formData.idle_scan_interval_minutes,
      }

      // 只在编辑模式时包含initial_balance
      if (isEditMode && formData.initial_balance !== undefined) {
        saveData.initial_balance = formData.initial_balance
      }

      await toast.promise(onSave(saveData), {
        loading: t('saving', language),
        success: t('saveSuccess', language),
        error: t('saveFailed', language),
      })
      onClose()
    } catch (error) {
       console.error(t('saveFailed', language) + ':', error)
    } finally {
      setIsSaving(false)
    }
  }

  const selectedStrategy = strategies.find(s => s.id === formData.strategy_id)

  return (
    <div className="fixed inset-0 z-50 flex items-center justify-center bg-slate-900/40 backdrop-blur-sm p-4 overflow-y-auto">
      <div
        className="bg-white border border-slate-200 rounded-2xl shadow-xl max-w-2xl w-full my-8"
        style={{ maxHeight: 'calc(100vh - 4rem)' }}
        onClick={(e) => e.stopPropagation()}
      >
        {/* Header */}
        <div className="flex items-center justify-between p-6 border-b border-slate-200 bg-slate-50/50 sticky top-0 z-10 rounded-t-2xl">
          <div className="flex items-center gap-3">
            <div className="w-10 h-10 rounded-lg bg-[#EEF2F5] text-[#111827] flex items-center justify-center border border-[#E5E9EC]">
              {isEditMode ? (
                <Pencil className="w-5 h-5" />
              ) : (
                <Plus className="w-5 h-5" />
              )}
            </div>
            <div>
              <h2 className="text-xl font-bold text-slate-900">
                {isEditMode ? t('editTrader', language) : t('createTrader', language)}
              </h2>
              <p className="text-sm text-slate-500 mt-0.5">
                {isEditMode ? t('editTraderConfig', language) : t('selectStrategyAndConfigParams', language)}
              </p>
            </div>
          </div>
          <button
            onClick={onClose}
            className="w-8 h-8 rounded-lg text-slate-400 hover:text-slate-700 hover:bg-slate-100 transition-colors flex items-center justify-center font-bold"
          >
            <IconX className="w-4 h-4" />
          </button>
        </div>

        {/* Content */}
        <div
          className="p-6 space-y-6 overflow-y-auto"
          style={{ maxHeight: 'calc(100vh - 16rem)' }}
        >
          {/* Basic Info */}
          <div className="bg-slate-50 border border-slate-200 rounded-xl p-5">
            <h3 className="text-base font-semibold text-[#111827] mb-4 flex items-center gap-2">
              <span className="flex items-center justify-center w-6 h-6 rounded-full bg-[#111827] text-white text-xs font-mono">1</span> {t('basicConfig', language)}
            </h3>
            <div className="space-y-4">
              <div>
                <label className="text-sm font-medium text-slate-700 block mb-1.5">
                  {t('traderNameRequired', language)}
                </label>
                <input
                  type="text"
                  value={formData.trader_name}
                  onChange={(e) =>
                    handleInputChange('trader_name', e.target.value)
                  }
                  className="w-full px-3.5 py-2 bg-white border border-[#E5E9EC] rounded-md text-[#111827] focus:border-[#111827] focus:outline-none transition-colors"
                  placeholder={t('enterTraderNamePlaceholder', language)}
                />
              </div>
              <div className="grid grid-cols-2 gap-4">
                <div>
                  <label className="text-sm font-medium text-slate-700 block mb-1.5">
                    {t('aiModelRequired', language)}
                  </label>
                  <select
                    value={formData.ai_model}
                    onChange={(e) =>
                      handleInputChange('ai_model', e.target.value)
                    }
                    className="w-full px-3.5 py-2 bg-white border border-[#E5E9EC] rounded-md text-[#111827] focus:border-[#111827] focus:outline-none transition-colors"
                  >
                    {availableModels.map((model) => (
                      <option key={model.id} value={model.id}>
                        {getModelDetailDisplayName(model.id, availableModels)}
                      </option>
                    ))}
                  </select>

                  {/* 备用模型（可选）：主模型调用失败时接管 */}
                  <label className="text-sm font-medium text-slate-700 block mt-3 mb-1.5">
                    {pickLang(language, {
                      zh: '备用模型（可选）',
                      en: 'Fallback Model (optional)',
                      ja: 'フォールバックモデル（任意）',
                      ko: '대체 모델 (선택)',
                    })}
                  </label>
                  <select
                    value={formData.fallback_ai_model}
                    onChange={(e) =>
                      handleInputChange('fallback_ai_model', e.target.value)
                    }
                    className="w-full px-3.5 py-2 bg-white border border-[#E5E9EC] rounded-md text-[#111827] focus:border-[#111827] focus:outline-none transition-colors"
                  >
                    <option value="">
                      {pickLang(language, { zh: '不启用', en: 'Disabled', ja: '無効', ko: '사용 안 함' })}
                    </option>
                    {availableModels
                      .filter((model) => model.id !== formData.ai_model)
                      .map((model) => (
                        <option key={model.id} value={model.id}>
                          {getModelDetailDisplayName(model.id, availableModels)}
                        </option>
                      ))}
                  </select>
                  <p className="text-xs text-slate-500 mt-1">
                    {pickLang(language, {
                      zh: '主模型调用失败时接管（快速失败会先重试一次）',
                      en: 'Takes over when the primary call fails (fast failures retry once first)',
                      ja: 'メインモデル呼び出し失敗時に自動切替（即時エラー時はまず1回リトライ）',
                      ko: '기본 모델 호출 실패 시 자동 전환 (즉시 오류 시 1회 재시도 후 전환)',
                    })}
                  </p>
                </div>
                <div>
                  <label className="text-sm font-medium text-slate-700 block mb-1.5">
                    {t('exchangeRequired', language)}
                  </label>
                  <select
                    value={formData.exchange_id}
                    onChange={(e) =>
                      handleInputChange('exchange_id', e.target.value)
                    }
                    className="w-full px-3.5 py-2 bg-white border border-[#E5E9EC] rounded-md text-[#111827] focus:border-[#111827] focus:outline-none transition-colors"
                  >
                    {availableExchanges.map((exchange) => (
                      <option key={exchange.id} value={exchange.id}>
                        {getShortName(exchange.name || exchange.exchange_type || exchange.id).toUpperCase()}
                        {exchange.account_name ? ` - ${exchange.account_name}` : ''}
                      </option>
                    ))}
                  </select>
                  {/* Exchange Registration Link */}
                  {formData.exchange_id && (() => {
                    // Find the selected exchange to get its type
                    const selectedExchange = availableExchanges.find(e => e.id === formData.exchange_id)
                    const exchangeType = selectedExchange?.exchange_type?.toLowerCase() || ''
                    const regLink = EXCHANGE_REGISTRATION_LINKS[exchangeType]
                    if (!regLink) return null
                    return (
                      <a
                        href={regLink.url}
                        target="_blank"
                        rel="noopener noreferrer"
                        className="mt-2 inline-flex items-center gap-1.5 text-xs text-[#111827] font-medium hover:underline transition-colors"
                      >
                        <UserPlus className="w-3.5 h-3.5" />
                        <span>{t('noExchangeAccount', language)}</span>
                        <ExternalLink className="w-3 h-3" />
                      </a>
                    )
                  })()}
                </div>
              </div>
            </div>
          </div>

          {/* Strategy Selection */}
          <div className="bg-slate-50 border border-slate-200 rounded-xl p-5">
            <h3 className="text-base font-semibold text-[#111827] mb-4 flex items-center gap-2">
              <span className="flex items-center justify-center w-6 h-6 rounded-full bg-[#111827] text-white text-xs font-mono">2</span> {t('selectTradingStrategy', language)}
              <Sparkles className="w-4 h-4 text-[#6B7280]" />
            </h3>
            <div className="space-y-4">
              <div>
                <label className="text-sm font-medium text-slate-700 block mb-1.5">
                  {t('useStrategy', language)}
                </label>
                <select
                  value={formData.strategy_id}
                  onChange={(e) =>
                    handleInputChange('strategy_id', e.target.value)
                  }
                  className="w-full px-3.5 py-2 bg-white border border-[#E5E9EC] rounded-md text-[#111827] focus:border-[#111827] focus:outline-none transition-colors"
                >
                  <option value="">{t('noStrategyManual', language)}</option>
                  {strategies.map((strategy) => (
                    <option key={strategy.id} value={strategy.id}>
                      {strategy.name}
                      {strategy.is_default ? t('default', language) : ''}
                    </option>
                  ))}
                </select>
                {strategies.length === 0 && (
                  <p className="text-xs text-slate-500 mt-2">
                    {t('noStrategyHint', language)}
                  </p>
                )}
              </div>

              {/* Strategy Preview */}
              {selectedStrategy && (
                <div className="mt-3 p-4 bg-white border border-slate-200 rounded-lg shadow-sm">
                  <div className="flex items-center gap-2 mb-2">
                    <span className="text-[#111827] text-sm font-semibold">
                      {t('strategyDetails', language)}
                    </span>
                  </div>
                  <p className="text-sm text-slate-600 mb-2">
                    {selectedStrategy.description ||
                      pickLang(language, {
                        zh: '无描述',
                        en: 'No description',
                        ja: '説明なし',
                        ko: '설명 없음',
                      })}
                  </p>
                  <div className="grid grid-cols-2 gap-2 text-xs text-slate-500">
                    <div>
                      {t('coinSource', language)}: {(() => {
                        const cs = selectedStrategy.config.coin_source
                        const limit = cs.short_pool_limit || 5
                        if (cs.source_type === 'short_pool') {
                          return pickLang(language, {
                            zh: `做空推荐 (上限 ${limit})`,
                            en: `Short Pool (Limit ${limit})`,
                            ja: `ショート候補 (上限 ${limit})`,
                            ko: `숏 추천 (상한 ${limit})`,
                          })
                        }
                        if (cs.source_type === 'mixed') {
                          return pickLang(language, {
                            zh: `混合交易对 (做空上限 ${limit})`,
                            en: `Mixed (Short Limit ${limit})`,
                            ja: `ミックス (ショート上限 ${limit})`,
                            ko: `혼합 (숏 상한 ${limit})`,
                          })
                        }
                        return pickLang(language, {
                          zh: '固定交易对',
                          en: 'Static Pairs',
                          ja: '固定銘柄',
                          ko: '고정 페어',
                        })
                      })()}
                    </div>
                    <div>
                      {t('marginLimit', language)}: {((selectedStrategy.config.risk_control?.max_margin_usage || 0.9) * 100).toFixed(0)}%
                    </div>
                  </div>
                </div>
              )}
            </div>
          </div>

          {/* Trading Parameters */}
          <div className="bg-[#FAFBFB] border border-[#E5E9EC] rounded-lg p-5">
            <h3 className="text-base font-semibold text-[#111827] mb-5 flex items-center gap-2">
              <span className="flex items-center justify-center w-6 h-6 rounded-full bg-[#111827] text-white text-xs font-mono">3</span> {t('tradingParams', language)}
            </h3>
            <div className="space-y-4">
              <div className="grid grid-cols-1 sm:grid-cols-2 gap-4">
                <div>
                  <label className="text-sm font-medium text-slate-700 block mb-2">
                    {t('marginMode', language)}
                  </label>
                  <div className="flex gap-2">
                    <button
                      type="button"
                      onClick={() => handleInputChange('is_cross_margin', true)}
                      className={`flex-1 min-w-0 px-2 py-2 rounded text-sm font-medium transition-colors ${
                        formData.is_cross_margin
                          ? 'bg-[#111827] text-white'
                          : 'bg-white text-[#6B7280] border border-[#E5E9EC] hover:bg-[#FAFBFB]'
                      }`}
                    >
                      {t('crossMargin', language)}
                    </button>
                    <button
                      type="button"
                      onClick={() =>
                        handleInputChange('is_cross_margin', false)
                      }
                      className={`flex-1 min-w-0 px-2 py-2 rounded text-sm font-medium transition-colors ${
                        !formData.is_cross_margin
                          ? 'bg-[#111827] text-white'
                          : 'bg-white text-[#6B7280] border border-[#E5E9EC] hover:bg-[#FAFBFB]'
                      }`}
                    >
                      {t('isolatedMargin', language)}
                    </button>
                  </div>
                </div>
                <div>
                  <label className="text-sm font-medium text-slate-700 block mb-2">
                    {t('scanIntervalGroup', language)}
                  </label>
                  <div className="grid grid-cols-2 gap-2">
                    <div className="flex items-center gap-1.5 min-w-0">
                      <span className="text-sm text-slate-700 whitespace-nowrap shrink-0">
                        {t('intervalPosition', language)}
                      </span>
                      <input
                        type="number"
                        value={formData.scan_interval_minutes}
                        onChange={(e) => {
                          const parsedValue = Number(e.target.value)
                          const safeValue = Number.isFinite(parsedValue)
                            ? Math.max(3, parsedValue)
                            : 3
                          handleInputChange('scan_interval_minutes', safeValue)
                        }}
                        className="flex-1 min-w-0 w-full px-2 py-2 bg-white border border-[#E5E9EC] rounded-md text-[#111827] focus:border-[#111827] focus:outline-none"
                        min="3"
                        max="60"
                        step="1"
                      />
                      <span className="text-sm text-slate-500 whitespace-nowrap shrink-0">
                        {t('minutesUnit', language)}
                      </span>
                    </div>
                    <div className="flex items-center gap-1.5 min-w-0">
                      <span className="text-sm text-slate-700 whitespace-nowrap shrink-0">
                        {t('intervalFlat', language)}
                      </span>
                      <input
                        type="number"
                        value={formData.idle_scan_interval_minutes}
                        onChange={(e) => {
                          const parsedValue = Number(e.target.value)
                          const safeValue = Number.isFinite(parsedValue)
                            ? Math.max(1, parsedValue)
                            : 15
                          handleInputChange('idle_scan_interval_minutes', safeValue)
                        }}
                        className="flex-1 min-w-0 w-full px-2 py-2 bg-white border border-[#E5E9EC] rounded-md text-[#111827] focus:border-[#111827] focus:outline-none"
                        min="1"
                        max="120"
                        step="1"
                      />
                      <span className="text-sm text-slate-500 whitespace-nowrap shrink-0">
                        {t('minutesUnit', language)}
                      </span>
                    </div>
                  </div>
                </div>
              </div>

              {/* Competition visibility */}
              <div>
                <label className="text-sm font-medium text-slate-700 block mb-2">
                  {t('competitionDisplay', language)}
                </label>
                <div className="flex gap-2">
                  <button
                    type="button"
                    onClick={() => handleInputChange('show_in_competition', true)}
                    className={`flex-1 px-3 py-2 rounded text-sm font-medium transition-colors ${
                      formData.show_in_competition
                        ? 'bg-[#111827] text-white'
                        : 'bg-white text-[#6B7280] border border-[#E5E9EC] hover:bg-[#FAFBFB]'
                    }`}
                  >
                    {t('show', language)}
                  </button>
                  <button
                    type="button"
                    onClick={() => handleInputChange('show_in_competition', false)}
                    className={`flex-1 px-3 py-2 rounded text-sm font-medium transition-colors ${
                      !formData.show_in_competition
                        ? 'bg-[#111827] text-white'
                        : 'bg-white text-[#6B7280] border border-[#E5E9EC] hover:bg-[#FAFBFB]'
                    }`}
                  >
                    {t('hide', language)}
                  </button>
                </div>
                <p className="text-xs text-slate-500 mt-1">
                  {t('hiddenInCompetition', language)}
                </p>
              </div>

              {/* Initial Balance (Edit mode only) */}
              {isEditMode && (
                <div>
                  <div className="flex items-center justify-between mb-2">
                    <label className="text-sm font-medium text-slate-700">
                      {t('initialBalanceLabel', language)}
                    </label>
                    <button
                      type="button"
                      onClick={handleFetchCurrentBalance}
                      disabled={isFetchingBalance}
                      className="px-3 py-1 text-xs bg-[#EEF2F5] text-[#111827] border border-[#E5E9EC] rounded hover:bg-[#E9EDF1] transition-colors disabled:opacity-50 disabled:cursor-not-allowed font-medium"
                    >
                      {isFetchingBalance ? t('fetching', language) : t('fetchCurrentBalance', language)}
                    </button>
                  </div>
                  <input
                    type="number"
                    value={formData.initial_balance || 0}
                    onChange={(e) =>
                      handleInputChange(
                        'initial_balance',
                        Number(e.target.value)
                      )
                    }
                    className="w-full px-3 py-2 bg-white border border-[#E5E9EC] rounded-md text-[#111827] focus:border-[#111827] focus:outline-none"
                    min="100"
                    step="0.01"
                  />
                  <p className="text-xs text-slate-500 mt-1">
                    {t('balanceUpdateHint', language)}
                  </p>
                  {balanceFetchError && (
                    <p className="text-xs text-red-500 mt-1">
                      {balanceFetchError}
                    </p>
                  )}
                </div>
              )}

              {/* Create mode info */}
              {!isEditMode && (
                <div className="p-3 bg-[#FAFBFB] border border-[#E5E9EC] rounded-md flex items-center gap-2">
                  <svg
                    xmlns="http://www.w3.org/2000/svg"
                    className="w-4 h-4 text-[#111827]"
                    viewBox="0 0 24 24"
                    fill="none"
                    stroke="currentColor"
                    strokeWidth="2"
                    strokeLinecap="round"
                    strokeLinejoin="round"
                  >
                    <circle cx="12" cy="12" r="10" />
                    <line x1="12" x2="12" y1="8" y2="12" />
                    <line x1="12" x2="12.01" y1="16" y2="16" />
                  </svg>
                  <span className="text-sm text-slate-600">
                    {t('autoFetchBalanceInfo', language)}
                  </span>
                </div>
              )}
            </div>
          </div>

        </div>

        {/* Footer */}
        <div className="flex justify-end gap-3 p-6 border-t border-[#E5E9EC] bg-white sticky bottom-0 z-10 rounded-b-xl">
          <button
            onClick={onClose}
            className="px-6 py-2.5 bg-slate-100 text-slate-700 rounded-lg hover:bg-slate-200 transition-all duration-200 border border-slate-300 font-medium text-sm"
          >
            {t('cancel', language)}
          </button>
          {onSave && (
            <button
              onClick={handleSave}
              disabled={
                isSaving ||
                !formData.trader_name ||
                !formData.ai_model ||
                !formData.exchange_id
              }
              className="px-6 py-2.5 bg-[#111827] text-white rounded-md hover:bg-[#111827] transition-colors disabled:opacity-50 disabled:cursor-not-allowed font-medium text-sm"
            >
              {isSaving ? t('saving', language) : isEditMode ? t('editTrader', language) : t('createTraderButton', language)}
            </button>
          )}
        </div>
      </div>
    </div>
  )
}
