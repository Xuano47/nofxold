import { useMemo, useState } from 'react'
import {
  Line,
  XAxis,
  YAxis,
  CartesianGrid,
  Tooltip,
  ResponsiveContainer,
  ReferenceLine,
  Legend,
  Area,
  ComposedChart,
} from 'recharts'
import useSWR from 'swr'
import { BarChart3, Loader2, TrendingUp, TrendingDown } from 'lucide-react'
import { api } from '../lib/api'
import type { CompetitionTraderData } from '../types'
import { getTraderColor } from '../utils/traderColors'
import { useLanguage } from '../contexts/LanguageContext'
import { t, pickLang, getDateLocale } from '../i18n/translations'

const TIME_PERIODS = [
  { key: '1d', hours: 24, label: { en: '1D', zh: '1天', ja: '1日', ko: '1일' } },
  { key: '3d', hours: 72, label: { en: '3D', zh: '3天', ja: '3日', ko: '3일' } },
  { key: '7d', hours: 168, label: { en: '7D', zh: '7天', ja: '7日', ko: '7일' } },
  { key: '30d', hours: 720, label: { en: '30D', zh: '30天', ja: '30日', ko: '30일' } },
  { key: 'all', hours: 0, label: { en: 'All', zh: '全部', ja: '全期間', ko: '전체' } },
]

interface ComparisonChartProps {
  traders: CompetitionTraderData[]
}

