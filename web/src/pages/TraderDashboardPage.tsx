import { useEffect, useState } from 'react'
import { mutate } from 'swr'
import { api } from '../lib/api'
import { EquityChart } from '../components/EquityChart'
import { DecisionCard } from '../components/DecisionCard'
import { PositionHistory } from '../components/PositionHistory'
import { confirmToast, notify } from '../lib/notify'
import { formatPrice, formatQuantity } from '../utils/format'
import { t, pickLang, type Language } from '../i18n/translations'
import { LogOut, Loader2, Eye, EyeOff, Copy, Check, Play, Square } from 'lucide-react'
import { DeepVoidBackground } from '../components/DeepVoidBackground'
import type {
    SystemStatus,
    AccountInfo,
    Position,
    DecisionRecord,
    TraderInfo,
    Exchange,
} from '../types'

// --- Helper Functions ---

// 获取友好的AI模型名称
function getModelDisplayName(modelId: string): string {
    switch (modelId.toLowerCase()) {
        case 'deepseek':
            return 'DeepSeek'
        case 'qwen':
            return 'Qwen'
        case 'claude':
            return 'Claude'
        case 'openai':
            return 'OpenAI'
        case 'gemini':
            return 'Gemini'
        case 'grok':
            return 'Grok'
        case 'kimi':
            return 'Kimi'
        case 'minimax':
            return 'MiniMax'
        default:
            return modelId
    }
}

// Helper function to get exchange display name from exchange ID (UUID)
function getExchangeDisplayNameFromList(
    exchangeId: string | undefined,
    exchanges: Exchange[] | undefined
): string {
    if (!exchangeId) return 'Unknown'
    const exchange = exchanges?.find((e) => e.id === exchangeId)
    if (!exchange) return exchangeId.substring(0, 8).toUpperCase() + '...'
    const typeName = exchange.exchange_type?.toUpperCase() || exchange.name
    return exchange.account_name
        ? `${typeName} - ${exchange.account_name}`
        : typeName
}

// Helper function to check if exchange is a perp-dex type (wallet-based)
function isPerpDexExchange(exchangeType: string | undefined): boolean {
    if (!exchangeType) return false
    return exchangeType.toLowerCase() === 'hyperliquid'
}

// Helper function to get wallet address for perp-dex exchanges
function getWalletAddress(exchange: Exchange | undefined): string | undefined {
    if (!exchange) return undefined
    if (exchange.exchange_type?.toLowerCase() === 'hyperliquid') {
        return exchange.hyperliquidWalletAddr
    }
    return undefined
}

// Helper function to truncate wallet address for display
function truncateAddress(address: string, startLen = 6, endLen = 4): string {
    if (address.length <= startLen + endLen + 3) return address
    return `${address.slice(0, startLen)}...${address.slice(-endLen)}`
}

