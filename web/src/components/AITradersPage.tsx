import React, { useState, useEffect } from 'react'
import { useNavigate } from 'react-router-dom'
import useSWR from 'swr'
import {
  Bot,
  Brain,
  Landmark,
  BarChart3,
  Trash2,
  Plus,
  Users,
  Pencil,
  Eye,
  EyeOff,
  Copy,
  Check,
  Tag,
  Network,
  Loader2,
  Play,
  Square,
  KeyRound,
  Link2,
  Send,
  X,
} from 'lucide-react'
import { toast } from 'sonner'
import { HeaderWaves } from './HeaderWaves'
import { api } from '../lib/api'
import type {
  TraderInfo,
  CreateTraderRequest,
  AIModel,
  Exchange,
  TelegramConfig,
} from '../types'
import { useLanguage } from '../contexts/LanguageContext'
import { t, pickLang, type Language } from '../i18n/translations'
import { useAuth } from '../contexts/AuthContext'
import { getExchangeIcon } from './ExchangeIcons'
import { TraderConfigModal } from './TraderConfigModal'
import { ExchangeConfigModal } from './traders/ExchangeConfigModal'
import { TelegramConfigModal } from './traders/TelegramConfigModal'
import { confirmToast } from '../lib/notify'
import {
  getModelDetailDisplayName,
  getShortName,
} from './traders/utils'

const AI_PROVIDER_CONFIG: Record<string, {
  defaultModel: string
  apiUrl: string
  apiName: string
}> = {
  deepseek: {
    defaultModel: 'deepseek-chat',
    apiUrl: 'https://platform.deepseek.com/api_keys',
    apiName: 'DeepSeek',
  },
  qwen: {
    defaultModel: 'qwen3-max',
    apiUrl: 'https://dashscope.console.aliyun.com/apiKey',
    apiName: 'Alibaba Cloud',
  },
  openai: {
    defaultModel: 'gpt-5.4',
    apiUrl: 'https://platform.openai.com/api-keys',
    apiName: 'OpenAI',
  },
  claude: {
    defaultModel: 'claude-opus-4-6',
    apiUrl: 'https://console.anthropic.com/settings/keys',
    apiName: 'Anthropic',
  },
  gemini: {
    defaultModel: 'gemini-3-pro-preview',
    apiUrl: 'https://aistudio.google.com/app/apikey',
    apiName: 'Google AI Studio',
  },
  grok: {
    defaultModel: 'grok-3-latest',
    apiUrl: 'https://console.x.ai/',
    apiName: 'xAI',
  },
  kimi: {
    defaultModel: 'moonshot-v1-auto',
    apiUrl: 'https://platform.moonshot.ai/console/api-keys',
    apiName: 'Moonshot',
  },
  minimax: {
    defaultModel: 'MiniMax-M2.5',
    apiUrl: 'https://platform.minimax.io',
    apiName: 'MiniMax',
  },
}

interface AITradersPageProps {
  onTraderSelect?: (traderId: string) => void
}

function getExchangeDisplayName(
  exchangeId: string | undefined,
  exchanges: Exchange[],
  isAdvisory?: boolean,
  initialBalance?: number,
  language?: 'zh' | 'en' | 'ja' | 'ko'
): string {
  if (!exchangeId) {
    if (isAdvisory) {
      const bal = initialBalance && initialBalance > 0 ? initialBalance : 1000
      return language
        ? pickLang(language, {
            zh: `虚拟账户 (${bal} USDT)`,
            en: `Virtual (${bal} USDT)`,
            ja: `仮想口座 (${bal} USDT)`,
            ko: `가상 계좌 (${bal} USDT)`,
          })
        : `Virtual (${bal} USDT)`
    }
    return 'Unknown'
  }
  const exchange = exchanges.find((e) => e.id === exchangeId)
  const baseName = !exchange
    ? exchangeId.substring(0, 8).toUpperCase() + '...'
    : exchange.account_name
      ? `${exchange.exchange_type?.toUpperCase() || exchange.name} - ${exchange.account_name}`
      : exchange.exchange_type?.toUpperCase() || exchange.name
  if (isAdvisory && language) {
    return `${baseName} (${pickLang(language, { zh: '只读', en: 'Read-only', ja: '読取専用', ko: '읽기 전용' })})`
  }
  return baseName
}

function isPerpDexExchange(exchangeType: string | undefined): boolean {
  if (!exchangeType) return false
  return exchangeType.toLowerCase() === 'hyperliquid'
}

function getWalletAddress(exchange: Exchange | undefined): string | undefined {
  if (!exchange) return undefined
  if (exchange.exchange_type?.toLowerCase() === 'hyperliquid') {
    return exchange.hyperliquidWalletAddr
  }
  return undefined
}

function truncateAddress(address: string, startLen = 6, endLen = 4): string {
  if (address.length <= startLen + endLen + 3) return address
  return `${address.slice(0, startLen)}...${address.slice(-endLen)}`
}

