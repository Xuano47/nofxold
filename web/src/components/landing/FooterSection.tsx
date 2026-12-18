import { Shield, Activity, BarChart2 } from 'lucide-react'
import { t, pickLang, Language } from '../../i18n/translations'

interface FooterSectionProps {
  language: Language
}

export default function FooterSection({ language }: FooterSectionProps) {
  const navLinks = [
    { name: t('dashboardNav', language), href: '/dashboard' },
    { name: t('strategyNav', language), href: '/strategy' },
    { name: t('realtimeNav', language), href: '/competition' },
  ]

  return (
    <footer className="bg-nofx-bg-lighter border-t border-slate-200/80 text-nofx-text-muted">
      <div className="max-w-6xl mx-auto px-4 py-10 md:py-12">
        <div className="grid grid-cols-1 md:grid-cols-3 gap-8 mb-8">
          {/* Brand */}
          <div className="md:col-span-1">
            <div className="flex items-center gap-2 mb-3">
              <span className="text-xl font-extrabold tracking-tight text-nofx-gold">
                Bunny Trade
              </span>
            </div>
            <p className="text-xs leading-relaxed text-nofx-text-muted mb-4">
              {pickLang(language, {
                zh: '新一代多模型量化交易与自主策略系统。',
                en: 'Next-generation multi-model quant trading & autonomous strategy system.',
                ja: '次世代マルチモデル・クオンツ取引＆自律型戦略システム。',
                ko: '차세대 멀티 모델 퀀트 트레이딩 및 자율 전략 시스템.',
              })}
            </p>
            <div className="flex items-center gap-2 text-[11px] text-slate-400 font-mono">
              <span className="w-2 h-2 rounded-full bg-emerald-500 animate-pulse"></span>
              <span>ENGINE: ONLINE</span>
            </div>
          </div>

          {/* Navigation */}
          <div>
            <h4 className="text-xs font-semibold uppercase tracking-wider text-nofx-text mb-3">
              {t('links', language)}
            </h4>
            <ul className="space-y-2">
              {navLinks.map((link) => (
                <li key={link.name}>
                  <a
                    href={link.href}
                    className="text-xs text-nofx-text-muted hover:text-nofx-gold transition-colors"
                  >
                    {link.name}
                  </a>
                </li>
              ))}
            </ul>
          </div>

          {/* System Specs */}
          <div>
            <h4 className="text-xs font-semibold uppercase tracking-wider text-nofx-text mb-3">
              {pickLang(language, { zh: '架构特性', en: 'Architecture', ja: 'アーキテクチャ', ko: '아키텍처' })}
            </h4>
            <ul className="space-y-2 text-xs text-nofx-text-muted">
              <li className="flex items-center gap-2">
                <Shield className="w-3.5 h-3.5 text-nofx-gold" />
                <span>{pickLang(language, { zh: '本地私钥加密存储', en: 'Local Key Vault', ja: 'ローカル秘密鍵暗号化保管', ko: '로컬 개인 키 암호화 보관' })}</span>
              </li>
              <li className="flex items-center gap-2">
                <Activity className="w-3.5 h-3.5 text-nofx-gold" />
                <span>{pickLang(language, { zh: '低延迟多模型驱动', en: 'Low Latency Execution', ja: '低遅延マルチモデル実行', ko: '저지연 멀티 모델 실행' })}</span>
              </li>
              <li className="flex items-center gap-2">
                <BarChart2 className="w-3.5 h-3.5 text-nofx-gold" />
                <span>{pickLang(language, { zh: '双向对冲与风险自愈', en: 'Risk Management Guardrails', ja: 'リスク管理ガードレール', ko: '리스크 관리 가드레일' })}</span>
              </li>
            </ul>
          </div>
        </div>

        {/* Bottom Section */}
        <div className="pt-6 border-t border-slate-200/80 text-center text-xs space-y-2">
          <p className="font-medium text-nofx-text">
            {t('footerTitle', language)}
          </p>
          <p className="text-[11px] text-slate-400 max-w-2xl mx-auto leading-normal">
            {t('footerWarning', language)}
          </p>
        </div>
      </div>
    </footer>
  )
}
