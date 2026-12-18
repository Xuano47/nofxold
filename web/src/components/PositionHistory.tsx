import { useState, useEffect, useMemo } from 'react'
import useSWR from 'swr'
import { History } from 'lucide-react'
import { api } from '../lib/api'
import { useLanguage } from '../contexts/LanguageContext'
import { t, pickLang, getDateLocale, type Language } from '../i18n/translations'
import { MetricTooltip } from './MetricTooltip'
import { formatPrice, formatQuantity } from '../utils/format'
import type {
  HistoricalPosition,
  PositionHistoryResponse,
  SymbolStats,
  DirectionStats,
} from '../types'

interface PositionHistoryProps {
  traderId: string
  view?: 'all' | 'trades' | 'analytics'
  embedded?: boolean
}

function formatNumber(value: number, decimals: number = 2): string {
  if (Math.abs(value) >= 1000000) {
    return (value / 1000000).toFixed(2) + 'M'
  }
  if (Math.abs(value) >= 1000) {
    return (value / 1000).toFixed(2) + 'K'
  }
  return value.toFixed(decimals)
}

function formatDuration(minutes: number): string {
  if (!minutes || minutes <= 0) return '-'
  if (minutes < 60) return `${minutes.toFixed(0)}m`
  if (minutes < 1440) return `${(minutes / 60).toFixed(1)}h`
  return `${(minutes / 1440).toFixed(1)}d`
}

function formatDate(dateStr: string, language: Language | string): string {
  if (!dateStr) return '-'
  const date = new Date(dateStr)
  if (isNaN(date.getTime())) return '-'
  return date.toLocaleDateString(getDateLocale(language), {
    month: '2-digit',
    day: '2-digit',
    hour: '2-digit',
    minute: '2-digit',
    hour12: false,
  })
}

function MetricCell({
  title,
  value,
  suffix,
  colorClass = 'text-[#111111]',
  subtitle,
  metricKey,
  language = 'en',
}: {
  title: string
  value: string | number
  suffix?: string
  colorClass?: string
  subtitle?: string
  metricKey?: string
  language?: string
}) {
  return (
    <div className="p-3.5 border-r border-b border-[#ECECE8] bg-white">
      <div className="flex items-center gap-1.5 mb-1.5">
        <span className="text-[11px] font-medium text-[#737373] truncate">{title}</span>
        {metricKey && <MetricTooltip metricKey={metricKey} language={language} size={12} />}
      </div>
      <div className="flex items-baseline gap-1 font-mono tabular-nums">
        <span className={`text-lg font-semibold ${colorClass}`}>{value}</span>
        {suffix && <span className="text-xs text-[#737373]">{suffix}</span>}
      </div>
      {subtitle && (
        <div className="text-[11px] text-[#737373] mt-1 font-mono tabular-nums truncate">
          {subtitle}
        </div>
      )}
    </div>
  )
}

function SymbolStatsRow({ stat }: { stat: SymbolStats }) {
  const netPnl = stat.net_pnl !== undefined ? stat.net_pnl : (stat.total_pnl || 0) - (stat.total_fee || 0)
  const winRate = stat.win_rate || 0
  const pnlColorClass = netPnl >= 0 ? 'text-[#15803D]' : 'text-[#B91C1C]'
  const winRateColorClass =
    winRate >= 60 ? 'text-[#15803D]' : winRate >= 40 ? 'text-[#111111]' : 'text-[#B91C1C]'

  return (
    <div className="flex items-center justify-between px-4 py-2.5 border-b border-[#ECECE8] last:border-b-0 hover:bg-[#FAFAF9] transition-colors">
      <div className="flex items-center gap-3">
        <span className="font-mono font-semibold text-xs text-[#111111]">
          {(stat.symbol || '').replace('USDT', '')}
        </span>
        <span className="text-[11px] font-mono tabular-nums text-[#737373]">
          {stat.total_trades || 0} trades
        </span>
      </div>
      <div className="flex items-center gap-6 font-mono tabular-nums text-xs">
        <div className="text-right">
          <span className="text-[10px] text-[#8A8A86] mr-2 uppercase">WR</span>
          <span className={`font-semibold ${winRateColorClass}`}>{winRate.toFixed(1)}%</span>
        </div>
        <div className="text-right min-w-[78px]">
          <span className={`font-semibold ${pnlColorClass}`}>
            {netPnl >= 0 ? '+' : ''}
            {formatNumber(netPnl)}
          </span>
        </div>
      </div>
    </div>
  )
}