export function AITradersPage({ onTraderSelect }: AITradersPageProps) {
  const { language } = useLanguage()
  const { user, token } = useAuth()
  const navigate = useNavigate()
  const [showCreateModal, setShowCreateModal] = useState(false)
  const [createModalAdvisory, setCreateModalAdvisory] = useState(false)
  const [showEditModal, setShowEditModal] = useState(false)
  const [showModelModal, setShowModelModal] = useState(false)
  const [showExchangeModal, setShowExchangeModal] = useState(false)
  const [showTelegramModal, setShowTelegramModal] = useState(false)
  const [telegramConfig, setTelegramConfig] = useState<TelegramConfig | null>(null)
  const [editingModel, setEditingModel] = useState<string | null>(null)
  const [editingExchange, setEditingExchange] = useState<string | null>(null)
  const [editingTrader, setEditingTrader] = useState<any>(null)
  const [allModels, setAllModels] = useState<AIModel[]>([])
  const [allExchanges, setAllExchanges] = useState<Exchange[]>([])
  const [supportedModels, setSupportedModels] = useState<AIModel[]>([])
  const [visibleTraderAddresses, setVisibleTraderAddresses] = useState<Set<string>>(new Set())
  const [visibleExchangeAddresses, setVisibleExchangeAddresses] = useState<Set<string>>(new Set())
  const [copiedId, setCopiedId] = useState<string | null>(null)
  const [togglingTraderId, setTogglingTraderId] = useState<string | null>(null)
  const [deletingTraderId, setDeletingTraderId] = useState<string | null>(null)

  const toggleTraderAddressVisibility = (traderId: string) => {
    setVisibleTraderAddresses((prev) => {
      const next = new Set(prev)
      if (next.has(traderId)) next.delete(traderId)
      else next.add(traderId)
      return next
    })
  }

  const toggleExchangeAddressVisibility = (exchangeId: string) => {
    setVisibleExchangeAddresses((prev) => {
      const next = new Set(prev)
      if (next.has(exchangeId)) next.delete(exchangeId)
      else next.add(exchangeId)
      return next
    })
  }

  const handleCopyAddress = async (id: string, address: string) => {
    try {
      await navigator.clipboard.writeText(address)
      setCopiedId(id)
      setTimeout(() => setCopiedId(null), 2000)
    } catch (err) {
      console.error('Failed to copy address:', err)
    }
  }

  const { data: traders, mutate: mutateTraders, isLoading: isTradersLoading } = useSWR<TraderInfo[]>(
    user && token ? 'traders' : null,
    api.getTraders,
    { refreshInterval: 5000 }
  )

  useEffect(() => {
    const loadConfigs = async () => {
      if (!user || !token) {
        try {
          const modelsList = await api.getSupportedModels()
          setSupportedModels(modelsList)
        } catch (err) {
          console.error('Failed to load supported configs:', err)
        }
        return
      }

      try {
        const [modelConfigs, exchangeConfigs, modelsList, tgConfig] = await Promise.all([
          api.getModelConfigs(),
          api.getExchangeConfigs(),
          api.getSupportedModels(),
          api.getTelegramConfig(),
        ])
        setAllModels(modelConfigs)
        setAllExchanges(exchangeConfigs)
        setSupportedModels(modelsList)
        setTelegramConfig(tgConfig)
        if (!tgConfig.language) {
          void api.syncTelegramLanguage(language).catch(() => {})
        }
      } catch (error) {
        console.error('Failed to load configs:', error)
      }
    }
    void loadConfigs()
  }, [user, token])

  const configuredModels =
    allModels?.filter((m) => m.enabled || (m.customApiUrl && m.customApiUrl.trim() !== '')) || []

  const configuredExchanges =
    allExchanges?.filter((e) => {
      if ((e.exchange_type || e.id).toLowerCase() === 'hyperliquid') {
        return Boolean(e.hyperliquidWalletAddr && e.hyperliquidWalletAddr.trim() !== '')
      }
      return e.enabled
    }) || []

  const enabledModels = allModels?.filter((m) => m.enabled) || []
  const enabledExchanges =
    allExchanges?.filter((e) => {
      if (!e.enabled) return false
      if ((e.exchange_type || e.id).toLowerCase() === 'hyperliquid') {
        return Boolean(e.hyperliquidWalletAddr && e.hyperliquidWalletAddr.trim() !== '')
      }
      return true
    }) || []

  const isModelInUse = (modelId: string) =>
    traders?.some((tr) => tr.ai_model === modelId && tr.is_running) || false

  const getModelUsageInfo = (modelId: string) => {
    const usingTraders = traders?.filter((tr) => tr.ai_model === modelId) || []
    const runningCount = usingTraders.filter((tr) => tr.is_running).length
    return { runningCount, totalCount: usingTraders.length, usingTraders }
  }

  const isExchangeInUse = (exchangeId: string) =>
    traders?.some((tr) => tr.exchange_id === exchangeId && tr.is_running) || false

  const getExchangeUsageInfo = (exchangeId: string) => {
    const usingTraders = traders?.filter((tr) => tr.exchange_id === exchangeId) || []
    const runningCount = usingTraders.filter((tr) => tr.is_running).length
    return { runningCount, totalCount: usingTraders.length, usingTraders }
  }

  const isModelUsedByAnyTrader = (modelId: string) =>
    traders?.some((tr) => tr.ai_model === modelId) || false

  const isExchangeUsedByAnyTrader = (exchangeId: string) =>
    traders?.some((tr) => tr.exchange_id === exchangeId) || false

  const getTradersUsingModel = (modelId: string) =>
    traders?.filter((tr) => tr.ai_model === modelId) || []

  const getTradersUsingExchange = (exchangeId: string) =>
    traders?.filter((tr) => tr.exchange_id === exchangeId) || []

  const handleCreateTrader = async (data: CreateTraderRequest) => {
    try {
      const model = allModels?.find((m) => m.id === data.ai_model_id)
      const exchange = allExchanges?.find((e) => e.id === data.exchange_id)

      if (!model?.enabled) {
        toast.error(t('modelNotConfigured', language))
        return
      }
      if ((!data.is_advisory || data.exchange_id) && !exchange?.enabled) {
        toast.error(t('exchangeNotConfigured', language))
        return
      }

      await toast.promise(api.createTrader(data), {
        loading: pickLang(language, { zh: '正在创建…', en: 'Creating...', ja: '作成中...', ko: '생성 중...' }),
        success: pickLang(language, { zh: '创建成功', en: 'Created successfully', ja: '作成しました', ko: '생성되었습니다' }),
        error: pickLang(language, { zh: '创建失败', en: 'Failed to create', ja: '作成に失敗しました', ko: '생성에 실패했습니다' }),
      })
      setShowCreateModal(false)
      await mutateTraders()
    } catch (error) {
      console.error('Failed to create trader:', error)
    }
  }

  const handleEditTrader = async (traderId: string) => {
    try {
      const traderConfig = await api.getTraderConfig(traderId)
      setEditingTrader(traderConfig)
      setShowEditModal(true)
    } catch (error) {
      console.error('Failed to fetch trader config:', error)
      toast.error(t('getTraderConfigFailed', language))
    }
  }

  const handleSaveEditTrader = async (data: CreateTraderRequest) => {
    if (!editingTrader) return

    try {
      const model = enabledModels?.find((m) => m.id === data.ai_model_id)
      const exchange = enabledExchanges?.find((e) => e.id === data.exchange_id)

      if (!model) {
        toast.error(t('modelConfigNotExist', language))
        return
      }
      const isAdvisory = Boolean(editingTrader.is_advisory ?? data.is_advisory)
      if ((!isAdvisory || data.exchange_id) && !exchange) {
        toast.error(t('exchangeConfigNotExist', language))
        return
      }

      const request = {
        name: data.name,
        ai_model_id: data.ai_model_id,
        fallback_ai_model_id: data.fallback_ai_model_id,
        exchange_id: data.exchange_id,
        strategy_id: data.strategy_id,
        initial_balance: data.initial_balance,
        scan_interval_minutes: data.scan_interval_minutes,
        idle_scan_interval_minutes: data.idle_scan_interval_minutes,
        is_cross_margin: data.is_cross_margin,
        show_in_competition: isAdvisory ? false : data.show_in_competition,
        is_advisory: isAdvisory,
        notify_telegram: data.notify_telegram,
        notify_dedup_1h: data.notify_dedup_1h,
      }

      await toast.promise(api.updateTrader(editingTrader.trader_id, request), {
        loading: pickLang(language, { zh: '正在保存…', en: 'Saving...', ja: '保存中...', ko: '저장 중...' }),
        success: pickLang(language, { zh: '保存成功', en: 'Saved successfully', ja: '保存しました', ko: '저장되었습니다' }),
        error: pickLang(language, { zh: '保存失败', en: 'Failed to save', ja: '保存に失敗しました', ko: '저장에 실패했습니다' }),
      })
      setShowEditModal(false)
      setEditingTrader(null)
      await mutateTraders()
    } catch (error) {
      console.error('Failed to update trader:', error)
    }
  }

  const handleDeleteTrader = async (trader: TraderInfo) => {
    if (trader.is_running) {
      toast.info(
        pickLang(language, {
          zh: '请先停止交易员再删除',
          en: 'Stop trader before deleting',
          ja: '削除する前にトレーダーを停止してください',
          ko: '삭제하기 전에 트레이더를 중지해 주세요',
        })
      )
      return
    }
    if (deletingTraderId === trader.trader_id) return

    const ok = await confirmToast(t('confirmDeleteTrader', language))
    if (!ok) return

    setDeletingTraderId(trader.trader_id)
    try {
      await toast.promise(api.deleteTrader(trader.trader_id), {
        loading: pickLang(language, { zh: '正在删除…', en: 'Deleting...', ja: '削除中...', ko: '삭제 중...' }),
        success: pickLang(language, { zh: '删除成功', en: 'Deleted successfully', ja: '削除しました', ko: '삭제되었습니다' }),
        error: pickLang(language, { zh: '删除失败', en: 'Failed to delete', ja: '削除に失敗しました', ko: '삭제에 실패했습니다' }),
      })
      await mutateTraders()
    } catch (error) {
      console.error('Failed to delete trader:', error)
    } finally {
      setDeletingTraderId(null)
    }
  }

  const handleToggleTrader = async (traderId: string, running: boolean) => {
    if (togglingTraderId === traderId) return
    setTogglingTraderId(traderId)
    try {
      if (running) {
        await toast.promise(api.stopTrader(traderId), {
          loading: pickLang(language, { zh: '正在停止…', en: 'Stopping...', ja: '停止中...', ko: '중지 중...' }),
          success: pickLang(language, { zh: '已停止', en: 'Stopped', ja: '停止しました', ko: '중지되었습니다' }),
          error: pickLang(language, { zh: '停止失败', en: 'Failed to stop', ja: '停止に失敗しました', ko: '중지에 실패했습니다' }),
        })
      } else {
        await toast.promise(api.startTrader(traderId), {
          loading: pickLang(language, { zh: '正在启动…', en: 'Starting...', ja: '起動中...', ko: '시작 중...' }),
          success: pickLang(language, { zh: '已启动', en: 'Started', ja: '起動しました', ko: '시작되었습니다' }),
          error: pickLang(language, { zh: '启动失败', en: 'Failed to start', ja: '起動に失敗しました', ko: '시작에 실패했습니다' }),
        })
      }
      await mutateTraders()
    } catch (error) {
      console.error('Failed to toggle trader:', error)
    } finally {
      setTogglingTraderId(null)
    }
  }

  const handleToggleCompetition = async (traderId: string, currentShowInCompetition: boolean) => {
    try {
      const newValue = !currentShowInCompetition
      await toast.promise(api.toggleCompetition(traderId, newValue), {
        loading: pickLang(language, { zh: '正在更新…', en: 'Updating...', ja: '更新中...', ko: '업데이트 중...' }),
        success: newValue
          ? pickLang(language, { zh: '已在竞技场显示', en: 'Visible in competition', ja: 'アリーナに表示しました', ko: '컴페티션에 표시되었습니다' })
          : pickLang(language, { zh: '已在竞技场隐藏', en: 'Hidden from competition', ja: 'アリーナから非表示にしました', ko: '컴페티션에서 숨겨졌습니다' }),
        error: pickLang(language, { zh: '更新失败', en: 'Failed to update', ja: '更新に失敗しました', ko: '업데이트에 실패했습니다' }),
      })
      await mutateTraders()
    } catch (error) {
      console.error('Failed to toggle competition visibility:', error)
    }
  }

  const handleModelClick = (modelId: string) => {
    if (isModelInUse(modelId)) {
      const runningNames = getTradersUsingModel(modelId)
        .filter((tr) => tr.is_running)
        .map((tr) => tr.trader_name)
        .join(', ')
      toast.info(
        pickLang(language, {
          zh: `模型正被运行中的交易员 (${runningNames}) 使用，请先停止后再编辑`,
          en: `Model is in use by running trader(s): ${runningNames}. Stop them before editing.`,
          ja: `稼働中のトレーダー (${runningNames}) が使用中のため、停止してから編集してください`,
          ko: `실행 중인 트레이더(${runningNames})가 사용 중이므로 중지 후 편집해 주세요`,
        })
      )
      return
    }
    setEditingModel(modelId)
    setShowModelModal(true)
  }

  const handleExchangeClick = (exchangeId: string) => {
    if (isExchangeInUse(exchangeId)) {
      const runningNames = getTradersUsingExchange(exchangeId)
        .filter((tr) => tr.is_running)
        .map((tr) => tr.trader_name)
        .join(', ')
      toast.info(
        pickLang(language, {
          zh: `交易所正被运行中的交易员 (${runningNames}) 使用，请先停止后再编辑`,
          en: `Exchange is in use by running trader(s): ${runningNames}. Stop them before editing.`,
          ja: `稼働中のトレーダー (${runningNames}) が使用中のため、停止してから編集してください`,
          ko: `실행 중인 트레이더(${runningNames})가 사용 중이므로 중지 후 편집해 주세요`,
        })
      )
      return
    }
    setEditingExchange(exchangeId)
    setShowExchangeModal(true)
  }

  const handleDeleteConfig = async <T extends { id: string }>(config: {
    id: string
    type: 'model' | 'exchange'
    checkInUse: (id: string) => boolean
    getUsingTraders: (id: string) => TraderInfo[]
    cannotDeleteKey: string
    confirmDeleteKey: string
    allItems: T[] | undefined
    clearFields: (item: T) => T
    buildRequest: (items: T[]) => any
    updateApi: (request: any) => Promise<void>
    refreshApi: () => Promise<T[]>
    setItems: (items: T[]) => void
    closeModal: () => void
  }) => {
    if (config.checkInUse(config.id)) {
      const usingTraders = config.getUsingTraders(config.id)
      const traderNames = usingTraders.map((tr) => tr.trader_name).join(', ')
      toast.error(
        `${t(config.cannotDeleteKey, language)} · ${t('tradersUsing', language)}: ${traderNames} · ${t('pleaseDeleteTradersFirst', language)}`
      )
      return
    }

    const ok = await confirmToast(t(config.confirmDeleteKey, language))
    if (!ok) return

    try {
      const updatedItems =
        config.allItems?.map((item) =>
          item.id === config.id ? config.clearFields(item) : item
        ) || []

      const request = config.buildRequest(updatedItems)
      await toast.promise(config.updateApi(request), {
        loading: pickLang(language, { zh: '正在更新配置…', en: 'Updating config...', ja: '設定を更新中...', ko: '설정 업데이트 중...' }),
        success: pickLang(language, { zh: '配置已更新', en: 'Config updated', ja: '設定を更新しました', ko: '설정이 업데이트되었습니다' }),
        error: pickLang(language, { zh: '更新配置失败', en: 'Failed to update config', ja: '設定の更新に失敗しました', ko: '설정 업데이트에 실패했습니다' }),
      })

      const refreshedItems = await config.refreshApi()
      config.setItems(refreshedItems)
      config.closeModal()
    } catch (error) {
      console.error(`Failed to delete ${config.type} config:`, error)
    }
  }

  const handleDeleteModelConfig = async (modelId: string) => {
    await handleDeleteConfig({
      id: modelId,
      type: 'model',
      checkInUse: isModelUsedByAnyTrader,
      getUsingTraders: getTradersUsingModel,
      cannotDeleteKey: 'cannotDeleteModelInUse',
      confirmDeleteKey: 'confirmDeleteModel',
      allItems: allModels,
      clearFields: (m) => ({
        ...m,
        apiKey: '',
        customApiUrl: '',
        customModelName: '',
        protocol: 'openai' as const,
        enabled: false,
      }),
      buildRequest: (models) => ({
        models: Object.fromEntries(
          models.map((model) => [
            model.provider,
            {
              name: model.name,
              protocol: model.protocol || 'openai',
              enabled: model.enabled,
              api_key: model.apiKey || '',
              custom_api_url: model.customApiUrl || '',
              custom_model_name: model.customModelName || '',
            },
          ])
        ),
      }),
      updateApi: api.updateModelConfigs,
      refreshApi: api.getModelConfigs,
      setItems: (items) => setAllModels([...items]),
      closeModal: () => {
        setShowModelModal(false)
        setEditingModel(null)
      },
    })
  }

  const handleSaveModelConfig = async (
    modelId: string,
    displayName: string,
    protocol: 'openai' | 'anthropic',
    apiKey: string,
    customApiUrl?: string,
    customModelName?: string
  ) => {
    try {
      const existingModel = allModels?.find((m) => m.id === modelId)
      const modelToUpdate = existingModel || supportedModels?.find((m) => m.id === modelId)
      if (!modelToUpdate) {
        toast.error(t('modelNotExist', language))
        return
      }

      const updatedModels = existingModel
        ? allModels?.map((m) =>
            m.id === modelId
              ? {
                  ...m,
                  name: displayName || m.name,
                  protocol: protocol || m.protocol || 'openai',
                  apiKey,
                  customApiUrl: customApiUrl || '',
                  customModelName: customModelName || '',
                  enabled: true,
                }
              : m
          ) || []
        : [
            ...(allModels || []),
            {
              ...modelToUpdate,
              name: displayName || modelToUpdate.name,
              protocol: protocol || 'openai',
              apiKey,
              customApiUrl: customApiUrl || '',
              customModelName: customModelName || '',
              enabled: true,
            },
          ]

      const request = {
        models: Object.fromEntries(
          updatedModels.map((model) => [
            model.provider,
            {
              name: model.name,
              protocol: model.protocol || 'openai',
              enabled: model.enabled,
              api_key: model.apiKey || '',
              custom_api_url: model.customApiUrl || '',
              custom_model_name: model.customModelName || '',
            },
          ])
        ),
      }

      await toast.promise(api.updateModelConfigs(request), {
        loading: pickLang(language, { zh: '正在更新模型配置…', en: 'Updating model config...', ja: 'モデル設定を更新中...', ko: '모델 설정 업데이트 중...' }),
        success: pickLang(language, { zh: '模型配置已更新', en: 'Model config updated', ja: 'モデル設定を更新しました', ko: '모델 설정이 업데이트되었습니다' }),
        error: pickLang(language, { zh: '更新模型配置失败', en: 'Failed to update model config', ja: 'モデル設定の更新に失敗しました', ko: '모델 설정 업데이트에 실패했습니다' }),
      })

      const refreshedModels = await api.getModelConfigs()
      setAllModels(refreshedModels)
      setShowModelModal(false)
      setEditingModel(null)
    } catch (error) {
      console.error('Failed to save model config:', error)
    }
  }

  const handleDeleteExchangeConfig = async (exchangeId: string) => {
    if (isExchangeUsedByAnyTrader(exchangeId)) {
      const traderNames = getTradersUsingExchange(exchangeId)
        .map((tr) => tr.trader_name)
        .join(', ')
      toast.error(`${t('cannotDeleteExchangeInUse', language)}: ${traderNames}`)
      return
    }

    const ok = await confirmToast(t('confirmDeleteExchange', language))
    if (!ok) return

    try {
      await toast.promise(api.deleteExchange(exchangeId), {
        loading: pickLang(language, { zh: '正在删除交易所账户…', en: 'Deleting exchange account...', ja: '取引所アカウントを削除中...', ko: '거래소 계정 삭제 중...' }),
        success: pickLang(language, { zh: '交易所账户已删除', en: 'Exchange account deleted', ja: '取引所アカウントを削除しました', ko: '거래소 계정이 삭제되었습니다' }),
        error: pickLang(language, { zh: '删除交易所账户失败', en: 'Failed to delete exchange account', ja: '取引所アカウントの削除に失敗しました', ko: '거래소 계정 삭제에 실패했습니다' }),
      })

      const refreshedExchanges = await api.getExchangeConfigs()
      setAllExchanges(refreshedExchanges)
      setShowExchangeModal(false)
      setEditingExchange(null)
    } catch (error) {
      console.error('Failed to delete exchange config:', error)
    }
  }

  const handleSaveExchangeConfig = async (
    exchangeId: string | null,
    exchangeType: string,
    accountName: string,
    apiKey: string,
    secretKey?: string,
    passphrase?: string,
    testnet?: boolean,
    hyperliquidWalletAddr?: string
  ) => {
    try {
      if (exchangeId) {
        const existingExchange = allExchanges?.find((e) => e.id === exchangeId)
        if (!existingExchange) {
          toast.error(t('exchangeNotExist', language))
          return
        }

        const request = {
          exchanges: {
            [exchangeId]: {
              enabled: true,
              api_key: apiKey || '',
              secret_key: secretKey || '',
              passphrase: passphrase || '',
              testnet: testnet || false,
              hyperliquid_wallet_addr: hyperliquidWalletAddr || '',
            },
          },
        }

        await toast.promise(api.updateExchangeConfigsEncrypted(request), {
          loading: pickLang(language, { zh: '正在更新交易所配置…', en: 'Updating exchange config...', ja: '取引所設定を更新中...', ko: '거래소 설정 업데이트 중...' }),
          success: pickLang(language, { zh: '交易所配置已更新', en: 'Exchange config updated', ja: '取引所設定を更新しました', ko: '거래소 설정이 업데이트되었습니다' }),
          error: pickLang(language, { zh: '更新交易所配置失败', en: 'Failed to update exchange config', ja: '取引所設定の更新に失敗しました', ko: '거래소 설정 업데이트에 실패했습니다' }),
        })
      } else {
        const createRequest = {
          exchange_type: exchangeType,
          account_name: accountName,
          enabled: true,
          api_key: apiKey || '',
          secret_key: secretKey || '',
          passphrase: passphrase || '',
          testnet: testnet || false,
          hyperliquid_wallet_addr: hyperliquidWalletAddr || '',
        }

        await toast.promise(api.createExchangeEncrypted(createRequest), {
          loading: pickLang(language, { zh: '正在创建交易所账户…', en: 'Creating exchange account...', ja: '取引所アカウントを作成中...', ko: '거래소 계정 생성 중...' }),
          success: pickLang(language, { zh: '交易所账户已创建', en: 'Exchange account created', ja: '取引所アカウントを作成しました', ko: '거래소 계정이 생성되었습니다' }),
          error: pickLang(language, { zh: '创建交易所账户失败', en: 'Failed to create exchange account', ja: '取引所アカウントの作成に失敗しました', ko: '거래소 계정 생성에 실패했습니다' }),
        })
      }

      const refreshedExchanges = await api.getExchangeConfigs()
      setAllExchanges(refreshedExchanges)
      setShowExchangeModal(false)
      setEditingExchange(null)
    } catch (error) {
      console.error('Failed to save exchange config:', error)
    }
  }

  const runningTradersCount = traders?.filter((tr) => tr.is_running).length || 0

  return (
    <div className="min-h-screen bg-[#F4F6F8] text-[#111827] pb-14">
      <div className="max-w-[1600px] mx-auto px-4 md:px-6 pt-5 space-y-4">
        {/* Header Bar */}
        <section className="relative overflow-hidden bg-[#FAFBFB] border border-[#E5E9EC] rounded-lg px-5 py-4 flex flex-col md:flex-row md:items-center justify-between gap-4">
          <HeaderWaves />
          <div className="relative z-10 flex items-center gap-3">
            <div className="w-9 h-9 rounded-md bg-[#FAFBFB] border border-[#E5E9EC] flex items-center justify-center text-[#111827]">
              <Bot className="w-4 h-4" />
            </div>
            <div>
              <div className="flex items-center gap-2.5">
                <h1 className="text-lg font-semibold text-[#111827] tracking-tight">
                  {t('aiTraders', language)}
                </h1>
                <span className="font-mono text-xs tabular-nums bg-[#EEF2F5] text-[#6B7280] border border-[#E5E9EC] px-2 py-0.5 rounded">
                  {traders?.length || 0}
                </span>
              </div>
              <p className="text-[13px] text-[#6B7280] mt-0.5 flex items-center gap-2 font-mono tabular-nums">
                <span
                  className={`w-1.5 h-1.5 rounded-full ${
                    runningTradersCount > 0 ? 'bg-[#16A34A]' : 'bg-[#9CA3AF]'
                  }`}
                />
                <span>
                  {pickLang(language, {
                    zh: `${runningTradersCount} 个运行中`,
                    en: `${runningTradersCount} running`,
                    ja: `${runningTradersCount} 件稼働中`,
                    ko: `${runningTradersCount}개 실행 중`,
                  })}
                </span>
              </p>
            </div>
          </div>

          <div className="relative z-10 flex items-center gap-2 flex-wrap">
            <button
              type="button"
              onClick={() => {
                setEditingModel(null)
                setShowModelModal(true)
              }}
              className="px-3.5 py-2 rounded-md text-[13px] font-medium border border-[#E5E9EC] bg-white text-[#111827] hover:bg-[#FAFBFB] hover:border-[#D1D9DF] transition-colors inline-flex items-center gap-1.5"
            >
              <Brain className="w-3.5 h-3.5 text-[#6B7280]" />
              <span>
                {pickLang(language, {
                  zh: '配置模型',
                  en: 'Models',
                  ja: 'モデル設定',
                  ko: '모델 설정',
                })}
              </span>
            </button>

            <button
              type="button"
              onClick={() => {
                setEditingExchange(null)
                setShowExchangeModal(true)
              }}
              className="px-3.5 py-2 rounded-md text-[13px] font-medium border border-[#E5E9EC] bg-white text-[#111827] hover:bg-[#FAFBFB] hover:border-[#D1D9DF] transition-colors inline-flex items-center gap-1.5"
            >
              <Landmark className="w-3.5 h-3.5 text-[#6B7280]" />
              <span>
                {pickLang(language, {
                  zh: '交易所密钥',
                  en: 'Exchanges',
                  ja: '取引所設定',
                  ko: '거래소 설정',
                })}
              </span>
            </button>

            <button
              type="button"
              onClick={() => setShowTelegramModal(true)}
              className="px-3.5 py-2 rounded-md text-[13px] font-medium border border-[#E5E9EC] bg-white text-[#111827] hover:bg-[#FAFBFB] hover:border-[#D1D9DF] transition-colors inline-flex items-center gap-1.5"
            >
              <Send className="w-3.5 h-3.5 text-[#6B7280]" />
              <span>
                {pickLang(language, {
                  zh: '电报通知',
                  en: 'Telegram',
                  ja: 'Telegram通知',
                  ko: '텔레그램 알림',
                })}
              </span>
              {telegramConfig?.enabled && telegramConfig?.has_bot_token && Boolean(telegramConfig?.chat_id) && (
                <span className="w-1.5 h-1.5 rounded-full bg-[#16A34A]" />
              )}
            </button>

            <button
              type="button"
              onClick={() => {
                setCreateModalAdvisory(true)
                setShowCreateModal(true)
              }}
              disabled={configuredModels.length === 0}
              title={
                configuredModels.length === 0
                  ? t('configureModelsFirst', language)
                  : undefined
              }
              className="px-3.5 py-2 rounded-md text-[13px] font-medium border border-[#CBD5E1] bg-white text-[#0F172A] hover:bg-[#FAFBFB] hover:border-[#94A3B8] disabled:opacity-40 disabled:cursor-not-allowed transition-colors inline-flex items-center gap-1.5"
            >
              <Eye className="w-3.5 h-3.5 text-[#6B7280]" />
              <span>
                {pickLang(language, {
                  zh: '创建盯盘 AI',
                  en: 'Create Watch AI',
                  ja: '監視AI作成',
                  ko: '관망 AI 생성',
                })}
              </span>
            </button>

            <button
              type="button"
              onClick={() => {
                setCreateModalAdvisory(false)
                setShowCreateModal(true)
              }}
              disabled={configuredModels.length === 0 || configuredExchanges.length === 0}
              title={
                configuredModels.length === 0 || configuredExchanges.length === 0
                  ? t('configureModelsAndExchangesFirst', language)
                  : undefined
              }
              className="px-4 py-2 rounded-md text-[13px] font-medium bg-[#E2E8F0] text-[#0F172A] border border-[#CBD5E1] hover:bg-[#CBD5E1] disabled:opacity-40 disabled:cursor-not-allowed transition-colors inline-flex items-center gap-1.5"
            >
              <Plus className="w-3.5 h-3.5" />
              <span>{t('createTrader', language)}</span>
            </button>
          </div>
        </section>

        {/* Models & Exchanges Grid */}
        <div className="grid grid-cols-1 lg:grid-cols-2 gap-4">
          {/* AI Models */}
          <section className="bg-white border border-[#E5E9EC] rounded-lg overflow-hidden">
            <div className="px-5 py-3 border-b border-[#E5E9EC] bg-[#FAFBFB]/60 flex items-center justify-between">
              <div className="flex items-center gap-2">
                <Brain className="w-4 h-4 text-[#6B7280]" />
                <h2 className="text-[15px] font-semibold text-[#111827]">{t('aiModels', language)}</h2>
              </div>
              <span className="font-mono text-[13px] tabular-nums text-[#6B7280]">
                {configuredModels.length}
              </span>
            </div>

            {configuredModels.length > 0 ? (
              <div className="divide-y divide-[#E9EDF1]">
                {configuredModels.map((model) => {
                  const inUse = isModelInUse(model.id)
                  const usageInfo = getModelUsageInfo(model.id)
                  return (
                    <div
                      key={model.id}
                      onClick={() => handleModelClick(model.id)}
                      className={`px-5 py-3.5 flex items-center justify-between gap-3 transition-colors ${
                        inUse
                          ? 'bg-[#FAFBFB]/40 cursor-not-allowed'
                          : 'hover:bg-[#FAFBFB] cursor-pointer'
                      }`}
                    >
                      <div className="flex items-center gap-3 min-w-0">
                        <div className="w-9 h-9 rounded-md bg-[#EEF2F5] border border-[#E5E9EC] flex items-center justify-center text-[#111827] shrink-0">
                          <Bot className="w-4 h-4" />
                        </div>
                        <div className="min-w-0">
                          <div className="text-sm font-semibold text-[#111827] truncate">
                            {model.name || model.provider}
                          </div>
                          <div className="text-xs font-mono text-[#6B7280] truncate">
                            {model.customModelName || AI_PROVIDER_CONFIG[model.provider]?.defaultModel || model.provider}
                          </div>
                        </div>
                      </div>

                      <div className="shrink-0">
                        {usageInfo.totalCount > 0 ? (
                          <span
                            className={`px-2 py-0.5 rounded text-xs font-mono tabular-nums border ${
                              usageInfo.runningCount > 0
                                ? 'bg-[#F0FDF4] text-[#15803D] border-[#BBF7D0]'
                                : 'bg-[#EEF2F5] text-[#6B7280] border-[#E5E9EC]'
                            }`}
                          >
                            {usageInfo.runningCount}/{usageInfo.totalCount} active
                          </span>
                        ) : (
                          <span className="text-xs font-mono text-[#6B7280]">
                            {pickLang(language, { zh: '就绪', en: 'Standby', ja: '待機中', ko: '대기 중' })}
                          </span>
                        )}
                      </div>
                    </div>
                  )
                })}
              </div>
            ) : (
              <div className="py-10 px-6 text-center">
                <Brain className="w-6 h-6 mx-auto mb-2 text-[#9CA3AF]" />
                <div className="text-[13px] text-[#6B7280]">{t('noModelsConfigured', language)}</div>
              </div>
            )}
          </section>

          {/* Exchanges */}
          <section className="bg-white border border-[#E5E9EC] rounded-lg overflow-hidden">
            <div className="px-5 py-3 border-b border-[#E5E9EC] bg-[#FAFBFB]/60 flex items-center justify-between">
              <div className="flex items-center gap-2">
                <Landmark className="w-4 h-4 text-[#6B7280]" />
                <h2 className="text-[15px] font-semibold text-[#111827]">{t('exchanges', language)}</h2>
              </div>
              <span className="font-mono text-[13px] tabular-nums text-[#6B7280]">
                {configuredExchanges.length}
              </span>
            </div>

            {configuredExchanges.length > 0 ? (
              <div className="divide-y divide-[#E9EDF1]">
                {configuredExchanges.map((exchange) => {
                  const inUse = isExchangeInUse(exchange.id)
                  const usageInfo = getExchangeUsageInfo(exchange.id)
                  const walletAddr = exchange.hyperliquidWalletAddr
                  const isVisible = visibleExchangeAddresses.has(exchange.id)
                  const isCopied = copiedId === `exchange-${exchange.id}`
                  return (
                    <div
                      key={exchange.id}
                      onClick={() => handleExchangeClick(exchange.id)}
                      className={`px-5 py-3.5 flex items-center justify-between gap-3 transition-colors ${
                        inUse
                          ? 'bg-[#FAFBFB]/40 cursor-not-allowed'
                          : 'hover:bg-[#FAFBFB] cursor-pointer'
                      }`}
                    >
                      <div className="flex items-center gap-3 min-w-0">
                        <div className="w-9 h-9 rounded-md bg-white border border-[#E5E9EC] flex items-center justify-center shrink-0">
                          {getExchangeIcon(exchange.exchange_type || exchange.id, { width: 18, height: 18 })}
                        </div>
                        <div className="min-w-0">
                          <div className="text-sm font-semibold text-[#111827] truncate flex items-center gap-2">
                            <span>{exchange.exchange_type?.toUpperCase() || getShortName(exchange.name)}</span>
                            <span className="font-mono text-xs font-normal text-[#6B7280] bg-[#EEF2F5] border border-[#E5E9EC] px-1.5 py-0.5 rounded">
                              {exchange.account_name || 'DEFAULT'}
                            </span>
                          </div>
                          <div className="text-xs font-mono text-[#6B7280]">
                            {exchange.type?.toUpperCase() || 'CEX'}
                          </div>
                        </div>
                      </div>

                      <div className="flex items-center gap-3 shrink-0">
                        {exchange.type === 'dex' && walletAddr && (
                          <div
                            className="flex items-center gap-1 bg-[#FAFBFB] border border-[#E5E9EC] px-2 py-0.5 rounded text-xs font-mono text-[#6B7280]"
                            onClick={(e) => e.stopPropagation()}
                          >
                            <span>{isVisible ? walletAddr : truncateAddress(walletAddr)}</span>
                            <button
                              type="button"
                              onClick={(e) => {
                                e.stopPropagation()
                                toggleExchangeAddressVisibility(exchange.id)
                              }}
                              className="p-0.5 text-[#6B7280] hover:text-[#111827]"
                            >
                              {isVisible ? <EyeOff className="w-3.5 h-3.5" /> : <Eye className="w-3.5 h-3.5" />}
                            </button>
                            <button
                              type="button"
                              onClick={(e) => {
                                e.stopPropagation()
                                void handleCopyAddress(`exchange-${exchange.id}`, walletAddr)
                              }}
                              className="p-0.5 text-[#6B7280] hover:text-[#111827]"
                            >
                              {isCopied ? <Check className="w-3.5 h-3.5 text-[#15803D]" /> : <Copy className="w-3.5 h-3.5" />}
                            </button>
                          </div>
                        )}

                        {usageInfo.totalCount > 0 ? (
                          <span
                            className={`px-2 py-0.5 rounded text-xs font-mono tabular-nums border ${
                              usageInfo.runningCount > 0
                                ? 'bg-[#F0FDF4] text-[#15803D] border-[#BBF7D0]'
                                : 'bg-[#EEF2F5] text-[#6B7280] border-[#E5E9EC]'
                            }`}
                          >
                            {usageInfo.runningCount}/{usageInfo.totalCount} active
                          </span>
                        ) : (
                          <span className="text-xs font-mono text-[#6B7280]">
                            {pickLang(language, { zh: '就绪', en: 'Standby', ja: '待機中', ko: '대기 중' })}
                          </span>
                        )}
                      </div>
                    </div>
                  )
                })}
              </div>
            ) : (
              <div className="py-10 px-6 text-center">
                <Landmark className="w-6 h-6 mx-auto mb-2 text-[#9CA3AF]" />
                <div className="text-[13px] text-[#6B7280]">{t('noExchangesConfigured', language)}</div>
              </div>
            )}
          </section>
        </div>

        {/* Traders List */}
        <section className="bg-white border border-[#E5E9EC] rounded-lg overflow-hidden">
          <div className="px-5 py-3 border-b border-[#E5E9EC] bg-[#FAFBFB]/60 flex items-center justify-between">
            <div className="flex items-center gap-2">
              <Users className="w-4 h-4 text-[#6B7280]" />
              <h2 className="text-[15px] font-semibold text-[#111827]">{t('currentTraders', language)}</h2>
            </div>
            <span className="font-mono text-[13px] tabular-nums text-[#6B7280]">
              {traders?.length || 0}
            </span>
          </div>

          {isTradersLoading ? (
            <div className="divide-y divide-[#E9EDF1] animate-pulse">
              {[1, 2, 3].map((i) => (
                <div key={i} className="px-5 py-4 flex items-center justify-between gap-4">
                  <div className="space-y-2">
                    <div className="h-4 w-36 bg-[#E9EDF1] rounded" />
                    <div className="h-3 w-48 bg-[#EEF2F5] rounded" />
                  </div>
                  <div className="flex gap-2">
                    <div className="h-7 w-16 bg-[#EEF2F5] rounded" />
                    <div className="h-7 w-16 bg-[#EEF2F5] rounded" />
                    <div className="h-7 w-16 bg-[#EEF2F5] rounded" />
                  </div>
                </div>
              ))}
            </div>
          ) : traders && traders.length > 0 ? (
            <div className="divide-y divide-[#E9EDF1]">
              {traders.map((trader) => {
                const exchange = allExchanges.find((e) => e.id === trader.exchange_id)
                const walletAddr = getWalletAddress(exchange)
                const isPerpDex = isPerpDexExchange(exchange?.exchange_type)
                const isAddrVisible = visibleTraderAddresses.has(trader.trader_id)
                const isCopied = copiedId === trader.trader_id
                const isToggling = togglingTraderId === trader.trader_id
                const isDeleting = deletingTraderId === trader.trader_id

                return (
                  <div
                    key={trader.trader_id}
                    className="px-5 py-3.5 flex flex-col md:flex-row md:items-center justify-between gap-3 hover:bg-[#FAFBFB]/70 transition-colors"
                  >
                    <div className="min-w-0">
                      <div className="flex items-center gap-2.5 flex-wrap">
                        <span className="text-[15px] font-semibold text-[#111827] truncate">
                          {trader.trader_name}
                        </span>
                        {trader.is_advisory && (
                          <span className="inline-flex items-center gap-1 px-2 py-0.5 rounded text-xs font-medium bg-[#EEF2F5] text-[#374151] border border-[#D1D9DF]">
                            <Eye className="w-3 h-3 text-[#6B7280]" />
                            {pickLang(language, {
                              zh: '盯盘 AI',
                              en: 'Watch AI',
                              ja: '監視AI',
                              ko: '관망 AI',
                            })}
                          </span>
                        )}
                        {trader.notify_telegram && (
                          <span
                            className="inline-flex items-center gap-1 px-1.5 py-0.5 rounded text-xs font-mono bg-[#FAFBFB] text-[#6B7280] border border-[#E5E9EC]"
                            title={pickLang(language, {
                              zh: '已开启电报推送',
                              en: 'Telegram alerts enabled',
                              ja: 'Telegram通知有効',
                              ko: '텔레그램 알림 활성화됨',
                            })}
                          >
                            <Send className="w-2.5 h-2.5" />
                            TG
                          </span>
                        )}
                        <span
                          className={`inline-flex items-center gap-1.5 px-2 py-0.5 rounded text-xs font-mono border ${
                            trader.is_running
                              ? 'bg-[#F0FDF4] text-[#15803D] border-[#BBF7D0]'
                              : 'bg-[#EEF2F5] text-[#6B7280] border-[#E5E9EC]'
                          }`}
                        >
                          <span
                            className={`w-1.5 h-1.5 rounded-full ${
                              trader.is_running ? 'bg-[#16A34A]' : 'bg-[#9CA3AF]'
                            }`}
                          />
                          {trader.is_running ? t('running', language) : t('stopped', language)}
                        </span>
                      </div>

                      <div className="text-[13px] font-mono text-[#6B7280] mt-1 flex items-center gap-2 flex-wrap">
                        <span className="text-[#6B7280]">
                          {getModelDetailDisplayName(trader.ai_model, allModels)}
                        </span>
                        <span className="text-[#D1D9DF]">/</span>
                        <span>
                          {getExchangeDisplayName(
                            trader.exchange_id,
                            allExchanges,
                            trader.is_advisory,
                            trader.initial_balance,
                            language
                          )}
                        </span>
                        {trader.strategy_name && (
                          <>
                            <span className="text-[#D1D9DF]">/</span>
                            <span>{trader.strategy_name}</span>
                          </>
                        )}
                      </div>
                    </div>

                    <div className="flex items-center gap-2 flex-wrap">
                      {isPerpDex && walletAddr && (
                        <div className="flex items-center gap-1 px-2 py-1 rounded bg-[#FAFBFB] border border-[#E5E9EC] text-xs font-mono text-[#6B7280]">
                          <span>{isAddrVisible ? walletAddr : truncateAddress(walletAddr)}</span>
                          <button
                            type="button"
                            onClick={(e) => {
                              e.stopPropagation()
                              toggleTraderAddressVisibility(trader.trader_id)
                            }}
                            className="p-0.5 text-[#6B7280] hover:text-[#111827]"
                            title={
                              isAddrVisible
                                ? pickLang(language, { zh: '隐藏', en: 'Hide', ja: '非表示', ko: '숨기기' })
                                : pickLang(language, { zh: '显示', en: 'Show', ja: '表示', ko: '보기' })
                            }
                          >
                            {isAddrVisible ? <EyeOff className="w-3 h-3" /> : <Eye className="w-3 h-3" />}
                          </button>
                          <button
                            type="button"
                            onClick={(e) => {
                              e.stopPropagation()
                              void handleCopyAddress(trader.trader_id, walletAddr)
                            }}
                            className="p-0.5 text-[#6B7280] hover:text-[#111827]"
                            title={pickLang(language, { zh: '复制', en: 'Copy', ja: 'コピー', ko: '복사' })}
                          >
                            {isCopied ? <Check className="w-3 h-3 text-[#15803D]" /> : <Copy className="w-3 h-3" />}
                          </button>
                        </div>
                      )}

                      <button
                        type="button"
                        onClick={() => {
                          if (onTraderSelect) {
                            onTraderSelect(trader.trader_id)
                          } else {
                            const slug = `${trader.trader_name}-${trader.trader_id.slice(0, 4)}`
                            navigate(`/dashboard?trader=${encodeURIComponent(slug)}`)
                          }
                        }}
                        className="px-3 py-1.5 rounded-md text-[13px] font-medium inline-flex items-center gap-1.5 border border-[#E5E9EC] bg-white text-[#111827] hover:bg-[#FAFBFB] hover:border-[#111827] transition-colors"
                      >
                        <BarChart3 className="w-3.5 h-3.5" />
                        <span>{t('view', language)}</span>
                      </button>

                      <button
                        type="button"
                        onClick={() => void handleToggleTrader(trader.trader_id, trader.is_running || false)}
                        disabled={isToggling}
                        className={`px-3 py-1.5 rounded-md text-[13px] font-medium inline-flex items-center gap-1.5 transition-colors disabled:opacity-50 ${
                          trader.is_running
                            ? 'bg-white text-[#111827] border border-[#D1D9DF] hover:border-[#B91C1C] hover:text-[#B91C1C] hover:bg-[#FEF2F2]'
                            : 'bg-[#111827] text-white hover:bg-[#111827]'
                        }`}
                      >
                        {isToggling ? (
                          <Loader2 className="w-3 h-3 animate-spin" />
                        ) : trader.is_running ? (
                          <Square className="w-3 h-3" />
                        ) : (
                          <Play className="w-3 h-3" />
                        )}
                        <span>{trader.is_running ? t('stop', language) : t('start', language)}</span>
                      </button>

                      <button
                        type="button"
                        onClick={() => void handleEditTrader(trader.trader_id)}
                        disabled={trader.is_running}
                        title={
                          trader.is_running
                            ? pickLang(language, {
                                zh: '运行中不可编辑，请先停止',
                                en: 'Stop trader to edit',
                                ja: '稼働中は編集できません。先に停止してください',
                                ko: '실행 중에는 편집할 수 없습니다. 먼저 중지하세요',
                              })
                            : t('edit', language)
                        }
                        className="px-3 py-1.5 rounded-md text-[13px] font-medium inline-flex items-center gap-1.5 border border-[#E5E9EC] bg-white text-[#6B7280] hover:text-[#111827] hover:bg-[#FAFBFB] disabled:opacity-40 disabled:cursor-not-allowed transition-colors"
                      >
                        <Pencil className="w-3.5 h-3.5" />
                        <span>{t('edit', language)}</span>
                      </button>

                      {!trader.is_advisory ? (
                        <button
                          type="button"
                          onClick={() =>
                            void handleToggleCompetition(
                              trader.trader_id,
                              trader.show_in_competition ?? true
                            )
                          }
                          className={`p-1.5 rounded-md border transition-colors ${
                            trader.show_in_competition !== false
                              ? 'bg-[#F0FDF4] text-[#15803D] border-[#BBF7D0] hover:bg-[#DCFCE7]'
                              : 'bg-white text-[#6B7280] border-[#E5E9EC] hover:text-[#111827] hover:bg-[#FAFBFB]'
                          }`}
                          title={
                            trader.show_in_competition !== false
                              ? pickLang(language, {
                                  zh: '已在竞技场展示（点击隐藏）',
                                  en: 'Visible in competition (click to hide)',
                                  ja: 'アリーナに表示中（クリックで非表示）',
                                  ko: '컴페티션에 표시됨 (클릭하여 숨기기)',
                                })
                              : pickLang(language, {
                                  zh: '已在竞技场隐藏（点击显示）',
                                  en: 'Hidden from competition (click to show)',
                                  ja: 'アリーナで非表示（クリックで表示）',
                                  ko: '컴페티션에서 숨김 (클릭하여 표시)',
                                })
                          }
                        >
                          {trader.show_in_competition !== false ? (
                            <Eye className="w-3.5 h-3.5" />
                          ) : (
                            <EyeOff className="w-3.5 h-3.5" />
                          )}
                        </button>
                      ) : (
                        <button
                          type="button"
                          disabled
                          className="p-1.5 rounded-md border bg-white text-[#6B7280] border-[#E5E9EC] opacity-35 cursor-not-allowed"
                          title={pickLang(language, {
                            zh: '盯盘 AI 默认不参与排行榜',
                            en: 'Watch AI is excluded from leaderboards',
                            ja: '監視AIはランキング対象外です',
                            ko: '관망 AI는 리더보드에서 제외됩니다',
                          })}
                        >
                          <EyeOff className="w-3.5 h-3.5" />
                        </button>
                      )}

                      <span className="w-px h-4 bg-[#E5E9EC] mx-0.5" aria-hidden="true" />

                      <button
                        type="button"
                        onClick={() => void handleDeleteTrader(trader)}
                        disabled={trader.is_running || isDeleting}
                        title={
                          trader.is_running
                            ? pickLang(language, {
                                zh: '请先停止交易员再删除',
                                en: 'Stop trader before deleting',
                                ja: '削除する前にトレーダーを停止してください',
                                ko: '삭제하기 전에 트레이더를 중지해 주세요',
                              })
                            : pickLang(language, { zh: '删除', en: 'Delete', ja: '削除', ko: '삭제' })
                        }
                        className="p-1.5 rounded-md border border-[#E5E9EC] bg-white text-[#6B7280] hover:border-[#B91C1C] hover:text-[#B91C1C] hover:bg-[#FEF2F2] disabled:opacity-35 disabled:cursor-not-allowed transition-colors"
                      >
                        {isDeleting ? (
                          <Loader2 className="w-3.5 h-3.5 animate-spin" />
                        ) : (
                          <Trash2 className="w-3.5 h-3.5" />
                        )}
                      </button>
                    </div>
                  </div>
                )
              })}
            </div>
          ) : (
            <div className="text-center py-14 px-6">
              <Bot className="w-8 h-8 mx-auto mb-3 text-[#9CA3AF]" />
              <div className="text-sm font-medium text-[#111827] mb-1">
                {t('noTraders', language)}
              </div>
              <div className="text-xs text-[#6B7280] mb-3">
                {t('createFirstTrader', language)}
              </div>
              {(configuredModels.length === 0 || configuredExchanges.length === 0) && (
                <div className="text-xs text-[#A16207]">
                  {configuredModels.length === 0 && configuredExchanges.length === 0
                    ? t('configureModelsAndExchangesFirst', language)
                    : configuredModels.length === 0
                      ? t('configureModelsFirst', language)
                      : t('configureExchangesFirst', language)}
                </div>
              )}
            </div>
          )}
        </section>

        {/* Modals */}
        {showCreateModal && (
          <TraderConfigModal
            isOpen={showCreateModal}
            isEditMode={false}
            defaultAdvisory={createModalAdvisory}
            telegramConfigured={Boolean(
              telegramConfig?.enabled && telegramConfig?.has_bot_token && telegramConfig?.chat_id
            )}
            availableModels={enabledModels}
            availableExchanges={enabledExchanges}
            onSave={handleCreateTrader}
            onClose={() => setShowCreateModal(false)}
          />
        )}

        {showEditModal && editingTrader && (
          <TraderConfigModal
            isOpen={showEditModal}
            isEditMode={true}
            traderData={editingTrader}
            telegramConfigured={Boolean(
              telegramConfig?.enabled && telegramConfig?.has_bot_token && telegramConfig?.chat_id
            )}
            availableModels={enabledModels}
            availableExchanges={enabledExchanges}
            onSave={handleSaveEditTrader}
            onClose={() => {
              setShowEditModal(false)
              setEditingTrader(null)
            }}
          />
        )}

        {showTelegramModal && (
          <TelegramConfigModal
            initialConfig={telegramConfig}
            onSave={(cfg) => setTelegramConfig(cfg)}
            onClose={() => setShowTelegramModal(false)}
            language={language}
          />
        )}

        {showModelModal && (
          <ModelConfigModal
            allModels={supportedModels}
            configuredModels={allModels}
            editingModelId={editingModel}
            onSave={handleSaveModelConfig}
            onDelete={handleDeleteModelConfig}
            onClose={() => {
              setShowModelModal(false)
              setEditingModel(null)
            }}
            language={language}
          />
        )}

        {showExchangeModal && (
          <ExchangeConfigModal
            allExchanges={allExchanges}
            editingExchangeId={editingExchange}
            onSave={handleSaveExchangeConfig}
            onDelete={handleDeleteExchangeConfig}
            onClose={() => {
              setShowExchangeModal(false)
              setEditingExchange(null)
            }}
            language={language}
          />
        )}
      </div>
    </div>
  )
}

