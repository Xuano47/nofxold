import { useCallback, useEffect, useState } from 'react'
import { Plus, X, Ban, RefreshCw, TrendingDown, Layers, ListFilter, Info } from 'lucide-react'
import { useAuth } from '../../contexts/AuthContext'
import { pickLang } from '../../i18n/translations'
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

  // Strip legacy xyz: prefix and normalize pair suffix
  const formatInputSymbol = (input: string): string => {
    let s = input.trim().toUpperCase()
    if (s.startsWith('XYZ:')) {
      s = s.slice(4)
    }
    return s.endsWith('USDT') || s.includes(':') ? s : `${s}USDT`
  }

  const handleAddCoin = () => {
    if (!newCoin.trim()) return
    const formattedSymbol = formatInputSymbol(newCoin)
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
    const formattedSymbol = formatInputSymbol(newExcludedCoin)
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
      label: pickLang(language, {
        zh: '固定交易对',
        en: 'Static Pairs',
        ja: '固定銘柄',
        ko: '고정 페어',
      }),
      desc: pickLang(language, {
        zh: '仅监控手动设置的固定列表',
        en: 'Trade only your fixed symbol list',
        ja: '手動設定した固定銘柄のみを監視・取引',
        ko: '수동으로 설정한 고정 종목만 감시·거래',
      }),
      icon: ListFilter,
    },
    {
      value: 'short_pool',
      label: pickLang(language, {
        zh: '做空推荐',
        en: 'Short Pool',
        ja: 'ショート候補',
        ko: '숏 추천',
      }),
      desc: pickLang(language, {
        zh: '每小时自动扫描币安做空雷达池',
        en: 'Hourly Binance short-alpha radar only',
        ja: 'Binance ショート候補を毎時自動スキャン',
        ko: '매시간 Binance 숏 알파 레이더 자동 스캔',
      }),
      icon: TrendingDown,
    },
    {
      value: 'mixed',
      label: pickLang(language, {
        zh: '混合交易对',
        en: 'Mixed',
        ja: 'ミックス',
        ko: '혼합 페어',
      }),
      desc: pickLang(language, {
        zh: '固定交易对 + 做空推荐池叠加',
        en: 'Static pairs + hourly Short Pool overlay',
        ja: '固定銘柄 + 毎時ショート候補を併用',
        ko: '고정 페어 + 매시간 숏 추천 풀 병행',
      }),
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
          {pickLang(language, {
            zh: '标的来源模式',
            en: 'Symbol Source Mode',
            ja: '銘柄ソースモード',
            ko: '종목 소스 모드',
          })}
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
                {pickLang(language, {
                  zh: '暴露给 AI 的上限数量',
                  en: 'Max Candidates Exposed to AI',
                  ja: 'AI への公開候補上限数',
                  ko: 'AI 노출 후보 상한 수',
                })}
              </div>
              <p className="text-xs text-nofx-text-muted mt-0.5">
                {pickLang(language, {
                  zh: '后台每小时整点(HH:01)全量扫描不设上限，按 4h 收盘模型保留近 12h 触发并每小时刷新现价。已持仓标的无条件占用名额（剩余名额由做空池按优先级补齐）。',
                  en: 'Backend scans hourly (HH:01 UTC) on closed 4h bars with a 12h rolling window and hourly price updates. Open positions unconditionally occupy slots first.',
                  ja: 'バックエンドは毎時 HH:01 UTC に確定4h足モデルで上限なく全銘柄スキャンし直近12時間のシグナルを保持・毎時価格更新。保有ポジションが優先して枠を使用します。',
                  ko: '백엔드는 매시 HH:01 UTC에 마감된 4h 봉 모델로 상한 없이 전체 스캔하여 최근 12시간 시그널을 유지하고 매시간 현재가를 갱신합니다. 보유 포지션이 먼저 슬롯을 차지합니다.',
                })}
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
                      ? 'bg-[#111827] text-white border-[#111827] font-semibold'
                      : 'bg-white text-[#111827] border-[#E5E9EC] hover:border-[#111827]'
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
              {pickLang(language, {
                zh: '做多池：未有灵感，请等更新。做空池：采用 180 天全市场 4h→48h 纯机器学习 Meta-LGBM 模型（27 维因果特征 + 1h 极端负费率保护 FundGuard），每小时整点（HH:01 UTC）拉取已收盘 4h K 线评分并滚动保留 12 小时触发标的（模型由作者不定时重训更新）。',
                en: 'Long Pool: No inspiration yet — stay tuned. Short Pool: 180d 4h→48h Pure-ML Meta-LGBM model (27 causal features + FundGuard) scanning closed 4h K-lines hourly with a 12h rolling window (retrained periodically by the author).',
                ja: 'ロング候補：まだ着想なし、今後の更新をお待ちください。ショート候補：180日全市場 4h→48h 純粋ML Meta-LGBMモデル（27因果特徴量＋1h極端マイナスFR保護 FundGuard）が毎時 HH:01 UTC に確定4h足を評価し直近12時間のシグナルを保持します（モデルは作者が不定期に再学習・更新）。',
                ko: '롱 추천 풀: 아직 영감이 없어 추후 업데이트 예정입니다. 숏 추천 풀: 180일 전체 시장 4h→48h 순수 ML Meta-LGBM 모델(27개 인과 피처 + 1h 극단적 음수 펀딩비 보호 FundGuard)이 매시 HH:01 UTC 마감된 4h 캔들을 스캔·점수화하여 12시간 롤링 윈도우로 유지합니다(모델은 제작자가 비정기적으로 재학습·업데이트).',
              })}
            </span>
          </div>

          {/* Live pool preview */}
          <div className="space-y-2">
            <div className="flex items-center justify-between text-xs text-nofx-text-muted">
              <div className="flex flex-wrap items-center gap-3">
                <span>
                  {pickLang(language, {
                    zh: '后台做空池',
                    en: 'Backend Pool',
                    ja: 'バックエンド候補',
                    ko: '백엔드 숏 풀',
                  })}
                  :{' '}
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
                  {pickLang(language, {
                    zh: '最近扫描',
                    en: 'Updated',
                    ja: '最終更新',
                    ko: '최근 스캔',
                  })}
                  : {formatUtcShort(poolSnap?.updated_at)}
                </span>
                <span>
                  {pickLang(language, {
                    zh: '下次整点',
                    en: 'Next',
                    ja: '次回',
                    ko: '다음 스캔',
                  })}
                  : {formatUtcShort(poolSnap?.next_update_at)}
                </span>
              </div>
              <button
                type="button"
                onClick={() => void fetchShortPool(true)}
                disabled={isLoadingPool}
                className="flex items-center gap-1.5 px-2.5 py-1 rounded bg-nofx-bg-lighter border border-nofx-gold/20 text-nofx-text hover:border-nofx-gold/50 transition-colors disabled:opacity-50"
              >
                <RefreshCw className={`w-3 h-3 ${isLoadingPool ? 'animate-spin' : ''}`} />
                <span>
                  {pickLang(language, {
                    zh: '立即刷新',
                    en: 'Refresh',
                    ja: '今すぐ更新',
                    ko: '새로고침',
                  })}
                </span>
              </button>
            </div>

            {poolError && (
              <div className="text-xs text-nofx-danger">{poolError}</div>
            )}
            {poolSnap?.last_error && (
              <div className="text-xs text-nofx-danger">
                {pickLang(language, {
                  zh: '最近扫描异常',
                  en: 'Last scan error',
                  ja: '直近スキャンエラー',
                  ko: '최근 스캔 오류',
                })}
                : {poolSnap.last_error}
              </div>
            )}

            {poolSnap && (poolSnap.candidates || []).length === 0 ? (
              <div className="text-xs italic text-nofx-text-muted py-2">
                {pickLang(language, {
                  zh: '近 12 小时窗口暂无命中标的（宁缺毋滥，有持仓时仍会正常管理仓位）。',
                  en: 'No active short-pool hits in the last 12h window (open positions remain managed).',
                  ja: '直近12時間ウィンドウの該当銘柄はありません（保有中ポジションの管理は継続されます）。',
                  ko: '최근 12시간 내 포착된 숏 후보가 없습니다 (보유 포지션 관리는 정상 유지됩니다).',
                })}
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
                              {pickLang(language, {
                                zh: '已跌超6%降权',
                                en: 'Extended <=-6%',
                                ja: '-6%超下落・減点',
                                ko: '-6% 초과·감점',
                              })}
                            </span>
                          )}
                          <span
                            className={`px-1.5 py-0.5 rounded font-mono ${
                              inTopN
                                ? 'bg-emerald-500/15 text-emerald-400'
                                : 'bg-[#EEF2F5] text-[#6B7280]'
                            }`}
                          >
                            {inTopN
                              ? pickLang(language, {
                                  zh: `#${idx + 1} 暴露`,
                                  en: `#${idx + 1} Exposed`,
                                  ja: `#${idx + 1} 公開`,
                                  ko: `#${idx + 1} 노출`,
                                })
                              : pickLang(language, {
                                  zh: `#${idx + 1} 候补`,
                                  en: `#${idx + 1} Reserve`,
                                  ja: `#${idx + 1} 予備`,
                                  ko: `#${idx + 1} 대기`,
                                })}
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

      {/* Static Trading Pairs */}
      {showStaticCoins && (
        <div>
          <label className="block text-sm font-medium mb-3 text-nofx-text">
            {pickLang(language, {
              zh: '固定交易对',
              en: 'Static Trading Pairs',
              ja: '固定取引ペア',
              ko: '고정 거래 페어',
            })}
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
                {pickLang(language, {
                  zh: '暂无固定交易对',
                  en: 'No static pairs configured',
                  ja: '固定銘柄が未設定です',
                  ko: '설정된 고정 페어가 없습니다',
                })}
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
                className="px-4 py-2 rounded-md flex items-center gap-2 text-sm font-medium transition-colors bg-[#E2E8F0] text-[#0F172A] border border-[#CBD5E1] hover:bg-[#CBD5E1]"
              >
                <Plus className="w-4 h-4" />
                {pickLang(language, {
                  zh: '添加币种',
                  en: 'Add Coin',
                  ja: '銘柄を追加',
                  ko: '코인 추가',
                })}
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
            {pickLang(language, {
              zh: '排除币种',
              en: 'Excluded Coins',
              ja: '除外銘柄',
              ko: '제외 코인',
            })}
          </label>
        </div>
        <p className="text-xs mb-3 text-nofx-text-muted">
          {pickLang(language, {
            zh: '这些币种将从固定列表与做空推荐池中同时排除，不会被交易',
            en: 'These coins are excluded from both static pairs and the Short Pool',
            ja: 'これらの銘柄は固定リストとショート候補プールの両方から除外されます',
            ko: '이 코인들은 고정 목록과 숏 추천 풀 모두에서 제외됩니다',
          })}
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
                  className="ml-1 hover:text-[#111827] transition-colors"
                >
                  <X className="w-3 h-3" />
                </button>
              )}
            </span>
          ))}
          {(config.excluded_coins || []).length === 0 && (
            <span className="text-xs italic text-nofx-text-muted">
              {pickLang(language, { zh: '无', en: 'None', ja: 'なし', ko: '없음' })}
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
              className="px-4 py-2 rounded-lg flex items-center gap-2 transition-colors text-sm font-medium bg-[#FEF2F2] text-[#B91C1C] border border-[#FECACA] hover:bg-[#FEE2E2]"
            >
              <Ban className="w-4 h-4" />
              {pickLang(language, {
                zh: '添加排除',
                en: 'Add Excluded',
                ja: '除外に追加',
                ko: '제외 추가',
              })}
            </button>
          </div>
        )}
      </div>
    </div>
  )
}