export function ComparisonChart({ traders }: ComparisonChartProps) {
  const { language } = useLanguage()
  const [selectedPeriod, setSelectedPeriod] = useState('7d')

  const selectedHours = TIME_PERIODS.find((p) => p.key === selectedPeriod)?.hours || 0

  const tradersKey = traders
    .map((tr) => tr.trader_id)
    .sort()
    .join(',')

  const { data: allTraderHistories, isLoading } = useSWR(
    traders.length > 0 ? `equity-histories-${tradersKey}-${selectedHours}` : null,
    async () => {
      const traderIds = traders.map((trader) => trader.trader_id)
      const batchData = await api.getEquityHistoryBatch(traderIds, selectedHours)
      return traders.map((trader) => {
        const history = batchData.histories?.[trader.trader_id] || []
        if (history.length > 0 && history[0].total_pnl_pct === undefined) {
          const initialEquity = history[0].total_equity
          history.forEach((point: any) => {
            point.total_pnl_pct =
              initialEquity > 0 ? ((point.total_equity - initialEquity) / initialEquity) * 100 : 0
          })
        }
        return history
      })
    },
    {
      refreshInterval: 30000,
      revalidateOnFocus: false,
      dedupingInterval: 0,
      keepPreviousData: false,
    }
  )

  const traderHistories = useMemo(() => {
    if (!allTraderHistories) {
      return traders.map(() => ({ data: undefined }))
    }
    return allTraderHistories.map((data) => ({ data }))
  }, [allTraderHistories, traders.length])

  const combinedData = useMemo(() => {
    const allLoaded = traderHistories.every((h) => h.data)
    if (!allLoaded) return []

    const timestampMap = new Map<
      string,
      {
        timestamp: string
        time: string
        traders: Map<string, { pnl_pct: number; equity: number; originalTs?: string }>
      }
    >()

    const normalizeTimestamp = (ts: string): string => {
      const date = new Date(ts)
      date.setSeconds(0, 0)
      return date.toISOString()
    }

    traderHistories.forEach((history, index) => {
      const trader = traders[index]
      if (!history.data) return

      history.data.forEach((point: any) => {
        const normalizedTs = normalizeTimestamp(point.timestamp)

        if (!timestampMap.has(normalizedTs)) {
          const date = new Date(normalizedTs)
          let time: string
          if (selectedHours <= 24 && selectedHours > 0) {
            time = date.toLocaleTimeString(getDateLocale(language), {
              hour: '2-digit',
              minute: '2-digit',
              hour12: false,
            })
          } else if (selectedHours > 0 && selectedHours <= 72) {
            time = `${date.getMonth() + 1}/${date.getDate()} ${date.getHours().toString().padStart(2, '0')}:${date.getMinutes().toString().padStart(2, '0')}`
          } else {
            time = `${date.getMonth() + 1}/${date.getDate()}`
          }
          timestampMap.set(normalizedTs, {
            timestamp: normalizedTs,
            time,
            traders: new Map(),
          })
        }

        const existing = timestampMap.get(normalizedTs)!.traders.get(trader.trader_id)
        if (!existing || new Date(point.timestamp) > new Date(existing.originalTs || '')) {
          timestampMap.get(normalizedTs)!.traders.set(trader.trader_id, {
            pnl_pct: point.total_pnl_pct || 0,
            equity: point.total_equity,
            originalTs: point.timestamp,
          })
        }
      })
    })

    const sortedEntries = Array.from(timestampMap.entries()).sort(
      ([tsA], [tsB]) => new Date(tsA).getTime() - new Date(tsB).getTime()
    )

    const lastKnown: Map<string, { pnl_pct: number; equity: number }> = new Map()

    return sortedEntries.map(([ts, data], index) => {
      const entry: any = {
        index: index + 1,
        time: data.time,
        timestamp: ts,
        tsMs: new Date(ts).getTime(),
      }

      traders.forEach((trader) => {
        const traderData = data.traders.get(trader.trader_id)
        if (traderData) {
          lastKnown.set(trader.trader_id, {
            pnl_pct: traderData.pnl_pct,
            equity: traderData.equity,
          })
          entry[`${trader.trader_id}_pnl_pct`] = traderData.pnl_pct
          entry[`${trader.trader_id}_equity`] = traderData.equity
        } else {
          const last = lastKnown.get(trader.trader_id)
          if (last) {
            entry[`${trader.trader_id}_pnl_pct`] = last.pnl_pct
            entry[`${trader.trader_id}_equity`] = last.equity
          }
        }
      })

      return entry
    })
  }, [allTraderHistories, traders, selectedHours, language])

  const traderColor = (traderId: string) => getTraderColor(traders, traderId)

  if (isLoading) {
    return (
      <div className="flex flex-col items-center justify-center py-20 text-[#6B7280]">
        <Loader2 className="w-6 h-6 animate-spin text-[#111827] mb-3" />
        <div className="text-xs font-medium">
          {t('loadingChartData', language) || 'Loading chart data...'}
        </div>
      </div>
    )
  }

  if (combinedData.length === 0) {
    return (
      <div className="flex flex-col items-center justify-center py-20 text-center">
        <BarChart3 className="w-7 h-7 text-[#9CA3AF] mb-2.5" />
        <div className="text-sm font-medium text-[#111827] mb-1">
          {t('noHistoricalData', language)}
        </div>
        <div className="text-xs text-[#6B7280] max-w-xs">
          {t('dataWillAppear', language)}
        </div>
      </div>
    )
  }

  const MAX_DISPLAY_POINTS = 500
  const displayData = (() => {
    if (combinedData.length <= MAX_DISPLAY_POINTS) return combinedData
    const sampled = []
    const lastIdx = combinedData.length - 1
    const step = lastIdx / (MAX_DISPLAY_POINTS - 1)
    for (let i = 0; i < MAX_DISPLAY_POINTS - 1; i++) {
      sampled.push(combinedData[Math.round(i * step)])
    }
    sampled.push(combinedData[lastIdx])
    return sampled
  })()

  const formatAxisTime = (tsMs: number) => {
    const date = new Date(tsMs)
    if (isNaN(date.getTime())) return ''
    if (selectedHours <= 24 && selectedHours > 0) {
      return date.toLocaleTimeString(getDateLocale(language), {
        hour: '2-digit',
        minute: '2-digit',
        hour12: false,
      })
    }
    if (selectedHours > 0 && selectedHours <= 72) {
      return `${date.getMonth() + 1}/${date.getDate()} ${date.getHours().toString().padStart(2, '0')}:${date.getMinutes().toString().padStart(2, '0')}`
    }
    return `${date.getMonth() + 1}/${date.getDate()}`
  }

  const calculateYDomain = () => {
    const allValues: number[] = []
    displayData.forEach((point) => {
      traders.forEach((trader) => {
        const value = point[`${trader.trader_id}_pnl_pct`]
        if (value !== undefined && !isNaN(value)) {
          allValues.push(value)
        }
      })
    })

    if (allValues.length === 0) return [-1, 1]

    const minVal = Math.min(...allValues)
    const maxVal = Math.max(...allValues)
    const range = maxVal - minVal
    const padding = Math.max(range * 0.15, 0.3)

    return [Math.floor((minVal - padding) * 10) / 10, Math.ceil((maxVal + padding) * 10) / 10]
  }

  const CustomTooltip = ({ active, payload }: any) => {
    if (active && payload && payload.length) {
      const data = payload[0].payload
      const date = new Date(data.timestamp)
      const dateStr = date.toLocaleDateString(getDateLocale(language), {
        month: 'short',
        day: 'numeric',
      })
      const rankedTraders = traders
        .map((trader) => ({
          trader,
          pnlPct: data[`${trader.trader_id}_pnl_pct`],
          equity: data[`${trader.trader_id}_equity`],
        }))
        .filter((item) => item.pnlPct !== undefined)
        .sort((a, b) => b.pnlPct - a.pnlPct)

      return (
        <div className="rounded-md p-3 shadow-md bg-white border border-[#E5E9EC] min-w-[200px] font-mono tabular-nums">
          <div className="pb-2 mb-2 border-b border-[#E9EDF1] text-[11px] text-[#6B7280]">
            {dateStr} {data.time}
          </div>
          <div className="space-y-1.5">
            {rankedTraders.map(({ trader, pnlPct, equity }) => {
              const isPositive = pnlPct >= 0

              return (
                <div key={trader.trader_id} className="flex items-center justify-between gap-4">
                  <div className="flex items-center gap-2">
                    <span
                      className="w-2 h-2 rounded-full shrink-0"
                      style={{ background: traderColor(trader.trader_id) }}
                    />
                    <span className="text-xs font-sans font-medium truncate max-w-[100px] text-[#111827]">
                      {trader.trader_name}
                    </span>
                  </div>
                  <div className="text-right">
                    <div
                      className={`text-xs font-semibold inline-flex items-center gap-1 ${
                        isPositive ? 'text-[#15803D]' : 'text-[#B91C1C]'
                      }`}
                    >
                      {isPositive ? (
                        <TrendingUp className="w-3 h-3" />
                      ) : (
                        <TrendingDown className="w-3 h-3" />
                      )}
                      {isPositive ? '+' : ''}
                      {pnlPct.toFixed(2)}%
                    </div>
                    <div className="text-[10px] text-[#6B7280]">${equity?.toFixed(2)}</div>
                  </div>
                </div>
              )
            })}
          </div>
        </div>
      )
    }
    return null
  }

  const traderStats = traders
    .map((trader) => {
      let currentPnl = 0
      let currentEquity = 0
      for (let i = displayData.length - 1; i >= 0; i--) {
        const pnl = displayData[i]?.[`${trader.trader_id}_pnl_pct`]
        if (pnl !== undefined) {
          currentPnl = pnl
          currentEquity = displayData[i]?.[`${trader.trader_id}_equity`] || 0
          break
        }
      }
      return { ...trader, currentPnl, currentEquity }
    })
    .sort((a, b) => b.currentPnl - a.currentPnl)

  const leader = traderStats[0]
  const gap =
    traderStats.length > 1
      ? Math.abs(traderStats[0].currentPnl - traderStats[1].currentPnl).toFixed(2)
      : '0.00'

  return (
    <div className="space-y-4">
      {/* Period Selector + Mini Stats */}
      <div className="flex items-center justify-between flex-wrap gap-3">
        <div className="inline-flex items-center bg-[#F0F3F6] border border-[#E5E9EC] rounded-md p-0.5">
          {TIME_PERIODS.map((period) => (
            <button
              key={period.key}
              type="button"
              onClick={() => setSelectedPeriod(period.key)}
              className={`px-2.5 py-1 text-[11px] font-mono font-medium rounded transition-colors ${
                selectedPeriod === period.key
                  ? 'bg-[#111827] text-white'
                  : 'text-[#6B7280] hover:text-[#111827]'
              }`}
            >
              {pickLang(language, period.label)}
            </button>
          ))}
        </div>

        <div className="flex items-center gap-2 flex-wrap">
          {traderStats.slice(0, 3).map((trader, idx) => (
            <div
              key={trader.trader_id}
              className={`flex items-center gap-1.5 px-2.5 py-1 rounded-md border text-xs ${
                idx === 0 ? 'bg-[#FAFBFB] border-[#D1D9DF]' : 'bg-white border-[#E5E9EC]'
              }`}
            >
              <span
                className="w-2 h-2 rounded-full shrink-0"
                style={{ background: traderColor(trader.trader_id) }}
              />
              <span className="font-medium truncate max-w-[85px] text-[#111827]">
                {trader.trader_name}
              </span>
              <span
                className={`font-mono tabular-nums font-semibold ${
                  trader.currentPnl >= 0 ? 'text-[#15803D]' : 'text-[#B91C1C]'
                }`}
              >
                {trader.currentPnl >= 0 ? '+' : ''}
                {trader.currentPnl.toFixed(2)}%
              </span>
            </div>
          ))}
        </div>
      </div>

      {/* Chart */}
      <div className="rounded-md overflow-hidden bg-white border border-[#E5E9EC] p-2">
        <ResponsiveContainer width="100%" height={390}>
          <ComposedChart
            data={displayData}
            margin={{ top: 16, right: 16, left: 4, bottom: 12 }}
          >
            <defs>
              {traders.map((trader) => (
                <linearGradient
                  key={`area-gradient-${trader.trader_id}`}
                  id={`area-gradient-${trader.trader_id}`}
                  x1="0"
                  y1="0"
                  x2="0"
                  y2="1"
                >
                  <stop offset="0%" stopColor={traderColor(trader.trader_id)} stopOpacity={0.14} />
                  <stop offset="100%" stopColor={traderColor(trader.trader_id)} stopOpacity={0} />
                </linearGradient>
              ))}
            </defs>

            <CartesianGrid strokeDasharray="3 3" stroke="#EEF2F5" vertical={false} />

            <XAxis
              dataKey="tsMs"
              type="number"
              scale="time"
              domain={['dataMin', 'dataMax']}
              padding={{ left: 0, right: 20 }}
              tickFormatter={formatAxisTime}
              stroke="#E5E9EC"
              tick={{ fill: '#6B7280', fontSize: 10, fontFamily: 'IBM Plex Mono, monospace' }}
              tickLine={false}
              axisLine={{ stroke: '#E5E9EC' }}
              minTickGap={48}
            />

            <YAxis
              stroke="#E5E9EC"
              tick={{ fill: '#6B7280', fontSize: 10, fontFamily: 'IBM Plex Mono, monospace' }}
              tickLine={false}
              axisLine={false}
              domain={calculateYDomain()}
              tickFormatter={(value) => `${value.toFixed(1)}%`}
              width={52}
            />

            <Tooltip content={<CustomTooltip />} />

            <ReferenceLine y={0} stroke="#9CA3AF" strokeDasharray="6 4" strokeWidth={1} />

            {traders.slice(0, 2).map((trader) => (
              <Area
                key={`area-${trader.trader_id}`}
                type="monotone"
                dataKey={`${trader.trader_id}_pnl_pct`}
                fill={`url(#area-gradient-${trader.trader_id})`}
                stroke="none"
                connectNulls
              />
            ))}

            {traders.map((trader, idx) => (
              <Line
                key={trader.trader_id}
                type="monotone"
                dataKey={`${trader.trader_id}_pnl_pct`}
                stroke={traderColor(trader.trader_id)}
                strokeWidth={idx === 0 ? 2.25 : 1.75}
                dot={false}
                activeDot={{
                  r: 4.5,
                  fill: traderColor(trader.trader_id),
                  stroke: '#FFFFFF',
                  strokeWidth: 1.5,
                }}
                name={trader.trader_name}
                connectNulls
              />
            ))}

            <Legend
              wrapperStyle={{ paddingTop: '12px' }}
              content={({ payload }) => {
                const filteredPayload =
                  payload?.filter(
                    (entry: any) => entry.value && !entry.value.includes('_pnl_pct')
                  ) || []

                return (
                  <div className="flex justify-center gap-4 flex-wrap text-xs">
                    {filteredPayload.map((entry: any, index: number) => {
                      const trader = traders.find((tr) => tr.trader_name === entry.value)
                      const traderStat = traderStats.find(
                        (tr) => tr.trader_id === trader?.trader_id
                      )
                      const pnl = traderStat?.currentPnl || 0
                      return (
                        <div key={`legend-${index}`} className="flex items-center gap-1.5">
                          <span
                            className="w-2 h-2 rounded-full"
                            style={{ backgroundColor: entry.color }}
                          />
                          <span className="font-medium text-[#111827]">{entry.value}</span>
                          <span
                            className={`font-mono tabular-nums ${
                              pnl >= 0 ? 'text-[#15803D]' : 'text-[#B91C1C]'
                            }`}
                          >
                            ({pnl >= 0 ? '+' : ''}
                            {pnl.toFixed(2)}%)
                          </span>
                        </div>
                      )
                    })}
                  </div>
                )
              }}
            />
          </ComposedChart>
        </ResponsiveContainer>
      </div>

      {/* Bottom Stats Strip */}
      <div className="grid grid-cols-2 sm:grid-cols-4 border border-[#E5E9EC] rounded-md overflow-hidden bg-white divide-y sm:divide-y-0 sm:divide-x divide-[#E9EDF1]">
        <div className="p-3 text-center">
          <div className="text-[11px] text-[#6B7280] mb-0.5">{t('leader', language)}</div>
          <div className="text-xs font-semibold text-[#111827] truncate">
            {leader?.trader_name || '-'}
          </div>
        </div>
        <div className="p-3 text-center">
          <div className="text-[11px] text-[#6B7280] mb-0.5">
            {t('leadPnL', language) || 'Lead PnL'}
          </div>
          <div
            className={`text-xs font-mono tabular-nums font-semibold ${
              (leader?.currentPnl || 0) >= 0 ? 'text-[#15803D]' : 'text-[#B91C1C]'
            }`}
          >
            {(leader?.currentPnl || 0) >= 0 ? '+' : ''}
            {(leader?.currentPnl || 0).toFixed(2)}%
          </div>
        </div>
        <div className="p-3 text-center">
          <div className="text-[11px] text-[#6B7280] mb-0.5">{t('currentGap', language)}</div>
          <div className="text-xs font-mono tabular-nums font-semibold text-[#111827]">
            {gap}%
          </div>
        </div>
        <div className="p-3 text-center">
          <div className="text-[11px] text-[#6B7280] mb-0.5">{t('dataPoints', language)}</div>
          <div className="text-xs font-mono tabular-nums font-semibold text-[#111827]">
            {displayData.length}
          </div>
        </div>
      </div>
    </div>
  )
}
