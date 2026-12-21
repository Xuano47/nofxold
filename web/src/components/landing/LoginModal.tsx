import { X } from 'lucide-react'
import { t, Language } from '../../i18n/translations'
import { useSystemConfig } from '../../hooks/useSystemConfig'

interface LoginModalProps {
  onClose: () => void
  language: Language
}

export default function LoginModal({ onClose, language }: LoginModalProps) {
  const { config: systemConfig } = useSystemConfig()
  const registrationEnabled = systemConfig?.registration_enabled !== false

  return (
    <div
      className="fixed inset-0 z-50 flex items-center justify-center p-4 bg-black/40 backdrop-blur-[2px]"
      onClick={onClose}
    >
      <div
        className="relative max-w-md w-full rounded-lg p-7 bg-white border border-[#E5E9EC] shadow-xl"
        onClick={(e) => e.stopPropagation()}
      >
        <button
          type="button"
          onClick={onClose}
          className="absolute top-4 right-4 p-1.5 rounded-md text-[#6B7280] hover:text-[#111827] hover:bg-[#EEF2F5] transition-colors"
        >
          <X className="w-4 h-4" />
        </button>
        <h2 className="text-xl font-semibold mb-2 text-[#111827]">
          {t('accessNofxPlatform', language)}
        </h2>
        <p className="text-sm mb-6 text-[#6B7280]">
          {t('loginRegisterPrompt', language)}
        </p>
        <div className="space-y-2.5">
          <button
            type="button"
            onClick={() => {
              window.history.pushState({}, '', '/login')
              window.dispatchEvent(new PopStateEvent('popstate'))
              onClose()
            }}
            className="block w-full px-5 py-2.5 rounded-md text-sm font-medium text-center bg-[#111827] text-white hover:bg-[#111827] transition-colors"
          >
            {t('signIn', language)}
          </button>
          {registrationEnabled && (
            <button
              type="button"
              onClick={() => {
                window.history.pushState({}, '', '/register')
                window.dispatchEvent(new PopStateEvent('popstate'))
                onClose()
              }}
              className="block w-full px-5 py-2.5 rounded-md text-sm font-medium text-center bg-white text-[#111827] hover:bg-[#FAFBFB] border border-[#E5E9EC] transition-colors"
            >
              {t('registerNewAccount', language)}
            </button>
          )}
        </div>
      </div>
    </div>
  )
}
