import { useEffect, useState } from 'react'
import { createPortal } from 'react-dom'
import { Coffee, Copy, Check, X, ExternalLink } from 'lucide-react'
import { pickLang, type Language } from '../i18n/translations'

const BSC_WALLET_ADDRESS = '0x59B7c28c236E6017df28e7F376B84579872A4E33'
const OKX_REFERRAL_URL = 'https://www.tapfmceaxdw.com/join/NY53RWAZ'
const BINANCE_REFERRAL_URL = 'https://www.bsmkweb.net/register?ref=39835117'

interface CoffeeModalProps {
  isOpen: boolean
  onClose: () => void
  language: Language
}

export function CoffeeModal({ isOpen, onClose, language }: CoffeeModalProps) {
  const [copied, setCopied] = useState(false)

  useEffect(() => {
    if (!isOpen) return
    const handleKeyDown = (e: KeyboardEvent) => {
      if (e.key === 'Escape') onClose()
    }
    window.addEventListener('keydown', handleKeyDown)
    return () => window.removeEventListener('keydown', handleKeyDown)
  }, [isOpen, onClose])

  useEffect(() => {
    if (!isOpen) setCopied(false)
  }, [isOpen])

  if (!isOpen || typeof document === 'undefined') return null

  const handleCopy = async () => {
    let ok = false
    if (navigator.clipboard?.writeText) {
      try {
        await navigator.clipboard.writeText(BSC_WALLET_ADDRESS)
        ok = true
      } catch {
        // Fallback for non-HTTPS contexts (e.g. plain HTTP LAN URLs)
      }
    }
    if (!ok) {
      const textarea = document.createElement('textarea')
      textarea.value = BSC_WALLET_ADDRESS
      textarea.style.position = 'fixed'
      textarea.style.opacity = '0'
      document.body.appendChild(textarea)
      textarea.select()
      try {
        ok = document.execCommand('copy')
      } finally {
        document.body.removeChild(textarea)
      }
    }
    if (ok) {
      setCopied(true)
      window.setTimeout(() => setCopied(false), 2000)
    }
  }

  return createPortal(
    <div
      className="fixed inset-0 z-[100] flex items-center justify-center p-4 bg-black/40 backdrop-blur-[2px]"
      onClick={onClose}
      role="dialog"
      aria-modal="true"
    >
      <div
        className="relative w-full max-w-md rounded-lg bg-white border border-[#E5E9EC] shadow-lg p-6 text-[#111827]"
        onClick={(e) => e.stopPropagation()}
      >
        <button
          onClick={onClose}
          aria-label="Close"
          className="absolute right-4 top-4 p-1.5 rounded-md text-[#6B7280] hover:text-[#111827] hover:bg-[#EEF2F5] transition-colors"
        >
          <X className="w-4 h-4" />
        </button>

        <div className="flex items-center gap-3 mb-2">
          <div className="w-9 h-9 rounded-md bg-amber-50 border border-amber-200 flex items-center justify-center text-amber-600">
            <Coffee className="w-4 h-4" />
          </div>
          <div>
            <h3 className="text-base font-semibold text-[#111827]">
              {pickLang(language, {
                zh: '请作者喝杯咖啡',
                en: 'Buy Me a Coffee',
                ja: 'コーヒーを一杯奢る',
                ko: '커피 한 잔 후원하기',
              })}
            </h3>
            <p className="text-xs text-[#6B7280]">
              {pickLang(language, {
                zh: '如果这套系统对你的交易有帮助，感谢支持持续维护',
                en: 'If this project helps your trading, thanks for supporting ongoing maintenance',
                ja: 'このシステムがトレードのお役に立てましたら、メンテナンス支援に感謝します',
                ko: '이 시스템이 트레이딩에 도움이 되셨다면 지속적인 유지보수 후원에 감사드립니다',
              })}
            </p>
          </div>
        </div>

        <div className="my-5 flex justify-center">
          <div className="p-2.5 rounded-md bg-[#FAFBFB] border border-[#E5E9EC]">
            <img
              src="/images/coffee-qr.jpg"
              alt="BSC Donation QR Code"
              className="w-48 h-48 object-contain rounded"
            />
          </div>
        </div>

        <div className="rounded-md bg-[#FAFBFB] border border-[#E5E9EC] p-3">
          <div className="text-[11px] font-mono font-medium uppercase tracking-wider text-[#6B7280] mb-1.5">
            BNB Smart Chain (BSC / BEP-20)
          </div>
          <div className="flex items-center gap-2">
            <code className="flex-1 text-xs font-mono text-[#111827] break-all select-all bg-white px-2.5 py-2 rounded border border-[#E5E9EC]">
              {BSC_WALLET_ADDRESS}
            </code>
            <button
              onClick={handleCopy}
              className={`shrink-0 inline-flex items-center gap-1.5 px-3 py-2 rounded-md text-xs font-medium transition-colors ${
                copied
                  ? 'bg-[#F0FDF4] text-[#15803D] border border-[#BBF7D0]'
                  : 'bg-[#111827] hover:bg-[#111827] text-white'
              }`}
            >
              {copied ? (
                <>
                  <Check className="w-3.5 h-3.5" />
                  {pickLang(language, {
                    zh: '已复制',
                    en: 'Copied',
                    ja: 'コピー済み',
                    ko: '복사됨',
                  })}
                </>
              ) : (
                <>
                  <Copy className="w-3.5 h-3.5" />
                  {pickLang(language, {
                    zh: '复制',
                    en: 'Copy',
                    ja: 'コピー',
                    ko: '복사',
                  })}
                </>
              )}
            </button>
          </div>
        </div>

        <div className="mt-3 rounded-md bg-[#FAFBFB] border border-[#E5E9EC] p-3">
          <div className="text-[11px] font-medium text-[#6B7280] mb-2">
            {pickLang(language, {
              zh: '欢迎使用作者的邀请链接',
              en: "Support via the author's referral links",
              ja: '作者の招待リンクもぜひご利用ください',
              ko: '작성자의 초대 링크도 편하게 이용해 주세요',
            })}
          </div>
          <div className="grid grid-cols-2 gap-2">
            <a
              href={OKX_REFERRAL_URL}
              target="_blank"
              rel="noopener noreferrer"
              className="flex items-center justify-between gap-1.5 px-2.5 py-2 rounded bg-white border border-[#E5E9EC] hover:border-[#111827]/30 hover:bg-[#F3F4F6] transition-colors text-xs text-[#111827]"
            >
              <span className="truncate font-medium">
                {pickLang(language, {
                  zh: '欧易 OKX',
                  en: 'OKX',
                  ja: 'OKX',
                  ko: 'OKX',
                })}
                <span className="ml-1 font-mono text-[10px] text-[#6B7280]">NY53RWAZ</span>
              </span>
              <ExternalLink className="w-3.5 h-3.5 shrink-0 text-[#6B7280]" />
            </a>
            <a
              href={BINANCE_REFERRAL_URL}
              target="_blank"
              rel="noopener noreferrer"
              className="flex items-center justify-between gap-1.5 px-2.5 py-2 rounded bg-white border border-[#E5E9EC] hover:border-[#111827]/30 hover:bg-[#F3F4F6] transition-colors text-xs text-[#111827]"
            >
              <span className="truncate font-medium">
                {pickLang(language, {
                  zh: '币安 Binance',
                  en: 'Binance',
                  ja: 'Binance',
                  ko: 'Binance',
                })}
                <span className="ml-1 font-mono text-[10px] text-[#6B7280]">39835117</span>
              </span>
              <ExternalLink className="w-3.5 h-3.5 shrink-0 text-[#6B7280]" />
            </a>
          </div>
        </div>
      </div>
    </div>,
    document.body
  )
}
