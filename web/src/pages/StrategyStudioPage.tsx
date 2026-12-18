import { useState, useEffect, useCallback } from 'react'
import { useAuth } from '../contexts/AuthContext'
import { useLanguage } from '../contexts/LanguageContext'
import { pickLang } from '../i18n/translations'
import {
  Plus,
  Copy,
  Trash2,
  Check,
  ChevronDown,
  ChevronRight,
  BarChart3,
  Target,
  Shield,
  Zap,
  Activity,
  Save,
  Sparkles,
  Play,
  FileText,
  Loader2,
  Clock,
  Bot,
  Terminal,
  Send,
  Download,
  Upload,
  Globe,
  X,
  CheckCircle2,
  AlertTriangle,
} from 'lucide-react'
import type { Strategy, StrategyConfig, AIModel } from '../types'
import { confirmToast, notify } from '../lib/notify'
import { CoinSourceEditor } from '../components/strategy/CoinSourceEditor'
import { IndicatorEditor } from '../components/strategy/IndicatorEditor'
import { RiskControlEditor } from '../components/strategy/RiskControlEditor'
import { SystemPromptEditor, defaultSystemPromptJa, defaultSystemPromptKo } from '../components/strategy/SystemPromptEditor'
import { DeepVoidBackground } from '../components/DeepVoidBackground'

const API_BASE = import.meta.env.VITE_API_BASE || ''

interface DryRunDecision {
  symbol: string
  action: string
  leverage?: number
  position_size_usd?: number
  close_pct?: number
  stop_loss?: number
  take_profit?: number
  confidence?: number
  reasoning?: string
}

interface DryRunResult {
  system_prompt?: string
  user_prompt?: string
  ai_response?: string
  cot_trace?: string
  decisions?: DryRunDecision[]
  candidate_count?: number
  safe_fallback?: boolean
  validation_passed?: boolean
  ai_error?: string
  error?: string
  duration_ms?: number
  note?: string
}