function DirectionStatsCard({ stat, language }: { stat: DirectionStats; language: Language }) {
  const isLong = (stat.side || '').toLowerCase() === 'long'
  const sideBadgeClass = isLong
    ? 'bg-[#F0FDF4] text-[#15803D] border-[#BBF7D0]'
    : 'bg-[#FEF2F2] text-[#B91C1C] border-[#FECACA]'
  const netPnl = stat.net_pnl !== undefined ? stat.net_pnl : (stat.total_pnl || 0) - (stat.total_fee || 0)
  const winRate = stat.win_rate || 0
  const tradeCount = stat.trade_count || 0
  const avgPnl = stat.avg_pnl || 0

  return (
    <div className="rounded-md border border-[#E5E5E2] bg-[#FAFAF9]/60 p-4">
      <div className="flex items-center justify-between mb-3">
        <span className={`px-2 py-0.5 rounded text-[11px] font-mono font-semibold uppercase border ${sideBadgeClass}`}>
          {stat.side || 'Unknown'}
        </span>
        <span className="text-[11px] font-mono tabular-nums text-[#737373]">
          {tradeCount} {t('positionHistory.trades', language)}
        </span>
      </div>
      <div className="grid grid-cols-3 gap-4 font-mono tabular-nums">
        <div>
          <div className="text-[11px] text-[#737373] mb-0.5">{t('positionHistory.winRate', language)}</div>
          <div
            className={`text-sm font-semibold ${
              winRate >= 60 ? 'text-[#15803D]' : winRate >= 40 ? 'text-[#111111]' : 'text-[#B91C1C]'
            }`}
          >
            {winRate.toFixed(1)}%
          </div>
        </div>
        <div>
          <div className="text-[11px] text-[#737373] mb-0.5">{t('positionHistory.netPnL', language)}</div>
          <div className={`text-sm font-semibold ${netPnl >= 0 ? 'text-[#15803D]' : 'text-[#B91C1C]'}`}>
            {netPnl >= 0 ? '+' : ''}
            {formatNumber(netPnl)}
          </div>
        </div>
        <div>
          <div className="text-[11px] text-[#737373] mb-0.5">{t('positionHistory.avgPnL', language)}</div>
          <div className={`text-sm font-semibold ${avgPnl >= 0 ? 'text-[#15803D]' : 'text-[#B91C1C]'}`}>
            {avgPnl >= 0 ? '+' : ''}
            {formatNumber(avgPnl)}
          </div>
        </div>
      </div>
    </div>
  )
}

