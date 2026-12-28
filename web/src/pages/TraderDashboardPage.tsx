import { useEffect, useState } from 'react'
import { mutate } from 'swr'
import {
  LogOut,
  Loader2,
  Eye,
  EyeOff,
  Copy,
  Check,
  Play,
  Square,
  AlertTriangle,
  Layers,
  Activity,
  Bot,
} from 'lucide-react'
import { api } from '../lib/api'
import { EquityChart } from '../components/EquityChart'
import { DecisionCard } from '../components/DecisionCard'
import { PositionHistory } from '../components/PositionHistory'
import { HeaderWaves } from '../components/HeaderWaves'
import { confirmToast, notify } from '../lib/notify'
import { formatPrice, formatQuantity } from '../utils/format'
import { t, pickLang, type Language } from '../i18n/translations'
import { getModelDetailDisplayName } from '../components/traders/utils'
import type {
  SystemStatus,
  AccountInfo,
  Position,
  DecisionRecord,
  TraderInfo,
  Exchange,
  AIModel,
} from '../types'

function getExchangeDisplayNameFromList(
  exchangeId: string | undefined,
  exchanges: Exchange[] | undefined,
  isAdvisory?: boolean,
  initialBalance?: number,
  language?: Language
): string {
  if (!exchangeId) {
    if (isAdvisory) {
      const bal = initialBalance && initialBalance > 0 ? initialBalance : 1000
      return language
        ? pickLang(language, {
            zh: `虚拟账户 (${bal} USDT)`,
            en: `Virtual (${bal} USDT)`,
            ja: `仮想口座 (${bal} USDT)`,
            ko: `가상 계좌 (${bal} USDT)`,
          })
        : `Virtual (${bal} USDT)`
    }
    return 'Unknown'
  }
  const exchange = exchanges?.find((e) => e.id === exchangeId)
  const baseName = !exchange
    ? exchangeId.substring(0, 8).toUpperCase() + '...'
    : exchange.account_name
      ? `${exchange.exchange_type?.toUpperCase() || exchange.name} - ${exchange.account_name}`
      : exchange.exchange_type?.toUpperCase() || exchange.name
  if (isAdvisory && language) {
    return `${baseName} (${pickLang(language, { zh: '只读', en: 'Read-only', ja: '読取専用', ko: '읽기 전용' })})`
  }
  return baseName
}

function isPerpDexExchange(exchangeType: string | undefined): boolean {
  if (!exchangeType) return false
  return exchangeType.toLowerCase() === 'hyperliquid'
}

function getWalletAddress(exchange: Exchange | undefined): string | undefined {
  if (!exchange) return undefined
  if (exchange.exchange_type?.toLowerCase() === 'hyperliquid') {
    return exchange.hyperliquidWalletAddr
  }
  return undefined
}

function truncateAddress(address: string, startLen = 6, endLen = 4): string {
  if (address.length <= startLen + endLen + 3) return address
  return `${address.slice(0, startLen)}...${address.slice(-endLen)}`
}

interface TraderDashboardPageProps {
  selectedTrader?: TraderInfo
  traders?: TraderInfo[]
  tradersError?: Error
  selectedTraderId?: string
  onTraderSelect: (traderId: string) => void
  onNavigateToTraders: () => void
  status?: SystemStatus
  account?: AccountInfo
  positions?: Position[]
  decisions?: DecisionRecord[]
  decisionsLimit: number
  onDecisionsLimitChange: (limit: number) => void
  lastUpdate: string
  language: Language
  exchanges?: Exchange[]
  models?: AIModel[]
}

