import React, { useState, useEffect } from 'react'
import { useAuth } from '../contexts/AuthContext'
import { useLanguage } from '../contexts/LanguageContext'
import { t, pickLang } from '../i18n/translations'
import { Eye, EyeOff, ArrowLeft } from 'lucide-react'
// import { Input } from './ui/input' // Removed unused import
import { toast } from 'sonner'
import { useSystemConfig } from '../hooks/useSystemConfig'

export function LoginPage() {
  const { language } = useLanguage()
  const { login, loginAdmin } = useAuth()
  const [email, setEmail] = useState('')
  const [password, setPassword] = useState('')
  const [showPassword, setShowPassword] = useState(false)
  const [error, setError] = useState('')
  const [loading, setLoading] = useState(false)
  const [adminPassword, setAdminPassword] = useState('')
  const adminMode = false
  const { config: systemConfig } = useSystemConfig()
  const registrationEnabled = systemConfig?.registration_enabled !== false
  const [expiredToastId, setExpiredToastId] = useState<string | number | null>(null)

  // Show notification if user was redirected here due to 401
  useEffect(() => {
    if (sessionStorage.getItem('from401') === 'true') {
      const id = toast.warning(t('sessionExpired', language), {
        duration: Infinity // Keep showing until user dismisses or logs in
      })
      setExpiredToastId(id)
      sessionStorage.removeItem('from401')
    }
  }, [language])

  const handleAdminLogin = async (e: React.FormEvent) => {
    e.preventDefault()
    setError('')
    setLoading(true)
    const result = await loginAdmin(adminPassword)
    if (!result.success) {
      const msg = result.message || t('loginFailed', language)
      setError(msg)
      toast.error(msg)
    } else {
      // Dismiss the "login expired" toast on successful login
      if (expiredToastId) {
        toast.dismiss(expiredToastId)
      }
    }
    setLoading(false)
  }

  const handleLogin = async (e: React.FormEvent) => {
    e.preventDefault()
    setError('')
    setLoading(true)

    const result = await login(email, password)

    if (result.success) {
      // Dismiss the "login expired" toast on successful login.
      if (expiredToastId) {
        toast.dismiss(expiredToastId)
      }
    } else {
      const msg = result.message || t('loginFailed', language)
      setError(msg)
      toast.error(msg)
    }

    setLoading(false)
  }

  return (
    <div className="min-h-screen bg-[#F4F6F8] text-[#111827] flex items-center justify-center py-12 px-4">
      <div className="w-full max-w-md">
        <div className="mb-6">
          <button
            type="button"
            onClick={() => (window.location.href = '/')}
            className="inline-flex items-center gap-1.5 text-xs font-medium text-[#6B7280] hover:text-[#111827] px-3 py-1.5 rounded-md border border-[#E5E9EC] bg-white transition-colors"
          >
            <ArrowLeft className="w-3.5 h-3.5" />
            <span>{pickLang(language, { zh: '返回首页', en: 'Back to Home', ja: 'ホームに戻る', ko: '홈으로 돌아가기' })}</span>
          </button>
        </div>

        <div className="mb-6 text-center">
          <div className="text-xl font-semibold tracking-tight text-[#111827] mb-1">
            Bunny Trade
          </div>
          <h1 className="text-lg font-semibold text-[#111827]">
            {pickLang(language, { zh: '用户登录', en: 'Sign In', ja: 'ログイン', ko: '로그인' })}
          </h1>
        </div>

        <div className="bg-white border border-[#E5E9EC] rounded-lg overflow-hidden">
          <div className="p-6 md:p-7">
            {adminMode ? (
              <form onSubmit={handleAdminLogin} className="space-y-4">
                <div>
                  <label className="block text-xs font-medium text-[#111827] mb-1.5">Admin Key</label>
                  <input
                    type="password"
                    value={adminPassword}
                    onChange={(e) => setAdminPassword(e.target.value)}
                    className="w-full bg-white border border-[#E5E9EC] rounded-md px-3.5 py-2.5 text-sm focus:border-[#111827] outline-none transition-colors placeholder-[#9CA3AF] text-[#111827] font-mono"
                    placeholder="ENTER_ROOT_PASSWORD"
                    required
                  />
                </div>

                {error && (
                  <div className="text-xs bg-[#FEF2F2] border border-[#FECACA] text-[#B91C1C] px-3 py-2 rounded-md">
                    {error}
                  </div>
                )}

                <button
                  type="submit"
                  disabled={loading}
                  className="w-full bg-[#111827] text-white font-medium py-2.5 px-4 rounded-md text-xs hover:bg-[#111827] transition-colors disabled:opacity-50 disabled:cursor-not-allowed"
                >
                  {loading
                    ? pickLang(language, { zh: '正在验证...', en: 'Verifying...', ja: '認証中...', ko: '확인 중...' })
                    : pickLang(language, { zh: '确认登录', en: 'Sign In', ja: 'ログイン確認', ko: '로그인 확인' })}
                </button>
              </form>
            ) : (
              <form onSubmit={handleLogin} className="space-y-4">
                <div>
                  <label className="block text-xs font-medium text-[#111827] mb-1.5">{t('email', language)}</label>
                  <input
                    type="email"
                    value={email}
                    onChange={(e) => setEmail(e.target.value)}
                    className="w-full bg-white border border-[#E5E9EC] rounded-md px-3.5 py-2.5 text-sm focus:border-[#111827] outline-none transition-colors placeholder-[#9CA3AF] text-[#111827]"
                    placeholder="user@bunny.trade"
                    required
                  />
                </div>

                <div>
                  <label className="block text-xs font-medium text-[#111827] mb-1.5">{t('password', language)}</label>
                  <div className="relative">
                    <input
                      type={showPassword ? 'text' : 'password'}
                      value={password}
                      onChange={(e) => setPassword(e.target.value)}
                      className="w-full bg-white border border-[#E5E9EC] rounded-md px-3.5 py-2.5 text-sm focus:border-[#111827] outline-none transition-colors placeholder-[#9CA3AF] text-[#111827] pr-10"
                      placeholder="••••••••••••"
                      required
                    />
                    <button
                      type="button"
                      onClick={() => setShowPassword(!showPassword)}
                      className="absolute right-3 top-1/2 -translate-y-1/2 text-[#6B7280] hover:text-[#111827] transition-colors"
                    >
                      {showPassword ? <EyeOff size={15} /> : <Eye size={15} />}
                    </button>
                  </div>
                </div>

                {error && (
                  <div className="text-xs bg-[#FEF2F2] border border-[#FECACA] text-[#B91C1C] px-3 py-2 rounded-md">
                    {error}
                  </div>
                )}

                <button
                  type="submit"
                  disabled={loading}
                  className="w-full bg-[#111827] text-white font-medium py-2.5 px-4 rounded-md text-xs hover:bg-[#111827] transition-colors disabled:opacity-50 disabled:cursor-not-allowed"
                >
                  {loading
                    ? pickLang(language, { zh: '登录中...', en: 'Signing in...', ja: 'ログイン中...', ko: '로그인 중...' })
                    : pickLang(language, { zh: '登录', en: 'Sign In', ja: 'ログイン', ko: '로그인' })}
                </button>
              </form>
            )}
          </div>
        </div>

        {!adminMode && registrationEnabled && (
          <div className="text-center mt-5">
            <p className="text-xs text-[#6B7280]">
              {pickLang(language, { zh: '还没有账号？', en: "Don't have an account?", ja: 'アカウントをお持ちでないですか？', ko: '계정이 없으신가요?' })}{' '}
              <button
                type="button"
                onClick={() => (window.location.href = '/register')}
                className="text-[#111827] font-semibold hover:underline ml-1"
              >
                {pickLang(language, { zh: '立即注册', en: 'Sign Up', ja: '新規登録', ko: '지금 가입하기' })}
              </button>
            </p>
          </div>
        )}
      </div>
    </div>
  )
}
