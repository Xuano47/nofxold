import { useState, useRef, useEffect, useCallback } from 'react'
import { createPortal } from 'react-dom'
import { HelpCircle } from 'lucide-react'
import katex from 'katex'
import 'katex/dist/katex.min.css'
import { pickLang } from '../i18n/translations'

export interface MetricDefinition {
  key: string
  nameEn: string
  nameZh: string
  nameJa: string
  nameKo: string
  formula: string // LaTeX formula
  descriptionEn: string
  descriptionZh: string
  descriptionJa: string
  descriptionKo: string
}

// Metric definitions with formulas
export const METRIC_DEFINITIONS: Record<string, MetricDefinition> = {
  total_return: {
    key: 'total_return',
    nameEn: 'Total Return',
    nameZh: '总收益率',
    nameJa: '総収益率',
    nameKo: '총 수익률',
    formula: 'R_{total} = \\frac{V_{end} - V_{start}}{V_{start}} \\times 100\\%',
    descriptionEn: 'Measures overall portfolio performance from start to end',
    descriptionZh: '衡量投资组合从开始到结束的整体收益表现',
    descriptionJa: '開始から終了までのポートフォリオ全体の収益パフォーマンスを測定',
    descriptionKo: '시작부터 종료까지 포트폴리오의 전체 수익 성과를 측정합니다',
  },
  annualized_return: {
    key: 'annualized_return',
    nameEn: 'Annualized Return',
    nameZh: '年化收益率',
    nameJa: '年率収益率',
    nameKo: '연환산 수익률',
    formula: 'R_{ann} = \\left(1 + R_{total}\\right)^{\\frac{252}{n}} - 1',
    descriptionEn: 'Standardized yearly return rate (252 trading days)',
    descriptionZh: '标准化年度收益率（按252个交易日计算）',
    descriptionJa: '年換算の標準化リターン率（252営業日基準）',
    descriptionKo: '연간으로 표준화한 수익률 (252거래일 기준)',
  },
  max_drawdown: {
    key: 'max_drawdown',
    nameEn: 'Maximum Drawdown',
    nameZh: '最大回撤',
    nameJa: '最大ドローダウン',
    nameKo: '최대 낙폭 (MDD)',
    formula: 'MDD = \\max_{t} \\left( \\frac{Peak_t - Trough_t}{Peak_t} \\right)',
    descriptionEn: 'Largest peak-to-trough decline during the period',
    descriptionZh: '期间内从峰值到谷底的最大跌幅',
    descriptionJa: '期間内の最高値から最安値までの最大下落率',
    descriptionKo: '해당 기간 중 고점 대비 저점의 최대 하락폭',
  },
  sharpe_ratio: {
    key: 'sharpe_ratio',
    nameEn: 'Sharpe Ratio',
    nameZh: '夏普比率',
    nameJa: 'シャープレシオ',
    nameKo: '샤프 비율',
    formula: 'SR = \\frac{\\bar{r} - r_f}{\\sigma}',
    descriptionEn: 'Risk-adjusted return per unit of volatility (r̄=avg return, rf=risk-free rate, σ=std dev)',
    descriptionZh: '单位波动风险下的超额收益（r̄=平均收益，rf=无风险利率，σ=标准差）',
    descriptionJa: 'ボラティリティ1単位あたりの超過リターン（r̄=平均収益、rf=無リスク金利、σ=標準偏差）',
    descriptionKo: '변동성 1단위당 초과 수익 (r̄=평균 수익률, rf=무위험 이자율, σ=표준편차)',
  },
  sortino_ratio: {
    key: 'sortino_ratio',
    nameEn: 'Sortino Ratio',
    nameZh: '索提诺比率',
    nameJa: 'ソルティノレシオ',
    nameKo: '소르티노 비율',
    formula: 'Sortino = \\frac{\\bar{r} - r_f}{\\sigma_d}',
    descriptionEn: 'Return per unit of downside risk (σd=downside deviation)',
    descriptionZh: '单位下行风险的收益（σd=下行标准差）',
    descriptionJa: '下方リスク1単位あたりのリターン（σd=下方偏差）',
    descriptionKo: '하방 위험 1단위당 수익률 (σd=하방 표준편차)',
  },
  calmar_ratio: {
    key: 'calmar_ratio',
    nameEn: 'Calmar Ratio',
    nameZh: '卡玛比率',
    nameJa: 'カルマーレシオ',
    nameKo: '칼마 비율',
    formula: 'Calmar = \\frac{R_{ann}}{|MDD|}',
    descriptionEn: 'Annualized return divided by maximum drawdown',
    descriptionZh: '年化收益率与最大回撤的比值',
    descriptionJa: '年率収益率を最大ドローダウンで割った指標',
    descriptionKo: '연환산 수익률을 최대 낙폭으로 나눈 위험 대비 성과 지표',
  },
  win_rate: {
    key: 'win_rate',
    nameEn: 'Win Rate',
    nameZh: '胜率',
    nameJa: '勝率',
    nameKo: '승률',
    formula: 'WinRate = \\frac{N_{win}}{N_{total}} \\times 100\\%',
    descriptionEn: 'Percentage of profitable trades',
    descriptionZh: '盈利交易占总交易数的百分比',
    descriptionJa: '全取引に占める利益確定取引の割合',
    descriptionKo: '전체 거래 중 수익을 낸 거래의 비율',
  },
  profit_factor: {
    key: 'profit_factor',
    nameEn: 'Profit Factor',
    nameZh: '盈亏比',
    nameJa: 'プロフィットファクター',
    nameKo: '수익 팩터',
    formula: 'PF = \\frac{\\sum Profits}{|\\sum Losses|}',
    descriptionEn: 'Ratio of gross profit to gross loss',
    descriptionZh: '总盈利与总亏损的比值',
    descriptionJa: '総利益と総損失の比率',
    descriptionKo: '총이익을 총손실의 절대값으로 나눈 비율',
  },
  volatility: {
    key: 'volatility',
    nameEn: 'Volatility',
    nameZh: '波动率',
    nameJa: 'ボラティリティ',
    nameKo: '변동성',
    formula: '\\sigma = \\sqrt{\\frac{1}{n}\\sum_{i=1}^{n}(r_i - \\bar{r})^2}',
    descriptionEn: 'Standard deviation of returns',
    descriptionZh: '收益率的标准差',
    descriptionJa: '収益率の標準偏差',
    descriptionKo: '수익률의 표준편차',
  },
  var_95: {
    key: 'var_95',
    nameEn: 'VaR (95%)',
    nameZh: '风险价值',
    nameJa: 'VaR (95%)',
    nameKo: 'VaR (95%)',
    formula: 'P(R < VaR_{95\\%}) = 5\\%',
    descriptionEn: '95% confidence level maximum expected loss',
    descriptionZh: '95%置信水平下的最大预期损失',
    descriptionJa: '95%信頼水準における最大予想損失',
    descriptionKo: '95% 신뢰수준에서의 최대 예상 손실',
  },
  alpha: {
    key: 'alpha',
    nameEn: 'Alpha',
    nameZh: '超额收益',
    nameJa: 'アルファ (超過収益)',
    nameKo: '알파 (초과 수익)',
    formula: '\\alpha = R_{portfolio} - R_{benchmark}',
    descriptionEn: 'Excess return over benchmark',
    descriptionZh: '相对于基准的超额收益',
    descriptionJa: 'ベンチマークに対する超過収益率',
    descriptionKo: '벤치마크 대비 초과 수익률',
  },
  beta: {
    key: 'beta',
    nameEn: 'Beta',
    nameZh: '贝塔系数',
    nameJa: 'ベータ値',
    nameKo: '베타 계수',
    formula: '\\beta = \\frac{Cov(R_p, R_m)}{Var(R_m)}',
    descriptionEn: 'Portfolio sensitivity to market movements',
    descriptionZh: '投资组合对市场波动的敏感度',
    descriptionJa: '市場全体の値動きに対するポートフォリオの感応度',
    descriptionKo: '시장 전체 변동성에 대한 포트폴리오의 민감도',
  },
  information_ratio: {
    key: 'information_ratio',
    nameEn: 'Information Ratio',
    nameZh: '信息比率',
    nameJa: 'インフォメーションレシオ',
    nameKo: '정보 비율',
    formula: 'IR = \\frac{\\alpha}{\\sigma_{tracking}}',
    descriptionEn: 'Alpha per unit of tracking error',
    descriptionZh: '单位跟踪误差的超额收益',
    descriptionJa: 'トラッキングエラー1単位あたりの超過収益',
    descriptionKo: '추적 오차 1단위당 초과 수익',
  },
  avg_trade_pnl: {
    key: 'avg_trade_pnl',
    nameEn: 'Avg Trade PnL',
    nameZh: '平均盈亏',
    nameJa: '平均損益',
    nameKo: '거래당 평균 손익',
    formula: '\\bar{PnL} = \\frac{\\sum PnL_i}{N}',
    descriptionEn: 'Average profit/loss per trade',
    descriptionZh: '每笔交易的平均盈亏',
    descriptionJa: '1取引あたりの平均損益',
    descriptionKo: '거래 1건당 평균 손익',
  },
  expectancy: {
    key: 'expectancy',
    nameEn: 'Expectancy',
    nameZh: '期望收益',
    nameJa: '期待値',
    nameKo: '기대 수익',
    formula: 'E = (WinRate \\times \\bar{W}) - (LossRate \\times \\bar{L})',
    descriptionEn: 'Expected return per trade',
    descriptionZh: '每笔交易的期望收益',
    descriptionJa: '1取引あたりの期待収益',
    descriptionKo: '거래 1건당 기대 수익률',
  },
}

