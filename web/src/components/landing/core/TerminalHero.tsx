import { ArrowRight, Bot, ShieldCheck, Zap } from 'lucide-react'
import { useAuth } from '../../../contexts/AuthContext'
import { useLanguage } from '../../../contexts/LanguageContext'
import { pickLang } from '../../../i18n/translations'

interface TerminalHeroProps {
    onLoginClick?: () => void
}

export default function TerminalHero({ onLoginClick }: TerminalHeroProps) {
    const { user } = useAuth()
    const { language } = useLanguage()
    const isLoggedIn = !!user

    const handlePrimaryClick = () => {
        if (isLoggedIn) {
            window.location.href = '/traders'
        } else if (onLoginClick) {
            onLoginClick()
        } else {
            window.location.href = '/login'
        }
    }

    const features = pickLang(language, {
        zh: [
            {
                icon: Bot,
                title: '多模型智能驱动',
                desc: '支持 DeepSeek、Claude、OpenAI 多模型协同研判与自主策略决策'
            },
            {
                icon: Zap,
                title: '统一交易所接入',
                desc: '标准化统一调度，支持主流交易所全自动执行与资产同步'
            },
            {
                icon: ShieldCheck,
                title: '严密风控防护',
                desc: '实时账户净敞口监控、仓位限制与动态止损熔断保护'
            }
        ],
        en: [
            {
                icon: Bot,
                title: 'Multi-Model Intelligence',
                desc: 'DeepSeek, Claude, and OpenAI collaborative strategy reasoning'
            },
            {
                icon: Zap,
                title: 'Unified Exchange Hub',
                desc: 'High-speed automated order execution across major exchanges'
            },
            {
                icon: ShieldCheck,
                title: 'Autonomous Risk Shield',
                desc: 'Real-time exposure tracking, position limits & circuit breakers'
            }
        ],
        ja: [
            {
                icon: Bot,
                title: 'マルチモデルAI駆動',
                desc: 'DeepSeek・Claude・OpenAIの協調推論による自律的な戦略判断'
            },
            {
                icon: Zap,
                title: '統合取引所ハブ',
                desc: '主要取引所に対応した高速自動注文執行と資産同期'
            },
            {
                icon: ShieldCheck,
                title: '自律リスク保護',
                desc: 'リアルタイムのエクスポージャー監視、建玉制限、サーキットブレーカー'
            }
        ],
        ko: [
            {
                icon: Bot,
                title: '멀티 모델 AI 인텔리전스',
                desc: 'DeepSeek·Claude·OpenAI의 협업 추론 기반 자율 전략 판단'
            },
            {
                icon: Zap,
                title: '통합 거래소 허브',
                desc: '주요 거래소를 지원하는 고속 자동 주문 체결 및 자산 동기화'
            },
            {
                icon: ShieldCheck,
                title: '자율 리스크 방어',
                desc: '실시간 익스포저 추적, 포지션 한도 및 서킷 브레이커'
            }
        ]
    })

    return (
        <section className="relative w-full min-h-[calc(100vh-4rem)] bg-[#F7F7F5] text-[#111111] flex flex-col justify-center items-center py-16 md:py-24">
            <div className="max-w-5xl mx-auto px-6 text-center">
                {/* Brand Tag */}
                <div className="mb-8 inline-flex items-center gap-2.5 px-3.5 py-1.5 rounded-full border border-[#E5E5E2] bg-white">
                    <span className="w-2 h-2 rounded-full bg-[#15803D]" />
                    <span className="text-xs font-mono font-medium text-[#525252] tracking-wider">
                        BUNNY TRADE QUANTITATIVE SYSTEM
                    </span>
                </div>

                {/* Main Heading */}
                <h1 className="text-5xl sm:text-6xl md:text-8xl font-bold tracking-tight text-[#111111] mb-6 select-none">
                    BUNNY <span className="text-[#737373] font-normal">TRADE</span>
                </h1>

                {/* Subtitle */}
                <p className="max-w-2xl mx-auto text-base sm:text-lg md:text-xl text-[#525252] mb-10 leading-relaxed font-normal">
                    {pickLang(language, {
                        zh: '自主多模型AI交易系统。',
                        en: 'Autonomous Multi-Model AI Trading System.',
                        ja: '自律型マルチモデルAIトレードシステム。',
                        ko: '자율형 멀티 모델 AI 트레이딩 시스템.',
                    })}
                </p>

                {/* Action Button */}
                <div className="flex justify-center items-center mb-16">
                    <button
                        type="button"
                        onClick={handlePrimaryClick}
                        className="w-full sm:w-auto inline-flex items-center justify-center gap-2 bg-[#111111] hover:bg-[#262626] text-white px-8 py-3.5 font-medium text-sm tracking-wide rounded-lg transition-colors"
                    >
                        <span>
                            {pickLang(language, {
                                zh: '进入交易控制台',
                                en: 'ENTER DASHBOARD',
                                ja: 'ダッシュボードへ',
                                ko: '대시보드로 이동',
                            })}
                        </span>
                        <ArrowRight className="w-4 h-4" />
                    </button>
                </div>

                {/* 3 Core Highlights */}
                <div className="grid grid-cols-1 md:grid-cols-3 gap-4 text-left max-w-4xl mx-auto">
                    {features.map((feature, i) => (
                        <div
                            key={i}
                            className="p-6 rounded-lg bg-white border border-[#E5E5E2] hover:border-[#D4D4D0] transition-colors"
                        >
                            <div className="w-9 h-9 rounded-md bg-[#F5F5F3] border border-[#E5E5E2] flex items-center justify-center text-[#111111] mb-4">
                                <feature.icon className="w-4 h-4" />
                            </div>
                            <h3 className="text-base font-semibold text-[#111111] mb-2">
                                {feature.title}
                            </h3>
                            <p className="text-sm text-[#525252] leading-relaxed">
                                {feature.desc}
                            </p>
                        </div>
                    ))}
                </div>
            </div>
        </section>
    )
}
