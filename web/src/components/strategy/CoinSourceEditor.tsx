import { useCallback, useEffect, useState } from 'react'
import { Plus, X, Ban, RefreshCw, TrendingDown, Layers, ListFilter, Info } from 'lucide-react'
import { useAuth } from '../../contexts/AuthContext'
import type { CoinSourceConfig, ShortPoolSnapshot } from '../../types'

const API_BASE = import.meta.env.VITE_API_BASE || ''

interface CoinSourceEditorProps {
  config: CoinSourceConfig
  onChange: (config: CoinSourceConfig) => void
  disabled?: boolean
  language: string
}

type EffectiveMode = 'static' | 'short_pool' | 'mixed'

function normalizeMode(sourceType?: string): EffectiveMode {
  if (sourceType === 'short_pool' || sourceType === 'mixed') {
    return sourceType
  }
  return 'static'
}

export function CoinSourceEditor({
  config,
  onChange,
  disabled,
  language,
}: CoinSourceEditorProps) {
  const { token } = useAuth()
  const isZh = language === 'zh'

  const [newCoin, setNewCoin] = useState('')
  const [newExcludedCoin, setNewExcludedCoin] = useState('')
  const [poolSnap, setPoolSnap] = useState<ShortPoolSnapshot | null>(null)
  const [isLoadingPool, setIsLoadingPool] = useState(false)
  const [poolError, setPoolError] = useState<string | null>(null)

  const mode = normalizeMode(config.source_type)
  const exposureLimit =
    config.short_pool_limit && config.short_pool_limit > 0
      ? Math.min(20, config.short_pool_limit)
      : 5
  const showShortPool = mode === 'short_pool' || mode === 'mixed'
  const showStaticCoins = mode === 'static' || mode === 'mixed'

  const update = (patch: Partial<CoinSourceConfig>) =>
    onChange({
      ...config,
      source_type: mode,
      ...patch,
    })

  const fetchShortPool = useCallback(
    async (refresh = false) => {
      if (!token) return
      setIsLoadingPool(true)
      setPoolError(null)
      try {
        const endpoint = refresh ? '/api/short-pool/refresh' : '/api/short-pool'
        const res = await fetch(`${API_BASE}${endpoint}`, {
          method: refresh ? 'POST' : 'GET',
          headers: { Authorization: `Bearer ${token}` },
        })
        if (!res.ok) throw new Error(`HTTP ${res.status}`)
        const data: ShortPoolSnapshot = await res.json()
        setPoolSnap(data)
      } catch (err) {
        setPoolError(err instanceof Error ? err.message : 'Failed to load short pool')
      } finally {
        setIsLoadingPool(false)
      }
    },
    [token],
  )

  useEffect(() => {
    if (showShortPool && token) {
      void fetchShortPool(false)
    }
  }, [showShortPool, token, fetchShortPool])

  const handleAddCoin = () => {
    if (!newCoin.trim()) return
    const symbol = newCoin.toUpperCase().trim()
    const formattedSymbol =
      symbol.endsWith('USDT') || symbol.includes(':') ? symbol : `${symbol}USDT`
    const currentCoins = config.static_coins || []
    if (!currentCoins.includes(formattedSymbol)) {
      update({ static_coins: [...currentCoins, formattedSymbol] })
    }
    setNewCoin('')
  }

  const handleRemoveCoin = (coin: string) => {
    update({
      static_coins: (config.static_coins || []).filter((c) => c !== coin),
    })
  }

  const handleAddExcludedCoin = () => {
    if (!newExcludedCoin.trim()) return
    const symbol = newExcludedCoin.toUpperCase().trim()
    const formattedSymbol =
      symbol.endsWith('USDT') || symbol.includes(':') ? symbol : `${symbol}USDT`
    const currentExcluded = config.excluded_coins || []
    if (!currentExcluded.includes(formattedSymbol)) {
      update({ excluded_coins: [...currentExcluded, formattedSymbol] })
    }
    setNewExcludedCoin('')
  }

  const handleRemoveExcludedCoin = (coin: string) => {
    update({
      excluded_coins: (config.excluded_coins || []).filter((c) => c !== coin),
    })
  }

  const handleLimitChange = (raw: number) => {
    if (Number.isNaN(raw)) return
    const clamped = Math.max(1, Math.min(20, Math.round(raw)))
    update({ short_pool_limit: clamped })
  }

  const modeOptions: Array<{
    value: EffectiveMode
    label: string
    desc: string
    icon: typeof ListFilter
  }> = [
    {
      value: 'static',
      label: isZh ? '固定交易对' : 'Static Pairs',
      desc: isZh ? '仅监控手动设置的固定列表' : 'Trade only your fixed symbol list',
      icon: ListFilter,
    },
    {
      value: 'short_pool',
      label: isZh ? '做空推荐' : 'Short Pool',
      desc: isZh ? '每小时自动扫描币安做空雷达池' : 'Hourly Binance short-alpha radar only',
      icon: TrendingDown,
    },
    {
      value: 'mixed',
      label: isZh ? '混合交易对' : 'Mixed',
      desc: isZh ? '固定交易对 + 做空推荐池叠加' : 'Static pairs + hourly Short Pool overlay',
      icon: Layers,
    },
  ]

  const formatUtcShort = (iso?: string) => {
    if (!iso || iso.startsWith('0001-')) return '-'
    const d = new Date(iso)
    if (Number.isNaN(d.getTime())) return '-'
    return d.toISOString().slice(11, 16) + ' UTC'
  }

  return (
    <div className="space-y-6">
      {/* 3-mode selector */}
      <div>
        <label className="block text-sm font-medium mb-3 text-nofx-text">
          {isZh ? '标的来源模式' : 'Symbol Source Mode'}
        </label>
        <div className="grid grid-cols-1 md:grid-cols-3 gap-2.5">
          {modeOptions.map((opt) => {
            const Icon = opt.icon
            const active = mode === opt.value
            return (
              <button
                key={opt.value}
                type="button"
                disabled={disabled}
                onClick={() => update({ source_type: opt.value })}
                className={`text-left p-3 rounded-lg border transition-colors ${
                  active
                    ? 'border-nofx-gold bg-nofx-gold/10 text-nofx-text'
                    : 'border-nofx-gold/20 bg-nofx-bg text-nofx-text-muted hover:text-nofx-text'
                } ${disabled ? 'opacity-60 cursor-not-allowed' : ''}`}
              >
                <div className="flex items-center gap-2 font-medium text-sm mb-1">
                  <Icon className={`w-4 h-4 ${active ? 'text-nofx-gold' : ''}`} />
                  <span>{opt.label}</span>
                </div>
                <p className="text-xs opacity-80 leading-snug">{opt.desc}</p>
              </button>
            )
          })}
        </div>
      </div>

      {/* Short Pool exposure limit + live preview */}
      {showShortPool && (
        <div className="space-y-4 p-4 rounded-lg bg-nofx-bg border border-nofx-gold/20">
          <div className="flex flex-wrap items-center justify-between gap-3">
            <div>
              <div className="text-sm font-medium text-nofx-text">
                {isZh ? '暴露给 AI 的上限数量' : 'Max Candidates Exposed to AI'}
              </div>
              <p className="text-xs text-nofx-text-muted mt-0.5">
                {isZh
                  ? '后台每小时整点(HH:01)全量扫描不设上限，按 4h 收盘模型保留近 12h 触发并每小时刷新现价。已持仓标的无条件占用名额（剩余名额由做空池按优先级补齐）。'
                  : 'Backend scans hourly (HH:01 UTC) on closed 4h bars with a 12h rolling window and hourly price updates. Open positions unconditionally occupy slots first.'}
              </p>
            </div>
            <div className="flex items-center gap-1.5">
              {[3, 5, 8, 10].map((preset) => (
                <button
                  key={preset}
                  type="button"
                  disabled={disabled}
                  onClick={() => handleLimitChange(preset)}
                  className={`px-2.5 py-1 rounded text-xs font-mono border transition-colors ${
                    exposureLimit === preset
                      ? 'bg-nofx-gold text-black border-nofx-gold font-semibold'
                      : 'bg-nofx-bg-lighter text-nofx-text border-nofx-gold/20 hover:border-nofx-gold/50'
                  }`}
                >
                  {preset}
                </button>
              ))}
              <input
                type="number"
                min={1}
                max={20}
                disabled={disabled}
                value={exposureLimit}
                onChange={(e) => handleLimitChange(Number(e.target.value))}
                className="w-16 px-2 py-1 rounded text-xs font-mono text-center bg-nofx-bg-lighter border border-nofx-gold/20 text-nofx-text"
              />
            </div>
          </div>

          <div className="flex items-start gap-2 text-xs text-nofx-text-muted bg-nofx-bg-lighter/60 px-3 py-2 rounded">
            <Info className="w-3.5 h-3.5 mt-0.5 shrink-0 text-nofx-gold" />
            <span>
              {isZh
                ? '做多池：未有灵感，请等更新。做空池：采用 180 天全市场 4h→48h 纯机器学习 Meta-LGBM 模型（27 维因果特征 + 1h 极端负费率保护 FundGuard），每小时整点（HH:01 UTC）拉取已收盘 4h K 线评分并滚动保留 12 小时触发标的（模型由作者不定时重训更新）。'
                : 'Long Pool: No inspiration yet — stay tuned. Short Pool: 180d 4h→48h Pure-ML Meta-LGBM model (27 causal features + FundGuard) scanning closed 4h K-lines hourly with a 12h rolling window (retrained periodically by the author).'}
            </span>
          </div>

          {/* Live pool preview */}
          <div className="space-y-2">
            <div className="flex items-center justify-between text-xs text-nofx-text-muted">
              <div className="flex flex-wrap items-center gap-3">
                <span>
                  {isZh ? '后台做空池' : 'Backend Pool'}:{' '}
                  <strong className="text-nofx-text">
                    {poolSnap ? (poolSnap.candidates || []).length : '-'}
                  </strong>
                </span>
                {poolSnap?.model_version && (
                  <span className="font-mono text-nofx-text-muted/80">
                    {poolSnap.model_version}
                    {poolSnap.model_threshold ? ` (≥${(poolSnap.model_threshold * 100).toFixed(1)}%)` : ''}
                  </span>
                )}
                <span>
                  {isZh ? '最近扫描' : 'Updated'}: {formatUtcShort(poolSnap?.updated_at)}
                </span>
                <span>
                  {isZh ? '下次整点' : 'Next'}: {formatUtcShort(poolSnap?.next_update_at)}
                </span>
              </div>
              <button
                type="button"
                onClick={() => void fetchShortPool(true)}
                disabled={isLoadingPool}
                className="flex items-center gap-1.5 px-2.5 py-1 rounded bg-nofx-bg-lighter border border-nofx-gold/20 text-nofx-text hover:border-nofx-gold/50 transition-colors disabled:opacity-50"
              >
                <RefreshCw className={`w-3 h-3 ${isLoadingPool ? 'animate-spin' : ''}`} />
                <span>{isZh ? '立即刷新' : 'Refresh'}</span>
              </button>
            </div>

            {poolError && (
              <div className="text-xs text-nofx-danger">{poolError}</div>
            )}
            {poolSnap?.last_error && (
              <div className="text-xs text-nofx-danger">
                {isZh ? '最近扫描异常' : 'Last scan error'}: {poolSnap.last_error}
              </div>
            )}

            {poolSnap && (poolSnap.candidates || []).length === 0 ? (
              <div className="text-xs italic text-nofx-text-muted py-2">
                {isZh
                  ? '近 12 小时窗口暂无命中标的（宁缺毋滥，有持仓时仍会正常管理仓位）。'
                  : 'No active short-pool hits in the last 12h window (open positions remain managed).'}
              </div>
            ) : (
              poolSnap && (
                <div className="max-h-56 overflow-y-auto divide-y divide-nofx-gold/10 rounded border border-nofx-gold/15 bg-nofx-bg-lighter/30">
                  {(poolSnap.candidates || []).map((c, idx) => {
                    const inTopN = idx < exposureLimit
                    return (
                      <div
                        key={`${c.symbol}-${c.strategy}`}
                        className="flex flex-wrap items-center justify-between gap-2 px-3 py-2 text-xs"
                      >
                        <div className="flex items-center gap-2 min-w-0">
                          <span className="font-mono font-semibold text-nofx-text">
                            {c.symbol}
                          </span>
                          <span className="px-1.5 py-0.5 rounded bg-red-500/15 text-red-400">
                            {c.strategy_label}
                          </span>
                          <span className="px-1.5 py-0.5 rounded font-mono bg-sky-500/15 text-sky-400">
                            ML {((c.meta_score || 0) * 100).toFixed(1)}%
                          </span>
                          {c.extended_drop && (
                            <span className="px-1.5 py-0.5 rounded bg-yellow-500/15 text-yellow-400">
                              {isZh ? '已跌超6%降权' : 'Extended <=-6%'}
                            </span>
                          )}
                          <span
                            className={`px-1.5 py-0.5 rounded font-mono ${
                              inTopN
                                ? 'bg-emerald-500/15 text-emerald-400'
                                : 'bg-slate-500/15 text-nofx-text-muted'
                            }`}
                          >
                            {inTopN
                              ? isZh
                                ? `#${idx + 1} 暴露`
                                : `#${idx + 1} Exposed`
                              : isZh
                                ? `#${idx + 1} 候补`
                                : `#${idx + 1} Reserve`}
                          </span>
                        </div>
                        <div className="flex flex-wrap items-center gap-3 font-mono text-nofx-text-muted">
                          <span>{formatUtcShort(c.triggered_at)}</span>
                          <span>
                            {c.change_since_pct >= 0 ? '+' : ''}
                            {c.change_since_pct.toFixed(2)}%
                          </span>
                          <span>Fund {c.funding_rate_pct.toFixed(4)}%</span>
                          <span>Spot/Perp {c.spot_perp_ratio_4h_pct.toFixed(1)}%</span>
                          <span>24hDD {c.high_24h_drawdown_pct.toFixed(1)}%</span>
                        </div>
                      </div>
                    )
                  })}
                </div>
              )
            )}
          </div>
        </div>
      )}

      {/* 固定交易对 */}
      {showStaticCoins && (
        <div>
          <label className="block text-sm font-medium mb-3 text-nofx-text">
            {isZh ? '固定交易对' : 'Static Trading Pairs'}
          </label>
          <div className="flex flex-wrap gap-2 mb-3">
            {(config.static_coins || []).map((coin) => (
              <span
                key={coin}
                className="flex items-center gap-1 px-3 py-1.5 rounded-full text-sm bg-nofx-bg-lighter text-nofx-text"
              >
                {coin}
                {!disabled && (
                  <button
                    type="button"
                    onClick={() => handleRemoveCoin(coin)}
                    className="ml-1 hover:text-red-400 transition-colors"
                  >
                    <X className="w-3 h-3" />
                  </button>
                )}
              </span>
            ))}
            {(config.static_coins || []).length === 0 && (
              <span className="text-xs italic text-nofx-text-muted">
                {isZh ? '暂无固定交易对' : 'No static pairs configured'}
              </span>
            )}
          </div>
          {!disabled && (
            <div className="flex gap-2">
              <input
                type="text"
                value={newCoin}
                onChange={(e) => setNewCoin(e.target.value)}
                onKeyDown={(e) => e.key === 'Enter' && handleAddCoin()}
                placeholder="BTC, ETH, SOL..."
                className="flex-1 px-4 py-2 rounded-lg bg-nofx-bg border border-nofx-gold/20 text-nofx-text"
              />
              <button
                type="button"
                onClick={handleAddCoin}
                className="px-4 py-2 rounded-lg flex items-center gap-2 transition-colors bg-nofx-gold text-black hover:bg-yellow-500"
              >
                <Plus className="w-4 h-4" />
                {isZh ? '添加币种' : 'Add Coin'}
              </button>
            </div>
          )}
        </div>
      )}

      {/* Excluded Coins */}
      <div>
        <div className="flex items-center gap-2 mb-3">
          <Ban className="w-4 h-4 text-nofx-danger" />
          <label className="text-sm font-medium text-nofx-text">
            {isZh ? '排除币种' : 'Excluded Coins'}
          </label>
        </div>
        <p className="text-xs mb-3 text-nofx-text-muted">
          {isZh
            ? '这些币种将从固定列表与做空推荐池中同时排除，不会被交易'
            : 'These coins are excluded from both static pairs and the Short Pool'}
        </p>
        <div className="flex flex-wrap gap-2 mb-3">
          {(config.excluded_coins || []).map((coin) => (
            <span
              key={coin}
              className="flex items-center gap-1 px-3 py-1.5 rounded-full text-sm bg-nofx-danger/15 text-nofx-danger"
            >
              {coin}
              {!disabled && (
                <button
                  type="button"
                  onClick={() => handleRemoveExcludedCoin(coin)}
                  className="ml-1 hover:text-white transition-colors"
                >
                  <X className="w-3 h-3" />
                </button>
              )}
            </span>
          ))}
          {(config.excluded_coins || []).length === 0 && (
            <span className="text-xs italic text-nofx-text-muted">
              {isZh ? '无' : 'None'}
            </span>
          )}
        </div>
        {!disabled && (
          <div className="flex gap-2">
            <input
              type="text"
              value={newExcludedCoin}
              onChange={(e) => setNewExcludedCoin(e.target.value)}
              onKeyDown={(e) => e.key === 'Enter' && handleAddExcludedCoin()}
              placeholder="BTC, ETH, DOGE..."
              className="flex-1 px-4 py-2 rounded-lg text-sm bg-nofx-bg border border-nofx-gold/20 text-nofx-text"
            />
            <button
              type="button"
              onClick={handleAddExcludedCoin}
              className="px-4 py-2 rounded-lg flex items-center gap-2 transition-colors text-sm bg-nofx-danger text-white hover:bg-red-600"
            >
              <Ban className="w-4 h-4" />
              {isZh ? '添加排除' : 'Add Excluded'}
            </button>
          </div>
        )}
      </div>
    </div>
  )
}
