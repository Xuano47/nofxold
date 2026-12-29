import { useState } from 'react'
import {
  Copy,
  Download,
  ChevronDown,
  ChevronRight,
  AlertCircle,
  Terminal,
  FileText,
} from 'lucide-react'
import type { DecisionRecord, DecisionAction } from '../types'
import { t, pickLang, getDateLocale, type Language } from '../i18n/translations'
import { notify } from '../lib/notify'
import { formatQuantity } from '../utils/format'

interface DecisionCardProps {
  decision: DecisionRecord
  language: Language
  onSymbolClick?: (symbol: string) => void
  isAdvisory?: boolean
}

const ACTION_CONFIG: Record<string, { accent: string; tagClass: string; label: string }> = {
  open_long: {
    accent: '#15803D',
    tagClass: 'bg-[#F0FDF4] text-[#15803D] border-[#BBF7D0]',
    label: 'LONG',
  },
  open_short: {
    accent: '#B91C1C',
    tagClass: 'bg-[#FEF2F2] text-[#B91C1C] border-[#FECACA]',
    label: 'SHORT',
  },
  add_long: {
    accent: '#15803D',
    tagClass: 'bg-[#F0FDF4] text-[#15803D] border-[#BBF7D0]',
    label: 'ADD LONG',
  },
  add_short: {
    accent: '#B91C1C',
    tagClass: 'bg-[#FEF2F2] text-[#B91C1C] border-[#FECACA]',
    label: 'ADD SHORT',
  },
  reduce_long: {
    accent: '#374151',
    tagClass: 'bg-[#EEF2F5] text-[#111827] border-[#D1D9DF]',
    label: 'REDUCE',
  },
  reduce_short: {
    accent: '#374151',
    tagClass: 'bg-[#EEF2F5] text-[#111827] border-[#D1D9DF]',
    label: 'REDUCE',
  },
  close_long: {
    accent: '#111827',
    tagClass: 'bg-[#EEF2F5] text-[#111827] border-[#D1D9DF]',
    label: 'CLOSE',
  },
  close_short: {
    accent: '#111827',
    tagClass: 'bg-[#EEF2F5] text-[#111827] border-[#D1D9DF]',
    label: 'CLOSE',
  },
  update_stop_loss: {
    accent: '#A16207',
    tagClass: 'bg-[#FEFCE8] text-[#A16207] border-[#FEF08A]',
    label: 'TRAIL SL',
  },
  hold: {
    accent: '#9CA3AF',
    tagClass: 'bg-[#EEF2F5] text-[#6B7280] border-[#E5E9EC]',
    label: 'HOLD',
  },
  wait: {
    accent: '#9CA3AF',
    tagClass: 'bg-[#EEF2F5] text-[#6B7280] border-[#E5E9EC]',
    label: 'WAIT',
  },
}

function formatPrice(price: number | undefined): string {
  if (!price || price === 0) return '-'
  if (price >= 1000) return price.toFixed(2)
  if (price >= 1) return price.toFixed(4)
  return price.toFixed(6)
}

function calcPctChange(entry: number | undefined, target: number | undefined, isLong: boolean): string {
  if (!entry || !target || entry === 0) return ''
  const pct = ((target - entry) / entry) * 100
  const adjustedPct = isLong ? pct : -pct
  return `${adjustedPct >= 0 ? '+' : ''}${adjustedPct.toFixed(2)}%`
}

function formatCycleTimestamp(ts: string, language: Language): string {
  if (!ts) return '-'
  const date = new Date(ts)
  if (isNaN(date.getTime())) return '-'
  const locale = getDateLocale(language)
  const dateStr = date.toLocaleDateString(locale, { month: '2-digit', day: '2-digit' })
  const timeStr = date.toLocaleTimeString(locale, {
    hour: '2-digit',
    minute: '2-digit',
    second: '2-digit',
    hour12: false,
  })
  return `${dateStr} ${timeStr}`
}

