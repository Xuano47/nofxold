import { useState } from 'react'
import { Terminal, Copy, Check, ChevronRight, Server, Command, Shield } from 'lucide-react'
import { useLanguage } from '../../../contexts/LanguageContext'
import { pickLang } from '../../../i18n/translations'

export default function DeploymentHub() {
    const { language } = useLanguage()
    const [copied, setCopied] = useState(false)
    const installCmd = 'docker compose up -d'

    const handleCopy = () => {
        navigator.clipboard.writeText(installCmd)
        setCopied(true)
        setTimeout(() => setCopied(false), 2000)
    }

    return (
        <section className="py-20 bg-[#F7F7F5] border-t border-[#E5E5E2]">
            <div className="max-w-7xl mx-auto px-6">
                <div className="grid grid-cols-1 lg:grid-cols-2 gap-12 items-center">
                    {/* Left Column */}
                    <div className="space-y-6">
                        <div className="flex items-center gap-2 text-[#525252] font-mono text-xs tracking-[0.18em] uppercase">
                            <Server className="w-4 h-4 text-[#111111]" /> System Deployment
                        </div>

                        <h2 className="text-4xl md:text-5xl font-bold text-[#111111] leading-tight tracking-tight">
                            DEPLOY <span className="text-[#737373] font-normal">INSTANTLY</span>
                        </h2>

                        <p className="text-[#525252] text-base leading-relaxed">
                            Initialize your own high-frequency trading node in seconds.
                            Launch autonomous quant agents and services with a single command.
                        </p>

                        <div className="grid grid-cols-1 sm:grid-cols-2 gap-4 pt-2">
                            {[
                                { icon: Command, label: 'One-Line Launch', desc: 'Docker Compose ready' },
                                { icon: Shield, label: 'Isolated Sandbox', desc: 'Local database & encrypted keys' },
                            ].map((item, i) => (
                                <div
                                    key={i}
                                    className="flex gap-3.5 items-start p-4 rounded-lg bg-white border border-[#E5E5E2] hover:border-[#D4D4D0] transition-colors"
                                >
                                    <div className="p-2 rounded-md bg-[#F5F5F3] border border-[#E5E5E2] text-[#111111]">
                                        <item.icon className="w-4 h-4" />
                                    </div>
                                    <div>
                                        <h4 className="text-[#111111] font-semibold font-mono text-sm mb-0.5">
                                            {item.label}
                                        </h4>
                                        <p className="text-[#737373] text-xs">{item.desc}</p>
                                    </div>
                                </div>
                            ))}
                        </div>
                    </div>

                    {/* Right Column: Command Box */}
                    <div className="rounded-lg overflow-hidden bg-white border border-[#E5E5E2] p-6">
                        <div className="flex items-center justify-between pb-3.5 mb-4 border-b border-[#ECECE8]">
                            <div className="text-xs font-mono text-[#737373] flex items-center gap-2 font-medium">
                                <Terminal className="w-3.5 h-3.5 text-[#111111]" />
                                operator@bunny-trade:~
                            </div>
                            <span className="text-xs font-mono text-[#737373]">Docker</span>
                        </div>

                        <div className="font-mono text-sm md:text-base">
                            <div className="mb-3 text-[#737373] text-xs">
                                # {pickLang(language, {
                                    zh: '启动 Bunny Trade 节点',
                                    en: 'Start Bunny Trade node',
                                    ja: 'Bunny Trade ノードを起動',
                                    ko: 'Bunny Trade 노드 시작',
                                })}
                            </div>
                            <div
                                className="group flex items-center gap-3 p-4 rounded-md bg-[#FAFAF9] border border-[#E5E5E2] hover:border-[#111111] cursor-pointer transition-colors"
                                onClick={handleCopy}
                            >
                                <span className="text-[#111111]">
                                    <ChevronRight className="w-4 h-4" />
                                </span>
                                <code className="text-[#111111] font-semibold font-mono flex-1 break-all">
                                    {installCmd}
                                </code>

                                <div>
                                    {copied ? (
                                        <div className="flex items-center gap-1 text-[#15803D] bg-[#F0FDF4] border border-[#BBF7D0] px-2.5 py-1 rounded text-xs font-medium">
                                            <Check className="w-3.5 h-3.5" />{' '}
                                            {pickLang(language, {
                                                zh: '已复制',
                                                en: 'Copied',
                                                ja: 'コピー済み',
                                                ko: '복사됨',
                                            })}
                                        </div>
                                    ) : (
                                        <div className="text-[#525252] bg-white border border-[#E5E5E2] p-1.5 rounded group-hover:text-[#111111] group-hover:border-[#D4D4D0] transition-colors">
                                            <Copy className="w-4 h-4" />
                                        </div>
                                    )}
                                </div>
                            </div>
                        </div>
                    </div>
                </div>
            </div>
        </section>
    )
}
