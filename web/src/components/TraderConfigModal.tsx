import { useState, useEffect } from 'react'
import type { AIModel, Exchange, CreateTraderRequest, Strategy } from '../types'
import { useLanguage } from '../contexts/LanguageContext'
import { t, pickLang } from '../i18n/translations'
import { toast } from 'sonner'
import { Pencil, Plus, X as IconX, Sparkles, ExternalLink, UserPlus, Eye } from 'lucide-react'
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
  read_real_account: boolean
  notify_telegram: boolean
  notify_dedup_1h: boolean
}

interface TraderConfigModalProps {
  isOpen: boolean
  onClose: () => void
  traderData?: TraderConfigData | null
  isEditMode?: boolean
  defaultAdvisory?: boolean
  telegramConfigured?: boolean
  availableModels?: AIModel[]
  availableExchanges?: Exchange[]
  onSave?: (data: CreateTraderRequest) => Promise<void>
}

export function TraderConfigModal({
  isOpen,
  onClose,
  traderData,
  isEditMode = false,
  defaultAdvisory = false,
  telegramConfigured = false,
  availableModels = [],
  availableExchanges = [],
  onSave,
}: TraderConfigModalProps) {
  const { language } = useLanguage()
  const isAdvisory = Boolean(isEditMode ? traderData?.is_advisory : defaultAdvisory)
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
    read_real_account: true,
    notify_telegram: false,
    notify_dedup_1h: true,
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
      const adv = Boolean(traderData.is_advisory)
      const hasExchange = Boolean(traderData.exchange_id)
      setFormData({
        ...traderData,
        strategy_id: traderData.strategy_id || '',
        fallback_ai_model: traderData.fallback_ai_model || '',
        show_in_competition: adv ? false : (traderData.show_in_competition ?? true),
        idle_scan_interval_minutes: traderData.idle_scan_interval_minutes ?? 15,
        initial_balance: traderData.initial_balance ?? (adv ? 1000 : undefined),
        read_real_account: adv ? hasExchange : true,
        notify_telegram: Boolean(traderData.notify_telegram),
        notify_dedup_1h: traderData.notify_dedup_1h ?? true,
      })
    } else if (!isEditMode) {
      const adv = Boolean(defaultAdvisory)
      setFormData({
        trader_name: '',
        ai_model: availableModels[0]?.id || '',
        fallback_ai_model: '',
        exchange_id: adv ? '' : (availableExchanges[0]?.id || ''),
        strategy_id: strategies[0]?.id || '',
        is_cross_margin: true,
        show_in_competition: !adv,
        scan_interval_minutes: 3,
        idle_scan_interval_minutes: 15,
        initial_balance: adv ? 1000 : undefined,
        read_real_account: !adv,
        notify_telegram: telegramConfigured,
        notify_dedup_1h: true,
      })
    }
  }, [traderData, isEditMode, defaultAdvisory, availableModels, availableExchanges])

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
      const effectiveExchangeId =
        isAdvisory && !formData.read_real_account ? '' : formData.exchange_id
      const saveData: CreateTraderRequest = {
        name: formData.trader_name,
        ai_model_id: formData.ai_model,
        fallback_ai_model_id: formData.fallback_ai_model,
        exchange_id: effectiveExchangeId,
        strategy_id: formData.strategy_id,
        is_cross_margin: formData.is_cross_margin,
        show_in_competition: isAdvisory ? false : formData.show_in_competition,
        is_advisory: isAdvisory,
        notify_telegram: formData.notify_telegram,
        notify_dedup_1h: formData.notify_dedup_1h,
        scan_interval_minutes: formData.scan_interval_minutes,
        idle_scan_interval_minutes: formData.idle_scan_interval_minutes,
      }

      if (isAdvisory && !formData.read_real_account) {
        saveData.initial_balance =
          formData.initial_balance && formData.initial_balance > 0
            ? formData.initial_balance
            : 1000
      } else if (isEditMode && formData.initial_balance !== undefined) {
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
              ) : isAdvisory ? (
                <Eye className="w-5 h-5" />
              ) : (
                <Plus className="w-5 h-5" />
              )}
            </div>
            <div>
              <h2 className="text-xl font-bold text-slate-900">
                {isAdvisory
                  ? isEditMode
                    ? pickLang(language, { zh: '编辑盯盘 AI', en: 'Edit Watch AI', ja: '監視AIを編集', ko: '관망 AI 편집' })
                    : pickLang(language, { zh: '创建盯盘 AI', en: 'Create Watch AI', ja: '監視AIを作成', ko: '관망 AI 생성' })
                  : isEditMode
                    ? t('editTrader', language)
                    : t('createTrader', language)}
              </h2>
              <p className="text-sm text-slate-500 mt-0.5">
                {isAdvisory
                  ? pickLang(language, {
                      zh: '仅定时轮询分析与记录建议，后台硬拦截所有下单与改单操作',
                      en: 'Polls market and records AI advice only; all order placement is blocked',
                      ja: '相場分析と提案記録のみを行い、発注・注文変更は一切行いません',
                      ko: '시황 분석 및 제안 기록만 수행하며 모든 주문 실행이 차단됩니다',
                    })
                  : isEditMode
                    ? t('editTraderConfig', language)
                    : t('selectStrategyAndConfigParams', language)}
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
                  {isAdvisory ? (
                    <>
                      <label className="text-sm font-medium text-slate-700 block mb-1.5">
                        {pickLang(language, {
                          zh: '账户数据源',
                          en: 'Account Source',
                          ja: '口座データソース',
                          ko: '계좌 데이터 소스',
                        })}
                      </label>
                      <div className="flex gap-2">
                        <button
                          type="button"
                          onClick={() =>
                            setFormData((prev) => ({
                              ...prev,
                              read_real_account: false,
                              exchange_id: '',
                              initial_balance:
                                prev.initial_balance && prev.initial_balance > 0
                                  ? prev.initial_balance
                                  : 1000,
                            }))
                          }
                          className={`flex-1 min-w-0 px-2.5 py-2 rounded-md text-xs font-medium transition-colors ${
                            !formData.read_real_account
                              ? 'bg-[#111827] text-white'
                              : 'bg-white text-[#6B7280] border border-[#E5E9EC] hover:bg-[#FAFBFB]'
                          }`}
                        >
                          {pickLang(language, {
                            zh: '不读账户 (默认1000U)',
                            en: 'Virtual (1000U)',
                            ja: '仮想資金 (1000U)',
                            ko: '가상 자금 (1000U)',
                          })}
                        </button>
                        <button
                          type="button"
                          onClick={() =>
                            setFormData((prev) => ({
                              ...prev,
                              read_real_account: true,
                              exchange_id: prev.exchange_id || availableExchanges[0]?.id || '',
                            }))
                          }
                          className={`flex-1 min-w-0 px-2.5 py-2 rounded-md text-xs font-medium transition-colors ${
                            formData.read_real_account
                              ? 'bg-[#111827] text-white'
                              : 'bg-white text-[#6B7280] border border-[#E5E9EC] hover:bg-[#FAFBFB]'
                          }`}
                        >
                          {pickLang(language, {
                            zh: '读取真实账户',
                            en: 'Read Exchange',
                            ja: '実口座を読取',
                            ko: '실계좌 읽기',
                          })}
                        </button>
                      </div>

                      {!formData.read_real_account ? (
                        <div className="mt-3">
                          <label className="text-sm font-medium text-slate-700 block mb-1.5">
                            {pickLang(language, {
                              zh: '虚拟参考资金 (USDT)',
                              en: 'Virtual Balance (USDT)',
                              ja: '仮想基準資金 (USDT)',
                              ko: '가상 기준 자금 (USDT)',
                            })}
                          </label>
                          <input
                            type="number"
                            value={formData.initial_balance ?? 1000}
                            onChange={(e) =>
                              handleInputChange('initial_balance', Number(e.target.value))
                            }
                            className="w-full px-3.5 py-2 bg-white border border-[#E5E9EC] rounded-md text-[#111827] focus:border-[#111827] focus:outline-none transition-colors"
                            min="10"
                            step="100"
                          />
                          <p className="text-xs text-slate-500 mt-1">
                            {pickLang(language, {
                              zh: '免绑交易所，每轮固定从 0 空仓视角扫描行情并给出入场建议',
                              en: 'No exchange key needed; scans from a flat account every cycle',
                              ja: '取引所不要。毎サイクル建玉ゼロの視点でエントリー候補を監視します',
                              ko: '거래소 연동 없이 매 사이클 무포지션 기준으로 진입 기회를 감시합니다',
                            })}
                          </p>
                        </div>
                      ) : (
                        <div className="mt-3">
                          <label className="text-sm font-medium text-slate-700 block mb-1.5">
                            {t('exchangeRequired', language)}
                          </label>
                          {availableExchanges.length > 0 ? (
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
                          ) : (
                            <div className="px-3.5 py-2 bg-white border border-[#E5E9EC] rounded-md text-xs text-[#A16207]">
                              {t('configureExchangesFirst', language)}
                            </div>
                          )}
                          <p className="text-xs text-slate-500 mt-1">
                            {pickLang(language, {
                              zh: '实时读取你的真实余额与手动持仓当参谋，绝不触发任何下单或平仓',
                              en: 'Reads live balance & manual positions for advice; never places or closes orders',
                              ja: '残高と手動ポジションを読み取って助言のみ行い、発注や決済は行いません',
                              ko: '실시간 잔고와 수동 포지션을 읽어 조언만 제공하며 주문/청산은 하지 않습니다',
                            })}
                          </p>
                        </div>
                      )}
                    </>
                  ) : (
                    <>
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
                    </>
                  )}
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

          {/* Trading / Runtime Parameters */}
          <div className="bg-[#FAFBFB] border border-[#E5E9EC] rounded-lg p-5">
            <h3 className="text-base font-semibold text-[#111827] mb-5 flex items-center gap-2">
              <span className="flex items-center justify-center w-6 h-6 rounded-full bg-[#111827] text-white text-xs font-mono">3</span>{' '}
              {isAdvisory
                ? pickLang(language, {
                    zh: '运行参数',
                    en: 'Runtime Parameters',
                    ja: '実行パラメータ',
                    ko: '실행 파라미터',
                  })
                : t('tradingParams', language)}
            </h3>
            <div className="space-y-4">
              <div className={`grid grid-cols-1 ${isAdvisory ? '' : 'sm:grid-cols-2'} gap-4`}>
                {!isAdvisory && (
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
                )}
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

              {/* Telegram notifications */}
              <div>
                <label className="text-sm font-medium text-slate-700 block mb-2">
                  {pickLang(language, {
                    zh: '电报动作通知 (Telegram)',
                    en: 'Telegram Action Alerts',
                    ja: 'Telegram アクション通知',
                    ko: '텔레그램 액션 알림',
                  })}
                </label>
                <div className="flex gap-2">
                  <button
                    type="button"
                    onClick={() => handleInputChange('notify_telegram', true)}
                    className={`flex-1 px-3 py-2 rounded text-sm font-medium transition-colors ${
                      formData.notify_telegram
                        ? 'bg-[#111827] text-white'
                        : 'bg-white text-[#6B7280] border border-[#E5E9EC] hover:bg-[#FAFBFB]'
                    }`}
                  >
                    {pickLang(language, { zh: '开启推送', en: 'Enable', ja: '有効', ko: '켜기' })}
                  </button>
                  <button
                    type="button"
                    onClick={() => handleInputChange('notify_telegram', false)}
                    className={`flex-1 px-3 py-2 rounded text-sm font-medium transition-colors ${
                      !formData.notify_telegram
                        ? 'bg-[#111827] text-white'
                        : 'bg-white text-[#6B7280] border border-[#E5E9EC] hover:bg-[#FAFBFB]'
                    }`}
                  >
                    {pickLang(language, { zh: '关闭推送', en: 'Disable', ja: '無効', ko: '끄기' })}
                  </button>
                </div>
                <p className="text-xs text-slate-500 mt-1">
                  {isAdvisory
                    ? pickLang(language, {
                        zh: '出现开平/加减/移损建议或调用异常时自动弹窗，wait/hold 保持静默。',
                        en: 'Pushes actionable Watch AI advice & errors; wait/hold stay silent.',
                        ja: 'エントリー・損切変更の提案や異常時のみ通知し、wait/holdは通知しません。',
                        ko: '진입/청산/손절 제안 및 오류 발생 시에만 알림을 보내며 wait/hold는 침묵합니다.',
                      })
                    : pickLang(language, {
                        zh: '实盘成交、自动推保本/回撤平仓、或下单报错时自动弹窗，wait/hold 保持静默。',
                        en: 'Pushes live fills, breakeven/drawdown triggers, and order errors; wait/hold stay silent.',
                        ja: '実取引約定・建値保護/ドローダウン決済・発注エラー時のみ通知します。',
                        ko: '실거래 체결, 본절/드로우다운 보호 및 주문 오류 시에만 즉시 알림을 보냅니다.',
                      })}
                </p>
                {formData.notify_telegram && !telegramConfigured && (
                  <p className="text-xs text-[#A16207] mt-1">
                    {pickLang(language, {
                      zh: '提示：请记得在主页面顶栏「电报通知」中填入全局 Bot Token 与 Chat ID 并开启总开关。',
                      en: 'Note: Remember to configure your Bot Token & Chat ID in top-bar "Telegram" settings.',
                      ja: 'ヒント：上部バーの「Telegram通知」で Bot Token と Chat ID を設定してください。',
                      ko: '참고: 상단 바의 "텔레그램 알림"에서 Bot Token과 Chat ID를 설정해 주세요.',
                    })}
                  </p>
                )}

                {isAdvisory && formData.notify_telegram && (
                  <div className="mt-3 p-3 bg-white border border-[#E5E9EC] rounded-md">
                    <label className="text-xs font-medium text-slate-700 block mb-2">
                      {pickLang(language, {
                        zh: '开仓/加仓防复读冷却（同币种同方向 1 小时仅推首次；平仓/减仓/止损止盈不拦截）',
                        en: 'Entry/Add Cooldown (once/1h for same symbol + side; Close/Reduce/SL/TP always push)',
                        ja: '新規/追撃クールダウン（同一銘柄・同方向は1時間に1回；決済・減倉・損切/利確更新は毎回通知）',
                        ko: '진입/불타기 중복 쿨다운 (동일 종목·방향 1시간 1회; 청산/감축/손절·익절 조정은 항상 알림)',
                      })}
                    </label>
                    <div className="flex gap-2">
                      <button
                        type="button"
                        onClick={() => handleInputChange('notify_dedup_1h', true)}
                        className={`flex-1 px-2.5 py-1.5 rounded text-xs font-medium transition-colors ${
                          formData.notify_dedup_1h
                            ? 'bg-[#111827] text-white'
                            : 'bg-white text-[#6B7280] border border-[#E5E9EC] hover:bg-[#FAFBFB]'
                        }`}
                      >
                        {pickLang(language, {
                          zh: '开启冷却（推荐）',
                          en: '1h Cooldown On',
                          ja: '1時間クールダウン有効',
                          ko: '1시간 쿨다운 켜기',
                        })}
                      </button>
                      <button
                        type="button"
                        onClick={() => handleInputChange('notify_dedup_1h', false)}
                        className={`flex-1 px-2.5 py-1.5 rounded text-xs font-medium transition-colors ${
                          !formData.notify_dedup_1h
                            ? 'bg-[#111827] text-white'
                            : 'bg-white text-[#6B7280] border border-[#E5E9EC] hover:bg-[#FAFBFB]'
                        }`}
                      >
                        {pickLang(language, {
                          zh: '关闭（每轮都推）',
                          en: 'Off (Push Every Cycle)',
                          ja: '無効（毎回通知）',
                          ko: '끄기 (매 사이클 알림)',
                        })}
                      </button>
                    </div>
                  </div>
                )}
              </div>

              {/* Competition visibility (hidden & forced false for Advisory AI) */}
              {!isAdvisory ? (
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
              ) : (
                <p className="text-xs text-slate-500">
                  {pickLang(language, {
                    zh: '盯盘 AI 已自动从排行榜剔除，仅在个人看板输出思维链与决策建议。',
                    en: 'Watch AI is automatically excluded from leaderboards and only logs advice on your dashboard.',
                    ja: '監視AIはランキングから自動除外され、ダッシュボードに思考過程と提案のみを記録します。',
                    ko: '관망 AI는 리더보드에서 자동 제외되며 대시보드에 사고 과정과 제안만 기록합니다.',
                  })}
                </p>
              )}

              {/* Initial Balance (Edit mode only, when reading real exchange) */}
              {isEditMode && (!isAdvisory || formData.read_real_account) && (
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
              {!isEditMode && (!isAdvisory || formData.read_real_account) && (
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
                ((!isAdvisory || formData.read_real_account) && !formData.exchange_id)
              }
              className="px-6 py-2.5 bg-[#111827] text-white rounded-md hover:bg-[#111827] transition-colors disabled:opacity-50 disabled:cursor-not-allowed font-medium text-sm"
            >
              {isSaving
                ? t('saving', language)
                : isEditMode
                  ? isAdvisory
                    ? pickLang(language, { zh: '保存盯盘 AI', en: 'Save Watch AI', ja: '監視AIを保存', ko: '관망 AI 저장' })
                    : t('editTrader', language)
                  : isAdvisory
                    ? pickLang(language, { zh: '创建盯盘 AI', en: 'Create Watch AI', ja: '監視AIを作成', ko: '관망 AI 생성' })
                    : t('createTraderButton', language)}
            </button>
          )}
        </div>
      </div>
    </div>
  )
}