const SLOTS_PRESETS = [
  { provider: 'deepseek', defaultName: 'DeepSeek', defaultModel: 'deepseek-chat', defaultBaseUrl: 'https://api.deepseek.com/v1', defaultProtocol: 'openai' as const, apiUrl: 'https://platform.deepseek.com/api_keys' },
  { provider: 'openai', defaultName: 'OpenAI', defaultModel: 'gpt-5.4', defaultBaseUrl: 'https://api.openai.com/v1', defaultProtocol: 'openai' as const, apiUrl: 'https://platform.openai.com/api-keys' },
  { provider: 'qwen', defaultName: 'Qwen', defaultModel: 'qwen3-max', defaultBaseUrl: 'https://dashscope.aliyuncs.com/compatible-mode/v1', defaultProtocol: 'openai' as const, apiUrl: 'https://dashscope.console.aliyun.com/apiKey' },
  { provider: 'claude', defaultName: 'Claude', defaultModel: 'claude-opus-4-6', defaultBaseUrl: 'https://api.anthropic.com/v1', defaultProtocol: 'anthropic' as const, apiUrl: 'https://console.anthropic.com/settings/keys' },
  { provider: 'gemini', defaultName: 'Google Gemini', defaultModel: 'gemini-3-pro-preview', defaultBaseUrl: 'https://generativelanguage.googleapis.com/v1beta/openai', defaultProtocol: 'openai' as const, apiUrl: 'https://aistudio.google.com/app/apikey' },
  { provider: 'grok', defaultName: 'Grok', defaultModel: 'grok-3-latest', defaultBaseUrl: 'https://api.x.ai/v1', defaultProtocol: 'openai' as const, apiUrl: 'https://console.x.ai' },
  { provider: 'kimi', defaultName: 'Kimi', defaultModel: 'moonshot-v1-auto', defaultBaseUrl: 'https://api.moonshot.ai/v1', defaultProtocol: 'openai' as const, apiUrl: 'https://platform.moonshot.ai/console/api-keys' },
  { provider: 'minimax', defaultName: 'MiniMax', defaultModel: 'MiniMax-M2.5', defaultBaseUrl: 'https://api.minimax.io/v1', defaultProtocol: 'openai' as const, apiUrl: 'https://platform.minimaxi.com/user-center/basic-information/interface-key' },
]