// --- Components ---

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
}: TraderDashboardPageProps) {
    const [closingPosition, setClosingPosition] = useState<string | null>(null)
    const [togglingStatus, setTogglingStatus] = useState<boolean>(false)
    const [showWalletAddress, setShowWalletAddress] = useState<boolean>(false)
    const [copiedAddress, setCopiedAddress] = useState<boolean>(false)

    // Current positions pagination
    const [positionsPageSize, setPositionsPageSize] = useState<number>(20)
    const [positionsCurrentPage, setPositionsCurrentPage] = useState<number>(1)

    // Calculate paginated positions
    const totalPositions = positions?.length || 0
    const totalPositionPages = Math.ceil(totalPositions / positionsPageSize)
    const paginatedPositions = positions?.slice(
        (positionsCurrentPage - 1) * positionsPageSize,
        positionsCurrentPage * positionsPageSize
    ) || []

    // Reset page when positions change
    useEffect(() => {
        setPositionsCurrentPage(1)
    }, [selectedTraderId, positionsPageSize])

    // Get current exchange info for perp-dex wallet display
    const currentExchange = exchanges?.find(
        (e) => e.id === selectedTrader?.exchange_id
    )
    const walletAddress = getWalletAddress(currentExchange)
    const isPerpDex = isPerpDexExchange(currentExchange?.exchange_type)

    // Copy wallet address to clipboard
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

    // 平仓操作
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
                pickLang(language, { zh: '平仓成功', en: 'Position closed successfully', ja: '決済が完了しました', ko: '포지션이 청산되었습니다' })
            )
            // 使用 SWR mutate 刷新持仓、账户、净值曲线与历史持仓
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
                    : pickLang(language, { zh: '平仓失败', en: 'Failed to close position', ja: '決済に失敗しました', ko: '포지션 청산에 실패했습니다' })
            notify.error(errorMsg)
        } finally {
            setClosingPosition(null)
        }
    }

    const isRunning = status?.is_running ?? selectedTrader?.is_running ?? false

    // 启动 / 停止交易员
    const handleToggleRunning = async () => {
        if (!selectedTraderId || togglingStatus) return
        setTogglingStatus(true)
        try {
            if (isRunning) {
                await api.stopTrader(selectedTraderId)
                notify.success(
                    pickLang(language, { zh: '已停止交易员', en: 'Trader stopped', ja: 'トレーダーを停止しました', ko: '트레이더를 중지했습니다' })
                )
            } else {
                await api.startTrader(selectedTraderId)
                notify.success(
                    pickLang(language, { zh: '已启动交易员', en: 'Trader started', ja: 'トレーダーを起動しました', ko: '트레이더를 시작했습니다' })
                )
            }
            await Promise.all([
                mutate('traders'),
                mutate(`status-${selectedTraderId}`),
            ])
        } catch (err: unknown) {
            const errorMsg =
                err instanceof Error
                    ? err.message
                    : pickLang(language, { zh: '操作失败', en: 'Operation failed', ja: '操作に失敗しました', ko: '작업에 실패했습니다' })
            notify.error(errorMsg)
        } finally {
            setTogglingStatus(false)
        }
    }

    // If API failed with error, show empty state (likely backend not running)
    if (tradersError) {
        return (
            <div className="flex items-center justify-center min-h-[60vh] relative z-10">
                <div className="text-center max-w-md mx-auto px-6">
                    <div
                        className="w-24 h-24 mx-auto mb-6 rounded-full flex items-center justify-center nofx-glass"
                        style={{
                            background: 'rgba(240, 185, 11, 0.1)',
                            borderColor: 'rgba(240, 185, 11, 0.3)',
                        }}
                    >
                        <svg
                            className="w-12 h-12 text-nofx-gold"
                            fill="none"
                            viewBox="0 0 24 24"
                            stroke="currentColor"
                        >
                            <path
                                strokeLinecap="round"
                                strokeLinejoin="round"
                                strokeWidth={2}
                                d="M12 9v2m0 4h.01m-6.938 4h13.856c1.54 0 2.502-1.667 1.732-3L13.732 4c-.77-1.333-2.694-1.333-3.464 0L3.34 16c-.77 1.333.192 3 1.732 3z"
                            />
                        </svg>
                    </div>
                    <h2 className="text-2xl font-bold mb-3 text-nofx-text-main">
                        {pickLang(language, { zh: '无法连接到服务器', en: 'Connection Failed', ja: 'サーバーに接続できません', ko: '서버에 연결할 수 없습니다' })}
                    </h2>
                    <p className="text-base mb-6 text-nofx-text-muted">
                        {pickLang(language, {
                            zh: '请确认后端服务已启动。',
                            en: 'Please check if the backend service is running.',
                            ja: 'バックエンドサービスが起動しているか確認してください。',
                            ko: '백엔드 서비스가 실행 중인지 확인해 주세요.',
                        })}
                    </p>
                    <button
                        onClick={() => window.location.reload()}
                        className="px-6 py-3 rounded-lg font-semibold transition-all hover:scale-105 active:scale-95 nofx-glass border border-nofx-gold/30 text-nofx-gold hover:bg-nofx-gold/10"
                    >
                        {pickLang(language, { zh: '重试', en: 'Retry', ja: '再試行', ko: '다시 시도' })}
                    </button>
                </div>
            </div>
        )
    }

    // If traders is loaded and empty, show empty state
    if (traders && traders.length === 0) {
        return (
            <div className="flex items-center justify-center min-h-[60vh] relative z-10">
                <div className="text-center max-w-md mx-auto px-6">
                    <div
                        className="w-24 h-24 mx-auto mb-6 rounded-full flex items-center justify-center nofx-glass"
                        style={{
                            background: 'rgba(240, 185, 11, 0.1)',
                            borderColor: 'rgba(240, 185, 11, 0.3)',
                        }}
                    >
                        <svg
                            className="w-12 h-12 text-nofx-gold"
                            fill="none"
                            viewBox="0 0 24 24"
                            stroke="currentColor"
                        >
                            <path
                                strokeLinecap="round"
                                strokeLinejoin="round"
                                strokeWidth={2}
                                d="M9.75 17L9 20l-1 1h8l-1-1-.75-3M3 13h18M5 17h14a2 2 0 002-2V5a2 2 0 00-2-2H5a2 2 0 00-2 2v10a2 2 0 002 2z"
                            />
                        </svg>
                    </div>
                    <h2 className="text-2xl font-bold mb-3 text-nofx-text-main">
                        {t('dashboardEmptyTitle', language)}
                    </h2>
                    <p className="text-base mb-6 text-nofx-text-muted">
                        {t('dashboardEmptyDescription', language)}
                    </p>
                    <button
                        onClick={onNavigateToTraders}
                        className="px-6 py-3 rounded-lg font-semibold transition-all hover:scale-105 active:scale-95 nofx-glass border border-nofx-gold/30 text-nofx-gold hover:bg-nofx-gold/10"
                    >
                        {t('goToTradersPage', language)}
                    </button>
                </div>
            </div>
        )
    }

    // If traders is still loading or selectedTrader is not ready, show skeleton
    if (!selectedTrader) {
        return (
            <div className="space-y-6 relative z-10">
                <div className="nofx-glass p-6 animate-pulse">
                    <div className="h-8 w-48 mb-3 bg-nofx-bg/50 rounded"></div>
                    <div className="flex gap-4">
                        <div className="h-4 w-32 bg-nofx-bg/50 rounded"></div>
                        <div className="h-4 w-24 bg-nofx-bg/50 rounded"></div>
                        <div className="h-4 w-28 bg-nofx-bg/50 rounded"></div>
                    </div>
                </div>
                <div className="grid grid-cols-1 md:grid-cols-4 gap-4">
                    {[1, 2, 3, 4].map((i) => (
                        <div key={i} className="nofx-glass p-5 animate-pulse">
                            <div className="h-4 w-24 mb-3 bg-nofx-bg/50 rounded"></div>
                            <div className="h-8 w-32 bg-nofx-bg/50 rounded"></div>
                        </div>
                    ))}
                </div>
                <div className="nofx-glass p-6 animate-pulse">
                    <div className="h-6 w-40 mb-4 bg-nofx-bg/50 rounded"></div>
                    <div className="h-64 w-full bg-nofx-bg/50 rounded"></div>
                </div>
            </div>
        )
    }

    return (
        <DeepVoidBackground className="min-h-screen pb-12" disableAnimation>
            <div className="w-full px-4 md:px-8 relative z-10 pt-6">
                {/* Trader Header */}
                <div
                    className="mb-6 rounded-xl p-6 animate-scale-in bg-white border border-slate-200 shadow-sm"
                >
                    <div className="flex items-start justify-between mb-4 gap-4 flex-wrap">
                        <div className="flex flex-col">
                            <div className="flex items-center gap-3 flex-wrap">
                                <span className="text-3xl tracking-tight text-slate-900 font-semibold">
                                    {selectedTrader.trader_name}
                                </span>
                                <span
                                    className={`inline-flex items-center gap-1.5 px-2.5 py-0.5 rounded-full text-xs font-semibold border ${isRunning
                                        ? 'bg-emerald-50 text-emerald-700 border-emerald-200'
                                        : 'bg-slate-100 text-slate-600 border-slate-200'
                                        }`}
                                >
                                    <span className={`w-1.5 h-1.5 rounded-full ${isRunning ? 'bg-emerald-500 animate-pulse' : 'bg-slate-400'}`} />
                                    {isRunning
                                        ? pickLang(language, { zh: '运行中', en: 'Running', ja: '稼働中', ko: '실행 중' })
                                        : pickLang(language, { zh: '已停止', en: 'Stopped', ja: '停止中', ko: '중지됨' })}
                                </span>
                            </div>
                            <span className="text-xs font-mono text-slate-500 flex items-center gap-2 mt-1">
                                <div className="w-1.5 h-1.5 bg-blue-600 rounded-full" />
                                ID: {selectedTrader.trader_id.slice(0, 8)}...
                            </span>
                        </div>

                        <div className="flex items-center gap-3 flex-wrap">
                            {/* Start / Stop Toggle */}
                            <button
                                type="button"
                                onClick={() => void handleToggleRunning()}
                                disabled={togglingStatus}
                                className={`inline-flex items-center gap-1.5 px-3 py-1.5 rounded-lg text-xs font-semibold border transition-colors disabled:opacity-50 ${isRunning
                                    ? 'bg-red-50 text-red-600 border-red-200 hover:bg-red-100'
                                    : 'bg-emerald-600 text-white border-emerald-600 hover:bg-emerald-700'
                                    }`}
                            >
                                {togglingStatus ? (
                                    <Loader2 className="w-3.5 h-3.5 animate-spin" />
                                ) : isRunning ? (
                                    <Square className="w-3.5 h-3.5" />
                                ) : (
                                    <Play className="w-3.5 h-3.5" />
                                )}
                                {isRunning
                                    ? pickLang(language, { zh: '停止', en: 'Stop', ja: '停止', ko: '중지' })
                                    : pickLang(language, { zh: '启动', en: 'Start', ja: '起動', ko: '시작' })}
                            </button>

                            {/* Trader Selector */}
                            {traders && traders.length > 0 && (
                                <div className="flex items-center gap-2 bg-slate-50 px-1 py-1 rounded-lg border border-slate-200 shadow-sm">
                                    <select
                                        value={selectedTraderId}
                                        onChange={(e) => onTraderSelect(e.target.value)}
                                        className="bg-transparent text-sm font-medium cursor-pointer transition-colors text-slate-800 focus:outline-none px-2 py-1"
                                    >
                                        {traders.map((trader) => (
                                            <option key={trader.trader_id} value={trader.trader_id} className="bg-white text-slate-800">
                                                {trader.trader_name}
                                            </option>
                                        ))}
                                    </select>
                                </div>
                            )}

                            {/* Wallet Address Display for Perp-DEX */}
                            {exchanges && isPerpDex && (
                                <div className="flex items-center gap-2 px-3 py-1.5 rounded-lg bg-slate-50 border border-slate-200">
                                    {walletAddress ? (
                                        <>
                                            <span className="text-xs font-mono text-blue-600">
                                                {showWalletAddress
                                                    ? walletAddress
                                                    : truncateAddress(walletAddress)}
                                            </span>
                                            <button
                                                type="button"
                                                onClick={() => setShowWalletAddress(!showWalletAddress)}
                                                className="p-1 rounded hover:bg-slate-200 transition-colors"
                                                title={
                                                    showWalletAddress
                                                        ? pickLang(language, { zh: '隐藏地址', en: 'Hide address', ja: 'アドレスを非表示', ko: '주소 숨기기' })
                                                        : pickLang(language, { zh: '显示完整地址', en: 'Show full address', ja: '全アドレスを表示', ko: '전체 주소 보기' })
                                                }
                                            >
                                                {showWalletAddress ? (
                                                    <EyeOff className="w-3.5 h-3.5 text-slate-500" />
                                                ) : (
                                                    <Eye className="w-3.5 h-3.5 text-slate-500" />
                                                )}
                                            </button>
                                            <button
                                                type="button"
                                                onClick={handleCopyAddress}
                                                className="p-1 rounded hover:bg-slate-200 transition-colors"
                                                title={pickLang(language, { zh: '复制地址', en: 'Copy address', ja: 'アドレスをコピー', ko: '주소 복사' })}
                                            >
                                                {copiedAddress ? (
                                                    <Check className="w-3.5 h-3.5 text-green-600" />
                                                ) : (
                                                    <Copy className="w-3.5 h-3.5 text-slate-500" />
                                                )}
                                            </button>
                                        </>
                                    ) : (
                                        <span className="text-xs text-slate-500">
                                            {pickLang(language, { zh: '未配置地址', en: 'No address configured', ja: 'アドレス未設定', ko: '설정된 주소 없음' })}
                                        </span>
                                    )}
                                </div>
                            )}
                        </div>
                    </div>
                    <div className="flex items-center gap-6 text-sm flex-wrap text-slate-600 font-mono pl-2">
                        <span className="flex items-center gap-2">
                            <span className="opacity-70">AI Model:</span>
                            <span
                                className="font-bold px-2 py-0.5 rounded text-xs tracking-wide bg-blue-50 text-blue-600 border border-blue-200"
                            >
                                {getModelDisplayName(
                                    selectedTrader.ai_model.split('_').pop() ||
                                    selectedTrader.ai_model
                                )}
                            </span>
                        </span>
                        <span className="w-px h-3 bg-slate-200 hidden md:block" />
                        <span className="flex items-center gap-2">
                            <span className="opacity-70">Exchange:</span>
                            <span className="text-slate-900 font-semibold">
                                {getExchangeDisplayNameFromList(
                                    selectedTrader.exchange_id,
                                    exchanges
                                )}
                            </span>
                        </span>
                        <span className="w-px h-3 bg-slate-200 hidden md:block" />
                        <span className="flex items-center gap-2">
                            <span className="opacity-70">Strategy:</span>
                            <span className="text-blue-600 font-semibold tracking-wide">
                                {selectedTrader.strategy_name || 'No Strategy'}
                            </span>
                        </span>
                        {status && (
                            <div className="hidden md:contents">
                                <span className="w-px h-3 bg-slate-200" />
                                <span>Cycles: <span className="text-slate-900 font-semibold">{status.call_count}</span></span>
                                <span className="w-px h-3 bg-slate-200" />
                                <span>Runtime: <span className="text-slate-900 font-semibold">{status.runtime_minutes} min</span></span>
                            </div>
                        )}
                    </div>
                </div>

                {/* Live Status Strip */}
                {account && (
                    <div className="mb-4 px-3 py-1.5 rounded-lg bg-white/80 border border-slate-200 text-[10px] font-mono text-slate-500 flex justify-between items-center shadow-sm">
                        <span className={isRunning ? 'text-emerald-600 font-semibold' : 'text-slate-500 font-semibold'}>
                            SYSTEM_STATUS::{isRunning ? 'RUNNING' : 'STOPPED'}
                        </span>
                        <div className="flex gap-4">
                            <span>LAST_UPDATE::{lastUpdate}</span>
                            <span>EQ::{account?.total_equity?.toFixed(2)}</span>
                            <span>PNL::{account?.total_pnl?.toFixed(2)}</span>
                        </div>
                    </div>
                )}

                {/* Account Overview */}
                <div className="grid grid-cols-2 md:grid-cols-4 gap-4 mb-8">
                    <StatCard
                        title={t('totalEquity', language)}
                        value={`${account?.total_equity?.toFixed(2) || '0.00'}`}
                        unit="USDT"
                        change={account?.total_pnl_pct || 0}
                        positive={(account?.total_pnl ?? 0) >= 0}
                        icon="💰"
                    />
                    <StatCard
                        title={t('availableBalance', language)}
                        value={`${account?.available_balance?.toFixed(2) || '0.00'}`}
                        unit="USDT"
                        subtitle={`${account?.available_balance && account?.total_equity ? ((account.available_balance / account.total_equity) * 100).toFixed(1) : '0.0'}% ${t('free', language)}`}
                        icon="💳"
                    />
                    <StatCard
                        title={t('totalPnL', language)}
                        value={`${account?.total_pnl !== undefined && account.total_pnl >= 0 ? '+' : ''}${account?.total_pnl?.toFixed(2) || '0.00'}`}
                        unit="USDT"
                        change={account?.total_pnl_pct || 0}
                        positive={(account?.total_pnl ?? 0) >= 0}
                        icon="📈"
                    />
                    <StatCard
                        title={t('positions', language)}
                        value={`${account?.position_count || 0}`}
                        unit="ACTIVE"
                        subtitle={`${t('margin', language)}: ${account?.margin_used_pct?.toFixed(1) || '0.0'}%`}
                        icon="📊"
                    />
                </div>

                {/* Main Content Area */}
                <div className="grid grid-cols-1 lg:grid-cols-2 gap-6 mb-6">
                    {/* Left Column: Charts + Positions */}
                    <div className="space-y-6">
                        {/* Account Equity Curve */}
                        <div
                            className="chart-container animate-slide-in backdrop-blur-sm"
                            style={{ animationDelay: '0.1s' }}
                        >
                            <EquityChart traderId={selectedTrader.trader_id} />
                        </div>

                        {/* Current Positions */}
                        <div
                            className="nofx-glass p-6 animate-slide-in relative overflow-hidden group"
                            style={{ animationDelay: '0.15s' }}
                        >
                            <div className="absolute top-0 right-0 p-3 opacity-10 group-hover:opacity-20 transition-opacity">
                                <div className="w-24 h-24 rounded-full bg-blue-500 blur-3xl" />
                            </div>
                            <div className="flex items-center justify-between mb-5 relative z-10">
                                <h2 className="text-lg font-bold text-nofx-text-main uppercase tracking-wide">
                                    {t('currentPositions', language)}
                                </h2>
                                {positions && positions.length > 0 && (
                                    <div className="text-xs px-2 py-1 rounded bg-nofx-gold/10 text-nofx-gold border border-nofx-gold/20 font-mono shadow-[0_0_10px_rgba(240,185,11,0.1)]">
                                        {positions.length} {t('active', language)}
                                    </div>
                                )}
                            </div>
                            {positions && positions.length > 0 ? (
                                <div>
                                    <div className="overflow-x-auto">
                                        <table className="w-full text-xs">
                                            <thead className="text-left border-b border-slate-200 bg-slate-50/70">
                                                <tr>
                                                    <th className="px-2 py-2.5 font-semibold text-slate-600 whitespace-nowrap text-left">{t('symbol', language)}</th>
                                                    <th className="px-2 py-2.5 font-semibold text-slate-600 whitespace-nowrap text-center">{t('side', language)}</th>
                                                    <th className="px-2 py-2.5 font-semibold text-slate-600 whitespace-nowrap text-center">{pickLang(language, { zh: '操作', en: 'Action', ja: '操作', ko: '작업' })}</th>
                                                    <th className="px-2 py-2.5 font-semibold text-slate-600 whitespace-nowrap text-right" title={t('entryPrice', language)}>{pickLang(language, { zh: '入场价', en: 'Entry', ja: '建値', ko: '진입가' })}</th>
                                                    <th className="px-2 py-2.5 font-semibold text-slate-600 whitespace-nowrap text-right" title={t('markPrice', language)}>{pickLang(language, { zh: '标记价', en: 'Mark', ja: 'マーク', ko: '마크 가격' })}</th>
                                                    <th className="px-2 py-2.5 font-semibold text-slate-600 whitespace-nowrap text-right" title={t('quantity', language)}>{pickLang(language, { zh: '数量', en: 'Qty', ja: '数量', ko: '수량' })}</th>
                                                    <th className="px-2 py-2.5 font-semibold text-slate-600 whitespace-nowrap text-right hidden md:table-cell" title={t('positionValue', language)}>{pickLang(language, { zh: '价值', en: 'Value', ja: '価値', ko: '가치' })}</th>
                                                    <th className="px-2 py-2.5 font-semibold text-slate-600 whitespace-nowrap text-center hidden md:table-cell" title={t('leverage', language)}>{pickLang(language, { zh: '杠杆', en: 'Lev.', ja: 'レバ', ko: '레버리지' })}</th>
                                                    <th className="px-2 py-2.5 font-semibold text-slate-600 whitespace-nowrap text-right" title={pickLang(language, { zh: '浮盈 (USDT)', en: 'Unrealized PnL (USDT)', ja: '未実現損益 (USDT)', ko: '미실현 손익 (USDT)' })}>{pickLang(language, { zh: '浮盈', en: 'uPnL', ja: '含み損益', ko: '미실현 손익' })}</th>
                                                    <th className="px-2 py-2.5 font-semibold text-slate-600 whitespace-nowrap text-right hidden md:table-cell" title={t('liqPrice', language)}>{pickLang(language, { zh: '强平价', en: 'Liq.', ja: '清算価格', ko: '청산가' })}</th>
                                                    <th className="px-2 py-2.5 font-semibold text-slate-600 whitespace-nowrap text-right" title={pickLang(language, { zh: '止盈价 (绿) / 止损价 (红)', en: 'Take Profit (Green) / Stop Loss (Red)', ja: '利確 (緑) / 損切り (赤)', ko: '익절 (초록) / 손절 (빨강)' })}>{pickLang(language, { zh: '止盈 / 止损', en: 'TP / SL', ja: 'TP / SL', ko: 'TP / SL' })}</th>
                                                </tr>
                                            </thead>
                                            <tbody>
                                                {paginatedPositions.map((pos, i) => (
                                                    <tr
                                                        key={i}
                                                        className="border-b border-slate-100 last:border-0 transition-all hover:bg-slate-50 group/row"
                                                    >
                                                        <td className="px-2 py-3 font-mono font-semibold whitespace-nowrap text-left text-slate-900">
                                                            {pos.symbol}
                                                        </td>
                                                        <td className="px-2 py-3 whitespace-nowrap text-center">
                                                            <span
                                                                className={`px-1.5 py-0.5 rounded text-[10px] font-bold uppercase tracking-wider ${pos.side === 'long' ? 'bg-green-100 text-green-700' : 'bg-red-100 text-red-700'}`}
                                                            >
                                                                {t(pos.side === 'long' ? 'long' : 'short', language)}
                                                            </span>
                                                        </td>
                                                        <td className="px-2 py-3 whitespace-nowrap text-center">
                                                            <button
                                                                type="button"
                                                                onClick={(e) => {
                                                                    e.stopPropagation()
                                                                    handleClosePosition(pos.symbol, pos.side.toUpperCase())
                                                                }}
                                                                disabled={closingPosition === `${pos.symbol}:${pos.side.toUpperCase()}`}
                                                                className="inline-flex items-center gap-1 px-2 py-1 rounded text-[10px] font-semibold transition-all hover:scale-105 disabled:opacity-50 disabled:cursor-not-allowed mx-auto bg-red-50 text-red-600 border border-red-200 hover:bg-red-100"
                                                                title={pickLang(language, { zh: '平仓', en: 'Close Position', ja: 'ポジション決済', ko: '포지션 청산' })}
                                                            >
                                                                {closingPosition === `${pos.symbol}:${pos.side.toUpperCase()}` ? (
                                                                    <Loader2 className="w-3 h-3 animate-spin" />
                                                                ) : (
                                                                    <LogOut className="w-3 h-3" />
                                                                )}
                                                                {pickLang(language, { zh: '平仓', en: 'Close', ja: '決済', ko: '청산' })}
                                                            </button>
                                                        </td>
                                                        <td className="px-2 py-3 font-mono whitespace-nowrap text-right text-slate-900">{formatPrice(pos.entry_price)}</td>
                                                        <td className="px-2 py-3 font-mono whitespace-nowrap text-right text-slate-900">{formatPrice(pos.mark_price)}</td>
                                                        <td className="px-2 py-3 font-mono whitespace-nowrap text-right text-slate-900">{formatQuantity(pos.quantity)}</td>
                                                        <td className="px-2 py-3 font-mono font-bold whitespace-nowrap text-right text-slate-900 hidden md:table-cell">{(pos.quantity * pos.mark_price).toFixed(2)}</td>
                                                        <td className="px-2 py-3 font-mono whitespace-nowrap text-center text-blue-600 font-semibold hidden md:table-cell">{pos.leverage}x</td>
                                                        <td className="px-2 py-3 font-mono whitespace-nowrap text-right">
                                                            <span
                                                                className={`font-bold ${pos.unrealized_pnl >= 0 ? 'text-green-600' : 'text-red-600'}`}
                                                            >
                                                                {pos.unrealized_pnl >= 0 ? '+' : ''}
                                                                {pos.unrealized_pnl.toFixed(2)}
                                                            </span>
                                                        </td>
                                                        <td className="px-2 py-3 font-mono whitespace-nowrap text-right text-slate-500 hidden md:table-cell">{formatPrice(pos.liquidation_price)}</td>
                                                        <td className="px-2 py-3 font-mono whitespace-nowrap text-right">
                                                            <div className="flex flex-col items-end leading-tight text-[11px]">
                                                                <div className="flex items-center gap-1">
                                                                    <span className="text-[9px] text-slate-400 font-mono">TP</span>
                                                                    <span className={pos.take_profit_price && pos.take_profit_price > 0 ? 'text-green-600 font-semibold' : 'text-slate-400'}>
                                                                        {pos.take_profit_price && pos.take_profit_price > 0 ? formatPrice(pos.take_profit_price) : '-'}
                                                                    </span>
                                                                </div>
                                                                <div className="flex items-center gap-1">
                                                                    <span className="text-[9px] text-slate-400 font-mono">SL</span>
                                                                    <span className={pos.stop_loss_price && pos.stop_loss_price > 0 ? 'text-red-500 font-semibold' : 'text-slate-400'}>
                                                                        {pos.stop_loss_price && pos.stop_loss_price > 0 ? formatPrice(pos.stop_loss_price) : '-'}
                                                                    </span>
                                                                </div>
                                                            </div>
                                                        </td>
                                                    </tr>
                                                ))}
                                            </tbody>
                                        </table>
                                    </div>
                                    {/* Pagination footer */}
                                    {totalPositions > 10 && (
                                        <div className="flex flex-wrap items-center justify-between gap-3 pt-4 mt-4 text-xs border-t border-white/5 text-nofx-text-muted">
                                            <span>
                                                {pickLang(language, {
                                                    zh: `显示 ${paginatedPositions.length} / ${totalPositions} 个持仓`,
                                                    en: `Showing ${paginatedPositions.length} of ${totalPositions} positions`,
                                                    ja: `${totalPositions}件中 ${paginatedPositions.length}件を表示`,
                                                    ko: `전체 ${totalPositions}개 중 ${paginatedPositions.length}개 표시`,
                                                })}
                                            </span>
                                            <div className="flex items-center gap-3">
                                                <div className="flex items-center gap-2">
                                                    <span>{pickLang(language, { zh: '每页', en: 'Per page', ja: '表示件数', ko: '페이지당' })}:</span>
                                                    <select
                                                        value={positionsPageSize}
                                                        onChange={(e) => setPositionsPageSize(Number(e.target.value))}
                                                        className="bg-white border border-[#E2E8F0] rounded px-2 py-1 text-xs text-slate-800 focus:outline-none focus:border-blue-500 transition-colors shadow-sm"
                                                    >
                                                        <option value={20}>20</option>
                                                        <option value={50}>50</option>
                                                        <option value={100}>100</option>
                                                    </select>
                                                </div>
                                                {totalPositionPages > 1 && (
                                                    <div className="flex items-center gap-1">
                                                        {['«', '‹', `${positionsCurrentPage} / ${totalPositionPages}`, '›', '»'].map((label, idx) => {
                                                            const isText = idx === 2;
                                                            const isFirst = idx === 0;
                                                            const isPrev = idx === 1;
                                                            const isNext = idx === 3;
                                                            const isLast = idx === 4;
                                                            if (isText) return <span key={idx} className="px-3 text-slate-700 font-semibold">{label}</span>;

                                                            let onClick = () => { };
                                                            let disabled = false;

                                                            if (isFirst) { onClick = () => setPositionsCurrentPage(1); disabled = positionsCurrentPage === 1; }
                                                            if (isPrev) { onClick = () => setPositionsCurrentPage(p => Math.max(1, p - 1)); disabled = positionsCurrentPage === 1; }
                                                            if (isNext) { onClick = () => setPositionsCurrentPage(p => Math.min(totalPositionPages, p + 1)); disabled = positionsCurrentPage === totalPositionPages; }
                                                            if (isLast) { onClick = () => setPositionsCurrentPage(totalPositionPages); disabled = positionsCurrentPage === totalPositionPages; }

                                                            return (
                                                                <button
                                                                    key={idx}
                                                                    onClick={onClick}
                                                                    disabled={disabled}
                                                                    className={`px-2 py-1 rounded transition-colors text-xs font-semibold ${disabled ? 'opacity-30 cursor-not-allowed' : 'hover:bg-slate-100 text-slate-700 bg-white border border-[#E2E8F0]'}`}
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
                                </div>
                            ) : (
                                <div className="text-center py-16 text-slate-400">
                                    <div className="text-6xl mb-4 opacity-50 grayscale">📊</div>
                                    <div className="text-lg font-semibold mb-2">{t('noPositions', language)}</div>
                                    <div className="text-sm">{t('noActivePositions', language)}</div>
                                </div>
                            )}
                        </div>
                    </div>

                    {/* Right Column: Recent Decisions */}
                    <div
                        className="nofx-glass p-6 animate-slide-in h-fit lg:sticky lg:top-24 lg:max-h-[calc(100vh-120px)] flex flex-col"
                        style={{ animationDelay: '0.2s' }}
                    >
                        {/* Header */}
                        <div className="flex items-center gap-3 mb-5 pb-4 border-b border-[#E2E8F0] shrink-0">
                            <div className="flex-1">
                                <h2 className="text-xl font-bold text-slate-900">
                                    {t('recentDecisions', language)}
                                </h2>
                                {decisions && decisions.length > 0 && (
                                    <div className="text-xs text-slate-500">
                                        {t('lastCycles', language, { count: decisions.length })}
                                    </div>
                                )}
                            </div>
                            {/* Limit Selector */}
                            <select
                                value={decisionsLimit}
                                onChange={(e) => onDecisionsLimitChange(Number(e.target.value))}
                                className="px-3 py-1.5 rounded-lg text-sm font-medium cursor-pointer transition-all bg-white text-slate-800 border border-[#E2E8F0] hover:border-blue-500 focus:outline-none shadow-sm"
                            >
                                <option value={5}>5</option>
                                <option value={10}>10</option>
                                <option value={20}>20</option>
                                <option value={50}>50</option>
                                <option value={100}>100</option>
                            </select>
                        </div>

                        {/* Decisions List - Scrollable */}
                        <div
                            className="space-y-4 overflow-y-auto pr-2 custom-scrollbar"
                            style={{ maxHeight: 'calc(100vh - 280px)' }}
                        >
                            {decisions && decisions.length > 0 ? (
                                decisions.map((decision, i) => (
                                    <DecisionCard key={i} decision={decision} language={language} />
                                ))
                            ) : (
                                <div className="py-16 text-center text-nofx-text-muted opacity-60">
                                    <div className="text-lg font-semibold mb-2 text-nofx-text-main">
                                        {t('noDecisionsYet', language)}
                                    </div>
                                    <div className="text-sm">
                                        {t('aiDecisionsWillAppear', language)}
                                    </div>
                                </div>
                            )}
                        </div>
                    </div>
                </div>

                {/* Position History Section */}
                {selectedTraderId && (
                    <div
                        className="nofx-glass p-6 animate-slide-in"
                        style={{ animationDelay: '0.25s' }}
                    >
                        <div className="flex items-center justify-between mb-5">
                            <h2 className="text-xl font-bold text-nofx-text-main">
                                {t('positionHistory.title', language)}
                            </h2>
                        </div>
                        <PositionHistory traderId={selectedTraderId} />
                    </div>
                )}
            </div>
        </DeepVoidBackground>
    )
}

// Stat Card Component - Traditional Financial Polish
function StatCard({
    title,
    value,
    unit,
    change,
    positive,
    subtitle,
    icon,
}: {
    title: string
    value: string
    unit?: string
    change?: number
    positive?: boolean
    subtitle?: string
    icon?: string
}) {
    return (
        <div className="bg-white p-5 rounded-xl border border-slate-200 shadow-sm transition-all duration-200 hover:shadow-md hover:border-blue-300 relative overflow-hidden">
            <div className="absolute top-0 right-0 p-4 opacity-10 text-4xl">
                {icon}
            </div>
            <div className="text-xs mb-2 font-mono uppercase tracking-wider text-slate-500 flex items-center gap-2">
                {title}
            </div>
            <div className="flex items-baseline gap-1 mb-1">
                <div className="text-2xl font-bold font-mono text-slate-900 tracking-tight">
                    {value}
                </div>
                {unit && <span className="text-xs font-mono text-slate-500">{unit}</span>}
            </div>

            {change !== undefined && (
                <div className="flex items-center gap-1">
                    <div
                        className={`text-sm mono font-bold flex items-center gap-1 ${positive ? 'text-green-600' : 'text-red-600'}`}
                    >
                        <span>{positive ? '▲' : '▼'}</span>
                        <span>{positive ? '+' : ''}{change.toFixed(2)}%</span>
                    </div>
                </div>
            )}
            {subtitle && (
                <div className="text-xs mt-2 mono text-slate-500">
                    {subtitle}
                </div>
            )}
        </div>
    )
}
