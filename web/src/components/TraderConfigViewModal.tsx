import { useLanguage } from '../contexts/LanguageContext'
import { pickLang } from '../i18n/translations'
import type { TraderConfigData } from '../types'

// 提取下划线后面的名称部分
function getShortName(fullName: string): string {
  const parts = fullName.split('_')
  return parts.length > 1 ? parts[parts.length - 1] : fullName
}

interface TraderConfigViewModalProps {
  isOpen: boolean
  onClose: () => void
  traderData?: TraderConfigData | null
}

export function TraderConfigViewModal({
  isOpen,
  onClose,
  traderData,
}: TraderConfigViewModalProps) {
  const { language } = useLanguage()
  if (!isOpen || !traderData) return null

  const p = <T,>(zh: T, en: T, ja: T, ko: T) => pickLang(language, { zh, en, ja, ko })

  const InfoRow = ({
    label,
    value,
  }: {
    label: string
    value: string | number | boolean
  }) => (
    <div className="flex justify-between items-start py-2.5 border-b border-slate-100 last:border-b-0">
      <span className="text-sm text-slate-500 font-medium">{label}</span>
      <span className="text-sm text-slate-900 font-mono font-semibold text-right">
        {typeof value === 'boolean' ? (value ? p('是', 'Yes', 'はい', '예') : p('否', 'No', 'いいえ', '아니오')) : value}
      </span>
    </div>
  )

  return (
    <div className="fixed inset-0 z-50 flex items-center justify-center bg-slate-900/40 backdrop-blur-sm p-4">
      <div
        className="bg-white border border-slate-200 rounded-2xl shadow-xl max-w-2xl w-full mx-4 max-h-[90vh] overflow-y-auto"
        onClick={(e) => e.stopPropagation()}
      >
        {/* Header */}
        <div className="flex items-center justify-between p-6 border-b border-slate-200 bg-slate-50/50">
          <div>
            <h2 className="text-xl font-bold text-slate-900">
              {p('交易员配置', 'Trader Configuration', 'トレーダー設定', '트레이더 설정')}
            </h2>
            <p className="text-sm text-slate-500 mt-0.5">
              {p(
                `${traderData.trader_name} 的配置信息`,
                `Configuration for ${traderData.trader_name}`,
                `${traderData.trader_name} の設定情報`,
                `${traderData.trader_name} 설정 정보`
              )}
            </p>
          </div>
          <div className="flex items-center gap-2">
            {/* Running Status */}
            <div
              className={`px-3 py-1 rounded-full text-xs font-bold flex items-center gap-1.5 border ${
                traderData.is_running
                  ? 'bg-emerald-50 text-emerald-700 border-emerald-200'
                  : 'bg-red-50 text-red-700 border-red-200'
              }`}
            >
              <span className={`w-2 h-2 rounded-full ${traderData.is_running ? 'bg-emerald-500' : 'bg-red-500'}`}></span>
              {traderData.is_running
                ? p('运行中', 'Running', '稼働中', '실행 중')
                : p('已停止', 'Stopped', '停止中', '중지됨')}
            </div>
            <button
              onClick={onClose}
              className="w-8 h-8 rounded-lg text-slate-400 hover:text-slate-700 hover:bg-slate-100 transition-colors flex items-center justify-center font-bold"
            >
              ✕
            </button>
          </div>
        </div>

        {/* Content */}
        <div className="p-6 space-y-6">
          {/* Basic Info */}
          <div className="bg-slate-50 border border-slate-200 rounded-xl p-5">
            <h3 className="text-base font-bold text-slate-900 mb-4 flex items-center gap-2">
              🤖 {p('基础信息', 'Basic Information', '基本情報', '기본 정보')}
            </h3>
            <div className="space-y-1">
              <InfoRow
                label={p('交易员名称', 'Trader Name', 'トレーダー名', '트레이더 이름')}
                value={traderData.trader_name}
              />
              {traderData.is_advisory && (
                <InfoRow
                  label={p('运行模式', 'Mode', '動作モード', '실행 모드')}
                  value={p('盯盘 AI（只读不下单）', 'Watch AI (Read-only)', '監視AI（注文なし）', '관망 AI (주문 없음)')}
                />
              )}
              <InfoRow
                label={p('AI模型', 'AI Model', 'AIモデル', 'AI 모델')}
                value={getShortName(traderData.ai_model).toUpperCase()}
              />
              <InfoRow
                label={p('交易所', 'Exchange', '取引所', '거래소')}
                value={
                  traderData.exchange_id
                    ? getShortName(traderData.exchange_id).toUpperCase()
                    : p('虚拟账户（不读交易所）', 'Virtual Account', '仮想口座', '가상 계좌')
                }
              />
              <InfoRow
                label={p('初始余额', 'Initial Balance', '初期残高', '초기 잔고')}
                value={`$${traderData.initial_balance.toLocaleString()}`}
              />
              <InfoRow
                label={p('保证金模式', 'Margin Mode', 'マージンモード', '마진 모드')}
                value={traderData.is_cross_margin ? p('全仓', 'Cross', 'クロス', '교차') : p('逐仓', 'Isolated', '分離', '격리')}
              />
              <InfoRow
                label={p('持仓扫描间隔', 'Scan w/ Position', 'ポジション時間隔', '포지션 보유 시 주기')}
                value={`${traderData.scan_interval_minutes || 3} ${p('分钟', 'min', '分', '분')}`}
              />
              <InfoRow
                label={p('空仓扫描间隔', 'Scan When Flat', 'ノーポジション時間隔', '무포지션 시 주기')}
                value={`${traderData.idle_scan_interval_minutes || 15} ${p('分钟', 'min', '分', '분')}`}
              />
              <InfoRow
                label={p('电报通知', 'Telegram Alerts', 'Telegram通知', '텔레그램 알림')}
                value={Boolean(traderData.notify_telegram)}
              />
            </div>
          </div>

          {/* Strategy Info - only show if strategy is bound */}
          {traderData.strategy_id && (
            <div className="bg-slate-50 border border-slate-200 rounded-xl p-5">
              <h3 className="text-base font-bold text-slate-900 mb-4 flex items-center gap-2">
                📋 {p('使用策略', 'Active Strategy', '使用ストラテジー', '사용 전략')}
              </h3>
              <div className="space-y-1">
                <InfoRow
                  label={p('策略名称', 'Strategy Name', 'ストラテジー名', '전략 이름')}
                  value={traderData.strategy_name || traderData.strategy_id}
                />
              </div>
            </div>
          )}
        </div>

        {/* Footer */}
        <div className="flex justify-end p-5 border-t border-slate-200 bg-slate-50/50">
          <button
            onClick={onClose}
            className="px-6 py-2.5 bg-white text-slate-700 rounded-lg hover:bg-slate-100 transition-all font-semibold border border-slate-300 shadow-sm"
          >
            {p('关闭', 'Close', '閉じる', '닫기')}
          </button>
        </div>
      </div>
    </div>
  )
}