function ActionCard({
  action,
  language,
  onSymbolClick,
  isAdvisory,
}: {
  action: DecisionAction
  language: Language
  onSymbolClick?: (symbol: string) => void
  isAdvisory?: boolean
}) {
  const config = ACTION_CONFIG[action.action] || ACTION_CONFIG.wait
  const badgeLabel =
    action.action === 'update_stop_loss'
      ? action.stop_loss && action.take_profit
        ? 'SL / TP'
        : !action.stop_loss && action.take_profit
          ? 'UPDATE TP'
          : config.label
      : config.label
  const isLong = action.action.includes('long')
  const isOpen = action.action.includes('open') || action.action.includes('add')
  const showReduceOrTrailDetails =
    !isOpen &&
    (action.action.startsWith('reduce_') || action.action === 'update_stop_loss') &&
    (Boolean(action.stop_loss) ||
      Boolean(action.take_profit) ||
      (action.action.startsWith('reduce_') && Boolean(action.price || action.quantity)))

  const rrRatio =
    isOpen && action.stop_loss && action.take_profit && action.price
      ? (() => {
          const slDist = Math.abs(action.price - action.stop_loss)
          const tpDist = Math.abs(action.take_profit - action.price)
          return slDist > 0 ? tpDist / slDist : 0
        })()
      : null

  return (
    <div className="border-l-2 pl-3 py-1" style={{ borderLeftColor: config.accent }}>
      {/* Top Line */}
      <div className="flex items-center justify-between gap-2">
        <div className="flex items-center gap-2 flex-wrap">
          <span
            className={`font-mono font-semibold text-sm text-[#111827] ${
              onSymbolClick ? 'cursor-pointer hover:underline' : ''
            }`}
            onClick={onSymbolClick ? () => onSymbolClick(action.symbol) : undefined}
          >
            {action.symbol.replace('USDT', '')}
          </span>
          <span className={`px-2 py-0.5 rounded text-xs font-mono font-semibold uppercase border ${config.tagClass}`}>
            {badgeLabel}
          </span>
          {action.confidence !== undefined && action.confidence > 0 && (
            <span className="text-[13px] font-mono tabular-nums text-[#6B7280]">
              {action.confidence.toFixed(0)}%
            </span>
          )}
          {isAdvisory && action.action !== 'wait' && action.action !== 'hold' && (
            <span className="px-1.5 py-0.5 rounded text-[11px] font-medium bg-[#FAFBFB] text-[#6B7280] border border-[#E5E9EC]">
              {pickLang(language, {
                zh: '仅建议 · 未下单',
                en: 'Advisory · No Order',
                ja: '提案のみ・未発注',
                ko: '제안 전용 · 미주문',
              })}
            </span>
          )}
        </div>
        {!action.success && (
          <span
            className="w-1.5 h-1.5 rounded-full bg-[#B91C1C] shrink-0"
            title={action.error || 'Failed'}
          />
        )}
      </div>

      {/* Inline Numeric Strip for Open / Add */}
      {isOpen && (
        <div className="flex flex-wrap items-center gap-x-4 gap-y-1 mt-1.5 text-[13px] font-mono tabular-nums text-[#6B7280]">
          <span>
            <span className="text-[#6B7280]">{t('entryPrice', language)}: </span>
            <span className="text-[#111827] font-medium">{formatPrice(action.price)}</span>
          </span>
          {action.stop_loss !== undefined && action.stop_loss > 0 && (
            <span>
              <span className="text-[#6B7280]">{t('stopLoss', language)}: </span>
              <span className="text-[#B91C1C] font-medium">{formatPrice(action.stop_loss)}</span>
              {action.price > 0 && (
                <span className="text-[#6B7280] ml-1">
                  ({calcPctChange(action.price, action.stop_loss, isLong)})
                </span>
              )}
            </span>
          )}
          {action.take_profit !== undefined && action.take_profit > 0 && (
            <span>
              <span className="text-[#6B7280]">{t('takeProfit', language)}: </span>
              <span className="text-[#15803D] font-medium">{formatPrice(action.take_profit)}</span>
              {action.price > 0 && (
                <span className="text-[#6B7280] ml-1">
                  ({calcPctChange(action.price, action.take_profit, isLong)})
                </span>
              )}
            </span>
          )}
          <span>
            <span className="text-[#6B7280]">{t('leverage', language)}: </span>
            <span className="text-[#111827] font-medium">{action.leverage}x</span>
          </span>
          {rrRatio !== null && (
            <span>
              <span className="text-[#6B7280]">R:R </span>
              <span className="text-[#111827] font-medium">1:{rrRatio.toFixed(1)}</span>
            </span>
          )}
        </div>
      )}

      {/* Inline Numeric Strip for Reduce / Trail SL */}
      {showReduceOrTrailDetails && (
        <div className="flex flex-wrap items-center gap-x-4 gap-y-1 mt-1.5 text-[13px] font-mono tabular-nums text-[#6B7280]">
          {action.action.startsWith('reduce_') && action.price > 0 && (
            <span>
              <span className="text-[#6B7280]">
                {pickLang(language, { zh: '成交价', en: 'Price', ja: '約定価格', ko: '체결가' })}:{' '}
              </span>
              <span className="text-[#111827] font-medium">{formatPrice(action.price)}</span>
            </span>
          )}
          {action.action.startsWith('reduce_') && action.quantity > 0 && (
            <span>
              <span className="text-[#6B7280]">{t('quantity', language)}: </span>
              <span className="text-[#111827] font-medium">{formatQuantity(action.quantity)}</span>
            </span>
          )}
          {action.stop_loss !== undefined && action.stop_loss > 0 && (
            <span>
              <span className="text-[#6B7280]">{t('stopLoss', language)}: </span>
              <span className="text-[#B91C1C] font-medium">{formatPrice(action.stop_loss)}</span>
            </span>
          )}
          {action.take_profit !== undefined && action.take_profit > 0 && (
            <span>
              <span className="text-[#6B7280]">{t('takeProfit', language)}: </span>
              <span className="text-[#15803D] font-medium">{formatPrice(action.take_profit)}</span>
            </span>
          )}
        </div>
      )}

      {/* Reasoning */}
      {action.reasoning && (
        <p className="mt-1.5 text-sm text-[#6B7280] leading-relaxed">
          {action.reasoning}
        </p>
      )}

      {/* Error */}
      {action.error && (
        <div className="mt-1.5 flex items-start gap-1.5 text-[13px] text-[#B91C1C] bg-[#FEF2F2] border border-[#FECACA] rounded px-2.5 py-1.5">
          <AlertCircle className="w-3.5 h-3.5 mt-0.5 shrink-0" />
          <span>{action.error}</span>
        </div>
      )}
    </div>
  )
}