function PositionRow({ position, language }: { position: HistoricalPosition; language: Language }) {
  const side = position.side || ''
  const isLong = side.toUpperCase() === 'LONG'
  const realizedPnl = position.realized_pnl || 0
  const fee = position.fee || 0
  const netPnl = realizedPnl - fee
  const isNetProfitable = netPnl >= 0

  const sideBadgeClass = isLong
    ? 'bg-[#F0FDF4] text-[#15803D] border-[#BBF7D0]'
    : 'bg-[#FEF2F2] text-[#B91C1C] border-[#FECACA]'

  const entryTime = position.entry_time ? new Date(position.entry_time).getTime() : 0
  const exitTime = position.exit_time ? new Date(position.exit_time).getTime() : 0
  const holdingMinutes = entryTime && exitTime && exitTime > entryTime ? (exitTime - entryTime) / 60000 : 0

  const entryPrice = position.entry_price || 0
  const exitPrice = position.exit_price || 0
  let pnlPct = 0
  if (entryPrice > 0) {
    pnlPct = isLong
      ? ((exitPrice - entryPrice) / entryPrice) * 100
      : ((entryPrice - exitPrice) / entryPrice) * 100
  }

  const displayQty = position.entry_quantity || position.quantity || 0

  return (
    <tr className="border-b border-[#ECECE8] last:border-b-0 hover:bg-[#FAFAF9] transition-colors font-mono tabular-nums text-xs">
      <td className="py-2.5 px-4 whitespace-nowrap">
        <div className="flex items-center gap-2">
          <span className="font-semibold text-[#111111]">
            {(position.symbol || '').replace('USDT', '')}
          </span>
          <span className={`px-1.5 py-0.5 rounded text-[10px] font-semibold uppercase border ${sideBadgeClass}`}>
            {side}
          </span>
        </div>
      </td>
      <td className="py-2.5 px-3 text-right text-[#262626] whitespace-nowrap">
        {formatPrice(entryPrice)}
      </td>
      <td className="py-2.5 px-3 text-right text-[#262626] whitespace-nowrap">
        {formatPrice(exitPrice)}
      </td>
      <td className="py-2.5 px-3 text-right text-[#737373] whitespace-nowrap">
        {formatQuantity(displayQty)}
      </td>
      <td className="py-2.5 px-3 text-right text-[#262626] whitespace-nowrap">
        {formatNumber(entryPrice * displayQty)}
      </td>
      <td className="py-2.5 px-3 text-right whitespace-nowrap">
        <div className={`font-semibold ${isNetProfitable ? 'text-[#15803D]' : 'text-[#B91C1C]'}`}>
          {isNetProfitable ? '+' : ''}
          {formatNumber(netPnl)}
        </div>
        <div className="text-[10px] text-[#737373]">
          {pnlPct >= 0 ? '+' : ''}
          {pnlPct.toFixed(2)}% ({t('positionHistory.gross', language)} {realizedPnl >= 0 ? '+' : ''}
          {formatNumber(realizedPnl)})
        </div>
      </td>
      <td className="py-2.5 px-3 text-right text-[#737373] whitespace-nowrap">
        -{(fee < 0.01 && fee > 0) ? fee.toFixed(4) : fee.toFixed(2)}
      </td>
      <td className="py-2.5 px-3 text-center text-[#737373] whitespace-nowrap">
        {formatDuration(holdingMinutes)}
      </td>
      <td className="py-2.5 px-4 text-right text-[11px] text-[#737373] whitespace-nowrap">
        {formatDate(position.exit_time, language)}
      </td>
    </tr>
  )
}

