import { useMemo, useState } from 'react'
import {
  Inbox,
  Search,
  RefreshCw,
  Eye,
  AlertCircle,
  ArrowUpRight,
  Bot,
  Activity,
  CheckCheck,
} from 'lucide-react'
import { DecisionCard } from '../components/DecisionCard'
import { pickLang, getDateLocale, type Language } from '../i18n/translations'
import type { InboxItem } from '../hooks/useInboxFeed'
import type { TraderInfo } from '../types'

type FilterKind = 'actionable' | 'advisory' | 'errors' | 'all'

interface InboxPageProps {
  traders?: TraderInfo[]
  language: Language
  items: InboxItem[]
  isLoading: boolean
  isValidating: boolean
  unreadCount: number
  isUnread: (item: InboxItem) => boolean
  onMarkItemRead: (itemId: string) => void
  onMarkAllRead: () => void
  onRefresh: () => void
  traderFilter: string
  onTraderFilterChange: (traderId: string) => void
  onOpenTraderDashboard: (traderId: string) => void
  onNavigateToTraders: () => void
}

const ACTION_BADGE_MAP: Record<string, string> = {
  open_long: 'bg-[#F0FDF4] text-[#15803D] border-[#BBF7D0]',
  add_long: 'bg-[#F0FDF4] text-[#15803D] border-[#BBF7D0]',
  open_short: 'bg-[#FEF2F2] text-[#B91C1C] border-[#FECACA]',
  add_short: 'bg-[#FEF2F2] text-[#B91C1C] border-[#FECACA]',
  reduce_long: 'bg-[#EEF2F5] text-[#111827] border-[#D1D9DF]',
  reduce_short: 'bg-[#EEF2F5] text-[#111827] border-[#D1D9DF]',
  close_long: 'bg-[#EEF2F5] text-[#111827] border-[#D1D9DF]',
  close_short: 'bg-[#EEF2F5] text-[#111827] border-[#D1D9DF]',
  update_stop_loss: 'bg-[#FEFCE8] text-[#A16207] border-[#FEF08A]',
  hold: 'bg-[#FAFBFB] text-[#6B7280] border-[#E5E9EC]',
  wait: 'bg-[#FAFBFB] text-[#6B7280] border-[#E5E9EC]',
}

function shortActionLabel(action: string): string {
  switch (action) {
    case 'open_long':
      return 'LONG'
    case 'add_long':
      return 'ADD L'
    case 'open_short':
      return 'SHORT'
    case 'add_short':
      return 'ADD S'
    case 'reduce_long':
    case 'reduce_short':
      return 'REDUCE'
    case 'close_long':
    case 'close_short':
      return 'CLOSE'
    case 'update_stop_loss':
      return 'SL/TP'
    case 'hold':
      return 'HOLD'
    default:
      return 'WAIT'
  }
}

function formatShortTime(ts: string, language: Language): string {
  const date = new Date(ts)
  if (Number.isNaN(date.getTime())) return '-'
  const diffSec = Math.floor((Date.now() - date.getTime()) / 1000)
  if (diffSec >= 0 && diffSec < 60) {
    return pickLang(language, {
      zh: '刚刚',
      en: 'just now',
      ja: 'たった今',
      ko: '방금',
    })
  }
  if (diffSec >= 60 && diffSec < 3600) {
    const mins = Math.floor(diffSec / 60)
    return `${mins}m`
  }
  if (diffSec >= 3600 && diffSec < 86400) {
    const hrs = Math.floor(diffSec / 3600)
    return `${hrs}h`
  }
  return date.toLocaleDateString(getDateLocale(language), {
    month: '2-digit',
    day: '2-digit',
  })
}

