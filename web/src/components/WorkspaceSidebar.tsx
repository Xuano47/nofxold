import { useState, useRef, useEffect } from 'react'
import {
  Activity,
  Inbox,
  Sliders,
  Bot,
  Trophy,
  PanelLeftClose,
  PanelLeftOpen,
  Menu,
  X,
  Coffee,
  Globe,
  LogOut,
  ChevronDown,
  Eye,
} from 'lucide-react'
import { t, pickLang, type Language } from '../i18n/translations'
import type { TraderInfo } from '../types'
import { CoffeeModal } from './CoffeeModal'

export type WorkspacePage =
  | 'competition'
  | 'traders'
  | 'trader'
  | 'inbox'
  | 'strategy'
  | 'login'
  | 'register'

interface WorkspaceSidebarProps {
  currentPage: WorkspacePage
  language: Language
  onLanguageChange: (lang: Language) => void
  user: { email: string }
  onLogout: () => void
  onPageChange: (page: WorkspacePage) => void
  traders?: TraderInfo[]
  selectedTraderId?: string
  inboxTraderFilter?: string
  onTraderSelect: (traderId: string) => void
  inboxCount?: number
  collapsed: boolean
  onToggleCollapse: () => void
}

const LANG_OPTIONS: { code: Language; short: string; label: string }[] = [
  { code: 'zh', short: 'ZH', label: '中文' },
  { code: 'en', short: 'EN', label: 'English' },
  { code: 'ja', short: 'JA', label: '日本語' },
  { code: 'ko', short: 'KO', label: '한국어' },
]

