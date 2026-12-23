import { useState, useEffect, useCallback, useRef } from 'react'
import { useAuth } from '../contexts/AuthContext'
import { useLanguage } from '../contexts/LanguageContext'
import {
  Plus,
  Copy,
  Trash2,
  ChevronDown,
  ChevronRight,
  BarChart3,
  Target,
  Shield,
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
import { pickLang } from '../i18n/translations'
import { HeaderWaves } from '../components/HeaderWaves'
import { CoinSourceEditor } from '../components/strategy/CoinSourceEditor'
import { IndicatorEditor } from '../components/strategy/IndicatorEditor'
import { RiskControlEditor } from '../components/strategy/RiskControlEditor'
import { SystemPromptEditor, getDefaultSystemPrompt } from '../components/strategy/SystemPromptEditor'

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
  const [isCreating, setIsCreating] = useState(false)
  const [isDuplicating, setIsDuplicating] = useState<string | null>(null)
  const [error, setError] = useState<string | null>(null)
  const [hasChanges, setHasChanges] = useState(false)

  const selectedIdRef = useRef<string | null>(null)
  useEffect(() => {
    selectedIdRef.current = selectedStrategy?.id ?? null
  }, [selectedStrategy?.id])

  // AI Models for test run
  const [aiModels, setAiModels] = useState<AIModel[]>([])
  const [selectedModelId, setSelectedModelId] = useState<string>('')

  // Accordion states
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
  const [showFullPrompt, setShowFullPrompt] = useState(false)

  const toggleSection = (section: keyof typeof expandedSections) => {
    setExpandedSections((prev) => ({
      ...prev,
      [section]: !prev[section],
    }))
  }

  const confirmDiscardChanges = useCallback(async () => {
    if (!hasChanges) return true
    return confirmToast(
      pickLang(language, {
        zh: '当前策略有未保存的修改，确定放弃并切换吗？',
        en: 'You have unsaved changes. Discard them and continue?',
        ja: '未保存の変更があります。破棄して続行しますか？',
        ko: '저장되지 않은 변경사항이 있습니다. 버리고 계속하시겠습니까?',
      }),
      {
        title: pickLang(language, { zh: '未保存的修改', en: 'Unsaved Changes', ja: '未保存の変更', ko: '저장되지 않은 변경' }),
        okText: pickLang(language, { zh: '放弃修改', en: 'Discard', ja: '破棄', ko: '버리기' }),
        cancelText: pickLang(language, { zh: '继续编辑', en: 'Keep Editing', ja: '編集を続ける', ko: '계속 편집' }),
      }
    )
  }, [hasChanges, language])

  // Fetch AI Models
  const fetchAiModels = useCallback(async () => {
    if (!token) return
    try {
      const response = await fetch(`${API_BASE}/api/models`, {
        headers: { Authorization: `Bearer ${token}` },
      })
      if (response.ok) {
        const data = await response.json()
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

  // Fetch strategies while preserving active selection
  const fetchStrategies = useCallback(
    async (preferId?: string) => {
      if (!token) return
      try {
        const response = await fetch(`${API_BASE}/api/strategies`, {
          headers: { Authorization: `Bearer ${token}` },
        })
        if (!response.ok) throw new Error('Failed to fetch strategies')
        const data = await response.json()
        const list: Strategy[] = data.strategies || []
        setStrategies(list)

        const targetId = preferId ?? selectedIdRef.current
        const nextSelected =
          (targetId ? list.find((s) => s.id === targetId) : undefined) ||
          list[0] ||
          null

        setSelectedStrategy(nextSelected)
        setEditingConfig(nextSelected ? nextSelected.config : null)
      } catch (err) {
        setError(err instanceof Error ? err.message : 'Unknown error')
      } finally {
        setIsLoading(false)
      }
    },
    [token]
  )

  useEffect(() => {
    void fetchStrategies()
    void fetchAiModels()
  }, [fetchStrategies, fetchAiModels])

  // Create new strategy
  const handleCreateStrategy = async () => {
    if (!token || isCreating) return
    if (!(await confirmDiscardChanges())) return

    setIsCreating(true)
    try {
      const configResponse = await fetch(
        `${API_BASE}/api/strategies/default-config?lang=${language === 'zh' ? 'zh' : 'en'}`,
        { headers: { Authorization: `Bearer ${token}` } }
      )
      const fetchedDefaultConfig = await configResponse.json()
      // 只本地化界面预填的 System Prompt；Go 层的系统级兜底提示词保持不动，
      // 避免影响已有策略和空提示词时的运行时行为。
      const defaultConfig = {
        ...fetchedDefaultConfig,
        language,
        system_prompt: getDefaultSystemPrompt(language),
      }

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
      const newId = result?.id || result?.strategy?.id
      await fetchStrategies(newId)
      setHasChanges(false)
      setAiTestResult(null)
      notify.success(
        pickLang(language, { zh: '策略已创建', en: 'Strategy created', ja: '戦略を作成しました', ko: '전략이 생성되었습니다' })
      )
    } catch (err) {
      const msg = err instanceof Error ? err.message : 'Unknown error'
      setError(msg)
      notify.error(msg)
    } finally {
      setIsCreating(false)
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
      notify.success(
        pickLang(language, { zh: '策略已删除', en: 'Strategy deleted', ja: '戦略を削除しました', ko: '전략이 삭제되었습니다' })
      )
      if (selectedStrategy?.id === id) {
        selectedIdRef.current = null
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
    if (!token || isDuplicating) return
    setIsDuplicating(id)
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
      const dup = await response.json().catch(() => null)
      const dupId = dup?.id || dup?.strategy?.id || selectedIdRef.current || undefined
      await fetchStrategies(dupId)
      setHasChanges(false)
      notify.success(
        pickLang(language, { zh: '已复制策略', en: 'Strategy duplicated', ja: '戦略を複製しました', ko: '전략이 복제되었습니다' })
      )
    } catch (err) {
      const msg = err instanceof Error ? err.message : 'Unknown error'
      setError(msg)
      notify.error(msg)
    } finally {
      setIsDuplicating(null)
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
    notify.success(
      pickLang(language, { zh: '策略已导出', en: 'Strategy exported', ja: '戦略をエクスポートしました', ko: '전략을 내보냈습니다' })
    )
  }

  // Import strategy from JSON file
  const handleImportStrategy = async (event: React.ChangeEvent<HTMLInputElement>) => {
    const file = event.target.files?.[0]
    if (!file || !token) return

    try {
      const text = await file.text()
      const importData = JSON.parse(text)

      if (!importData.config || !importData.name) {
        throw new Error(
          pickLang(language, {
            zh: '无效的策略文件',
            en: 'Invalid strategy file',
            ja: '無効な戦略ファイルです',
            ko: '올바르지 않은 전략 파일입니다',
          })
        )
      }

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
      const imp = await response.json().catch(() => null)
      const impId = imp?.id || imp?.strategy?.id

      notify.success(
        pickLang(language, { zh: '策略已导入', en: 'Strategy imported', ja: '戦略をインポートしました', ko: '전략을 가져왔습니다' })
      )
      await fetchStrategies(impId)
      setHasChanges(false)
    } catch (err) {
      const errorMsg = err instanceof Error ? err.message : 'Unknown error'
      notify.error(errorMsg)
    } finally {
      event.target.value = ''
    }
  }

  // Save strategy
  const handleSaveStrategy = useCallback(async () => {
    if (!token || !selectedStrategy || !editingConfig || selectedStrategy.is_default || isSaving) return
    setIsSaving(true)
    try {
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
      notify.success(
        pickLang(language, { zh: '策略已保存', en: 'Strategy saved', ja: '戦略を保存しました', ko: '전략이 저장되었습니다' })
      )
      await fetchStrategies(selectedStrategy.id)
    } catch (err) {
      const msg = err instanceof Error ? err.message : 'Unknown error'
      setError(msg)
      notify.error(msg)
    } finally {
      setIsSaving(false)
    }
  }, [token, selectedStrategy, editingConfig, isSaving, language, fetchStrategies])

  // Ctrl/Cmd+S shortcut
  useEffect(() => {
    const handleKeyDown = (e: KeyboardEvent) => {
      if ((e.metaKey || e.ctrlKey) && e.key.toLowerCase() === 's') {
        if (selectedStrategy && !selectedStrategy.is_default && hasChanges && !isSaving) {
          e.preventDefault()
          void handleSaveStrategy()
        }
      }
    }
    window.addEventListener('keydown', handleKeyDown)
    return () => window.removeEventListener('keydown', handleKeyDown)
  }, [selectedStrategy, hasChanges, isSaving, handleSaveStrategy])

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

  const handleSelectStrategy = async (strategy: Strategy) => {
    if (selectedStrategy?.id === strategy.id) return
    if (!(await confirmDiscardChanges())) return
    setSelectedStrategy(strategy)
    setEditingConfig(strategy.config)
    setHasChanges(false)
    setAiTestResult(null)
  }

  // Run white-box strategy dry-run
  const runDryTest = async (runRealAI: boolean) => {
    if (!token || !editingConfig) return
    if (runRealAI && !selectedModelId) return
    setIsRunningAiTest(true)
    setAiTestResult(null)
    setShowRawSystemPrompt(false)
    setShowRawUserPrompt(!runRealAI)
    setShowRawOutput(false)
    setShowFullPrompt(false)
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

  const runFullPrompt = async () => {
    await runDryTest(false)
    setShowFullPrompt(true)
  }

  const buildFullPrompt = (result: DryRunResult) => {
    const parts: string[] = []
    if (result.system_prompt) parts.push(`===== SYSTEM PROMPT =====\n${result.system_prompt}`)
    if (result.user_prompt) parts.push(`===== USER PROMPT =====\n${result.user_prompt}`)
    return parts.join('\n\n')
  }

  const handleDownloadPrompt = () => {
    if (!aiTestResult) return
    const content = buildFullPrompt(aiTestResult)
    if (!content) return
    const now = new Date()
    const pad = (n: number) => String(n).padStart(2, '0')
    const stamp = `${now.getFullYear()}${pad(now.getMonth() + 1)}${pad(now.getDate())}-${pad(now.getHours())}${pad(now.getMinutes())}`
    const safeName = (selectedStrategy?.name || 'strategy').replace(/[^\w\u4e00-\u9fa5-]+/g, '_')
    const blob = new Blob([content], { type: 'text/markdown;charset=utf-8' })
    const url = URL.createObjectURL(blob)
    const link = document.createElement('a')
    link.href = url
    link.download = `strategy-prompt-${safeName}-${stamp}.md`
    document.body.appendChild(link)
    link.click()
    link.remove()
    URL.revokeObjectURL(url)
  }

  const t = (key: string) => {
    const translations: Record<string, { zh: string; en: string; ja: string; ko: string }> = {
      strategyStudio: { zh: '策略工作室', en: 'Strategy Studio', ja: '戦略スタジオ', ko: '전략 스튜디오' },
      subtitle: { zh: '可视化配置和测试交易策略', en: 'Configure and test trading strategies', ja: 'トレード戦略の視覚的設定・テスト', ko: '트레이딩 전략을 시각적으로 구성하고 테스트하세요' },
      strategies: { zh: '策略', en: 'Strategies', ja: '戦略', ko: '전략' },
      newStrategy: { zh: '新建', en: 'New', ja: '新規', ko: '새로 만들기' },
      coinSource: { zh: '币种来源', en: 'Coin Source', ja: '銘柄ソース', ko: '코인 소스' },
      indicators: { zh: '市场及指标', en: 'Market & Indicators', ja: '市場・指標', ko: '시장 및 지표' },
      riskControl: { zh: '风控参数', en: 'Risk Control', ja: 'リスク管理パラメータ', ko: '리스크 관리 파라미터' },
      promptSections: { zh: 'Prompt 编辑', en: 'Prompt Editor', ja: 'プロンプト編集', ko: '프롬프트 편집' },
      customPrompt: { zh: '附加提示', en: 'Extra Prompt', ja: '追加プロンプト', ko: '추가 프롬프트' },
      save: { zh: '保存', en: 'Save', ja: '保存', ko: '저장' },
      saving: { zh: '保存中...', en: 'Saving...', ja: '保存中...', ko: '저장 중...' },
      default: { zh: '默认', en: 'Default', ja: 'デフォルト', ko: '기본' },
      dryRunTitle: { zh: '策略试跑（白盒演练）', en: 'Strategy Dry-Run', ja: '戦略ドライラン（ホワイトボックス）', ko: '전략 드라이런 (화이트박스)' },
      dryRunBtn: { zh: '策略试跑', en: 'Dry-Run', ja: 'ドライラン', ko: '드라이런' },
      dryRunInspectPrompt: { zh: '仅拉取实时行情 Prompt', en: 'Inspect Live Prompt', ja: 'ライブ相場Promptのみ取得', ko: '실시간 시세 Prompt만 조회' },
      fullPrompt: { zh: '完整 Prompt（System → User）', en: 'Full Prompt (System → User)', ja: '完全な Prompt（System → User）', ko: '전체 Prompt (System → User)' },
      fullPromptTitle: { zh: '完整 Prompt（与发送给 AI 的顺序一致）', en: 'Full Prompt (exact order sent to AI)', ja: '完全な Prompt（AI 送信順）', ko: '전체 Prompt (AI 전송 순서)' },
      downloadPrompt: { zh: '下载', en: 'Download', ja: 'ダウンロード', ko: '다운로드' },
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
      <div className="min-h-[calc(100vh-64px)] bg-[#F4F6F8] flex items-center justify-center">
        <Loader2 className="w-6 h-6 text-[#111827] animate-spin" />
      </div>
    )
  }

  const configSections = [
    {
      key: 'coinSource' as const,
      icon: Target,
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
      title: t('riskControl'),
      content: editingConfig && (
        <RiskControlEditor
          config={editingConfig.risk_control}
          onChange={(riskControl) => updateConfig('risk_control', riskControl)}
          disabled={selectedStrategy?.is_default}
          language={language}
          selectedTimeframes={editingConfig.indicators?.klines?.selected_timeframes}
        />
      ),
    },
    {
      key: 'systemPrompt' as const,
      icon: FileText,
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
    <div className="h-[calc(100vh-64px)] flex flex-col bg-[#F4F6F8] text-[#111827] overflow-hidden">
      {/* Studio Top Bar */}
      <div className="relative overflow-hidden flex-shrink-0 px-5 py-3.5 border-b border-[#E5E9EC] bg-[#FAFBFB] flex items-center justify-between gap-4">
        <HeaderWaves />
        <div className="relative z-10">
          <h1 className="text-base font-semibold text-[#111827]">{t('strategyStudio')}</h1>
          <p className="text-[13px] text-[#6B7280]">{t('subtitle')}</p>
        </div>
        {error && (
          <div className="relative z-10 flex items-center gap-2 px-3 py-1 rounded-md text-xs bg-[#FEF2F2] text-[#B91C1C] border border-[#FECACA]">
            <span>{error}</span>
            <button type="button" onClick={() => setError(null)} className="hover:opacity-70">
              <X className="w-3.5 h-3.5" />
            </button>
          </div>
        )}
      </div>

      {/* Main Split */}
      <div className="flex-1 flex overflow-hidden">
        {/* Left Sidebar */}
        <aside className="w-56 flex-shrink-0 border-r border-[#E5E9EC] overflow-y-auto bg-white">
          <div className="p-3">
            <div className="flex items-center justify-between mb-2.5 px-1">
              <span className="text-xs font-mono uppercase tracking-wider text-[#6B7280]">
                {t('strategies')}
              </span>
              <div className="flex items-center gap-1">
                <label
                  className="p-1 rounded hover:bg-[#EEF2F5] transition-colors cursor-pointer text-[#6B7280] hover:text-[#111827]"
                  title={pickLang(language, { zh: '导入策略', en: 'Import Strategy', ja: '戦略をインポート', ko: '전략 가져오기' })}
                >
                  <Upload className="w-3.5 h-3.5" />
                  <input
                    type="file"
                    accept=".json"
                    onChange={handleImportStrategy}
                    className="hidden"
                  />
                </label>
                <button
                  type="button"
                  onClick={() => void handleCreateStrategy()}
                  disabled={isCreating}
                  className="p-1 rounded hover:bg-[#EEF2F5] transition-colors text-[#111827] disabled:opacity-40"
                  title={pickLang(language, { zh: '新建策略', en: 'New Strategy', ja: '新規戦略', ko: '새 전략' })}
                >
                  {isCreating ? <Loader2 className="w-3.5 h-3.5 animate-spin" /> : <Plus className="w-3.5 h-3.5" />}
                </button>
              </div>
            </div>

            <div className="space-y-1">
              {strategies.map((strategy) => {
                const isSelected = selectedStrategy?.id === strategy.id
                return (
                  <div
                    key={strategy.id}
                    onClick={() => void handleSelectStrategy(strategy)}
                    className={`group px-2.5 py-2 rounded-md cursor-pointer transition-colors border ${
                      isSelected
                        ? 'bg-[#F0F3F6] border-[#D1D9DF]'
                        : 'bg-transparent border-transparent hover:bg-[#FAFBFB]'
                    }`}
                  >
                    <div className="flex items-center justify-between gap-1">
                      <span
                        className={`text-[13px] truncate ${
                          isSelected ? 'font-semibold text-[#111827]' : 'font-medium text-[#111827]'
                        }`}
                      >
                        {strategy.name}
                      </span>
                      <div className="flex items-center gap-0.5 opacity-0 group-hover:opacity-100 transition-opacity shrink-0">
                        <button
                          type="button"
                          onClick={(e) => {
                            e.stopPropagation()
                            handleExportStrategy(strategy)
                          }}
                          className="p-1 rounded hover:bg-white text-[#6B7280] hover:text-[#111827]"
                          title={pickLang(language, { zh: '导出', en: 'Export', ja: 'エクスポート', ko: '내보내기' })}
                        >
                          <Download className="w-3 h-3" />
                        </button>
                        {!strategy.is_default && (
                          <>
                            <button
                              type="button"
                              onClick={(e) => {
                                e.stopPropagation()
                                void handleDuplicateStrategy(strategy.id)
                              }}
                              disabled={isDuplicating === strategy.id}
                              className="p-1 rounded hover:bg-white text-[#6B7280] hover:text-[#111827] disabled:opacity-40"
                              title={pickLang(language, { zh: '复制', en: 'Duplicate', ja: '複製', ko: '복제' })}
                            >
                              {isDuplicating === strategy.id ? (
                                <Loader2 className="w-3 h-3 animate-spin" />
                              ) : (
                                <Copy className="w-3 h-3" />
                              )}
                            </button>
                            <button
                              type="button"
                              onClick={(e) => {
                                e.stopPropagation()
                                void handleDeleteStrategy(strategy.id)
                              }}
                              className="p-1 rounded hover:bg-[#FEF2F2] text-[#6B7280] hover:text-[#B91C1C]"
                              title={pickLang(language, { zh: '删除', en: 'Delete', ja: '削除', ko: '삭제' })}
                            >
                              <Trash2 className="w-3 h-3" />
                            </button>
                          </>
                        )}
                      </div>
                    </div>
                    {(strategy.is_default || strategy.is_public) && (
                      <div className="flex items-center gap-1 mt-1 flex-wrap">
                        {strategy.is_default && (
                          <span className="px-1.5 py-0.5 text-xs font-mono rounded bg-white border border-[#E5E9EC] text-[#6B7280]">
                            {t('default')}
                          </span>
                        )}
                        {strategy.is_public && (
                          <span className="px-1.5 py-0.5 text-xs font-mono rounded inline-flex items-center gap-0.5 bg-[#F0FDF4] border border-[#BBF7D0] text-[#15803D]">
                            <Globe className="w-2.5 h-2.5" />
                            {pickLang(language, { zh: '公开', en: 'Public', ja: '公開', ko: '공개' })}
                          </span>
                        )}
                      </div>
                    )}
                  </div>
                )
              })}
            </div>
          </div>
        </aside>

        {/* Right Editor */}
        <div className="flex-1 min-w-0 overflow-y-auto">
          {selectedStrategy && editingConfig ? (
            <div className="p-5 max-w-5xl mx-auto">
              {/* Strategy Name & Actions */}
              <div className="bg-white border border-[#E5E9EC] rounded-lg px-5 py-4 mb-4 flex items-start justify-between gap-4">
                <div className="flex-1 min-w-0">
                  <input
                    type="text"
                    value={selectedStrategy.name}
                    onChange={(e) => {
                      setSelectedStrategy({ ...selectedStrategy, name: e.target.value })
                      setHasChanges(true)
                    }}
                    disabled={selectedStrategy.is_default}
                    className="text-lg font-semibold bg-transparent border-none outline-none w-full text-[#111827] placeholder-[#9CA3AF]"
                  />
                  <input
                    type="text"
                    value={selectedStrategy.description || ''}
                    onChange={(e) => {
                      setSelectedStrategy({ ...selectedStrategy, description: e.target.value })
                      setHasChanges(true)
                    }}
                    disabled={selectedStrategy.is_default}
                    placeholder={pickLang(language, {
                      zh: '添加策略简介...',
                      en: 'Add strategy description...',
                      ja: '戦略の説明を追加...',
                      ko: '전략 설명 추가...',
                    })}
                    className="text-[13px] bg-transparent border-none outline-none w-full text-[#6B7280] placeholder-[#9CA3AF] mt-1"
                  />
                  {hasChanges && (
                    <div className="mt-1.5 inline-flex items-center gap-1.5 text-xs font-mono text-[#A16207]">
                      <span className="w-1.5 h-1.5 rounded-full bg-[#A16207]" />
                      {pickLang(language, { zh: '未保存', en: 'Unsaved changes', ja: '未保存の変更', ko: '저장되지 않은 변경' })}
                    </div>
                  )}
                </div>
                <div className="flex items-center gap-2 flex-shrink-0">
                  <button
                    type="button"
                    onClick={() => setIsDryRunOpen(true)}
                    className="inline-flex items-center gap-1.5 px-3.5 py-2 rounded-md text-[13px] font-medium border border-[#D1D9DF] bg-white text-[#111827] hover:bg-[#FAFBFB] transition-colors"
                  >
                    <Play className="w-3.5 h-3.5" />
                    {t('dryRunBtn')}
                  </button>
                  {!selectedStrategy.is_default && (
                    <button
                      type="button"
                      onClick={() => void handleSaveStrategy()}
                      disabled={isSaving || !hasChanges}
                      className={`inline-flex items-center gap-1.5 px-4 py-2 rounded-md text-[13px] font-medium transition-colors ${
                        hasChanges
                          ? 'bg-[#111827] text-white hover:bg-[#111827]'
                          : 'bg-[#EEF2F5] text-[#9CA3AF] cursor-not-allowed border border-[#E5E9EC]'
                      }`}
                    >
                      {isSaving ? <Loader2 className="w-3.5 h-3.5 animate-spin" /> : <Save className="w-3.5 h-3.5" />}
                      {isSaving ? t('saving') : t('save')}
                    </button>
                  )}
                </div>
              </div>

              {/* Config Sections */}
              <div className="space-y-2.5">
                {configSections.map(({ key, icon: Icon, title, content }) => (
                  <div
                    key={key}
                    className="rounded-lg overflow-hidden bg-white border border-[#E5E9EC]"
                  >
                    <button
                      type="button"
                      onClick={() => toggleSection(key)}
                      className="w-full flex items-center justify-between px-4 py-3 hover:bg-[#FAFBFB] transition-colors"
                    >
                      <div className="flex items-center gap-2.5">
                        <Icon className="w-4 h-4 text-[#6B7280]" />
                        <span className="text-sm font-semibold text-[#111827]">{title}</span>
                      </div>
                      {expandedSections[key] ? (
                        <ChevronDown className="w-4 h-4 text-[#6B7280]" />
                      ) : (
                        <ChevronRight className="w-4 h-4 text-[#6B7280]" />
                      )}
                    </button>
                    {expandedSections[key] && (
                      <div className="px-4 pb-4 pt-2 border-t border-[#E9EDF1]">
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
                <Activity className="w-8 h-8 mx-auto mb-2 text-[#9CA3AF]" />
                <p className="text-xs text-[#6B7280]">
                  {pickLang(language, {
                    zh: '选择或创建策略',
                    en: 'Select or create a strategy',
                    ja: '戦略を選択または作成してください',
                    ko: '전략을 선택하거나 새로 만드세요',
                  })}
                </p>
              </div>
            </div>
          )}
        </div>
      </div>

      {/* White-Box Strategy Dry-Run Modal */}
      {isDryRunOpen && editingConfig && (
        <div className="fixed inset-0 z-50 bg-black/40 backdrop-blur-[2px] flex items-center justify-center p-4">
          <div className="bg-white border border-[#E5E9EC] rounded-lg shadow-xl w-full max-w-4xl max-h-[90vh] flex flex-col overflow-hidden">
            {/* Modal Header */}
            <div className="px-5 py-3.5 border-b border-[#E5E9EC] flex items-center justify-between bg-[#FAFBFB]">
              <div>
                <h2 className="text-sm font-semibold text-[#111827] flex items-center gap-2">
                  <Play className="w-3.5 h-3.5 text-[#111827]" />
                  {t('dryRunTitle')} — {selectedStrategy?.name}
                </h2>
                <p className="text-xs text-[#6B7280] mt-0.5">{t('testNote')}</p>
              </div>
              <button
                type="button"
                onClick={() => setIsDryRunOpen(false)}
                className="p-1.5 rounded-md text-[#6B7280] hover:text-[#111827] hover:bg-[#EEF2F5] transition-colors"
              >
                <X className="w-4 h-4" />
              </button>
            </div>

            {/* Modal Controls */}
            <div className="px-5 py-3 border-b border-[#E9EDF1] flex flex-wrap items-center gap-2.5 bg-white">
              <div className="flex items-center gap-2 flex-1 min-w-[220px]">
                <Bot className="w-4 h-4 text-[#6B7280] flex-shrink-0" />
                {aiModels.length > 0 ? (
                  <select
                    value={selectedModelId}
                    onChange={(e) => setSelectedModelId(e.target.value)}
                    className="w-full px-3 py-1.5 rounded-md text-xs font-mono bg-[#FAFBFB] border border-[#E5E9EC] text-[#111827] outline-none focus:border-[#111827]"
                  >
                    {aiModels.map((model) => (
                      <option key={model.id} value={model.id}>
                        {model.name} {model.customModelName ? `(${model.customModelName})` : `(${model.provider})`}
                      </option>
                    ))}
                  </select>
                ) : (
                  <span className="text-xs text-[#B91C1C] font-medium">{t('noModel')}</span>
                )}
              </div>
              <button
                type="button"
                onClick={() => void runDryTest(false)}
                disabled={isRunningAiTest}
                className="px-3 py-1.5 rounded-md text-xs font-medium border border-[#E5E9EC] bg-white text-[#111827] hover:bg-[#FAFBFB] disabled:opacity-45 transition-colors"
              >
                {t('dryRunInspectPrompt')}
              </button>
              <button
                type="button"
                onClick={() => void runFullPrompt()}
                disabled={isRunningAiTest}
                className="px-3 py-1.5 rounded-md text-xs font-medium border border-[#E5E9EC] bg-white text-[#111827] hover:bg-[#FAFBFB] disabled:opacity-45 transition-colors"
              >
                {t('fullPrompt')}
              </button>
              <button
                type="button"
                onClick={() => void runDryTest(true)}
                disabled={isRunningAiTest || !selectedModelId}
                className="inline-flex items-center gap-1.5 px-3.5 py-1.5 rounded-md text-xs font-medium text-white bg-[#111827] hover:bg-[#111827] disabled:opacity-45 transition-colors"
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
                <div className="flex flex-col items-center justify-center py-16 text-[#6B7280]">
                  <Loader2 className="w-6 h-6 animate-spin text-[#111827] mb-3" />
                  <p className="text-xs font-medium">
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
                  <div className="flex flex-wrap items-center justify-between gap-2 p-3 rounded-md border bg-[#FAFBFB] border-[#E5E9EC]">
                    <div className="flex items-center gap-2">
                      {aiTestResult.error || aiTestResult.ai_error ? (
                        <>
                          <AlertTriangle className="w-4 h-4 text-[#A16207]" />
                          <span className="text-xs font-semibold text-[#A16207]">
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
                          <CheckCircle2 className="w-4 h-4 text-[#15803D]" />
                          <span className="text-xs font-semibold text-[#15803D]">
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
                        <span className="px-2 py-0.5 rounded text-xs font-mono bg-[#FEFCE8] text-[#A16207] border border-[#FEF08A]">
                          SafeFallback (No JSON)
                        </span>
                      )}
                    </div>
                    <div className="flex items-center gap-3 text-xs text-[#6B7280] font-mono tabular-nums">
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
                    <div className="p-3 rounded-md bg-[#FEF2F2] border border-[#FECACA] text-xs text-[#B91C1C] font-mono whitespace-pre-wrap">
                      {aiTestResult.error || aiTestResult.ai_error}
                    </div>
                  )}

                  {/* Structured Decisions */}
                  {aiTestResult.decisions && aiTestResult.decisions.length > 0 && (
                    <div className="space-y-2">
                      <div className="flex items-center gap-1.5 text-xs font-semibold text-[#111827]">
                        <Activity className="w-3.5 h-3.5 text-[#6B7280]" />
                        <span>{t('decisions')} ({aiTestResult.decisions.length})</span>
                      </div>
                      <div className="grid grid-cols-1 gap-2">
                        {aiTestResult.decisions.map((d, idx) => (
                          <div key={`${d.symbol}-${idx}`} className="p-3 rounded-md border border-[#E5E9EC] bg-white text-xs space-y-1.5">
                            <div className="flex flex-wrap items-center justify-between gap-2">
                              <div className="flex items-center gap-2 font-mono tabular-nums">
                                <span className="font-semibold text-[#111827]">{d.symbol || 'ALL'}</span>
                                <span className="px-1.5 py-0.5 rounded text-xs font-semibold uppercase bg-[#EEF2F5] text-[#111827] border border-[#E5E9EC]">
                                  {d.action}
                                  {d.close_pct ? ` (${Math.round(d.close_pct > 1 ? d.close_pct : d.close_pct * 100)}%)` : ''}
                                </span>
                                {d.leverage ? <span className="text-[#6B7280]">{d.leverage}x</span> : null}
                                {d.position_size_usd ? <span className="text-[#6B7280]">${d.position_size_usd.toFixed(2)}</span> : null}
                                {d.confidence ? <span className="text-[#15803D] font-semibold">{d.confidence}%</span> : null}
                              </div>
                              {(d.stop_loss || d.take_profit) && (
                                <div className="flex items-center gap-2 font-mono tabular-nums text-xs">
                                  {d.stop_loss ? <span className="text-[#B91C1C]">SL {d.stop_loss}</span> : null}
                                  {d.take_profit ? <span className="text-[#15803D]">TP {d.take_profit}</span> : null}
                                </div>
                              )}
                            </div>
                            {d.reasoning && <p className="text-[#6B7280] leading-relaxed">{d.reasoning}</p>}
                          </div>
                        ))}
                      </div>
                    </div>
                  )}

                  {/* AI Chain of Thought */}
                  {aiTestResult.cot_trace && (
                    <div className="space-y-1.5">
                      <div className="flex items-center gap-1.5 text-xs font-semibold text-[#111827]">
                        <Sparkles className="w-3.5 h-3.5 text-[#6B7280]" />
                        <span>{t('reasoning')}</span>
                      </div>
                      <pre className="p-3 rounded-md text-xs font-mono whitespace-pre-wrap max-h-64 overflow-y-auto bg-[#FAFBFB] border border-[#E5E9EC] text-[#111827]">
                        {aiTestResult.cot_trace}
                      </pre>
                    </div>
                  )}

                  {/* Fully Assembled Prompt (exact System -> User order sent to AI) */}
                  {(aiTestResult.system_prompt || aiTestResult.user_prompt) && (
                    <div className="border border-[#111827]/25 rounded-md overflow-hidden bg-[#FAFBFB]">
                      <div className="px-3.5 py-2.5 flex items-center justify-between gap-2">
                        <button
                          type="button"
                          onClick={() => setShowFullPrompt(!showFullPrompt)}
                          className="flex-1 text-left flex items-center gap-1.5 text-xs font-semibold text-[#111827]"
                        >
                          <Terminal className="w-3.5 h-3.5 text-[#6B7280]" />
                          {t('fullPromptTitle')} ({buildFullPrompt(aiTestResult).length.toLocaleString()} chars)
                        </button>
                        <button
                          type="button"
                          onClick={handleDownloadPrompt}
                          className="inline-flex items-center gap-1 px-2.5 py-1 rounded-md text-xs font-medium border border-[#E5E9EC] bg-white text-[#111827] hover:bg-[#EEF2F5] transition-colors"
                        >
                          <Download className="w-3.5 h-3.5" />
                          {t('downloadPrompt')}
                        </button>
                      </div>
                      {showFullPrompt && (
                        <pre className="p-3 text-xs font-mono overflow-auto max-h-96 bg-white text-[#111827] whitespace-pre-wrap border-t border-[#E9EDF1]">
                          {buildFullPrompt(aiTestResult)}
                        </pre>
                      )}
                    </div>
                  )}

                  {/* Collapsible White-Box Prompts & Raw Response */}
                  {aiTestResult.system_prompt && (
                    <div className="border border-[#E5E9EC] rounded-md overflow-hidden">
                      <button
                        type="button"
                        onClick={() => setShowRawSystemPrompt(!showRawSystemPrompt)}
                        className="w-full px-3.5 py-2.5 bg-[#FAFBFB] flex items-center justify-between text-xs font-medium text-[#111827] hover:bg-[#EEF2F5]"
                      >
                        <span className="flex items-center gap-1.5">
                          <FileText className="w-3.5 h-3.5 text-[#6B7280]" />
                          {t('systemPrompt')} ({aiTestResult.system_prompt.length.toLocaleString()} chars)
                        </span>
                        {showRawSystemPrompt ? <ChevronDown className="w-4 h-4 text-[#6B7280]" /> : <ChevronRight className="w-4 h-4 text-[#6B7280]" />}
                      </button>
                      {showRawSystemPrompt && (
                        <pre className="p-3 text-xs font-mono overflow-auto max-h-72 bg-white text-[#111827] whitespace-pre-wrap border-t border-[#E9EDF1]">
                          {aiTestResult.system_prompt}
                        </pre>
                      )}
                    </div>
                  )}

                  {aiTestResult.user_prompt && (
                    <div className="border border-[#E5E9EC] rounded-md overflow-hidden">
                      <button
                        type="button"
                        onClick={() => setShowRawUserPrompt(!showRawUserPrompt)}
                        className="w-full px-3.5 py-2.5 bg-[#FAFBFB] flex items-center justify-between text-xs font-medium text-[#111827] hover:bg-[#EEF2F5]"
                      >
                        <span className="flex items-center gap-1.5">
                          <Terminal className="w-3.5 h-3.5 text-[#6B7280]" />
                          {t('userPrompt')} ({aiTestResult.user_prompt.length.toLocaleString()} chars)
                        </span>
                        {showRawUserPrompt ? <ChevronDown className="w-4 h-4 text-[#6B7280]" /> : <ChevronRight className="w-4 h-4 text-[#6B7280]" />}
                      </button>
                      {showRawUserPrompt && (
                        <pre className="p-3 text-xs font-mono overflow-auto max-h-72 bg-white text-[#111827] whitespace-pre-wrap border-t border-[#E9EDF1]">
                          {aiTestResult.user_prompt}
                        </pre>
                      )}
                    </div>
                  )}

                  {aiTestResult.ai_response && (
                    <div className="border border-[#E5E9EC] rounded-md overflow-hidden">
                      <button
                        type="button"
                        onClick={() => setShowRawOutput(!showRawOutput)}
                        className="w-full px-3.5 py-2.5 bg-[#FAFBFB] flex items-center justify-between text-xs font-medium text-[#111827] hover:bg-[#EEF2F5]"
                      >
                        <span className="flex items-center gap-1.5">
                          <FileText className="w-3.5 h-3.5 text-[#6B7280]" />
                          {t('aiOutput')} ({aiTestResult.ai_response.length.toLocaleString()} chars)
                        </span>
                        {showRawOutput ? <ChevronDown className="w-4 h-4 text-[#6B7280]" /> : <ChevronRight className="w-4 h-4 text-[#6B7280]" />}
                      </button>
                      {showRawOutput && (
                        <pre className="p-3 text-xs font-mono overflow-auto max-h-72 bg-white text-[#111827] whitespace-pre-wrap border-t border-[#E9EDF1]">
                          {aiTestResult.ai_response}
                        </pre>
                      )}
                    </div>
                  )}
                </>
              ) : (
                <div className="flex flex-col items-center justify-center py-16 text-[#6B7280]">
                  <Play className="w-8 h-8 mb-2 text-[#9CA3AF]" />
                  <p className="text-xs">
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
    </div>
  )
}

export default StrategyStudioPage