export function DecisionCard({ decision, language, onSymbolClick, isAdvisory }: DecisionCardProps) {
  const [activePanel, setActivePanel] = useState<'cot' | 'prompts' | 'logs' | null>(
    !decision.success && (decision.execution_log?.length ?? 0) > 0 ? 'logs' : null
  )
  const [promptTab, setPromptTab] = useState<'user' | 'system'>(
    decision.input_prompt ? 'user' : 'system'
  )
  const togglePanel = (panel: 'cot' | 'prompts' | 'logs') =>
    setActivePanel((prev) => (prev === panel ? null : panel))

  const copyToClipboard = async (text: string, label: string) => {
    try {
      await navigator.clipboard.writeText(text)
      notify.success(
        pickLang(language, {
          zh: `已复制 ${label}`,
          en: `${label} copied`,
          ja: `${label} をコピーしました`,
          ko: `${label} 복사됨`,
        })
      )
    } catch {
      notify.error(
        pickLang(language, {
          zh: '复制失败',
          en: 'Failed to copy',
          ja: 'コピーに失敗しました',
          ko: '복사 실패',
        })
      )
    }
  }

  const downloadAsFile = (text: string, filename: string) => {
    const blob = new Blob([text], { type: 'text/plain;charset=utf-8' })
    const url = URL.createObjectURL(blob)
    const link = document.createElement('a')
    link.href = url
    link.download = filename
    document.body.appendChild(link)
    link.click()
    document.body.removeChild(link)
    URL.revokeObjectURL(url)
  }

  const hasPrompts = Boolean(decision.system_prompt || decision.input_prompt)
  const hasLogs = Boolean(decision.execution_log && decision.execution_log.length > 0)
  const activePromptContent =
    promptTab === 'system' ? decision.system_prompt : decision.input_prompt
  const activePromptLabel = promptTab === 'system' ? 'System Prompt' : 'User Prompt'

  return (
    <div className="px-5 py-4 hover:bg-[#FAFBFB]/70 transition-colors">
      {/* Header Row */}
      <div className="flex items-center justify-between gap-2">
        <div className="flex items-center gap-2.5 flex-wrap">
          <span className="font-mono font-semibold text-sm text-[#111827] tabular-nums">
            {t('cycle', language)} #{decision.cycle_number}
          </span>
          <span className="text-[13px] font-mono tabular-nums text-[#6B7280]">
            {formatCycleTimestamp(decision.timestamp, language)}
          </span>
          {decision.ai_model_used && (
            <span className="text-xs font-mono px-1.5 py-0.5 rounded bg-[#EEF2F5] text-[#6B7280] border border-[#E5E9EC]">
              {decision.ai_model_used}
            </span>
          )}
        </div>
        <span
          className={`text-[13px] font-mono font-medium shrink-0 ${
            decision.success ? 'text-[#15803D]' : 'text-[#B91C1C]'
          }`}
        >
          {t(decision.success ? 'success' : 'failed', language)}
        </span>
      </div>

      {/* Actions */}
      {decision.decisions && decision.decisions.length > 0 && (
        <div className="space-y-2.5 mt-3">
          {decision.decisions.map((action, index) => (
            <ActionCard
              key={`${action.symbol}-${index}`}
              action={action}
              language={language}
              onSymbolClick={onSymbolClick}
              isAdvisory={isAdvisory}
            />
          ))}
        </div>
      )}

      {/* Utility Toggle Bar */}
      {(decision.cot_trace || hasPrompts || hasLogs) && (
        <div className="mt-3 flex flex-wrap items-center gap-4 text-[13px] font-medium text-[#6B7280]">
          {decision.cot_trace && (
            <button
              type="button"
              onClick={() => togglePanel('cot')}
              className={`inline-flex items-center gap-1 transition-colors hover:text-[#111827] ${
                activePanel === 'cot' ? 'text-[#111827] font-semibold' : ''
              }`}
            >
              {activePanel === 'cot' ? <ChevronDown className="w-3.5 h-3.5" /> : <ChevronRight className="w-3.5 h-3.5" />}
              <span>{t('aiThinking', language)}</span>
            </button>
          )}

          {hasPrompts && (
            <button
              type="button"
              onClick={() => togglePanel('prompts')}
              className={`inline-flex items-center gap-1 transition-colors hover:text-[#111827] ${
                activePanel === 'prompts' ? 'text-[#111827] font-semibold' : ''
              }`}
            >
              <FileText className="w-3 h-3" />
              <span>Prompts</span>
            </button>
          )}

          {hasLogs && (
            <button
              type="button"
              onClick={() => togglePanel('logs')}
              className={`inline-flex items-center gap-1 transition-colors hover:text-[#111827] ${
                activePanel === 'logs' ? 'text-[#111827] font-semibold' : ''
              }`}
            >
              <Terminal className="w-3 h-3" />
              <span>Logs ({decision.execution_log.length})</span>
            </button>
          )}
        </div>
      )}

      {/* CoT Viewer */}
      {activePanel === 'cot' && decision.cot_trace && (
        <div className="mt-2.5 rounded-md p-3 bg-[#FAFBFB] border border-[#E5E9EC] text-[13px] font-mono text-[#111827] whitespace-pre-wrap max-h-80 overflow-y-auto leading-relaxed">
          {decision.cot_trace}
        </div>
      )}

      {/* Prompts Mini-Viewer */}
      {activePanel === 'prompts' && hasPrompts && (
        <div className="mt-2.5 rounded-md border border-[#E5E9EC] bg-[#FAFBFB] overflow-hidden">
          <div className="px-3 py-1.5 border-b border-[#E5E9EC] flex items-center justify-between bg-white">
            <div className="flex items-center gap-3 text-xs">
              {decision.input_prompt && (
                <button
                  type="button"
                  onClick={() => setPromptTab('user')}
                  className={`py-0.5 font-medium transition-colors ${
                    promptTab === 'user' ? 'text-[#111827] underline underline-offset-4' : 'text-[#6B7280] hover:text-[#111827]'
                  }`}
                >
                  User
                </button>
              )}
              {decision.system_prompt && (
                <button
                  type="button"
                  onClick={() => setPromptTab('system')}
                  className={`py-0.5 font-medium transition-colors ${
                    promptTab === 'system' ? 'text-[#111827] underline underline-offset-4' : 'text-[#6B7280] hover:text-[#111827]'
                  }`}
                >
                  System
                </button>
              )}
            </div>
            {activePromptContent && (
              <div className="flex items-center gap-1.5">
                <button
                  type="button"
                  onClick={() => void copyToClipboard(activePromptContent, activePromptLabel)}
                  className="p-1 rounded hover:bg-[#EEF2F5] text-[#6B7280] hover:text-[#111827] transition-colors"
                  title="Copy"
                >
                  <Copy className="w-3 h-3" />
                </button>
                <button
                  type="button"
                  onClick={() =>
                    downloadAsFile(
                      activePromptContent,
                      `${promptTab}-prompt-cycle-${decision.cycle_number}.txt`
                    )
                  }
                  className="p-1 rounded hover:bg-[#EEF2F5] text-[#6B7280] hover:text-[#111827] transition-colors"
                  title="Download"
                >
                  <Download className="w-3 h-3" />
                </button>
              </div>
            )}
          </div>
          {activePromptContent && (
            <div className="p-3 text-[13px] font-mono text-[#111827] whitespace-pre-wrap max-h-80 overflow-y-auto">
              {activePromptContent}
            </div>
          )}
        </div>
      )}

      {/* Execution Logs */}
      {activePanel === 'logs' && hasLogs && (
        <div className="mt-2.5 rounded-md p-3 bg-[#FAFBFB] border border-[#E5E9EC] text-[13px] font-mono space-y-1 text-[#374151]">
          {decision.execution_log.map((log, index) => (
            <div key={`${log}-${index}`}>{log}</div>
          ))}
        </div>
      )}

      {/* Decision Error */}
      {decision.error_message && (
        <div className="mt-2.5 flex items-start gap-2 rounded-md p-2.5 bg-[#FEF2F2] border border-[#FECACA] text-[13px] text-[#B91C1C]">
          <AlertCircle className="w-3.5 h-3.5 mt-0.5 shrink-0" />
          <span>{decision.error_message}</span>
        </div>
      )}
    </div>
  )
}