export function PositionHistory({
  traderId,
  view = 'all',
  embedded = false,
}: PositionHistoryProps) {
  const { language } = useLanguage()

  const [pageSize, setPageSize] = useState<number>(20)
  const [currentPage, setCurrentPage] = useState<number>(1)
  const [filterSymbol, setFilterSymbol] = useState<string>('all')
  const [filterSide, setFilterSide] = useState<string>('all')
  const [sortBy, setSortBy] = useState<'time' | 'pnl' | 'pnl_pct'>('time')
  const [sortOrder, setSortOrder] = useState<'asc' | 'desc'>('desc')

  useEffect(() => {
    setCurrentPage(1)
    setFilterSymbol('all')
    setFilterSide('all')
  }, [traderId])

  const { data, error: swrError, isLoading } = useSWR<PositionHistoryResponse>(
    traderId ? ['position-history', traderId, pageSize] : null,
    () => api.getPositionHistory(traderId, Math.max(200, pageSize * 5)),
    {
      refreshInterval: 30000,
      revalidateOnFocus: false,
      dedupingInterval: 10000,
    }
  )

  const positions = data?.positions || []
  const stats = data?.stats || null
  const symbolStats = data?.symbol_stats || []
  const directionStats = data?.direction_stats || []
  const loading = isLoading && !data
  const error = swrError
    ? swrError instanceof Error
      ? swrError.message
      : 'Failed to load history'
    : null

  const uniqueSymbols = useMemo(() => {
    const symbols = new Set(positions.map((p) => p.symbol))
    return Array.from(symbols).sort()
  }, [positions])

  const filteredAndSortedPositions = useMemo(() => {
    let result = [...positions]

    if (filterSymbol !== 'all') {
      result = result.filter((p) => p.symbol === filterSymbol)
    }
    if (filterSide !== 'all') {
      result = result.filter(
        (p) => (p.side || '').toUpperCase() === filterSide.toUpperCase()
      )
    }

    result.sort((a, b) => {
      let comparison = 0
      switch (sortBy) {
        case 'time':
          comparison =
            new Date(a.exit_time || 0).getTime() - new Date(b.exit_time || 0).getTime()
          break
        case 'pnl': {
          const aNet = (a.realized_pnl || 0) - (a.fee || 0)
          const bNet = (b.realized_pnl || 0) - (b.fee || 0)
          comparison = aNet - bNet
          break
        }
        case 'pnl_pct': {
          const calcPct = (p: HistoricalPosition) => {
            const entry = p.entry_price || 0
            if (entry <= 0) return 0
            const exit = p.exit_price || 0
            return (p.side || '').toUpperCase() === 'LONG'
              ? ((exit - entry) / entry) * 100
              : ((entry - exit) / entry) * 100
          }
          comparison = calcPct(a) - calcPct(b)
          break
        }
      }
      return sortOrder === 'desc' ? -comparison : comparison
    })

    return result
  }, [positions, filterSymbol, filterSide, sortBy, sortOrder])

  const totalFilteredCount = filteredAndSortedPositions.length
  const totalPages = Math.ceil(totalFilteredCount / pageSize)

  useEffect(() => {
    setCurrentPage(1)
  }, [filterSymbol, filterSide, sortBy, sortOrder, pageSize])

  const paginatedPositions = useMemo(() => {
    const startIndex = (currentPage - 1) * pageSize
    return filteredAndSortedPositions.slice(startIndex, startIndex + pageSize)
  }, [filteredAndSortedPositions, currentPage, pageSize])

  const profitLossRatio = useMemo(() => {
    if (!stats) return 0
    const avgWin = stats.avg_win || 0
    const avgLoss = stats.avg_loss || 0
    if (avgLoss === 0) return avgWin > 0 ? Infinity : 0
    return avgWin / avgLoss
  }, [stats])

  if (loading) {
    return (
      <div className="p-8 space-y-3 animate-pulse">
        <div className="h-4 w-40 bg-[#ECECE8] rounded" />
        <div className="h-24 w-full bg-[#F5F5F3] rounded" />
        <div className="h-40 w-full bg-[#F5F5F3] rounded" />
      </div>
    )
  }

  if (error) {
    return (
      <div className="p-5">
        <div className="rounded-md p-4 bg-[#FEF2F2] border border-[#FECACA] text-xs text-[#B91C1C] text-center">
          {error}
        </div>
      </div>
    )
  }

  if (positions.length === 0) {
    return (
      <div className={embedded ? 'py-16 px-6 text-center' : 'rounded-lg border border-[#E5E5E2] bg-white p-12 text-center'}>
        <History className="w-6 h-6 text-[#A3A3A0] mx-auto mb-2.5" />
        <div className="text-sm font-medium text-[#111111]">
          {t('positionHistory.noHistory', language)}
        </div>
        <div className="text-xs text-[#737373] mt-1">
          {t('positionHistory.noHistoryDesc', language)}
        </div>
      </div>
    )
  }

  const netPnlTotal = stats
    ? (stats.net_pnl !== undefined ? stats.net_pnl : (stats.total_pnl || 0) - (stats.total_fee || 0))
    : 0

  const filteredNet = filteredAndSortedPositions.reduce(
    (sum, p) => sum + ((p.realized_pnl || 0) - (p.fee || 0)),
    0
  )
  const filteredGross = filteredAndSortedPositions.reduce(
    (sum, p) => sum + (p.realized_pnl || 0),
    0
  )
  const filteredFee = filteredAndSortedPositions.reduce(
    (sum, p) => sum + (p.fee || 0),
    0
  )

  const showAnalytics = view === 'all' || view === 'analytics'
  const showTrades = view === 'all' || view === 'trades'

  return (
    <div className={embedded ? '' : 'space-y-5'}>
      {/* Analytics Section */}
      {showAnalytics && (
        <div className={embedded ? 'p-5 space-y-5' : 'space-y-5'}>
          {stats && (
            <div className="border border-[#E5E5E2] rounded-md overflow-hidden bg-white">
              <div className="grid grid-cols-2 sm:grid-cols-3 lg:grid-cols-5 -mr-px -mb-px">
                <MetricCell
                  title={t('positionHistory.totalTrades', language)}
                  value={stats.total_trades || 0}
                  subtitle={t('positionHistory.winLoss', language, {
                    win: stats.win_trades || 0,
                    loss: stats.loss_trades || 0,
                  })}
                  language={language}
                />
                <MetricCell
                  title={t('positionHistory.winRate', language)}
                  value={(stats.win_rate || 0).toFixed(1)}
                  suffix="%"
                  colorClass={
                    (stats.win_rate || 0) >= 60
                      ? 'text-[#15803D]'
                      : (stats.win_rate || 0) >= 40
                        ? 'text-[#111111]'
                        : 'text-[#B91C1C]'
                  }
                  subtitle={t('positionHistory.winRateDesc', language)}
                  metricKey="win_rate"
                  language={language}
                />
                <MetricCell
                  title={t('positionHistory.netPnL', language)}
                  value={(netPnlTotal >= 0 ? '+' : '') + formatNumber(netPnlTotal)}
                  colorClass={netPnlTotal >= 0 ? 'text-[#15803D]' : 'text-[#B91C1C]'}
                  subtitle={`${t('positionHistory.gross', language)}: ${(stats.total_pnl || 0) >= 0 ? '+' : ''}${formatNumber(stats.total_pnl || 0)} | ${t('positionHistory.fee', language)}: -${formatNumber(stats.total_fee || 0)}`}
                  metricKey="total_return"
                  language={language}
                />
                <MetricCell
                  title={t('positionHistory.profitFactor', language)}
                  value={(stats.profit_factor || 0).toFixed(2)}
                  colorClass={
                    (stats.profit_factor || 0) >= 1.5
                      ? 'text-[#15803D]'
                      : (stats.profit_factor || 0) >= 1
                        ? 'text-[#111111]'
                        : 'text-[#B91C1C]'
                  }
                  subtitle={t('positionHistory.profitFactorDesc', language)}
                  metricKey="profit_factor"
                  language={language}
                />
                <MetricCell
                  title={t('positionHistory.plRatio', language)}
                  value={profitLossRatio === Infinity ? '∞' : profitLossRatio.toFixed(2)}
                  colorClass={
                    profitLossRatio >= 1.5
                      ? 'text-[#15803D]'
                      : profitLossRatio >= 1
                        ? 'text-[#111111]'
                        : 'text-[#B91C1C]'
                  }
                  subtitle={t('positionHistory.plRatioDesc', language)}
                  metricKey="expectancy"
                  language={language}
                />
                <MetricCell
                  title={t('positionHistory.sharpeRatio', language)}
                  value={(stats.sharpe_ratio || 0).toFixed(2)}
                  colorClass={
                    (stats.sharpe_ratio || 0) >= 1
                      ? 'text-[#15803D]'
                      : (stats.sharpe_ratio || 0) >= 0
                        ? 'text-[#111111]'
                        : 'text-[#B91C1C]'
                  }
                  subtitle={t('positionHistory.sharpeRatioDesc', language)}
                  metricKey="sharpe_ratio"
                  language={language}
                />
                <MetricCell
                  title={t('positionHistory.maxDrawdown', language)}
                  value={(stats.max_drawdown_pct || 0).toFixed(1)}
                  suffix="%"
                  colorClass={
                    (stats.max_drawdown_pct || 0) <= 10
                      ? 'text-[#15803D]'
                      : (stats.max_drawdown_pct || 0) <= 20
                        ? 'text-[#111111]'
                        : 'text-[#B91C1C]'
                  }
                  metricKey="max_drawdown"
                  language={language}
                />
                <MetricCell
                  title={t('positionHistory.avgWin', language)}
                  value={'+' + formatNumber(stats.avg_win || 0)}
                  colorClass="text-[#15803D]"
                  metricKey="avg_trade_pnl"
                  language={language}
                />
                <MetricCell
                  title={t('positionHistory.avgLoss', language)}
                  value={'-' + formatNumber(stats.avg_loss || 0)}
                  colorClass="text-[#B91C1C]"
                  language={language}
                />
                <MetricCell
                  title={t('positionHistory.grossPnL', language)}
                  value={((stats.total_pnl || 0) >= 0 ? '+' : '') + formatNumber(stats.total_pnl || 0)}
                  colorClass={(stats.total_pnl || 0) >= 0 ? 'text-[#15803D]' : 'text-[#B91C1C]'}
                  subtitle={`${t('positionHistory.fee', language)}: -${formatNumber(stats.total_fee || 0)}`}
                  language={language}
                />
              </div>
            </div>
          )}

          {directionStats.length > 0 && (
            <div className="grid grid-cols-1 md:grid-cols-2 gap-3">
              {directionStats.map((stat) => (
                <DirectionStatsCard key={stat.side} stat={stat} language={language} />
              ))}
            </div>
          )}

          {symbolStats.length > 0 && (
            <div className="rounded-md border border-[#E5E5E2] bg-white overflow-hidden">
              <div className="px-4 py-2.5 border-b border-[#E5E5E2] bg-[#FAFAF9]">
                <span className="font-semibold text-xs text-[#111111]">
                  {t('positionHistory.symbolPerformance', language)}
                </span>
              </div>
              <div>
                {symbolStats.slice(0, 10).map((stat) => (
                  <SymbolStatsRow key={stat.symbol} stat={stat} />
                ))}
              </div>
            </div>
          )}
        </div>
      )}

      {/* Trades Table Section */}
      {showTrades && (
        <div className={embedded ? 'bg-white overflow-hidden' : 'rounded-lg border border-[#E5E5E2] bg-white overflow-hidden'}>
          {/* Filter Bar */}
          <div className="flex flex-wrap items-center gap-3 px-5 py-3 border-b border-[#E5E5E2] bg-[#FAFAF9]/60">
            <div className="flex items-center gap-2">
              <span className="text-xs text-[#737373]">{t('positionHistory.symbol', language)}</span>
              <select
                value={filterSymbol}
                onChange={(e) => setFilterSymbol(e.target.value)}
                className="rounded-md px-2.5 py-1 text-xs font-mono bg-white border border-[#E5E5E2] text-[#111111] focus:outline-none focus:border-[#111111]"
              >
                <option value="all">{t('positionHistory.allSymbols', language)}</option>
                {uniqueSymbols.map((symbol) => (
                  <option key={symbol} value={symbol}>
                    {(symbol || '').replace('USDT', '')}
                  </option>
                ))}
              </select>
            </div>

            <div className="flex items-center gap-2">
              <span className="text-xs text-[#737373]">{t('positionHistory.side', language)}</span>
              <div className="inline-flex rounded-md border border-[#E5E5E2] bg-[#F3F3F1] p-0.5">
                {['all', 'LONG', 'SHORT'].map((side) => (
                  <button
                    key={side}
                    type="button"
                    onClick={() => setFilterSide(side)}
                    className={`px-2.5 py-0.5 rounded text-[11px] font-mono font-medium transition-colors ${
                      filterSide === side
                        ? 'bg-[#111111] text-white'
                        : 'text-[#525252] hover:text-[#111111]'
                    }`}
                  >
                    {side === 'all' ? t('positionHistory.all', language) : side}
                  </button>
                ))}
              </div>
            </div>

            <div className="flex items-center gap-2 ml-auto">
              <span className="text-xs text-[#737373]">{t('positionHistory.sort', language)}</span>
              <select
                value={`${sortBy}-${sortOrder}`}
                onChange={(e) => {
                  const [by, order] = e.target.value.split('-') as [
                    'time' | 'pnl' | 'pnl_pct',
                    'asc' | 'desc',
                  ]
                  setSortBy(by)
                  setSortOrder(order)
                }}
                className="rounded-md px-2.5 py-1 text-xs bg-white border border-[#E5E5E2] text-[#111111] focus:outline-none focus:border-[#111111]"
              >
                <option value="time-desc">{t('positionHistory.latestFirst', language)}</option>
                <option value="time-asc">{t('positionHistory.oldestFirst', language)}</option>
                <option value="pnl-desc">{t('positionHistory.highestPnL', language)}</option>
                <option value="pnl-asc">{t('positionHistory.lowestPnL', language)}</option>
                <option value="pnl_pct-desc">
                  {pickLang(language, { zh: '收益率最高', en: 'Highest ROI %', ja: '最高利益率', ko: '최고 수익률' })}
                </option>
                <option value="pnl_pct-asc">
                  {pickLang(language, { zh: '收益率最低', en: 'Lowest ROI %', ja: '最低利益率', ko: '최저 수익률' })}
                </option>
              </select>
            </div>
          </div>

          {/* Table */}
          <div className="overflow-x-auto">
            <table className="w-full">
              <thead>
                <tr className="bg-[#FAFAF9] border-b border-[#E5E5E2] text-[11px] font-medium text-[#737373] uppercase tracking-wider">
                  <th className="py-2.5 px-4 text-left whitespace-nowrap">{t('positionHistory.symbol', language)}</th>
                  <th className="py-2.5 px-3 text-right whitespace-nowrap">{t('positionHistory.entry', language)}</th>
                  <th className="py-2.5 px-3 text-right whitespace-nowrap">{t('positionHistory.exit', language)}</th>
                  <th className="py-2.5 px-3 text-right whitespace-nowrap">{t('positionHistory.qty', language)}</th>
                  <th className="py-2.5 px-3 text-right whitespace-nowrap">{t('positionHistory.value', language)}</th>
                  <th className="py-2.5 px-3 text-right whitespace-nowrap">{t('positionHistory.netPnL', language)}</th>
                  <th className="py-2.5 px-3 text-right whitespace-nowrap">{t('positionHistory.fee', language)}</th>
                  <th className="py-2.5 px-3 text-center whitespace-nowrap">{t('positionHistory.duration', language)}</th>
                  <th className="py-2.5 px-4 text-right whitespace-nowrap">{t('positionHistory.closedAt', language)}</th>
                </tr>
              </thead>
              <tbody>
                {paginatedPositions.map((position) => (
                  <PositionRow key={position.id} position={position} language={language} />
                ))}
              </tbody>
            </table>
          </div>

          {/* Footer */}
          <div className="flex flex-wrap items-center justify-between gap-4 px-5 py-3 border-t border-[#E5E5E2] bg-[#FAFAF9]/60 text-xs text-[#737373]">
            <div className="flex flex-wrap items-center gap-3 font-mono tabular-nums">
              <span>
                {t('positionHistory.showingPositions', language, {
                  count: totalFilteredCount,
                  total: positions.length,
                })}
              </span>
              {totalFilteredCount > 0 && (
                <span className="flex items-center gap-2">
                  <span>
                    {t('positionHistory.netPnL', language)}:{' '}
                    <span className={`font-semibold ${filteredNet >= 0 ? 'text-[#15803D]' : 'text-[#B91C1C]'}`}>
                      {filteredNet >= 0 ? '+' : ''}
                      {formatNumber(filteredNet)}
                    </span>
                  </span>
                  <span className="text-[11px] text-[#8A8A86]">
                    ({t('positionHistory.gross', language)} {filteredGross >= 0 ? '+' : ''}
                    {formatNumber(filteredGross)} | {t('positionHistory.fee', language)} -{formatNumber(filteredFee)})
                  </span>
                </span>
              )}
            </div>

            <div className="flex items-center gap-3">
              <div className="flex items-center gap-1.5">
                <span>{pickLang(language, { zh: '每页', en: 'Per page', ja: '表示件数', ko: '페이지당' })}:</span>
                <select
                  value={pageSize}
                  onChange={(e) => setPageSize(Number(e.target.value))}
                  className="rounded px-2 py-1 text-xs font-mono bg-white border border-[#E5E5E2] text-[#111111] focus:outline-none focus:border-[#111111]"
                >
                  <option value={20}>20</option>
                  <option value={50}>50</option>
                  <option value={100}>100</option>
                </select>
              </div>

              {totalPages > 1 && (
                <div className="flex items-center gap-1 font-mono tabular-nums">
                  <button
                    type="button"
                    onClick={() => setCurrentPage(1)}
                    disabled={currentPage === 1}
                    className="px-2 py-1 rounded text-xs border border-[#E5E5E2] bg-white text-[#111111] hover:bg-[#F5F5F3] disabled:opacity-35 disabled:cursor-not-allowed"
                  >
                    «
                  </button>
                  <button
                    type="button"
                    onClick={() => setCurrentPage((p) => Math.max(1, p - 1))}
                    disabled={currentPage === 1}
                    className="px-2 py-1 rounded text-xs border border-[#E5E5E2] bg-white text-[#111111] hover:bg-[#F5F5F3] disabled:opacity-35 disabled:cursor-not-allowed"
                  >
                    ‹
                  </button>
                  <span className="px-2.5 text-xs font-medium text-[#111111]">
                    {currentPage} / {totalPages}
                  </span>
                  <button
                    type="button"
                    onClick={() => setCurrentPage((p) => Math.min(totalPages, p + 1))}
                    disabled={currentPage === totalPages}
                    className="px-2 py-1 rounded text-xs border border-[#E5E5E2] bg-white text-[#111111] hover:bg-[#F5F5F3] disabled:opacity-35 disabled:cursor-not-allowed"
                  >
                    ›
                  </button>
                  <button
                    type="button"
                    onClick={() => setCurrentPage(totalPages)}
                    disabled={currentPage === totalPages}
                    className="px-2 py-1 rounded text-xs border border-[#E5E5E2] bg-white text-[#111111] hover:bg-[#F5F5F3] disabled:opacity-35 disabled:cursor-not-allowed"
                  >
                    »
                  </button>
                </div>
              )}
            </div>
          </div>
        </div>
      )}
    </div>
  )
}