export function WorkspaceSidebar({
  currentPage,
  language,
  onLanguageChange,
  user,
  onLogout,
  onPageChange,
  traders = [],
  selectedTraderId,
  inboxTraderFilter = 'all',
  onTraderSelect,
  inboxCount,
  collapsed,
  onToggleCollapse,
}: WorkspaceSidebarProps) {
  const [mobileOpen, setMobileOpen] = useState(false)
  const [mobileLangOpen, setMobileLangOpen] = useState(false)
  const [userOpen, setUserOpen] = useState(false)
  const [coffeeOpen, setCoffeeOpen] = useState(false)
  const mobileLangRef = useRef<HTMLDivElement>(null)
  const userRef = useRef<HTMLDivElement>(null)

  useEffect(() => {
    function handleOutside(e: MouseEvent) {
      if (
        mobileLangRef.current &&
        !mobileLangRef.current.contains(e.target as Node)
      ) {
        setMobileLangOpen(false)
      }
      if (userRef.current && !userRef.current.contains(e.target as Node)) {
        setUserOpen(false)
      }
    }
    function handleKey(e: KeyboardEvent) {
      if (e.key === 'Escape') {
        setMobileLangOpen(false)
        setUserOpen(false)
        setMobileOpen(false)
      }
    }
    document.addEventListener('mousedown', handleOutside)
    window.addEventListener('keydown', handleKey)
    return () => {
      document.removeEventListener('mousedown', handleOutside)
      window.removeEventListener('keydown', handleKey)
    }
  }, [])

  const workspaceItems: {
    page: WorkspacePage
    label: string
    icon: typeof Activity
    badge?: number
  }[] = [
    {
      page: 'trader',
      label: pickLang(language, {
        zh: '自动交易',
        en: 'Auto Trading',
        ja: '自動取引',
        ko: '자동 거래',
      }),
      icon: Activity,
    },
    {
      page: 'inbox',
      label: pickLang(language, {
        zh: '信号收件箱',
        en: 'Inbox',
        ja: '受信トレイ',
        ko: '인박스',
      }),
      icon: Inbox,
      badge: inboxCount && inboxCount > 0 ? inboxCount : undefined,
    },
  ]

  const studioItems: {
    page: WorkspacePage
    label: string
    icon: typeof Activity
  }[] = [
    {
      page: 'strategy',
      label: t('strategyNav', language),
      icon: Sliders,
    },
    {
      page: 'traders',
      label: t('configNav', language),
      icon: Bot,
    },
    {
      page: 'competition',
      label: t('realtimeNav', language),
      icon: Trophy,
    },
  ]

  const runningCount = traders.filter((tr) => tr.is_running).length
  const currentLangShort =
    LANG_OPTIONS.find((l) => l.code === language)?.short || 'ZH'

  const handleNavigate = (page: WorkspacePage) => {
    onPageChange(page)
    setMobileOpen(false)
  }

  const handleTraderJump = (traderId: string) => {
    onTraderSelect(traderId)
    if (currentPage !== 'trader' && currentPage !== 'inbox') {
      onPageChange('trader')
    }
    setMobileOpen(false)
  }

  const renderNavSection = (
    title: string,
    items: {
      page: WorkspacePage
      label: string
      icon: typeof Activity
      badge?: number
    }[],
    isCollapsed: boolean
  ) => (
    <div className="space-y-1">
      {!isCollapsed && (
        <div className="px-3 pb-1 text-xs font-bold uppercase tracking-wider text-[#6B7280]">
          {title}
        </div>
      )}
      {items.map((item) => {
        const Icon = item.icon
        const isActive = currentPage === item.page
        return (
          <button
            key={item.page}
            type="button"
            title={isCollapsed ? item.label : undefined}
            onClick={() => handleNavigate(item.page)}
            className={`w-full flex items-center ${
              isCollapsed ? 'justify-center px-2' : 'justify-between px-3'
            } py-2 rounded-md text-sm font-medium transition-colors shadow-none hover:shadow-none hover:transform-none ${
              isActive
                ? 'bg-[#F0F3F6] text-[#111827] font-semibold'
                : 'text-[#6B7280] hover:bg-[#FAFBFB] hover:text-[#111827]'
            }`}
          >
            <span className={`flex items-center ${isCollapsed ? '' : 'gap-2.5'} min-w-0`}>
              <Icon
                className={`w-4 h-4 shrink-0 ${
                  isActive ? 'text-[#111827]' : 'text-[#6B7280]'
                }`}
              />
              {!isCollapsed && <span className="truncate">{item.label}</span>}
            </span>
            {!isCollapsed && item.badge !== undefined && (
              <span className="ml-2 px-1.5 py-0.5 rounded text-[11px] font-mono tabular-nums font-semibold bg-[#111827] text-white leading-none">
                {item.badge > 99 ? '99+' : item.badge}
              </span>
            )}
          </button>
        )
      })}
    </div>
  )

  const renderSidebarBody = (isCollapsed: boolean) => (
    <div className="flex flex-col h-full bg-white">
      {/* Brand header */}
      <div
        className={`h-14 lg:h-12 shrink-0 flex items-center ${
          isCollapsed ? 'justify-center px-2' : 'justify-between px-4'
        } border-b border-[#E5E9EC]`}
      >
        {!isCollapsed ? (
          <button
            type="button"
            onClick={() => handleNavigate('trader')}
            className="flex items-center gap-2 min-w-0 hover:opacity-75 transition-opacity shadow-none hover:shadow-none hover:transform-none"
          >
            <div className="w-6 h-6 rounded-md bg-[#111827] text-white flex items-center justify-center text-xs font-bold font-mono shrink-0">
              B
            </div>
            <span className="text-[15px] font-semibold tracking-tight text-[#111827] truncate">
              Bunny Trade
            </span>
          </button>
        ) : (
          <button
            type="button"
            onClick={onToggleCollapse}
            title="Expand sidebar"
            className="w-8 h-8 rounded-md bg-[#111827] text-white flex items-center justify-center text-xs font-bold font-mono hover:opacity-90 transition-opacity shadow-none hover:shadow-none hover:transform-none"
          >
            B
          </button>
        )}
        {!isCollapsed && (
          <button
            type="button"
            onClick={onToggleCollapse}
            title={pickLang(language, {
              zh: '收起侧边栏',
              en: 'Collapse sidebar',
              ja: 'サイドバーを折りたたむ',
              ko: '사이드바 접기',
            })}
            className="hidden lg:inline-flex p-1.5 rounded-md text-[#6B7280] hover:text-[#111827] hover:bg-[#F4F6F8] transition-colors shadow-none hover:shadow-none hover:transform-none"
          >
            <PanelLeftClose className="w-4 h-4" />
          </button>
        )}
      </div>

      {/* Main Nav */}
      <div className="flex-1 overflow-y-auto px-2.5 py-4 space-y-6">
        {isCollapsed && (
          <div className="hidden lg:flex justify-center">
            <button
              type="button"
              onClick={onToggleCollapse}
              title={pickLang(language, {
                zh: '展开侧边栏',
                en: 'Expand sidebar',
                ja: 'サイドバーを展開',
                ko: '사이드바 펼치기',
              })}
              className="p-2 rounded-md text-[#6B7280] hover:text-[#111827] hover:bg-[#F4F6F8] transition-colors shadow-none hover:shadow-none hover:transform-none"
            >
              <PanelLeftOpen className="w-4 h-4" />
            </button>
          </div>
        )}

        {renderNavSection(
          pickLang(language, {
            zh: '工作台',
            en: 'Workspace',
            ja: 'ワークスペース',
            ko: '워크스페이스',
          }),
          workspaceItems,
          isCollapsed
        )}

        {renderNavSection(
          pickLang(language, {
            zh: '策略与系统',
            en: 'Studio & System',
            ja: 'スタジオ・設定',
            ko: '스튜디오 및 시스템',
          }),
          studioItems,
          isCollapsed
        )}

        {/* Active Traders Quick Switcher */}
        {!isCollapsed && traders.length > 0 && (
          <div className="space-y-1 pt-2 border-t border-[#E5E9EC]">
            <div className="px-3 pb-1 flex items-center justify-between">
              <span className="text-xs font-bold uppercase tracking-wider text-[#6B7280]">
                {pickLang(language, {
                  zh: '交易员',
                  en: 'Traders',
                  ja: 'トレーダー',
                  ko: '트레이더',
                })}
              </span>
              <span className="text-[11px] font-mono tabular-nums text-[#6B7280]">
                {runningCount}/{traders.length}
              </span>
            </div>
            <div className="space-y-0.5 max-h-56 overflow-y-auto pr-0.5">
              {traders.map((tr) => {
                const isSelected =
                  currentPage === 'inbox'
                    ? inboxTraderFilter === tr.trader_id
                    : currentPage === 'trader' && selectedTraderId === tr.trader_id
                return (
                  <button
                    key={tr.trader_id}
                    type="button"
                    onClick={() => handleTraderJump(tr.trader_id)}
                    className={`w-full flex items-center justify-between gap-2 px-3 py-1.5 rounded-md text-xs transition-colors shadow-none hover:shadow-none hover:transform-none ${
                      isSelected
                        ? 'bg-[#F0F3F6] text-[#111827] font-semibold'
                        : 'text-[#6B7280] hover:bg-[#FAFBFB] hover:text-[#111827]'
                    }`}
                  >
                    <span className="flex items-center gap-2 min-w-0">
                      <span
                        className={`w-1.5 h-1.5 rounded-full shrink-0 ${
                          tr.is_running ? 'bg-[#15803D]' : 'bg-[#9CA3AF]'
                        }`}
                      />
                      <span className="truncate">{tr.trader_name}</span>
                    </span>
                    {tr.is_advisory && (
                      <span
                        className="inline-flex items-center gap-0.5 px-1 py-0.5 rounded text-[10px] font-mono bg-[#EEF2F5] text-[#6B7280] shrink-0"
                        title={pickLang(language, {
                          zh: '盯盘 AI（只读）',
                          en: 'Advisory Watch AI',
                          ja: '監視 AI（読取専用）',
                          ko: '모니터링 AI',
                        })}
                      >
                        <Eye className="w-2.5 h-2.5" />
                      </span>
                    )}
                  </button>
                )
              })}
            </div>
          </div>
        )}
      </div>

      {/* Footer Utilities */}
      <div className="shrink-0 border-t border-[#E5E9EC] p-2.5 bg-[#FAFBFB]/60">
        {/* User Menu */}
        <div className="relative" ref={userRef}>
          <button
            type="button"
            onClick={() => setUserOpen((v) => !v)}
            className={`w-full flex items-center ${
              isCollapsed ? 'justify-center px-1.5' : 'justify-between px-2.5'
            } py-1.5 rounded-md bg-white border border-[#E5E9EC] hover:border-[#D1D9DF] text-[#111827] transition-colors shadow-none hover:shadow-none hover:transform-none`}
          >
            <span className="flex items-center gap-2 min-w-0">
              <div className="w-5 h-5 rounded-full flex items-center justify-center text-[11px] font-mono font-semibold bg-[#111827] text-white shrink-0">
                {user.email[0].toUpperCase()}
              </div>
              {!isCollapsed && (
                <span className="text-xs font-medium text-[#111827] truncate">
                  {user.email}
                </span>
              )}
            </span>
            {!isCollapsed && <ChevronDown className="w-3.5 h-3.5 text-[#6B7280] shrink-0" />}
          </button>

          {userOpen && (
            <div
              className={`absolute ${
                isCollapsed ? 'left-full bottom-0 ml-2 w-52' : 'left-0 bottom-full mb-1.5 w-full'
              } rounded-lg shadow-lg overflow-hidden z-50 bg-white border border-[#E5E9EC]`}
            >
              <div className="px-3.5 py-2.5 border-b border-[#E9EDF1]">
                <div className="text-[11px] text-[#6B7280]">
                  {t('loggedInAs', language)}
                </div>
                <div className="text-xs font-medium text-[#111827] truncate mt-0.5">
                  {user.email}
                </div>
              </div>
              <button
                type="button"
                onClick={() => {
                  onLogout()
                  setUserOpen(false)
                }}
                className="w-full px-3.5 py-2 text-xs font-medium transition-colors flex items-center justify-center gap-1.5 text-[#6B7280] hover:bg-[#FEF2F2] hover:text-[#B91C1C] shadow-none hover:shadow-none hover:transform-none"
              >
                <LogOut className="w-3.5 h-3.5" />
                {t('exitLogin', language)}
              </button>
            </div>
          )}
        </div>
      </div>

      <CoffeeModal
        isOpen={coffeeOpen}
        onClose={() => setCoffeeOpen(false)}
        language={language}
      />
    </div>
  )

  return (
    <>
      {/* Desktop Sticky Sidebar */}
      <aside
        className={`hidden lg:flex flex-col shrink-0 h-screen sticky top-0 border-r border-[#E5E9EC] bg-white z-40 transition-[width] duration-200 ${
          collapsed ? 'w-[64px]' : 'w-60'
        }`}
      >
        {renderSidebarBody(collapsed)}
      </aside>

      {/* Mobile Top Bar */}
      <header className="lg:hidden fixed top-0 inset-x-0 h-14 z-40 bg-white/95 backdrop-blur-sm border-b border-[#E5E9EC] flex items-center justify-between px-4">
        <div className="flex items-center gap-2.5">
          <button
            type="button"
            onClick={() => setMobileOpen(true)}
            className="p-1.5 -ml-1.5 rounded-md text-[#6B7280] hover:text-[#111827] hover:bg-[#F4F6F8] shadow-none hover:shadow-none hover:transform-none"
            aria-label="Open menu"
          >
            <Menu className="w-5 h-5" />
          </button>
          <span className="text-[15px] font-semibold tracking-tight text-[#111827]">
            Bunny Trade
          </span>
        </div>
        <div className="flex items-center gap-1.5">
          <button
            type="button"
            onClick={() => setCoffeeOpen(true)}
            title={pickLang(language, {
              zh: '请作者喝咖啡',
              en: 'Buy Me a Coffee',
              ja: 'コーヒーを奢る',
              ko: '커피 후원',
            })}
            className="p-1.5 rounded-md text-amber-600 hover:bg-amber-50 shadow-none hover:shadow-none hover:transform-none"
            aria-label="Coffee"
          >
            <Coffee className="w-4 h-4" />
          </button>

          <div className="relative" ref={mobileLangRef}>
            <button
              type="button"
              onClick={() => setMobileLangOpen((v) => !v)}
              className="inline-flex items-center gap-1 px-1.5 py-1 rounded-md text-[11px] font-mono font-medium text-[#6B7280] hover:text-[#111827] hover:bg-[#F4F6F8] shadow-none hover:shadow-none hover:transform-none"
              aria-label="Language"
            >
              <Globe className="w-3.5 h-3.5" />
              <span>{currentLangShort}</span>
            </button>

            {mobileLangOpen && (
              <div className="absolute right-0 top-full mt-1.5 min-w-[128px] rounded-lg shadow-lg overflow-hidden z-50 bg-white border border-[#E5E9EC] py-1">
                {LANG_OPTIONS.map((opt) => (
                  <button
                    key={opt.code}
                    type="button"
                    onClick={() => {
                      onLanguageChange(opt.code)
                      setMobileLangOpen(false)
                    }}
                    className={`w-full flex items-center justify-between px-3 py-1.5 text-xs transition-colors shadow-none hover:shadow-none hover:transform-none ${
                      language === opt.code
                        ? 'bg-[#F0F3F6] text-[#111827] font-semibold'
                        : 'text-[#6B7280] hover:bg-[#FAFBFB] hover:text-[#111827]'
                    }`}
                  >
                    <span>{opt.label}</span>
                    <span className="font-mono text-[10px] text-[#6B7280]">{opt.short}</span>
                  </button>
                ))}
              </div>
            )}
          </div>

          <button
            type="button"
            onClick={() => handleNavigate('inbox')}
            className="relative p-1.5 rounded-md text-[#6B7280] hover:text-[#111827] hover:bg-[#F4F6F8] shadow-none hover:shadow-none hover:transform-none"
            aria-label="Inbox"
          >
            <Inbox className="w-4 h-4" />
            {inboxCount !== undefined && inboxCount > 0 && (
              <span className="w-2 h-2 rounded-full bg-[#B91C1C] absolute top-1 right-1" />
            )}
          </button>
        </div>
      </header>

      {/* Mobile Slide-Over Drawer */}
      {mobileOpen && (
        <div className="lg:hidden fixed inset-0 z-50 flex">
          <div
            className="fixed inset-0 bg-[#111827]/25 backdrop-blur-[1px]"
            onClick={() => setMobileOpen(false)}
          />
          <div className="relative w-72 max-w-[85vw] h-full bg-white border-r border-[#E5E9EC] shadow-xl flex flex-col">
            <button
              type="button"
              onClick={() => setMobileOpen(false)}
              className="absolute top-3.5 right-3.5 p-1.5 rounded-md text-[#6B7280] hover:text-[#111827] hover:bg-[#F4F6F8] z-10 shadow-none hover:shadow-none hover:transform-none"
              aria-label="Close menu"
            >
              <X className="w-4 h-4" />
            </button>
            {renderSidebarBody(false)}
          </div>
        </div>
      )}
    </>
  )
}