function ModelConfigModal({
  configuredModels,
  editingModelId,
  onSave,
  onDelete,
  onClose,
  language,
}: {
  allModels?: AIModel[]
  configuredModels: AIModel[]
  editingModelId: string | null
  onSave: (
    modelId: string,
    displayName: string,
    protocol: 'openai' | 'anthropic',
    apiKey: string,
    baseUrl?: string,
    modelName?: string
  ) => void
  onDelete: (modelId: string) => void
  onClose: () => void
  language: Language
}) {
  const findSlotIndexForId = (id: string | null): number => {
    if (!id) return 0
    const conf = configuredModels?.find((m) => m.id === id || m.provider === id)
    const prov = conf?.provider || id
    const idx = SLOTS_PRESETS.findIndex(
      (s) => s.provider === prov || prov.endsWith(`_${s.provider}`) || prov.includes(s.provider)
    )
    return idx >= 0 ? idx : 0
  }

  const [selectedSlotIndex, setSelectedSlotIndex] = useState(() => findSlotIndexForId(editingModelId))
  const [displayName, setDisplayName] = useState('')
  const [protocol, setProtocol] = useState<'openai' | 'anthropic'>('openai')
  const [apiKey, setApiKey] = useState('')
  const [showApiKey, setShowApiKey] = useState(false)
  const [baseUrl, setBaseUrl] = useState('')
  const [modelName, setModelName] = useState('')

  const currentPreset = SLOTS_PRESETS[selectedSlotIndex] || SLOTS_PRESETS[0]
  const currentConfigured = configuredModels?.find(
    (m) =>
      m.provider === currentPreset.provider ||
      m.id === currentPreset.provider ||
      m.id.endsWith(`_${currentPreset.provider}`)
  )
  const hasExistingKey = Boolean(currentConfigured?.enabled)

  useEffect(() => {
    setShowApiKey(false)
    if (currentConfigured) {
      setDisplayName(currentConfigured.name || currentPreset.defaultName)
      setProtocol(currentConfigured.protocol || currentPreset.defaultProtocol)
      setApiKey(currentConfigured.apiKey || '')
      setBaseUrl(currentConfigured.customApiUrl || currentPreset.defaultBaseUrl)
      setModelName(currentConfigured.customModelName || currentPreset.defaultModel)
    } else {
      setDisplayName(currentPreset.defaultName)
      setProtocol(currentPreset.defaultProtocol)
      setApiKey('')
      setBaseUrl(currentPreset.defaultBaseUrl)
      setModelName(currentPreset.defaultModel)
    }
  }, [selectedSlotIndex, currentConfigured?.id])

  const handleResetDefaults = () => {
    setDisplayName(currentPreset.defaultName)
    setProtocol(currentPreset.defaultProtocol)
    setBaseUrl(currentPreset.defaultBaseUrl)
    setModelName(currentPreset.defaultModel)
  }

  const handleSubmit = (e: React.FormEvent) => {
    e.preventDefault()
    if (!hasExistingKey && !apiKey.trim()) {
      toast.error(
        pickLang(language, {
          zh: '请输入 API Key',
          en: 'Please enter API Key',
          ja: 'API Key を入力してください',
          ko: 'API Key를 입력해 주세요',
        })
      )
      return
    }
    const saveId = currentConfigured?.id || currentPreset.provider
    onSave(
      saveId,
      displayName.trim() || currentPreset.defaultName,
      protocol,
      apiKey.trim(),
      baseUrl.trim() || undefined,
      modelName.trim() || undefined
    )
  }

  const handleDeleteCurrent = () => {
    if (currentConfigured) {
      onDelete(currentConfigured.id)
    }
  }

  return (
    <div className="fixed inset-0 bg-black/40 backdrop-blur-[2px] flex items-center justify-center z-50 p-4 overflow-y-auto">
      <div
        className="rounded-lg w-full max-w-2xl relative my-8 shadow-xl bg-white border border-[#E5E9EC] overflow-hidden"
        style={{ maxHeight: 'calc(100vh - 4rem)' }}
      >
        {/* Header */}
        <div className="flex items-center justify-between px-6 py-4 border-b border-[#E5E9EC] bg-[#FAFBFB]">
          <div>
            <h3 className="text-base font-semibold text-[#111827]">
              {pickLang(language, {
                zh: 'AI 模型配置',
                en: 'AI Model Configuration',
                ja: 'AI モデル設定',
                ko: 'AI 모델 설정',
              })}
            </h3>
            <p className="text-xs text-[#6B7280] mt-0.5">
              {pickLang(language, {
                zh: '支持 8 个独立插槽，可接入官方或任意第三方 OpenAI 兼容 API（硅基流动 / OneAPI / 本地 Ollama 等）',
                en: '8 independent slots supporting official or third-party OpenAI-compatible APIs',
                ja: '8つの独立スロットで公式またはサードパーティの OpenAI 互換 API（OneAPI / Ollama 等）に接続可能',
                ko: '8개의 독립 슬롯으로 공식 또는 서드파티 OpenAI 호환 API(OneAPI / Ollama 등) 연결 지원',
              })}
            </p>
          </div>
          <div className="flex items-center gap-1.5">
            {currentConfigured && (
              <button
                type="button"
                onClick={handleDeleteCurrent}
                title={pickLang(language, {
                  zh: '清空/删除当前插槽',
                  en: 'Delete/Clear current slot',
                  ja: '現在のスロットをクリア/削除',
                  ko: '현재 슬롯 비우기/삭제',
                })}
                className="p-1.5 rounded-md text-[#6B7280] hover:text-[#B91C1C] hover:bg-[#FEF2F2] transition-colors"
              >
                <Trash2 className="w-4 h-4" />
              </button>
            )}
            <button
              type="button"
              onClick={onClose}
              className="p-1.5 rounded-md text-[#6B7280] hover:text-[#111827] hover:bg-[#EEF2F5] transition-colors"
            >
              <X className="w-4 h-4" />
            </button>
          </div>
        </div>

        {/* Scrollable Content */}
        <div className="p-6 overflow-y-auto space-y-5" style={{ maxHeight: 'calc(100vh - 11rem)' }}>
          {/* 8 Slots Selector */}
          <div>
            <div className="text-xs font-mono font-medium text-[#6B7280] uppercase tracking-wider mb-2.5">
              {pickLang(language, {
                zh: '选择插槽进行配置 (点击切换)',
                en: 'Select Slot to Configure (Click to switch)',
                ja: '設定するスロットを選択（クリックで切替）',
                ko: '설정할 슬롯 선택 (클릭하여 전환)',
              })}
            </div>
            <div className="grid grid-cols-2 sm:grid-cols-4 gap-2">
              {SLOTS_PRESETS.map((slot, idx) => {
                const conf = configuredModels?.find(
                  (m) => m.provider === slot.provider || m.id.endsWith(`_${slot.provider}`) || m.id === slot.provider
                )
                const isSelected = selectedSlotIndex === idx
                const isConfigured = Boolean(conf && conf.enabled)
                const name =
                  conf?.name ||
                  pickLang(language, {
                    zh: `插槽 ${idx + 1}`,
                    en: `Slot ${idx + 1}`,
                    ja: `スロット ${idx + 1}`,
                    ko: `슬롯 ${idx + 1}`,
                  })

                return (
                  <button
                    key={slot.provider}
                    type="button"
                    onClick={() => setSelectedSlotIndex(idx)}
                    className={`flex items-center gap-2.5 p-2.5 rounded-md border text-left transition-colors ${
                      isSelected
                        ? 'border-[#111827] bg-[#F0F3F6] ring-1 ring-[#111827]'
                        : isConfigured
                          ? 'border-[#D1D9DF] bg-white hover:border-[#111827]'
                          : 'border-[#E5E9EC] bg-[#FAFBFB] hover:border-[#D1D9DF]'
                    }`}
                  >
                    <div
                      className={`w-7 h-7 rounded flex items-center justify-center shrink-0 ${
                        isSelected
                          ? 'bg-[#111827] text-white'
                          : isConfigured
                            ? 'bg-[#F0FDF4] text-[#15803D] border border-[#BBF7D0]'
                            : 'bg-[#E9EDF1] text-[#6B7280]'
                      }`}
                    >
                      <Bot className="w-3.5 h-3.5" />
                    </div>
                    <div className="min-w-0 flex-1">
                      <div className="text-[13px] font-medium text-[#111827] truncate" title={name}>
                        {name}
                      </div>
                      <div className="text-xs text-[#6B7280] font-mono flex items-center gap-1">
                        <span>
                          {pickLang(language, {
                            zh: `插槽 ${idx + 1}`,
                            en: `Slot ${idx + 1}`,
                            ja: `スロット ${idx + 1}`,
                            ko: `슬롯 ${idx + 1}`,
                          })}
                        </span>
                        {isConfigured && <Check className="w-3 h-3 text-[#15803D]" />}
                      </div>
                    </div>
                  </button>
                )
              })}
            </div>
          </div>

          <form onSubmit={handleSubmit} className="space-y-4 pt-4 border-t border-[#E9EDF1]">
            {/* Slot Banner */}
            <div className="p-3 rounded-md flex items-center justify-between bg-[#FAFBFB] border border-[#E5E9EC]">
              <div className="flex items-center gap-3">
                <div className="w-8 h-8 rounded flex items-center justify-center bg-[#111827] text-white">
                  <Bot className="w-4 h-4" />
                </div>
                <div className="text-[13px] font-semibold text-[#111827] flex items-center gap-2">
                  <span>
                    {pickLang(language, {
                      zh: `插槽 ${selectedSlotIndex + 1}`,
                      en: `Slot ${selectedSlotIndex + 1}`,
                      ja: `スロット ${selectedSlotIndex + 1}`,
                      ko: `슬롯 ${selectedSlotIndex + 1}`,
                    })}
                  </span>
                  <span className="text-xs font-mono px-2 py-0.5 rounded bg-white text-[#6B7280] border border-[#E5E9EC] font-normal">
                    {protocol === 'anthropic'
                      ? pickLang(language, { zh: 'Anthropic 协议', en: 'Anthropic Protocol', ja: 'Anthropic プロトコル', ko: 'Anthropic 프로토콜' })
                      : pickLang(language, { zh: 'OpenAI 兼容', en: 'OpenAI Compatible', ja: 'OpenAI 互換', ko: 'OpenAI 호환' })}
                  </span>
                </div>
              </div>
              <button
                type="button"
                onClick={handleResetDefaults}
                className="px-2.5 py-1 rounded text-xs font-medium text-[#6B7280] bg-white border border-[#E5E9EC] hover:border-[#111827] hover:text-[#111827] transition-colors"
              >
                {pickLang(language, { zh: '恢复默认', en: 'Reset Defaults', ja: 'デフォルトに戻す', ko: '기본값 복원' })}
              </button>
            </div>

            {/* Protocol */}
            <div className="space-y-1.5">
              <label className="flex items-center gap-1.5 text-[13px] font-medium text-[#111827]">
                <Network className="w-3.5 h-3.5 text-[#6B7280]" />
                {pickLang(language, { zh: '通信协议格式', en: 'API Protocol', ja: 'API プロトコル', ko: 'API 프로토콜' })}
              </label>
              <div className="grid grid-cols-2 gap-2">
                <button
                  type="button"
                  onClick={() => setProtocol('openai')}
                  className={`px-3 py-2 rounded-md text-[13px] font-medium border flex items-center justify-center gap-1.5 transition-colors ${
                    protocol === 'openai'
                      ? 'border-[#111827] bg-[#111827] text-white'
                      : 'border-[#E5E9EC] bg-white text-[#6B7280] hover:border-[#D1D9DF]'
                  }`}
                >
                  <span>
                    {pickLang(language, {
                      zh: 'OpenAI 兼容 (默认)',
                      en: 'OpenAI Compatible (Default)',
                      ja: 'OpenAI 互換 (デフォルト)',
                      ko: 'OpenAI 호환 (기본값)',
                    })}
                  </span>
                </button>
                <button
                  type="button"
                  onClick={() => setProtocol('anthropic')}
                  className={`px-3 py-2 rounded-md text-[13px] font-medium border flex items-center justify-center gap-1.5 transition-colors ${
                    protocol === 'anthropic'
                      ? 'border-[#111827] bg-[#111827] text-white'
                      : 'border-[#E5E9EC] bg-white text-[#6B7280] hover:border-[#D1D9DF]'
                  }`}
                >
                  <span>
                    {pickLang(language, {
                      zh: 'Anthropic (Claude 原生)',
                      en: 'Anthropic (Claude Native)',
                      ja: 'Anthropic (Claude ネイティブ)',
                      ko: 'Anthropic (Claude 네이티브)',
                    })}
                  </span>
                </button>
              </div>
              <div className="text-xs text-[#6B7280]">
                {protocol === 'anthropic'
                  ? pickLang(language, {
                      zh: '使用 Claude 原生 /messages 端点与 x-api-key 鉴权。支持 Anthropic 官方及各类 Claude 协议中转（如 Xiaomi MIMO token-plan /anthropic 等）。',
                      en: 'Uses Claude native /messages endpoint with x-api-key. Compatible with Anthropic official & Xiaomi MIMO /anthropic.',
                      ja: 'Claude ネイティブの /messages エンドポイントと x-api-key 認証を使用します。Anthropic 公式および Claude プロトコル中継に対応しています。',
                      ko: 'Claude 네이티브 /messages 엔드포인트와 x-api-key 인증을 사용합니다. Anthropic 공식 및 Claude 프로토콜 중계 서버를 지원합니다.',
                    })
                  : pickLang(language, {
                      zh: '使用标准 /chat/completions 端点与 Bearer 鉴权。适用于 OpenAI、DeepSeek、Qwen、MiniMax、OneAPI 及各大中转服务商。',
                      en: 'Uses standard /chat/completions endpoint. Compatible with OpenAI, DeepSeek, Qwen, OneAPI, etc.',
                      ja: '標準の /chat/completions エンドポイントと Bearer 認証を使用します。OpenAI・DeepSeek・Qwen・MiniMax・OneAPI などに対応しています。',
                      ko: '표준 /chat/completions 엔드포인트와 Bearer 인증을 사용합니다. OpenAI, DeepSeek, Qwen, MiniMax, OneAPI 등에 적합합니다.',
                    })}
              </div>
            </div>

            {/* Display Name */}
            <div className="space-y-1">
              <label className="flex items-center gap-1.5 text-[13px] font-medium text-[#111827]">
                <Tag className="w-3.5 h-3.5 text-[#6B7280]" />
                {t('modelDisplayName', language)}
              </label>
              <input
                type="text"
                value={displayName}
                onChange={(e) => setDisplayName(e.target.value)}
                placeholder={t('modelDisplayNamePlaceholder', language)}
                className="w-full px-3 py-2 rounded-md bg-white border border-[#E5E9EC] text-[#111827] text-sm focus:border-[#111827] focus:outline-none"
              />
              <div className="text-xs text-[#6B7280]">{t('modelDisplayNameDesc', language)}</div>
            </div>

            {/* API Key */}
            <div className="space-y-1">
              <div className="flex items-center justify-between">
                <label className="flex items-center gap-1.5 text-[13px] font-medium text-[#111827]">
                  <KeyRound className="w-3.5 h-3.5 text-[#6B7280]" />
                  API Key {hasExistingKey ? '' : '*'}
                </label>
                {hasExistingKey && (
                  <span className="text-xs text-[#15803D]">
                    {pickLang(language, {
                      zh: '已配置（留空则保持不变）',
                      en: 'Configured (leave blank to keep)',
                      ja: '設定済み（空欄で維持）',
                      ko: '설정됨 (비워두면 유지)',
                    })}
                  </span>
                )}
              </div>
              <div className="relative flex items-center">
                <input
                  type={showApiKey ? 'text' : 'password'}
                  value={apiKey}
                  onChange={(e) => setApiKey(e.target.value)}
                  placeholder={
                    hasExistingKey
                      ? pickLang(language, {
                          zh: '留空则保持原 API Key 不变，输入新 Key 可覆盖',
                          en: 'Leave blank to keep existing API Key, or enter a new one',
                          ja: '空欄で既存の API Key を維持、入力すると上書き',
                          ko: '비워두면 기존 API Key 유지, 새 키 입력 시 덮어쓰기',
                        })
                      : t('enterAPIKey', language)
                  }
                  className="w-full pl-3 pr-9 py-2 rounded-md bg-white border border-[#E5E9EC] text-[#111827] text-sm font-mono focus:border-[#111827] focus:outline-none"
                />
                <button
                  type="button"
                  onClick={() => setShowApiKey((prev) => !prev)}
                  className="absolute right-2.5 text-[#6B7280] hover:text-[#111827] transition-colors focus:outline-none"
                  title={
                    showApiKey
                      ? pickLang(language, { zh: '隐藏 API Key', en: 'Hide API Key', ja: 'API Key を隠す', ko: 'API Key 숨기기' })
                      : pickLang(language, { zh: '显示 API Key', en: 'Show API Key', ja: 'API Key を表示', ko: 'API Key 보기' })
                  }
                >
                  {showApiKey ? <EyeOff className="w-4 h-4" /> : <Eye className="w-4 h-4" />}
                </button>
              </div>
            </div>

            {/* Custom Base URL */}
            <div className="space-y-1">
              <label className="flex items-center gap-1.5 text-[13px] font-medium text-[#111827]">
                <Link2 className="w-3.5 h-3.5 text-[#6B7280]" />
                {t('customBaseURL', language)}
              </label>
              <input
                type="url"
                value={baseUrl}
                onChange={(e) => setBaseUrl(e.target.value)}
                placeholder={currentPreset.defaultBaseUrl}
                className="w-full px-3 py-2 rounded-md bg-white border border-[#E5E9EC] text-[#111827] text-sm font-mono focus:border-[#111827] focus:outline-none"
              />
              <div className="text-xs text-[#6B7280]">{t('leaveBlankForDefault', language)}</div>
            </div>

            {/* Custom Model Name */}
            <div className="space-y-1">
              <label className="flex items-center gap-1.5 text-[13px] font-medium text-[#111827]">
                <Bot className="w-3.5 h-3.5 text-[#6B7280]" />
                {t('customModelName', language)}
              </label>
              <input
                type="text"
                value={modelName}
                onChange={(e) => setModelName(e.target.value)}
                placeholder={currentPreset.defaultModel}
                className="w-full px-3 py-2 rounded-md bg-white border border-[#E5E9EC] text-[#111827] text-sm font-mono focus:border-[#111827] focus:outline-none"
              />
              <div className="text-xs text-[#6B7280]">{t('leaveBlankForDefaultModel', language)}</div>
            </div>

            {/* Info Box */}
            <div className="p-3.5 rounded-md bg-[#FAFBFB] border border-[#E5E9EC]">
              <div className="text-[13px] font-semibold mb-1 flex items-center gap-1.5 text-[#111827]">
                <Brain className="w-3.5 h-3.5 text-[#6B7280]" />
                {t('information', language)}
              </div>
              <div className="text-xs space-y-1 text-[#6B7280] leading-relaxed">
                <div>• {t('modelConfigInfo1', language)}</div>
                <div>• {t('modelConfigInfo2', language)}</div>
                <div>• {t('modelConfigInfo3', language)}</div>
              </div>
            </div>

            {/* Submit */}
            <div className="pt-2 flex justify-end gap-2.5">
              <button
                type="button"
                onClick={onClose}
                className="px-4 py-2 rounded-md border border-[#E5E9EC] bg-white text-[#6B7280] text-[13px] font-medium hover:text-[#111827] hover:bg-[#FAFBFB] transition-colors"
              >
                {pickLang(language, { zh: '取消', en: 'Cancel', ja: 'キャンセル', ko: '취소' })}
              </button>
              <button
                type="submit"
                className="px-4 py-2 rounded-md bg-[#111827] hover:bg-[#111827] text-white text-[13px] font-medium transition-colors"
              >
                {pickLang(language, { zh: '保存此插槽配置', en: 'Save Slot Config', ja: 'このスロット設定を保存', ko: '이 슬롯 설정 저장' })}
              </button>
            </div>
          </form>
        </div>
      </div>
    </div>
  )
}
