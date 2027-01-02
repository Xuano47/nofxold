import { useState, useRef, useEffect } from 'react'
import { Coffee, Globe, ChevronDown } from 'lucide-react'
import { pickLang, t, type Language } from '../i18n/translations'
import type { TraderInfo } from '../types'
import type { WorkspacePage } from './WorkspaceSidebar'
import { CoffeeModal } from './CoffeeModal'

const LANG_OPTIONS: { code: Language; short: string; label: string }[] = [
  { code: 'zh', short: 'ZH', label: '中文' },
  { code: 'en', short: 'EN', label: 'English' },
  { code: 'ja', short: 'JA', label: '日本語' },
  { code: 'ko', short: 'KO', label: '한국어' },
]

interface WorkspaceTopbarProps {
  currentPage: WorkspacePage
  language: Language
  onLanguageChange: (lang: Language) => void
  traders?: TraderInfo[]
  onPageChange: (page: WorkspacePage) => void
}

export function WorkspaceTopbar({
  currentPage,
  language,
  onLanguageChange,
  traders = [],
  onPageChange,
}: WorkspaceTopbarProps) {
  const [langOpen, setLangOpen] = useState(false)
  const [coffeeOpen, setCoffeeOpen] = useState(false)
  const langRef = useRef<HTMLDivElement>(null)

  useEffect(() => {
    function handleOutside(e: MouseEvent) {
      if (langRef.current && !langRef.current.contains(e.target as Node)) {
        setLangOpen(false)
      }
    }
    function handleKey(e: KeyboardEvent) {
      if (e.key === 'Escape') {
        setLangOpen(false)
      }
    }
    document.addEventListener('mousedown', handleOutside)
    window.addEventListener('keydown', handleKey)
    return () => {
      document.removeEventListener('mousedown', handleOutside)
      window.removeEventListener('keydown', handleKey)
    }
  }, [])

  const runningCount = traders.filter((tr) => tr.is_running).length
  const currentLangShort =
    LANG_OPTIONS.find((l) => l.code === language)?.short || 'ZH'

  const pageMeta: Record<
    WorkspacePage,
    { title: string; subtitle: string }
  > = {
    trader: {
      title: pickLang(language, {
        zh: '自动交易工作台',
        en: 'Auto Trading',
        ja: '自動取引',
        ko: '자동 거래',
      }),
      subtitle: pickLang(language, {
        zh: '实时权益、持仓与执行状态',
        en: 'Live equity, positions & execution state',
        ja: 'リアルタイム資産・建玉・実行状況',
        ko: '실시간 자산, 포지션 및 실행 상태',
      }),
    },
    inbox: {
      title: pickLang(language, {
        zh: '信号收件箱',
        en: 'Inbox',
        ja: '受信トレイ',
        ko: '인박스',
      }),
      subtitle: pickLang(language, {
        zh: '所有交易员与盯盘 AI 的决策报告流',
        en: 'Async decision & watch-AI report stream',
        ja: '全トレーダーと監視AIの判断レポート',
        ko: '모든 트레이더 및 모니터링 AI 리포트',
      }),
    },
    strategy: {
      title: t('strategyNav', language),
      subtitle: pickLang(language, {
        zh: '币池、指标、提示词与风控模板',
        en: 'Coin sources, indicators, prompts & risk rules',
        ja: '銘柄・指標・プロンプト・リスク管理',
        ko: '코인 소스, 지표, 프롬프트 및 리스크 규칙',
      }),
    },
    traders: {
      title: t('configNav', language),
      subtitle: pickLang(language, {
        zh: '管理交易所、AI 模型、电报与交易员实例',
        en: 'Manage exchanges, models, Telegram & traders',
        ja: '取引所・モデル・Telegram・トレーダー管理',
        ko: '거래소, 모델, 텔레그램 및 트레이더 관리',
      }),
    },
    competition: {
      title: t('realtimeNav', language),
      subtitle: pickLang(language, {
        zh: '多账户收益对比排行榜',
        en: 'Live multi-trader performance leaderboard',
        ja: 'ライブ損益ランキング',
        ko: '실시간 수익률 리더보드',
      }),
    },
    login: { title: 'Login', subtitle: '' },
    register: { title: 'Register', subtitle: '' },
  }

  const meta = pageMeta[currentPage]

  return (
    <>
      <header className="hidden lg:flex h-12 shrink-0 sticky top-0 z-30 bg-white/95 backdrop-blur-sm border-b border-[#E5E9EC] px-6 items-center justify-between gap-4">
        <div className="flex items-center gap-3 min-w-0">
          <h1 className="text-sm font-semibold text-[#111827] truncate">
            {meta.title}
          </h1>
          <span className="text-[#E5E9EC]">/</span>
          <span className="text-xs text-[#6B7280] truncate">{meta.subtitle}</span>
        </div>

        <div className="flex items-center gap-2 shrink-0">
          {traders.length > 0 && (
            <button
              type="button"
              onClick={() => onPageChange('traders')}
              className="inline-flex items-center gap-1.5 px-2.5 py-1 rounded-md text-[11px] font-mono tabular-nums bg-[#FAFBFB] border border-[#E5E9EC] text-[#6B7280] hover:text-[#111827] hover:border-[#D1D9DF] transition-colors shadow-none hover:shadow-none hover:transform-none"
            >
              <span
                className={`w-1.5 h-1.5 rounded-full ${
                  runningCount > 0 ? 'bg-[#15803D]' : 'bg-[#9CA3AF]'
                }`}
              />
              <span>
                {runningCount}{' '}
                {pickLang(language, {
                  zh: '运行中',
                  en: 'running',
                  ja: '稼働中',
                  ko: '실행중',
                })}
              </span>
            </button>
          )}

          <button
            type="button"
            onClick={() => setCoffeeOpen(true)}
            title={pickLang(language, {
              zh: '请作者喝咖啡',
              en: 'Buy Me a Coffee',
              ja: 'コーヒーを奢る',
              ko: '커피 후원',
            })}
            className="inline-flex items-center gap-1.5 px-2.5 py-1 rounded-md text-xs font-semibold text-amber-800 bg-gradient-to-r from-amber-50 to-orange-50 border border-amber-300/80 hover:from-amber-100 hover:to-orange-100 transition-colors shadow-none hover:shadow-none hover:transform-none"
          >
            <Coffee className="w-3.5 h-3.5 text-amber-600 shrink-0" />
            <span>
              {pickLang(language, {
                zh: '请作者喝咖啡',
                en: 'Coffee',
                ja: 'コーヒー',
                ko: '커피 후원',
              })}
            </span>
          </button>

          <div className="relative" ref={langRef}>
            <button
              type="button"
              onClick={() => setLangOpen((v) => !v)}
              className="inline-flex items-center gap-1.5 px-2.5 py-1 rounded-md text-xs font-mono font-medium bg-[#FAFBFB] border border-[#E5E9EC] text-[#6B7280] hover:text-[#111827] hover:border-[#D1D9DF] transition-colors shadow-none hover:shadow-none hover:transform-none"
            >
              <Globe className="w-3.5 h-3.5 shrink-0" />
              <span>{currentLangShort}</span>
              <ChevronDown className="w-3 h-3" />
            </button>

            {langOpen && (
              <div className="absolute right-0 top-full mt-1.5 min-w-[132px] rounded-lg shadow-lg overflow-hidden z-50 bg-white border border-[#E5E9EC] py-1">
                {LANG_OPTIONS.map((opt) => (
                  <button
                    key={opt.code}
                    type="button"
                    onClick={() => {
                      onLanguageChange(opt.code)
                      setLangOpen(false)
                    }}
                    className={`w-full flex items-center justify-between px-3 py-1.5 text-xs transition-colors shadow-none hover:shadow-none hover:transform-none ${
                      language === opt.code
                        ? 'bg-[#F0F3F6] text-[#111827] font-semibold'
                        : 'text-[#6B7280] hover:bg-[#FAFBFB] hover:text-[#111827]'
                    }`}
                  >
                    <span>{opt.label}</span>
                    <span className="font-mono text-[10px] text-[#6B7280]">
                      {opt.short}
                    </span>
                  </button>
                ))}
              </div>
            )}
          </div>
        </div>
      </header>

      <CoffeeModal
        isOpen={coffeeOpen}
        onClose={() => setCoffeeOpen(false)}
        language={language}
      />
    </>
  )
}