interface FormulaRendererProps {
  formula: string
  displayMode?: boolean
}

function FormulaRenderer({ formula, displayMode = true }: FormulaRendererProps) {
  const containerRef = useRef<HTMLDivElement>(null)

  useEffect(() => {
    if (containerRef.current) {
      try {
        katex.render(formula, containerRef.current, {
          throwOnError: false,
          displayMode,
          output: 'html',
        })
      } catch (e) {
        console.error('KaTeX render error:', e)
        containerRef.current.textContent = formula
      }
    }
  }, [formula, displayMode])

  return <div ref={containerRef} className="formula-container" />
}

interface TooltipPosition {
  top: number
  left: number
  placement: 'top' | 'bottom'
}

interface MetricTooltipProps {
  metricKey: string
  language?: string
  size?: number
  className?: string
}

export function MetricTooltip({
  metricKey,
  language = 'en',
  size = 14,
  className = '',
}: MetricTooltipProps) {
  const [show, setShow] = useState(false)
  const [position, setPosition] = useState<TooltipPosition>({ top: 100, left: 100, placement: 'bottom' })
  const buttonRef = useRef<HTMLButtonElement>(null)
  const tooltipWidth = 340
  const tooltipHeight = 220

  const metric = METRIC_DEFINITIONS[metricKey]

  const calculatePosition = useCallback(() => {
    if (!buttonRef.current) return

    const rect = buttonRef.current.getBoundingClientRect()
    const viewportHeight = window.innerHeight
    const viewportWidth = window.innerWidth

    // Calculate center position (fixed positioning uses viewport coordinates)
    let left = rect.left + rect.width / 2 - tooltipWidth / 2

    // Clamp to viewport bounds with padding
    const padding = 16
    left = Math.max(padding, Math.min(left, viewportWidth - tooltipWidth - padding))

    // Decide placement: prefer bottom for reliability
    const spaceBelow = viewportHeight - rect.bottom

    let placement: 'top' | 'bottom' = 'bottom'
    let top: number

    if (spaceBelow >= tooltipHeight + 20) {
      // Enough space below
      placement = 'bottom'
      top = rect.bottom + 8
    } else {
      // Show above
      placement = 'top'
      top = Math.max(8, rect.top - tooltipHeight - 8)
    }

    // Ensure top is never negative
    top = Math.max(8, top)

    setPosition({ top, left, placement })
  }, [])

  const handleMouseEnter = useCallback(() => {
    calculatePosition()
    setShow(true)
  }, [calculatePosition])

  const handleMouseLeave = useCallback(() => {
    setShow(false)
  }, [])

  if (!metric) {
    return null
  }

  const name = pickLang(language, {
    zh: metric.nameZh,
    en: metric.nameEn,
    ja: metric.nameJa,
    ko: metric.nameKo,
  })
  const description = pickLang(language, {
    zh: metric.descriptionZh,
    en: metric.descriptionEn,
    ja: metric.descriptionJa,
    ko: metric.descriptionKo,
  })

  const tooltipContent = (
    <div
      onMouseEnter={() => setShow(true)}
      onMouseLeave={() => setShow(false)}
      style={{
        position: 'fixed',
        top: `${position.top}px`,
        left: `${position.left}px`,
        width: `${tooltipWidth}px`,
        zIndex: 99999,
        pointerEvents: 'auto',
      }}
    >
      <div
        style={{
          background: '#FFFFFF',
          border: '1px solid #E2E8F0',
          borderRadius: '12px',
          padding: '16px',
          boxShadow: '0 20px 25px -5px rgba(0, 0, 0, 0.1), 0 10px 10px -5px rgba(0, 0, 0, 0.04)',
        }}
      >
        {/* Header */}
        <div style={{
          display: 'flex',
          alignItems: 'center',
          gap: '8px',
          marginBottom: '12px',
          paddingBottom: '8px',
          borderBottom: '1px solid #E2E8F0'
        }}>
          <div style={{
            width: '8px',
            height: '8px',
            borderRadius: '50%',
            background: '#2563EB'
          }} />
          <span style={{ fontWeight: 'bold', fontSize: '14px', color: '#0F172A' }}>
            {name}
          </span>
        </div>

        {/* Formula */}
        <div style={{
          background: '#F8FAFC',
          border: '1px solid #E2E8F0',
          borderRadius: '8px',
          padding: '12px',
          marginBottom: '12px'
        }}>
          <div style={{ fontSize: '12px', color: '#64748B', marginBottom: '8px', fontWeight: 500 }}>
            {pickLang(language, { zh: '计算公式', en: 'Formula', ja: '計算式', ko: '계산 공식' })}
          </div>
          <div style={{
            display: 'flex',
            justifyContent: 'center',
            alignItems: 'center',
            padding: '8px 4px',
            color: '#0F172A',
            overflowX: 'auto',
            overflowY: 'hidden',
            maxWidth: '100%',
            WebkitOverflowScrolling: 'touch',
          }}>
            <FormulaRenderer formula={metric.formula} displayMode={false} />
          </div>
        </div>

        {/* Description */}
        <p style={{ fontSize: '12px', lineHeight: '1.5', color: '#475569', margin: 0 }}>
          {description}
        </p>
      </div>
    </div>
  )

  return (
    <>
      <button
        ref={buttonRef}
        type="button"
        onMouseEnter={handleMouseEnter}
        onMouseLeave={handleMouseLeave}
        onClick={(e) => {
          e.stopPropagation()
          if (!show) {
            calculatePosition()
          }
          setShow(!show)
        }}
        className={`p-0.5 rounded-full transition-colors hover:bg-slate-100 ${className}`}
        style={{ color: '#94A3B8' }}
        aria-label={`Info about ${name}`}
      >
        <HelpCircle size={size} />
      </button>

      {show && createPortal(tooltipContent, document.body)}
    </>
  )
}

// Convenience component for inline metric label with tooltip
interface MetricLabelProps {
  metricKey: string
  label?: string
  language?: string
  className?: string
}

export function MetricLabel({ metricKey, label, language = 'en', className = '' }: MetricLabelProps) {
  const metric = METRIC_DEFINITIONS[metricKey]
  const displayLabel =
    label ||
    (metric
      ? pickLang(language, {
          zh: metric.nameZh,
          en: metric.nameEn,
          ja: metric.nameJa,
          ko: metric.nameKo,
        })
      : metricKey)

  return (
    <span className={`inline-flex items-center gap-1 ${className}`}>
      {displayLabel}
      <MetricTooltip metricKey={metricKey} language={language} size={12} />
    </span>
  )
}
