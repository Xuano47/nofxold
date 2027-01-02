import { useCallback, useMemo, useState } from 'react'
import useSWR from 'swr'
import { api } from '../lib/api'
import type { DecisionRecord, TraderInfo } from '../types'

export interface InboxItem {
  id: string
  trader: TraderInfo
  decision: DecisionRecord
  timestampMs: number
  isSignal: boolean
  isAdvisorySignal: boolean
  hasError: boolean
  symbols: string[]
  summaryPreview: string
}

const LAST_READ_KEY = 'bunny_inbox_last_read_at'
const READ_IDS_KEY = 'bunny_inbox_read_ids'
const DEFAULT_LOOKBACK_MS = 24 * 60 * 60 * 1000

function loadInitialLastReadAt(): number {
  try {
    const raw = localStorage.getItem(LAST_READ_KEY)
    if (raw) {
      const parsed = Number(raw)
      if (Number.isFinite(parsed) && parsed > 0) return parsed
    }
    const fallback = Date.now() - DEFAULT_LOOKBACK_MS
    localStorage.setItem(LAST_READ_KEY, String(fallback))
    return fallback
  } catch {
    return Date.now() - DEFAULT_LOOKBACK_MS
  }
}

function loadInitialReadIds(): Set<string> {
  try {
    const raw = localStorage.getItem(READ_IDS_KEY)
    if (!raw) return new Set()
    const parsed = JSON.parse(raw)
    if (Array.isArray(parsed)) {
      return new Set(parsed.filter((v): v is string => typeof v === 'string'))
    }
    return new Set()
  } catch {
    return new Set()
  }
}

export function useInboxFeed(traders: TraderInfo[] = [], enabled = true) {
  const [lastReadAt, setLastReadAt] = useState<number>(loadInitialLastReadAt)
  const [readIds, setReadIds] = useState<Set<string>>(loadInitialReadIds)

  const traderKey = traders.map((tr) => tr.trader_id).join(',')

  const {
    data: rawItems,
    isLoading,
    isValidating,
    mutate,
  } = useSWR<InboxItem[]>(
    enabled && traders.length > 0 ? ['inbox-feed', traderKey] : null,
    async () => {
      const settled = await Promise.allSettled(
        traders.map(async (trader) => {
          const list = await api.getLatestDecisions(trader.trader_id, 20)
          return list.map((decision) => {
            const actions = decision.decisions || []
            const activeActions = actions.filter(
              (a) => a.action !== 'wait' && a.action !== 'hold'
            )
            const hasActionErr = actions.some((a) => !a.success && a.error)
            const hasError =
              !decision.success || Boolean(decision.error_message) || hasActionErr
            const isSignal = activeActions.length > 0
            const isAdvisorySignal = Boolean(trader.is_advisory) && isSignal
            const firstReasoning =
              activeActions.find((a) => a.reasoning)?.reasoning ||
              actions.find((a) => a.reasoning)?.reasoning ||
              decision.error_message ||
              ''
            const parsedTs = new Date(decision.timestamp).getTime()
            return {
              id: `${trader.trader_id}-${decision.cycle_number}-${decision.timestamp}`,
              trader,
              decision,
              timestampMs: Number.isNaN(parsedTs) ? 0 : parsedTs,
              isSignal,
              isAdvisorySignal,
              hasError,
              symbols: Array.from(
                new Set(actions.map((a) => a.symbol.toUpperCase()).filter(Boolean))
              ),
              summaryPreview: firstReasoning,
            } satisfies InboxItem
          })
        })
      )

      const merged: InboxItem[] = []
      for (const r of settled) {
        if (r.status === 'fulfilled') merged.push(...r.value)
      }
      merged.sort((a, b) => b.timestampMs - a.timestampMs)
      return merged
    },
    {
      refreshInterval: 20000,
      revalidateOnFocus: false,
      dedupingInterval: 10000,
    }
  )

  const items = rawItems || []

  const isUnread = useCallback(
    (item: InboxItem): boolean => {
      if (!item.isSignal && !item.hasError) return false
      if (item.timestampMs <= lastReadAt) return false
      return !readIds.has(item.id)
    },
    [lastReadAt, readIds]
  )

  const unreadCount = useMemo(
    () => items.reduce((acc, item) => acc + (isUnread(item) ? 1 : 0), 0),
    [items, isUnread]
  )

  const markItemRead = useCallback((itemId: string) => {
    setReadIds((prev) => {
      if (prev.has(itemId)) return prev
      const next = new Set(prev)
      next.add(itemId)
      const list = Array.from(next).slice(-200)
      try {
        localStorage.setItem(READ_IDS_KEY, JSON.stringify(list))
      } catch {
        // ignore storage errors
      }
      return new Set(list)
    })
  }, [])

  const markAllRead = useCallback(() => {
    const latestTs = items.reduce((max, i) => Math.max(max, i.timestampMs), 0)
    const nextTs = Math.max(Date.now(), latestTs)
    setLastReadAt(nextTs)
    setReadIds(new Set())
    try {
      localStorage.setItem(LAST_READ_KEY, String(nextTs))
      localStorage.removeItem(READ_IDS_KEY)
    } catch {
      // ignore storage errors
    }
  }, [items])

  const refresh = useCallback(() => {
    void mutate()
  }, [mutate])

  return {
    items,
    isLoading,
    isValidating,
    unreadCount,
    isUnread,
    markItemRead,
    markAllRead,
    refresh,
  }
}