export function StrategyStudioPage() {
  const { token } = useAuth()
  const { language } = useLanguage()

  const [strategies, setStrategies] = useState<Strategy[]>([])
  const [selectedStrategy, setSelectedStrategy] = useState<Strategy | null>(null)
  const [editingConfig, setEditingConfig] = useState<StrategyConfig | null>(null)
  const [isLoading, setIsLoading] = useState(true)
  const [isSaving, setIsSaving] = useState(false)
  const [error, setError] = useState<string | null>(null)
  const [hasChanges, setHasChanges] = useState(false)

  // AI Models for test run
  const [aiModels, setAiModels] = useState<AIModel[]>([])
  const [selectedModelId, setSelectedModelId] = useState<string>('')

  // Accordion states for left panel
  const [expandedSections, setExpandedSections] = useState({
    coinSource: true,
    indicators: false,
    riskControl: false,
    systemPrompt: false,
    publishSettings: false,
  })

  // White-box Strategy Dry-Run Modal states
  const [isDryRunOpen, setIsDryRunOpen] = useState(false)
  const [aiTestResult, setAiTestResult] = useState<DryRunResult | null>(null)
  const [isRunningAiTest, setIsRunningAiTest] = useState(false)
  const [showRawSystemPrompt, setShowRawSystemPrompt] = useState(false)
  const [showRawUserPrompt, setShowRawUserPrompt] = useState(false)
  const [showRawOutput, setShowRawOutput] = useState(false)

  const toggleSection = (section: keyof typeof expandedSections) => {
    setExpandedSections((prev) => ({
      ...prev,
      [section]: !prev[section],
    }))
  }

  // Fetch AI Models
  const fetchAiModels = useCallback(async () => {
    if (!token) return
    try {
      const response = await fetch(`${API_BASE}/api/models`, {
        headers: { Authorization: `Bearer ${token}` },
      })
      if (response.ok) {
        const data = await response.json()
        // 后端返回的是数组，不是 { models: [] }
        const allModels = Array.isArray(data) ? data : (data.models || [])
        const enabledModels = allModels.filter((m: AIModel) => m.enabled)
        setAiModels(enabledModels)
        if (enabledModels.length > 0 && !selectedModelId) {
          setSelectedModelId(enabledModels[0].id)
        }
      }
    } catch (err) {
      console.error('Failed to fetch AI models:', err)
    }
  }, [token, selectedModelId])

  // Fetch strategies
  const fetchStrategies = useCallback(async () => {
    if (!token) return
    try {
      const response = await fetch(`${API_BASE}/api/strategies`, {
        headers: { Authorization: `Bearer ${token}` },
      })
      if (!response.ok) throw new Error('Failed to fetch strategies')
      const data = await response.json()
      setStrategies(data.strategies || [])

      // Select active or first strategy
      const active = data.strategies?.find((s: Strategy) => s.is_active)
      if (active) {
        setSelectedStrategy(active)
        setEditingConfig(active.config)
      } else if (data.strategies?.length > 0) {
        setSelectedStrategy(data.strategies[0])
        setEditingConfig(data.strategies[0].config)
      }
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Unknown error')
    } finally {
      setIsLoading(false)
    }
  }, [token])

  useEffect(() => {
    fetchStrategies()
    fetchAiModels()
  }, [fetchStrategies, fetchAiModels])

  // Create new strategy
  const handleCreateStrategy = async () => {
    if (!token) return
    try {
      const configResponse = await fetch(
        `${API_BASE}/api/strategies/default-config?lang=${language === 'zh' ? 'zh' : 'en'}`,
        { headers: { Authorization: `Bearer ${token}` } }
      )
      const fetchedDefaultConfig = await configResponse.json()
      const defaultConfig =
        language === 'ja'
          ? {
              ...fetchedDefaultConfig,
              language: 'ja' as const,
              system_prompt: defaultSystemPromptJa,
            }
          : language === 'ko'
            ? {
                ...fetchedDefaultConfig,
                language: 'ko' as const,
                system_prompt: defaultSystemPromptKo,
              }
            : fetchedDefaultConfig

      const newStrategyName = pickLang(language, {
        zh: '新策略',
        en: 'New Strategy',
        ja: '新規戦略',
        ko: '새 전략',
      })

      const response = await fetch(`${API_BASE}/api/strategies`, {
        method: 'POST',
        headers: {
          'Content-Type': 'application/json',
          Authorization: `Bearer ${token}`,
        },
        body: JSON.stringify({
          name: newStrategyName,
          description: '',
          config: defaultConfig,
        }),
      })
      if (!response.ok) throw new Error('Failed to create strategy')
      const result = await response.json()
      await fetchStrategies()
      // Auto-select the newly created strategy
      if (result.id) {
        const now = new Date().toISOString()
        const newStrategy = {
          id: result.id,
          name: newStrategyName,
          description: '',
          is_active: false,
          is_default: false,
          is_public: false,
          config_visible: true,
          config: defaultConfig,
          created_at: now,
          updated_at: now,
        }
        setSelectedStrategy(newStrategy)
        setEditingConfig(defaultConfig)
        setHasChanges(false)
      }
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Unknown error')
    }
  }

  // Delete strategy
  const handleDeleteStrategy = async (id: string) => {
    if (!token) return

    const confirmed = await confirmToast(
      pickLang(language, {
        zh: '确定删除此策略？',
        en: 'Delete this strategy?',
        ja: 'この戦略を削除しますか？',
        ko: '이 전략을 삭제하시겠습니까?',
      }),
      {
        title: pickLang(language, { zh: '确认删除', en: 'Confirm Delete', ja: '削除の確認', ko: '삭제 확인' }),
        okText: pickLang(language, { zh: '删除', en: 'Delete', ja: '削除', ko: '삭제' }),
        cancelText: pickLang(language, { zh: '取消', en: 'Cancel', ja: 'キャンセル', ko: '취소' }),
      }
    )
    if (!confirmed) return

    try {
      const response = await fetch(`${API_BASE}/api/strategies/${id}`, {
        method: 'DELETE',
        headers: { Authorization: `Bearer ${token}` },
      })
      if (!response.ok) throw new Error('Failed to delete strategy')
      notify.success(pickLang(language, { zh: '策略已删除', en: 'Strategy deleted', ja: '戦略を削除しました', ko: '전략이 삭제되었습니다' }))
      // Clear selection if deleted strategy was selected
      if (selectedStrategy?.id === id) {
        setSelectedStrategy(null)
        setEditingConfig(null)
        setHasChanges(false)
      }
      await fetchStrategies()
    } catch (err) {
      const errorMsg = err instanceof Error ? err.message : 'Unknown error'
      setError(errorMsg)
      notify.error(errorMsg)
    }
  }

  // Duplicate strategy
  const handleDuplicateStrategy = async (id: string) => {
    if (!token) return
    try {
      const response = await fetch(`${API_BASE}/api/strategies/${id}/duplicate`, {
        method: 'POST',
        headers: {
          'Content-Type': 'application/json',
          Authorization: `Bearer ${token}`,
        },
        body: JSON.stringify({
          name: pickLang(language, { zh: '策略副本', en: 'Strategy Copy', ja: '戦略のコピー', ko: '전략 사본' }),
        }),
      })
      if (!response.ok) throw new Error('Failed to duplicate strategy')
      await fetchStrategies()
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Unknown error')
    }
  }

  // Activate strategy
  const handleActivateStrategy = async (id: string) => {
    if (!token) return
    try {
      const response = await fetch(`${API_BASE}/api/strategies/${id}/activate`, {
        method: 'POST',
        headers: { Authorization: `Bearer ${token}` },
      })
      if (!response.ok) throw new Error('Failed to activate strategy')
      await fetchStrategies()
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Unknown error')
    }
  }

  // Export strategy as JSON file
  const handleExportStrategy = (strategy: Strategy) => {
    const exportData = {
      name: strategy.name,
      description: strategy.description,
      config: strategy.config,
      exported_at: new Date().toISOString(),
      version: '1.0',
    }
    const blob = new Blob([JSON.stringify(exportData, null, 2)], { type: 'application/json' })
    const url = URL.createObjectURL(blob)
    const a = document.createElement('a')
    a.href = url
    a.download = `strategy_${strategy.name.replace(/\s+/g, '_')}_${new Date().toISOString().split('T')[0]}.json`
    document.body.appendChild(a)
    a.click()
    document.body.removeChild(a)
    URL.revokeObjectURL(url)
    notify.success(pickLang(language, { zh: '策略已导出', en: 'Strategy exported', ja: '戦略をエクスポートしました', ko: '전략을 내보냈습니다' }))
  }

  // Import strategy from JSON file
  const handleImportStrategy = async (event: React.ChangeEvent<HTMLInputElement>) => {
    const file = event.target.files?.[0]
    if (!file || !token) return

    try {
      const text = await file.text()
      const importData = JSON.parse(text)

      // Validate imported data
      if (!importData.config || !importData.name) {
        throw new Error(pickLang(language, { zh: '无效的策略文件', en: 'Invalid strategy file', ja: '無効な戦略ファイルです', ko: '올바르지 않은 전략 파일입니다' }))
      }

      // Create new strategy with imported config
      const response = await fetch(`${API_BASE}/api/strategies`, {
        method: 'POST',
        headers: {
          'Content-Type': 'application/json',
          Authorization: `Bearer ${token}`,
        },
        body: JSON.stringify({
          name: `${importData.name} (${pickLang(language, { zh: '导入', en: 'Imported', ja: 'インポート', ko: '가져옴' })})`,
          description: importData.description || '',
          config: importData.config,
        }),
      })
      if (!response.ok) throw new Error('Failed to import strategy')

      notify.success(pickLang(language, { zh: '策略已导入', en: 'Strategy imported', ja: '戦略をインポートしました', ko: '전략을 가져왔습니다' }))
      await fetchStrategies()
    } catch (err) {
      const errorMsg = err instanceof Error ? err.message : 'Unknown error'
      notify.error(errorMsg)
    } finally {
      // Reset file input
      event.target.value = ''
    }
  }

  // Save strategy
  const handleSaveStrategy = async () => {
    if (!token || !selectedStrategy || !editingConfig) return
    setIsSaving(true)
    try {
      // Sync config language with current UI language without overwriting saved prompt content
      const configWithLanguage: StrategyConfig = {
        ...editingConfig,
        language,
      }
      const response = await fetch(
        `${API_BASE}/api/strategies/${selectedStrategy.id}`,
        {
          method: 'PUT',
          headers: {
            'Content-Type': 'application/json',
            Authorization: `Bearer ${token}`,
          },
          body: JSON.stringify({
            name: selectedStrategy.name,
            description: selectedStrategy.description,
            config: configWithLanguage,
            is_public: selectedStrategy.is_public,
            config_visible: selectedStrategy.config_visible,
          }),
        }
      )
      if (!response.ok) throw new Error('Failed to save strategy')
      setHasChanges(false)
      notify.success(pickLang(language, { zh: '策略已保存', en: 'Strategy saved', ja: '戦略を保存しました', ko: '전략이 저장되었습니다' }))
      await fetchStrategies()
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Unknown error')
    } finally {
      setIsSaving(false)
    }
  }

  // Update config section
  const updateConfig = <K extends keyof StrategyConfig>(
    section: K,
    value: StrategyConfig[K]
  ) => {
    setEditingConfig((prev) => {
      if (!prev) return prev
      return {
        ...prev,
        [section]: value,
      }
    })
    setHasChanges(true)
  }

  // Run white-box strategy dry-run (live market data + optional AI call + parsing/risk validation)
  const runDryTest = async (runRealAI: boolean) => {
    if (!token || !editingConfig) return
    if (runRealAI && !selectedModelId) return
    setIsRunningAiTest(true)
    setAiTestResult(null)
    setShowRawSystemPrompt(false)
    setShowRawUserPrompt(!runRealAI)
    setShowRawOutput(false)
    try {
      const response = await fetch(`${API_BASE}/api/strategies/test-run`, {
        method: 'POST',
        headers: {
          'Content-Type': 'application/json',
          Authorization: `Bearer ${token}`,
        },
        body: JSON.stringify({
          config: editingConfig,
          account_equity: 1000,
          ai_model_id: runRealAI ? selectedModelId : '',
          run_real_ai: runRealAI,
        }),
      })
      if (!response.ok) throw new Error('Failed to run strategy dry-run')
      const data: DryRunResult = await response.json()
      setAiTestResult(data)
    } catch (err) {
      setAiTestResult({
        error: err instanceof Error ? err.message : 'Unknown error',
        validation_passed: false,
      })
    } finally {
      setIsRunningAiTest(false)
    }
  }

  const t = (key: string) => {
    const translations: Record<string, { zh: string; en: string; ja: string; ko: string }> = {
      strategyStudio: { zh: '策略工作室', en: 'Strategy Studio', ja: '戦略スタジオ', ko: '전략 스튜디오' },
      subtitle: { zh: '可视化配置和测试交易策略', en: 'Configure and test trading strategies', ja: 'トレード戦略の視覚的設定・テスト', ko: '트레이딩 전략을 시각적으로 구성하고 테스트하세요' },
      strategies: { zh: '策略', en: 'Strategies', ja: '戦略', ko: '전략' },
      newStrategy: { zh: '新建', en: 'New', ja: '新規', ko: '새로 만들기' },
      coinSource: { zh: '币种来源', en: 'Coin Source', ja: '銘柄ソース', ko: '코인 소스' },
      indicators: { zh: '技术指标', en: 'Indicators', ja: 'テクニカル指標', ko: '기술적 지표' },
      riskControl: { zh: '风控参数', en: 'Risk Control', ja: 'リスク管理パラメータ', ko: '리스크 관리 파라미터' },
      promptSections: { zh: 'Prompt 编辑', en: 'Prompt Editor', ja: 'プロンプト編集', ko: '프롬프트 편집' },
      customPrompt: { zh: '附加提示', en: 'Extra Prompt', ja: '追加プロンプト', ko: '추가 프롬프트' },
      save: { zh: '保存', en: 'Save', ja: '保存', ko: '저장' },
      saving: { zh: '保存中...', en: 'Saving...', ja: '保存中...', ko: '저장 중...' },
      activate: { zh: '激活', en: 'Activate', ja: '有効化', ko: '활성화' },
      active: { zh: '激活中', en: 'Active', ja: '有効', ko: '활성' },
      default: { zh: '默认', en: 'Default', ja: 'デフォルト', ko: '기본' },
      dryRunTitle: { zh: '策略试跑（白盒演练）', en: 'Strategy Dry-Run', ja: '戦略ドライラン（ホワイトボックス）', ko: '전략 드라이런 (화이트박스)' },
      dryRunBtn: { zh: '策略试跑', en: 'Dry-Run', ja: 'ドライラン', ko: '드라이런' },
      dryRunInspectPrompt: { zh: '仅拉取实时行情 Prompt', en: 'Inspect Live Prompt', ja: 'ライブ相場Promptのみ取得', ko: '실시간 시세 Prompt만 조회' },
      systemPrompt: { zh: 'System Prompt', en: 'System Prompt', ja: 'System Prompt', ko: 'System Prompt' },
      userPrompt: { zh: 'User Prompt', en: 'User Prompt', ja: 'User Prompt', ko: 'User Prompt' },
      selectModel: { zh: '选择 AI 模型', en: 'Select AI Model', ja: 'AIモデルを選択', ko: 'AI 모델 선택' },
      runTest: { zh: '运行策略试跑', en: 'Run Dry-Run', ja: 'ドライランを実行', ko: '드라이런 실행' },
      running: { zh: '试跑中...', en: 'Running...', ja: '実行中...', ko: '실행 중...' },
      aiOutput: { zh: '原始响应 (Raw)', en: 'Raw AI Response', ja: '生レスポンス (Raw)', ko: '원본 AI 응답 (Raw)' },
      reasoning: { zh: 'AI 思维链', en: 'AI Chain of Thought', ja: 'AI 思考プロセス', ko: 'AI 사고 과정' },
      decisions: { zh: '解析后决策', en: 'Parsed Decisions', ja: '解析済み判断', ko: '파싱된 결정' },
      duration: { zh: '耗时', en: 'Duration', ja: '所要時間', ko: '소요 시간' },
      noModel: { zh: '请先配置 AI 模型', en: 'Please configure AI model first', ja: '先にAIモデルを設定してください', ko: '먼저 AI 모델을 설정해 주세요' },
      testNote: { zh: '使用实盘同款全套行情 + 解析 + 风控校验模拟运行，绝不真实下单', en: 'Uses exact production market pipeline + parser + risk checks; never places orders', ja: '本番同等の相場取得・解析・リスク検証でシミュレーション実行（実注文なし）', ko: '실거래와 동일한 시세·파싱·리스크 검증 파이프라인으로 시뮬레이션 실행 (실제 주문 안 함)' },
      publishSettings: { zh: '发布设置', en: 'Publish', ja: '公開設定', ko: '공개 설정' },
    }
    const entry = translations[key]
    return entry ? pickLang(language, entry) : key
  }

  if (isLoading) {
    return (
      <div className="flex items-center justify-center min-h-[70vh]">
        <div className="text-center">
          <div className="relative">
            <div className="w-16 h-16 rounded-full border-4 border-yellow-500/20 border-t-yellow-500 animate-spin" />
            <Zap className="w-6 h-6 text-yellow-500 absolute top-1/2 left-1/2 -translate-x-1/2 -translate-y-1/2" />
          </div>
        </div>
      </div>
    )
  }

  const configSections = [
    {
      key: 'coinSource' as const,
      icon: Target,
      color: '#2563EB',
      title: t('coinSource'),
      content: editingConfig && (
        <CoinSourceEditor
          config={editingConfig.coin_source}
          onChange={(coinSource) => updateConfig('coin_source', coinSource)}
          disabled={selectedStrategy?.is_default}
          language={language}
        />
      ),
    },
    {
      key: 'indicators' as const,
      icon: BarChart3,
      color: '#0ECB81',
      title: t('indicators'),
      content: editingConfig && (
        <IndicatorEditor
          config={editingConfig.indicators}
          onChange={(indicators) => updateConfig('indicators', indicators)}
          disabled={selectedStrategy?.is_default}
          language={language}
        />
      ),
    },
    {
      key: 'riskControl' as const,
      icon: Shield,
      color: '#F6465D',
      title: t('riskControl'),
      content: editingConfig && (
        <RiskControlEditor
          config={editingConfig.risk_control}
          onChange={(riskControl) => updateConfig('risk_control', riskControl)}
          disabled={selectedStrategy?.is_default}
          language={language}
        />
      ),
    },
    {
      key: 'systemPrompt' as const,
      icon: FileText,
      color: '#a855f7',
      title: pickLang(language, {
        zh: 'System Prompt (系统提示词)',
        en: 'System Prompt',
        ja: 'System Prompt (システムプロンプト)',
        ko: 'System Prompt (시스템 프롬프트)',
      }),
      content: editingConfig && (
        <SystemPromptEditor
          value={editingConfig.system_prompt}
          onChange={(prompt) => updateConfig('system_prompt', prompt)}
          disabled={selectedStrategy?.is_default}
          language={language}
        />
      ),
    },
  ]

  return (
    <DeepVoidBackground className="h-[calc(100vh-64px)] flex flex-col bg-nofx-bg relative overflow-hidden">

      {/* Header */}
      {/* Header */}
      <div className="flex-shrink-0 px-4 py-3 border-b border-nofx-gold/20 bg-nofx-bg/60 backdrop-blur-md z-10">
        <div className="flex items-center justify-between">
          <div>
            <h1 className="text-lg font-bold text-nofx-text">{t('strategyStudio')}</h1>
            <p className="text-xs text-nofx-text-muted">{t('subtitle')}</p>
          </div>
          {error && (
            <div className="flex items-center gap-2 px-3 py-1.5 rounded-lg text-xs bg-nofx-danger/10 text-nofx-danger">
              {error}
              <button onClick={() => setError(null)} className="hover:underline">×</button>
            </div>
          )}
        </div>
      </div>

      {/* Main Content - Three Columns */}
      <div className="flex-1 flex overflow-hidden">
        {/* Left Column - Strategy List */}
        <div className="w-48 flex-shrink-0 border-r border-nofx-gold/20 overflow-y-auto bg-nofx-bg/30 backdrop-blur-sm z-10">
          <div className="p-2">
            <div className="flex items-center justify-between mb-2 px-2">
              <span className="text-xs font-medium text-nofx-text-muted">{t('strategies')}</span>
              <div className="flex items-center gap-1">
                {/* Import button with hidden file input */}
                <label className="p-1 rounded hover:bg-slate-200 transition-colors cursor-pointer text-slate-500 hover:text-slate-900" title={pickLang(language, { zh: '导入策略', en: 'Import Strategy', ja: '戦略をインポート', ko: '전략 가져오기' })}>
                  <Upload className="w-4 h-4" />
                  <input
                    type="file"
                    accept=".json"
                    onChange={handleImportStrategy}
                    className="hidden"
                  />
                </label>
                <button
                  onClick={handleCreateStrategy}
                  className="p-1 rounded hover:bg-blue-50 transition-colors text-blue-600"
                  title={pickLang(language, { zh: '新建策略', en: 'New Strategy', ja: '新規戦略', ko: '새 전략' })}
                >
                  <Plus className="w-4 h-4" />
                </button>
              </div>
            </div>
            <div className="space-y-1">
              {strategies.map((strategy) => (
                <div
                  key={strategy.id}
                  onClick={() => {
                    setSelectedStrategy(strategy)
                    setEditingConfig(strategy.config)
                    setHasChanges(false)
                    setAiTestResult(null)
                  }}
                  className={`group px-2 py-2 rounded-lg cursor-pointer transition-all ${selectedStrategy?.id === strategy.id
                    ? 'ring-1 ring-blue-500/50 bg-blue-50 shadow-sm'
                    : 'hover:bg-slate-100 hover:ring-1 hover:ring-slate-300 bg-transparent'
                    }`}
                >
                  <div className="flex items-center justify-between">
                    <span className="text-sm truncate text-slate-900">{strategy.name}</span>
                    <div className="flex items-center gap-0.5 opacity-0 group-hover:opacity-100 transition-opacity">
                      <button
                        onClick={(e) => { e.stopPropagation(); handleExportStrategy(strategy) }}
                        className="p-1 rounded hover:bg-slate-200 text-slate-500 hover:text-slate-900"
                        title={pickLang(language, { zh: '导出', en: 'Export', ja: 'エクスポート', ko: '내보내기' })}
                      >
                        <Download className="w-3 h-3" />
                      </button>
                      {!strategy.is_default && (
                        <>
                          <button
                            onClick={(e) => { e.stopPropagation(); handleDuplicateStrategy(strategy.id) }}
                            className="p-1 rounded hover:bg-slate-200 text-slate-500 hover:text-slate-900"
                            title={pickLang(language, { zh: '复制', en: 'Duplicate', ja: '複製', ko: '복제' })}
                          >
                            <Copy className="w-3 h-3" />
                          </button>
                          <button
                            onClick={(e) => { e.stopPropagation(); handleDeleteStrategy(strategy.id) }}
                            className="p-1 rounded hover:bg-nofx-danger/20 text-nofx-danger"
                            title={pickLang(language, { zh: '删除', en: 'Delete', ja: '削除', ko: '삭제' })}
                          >
                            <Trash2 className="w-3 h-3" />
                          </button>
                        </>
                      )}
                    </div>
                  </div>
                  <div className="flex items-center gap-1 mt-1 flex-wrap">
                    {strategy.is_active && (
                      <span className="px-1.5 py-0.5 text-[10px] rounded bg-nofx-success/15 text-nofx-success">
                        {t('active')}
                      </span>
                    )}
                    {strategy.is_default && (
                      <span className="px-1.5 py-0.5 text-[10px] rounded bg-nofx-gold/15 text-nofx-gold">
                        {t('default')}
                      </span>
                    )}
                    {strategy.is_public && (
                      <span className="px-1.5 py-0.5 text-[10px] rounded flex items-center gap-0.5 bg-blue-400/15 text-blue-400">
                        <Globe className="w-2.5 h-2.5" />
                        {pickLang(language, { zh: '公开', en: 'Public', ja: '公開', ko: '공개' })}
                      </span>
                    )}
                  </div>
                </div>
              ))}
            </div>
          </div>
        </div>

        {/* Config Editor (Full Width) */}
        <div className="flex-1 min-w-0 overflow-y-auto">
          {selectedStrategy && editingConfig ? (
            <div className="p-5 max-w-5xl mx-auto">
              {/* Strategy Name & Actions */}
              <div className="flex items-center justify-between mb-4">
                <div className="flex-1 min-w-0">
                  <input
                    type="text"
                    value={selectedStrategy.name}
                    onChange={(e) => {
                      setSelectedStrategy({ ...selectedStrategy, name: e.target.value })
                      setHasChanges(true)
                    }}
                    disabled={selectedStrategy.is_default}
                    className="text-lg font-bold bg-transparent border-none outline-none w-full text-nofx-text placeholder-nofx-text-muted"
                  />
                  <input
                    type="text"
                    value={selectedStrategy.description || ''}
                    onChange={(e) => {
                      setSelectedStrategy({ ...selectedStrategy, description: e.target.value })
                      setHasChanges(true)
                    }}
                    disabled={selectedStrategy.is_default}
                    placeholder={pickLang(language, { zh: '添加策略简介...', en: 'Add strategy description...', ja: '戦略の概要を追加...', ko: '전략 설명 추가...' })}
                    className="text-xs bg-transparent border-none outline-none w-full text-nofx-text-muted placeholder-nofx-text-muted/50 mt-1"
                  />
                  {hasChanges && (
                    <span className="text-xs text-nofx-gold">● {pickLang(language, { zh: '未保存', en: 'Unsaved', ja: '未保存', ko: '저장 안 됨' })}</span>
                  )}
                </div>
                <div className="flex items-center gap-2 flex-shrink-0">
                  <button
                    onClick={() => setIsDryRunOpen(true)}
                    className="flex items-center gap-1.5 px-3 py-1.5 rounded-lg text-xs font-medium bg-emerald-50 text-emerald-700 border border-emerald-200 hover:bg-emerald-100 transition-colors"
                  >
                    <Play className="w-3.5 h-3.5" />
                    {t('dryRunBtn')}
                  </button>
                  {!selectedStrategy.is_active && (
                    <button
                      onClick={() => handleActivateStrategy(selectedStrategy.id)}
                      className="flex items-center gap-1 px-3 py-1.5 rounded-lg text-xs transition-colors bg-nofx-success/10 border border-nofx-success/30 text-nofx-success hover:bg-nofx-success/20"
                    >
                      <Check className="w-3 h-3" />
                      {t('activate')}
                    </button>
                  )}
                  {!selectedStrategy.is_default && (
                    <button
                      onClick={handleSaveStrategy}
                      disabled={isSaving || !hasChanges}
                      className={`flex items-center gap-1 px-3 py-1.5 rounded-lg text-xs font-medium transition-colors disabled:opacity-50
                        ${hasChanges ? 'bg-blue-600 text-white hover:bg-blue-700 shadow-sm' : 'bg-slate-100 text-slate-400 cursor-not-allowed border border-slate-200'}`}
                    >
                      <Save className="w-3 h-3" />
                      {isSaving ? t('saving') : t('save')}
                    </button>
                  )}
                </div>
              </div>

              {/* Config Sections */}
              <div className="space-y-2">
                {configSections.map(({ key, icon: Icon, color, title, content }) => (
                  <div
                    key={key}
                    className="rounded-lg overflow-hidden bg-white border border-[#E2E8F0] shadow-sm"
                  >
                    <button
                      onClick={() => toggleSection(key)}
                      className="w-full flex items-center justify-between px-3 py-2.5 hover:bg-slate-50 transition-colors"
                    >
                      <div className="flex items-center gap-2">
                        <Icon className="w-4 h-4" style={{ color }} />
                        <span className="text-sm font-medium text-slate-800">{title}</span>
                      </div>
                      {expandedSections[key] ? (
                        <ChevronDown className="w-4 h-4 text-slate-400" />
                      ) : (
                        <ChevronRight className="w-4 h-4 text-slate-400" />
                      )}
                    </button>
                    {expandedSections[key] && (
                      <div className="px-3 pb-3">
                        {content}
                      </div>
                    )}
                  </div>
                ))}
              </div>
            </div>
          ) : (
            <div className="flex items-center justify-center h-full">
              <div className="text-center">
                <Activity className="w-12 h-12 mx-auto mb-2 opacity-30 text-nofx-text-muted" />
                <p className="text-sm text-nofx-text-muted">
                  {pickLang(language, { zh: '选择或创建策略', en: 'Select or create a strategy', ja: '戦略を選択または作成してください', ko: '전략을 선택하거나 새로 만드세요' })}
                </p>
              </div>
            </div>
          )}
        </div>

      </div>

      {/* White-Box Strategy Dry-Run Modal */}
      {isDryRunOpen && editingConfig && (
        <div className="fixed inset-0 z-50 bg-slate-900/50 backdrop-blur-sm flex items-center justify-center p-4">
          <div className="bg-white border border-slate-200 rounded-2xl shadow-2xl w-full max-w-4xl max-h-[90vh] flex flex-col overflow-hidden">
            {/* Modal Header */}
            <div className="px-5 py-4 border-b border-slate-200 flex items-center justify-between bg-slate-50">
              <div>
                <h2 className="text-base font-bold text-slate-900 flex items-center gap-2">
                  <Play className="w-4 h-4 text-emerald-600" />
                  {t('dryRunTitle')} — {selectedStrategy?.name}
                </h2>
                <p className="text-xs text-slate-500 mt-0.5">{t('testNote')}</p>
              </div>
              <button
                onClick={() => setIsDryRunOpen(false)}
                className="p-1.5 rounded-lg text-slate-400 hover:text-slate-700 hover:bg-slate-200/70 transition-colors"
              >
                <X className="w-4 h-4" />
              </button>
            </div>

            {/* Modal Controls */}
            <div className="px-5 py-3 border-b border-slate-100 flex flex-wrap items-center gap-3 bg-white">
              <div className="flex items-center gap-2 flex-1 min-w-[220px]">
                <Bot className="w-4 h-4 text-emerald-600 flex-shrink-0" />
                {aiModels.length > 0 ? (
                  <select
                    value={selectedModelId}
                    onChange={(e) => setSelectedModelId(e.target.value)}
                    className="w-full px-3 py-1.5 rounded-lg text-sm bg-slate-50 border border-slate-200 text-slate-900 outline-none focus:border-blue-500"
                  >
                    {aiModels.map((model) => (
                      <option key={model.id} value={model.id}>
                        {model.name} {model.customModelName ? `(${model.customModelName})` : `(${model.provider})`}
                      </option>
                    ))}
                  </select>
                ) : (
                  <span className="text-xs text-red-600 font-medium">{t('noModel')}</span>
                )}
              </div>
              <button
                type="button"
                onClick={() => void runDryTest(false)}
                disabled={isRunningAiTest}
                className="px-3 py-1.5 rounded-lg text-xs font-medium border border-slate-200 text-slate-700 hover:bg-slate-50 disabled:opacity-50 transition-colors"
              >
                {t('dryRunInspectPrompt')}
              </button>
              <button
                type="button"
                onClick={() => void runDryTest(true)}
                disabled={isRunningAiTest || !selectedModelId}
                className="flex items-center gap-1.5 px-4 py-1.5 rounded-lg text-xs font-semibold text-white bg-emerald-600 hover:bg-emerald-700 disabled:opacity-50 transition-colors shadow-sm"
              >
                {isRunningAiTest ? (
                  <>
                    <Loader2 className="w-3.5 h-3.5 animate-spin" />
                    {t('running')}
                  </>
                ) : (
                  <>
                    <Send className="w-3.5 h-3.5" />
                    {t('runTest')}
                  </>
                )}
              </button>
            </div>

            {/* Modal Body */}
            <div className="flex-1 overflow-y-auto p-5 space-y-4">
              {isRunningAiTest ? (
                <div className="flex flex-col items-center justify-center py-16 text-slate-500">
                  <Loader2 className="w-8 h-8 animate-spin text-emerald-600 mb-3" />
                  <p className="text-sm font-medium">
                    {pickLang(language, {
                      zh: '正在并发拉取全套实盘行情并运行策略解析/风控校验...',
                      en: 'Fetching live market data and running strategy parser/risk validation...',
                      ja: 'ライブ相場データを並行取得し、戦略解析・リスク検証を実行中...',
                      ko: '실시간 시세 데이터를 병렬로 불러와 전략 파싱/리스크 검증을 실행 중...',
                    })}
                  </p>
                </div>
              ) : aiTestResult ? (
                <>
                  {/* Status Banner */}
                  <div className="flex flex-wrap items-center justify-between gap-2 p-3 rounded-xl border bg-slate-50 border-slate-200">
                    <div className="flex items-center gap-2">
                      {aiTestResult.error || aiTestResult.ai_error ? (
                        <>
                          <AlertTriangle className="w-4 h-4 text-amber-600" />
                          <span className="text-xs font-semibold text-amber-700">
                            {aiTestResult.decisions && aiTestResult.decisions.length > 0
                              ? pickLang(language, {
                                  zh: '触发风控/解析拦截',
                                  en: 'Validation Failed',
                                  ja: 'リスク検証・解析ブロック発動',
                                  ko: '리스크/파싱 검증 차단',
                                })
                              : pickLang(language, {
                                  zh: '调用或解析异常',
                                  en: 'Execution Error',
                                  ja: '呼び出し・解析エラー',
                                  ko: '호출 또는 파싱 오류',
                                })}
                          </span>
                        </>
                      ) : (
                        <>
                          <CheckCircle2 className="w-4 h-4 text-emerald-600" />
                          <span className="text-xs font-semibold text-emerald-700">
                            {aiTestResult.note
                              ? pickLang(language, {
                                  zh: '实时行情 Prompt 装配完成',
                                  en: 'Live Prompt Ready',
                                  ja: 'ライブ相場Prompt組み立て完了',
                                  ko: '실시간 시세 Prompt 조립 완료',
                                })
                              : pickLang(language, {
                                  zh: '通过完整解析与风控校验',
                                  en: 'Passed Parsing & Risk Validation',
                                  ja: '解析・リスク検証をすべて通過',
                                  ko: '파싱 및 리스크 검증 통과',
                                })}
                          </span>
                        </>
                      )}
                      {aiTestResult.safe_fallback && (
                        <span className="px-2 py-0.5 rounded text-[10px] font-medium bg-amber-100 text-amber-800">
                          SafeFallback (No JSON)
                        </span>
                      )}
                    </div>
                    <div className="flex items-center gap-3 text-xs text-slate-500 font-mono">
                      {aiTestResult.candidate_count !== undefined && (
                        <span>
                          {pickLang(language, {
                            zh: `候选标的: ${aiTestResult.candidate_count}`,
                            en: `Candidates: ${aiTestResult.candidate_count}`,
                            ja: `候補銘柄: ${aiTestResult.candidate_count}`,
                            ko: `후보 종목: ${aiTestResult.candidate_count}`,
                          })}
                        </span>
                      )}
                      {aiTestResult.duration_ms !== undefined && aiTestResult.duration_ms > 0 && (
                        <span className="flex items-center gap-1">
                          <Clock className="w-3 h-3" />
                          {(aiTestResult.duration_ms / 1000).toFixed(2)}s
                        </span>
                      )}
                    </div>
                  </div>

                  {/* Error Box */}
                  {(aiTestResult.error || aiTestResult.ai_error) && (
                    <div className="p-3 rounded-xl bg-red-50 border border-red-200 text-xs text-red-700 font-mono whitespace-pre-wrap">
                      {aiTestResult.error || aiTestResult.ai_error}
                    </div>
                  )}

                  {/* Structured Decisions */}
                  {aiTestResult.decisions && aiTestResult.decisions.length > 0 && (
                    <div className="space-y-2">
                      <div className="flex items-center gap-1.5 text-xs font-semibold text-slate-800">
                        <Activity className="w-3.5 h-3.5 text-emerald-600" />
                        <span>{t('decisions')} ({aiTestResult.decisions.length})</span>
                      </div>
                      <div className="grid grid-cols-1 gap-2">
                        {aiTestResult.decisions.map((d, idx) => (
                          <div key={`${d.symbol}-${idx}`} className="p-3 rounded-xl border border-slate-200 bg-white text-xs space-y-1.5">
                            <div className="flex flex-wrap items-center justify-between gap-2">
                              <div className="flex items-center gap-2 font-mono">
                                <span className="font-bold text-slate-900 text-sm">{d.symbol || 'ALL'}</span>
                                <span className="px-2 py-0.5 rounded font-semibold uppercase bg-blue-50 text-blue-700 border border-blue-200">
                                  {d.action}
                                  {d.close_pct ? ` (${Math.round((d.close_pct > 1 ? d.close_pct : d.close_pct * 100))}%)` : ''}
                                </span>
                                {d.leverage ? <span className="text-slate-600">{d.leverage}x</span> : null}
                                {d.position_size_usd ? <span className="text-slate-600">${d.position_size_usd.toFixed(2)}</span> : null}
                                {d.confidence ? <span className="text-emerald-700 font-semibold">{d.confidence}%</span> : null}
                              </div>
                              {(d.stop_loss || d.take_profit) && (
                                <div className="flex items-center gap-2 font-mono text-[11px] text-slate-600">
                                  {d.stop_loss ? <span className="text-red-600">SL {d.stop_loss}</span> : null}
                                  {d.take_profit ? <span className="text-emerald-600">TP {d.take_profit}</span> : null}
                                </div>
                              )}
                            </div>
                            {d.reasoning && <p className="text-slate-600 leading-relaxed">{d.reasoning}</p>}
                          </div>
                        ))}
                      </div>
                    </div>
                  )}

                  {/* AI Chain of Thought */}
                  {aiTestResult.cot_trace && (
                    <div className="space-y-1.5">
                      <div className="flex items-center gap-1.5 text-xs font-semibold text-amber-700">
                        <Sparkles className="w-3.5 h-3.5" />
                        <span>{t('reasoning')}</span>
                      </div>
                      <pre className="p-3 rounded-xl text-xs font-mono whitespace-pre-wrap max-h-64 overflow-y-auto bg-amber-50/40 border border-amber-200 text-slate-800">
                        {aiTestResult.cot_trace}
                      </pre>
                    </div>
                  )}

                  {/* Collapsible White-Box Prompts & Raw Response */}
                  {aiTestResult.user_prompt && (
                    <div className="border border-slate-200 rounded-xl overflow-hidden">
                      <button
                        type="button"
                        onClick={() => setShowRawUserPrompt(!showRawUserPrompt)}
                        className="w-full px-3.5 py-2.5 bg-slate-50 flex items-center justify-between text-xs font-medium text-slate-700 hover:bg-slate-100"
                      >
                        <span className="flex items-center gap-1.5">
                          <Terminal className="w-3.5 h-3.5 text-blue-600" />
                          {t('userPrompt')} ({aiTestResult.user_prompt.length.toLocaleString()} chars)
                        </span>
                        {showRawUserPrompt ? <ChevronDown className="w-4 h-4" /> : <ChevronRight className="w-4 h-4" />}
                      </button>
                      {showRawUserPrompt && (
                        <pre className="p-3 text-[11px] font-mono overflow-auto max-h-72 bg-white text-slate-800 whitespace-pre-wrap">
                          {aiTestResult.user_prompt}
                        </pre>
                      )}
                    </div>
                  )}

                  {aiTestResult.system_prompt && (
                    <div className="border border-slate-200 rounded-xl overflow-hidden">
                      <button
                        type="button"
                        onClick={() => setShowRawSystemPrompt(!showRawSystemPrompt)}
                        className="w-full px-3.5 py-2.5 bg-slate-50 flex items-center justify-between text-xs font-medium text-slate-700 hover:bg-slate-100"
                      >
                        <span className="flex items-center gap-1.5">
                          <FileText className="w-3.5 h-3.5 text-purple-600" />
                          {t('systemPrompt')} ({aiTestResult.system_prompt.length.toLocaleString()} chars)
                        </span>
                        {showRawSystemPrompt ? <ChevronDown className="w-4 h-4" /> : <ChevronRight className="w-4 h-4" />}
                      </button>
                      {showRawSystemPrompt && (
                        <pre className="p-3 text-[11px] font-mono overflow-auto max-h-72 bg-white text-slate-800 whitespace-pre-wrap">
                          {aiTestResult.system_prompt}
                        </pre>
                      )}
                    </div>
                  )}

                  {aiTestResult.ai_response && (
                    <div className="border border-slate-200 rounded-xl overflow-hidden">
                      <button
                        type="button"
                        onClick={() => setShowRawOutput(!showRawOutput)}
                        className="w-full px-3.5 py-2.5 bg-slate-50 flex items-center justify-between text-xs font-medium text-slate-700 hover:bg-slate-100"
                      >
                        <span className="flex items-center gap-1.5">
                          <FileText className="w-3.5 h-3.5 text-slate-500" />
                          {t('aiOutput')} ({aiTestResult.ai_response.length.toLocaleString()} chars)
                        </span>
                        {showRawOutput ? <ChevronDown className="w-4 h-4" /> : <ChevronRight className="w-4 h-4" />}
                      </button>
                      {showRawOutput && (
                        <pre className="p-3 text-[11px] font-mono overflow-auto max-h-72 bg-white text-slate-800 whitespace-pre-wrap">
                          {aiTestResult.ai_response}
                        </pre>
                      )}
                    </div>
                  )}
                </>
              ) : (
                <div className="flex flex-col items-center justify-center py-16 text-slate-400">
                  <Play className="w-10 h-10 mb-2 opacity-30" />
                  <p className="text-sm">
                    {pickLang(language, {
                      zh: '选择上方 AI 模型并点击「运行策略试跑」，或先「仅拉取实时行情 Prompt」检查投喂数据',
                      en: 'Choose an AI model and click Run Dry-Run, or inspect live prompt without calling AI',
                      ja: '上の AI モデルを選んで「ドライランを実行」するか、先に「ライブ相場Promptのみ取得」で入力データを確認してください',
                      ko: '위에서 AI 모델을 선택하고 「드라이런 실행」을 누르거나 먼저 「실시간 시세 Prompt만 조회」로 입력 데이터를 확인하세요',
                    })}
                  </p>
                </div>
              )}
            </div>
          </div>
        </div>
      )}
    </DeepVoidBackground>
  )
}

export default StrategyStudioPage
