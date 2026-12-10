import { useState } from 'react'
import { Plus, X, Ban } from 'lucide-react'
import { pickLang } from '../../i18n/translations'
import type { CoinSourceConfig } from '../../types'

interface CoinSourceEditorProps {
  config: CoinSourceConfig
  onChange: (config: CoinSourceConfig) => void
  disabled?: boolean
  language: string
}

// 币种来源只剩手动列表：AI500 / OI 增减榜来自第三方付费数据源（已移除），
// Hyperliquid 筛选只存在于已移除的数据来源选择器里 —— 两者都已下线，
// 老配置由后端回退到手动列表（kernel/engine.go GetCandidateCoins）。
export function CoinSourceEditor({
  config,
  onChange,
  disabled,
  language,
}: CoinSourceEditorProps) {
  const [newCoin, setNewCoin] = useState('')
  const [newExcludedCoin, setNewExcludedCoin] = useState('')

  const t = (key: string) => {
    const translations: Record<string, { zh: string; en: string; ja: string; ko: string }> = {
      staticCoins: { zh: '自定义币种', en: 'Custom Coins', ja: 'カスタム銘柄', ko: '사용자 지정 코인' },
      addCoin: { zh: '添加币种', en: 'Add Coin', ja: '銘柄を追加', ko: '코인 추가' },
      excludedCoins: { zh: '排除币种', en: 'Excluded Coins', ja: '除外銘柄', ko: '제외 코인' },
      excludedCoinsDesc: {
        zh: '这些币种将从候选列表中排除，不会被交易',
        en: 'These coins are excluded from the candidate list and will not be traded',
        ja: 'これらの銘柄は候補リストから除外され、取引対象になりません',
        ko: '이 코인들은 후보 목록에서 제외되어 거래되지 않습니다',
      },
      addExcludedCoin: { zh: '添加排除', en: 'Add Excluded', ja: '除外に追加', ko: '제외 추가' },
    }
    const entry = translations[key]
    return entry ? pickLang(language, entry) : key
  }

  // 任何编辑都把 source_type 归一化为 static —— 老配置里可能残留 ai500 / oi_top 等类型
  const update = (patch: Partial<CoinSourceConfig>) =>
    onChange({ ...config, source_type: 'static', ...patch })

  // 格式化输入币种（自动剔除历史遗留 xyz: 前缀并统一规范为 USDT 交易对）
  const formatInputSymbol = (input: string): string => {
    let s = input.trim().toUpperCase()
    if (s.startsWith('XYZ:')) {
      s = s.slice(4)
    }
    return s.endsWith('USDT') ? s : `${s}USDT`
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

  return (
    <div className="space-y-6">
      {/* 自定义币种 */}
      <div>
        <label className="block text-sm font-medium mb-3 text-nofx-text">
          {t('staticCoins')}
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
                  onClick={() => handleRemoveCoin(coin)}
                  className="ml-1 hover:text-red-400 transition-colors"
                >
                  <X className="w-3 h-3" />
                </button>
              )}
            </span>
          ))}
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
              onClick={handleAddCoin}
              className="px-4 py-2 rounded-lg flex items-center gap-2 transition-colors bg-nofx-gold text-black hover:bg-yellow-500"
            >
              <Plus className="w-4 h-4" />
              {t('addCoin')}
            </button>
          </div>
        )}
      </div>

      {/* Excluded Coins */}
      <div>
        <div className="flex items-center gap-2 mb-3">
          <Ban className="w-4 h-4 text-nofx-danger" />
          <label className="text-sm font-medium text-nofx-text">
            {t('excludedCoins')}
          </label>
        </div>
        <p className="text-xs mb-3 text-nofx-text-muted">
          {t('excludedCoinsDesc')}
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
              onClick={handleAddExcludedCoin}
              className="px-4 py-2 rounded-lg flex items-center gap-2 transition-colors text-sm bg-nofx-danger text-white hover:bg-red-600"
            >
              <Ban className="w-4 h-4" />
              {t('addExcludedCoin')}
            </button>
          </div>
        )}
      </div>
    </div>
  )
}