export function InboxPage({
  traders = [],
  language,
  items,
  isLoading,
  isValidating,
  unreadCount,
  isUnread,
  onMarkItemRead,
  onMarkAllRead,
  onRefresh,
  traderFilter,
  onTraderFilterChange,
  onOpenTraderDashboard,
  onNavigateToTraders,
}: InboxPageProps) {
  const [kindFilter, setKindFilter] = useState<FilterKind>('actionable')
  const [symbolQuery, setSymbolQuery] = useState<string>('')
  const [selectedItemId, setSelectedItemId] = useState<string | null>(null)

  const counts = useMemo(() => {
    const base =
      traderFilter === 'all'
        ? items
        : items.filter((item) => item.trader.trader_id === traderFilter)
    return {
      actionable: base.filter((i) => i.isSignal || i.hasError).length,
      advisory: base.filter((i) => i.isAdvisorySignal).length,
      errors: base.filter((i) => i.hasError).length,
      all: base.length,
    }
  }, [items, traderFilter])

  const filteredItems = useMemo(() => {
    const q = symbolQuery.trim().toUpperCase()
    return items.filter((item) => {
      if (traderFilter !== 'all' && item.trader.trader_id !== traderFilter) {
        return false
      }
      if (kindFilter === 'actionable' && !item.isSignal && !item.hasError) {
        return false
      }
      if (kindFilter === 'advisory' && !item.isAdvisorySignal) return false
      if (kindFilter === 'errors' && !item.hasError) return false
      if (q) {
        const hitSymbol = item.symbols.some((s) => s.includes(q))
        const hitName = item.trader.trader_name.toUpperCase().includes(q)
        const hitReasoning = item.summaryPreview.toUpperCase().includes(q)
        if (!hitSymbol && !hitName && !hitReasoning) return false
      }
      return true
    })
  }, [items, traderFilter, kindFilter, symbolQuery])

  const selectedItem = useMemo(() => {
    if (filteredItems.length === 0) return null
    return (
      filteredItems.find((item) => item.id === selectedItemId) || filteredItems[0]
    )
  }, [filteredItems, selectedItemId])

  const handleSelectItem = (item: InboxItem) => {
    setSelectedItemId(item.id)
    if (isUnread(item)) {
      onMarkItemRead(item.id)
    }
  }

  if (traders.length === 0) {
    return (
      <div className="max-w-[1600px] mx-auto px-4 md:px-6 pt-6 pb-14">
        <div className="bg-white border border-[#E5E9EC] rounded-lg p-14 text-center max-w-lg mx-auto">
          <div className="w-10 h-10 rounded-full bg-[#EEF2F5] border border-[#E5E9EC] flex items-center justify-center mx-auto mb-3">
            <Bot className="w-5 h-5 text-[#6B7280]" />
          </div>
          <h2 className="text-base font-semibold text-[#111827] mb-1">
            {pickLang(language, {
              zh: '还没有可接收信号的交易员',
              en: 'No traders yet',
              ja: 'トレーダーがありません',
              ko: '트레이더가 없습니다',
            })}
          </h2>
          <p className="text-xs text-[#6B7280] mb-5">
            {pickLang(language, {
              zh: '创建自动交易员或盯盘 AI 后，每次决策与异常报告都会汇总到这里。',
              en: 'Create an auto trader or advisory Watch AI to collect reports here.',
              ja: 'トレーダーを作成すると、判断レポートがここに集約されます。',
              ko: '트레이더를 생성하면 판단 리포트가 여기에 모입니다.',
            })}
          </p>
          <button
            type="button"
            onClick={onNavigateToTraders}
            className="px-4 py-2 rounded-md text-xs font-medium bg-[#111827] text-white hover:bg-black transition-colors"
          >
            {pickLang(language, {
              zh: '前往配置交易员',
              en: 'Configure Traders',
              ja: 'トレーダーを設定',
              ko: '트레이더 설정',
            })}
          </button>
        </div>
      </div>
    )
  }

  const filterTabs: { id: FilterKind; label: string; count: number }[] = [
    {
      id: 'actionable',
      label: pickLang(language, {
        zh: '信号与异常',
        en: 'Signals',
        ja: 'シグナル',
        ko: '시그널',
      }),
      count: counts.actionable,
    },
    {
      id: 'advisory',
      label: pickLang(language, {
        zh: '盯盘建议',
        en: 'Advisory',
        ja: '監視提案',
        ko: '제안',
      }),
      count: counts.advisory,
    },
    {
      id: 'errors',
      label: pickLang(language, {
        zh: '异常',
        en: 'Errors',
        ja: 'エラー',
        ko: '오류',
      }),
      count: counts.errors,
    },
    {
      id: 'all',
      label: pickLang(language, {
        zh: '全部含观望',
        en: 'All',
        ja: 'すべて',
        ko: '전체',
      }),
      count: counts.all,
    },
  ]

  return (
    <div className="max-w-[1600px] mx-auto px-4 md:px-6 pt-5 pb-14 space-y-4">
      {/* Filter Toolbar */}
      <section className="bg-white border border-[#E5E9EC] rounded-lg px-4 py-3 space-y-3">
        <div className="flex flex-wrap items-center justify-between gap-3">
          <div className="flex flex-wrap items-center gap-1.5">
            {filterTabs.map((tab) => {
              const active = kindFilter === tab.id
              return (
                <button
                  key={tab.id}
                  type="button"
                  onClick={() => setKindFilter(tab.id)}
                  className={`inline-flex items-center gap-1.5 px-2.5 py-1.5 rounded-md text-xs font-medium transition-colors shadow-none hover:shadow-none hover:transform-none ${
                    active
                      ? 'bg-[#111827] text-white'
                      : 'bg-[#F4F6F8] text-[#6B7280] hover:text-[#111827] border border-[#E5E9EC]'
                  }`}
                >
                  <span>{tab.label}</span>
                  <span
                    className={`font-mono tabular-nums text-[11px] ${
                      active ? 'text-white/80' : 'text-[#9CA3AF]'
                    }`}
                  >
                    {tab.count}
                  </span>
                </button>
              )
            })}
          </div>

          <div className="flex items-center gap-2 w-full sm:w-auto">
            <div className="relative flex-1 sm:w-56">
              <Search className="w-3.5 h-3.5 text-[#9CA3AF] absolute left-2.5 top-1/2 -translate-y-1/2" />
              <input
                type="text"
                value={symbolQuery}
                onChange={(e) => setSymbolQuery(e.target.value)}
                placeholder={pickLang(language, {
                  zh: '搜币种 / 交易员 / 理由',
                  en: 'Filter symbol / trader',
                  ja: '銘柄・トレーダー検索',
                  ko: '심볼 / 트레이더 검색',
                })}
                className="w-full pl-8 pr-3 py-1.5 text-xs rounded-md bg-[#FAFBFB] border border-[#E5E9EC] text-[#111827] placeholder:text-[#9CA3AF] focus:bg-white"
              />
            </div>

            {unreadCount > 0 && (
              <button
                type="button"
                onClick={onMarkAllRead}
                className="inline-flex items-center gap-1 px-2.5 py-1.5 rounded-md text-xs font-medium bg-[#FAFBFB] border border-[#E5E9EC] text-[#111827] hover:bg-white hover:border-[#D1D9DF] transition-colors shrink-0 shadow-none hover:shadow-none hover:transform-none"
                title={pickLang(language, {
                  zh: '清空所有未读红点',
                  en: 'Mark all unread alerts as read',
                  ja: 'すべて既読にする',
                  ko: '모두 읽음으로 표시',
                })}
              >
                <CheckCheck className="w-3.5 h-3.5 text-[#6B7280]" />
                <span className="hidden sm:inline">
                  {pickLang(language, {
                    zh: '全部已读',
                    en: 'Mark all read',
                    ja: 'すべて既読',
                    ko: '모두 읽음',
                  })}
                </span>
              </button>
            )}

            <button
              type="button"
              onClick={onRefresh}
              disabled={isValidating}
              className="p-1.5 rounded-md bg-[#FAFBFB] border border-[#E5E9EC] text-[#6B7280] hover:text-[#111827] hover:bg-white transition-colors shrink-0 shadow-none hover:shadow-none hover:transform-none"
              title={pickLang(language, {
                zh: '刷新收件箱',
                en: 'Refresh inbox',
                ja: '更新',
                ko: '새로고침',
              })}
            >
              <RefreshCw className={`w-3.5 h-3.5 ${isValidating ? 'animate-spin' : ''}`} />
            </button>
          </div>
        </div>

        {/* Trader filter chips */}
        {traders.length > 1 && (
          <div className="flex items-center gap-1.5 flex-wrap pt-2 border-t border-[#F0F3F6]">
            <button
              type="button"
              onClick={() => onTraderFilterChange('all')}
              className={`px-2 py-0.5 rounded text-[11px] font-medium transition-colors shadow-none hover:shadow-none hover:transform-none ${
                traderFilter === 'all'
                  ? 'bg-[#EEF2F5] text-[#111827] font-semibold'
                  : 'text-[#6B7280] hover:text-[#111827]'
              }`}
            >
              {pickLang(language, {
                zh: '全部交易员',
                en: 'All traders',
                ja: '全トレーダー',
                ko: '전체 트레이더',
              })}
            </button>
            {traders.map((tr) => {
              const active = traderFilter === tr.trader_id
              return (
                <button
                  key={tr.trader_id}
                  type="button"
                  onClick={() =>
                    onTraderFilterChange(active ? 'all' : tr.trader_id)
                  }
                  className={`inline-flex items-center gap-1.5 px-2 py-0.5 rounded text-[11px] font-medium transition-colors shadow-none hover:shadow-none hover:transform-none ${
                    active
                      ? 'bg-[#EEF2F5] text-[#111827] font-semibold'
                      : 'text-[#6B7280] hover:text-[#111827]'
                  }`}
                >
                  <span
                    className={`w-1.5 h-1.5 rounded-full ${
                      tr.is_running ? 'bg-[#15803D]' : 'bg-[#9CA3AF]'
                    }`}
                  />
                  <span>{tr.trader_name}</span>
                  {tr.is_advisory && <Eye className="w-2.5 h-2.5 text-[#6B7280]" />}
                </button>
              )
            })}
          </div>
        )}
      </section>

      {/* Master-Detail Split */}
      {isLoading ? (
        <div className="grid grid-cols-1 lg:grid-cols-12 gap-4">
          <div className="lg:col-span-5 bg-white border border-[#E5E9EC] rounded-lg h-[480px] animate-pulse" />
          <div className="lg:col-span-7 bg-white border border-[#E5E9EC] rounded-lg h-[480px] animate-pulse" />
        </div>
      ) : filteredItems.length === 0 ? (
        <div className="bg-white border border-[#E5E9EC] rounded-lg p-14 text-center">
          <Inbox className="w-7 h-7 mx-auto mb-2.5 text-[#9CA3AF]" />
          <p className="text-sm font-semibold text-[#111827]">
            {kindFilter === 'actionable' && !symbolQuery
              ? pickLang(language, {
                  zh: '暂时没有新的动作信号或异常',
                  en: 'No active signals or errors yet',
                  ja: '新しいシグナル・エラーはありません',
                  ko: '새로운 시그널이나 오류가 없습니다',
                })
              : pickLang(language, {
                  zh: '当前筛选下没有报告',
                  en: 'No reports match this filter',
                  ja: '該当するレポートはありません',
                  ko: '조건에 맞는 리포트가 없습니다',
                })}
          </p>
          <p className="text-xs text-[#6B7280] mt-1">
            {pickLang(language, {
              zh: '观望（WAIT / HOLD）周期默认已折叠，有新动作或异常时会自动置顶提醒。',
              en: 'Idle WAIT/HOLD cycles are tucked away by default; new signals and errors appear here.',
              ja: '待機サイクルは折りたたまれています。新しいシグナルやエラーがここに表示されます。',
              ko: '관망 사이클은 기본으로 숨겨져 있으며 새 시그널과 오류가 여기에 표시됩니다.',
            })}
          </p>
          {kindFilter !== 'all' && counts.all > 0 && !symbolQuery && (
            <button
              type="button"
              onClick={() => setKindFilter('all')}
              className="mt-4 inline-flex items-center gap-1.5 px-3 py-1.5 rounded-md text-xs font-medium bg-[#FAFBFB] border border-[#E5E9EC] text-[#111827] hover:bg-white hover:border-[#D1D9DF] transition-colors shadow-none hover:shadow-none hover:transform-none"
            >
              {pickLang(language, {
                zh: `查看全部（含 ${counts.all} 条观望记录）`,
                en: `Show all (${counts.all} including idle)`,
                ja: `すべて表示（${counts.all} 件）`,
                ko: `전체 보기 (${counts.all}건)`,
              })}
            </button>
          )}
        </div>
      ) : (
        <div className="grid grid-cols-1 lg:grid-cols-12 gap-4 items-start">
          {/* Left Report Stream */}
          <section className="lg:col-span-5 bg-white border border-[#E5E9EC] rounded-lg overflow-hidden">
            <div className="px-4 py-2.5 border-b border-[#E5E9EC] flex items-center justify-between bg-[#FAFBFB]">
              <span className="text-xs font-semibold text-[#111827]">
                {pickLang(language, {
                  zh: '报告流',
                  en: 'Stream',
                  ja: 'ストリーム',
                  ko: '스트림',
                })}
              </span>
              <span className="text-[11px] font-mono tabular-nums text-[#6B7280]">
                {filteredItems.length}
              </span>
            </div>
            <div className="divide-y divide-[#F0F3F6] max-h-[calc(100vh-220px)] overflow-y-auto">
              {filteredItems.map((item) => {
                const isSelected = selectedItem?.id === item.id
                const unread = isUnread(item)
                const actions = item.decision.decisions || []
                const visibleActions = actions.slice(0, 3)
                const extraCount = actions.length - visibleActions.length

                return (
                  <button
                    key={item.id}
                    type="button"
                    onClick={() => handleSelectItem(item)}
                    className={`w-full text-left px-4 py-3 transition-colors shadow-none hover:shadow-none hover:transform-none ${
                      isSelected
                        ? 'bg-[#F4F6F8] border-l-2 border-l-[#111827]'
                        : unread
                          ? 'bg-[#FAFBFB] hover:bg-[#F4F6F8] border-l-2 border-l-[#6B7280]'
                          : 'bg-white hover:bg-[#FAFBFB] border-l-2 border-l-transparent'
                    }`}
                  >
                    <div className="flex items-center justify-between gap-2">
                      <div className="flex items-center gap-1.5 min-w-0">
                        <span
                          className={`w-1.5 h-1.5 rounded-full shrink-0 ${
                            item.hasError
                              ? 'bg-[#B91C1C]'
                              : item.isSignal
                                ? 'bg-[#15803D]'
                                : 'bg-[#9CA3AF]'
                          }`}
                        />
                        <span
                          className={`text-xs truncate ${
                            unread
                              ? 'font-bold text-[#111827]'
                              : 'font-semibold text-[#111827]'
                          }`}
                        >
                          {item.trader.trader_name}
                        </span>
                        <span className="text-[11px] font-mono tabular-nums text-[#9CA3AF] shrink-0">
                          #{item.decision.cycle_number}
                        </span>
                        {item.trader.is_advisory && (
                          <Eye className="w-3 h-3 text-[#6B7280] shrink-0" />
                        )}
                        {unread && (
                          <span className="px-1 py-0.5 rounded text-[9px] font-mono font-semibold uppercase tracking-wide bg-[#111827] text-white leading-none shrink-0">
                            NEW
                          </span>
                        )}
                      </div>
                      <span className="text-[11px] font-mono tabular-nums text-[#6B7280] shrink-0">
                        {formatShortTime(item.decision.timestamp, language)}
                      </span>
                    </div>

                    {/* Action Badges */}
                    <div className="flex items-center gap-1.5 flex-wrap mt-2">
                      {item.hasError && (
                        <span className="inline-flex items-center gap-1 px-1.5 py-0.5 rounded text-[10px] font-mono font-semibold border bg-[#FEF2F2] text-[#B91C1C] border-[#FECACA]">
                          <AlertCircle className="w-2.5 h-2.5" />
                          ERR
                        </span>
                      )}
                      {visibleActions.map((act, idx) => (
                        <span
                          key={`${act.symbol}-${idx}`}
                          className={`inline-flex items-center gap-1 px-1.5 py-0.5 rounded text-[10px] font-mono font-semibold border ${
                            ACTION_BADGE_MAP[act.action] || ACTION_BADGE_MAP.wait
                          }`}
                        >
                          {act.symbol && (
                            <span className="text-[#111827]">
                              {act.symbol.replace('USDT', '')}
                            </span>
                          )}
                          <span>{shortActionLabel(act.action)}</span>
                        </span>
                      ))}
                      {extraCount > 0 && (
                        <span className="text-[10px] font-mono text-[#6B7280]">
                          +{extraCount}
                        </span>
                      )}
                    </div>

                    {/* One-line reasoning preview */}
                    {item.summaryPreview && (
                      <p className="mt-1.5 text-xs text-[#6B7280] line-clamp-1">
                        {item.summaryPreview}
                      </p>
                    )}
                  </button>
                )
              })}
            </div>
          </section>

          {/* Right Detail Inspector */}
          <section className="lg:col-span-7 bg-white border border-[#E5E9EC] rounded-lg overflow-hidden lg:sticky lg:top-[64px] lg:max-h-[calc(100vh-84px)] flex flex-col">
            {selectedItem && (
              <>
                <div className="shrink-0 px-5 py-3 border-b border-[#E5E9EC] bg-[#FAFBFB] flex items-center justify-between gap-3 flex-wrap">
                  <div className="flex items-center gap-2 min-w-0">
                    <Activity className="w-3.5 h-3.5 text-[#111827] shrink-0" />
                    <span className="text-sm font-semibold text-[#111827] truncate">
                      {selectedItem.trader.trader_name}
                    </span>
                    {selectedItem.trader.is_advisory && (
                      <span className="px-1.5 py-0.5 rounded text-[10px] font-medium bg-[#EEF2F5] text-[#6B7280] border border-[#E5E9EC]">
                        {pickLang(language, {
                          zh: '盯盘 AI',
                          en: 'Watch AI',
                          ja: '監視 AI',
                          ko: '모니터링 AI',
                        })}
                      </span>
                    )}
                  </div>
                  <button
                    type="button"
                    onClick={() => onOpenTraderDashboard(selectedItem.trader.trader_id)}
                    className="inline-flex items-center gap-1 px-2.5 py-1 rounded-md text-xs font-medium bg-white border border-[#E5E9EC] text-[#111827] hover:border-[#D1D9DF] transition-colors shadow-none hover:shadow-none hover:transform-none"
                  >
                    <span>
                      {pickLang(language, {
                        zh: '打开交易台',
                        en: 'Open Dashboard',
                        ja: 'ダッシュボード',
                        ko: '대시보드 열기',
                      })}
                    </span>
                    <ArrowUpRight className="w-3.5 h-3.5" />
                  </button>
                </div>

                <div className="flex-1 overflow-y-auto">
                  <DecisionCard
                    decision={selectedItem.decision}
                    language={language}
                    isAdvisory={selectedItem.trader.is_advisory}
                  />
                </div>
              </>
            )}
          </section>
        </div>
      )}
    </div>
  )
}
