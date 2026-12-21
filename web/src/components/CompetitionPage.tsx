import { useState } from 'react'
import { Trophy } from 'lucide-react'
import useSWR from 'swr'
import { api } from '../lib/api'
import type { CompetitionData } from '../types'
import { ComparisonChart } from './ComparisonChart'
import { HeaderWaves } from './HeaderWaves'
import { TraderConfigViewModal } from './TraderConfigViewModal'
import { getTraderColor } from '../utils/traderColors'
import { useLanguage } from '../contexts/LanguageContext'
import { t, pickLang } from '../i18n/translations'
import { notify } from '../lib/notify'

export function CompetitionPage() {
  const { language } = useLanguage()
  const [selectedTrader, setSelectedTrader] = useState<any>(null)
  const [isModalOpen, setIsModalOpen] = useState(false)

  const { data: competition } = useSWR<CompetitionData>(
    'competition',
    api.getCompetition,
    {
      refreshInterval: 15000,
      revalidateOnFocus: false,
      dedupingInterval: 10000,
    }
  )

  const handleTraderClick = async (traderId: string) => {
    try {
      const traderConfig = await api.getTraderConfig(traderId)
      setSelectedTrader(traderConfig)
      setIsModalOpen(true)
    } catch (error) {
      console.error('Failed to fetch trader config:', error)
      notify.info(
        pickLang(language, {
          zh: '暂无权限查看该交易员的私有配置（仅可查看自己的交易员配置）',
          en: 'Configuration details are only available for your own traders',
          ja: 'ご自身のトレーダーの設定のみ閲覧できます',
          ko: '본인의 트레이더 설정만 확인할 수 있습니다',
        })
      )
    }
  }

  const closeModal = () => {
    setIsModalOpen(false)
    setSelectedTrader(null)
  }

  if (!competition) {
    return (
      <div className="min-h-screen bg-[#F4F6F8] text-[#111827] pb-14">
        <div className="max-w-[1600px] mx-auto px-4 md:px-6 pt-5 space-y-4 animate-pulse">
          <div className="bg-white border border-[#E5E9EC] rounded-lg p-6">
            <div className="h-5 w-48 bg-[#E9EDF1] rounded mb-2" />
            <div className="h-3 w-32 bg-[#EEF2F5] rounded" />
          </div>
          <div className="grid grid-cols-1 lg:grid-cols-2 gap-4">
            <div className="bg-white border border-[#E5E9EC] rounded-lg h-96" />
            <div className="bg-white border border-[#E5E9EC] rounded-lg h-96" />
          </div>
        </div>
      </div>
    )
  }

  if (!competition.traders || competition.traders.length === 0) {
    return (
      <div className="min-h-screen bg-[#F4F6F8] text-[#111827] pb-14">
        <div className="max-w-[1600px] mx-auto px-4 md:px-6 pt-5 space-y-4">
          <section className="bg-white border border-[#E5E9EC] rounded-lg px-5 py-4 flex items-center gap-3">
            <div className="w-9 h-9 rounded-md bg-[#FAFBFB] border border-[#E5E9EC] flex items-center justify-center text-[#111827]">
              <Trophy className="w-4 h-4" />
            </div>
            <div>
              <div className="flex items-center gap-2">
                <h1 className="text-base font-semibold text-[#111827]">
                  {t('aiCompetition', language)}
                </h1>
                <span className="font-mono text-xs tabular-nums bg-[#EEF2F5] text-[#6B7280] border border-[#E5E9EC] px-2 py-0.5 rounded">
                  0 {t('traders', language)}
                </span>
              </div>
              <p className="text-xs text-[#6B7280]">{t('liveBattle', language)}</p>
            </div>
          </section>

          <section className="bg-white border border-[#E5E9EC] rounded-lg p-16 text-center">
            <Trophy className="w-8 h-8 mx-auto mb-3 text-[#9CA3AF]" />
            <h3 className="text-sm font-semibold mb-1 text-[#111827]">
              {t('noTraders', language)}
            </h3>
            <p className="text-xs text-[#6B7280]">{t('createFirstTrader', language)}</p>
          </section>
        </div>
      </div>
    )
  }

  const sortedTraders = [...competition.traders].sort(
    (a, b) => b.total_pnl_pct - a.total_pnl_pct
  )
  const leader = sortedTraders[0]

  return (
    <div className="min-h-screen bg-[#F4F6F8] text-[#111827] pb-14">
      <div className="max-w-[1600px] mx-auto px-4 md:px-6 pt-5 space-y-4">
        {/* Header Bar */}
        <section className="relative overflow-hidden bg-[#FAFBFB] border border-[#E5E9EC] rounded-lg px-5 py-4 flex flex-col sm:flex-row sm:items-center justify-between gap-4">
          <HeaderWaves />
          <div className="relative z-10 flex items-center gap-3">
            <div className="w-9 h-9 rounded-md bg-[#FAFBFB] border border-[#E5E9EC] flex items-center justify-center text-[#111827]">
              <Trophy className="w-4 h-4" />
            </div>
            <div>
              <div className="flex items-center gap-2.5">
                <h1 className="text-base font-semibold text-[#111827]">
                  {t('aiCompetition', language)}
                </h1>
                <span className="font-mono text-xs tabular-nums bg-[#EEF2F5] text-[#6B7280] border border-[#E5E9EC] px-2 py-0.5 rounded">
                  {competition.count} {t('traders', language)}
                </span>
              </div>
              <p className="text-xs text-[#6B7280] mt-0.5">{t('liveBattle', language)}</p>
            </div>
          </div>

          <div className="relative z-10 sm:text-right font-mono tabular-nums">
            <div className="text-[11px] font-sans text-[#6B7280]">{t('leader', language)}</div>
            <div className="flex sm:justify-end items-baseline gap-2">
              <span className="text-sm font-sans font-semibold text-[#111827]">
                {leader?.trader_name}
              </span>
              <span
                className={`text-sm font-semibold ${
                  (leader?.total_pnl ?? 0) >= 0 ? 'text-[#15803D]' : 'text-[#B91C1C]'
                }`}
              >
                {(leader?.total_pnl ?? 0) >= 0 ? '+' : ''}
                {leader?.total_pnl_pct?.toFixed(2) || '0.00'}%
              </span>
            </div>
          </div>
        </section>

        {/* Chart + Leaderboard */}
        <div className="grid grid-cols-1 lg:grid-cols-12 gap-4 items-start">
          {/* Left: Comparison Chart */}
          <section className="lg:col-span-7 bg-white border border-[#E5E9EC] rounded-lg overflow-hidden">
            <div className="px-5 py-3 border-b border-[#E5E9EC] flex items-center justify-between">
              <h2 className="text-sm font-semibold text-[#111827]">
                {t('performanceComparison', language)}
              </h2>
              <span className="text-xs text-[#6B7280]">{t('realTimePnL', language)}</span>
            </div>
            <div className="p-5">
              <ComparisonChart traders={sortedTraders.slice(0, 10)} />
            </div>
          </section>

          {/* Right: Leaderboard */}
          <section className="lg:col-span-5 bg-white border border-[#E5E9EC] rounded-lg overflow-hidden">
            <div className="px-5 py-3 border-b border-[#E5E9EC] flex items-center justify-between">
              <h2 className="text-sm font-semibold text-[#111827]">
                {t('leaderboard', language)}
              </h2>
              <span className="inline-flex items-center gap-1.5 px-2 py-0.5 rounded text-[11px] font-mono bg-[#F0FDF4] text-[#15803D] border border-[#BBF7D0]">
                <span className="w-1.5 h-1.5 rounded-full bg-[#16A34A]" />
                {t('live', language)}
              </span>
            </div>

            <div className="divide-y divide-[#E9EDF1]">
              {sortedTraders.map((trader, index) => {
                const isLeader = index === 0
                const traderColor = getTraderColor(sortedTraders, trader.trader_id)
                const isPositive = (trader.total_pnl ?? 0) >= 0

                return (
                  <div
                    key={trader.trader_id}
                    onClick={() => void handleTraderClick(trader.trader_id)}
                    className={`px-5 py-3.5 transition-colors cursor-pointer hover:bg-[#FAFBFB] ${
                      isLeader ? 'bg-[#FAFBFB]/60' : ''
                    }`}
                  >
                    <div className="flex items-center justify-between gap-3">
                      <div className="flex items-center gap-3 min-w-0">
                        <div
                          className={`w-6 h-6 rounded flex items-center justify-center text-xs font-mono font-semibold shrink-0 ${
                            isLeader
                              ? 'bg-[#111827] text-white'
                              : 'bg-[#EEF2F5] text-[#6B7280] border border-[#E5E9EC]'
                          }`}
                        >
                          {index + 1}
                        </div>
                        <div className="min-w-0">
                          <div className="text-xs font-semibold text-[#111827] truncate">
                            {trader.trader_name}
                          </div>
                          <div className="text-[11px] font-mono flex items-center gap-1.5 text-[#6B7280]">
                            <span
                              className="w-1.5 h-1.5 rounded-full shrink-0"
                              style={{ background: traderColor }}
                            />
                            <span className="truncate">
                              {trader.ai_model.toUpperCase()} / {trader.exchange.toUpperCase()}
                            </span>
                          </div>
                        </div>
                      </div>

                      <div className="flex items-center gap-4 shrink-0 font-mono tabular-nums text-xs">
                        <div className="text-right hidden sm:block">
                          <div className="text-[10px] font-sans text-[#6B7280]">
                            {t('equity', language)}
                          </div>
                          <div className="font-medium text-[#111827]">
                            {trader.total_equity?.toFixed(2) || '0.00'}
                          </div>
                        </div>

                        <div className="text-right min-w-[82px]">
                          <div
                            className={`text-sm font-semibold ${
                              isPositive ? 'text-[#15803D]' : 'text-[#B91C1C]'
                            }`}
                          >
                            {isPositive ? '+' : ''}
                            {trader.total_pnl_pct?.toFixed(2) || '0.00'}%
                          </div>
                          <div className="text-[10px] text-[#6B7280]">
                            {isPositive ? '+' : ''}
                            {trader.total_pnl?.toFixed(2) || '0.00'}
                          </div>
                        </div>

                        <div className="text-right hidden md:block min-w-[44px]">
                          <div className="text-[10px] font-sans text-[#6B7280]">
                            {t('pos', language)}
                          </div>
                          <div className="text-[#111827]">{trader.position_count}</div>
                          <div className="text-[10px] text-[#6B7280]">
                            {trader.margin_used_pct.toFixed(1)}%
                          </div>
                        </div>

                        <span
                          className={`w-2 h-2 rounded-full shrink-0 ${
                            trader.is_running ? 'bg-[#16A34A]' : 'bg-[#D1D9DF]'
                          }`}
                          title={trader.is_running ? t('running', language) : t('stopped', language)}
                        />
                      </div>
                    </div>
                  </div>
                )
              })}
            </div>
          </section>
        </div>

        {/* Head-to-Head Stats */}
        {competition.traders.length === 2 && (
          <section className="bg-white border border-[#E5E9EC] rounded-lg overflow-hidden">
            <div className="px-5 py-3 border-b border-[#E5E9EC]">
              <h2 className="text-sm font-semibold text-[#111827]">
                {t('headToHead', language)}
              </h2>
            </div>
            <div className="grid grid-cols-1 sm:grid-cols-2 divide-y sm:divide-y-0 sm:divide-x divide-[#E9EDF1]">
              {sortedTraders.map((trader, index) => {
                const isWinning = index === 0
                const opponent = sortedTraders[1 - index]

                const hasValidData =
                  trader.total_pnl_pct != null &&
                  opponent.total_pnl_pct != null &&
                  !isNaN(trader.total_pnl_pct) &&
                  !isNaN(opponent.total_pnl_pct)

                const gap = hasValidData
                  ? trader.total_pnl_pct - opponent.total_pnl_pct
                  : NaN

                return (
                  <div
                    key={trader.trader_id}
                    className={`p-5 text-center ${isWinning ? 'bg-[#FAFBFB]/60' : ''}`}
                  >
                    <div className="text-sm font-semibold text-[#111827] mb-1.5 flex items-center justify-center gap-2">
                      <span
                        className="w-2 h-2 rounded-full"
                        style={{ backgroundColor: getTraderColor(sortedTraders, trader.trader_id) }}
                      />
                      <span>{trader.trader_name}</span>
                    </div>
                    <div
                      className={`text-2xl font-mono tabular-nums font-semibold mb-1 ${
                        (trader.total_pnl ?? 0) >= 0 ? 'text-[#15803D]' : 'text-[#B91C1C]'
                      }`}
                    >
                      {trader.total_pnl_pct != null && !isNaN(trader.total_pnl_pct)
                        ? `${trader.total_pnl_pct >= 0 ? '+' : ''}${trader.total_pnl_pct.toFixed(2)}%`
                        : '—'}
                    </div>
                    {hasValidData && isWinning && gap > 0 && (
                      <div className="text-xs font-medium text-[#15803D]">
                        {t('leadingBy', language, { gap: gap.toFixed(2) })}
                      </div>
                    )}
                    {hasValidData && !isWinning && gap < 0 && (
                      <div className="text-xs font-medium text-[#B91C1C]">
                        {t('behindBy', language, { gap: Math.abs(gap).toFixed(2) })}
                      </div>
                    )}
                    {!hasValidData && <div className="text-xs text-[#6B7280]">—</div>}
                  </div>
                )
              })}
            </div>
          </section>
        )}

        <TraderConfigViewModal
          isOpen={isModalOpen}
          onClose={closeModal}
          traderData={selectedTrader}
        />
      </div>
    </div>
  )
}