export function TraderDashboardPage({
  selectedTrader,
  status,
  account,
  positions,
  decisions,
  decisionsLimit,
  onDecisionsLimitChange,
  lastUpdate,
  language,
  traders,
  tradersError,
  selectedTraderId,
  onTraderSelect,
  onNavigateToTraders,
  exchanges,
  models,
}: TraderDashboardPageProps) {
  const [closingPosition, setClosingPosition] = useState<string | null>(null)
  const [togglingStatus, setTogglingStatus] = useState<boolean>(false)
  const [showWalletAddress, setShowWalletAddress] = useState<boolean>(false)
  const [copiedAddress, setCopiedAddress] = useState<boolean>(false)
  const [activeTab, setActiveTab] = useState<'equity' | 'trades' | 'analytics'>('equity')

  const [positionsPageSize, setPositionsPageSize] = useState<number>(20)
  const [positionsCurrentPage, setPositionsCurrentPage] = useState<number>(1)

  const totalPositions = positions?.length || 0
  const totalPositionPages = Math.ceil(totalPositions / positionsPageSize)
  const paginatedPositions =
    positions?.slice(
      (positionsCurrentPage - 1) * positionsPageSize,
      positionsCurrentPage * positionsPageSize
    ) || []

  useEffect(() => {
    setPositionsCurrentPage(1)
  }, [selectedTraderId, positionsPageSize])

  const currentExchange = exchanges?.find((e) => e.id === selectedTrader?.exchange_id)
  const walletAddress = getWalletAddress(currentExchange)
  const isPerpDex = isPerpDexExchange(currentExchange?.exchange_type)

  const handleCopyAddress = async () => {
    if (!walletAddress) return
    try {
      await navigator.clipboard.writeText(walletAddress)
      setCopiedAddress(true)
      setTimeout(() => setCopiedAddress(false), 2000)
    } catch (err) {
      console.error('Failed to copy address:', err)
    }
  }

  const handleClosePosition = async (symbol: string, side: string) => {
    if (!selectedTraderId) return

    const confirmMsg = pickLang(language, {
      zh: `确定要平仓 ${symbol} ${side === 'LONG' ? '多仓' : '空仓'} 吗？`,
      en: `Are you sure you want to close ${symbol} ${side === 'LONG' ? 'LONG' : 'SHORT'} position?`,
      ja: `${symbol} ${side === 'LONG' ? 'ロング' : 'ショート'}ポジションを決済してもよろしいですか？`,
      ko: `${symbol} ${side === 'LONG' ? '롱' : '숏'} 포지션을 청산하시겠습니까?`,
    })

    const confirmed = await confirmToast(confirmMsg, {
      title: pickLang(language, { zh: '确认平仓', en: 'Confirm Close', ja: '決済の確認', ko: '청산 확인' }),
      okText: pickLang(language, { zh: '确认', en: 'Confirm', ja: '確認', ko: '확인' }),
      cancelText: pickLang(language, { zh: '取消', en: 'Cancel', ja: 'キャンセル', ko: '취소' }),
    })

    if (!confirmed) return

    const posKey = `${symbol}:${side}`
    setClosingPosition(posKey)
    try {
      await api.closePosition(selectedTraderId, symbol, side)
      notify.success(
        pickLang(language, {
          zh: '平仓成功',
          en: 'Position closed successfully',
          ja: '決済が完了しました',
          ko: '포지션이 청산되었습니다',
        })
      )
      await Promise.all([
        mutate(`positions-${selectedTraderId}`),
        mutate(`account-${selectedTraderId}`),
        mutate(`equity-history-${selectedTraderId}`),
        mutate((k) => Array.isArray(k) && k[0] === 'position-history' && k[1] === selectedTraderId),
      ])
    } catch (err: unknown) {
      const errorMsg =
        err instanceof Error
          ? err.message
          : pickLang(language, {
              zh: '平仓失败',
              en: 'Failed to close position',
              ja: '決済に失敗しました',
              ko: '포지션 청산에 실패했습니다',
            })
      notify.error(errorMsg)
    } finally {
      setClosingPosition(null)
    }
  }

  const isRunning = status?.is_running ?? selectedTrader?.is_running ?? false

  const handleToggleRunning = async () => {
    if (!selectedTraderId || togglingStatus) return
    setTogglingStatus(true)
    try {
      if (isRunning) {
        await api.stopTrader(selectedTraderId)
        notify.success(
          pickLang(language, {
            zh: '已停止交易员',
            en: 'Trader stopped',
            ja: 'トレーダーを停止しました',
            ko: '트레이더를 중지했습니다',
          })
        )
      } else {
        await api.startTrader(selectedTraderId)
        notify.success(
          pickLang(language, {
            zh: '已启动交易员',
            en: 'Trader started',
            ja: 'トレーダーを起動しました',
            ko: '트레이더를 시작했습니다',
          })
        )
      }
      await Promise.all([
        mutate('traders'),
        mutate(`status-${selectedTraderId}`),
        mutate(`account-${selectedTraderId}`),
        mutate(`positions-${selectedTraderId}`),
      ])
    } catch (err: unknown) {
      const errorMsg =
        err instanceof Error
          ? err.message
          : pickLang(language, {
              zh: '操作失败',
              en: 'Operation failed',
              ja: '操作に失敗しました',
              ko: '작업에 실패했습니다',
            })
      notify.error(errorMsg)
    } finally {
      setTogglingStatus(false)
    }
  }

  if (tradersError) {
    return (
      <div className="min-h-screen bg-[#F4F6F8] text-[#111827] flex items-center justify-center px-4">
        <div className="bg-white border border-[#E5E9EC] rounded-lg p-8 text-center max-w-md w-full">
          <div className="w-10 h-10 rounded-full bg-[#FEF2F2] border border-[#FECACA] flex items-center justify-center mx-auto mb-4">
            <AlertTriangle className="w-5 h-5 text-[#B91C1C]" />
          </div>
          <h2 className="text-base font-semibold text-[#111827] mb-1.5">
            {pickLang(language, {
              zh: '无法连接到服务器',
              en: 'Connection Failed',
              ja: 'サーバーに接続できません',
              ko: '서버에 연결할 수 없습니다',
            })}
          </h2>
          <p className="text-xs text-[#6B7280] mb-5">
            {pickLang(language, {
              zh: '请确认后端服务已启动。',
              en: 'Please check if the backend service is running.',
              ja: 'バックエンドサービスが起動しているか確認してください。',
              ko: '백엔드 서비스가 실행 중인지 확인해 주세요.',
            })}
          </p>
          <button
            type="button"
            onClick={() => window.location.reload()}
            className="px-4 py-2 rounded-md text-xs font-medium bg-[#111827] text-white hover:bg-[#111827] transition-colors"
          >
            {pickLang(language, { zh: '重试', en: 'Retry', ja: '再試行', ko: '다시 시도' })}
          </button>
        </div>
      </div>
    )
  }

  if (traders && traders.length === 0) {
    return (
      <div className="min-h-screen bg-[#F4F6F8] text-[#111827] flex items-center justify-center px-4">
        <div className="bg-white border border-[#E5E9EC] rounded-lg p-8 text-center max-w-md w-full">
          <div className="w-10 h-10 rounded-full bg-[#EEF2F5] border border-[#E5E9EC] flex items-center justify-center mx-auto mb-4">
            <Bot className="w-5 h-5 text-[#6B7280]" />
          </div>
          <h2 className="text-base font-semibold text-[#111827] mb-1.5">
            {t('dashboardEmptyTitle', language)}
          </h2>
          <p className="text-xs text-[#6B7280] mb-5">
            {t('dashboardEmptyDescription', language)}
          </p>
          <button
            type="button"
            onClick={onNavigateToTraders}
            className="px-4 py-2 rounded-md text-xs font-medium bg-[#111827] text-white hover:bg-[#111827] transition-colors"
          >
            {t('goToTradersPage', language)}
          </button>
        </div>
      </div>
    )
  }

  if (!selectedTrader) {
    return (
      <div className="min-h-screen bg-[#F4F6F8] pb-14">
        <div className="max-w-[1600px] mx-auto px-4 md:px-6 pt-5 space-y-4 animate-pulse">
          <div className="bg-white border border-[#E5E9EC] rounded-lg p-5 space-y-4">
            <div className="h-5 w-44 bg-[#E9EDF1] rounded" />
            <div className="grid grid-cols-2 lg:grid-cols-5 gap-4 pt-2 border-t border-[#E9EDF1]">
              {[1, 2, 3, 4, 5].map((i) => (
                <div key={i} className="space-y-2">
                  <div className="h-3 w-20 bg-[#E9EDF1] rounded" />
                  <div className="h-6 w-28 bg-[#EEF2F5] rounded" />
                </div>
              ))}
            </div>
          </div>
          <div className="bg-white border border-[#E5E9EC] rounded-lg h-36" />
          <div className="grid grid-cols-1 xl:grid-cols-12 gap-4">
            <div className="xl:col-span-7 bg-white border border-[#E5E9EC] rounded-lg h-96" />
            <div className="xl:col-span-5 bg-white border border-[#E5E9EC] rounded-lg h-96" />
          </div>
        </div>
      </div>
    )
  }

  const totalOpenNotional = (positions || []).reduce(
    (sum, p) => sum + Math.abs((p.quantity || 0) * (p.mark_price || 0)),
    0
  )
  const unrealizedPnl =
    account?.unrealized_profit ??
    (positions || []).reduce((sum, p) => sum + (p.unrealized_pnl || 0), 0)
  const totalPnl = account?.total_pnl ?? 0
  const totalPnlPct = account?.total_pnl_pct ?? 0
  const freePct =
    account?.available_balance && account?.total_equity
      ? ((account.available_balance / account.total_equity) * 100).toFixed(1)
      : '0.0'
  const activeCount = account?.position_count ?? positions?.length ?? 0

  return (
    <div className="min-h-screen bg-[#F4F6F8] text-[#111827] pb-14">
      <div className="max-w-[1600px] mx-auto px-4 md:px-6 pt-5 space-y-4">
        {/* Layer 1: Unified Trader Command Bar + Horizontal Metric Strip */}
        <section className="relative bg-[#FAFBFB] border border-[#E5E9EC] rounded-lg overflow-hidden">
          <HeaderWaves />
          {/* Command Row */}
          <div className="relative z-10 px-5 py-3.5 border-b border-[#E5E9EC] flex items-center justify-between gap-4 flex-wrap">
            <div className="min-w-0">
              <div className="flex items-center gap-3 flex-wrap">
                <h1 className="text-lg font-semibold tracking-tight text-[#111827] truncate">
                  {selectedTrader.trader_name}
                </h1>
                {selectedTrader.is_advisory && (
                  <span className="inline-flex items-center gap-1 px-2 py-0.5 rounded text-xs font-medium bg-[#EEF2F5] text-[#374151] border border-[#D1D9DF]">
                    <Eye className="w-3 h-3 text-[#6B7280]" />
                    {pickLang(language, {
                      zh: '盯盘 AI · 只读',
                      en: 'Watch AI · Read-only',
                      ja: '監視AI・読取専用',
                      ko: '관망 AI · 읽기 전용',
                    })}
                  </span>
                )}
                <span
                  className={`inline-flex items-center gap-1.5 text-xs font-medium ${
                    isRunning ? 'text-[#15803D]' : 'text-[#6B7280]'
                  }`}
                >
                  <span
                    className={`w-1.5 h-1.5 rounded-full ${
                      isRunning ? 'bg-[#16A34A] animate-pulse' : 'bg-[#9CA3AF]'
                    }`}
                  />
                  {isRunning
                    ? pickLang(language, { zh: '运行中', en: 'Running', ja: '稼働中', ko: '실행 중' })
                    : pickLang(language, { zh: '已停止', en: 'Stopped', ja: '停止中', ko: '중지됨' })}
                </span>
              </div>

              {/* Metadata Line */}
              <div className="mt-1.5 flex items-center gap-x-2.5 gap-y-1 flex-wrap text-[13px] text-[#6B7280] font-mono tabular-nums">
                <span
                  className="text-[#111827] font-medium"
                  title={getModelDetailDisplayName(selectedTrader.ai_model, models)}
                >
                  {getModelDetailDisplayName(selectedTrader.ai_model, models)}
                </span>
                <span className="text-[#D1D9DF]">/</span>
                <span>
                  {getExchangeDisplayNameFromList(
                    selectedTrader.exchange_id,
                    exchanges,
                    selectedTrader.is_advisory,
                    account?.initial_balance ?? selectedTrader.initial_balance,
                    language
                  )}
                </span>
                <span className="text-[#D1D9DF]">/</span>
                <span>{selectedTrader.strategy_name || 'No Strategy'}</span>
                {status && (
                  <>
                    <span className="text-[#D1D9DF] hidden sm:inline">/</span>
                    <span className="hidden sm:inline">
                      {status.call_count} cycles · {status.runtime_minutes}m
                    </span>
                  </>
                )}
                {lastUpdate && (
                  <>
                    <span className="text-[#D1D9DF] hidden md:inline">/</span>
                    <span className="hidden md:inline text-[#6B7280]">
                      {pickLang(language, { zh: '更新', en: 'Updated', ja: '更新', ko: '업데이트' })} {lastUpdate}
                    </span>
                  </>
                )}
                {exchanges && isPerpDex && (
                  <>
                    <span className="text-[#D1D9DF]">/</span>
                    {walletAddress ? (
                      <span className="inline-flex items-center gap-1 text-[#6B7280]">
                        <span>{showWalletAddress ? walletAddress : truncateAddress(walletAddress)}</span>
                        <button
                          type="button"
                          onClick={() => setShowWalletAddress(!showWalletAddress)}
                          className="p-0.5 rounded hover:bg-[#EEF2F5] text-[#6B7280] hover:text-[#111827]"
                          title={
                            showWalletAddress
                              ? pickLang(language, { zh: '隐藏地址', en: 'Hide address', ja: 'アドレスを非表示', ko: '주소 숨기기' })
                              : pickLang(language, { zh: '显示完整地址', en: 'Show full address', ja: '完全なアドレスを表示', ko: '전체 주소 보기' })
                          }
                        >
                          {showWalletAddress ? <EyeOff className="w-3 h-3" /> : <Eye className="w-3 h-3" />}
                        </button>
                        <button
                          type="button"
                          onClick={handleCopyAddress}
                          className="p-0.5 rounded hover:bg-[#EEF2F5] text-[#6B7280] hover:text-[#111827]"
                          title={pickLang(language, { zh: '复制地址', en: 'Copy address', ja: 'アドレスをコピー', ko: '주소 복사' })}
                        >
                          {copiedAddress ? (
                            <Check className="w-3 h-3 text-[#15803D]" />
                          ) : (
                            <Copy className="w-3 h-3" />
                          )}
                        </button>
                      </span>
                    ) : (
                      <span className="text-[#6B7280]">
                        {pickLang(language, { zh: '未配置地址', en: 'No address configured', ja: 'アドレス未設定', ko: '설정된 주소 없음' })}
                      </span>
                    )}
                  </>
                )}
              </div>
            </div>

            {/* Controls */}
            <div className="flex items-center gap-2.5 flex-wrap">
              {traders && traders.length > 0 && (
                <select
                  value={selectedTraderId}
                  onChange={(e) => onTraderSelect(e.target.value)}
                  className="bg-[#FAFBFB] border border-[#E5E9EC] rounded-md px-3 py-1.5 text-[13px] font-medium text-[#111827] focus:outline-none focus:border-[#111827] cursor-pointer"
                >
                  {traders.map((trader) => (
                    <option key={trader.trader_id} value={trader.trader_id}>
                      {trader.trader_name}
                      {trader.is_advisory
                        ? pickLang(language, { zh: ' [盯盘]', en: ' [Watch]', ja: ' [監視]', ko: ' [관망]' })
                        : ''}
                    </option>
                  ))}
                </select>
              )}

              <button
                type="button"
                onClick={() => void handleToggleRunning()}
                disabled={togglingStatus}
                className={`px-3.5 py-1.5 rounded-md text-[13px] font-medium inline-flex items-center gap-1.5 transition-colors disabled:opacity-50 ${
                  isRunning
                    ? 'bg-white text-[#111827] border border-[#D1D9DF] hover:border-[#B91C1C] hover:text-[#B91C1C] hover:bg-[#FEF2F2]'
                    : 'bg-[#111827] text-white hover:bg-[#111827]'
                }`}
              >
                {togglingStatus ? (
                  <Loader2 className="w-3.5 h-3.5 animate-spin" />
                ) : isRunning ? (
                  <Square className="w-3 h-3" />
                ) : (
                  <Play className="w-3 h-3" />
                )}
                {isRunning
                  ? pickLang(language, { zh: '停止', en: 'Stop', ja: '停止', ko: '중지' })
                  : pickLang(language, { zh: '启动', en: 'Start', ja: '起動', ko: '시작' })}
              </button>
            </div>
          </div>

          {/* Horizontal Metric Strip */}
          <div className="relative z-10 grid grid-cols-2 sm:grid-cols-3 lg:grid-cols-5 divide-y sm:divide-y-0 sm:divide-x divide-[#E9EDF1]">
            {/* Total Equity */}
            <div className="px-5 py-4">
              <div className="text-xs font-medium text-[#6B7280] mb-1">
                {t('totalEquity', language)}
              </div>
              <div className="flex items-baseline gap-1 font-mono tabular-nums">
                <span className="text-2xl font-semibold text-[#111827] tracking-tight">
                  {account?.total_equity?.toFixed(2) || '0.00'}
                </span>
                <span className="text-xs text-[#6B7280]">USDT</span>
              </div>
              <div className="text-xs font-mono tabular-nums text-[#6B7280] mt-0.5">
                {pickLang(language, { zh: '初始', en: 'Init', ja: '初期', ko: '초기' })}{' '}
                {account?.initial_balance?.toFixed(2) || '0.00'}
              </div>
            </div>

            {/* Available */}
            <div className="px-5 py-4">
              <div className="text-xs font-medium text-[#6B7280] mb-1">
                {t('availableBalance', language)}
              </div>
              <div className="flex items-baseline gap-1 font-mono tabular-nums">
                <span className="text-2xl font-semibold text-[#111827] tracking-tight">
                  {account?.available_balance?.toFixed(2) || '0.00'}
                </span>
                <span className="text-xs text-[#6B7280]">USDT</span>
              </div>
              <div className="text-xs font-mono tabular-nums text-[#6B7280] mt-0.5">
                {freePct}% {t('free', language)}
              </div>
            </div>

            {/* Total P&L */}
            <div className="px-5 py-4">
              <div className="text-xs font-medium text-[#6B7280] mb-1">
                {t('totalPnL', language)}
              </div>
              <div className="flex items-baseline gap-1 font-mono tabular-nums">
                <span
                  className={`text-2xl font-semibold tracking-tight ${
                    totalPnl >= 0 ? 'text-[#15803D]' : 'text-[#B91C1C]'
                  }`}
                >
                  {totalPnl >= 0 ? '+' : ''}
                  {totalPnl.toFixed(2)}
                </span>
                <span className="text-xs text-[#6B7280]">USDT</span>
              </div>
              <div
                className={`text-xs font-mono tabular-nums font-medium mt-0.5 ${
                  totalPnl >= 0 ? 'text-[#15803D]' : 'text-[#B91C1C]'
                }`}
              >
                {totalPnl >= 0 ? '+' : ''}
                {totalPnlPct.toFixed(2)}%
              </div>
            </div>

            {/* Unrealized P&L */}
            <div className="px-5 py-4">
              <div className="text-xs font-medium text-[#6B7280] mb-1">
                {pickLang(language, { zh: '未实现盈亏', en: 'Unrealized P&L', ja: '含み損益', ko: '미실현 손익' })}
              </div>
              <div className="flex items-baseline gap-1 font-mono tabular-nums">
                <span
                  className={`text-2xl font-semibold tracking-tight ${
                    unrealizedPnl >= 0 ? 'text-[#15803D]' : 'text-[#B91C1C]'
                  }`}
                >
                  {unrealizedPnl >= 0 ? '+' : ''}
                  {unrealizedPnl.toFixed(2)}
                </span>
                <span className="text-xs text-[#6B7280]">USDT</span>
              </div>
              <div className="text-xs font-mono tabular-nums text-[#6B7280] mt-0.5">
                {pickLang(language, { zh: '敞口', en: 'Exp', ja: '建玉', ko: '노출' })}{' '}
                {totalOpenNotional.toFixed(2)} USDT
              </div>
            </div>

            {/* Margin & Active */}
            <div className="px-5 py-4 col-span-2 sm:col-span-1">
              <div className="text-xs font-medium text-[#6B7280] mb-1">
                {t('margin', language)} / {t('positions', language)}
              </div>
              <div className="flex items-baseline gap-1 font-mono tabular-nums">
                <span className="text-2xl font-semibold text-[#111827] tracking-tight">
                  {account?.margin_used_pct?.toFixed(1) || '0.0'}%
                </span>
              </div>
              <div className="text-xs font-mono tabular-nums text-[#6B7280] mt-0.5">
                {activeCount} {t('active', language)}
              </div>
            </div>
          </div>
        </section>

        {/* Layer 2: Full-Width Open Positions Panel */}
        <section className="bg-white border border-[#E5E9EC] rounded-lg overflow-hidden">
          <div className="px-5 py-3 border-b border-[#E5E9EC] flex items-center justify-between flex-wrap gap-3">
            <div className="flex items-center gap-2.5">
              <h2 className="text-[15px] font-semibold text-[#111827]">
                {t('currentPositions', language)}
              </h2>
              <span className="font-mono text-xs tabular-nums bg-[#EEF2F5] text-[#6B7280] border border-[#E5E9EC] px-2 py-0.5 rounded">
                {totalPositions}
              </span>
            </div>

            {positions && positions.length > 0 && (
              <div className="font-mono tabular-nums text-[13px] text-[#6B7280] flex items-center gap-3">
                <span>
                  {pickLang(language, { zh: '总敞口', en: 'Exposure', ja: '建玉合計', ko: '총 노출' })}:{' '}
                  <span className="text-[#111827] font-medium">{totalOpenNotional.toFixed(2)} USDT</span>
                </span>
                <span className="text-[#D1D9DF]">·</span>
                <span>
                  {pickLang(language, { zh: '未实现盈亏', en: 'uPnL', ja: '未実現損益', ko: '미실현 손익' })}:{' '}
                  <span className={`font-semibold ${unrealizedPnl >= 0 ? 'text-[#15803D]' : 'text-[#B91C1C]'}`}>
                    {unrealizedPnl >= 0 ? '+' : ''}
                    {unrealizedPnl.toFixed(2)} USDT
                  </span>
                </span>
              </div>
            )}
          </div>

          {positions && positions.length > 0 ? (
            <>
              <div className="overflow-x-auto">
                <table className="w-full text-[13px] font-mono tabular-nums">
                  <thead>
                    <tr className="bg-[#FAFBFB] border-b border-[#E5E9EC] text-xs font-medium text-[#6B7280] uppercase">
                      <th className="py-2.5 px-4 text-left whitespace-nowrap">{t('symbol', language)}</th>
                      <th className="py-2.5 px-3 text-center whitespace-nowrap">{t('side', language)}</th>
                      <th className="py-2.5 px-3 text-right whitespace-nowrap">{pickLang(language, { zh: '数量', en: 'Qty', ja: '数量', ko: '수량' })}</th>
                      <th className="py-2.5 px-3 text-right whitespace-nowrap">{pickLang(language, { zh: '价值', en: 'Value', ja: '価値', ko: '가치' })}</th>
                      <th className="py-2.5 px-3 text-right whitespace-nowrap">{pickLang(language, { zh: '入场价', en: 'Entry', ja: 'エントリー', ko: '진입가' })}</th>
                      <th className="py-2.5 px-3 text-right whitespace-nowrap">{pickLang(language, { zh: '标记价', en: 'Mark', ja: 'マーク', ko: '마크 가격' })}</th>
                      <th className="py-2.5 px-3 text-center whitespace-nowrap">{pickLang(language, { zh: '杠杆', en: 'Lev.', ja: 'レバ', ko: '레버리지' })}</th>
                      <th className="py-2.5 px-3 text-right whitespace-nowrap">{pickLang(language, { zh: '强平价', en: 'Liq.', ja: '清算価格', ko: '청산가' })}</th>
                      <th className="py-2.5 px-3 text-right whitespace-nowrap">
                        {pickLang(language, { zh: '止盈 / 止损', en: 'TP / SL', ja: '利確 / 損切', ko: '익절 / 손절' })}
                      </th>
                      <th className="py-2.5 px-3 text-center whitespace-nowrap">
                        {pickLang(language, { zh: '未实现盈亏 (ROE)', en: 'uPnL (ROE)', ja: '未実現損益 (ROE)', ko: '미실현 손익 (ROE)' })}
                      </th>
                      <th className="py-2.5 px-4 text-center whitespace-nowrap">{pickLang(language, { zh: '操作', en: 'Action', ja: '操作', ko: '작업' })}</th>
                    </tr>
                  </thead>
                  <tbody>
                    {paginatedPositions.map((pos, i) => {
                      const posKey = `${pos.symbol}:${pos.side.toUpperCase()}`
                      const isLong = pos.side === 'long'
                      const roe = pos.unrealized_pnl_pct ?? 0
                      const pnlPositive = pos.unrealized_pnl >= 0
                      return (
                        <tr
                          key={`${posKey}-${i}`}
                          className="border-b border-[#E9EDF1] last:border-b-0 hover:bg-[#FAFBFB] transition-colors"
                        >
                          <td className="py-2.5 px-4 font-semibold text-[#111827] whitespace-nowrap">
                            {pos.symbol}
                          </td>
                          <td className="py-2.5 px-3 text-center whitespace-nowrap">
                            <span
                              className={`inline-block px-2 py-0.5 rounded text-xs font-semibold uppercase border ${
                                isLong
                                  ? 'bg-[#F0FDF4] text-[#15803D] border-[#BBF7D0]'
                                  : 'bg-[#FEF2F2] text-[#B91C1C] border-[#FECACA]'
                              }`}
                            >
                              {t(isLong ? 'long' : 'short', language)}
                            </span>
                          </td>
                          <td className="py-2.5 px-3 text-right text-[#111827] whitespace-nowrap">
                            {formatQuantity(pos.quantity)}
                          </td>
                          <td className="py-2.5 px-3 text-right text-[#111827] font-medium whitespace-nowrap">
                            {(pos.quantity * pos.mark_price).toFixed(2)}
                          </td>
                          <td className="py-2.5 px-3 text-right text-[#111827] whitespace-nowrap">
                            {formatPrice(pos.entry_price)}
                          </td>
                          <td className="py-2.5 px-3 text-right text-[#111827] whitespace-nowrap">
                            {formatPrice(pos.mark_price)}
                          </td>
                          <td className="py-2.5 px-3 text-center text-[#6B7280] whitespace-nowrap">
                            {pos.leverage}x
                          </td>
                          <td className="py-2.5 px-3 text-right text-[#6B7280] whitespace-nowrap">
                            {formatPrice(pos.liquidation_price)}
                          </td>
                          <td className="py-2.5 px-3 text-right whitespace-nowrap">
                            <div className="flex flex-col items-end leading-tight text-xs">
                              <span className={pos.take_profit_price && pos.take_profit_price > 0 ? 'text-[#15803D]' : 'text-[#9CA3AF]'}>
                                {pickLang(language, { zh: '止盈', en: 'TP', ja: '利確', ko: '익절' })}{' '}
                                {pos.take_profit_price && pos.take_profit_price > 0 ? formatPrice(pos.take_profit_price) : '-'}
                              </span>
                              <span className={pos.stop_loss_price && pos.stop_loss_price > 0 ? 'text-[#B91C1C]' : 'text-[#9CA3AF]'}>
                                {pickLang(language, { zh: '止损', en: 'SL', ja: '損切', ko: '손절' })}{' '}
                                {pos.stop_loss_price && pos.stop_loss_price > 0 ? formatPrice(pos.stop_loss_price) : '-'}
                              </span>
                            </div>
                          </td>
                          <td className="py-2.5 px-3 text-center whitespace-nowrap">
                            <div className={`font-semibold ${pnlPositive ? 'text-[#15803D]' : 'text-[#B91C1C]'}`}>
                              {pnlPositive ? '+' : ''}
                              {pos.unrealized_pnl.toFixed(2)}
                            </div>
                            <div className={`text-xs ${roe >= 0 ? 'text-[#15803D]' : 'text-[#B91C1C]'}`}>
                              {roe >= 0 ? '+' : ''}
                              {roe.toFixed(2)}%
                            </div>
                          </td>
                          <td className="py-2.5 px-4 text-center whitespace-nowrap">
                            {selectedTrader.is_advisory ? (
                              <span className="inline-flex items-center px-2 py-0.5 rounded text-xs font-sans text-[#6B7280] bg-[#EEF2F5] border border-[#E5E9EC]">
                                {pickLang(language, { zh: '只读', en: 'Read-only', ja: '読取専用', ko: '읽기 전용' })}
                              </span>
                            ) : (
                              <button
                                type="button"
                                onClick={(e) => {
                                  e.stopPropagation()
                                  handleClosePosition(pos.symbol, pos.side.toUpperCase())
                                }}
                                disabled={closingPosition === posKey}
                                className="inline-flex items-center gap-1 px-2.5 py-1 rounded text-xs font-sans font-medium border border-[#E5E9EC] bg-white text-[#6B7280] hover:border-[#B91C1C] hover:text-[#B91C1C] hover:bg-[#FEF2F2] transition-colors disabled:opacity-50 disabled:cursor-not-allowed"
                                title={pickLang(language, { zh: '平仓', en: 'Close Position', ja: 'ポジション決済', ko: '포지션 청산' })}
                              >
                                {closingPosition === posKey ? (
                                  <Loader2 className="w-3 h-3 animate-spin" />
                                ) : (
                                  <LogOut className="w-3 h-3" />
                                )}
                                {pickLang(language, { zh: '平仓', en: 'Close', ja: '決済', ko: '청산' })}
                              </button>
                            )}
                          </td>
                        </tr>
                      )
                    })}
                  </tbody>
                </table>
              </div>

              {totalPositions > 10 && (
                <div className="flex flex-wrap items-center justify-between gap-3 px-5 py-3 text-xs border-t border-[#E9EDF1] bg-[#FAFBFB]/50 text-[#6B7280]">
                  <span className="font-mono tabular-nums">
                    {pickLang(language, {
                      zh: `显示 ${paginatedPositions.length} / ${totalPositions} 个持仓`,
                      en: `Showing ${paginatedPositions.length} of ${totalPositions} positions`,
                      ja: `${totalPositions}件中 ${paginatedPositions.length}件を表示`,
                      ko: `전체 ${totalPositions}개 중 ${paginatedPositions.length}개 표시`,
                    })}
                  </span>
                  <div className="flex items-center gap-3">
                    <div className="flex items-center gap-1.5">
                      <span>{pickLang(language, { zh: '每页', en: 'Per page', ja: '表示件数', ko: '페이지당' })}:</span>
                      <select
                        value={positionsPageSize}
                        onChange={(e) => setPositionsPageSize(Number(e.target.value))}
                        className="bg-white border border-[#E5E9EC] rounded px-2 py-1 text-xs font-mono text-[#111827] focus:outline-none focus:border-[#111827]"
                      >
                        <option value={20}>20</option>
                        <option value={50}>50</option>
                        <option value={100}>100</option>
                      </select>
                    </div>
                    {totalPositionPages > 1 && (
                      <div className="flex items-center gap-1 font-mono tabular-nums">
                        {['«', '‹', `${positionsCurrentPage} / ${totalPositionPages}`, '›', '»'].map((label, idx) => {
                          const isText = idx === 2
                          if (isText) {
                            return (
                              <span key={idx} className="px-2.5 text-[#111827] font-medium">
                                {label}
                              </span>
                            )
                          }
                          let onClick = () => {}
                          let disabled = false
                          if (idx === 0) {
                            onClick = () => setPositionsCurrentPage(1)
                            disabled = positionsCurrentPage === 1
                          }
                          if (idx === 1) {
                            onClick = () => setPositionsCurrentPage((p) => Math.max(1, p - 1))
                            disabled = positionsCurrentPage === 1
                          }
                          if (idx === 3) {
                            onClick = () => setPositionsCurrentPage((p) => Math.min(totalPositionPages, p + 1))
                            disabled = positionsCurrentPage === totalPositionPages
                          }
                          if (idx === 4) {
                            onClick = () => setPositionsCurrentPage(totalPositionPages)
                            disabled = positionsCurrentPage === totalPositionPages
                          }
                          return (
                            <button
                              key={idx}
                              type="button"
                              onClick={onClick}
                              disabled={disabled}
                              className="px-2 py-1 rounded border border-[#E5E9EC] bg-white text-[#111827] hover:bg-[#EEF2F5] disabled:opacity-35 disabled:cursor-not-allowed text-xs"
                            >
                              {label}
                            </button>
                          )
                        })}
                      </div>
                    )}
                  </div>
                </div>
              )}
            </>
          ) : (
            <div className="px-5 py-4 flex items-center gap-2.5 text-[13px] text-[#6B7280]">
              <Layers className="w-4 h-4 text-[#9CA3AF] shrink-0" />
              <span className="font-medium text-[#6B7280]">{t('noPositions', language)}</span>
              <span className="text-[#D1D9DF]">·</span>
              <span>{t('noActivePositions', language)}</span>
            </div>
          )}
        </section>

        {/* Layer 3: Analytical Workspace (7fr) + AI Decision Timeline (6fr) */}
        <div className="grid grid-cols-1 xl:grid-cols-[7fr_6fr] gap-4 items-start">
          {/* Left Workspace */}
          <section className="min-w-0 bg-white border border-[#E5E9EC] rounded-lg overflow-hidden">
            <div className="px-5 border-b border-[#E5E9EC] flex items-center gap-6 text-[13px] overflow-x-auto">
              {(
                [
                  { id: 'equity', label: t('accountEquityCurve', language) },
                  {
                    id: 'trades',
                    label: pickLang(language, { zh: '历史成交', en: 'Trade History', ja: '取引履歴', ko: '거래 내역' }),
                  },
                  {
                    id: 'analytics',
                    label: pickLang(language, { zh: '绩效复盘', en: 'Performance', ja: 'パフォーマンス', ko: '성과 분석' }),
                  },
                ] as const
              ).map((tab) => {
                const isActive = activeTab === tab.id
                return (
                  <button
                    key={tab.id}
                    type="button"
                    onClick={() => setActiveTab(tab.id)}
                    className={`py-3 border-b-2 -mb-px whitespace-nowrap transition-colors ${
                      isActive
                        ? 'text-[#111827] font-semibold border-[#111827]'
                        : 'text-[#6B7280] hover:text-[#111827] border-transparent'
                    }`}
                  >
                    {tab.label}
                  </button>
                )
              })}
            </div>

            <div>
              {activeTab === 'equity' && (
                <EquityChart traderId={selectedTrader.trader_id} embedded />
              )}
              {activeTab === 'trades' && selectedTraderId && (
                <PositionHistory traderId={selectedTraderId} view="trades" embedded />
              )}
              {activeTab === 'analytics' && selectedTraderId && (
                <PositionHistory traderId={selectedTraderId} view="analytics" embedded />
              )}
            </div>
          </section>

          {/* Right AI Decision Timeline */}
          <section className="min-w-0 bg-white border border-[#E5E9EC] rounded-lg overflow-hidden flex flex-col xl:sticky xl:top-20">
            <div className="px-5 py-3 border-b border-[#E5E9EC] flex items-center justify-between gap-3 shrink-0">
              <div className="flex items-center gap-2">
                <h2 className="text-[15px] font-semibold text-[#111827]">
                  {t('recentDecisions', language)}
                </h2>
                {decisions && decisions.length > 0 && (
                  <span className="font-mono text-xs tabular-nums bg-[#EEF2F5] text-[#6B7280] border border-[#E5E9EC] px-1.5 py-0.5 rounded">
                    {decisions.length}
                  </span>
                )}
              </div>

              <select
                value={decisionsLimit}
                onChange={(e) => onDecisionsLimitChange(Number(e.target.value))}
                className="bg-[#FAFBFB] border border-[#E5E9EC] rounded-md px-2 py-1 text-xs font-mono text-[#111827] focus:outline-none focus:border-[#111827] cursor-pointer"
              >
                <option value={5}>5</option>
                <option value={10}>10</option>
                <option value={20}>20</option>
                <option value={50}>50</option>
                <option value={100}>100</option>
              </select>
            </div>

            <div className="divide-y divide-[#E9EDF1] overflow-y-auto max-h-[720px]">
              {decisions && decisions.length > 0 ? (
                decisions.map((decision, i) => (
                  <DecisionCard
                    key={`${decision.cycle_number}-${i}`}
                    decision={decision}
                    language={language}
                    isAdvisory={Boolean(selectedTrader.is_advisory)}
                  />
                ))
              ) : (
                <div className="py-16 px-6 text-center">
                  <Activity className="w-6 h-6 text-[#9CA3AF] mx-auto mb-2.5" />
                  <div className="text-sm font-medium text-[#111827]">
                    {t('noDecisionsYet', language)}
                  </div>
                  <div className="text-xs text-[#6B7280] mt-1">
                    {t('aiDecisionsWillAppear', language)}
                  </div>
                </div>
              )}
            </div>
          </section>
        </div>
      </div>
    </div>
  )
}
