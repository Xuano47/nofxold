import { useState, useMemo } from 'react'
import {
  AreaChart,
  Area,
  XAxis,
  YAxis,
  CartesianGrid,
  Tooltip,
  ResponsiveContainer,
  ReferenceLine,
} from 'recharts'
import useSWR from 'swr'
import { api } from '../lib/api'
import { useLanguage } from '../contexts/LanguageContext'
import { useAuth } from '../contexts/AuthContext'
import { t, pickLang, getDateLocale } from '../i18n/translations'
import { AlertTriangle, TrendingUp } from 'lucide-react'

interface EquityPoint {
  timestamp: string
  total_equity: number
  pnl: number
  pnl_pct: number
  cycle_number: number
}

interface EquityChartProps {
  traderId?: string
  embedded?: boolean
}

type TimeRange = '24H' | '7D' | '30D' | 'ALL'

const RANGE_MS: Record<Exclude<TimeRange, 'ALL'>, number> = {
  '24H': 24 * 60 * 60 * 1000,
  '7D': 7 * 24 * 60 * 60 * 1000,
  '30D': 30 * 24 * 60 * 60 * 1000,
}

export function EquityChart({ traderId, embedded = false }: EquityChartProps) {
  const { language } = useLanguage()
  const { user, token } = useAuth()
  const [displayMode, setDisplayMode] = useState<'dollar' | 'percent'>('dollar')
  const [timeRange, setTimeRange] = useState<TimeRange>('ALL')

  const { data: history, error, isLoading } = useSWR<EquityPoint[]>(
    user && token && traderId ? `equity-history-${traderId}` : null,
    () => api.getEquityHistory(traderId),
    {
      refreshInterval: 30000,
      revalidateOnFocus: false,
      dedupingInterval: 20000,
    }
  )

  const { data: account } = useSWR(
    user && token && traderId ? `account-${traderId}` : null,
    () => api.getAccount(traderId),
    {
      refreshInterval: 15000,
      revalidateOnFocus: false,
      dedupingInterval: 10000,
    }
  )

  const validHistory = useMemo(
    () => (history?.filter((point) => point.total_equity > 1) || []),
    [history]
  )

  const filteredHistory = useMemo(() => {
    if (timeRange === 'ALL') return validHistory
    const cutoff = Date.now() - RANGE_MS[timeRange]
    return validHistory.filter((point) => {
      const ts = new Date(point.timestamp).getTime()
      return Number.isFinite(ts) && ts >= cutoff
    })
  }, [validHistory, timeRange])

  const initialBalance =
    account?.initial_balance !== undefined && account?.initial_balance !== null
      ? account.initial_balance
      : validHistory[0]
        ? validHistory[0].total_equity - validHistory[0].pnl
        : 1000

  const MAX_DISPLAY_POINTS = 2000
  const displayHistory =
    filteredHistory.length > MAX_DISPLAY_POINTS
      ? filteredHistory.slice(-MAX_DISPLAY_POINTS)
      : filteredHistory

  const dateLocale = getDateLocale(language)

  const chartData = useMemo(() => {
    if (displayHistory.length === 0) return []
    const firstTs = new Date(displayHistory[0].timestamp)
    const lastTs = new Date(displayHistory[displayHistory.length - 1].timestamp)
    const spanMs = lastTs.getTime() - firstTs.getTime()
    const spansMultipleDays =
      spanMs > 24 * 60 * 60 * 1000 ||
      firstTs.toDateString() !== lastTs.toDateString()

    return displayHistory.map((point, index) => {
      const date = new Date(point.timestamp)
      const timeOnly = date.toLocaleTimeString(dateLocale, {
        hour: '2-digit',
        minute: '2-digit',
        hour12: false,
      })
      const datePart = date.toLocaleDateString(dateLocale, {
        month: '2-digit',
        day: '2-digit',
      })
      const fullTime = `${datePart} ${timeOnly}`
      const pnl = point.total_equity - initialBalance
      const pnlPct =
        initialBalance > 0 ? Number(((pnl / initialBalance) * 100).toFixed(2)) : 0

      return {
        time: spansMultipleDays ? fullTime : timeOnly,
        fullTime,
        value: displayMode === 'dollar' ? point.total_equity : pnlPct,
        cycle: point.cycle_number ?? index + 1,
        raw_equity: point.total_equity,
        raw_pnl: pnl,
        raw_pnl_pct: pnlPct,
      }
    })
  }, [displayHistory, dateLocale, displayMode, initialBalance])

  const wrapperClass = embedded
    ? 'p-5'
    : 'bg-white border border-[#E5E9EC] rounded-lg p-5'

  if (isLoading) {
    return (
      <div className={wrapperClass}>
        <div className="animate-pulse space-y-4">
          <div className="flex items-center justify-between">
            <div className="h-4 w-36 bg-[#E9EDF1] rounded" />
            <div className="h-7 w-48 bg-[#E9EDF1] rounded" />
          </div>
          <div className="h-[300px] w-full bg-[#EEF2F5] rounded" />
        </div>
      </div>
    )
  }

  if (error) {
    return (
      <div className={wrapperClass}>
        <div className="flex items-center gap-3 p-4 rounded-md bg-[#FEF2F2] border border-[#FECACA]">
          <AlertTriangle className="w-4 h-4 text-[#B91C1C] shrink-0" />
          <div className="text-xs">
            <div className="font-semibold text-[#B91C1C]">
              {t('loadingError', language)}
            </div>
            <div className="text-[#6B7280] mt-0.5">{error.message}</div>
          </div>
        </div>
      </div>
    )
  }

  if (validHistory.length === 0) {
    return (
      <div className={wrapperClass}>
        {!embedded && (
          <h3 className="text-sm font-semibold text-[#111827] mb-4">
            {t('accountEquityCurve', language)}
          </h3>
        )}
        <div className="py-20 text-center">
          <TrendingUp className="w-6 h-6 text-[#9CA3AF] mx-auto mb-2.5" />
          <div className="text-sm font-medium text-[#111827]">
            {t('noHistoricalData', language)}
          </div>
          <div className="text-xs text-[#6B7280] mt-1">
            {t('dataWillAppear', language)}
          </div>
        </div>
      </div>
    )
  }

  const firstPoint = chartData[0]
  const lastPoint = chartData[chartData.length - 1]
  const rangeDelta =
    chartData.length > 0
      ? timeRange === 'ALL'
        ? lastPoint.raw_pnl
        : lastPoint.raw_equity - firstPoint.raw_equity
      : 0
  const rangeBase =
    chartData.length > 0
      ? timeRange === 'ALL'
        ? initialBalance
        : firstPoint.raw_equity
      : 0
  const rangeDeltaPct =
    rangeBase > 0 ? (rangeDelta / rangeBase) * 100 : 0
  const isDeltaPositive = rangeDelta >= 0

  const equities = displayHistory.map((p) => p.total_equity)
  const highEquity = equities.length > 0 ? Math.max(...equities) : 0
  const lowEquity = equities.length > 0 ? Math.min(...equities) : 0

  const calculateYDomain = (): [number, number] => {
    if (chartData.length === 0) return [0, 100]
    const values = chartData.map((d) => d.value)
    if (displayMode === 'percent') {
      const minVal = Math.min(...values, 0)
      const maxVal = Math.max(...values, 0)
      const range = maxVal - minVal
      const padding = Math.max(range * 0.18, 0.5)
      return [Number((minVal - padding).toFixed(2)), Number((maxVal + padding).toFixed(2))]
    }
    const minVal =
      timeRange === 'ALL' ? Math.min(...values, initialBalance) : Math.min(...values)
    const maxVal =
      timeRange === 'ALL' ? Math.max(...values, initialBalance) : Math.max(...values)
    const range = maxVal - minVal
    const padding = Math.max(range * 0.15, minVal > 0 ? minVal * 0.005 : 1)
    return [Math.floor(minVal - padding), Math.ceil(maxVal + padding)]
  }

  const CustomTooltip = ({ active, payload }: any) => {
    if (active && payload && payload.length) {
      const data = payload[0].payload
      const pos = data.raw_pnl >= 0
      return (
        <div className="bg-white border border-[#E5E9EC] rounded-md px-3 py-2 text-[13px] font-mono tabular-nums">
          <div className="flex items-center justify-between gap-4 text-xs text-[#6B7280] mb-1">
            <span>{data.fullTime}</span>
            <span>Cycle #{data.cycle ?? '—'}</span>
          </div>
          <div className="text-sm font-semibold text-[#111827]">
            {data.raw_equity.toFixed(2)} USDT
          </div>
          <div className={`text-xs font-medium mt-0.5 ${pos ? 'text-[#15803D]' : 'text-[#B91C1C]'}`}>
            {pos ? '+' : ''}{data.raw_pnl.toFixed(2)} USDT ({pos ? '+' : ''}{data.raw_pnl_pct.toFixed(2)}%)
          </div>
        </div>
      )
    }
    return null
  }

  return (
    <div className={wrapperClass}>
      {/* Control Bar */}
      <div className="flex flex-wrap items-center justify-between gap-3 mb-4">
        <div className="flex items-center gap-3 flex-wrap">
          {!embedded && (
            <h3 className="text-sm font-semibold text-[#111827]">
              {t('accountEquityCurve', language)}
            </h3>
          )}
          {chartData.length > 0 && (
            <div className="flex items-center gap-2 text-[13px] font-mono tabular-nums">
              <span className="text-[#6B7280]">
                {timeRange === 'ALL'
                  ? pickLang(language, { zh: '区间净变化', en: 'Net Δ', ja: '純損益', ko: '순손익' })
                  : `${timeRange} Δ`}
              </span>
              <span className={`font-semibold ${isDeltaPositive ? 'text-[#15803D]' : 'text-[#B91C1C]'}`}>
                {isDeltaPositive ? '+' : ''}{rangeDelta.toFixed(2)} USDT ({isDeltaPositive ? '+' : ''}{rangeDeltaPct.toFixed(2)}%)
              </span>
            </div>
          )}
        </div>

        <div className="flex items-center gap-2 flex-wrap">
          {/* Time Range */}
          <div className="inline-flex items-center bg-[#F0F3F6] border border-[#E5E9EC] rounded-md p-0.5">
            {(['24H', '7D', '30D', 'ALL'] as TimeRange[]).map((range) => (
              <button
                key={range}
                type="button"
                onClick={() => setTimeRange(range)}
                className={`px-2.5 py-1 rounded text-xs font-mono font-medium transition-colors ${
                  timeRange === range
                    ? 'bg-[#111827] text-white'
                    : 'text-[#6B7280] hover:text-[#111827]'
                }`}
              >
                {range}
              </button>
            ))}
          </div>

          {/* Unit Toggle */}
          <div className="inline-flex items-center bg-[#F0F3F6] border border-[#E5E9EC] rounded-md p-0.5">
            <button
              type="button"
              onClick={() => setDisplayMode('dollar')}
              className={`px-2.5 py-1 rounded text-xs font-mono font-medium transition-colors ${
                displayMode === 'dollar'
                  ? 'bg-[#111827] text-white'
                  : 'text-[#6B7280] hover:text-[#111827]'
              }`}
            >
              USDT
            </button>
            <button
              type="button"
              onClick={() => setDisplayMode('percent')}
              className={`px-2.5 py-1 rounded text-xs font-mono font-medium transition-colors ${
                displayMode === 'percent'
                  ? 'bg-[#111827] text-white'
                  : 'text-[#6B7280] hover:text-[#111827]'
              }`}
            >
              %
            </button>
          </div>
        </div>
      </div>

      {/* Empty Range Notice */}
      {chartData.length === 0 ? (
        <div className="h-[300px] flex flex-col items-center justify-center text-center border border-dashed border-[#E5E9EC] rounded-md bg-[#FAFBFB]/60">
          <p className="text-xs text-[#6B7280]">
            {pickLang(language, {
              zh: `最近 ${timeRange} 暂无净值采样点`,
              en: `No equity samples in the last ${timeRange}`,
              ja: `直近 ${timeRange} のデータがありません`,
              ko: `최근 ${timeRange} 데이터가 없습니다`,
            })}
          </p>
          <button
            type="button"
            onClick={() => setTimeRange('ALL')}
            className="mt-2.5 px-3 py-1 rounded-md text-xs font-medium bg-[#111827] text-white hover:bg-[#111827] transition-colors"
          >
            {pickLang(language, { zh: '查看全部', en: 'Show ALL', ja: 'すべて表示', ko: '전체 보기' })}
          </button>
        </div>
      ) : (
        <div className="w-full">
          <ResponsiveContainer width="100%" height={300}>
            <AreaChart
              data={chartData}
              margin={{ top: 8, right: 12, left: 0, bottom: 8 }}
            >
              <defs>
                <linearGradient id="swissEquityFill" x1="0" y1="0" x2="0" y2="1">
                  <stop offset="0%" stopColor="#111827" stopOpacity={0.08} />
                  <stop offset="100%" stopColor="#111827" stopOpacity={0} />
                </linearGradient>
              </defs>
              <CartesianGrid vertical={false} stroke="#EEF2F5" />
              <XAxis
                dataKey="time"
                stroke="#E5E9EC"
                tick={{ fill: '#6B7280', fontSize: 11, fontFamily: 'IBM Plex Mono, monospace' }}
                tickLine={false}
                minTickGap={36}
                // Keep the rightmost tick label inside the plotting area; the
                // last label center previously sat on the edge and its right
                // half got clipped by ResponsiveContainer.
                padding={{ right: 28 }}
              />
              <YAxis
                stroke="#E5E9EC"
                tick={{ fill: '#6B7280', fontSize: 11, fontFamily: 'IBM Plex Mono, monospace' }}
                tickLine={false}
                axisLine={false}
                width={56}
                domain={calculateYDomain()}
                tickFormatter={(value) =>
                  displayMode === 'dollar' ? `${Math.round(value)}` : `${value}%`
                }
              />
              <Tooltip content={<CustomTooltip />} />
              {(timeRange === 'ALL' || displayMode === 'percent') && (
                <ReferenceLine
                  y={displayMode === 'dollar' ? initialBalance : 0}
                  stroke="#9CA3AF"
                  strokeDasharray="3 3"
                />
              )}
              <Area
                type="monotone"
                dataKey="value"
                stroke="#111827"
                strokeWidth={1.75}
                fill="url(#swissEquityFill)"
                dot={false}
                activeDot={{
                  r: 4,
                  fill: '#111827',
                  stroke: '#FFFFFF',
                  strokeWidth: 1.5,
                }}
                connectNulls={true}
              />
            </AreaChart>
          </ResponsiveContainer>
        </div>
      )}

      {/* Compact Footer Strip */}
      <div className="border-t border-[#E9EDF1] pt-3 mt-3 flex flex-wrap items-center justify-between gap-4 text-[13px] font-mono tabular-nums text-[#6B7280]">
        <div className="flex flex-wrap items-center gap-x-5 gap-y-1">
          <span>
            {t('initialBalance', language)}:{' '}
            <span className="text-[#111827] font-medium">{initialBalance.toFixed(2)} USDT</span>
          </span>
          {displayHistory.length > 0 && (
            <span>
              {pickLang(language, { zh: '高 / 低', en: 'High / Low', ja: '高値 / 安値', ko: '최고 / 최저' })}:{' '}
              <span className="text-[#111827] font-medium">
                {highEquity.toFixed(2)} / {lowEquity.toFixed(2)}
              </span>
            </span>
          )}
        </div>
        <div>
          {pickLang(language, { zh: '样本', en: 'Samples', ja: 'サンプル', ko: '샘플' })}:{' '}
          <span className="text-[#111827] font-medium">{displayHistory.length}</span>
          {validHistory.length > MAX_DISPLAY_POINTS && (
            <span className="ml-1 text-[#6B7280]">({t('recent', language)} {MAX_DISPLAY_POINTS})</span>
          )}
        </div>
      </div>
    </div>
  )
}
