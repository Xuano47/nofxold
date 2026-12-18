import { useEffect, useState } from 'react'
import { createPortal } from 'react-dom'
import { Coffee, Copy, Check, X } from 'lucide-react'
import { pickLang, type Language } from '../i18n/translations'

const BSC_WALLET_ADDRESS = '0x59B7c28c236E6017df28e7F376B84579872A4E33'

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
      className="fixed inset-0 z-[100] flex items-center justify-center p-4 bg-slate-900/50 backdrop-blur-sm"
      onClick={onClose}
      role="dialog"
      aria-modal="true"
    >
      <div
        className="relative w-full max-w-md rounded-2xl bg-white border border-slate-200 shadow-2xl p-6 text-slate-800"
        onClick={(e) => e.stopPropagation()}
      >
        <button
          onClick={onClose}
          aria-label="Close"
          className="absolute right-4 top-4 p-1.5 rounded-lg text-slate-400 hover:text-slate-600 hover:bg-slate-100 transition-colors"
        >
          <X className="w-4 h-4" />
        </button>

        <div className="flex items-center gap-2.5 mb-2">
          <div className="w-9 h-9 rounded-xl bg-amber-50 border border-amber-200 flex items-center justify-center text-amber-600">
            <Coffee className="w-5 h-5" />
          </div>
          <div>
            <h3 className="text-lg font-bold text-slate-900">
              {pickLang(language, {
                zh: '请作者喝杯咖啡',
                en: 'Buy Me a Coffee',
                ja: 'コーヒーを一杯奢る',
                ko: '커피 한 잔 후원하기',
              })}
            </h3>
            <p className="text-xs text-slate-500">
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
          <div className="p-2.5 rounded-xl bg-slate-50 border border-slate-200">
            <img
              src="/images/coffee-qr.jpg"
              alt="BSC Donation QR Code"
              className="w-48 h-48 object-contain rounded-lg"
            />
          </div>
        </div>

        <div className="rounded-xl bg-slate-50 border border-slate-200 p-3">
          <div className="text-[11px] font-semibold uppercase tracking-wider text-slate-400 mb-1.5">
            BNB Smart Chain (BSC / BEP-20)
          </div>
          <div className="flex items-center gap-2">
            <code className="flex-1 text-xs font-mono text-slate-800 break-all select-all bg-white px-2.5 py-2 rounded-lg border border-slate-200">
              {BSC_WALLET_ADDRESS}
            </code>
            <button
              onClick={handleCopy}
              className={`shrink-0 inline-flex items-center gap-1.5 px-3 py-2 rounded-lg text-xs font-semibold transition-colors ${
                copied
                  ? 'bg-emerald-50 text-emerald-700 border border-emerald-200'
                  : 'bg-amber-500 hover:bg-amber-600 text-white shadow-sm'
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
      </div>
    </div>,
    document.body
  )
}
