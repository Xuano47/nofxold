import React, { useEffect, useState } from 'react'
import { Eye, EyeOff, ArrowLeft } from 'lucide-react'
import PasswordChecklist from 'react-password-checklist'
import { toast } from 'sonner'
import { useAuth } from '../contexts/AuthContext'
import { useLanguage } from '../contexts/LanguageContext'
import { t, pickLang } from '../i18n/translations'
import { getSystemConfig } from '../utils/config'
import { RegistrationDisabled } from './RegistrationDisabled'
import { WhitelistFullPage } from './WhitelistFullPage'

export function RegisterPage() {
  const { language } = useLanguage()
  const { register } = useAuth()
  const [view, setView] = useState<'register' | 'whitelist-full'>('register')
  const [email, setEmail] = useState('')
  const [password, setPassword] = useState('')
  const [confirmPassword, setConfirmPassword] = useState('')
  const [betaCode, setBetaCode] = useState('')
  const [betaMode, setBetaMode] = useState(false)
  const [registrationEnabled, setRegistrationEnabled] = useState(true)
  const [error, setError] = useState('')
  const [loading, setLoading] = useState(false)
  const [passwordValid, setPasswordValid] = useState(false)
  const [showPassword, setShowPassword] = useState(false)
  const [showConfirmPassword, setShowConfirmPassword] = useState(false)

  useEffect(() => {
    getSystemConfig()
      .then((config) => {
        setBetaMode(config.beta_mode || false)
        setRegistrationEnabled(config.registration_enabled !== false)
      })
      .catch((err) => {
        console.error('Failed to fetch system config:', err)
      })
  }, [])

  if (!registrationEnabled) {
    return <RegistrationDisabled />
  }

  if (view === 'whitelist-full') {
    return <WhitelistFullPage onBack={() => setView('register')} />
  }

  const handleRegister = async (e: React.FormEvent) => {
    e.preventDefault()
    setError('')

    if (!passwordValid) {
      setError(t('passwordNotMeetRequirements', language))
      return
    }

    if (betaMode && !betaCode.trim()) {
      setError(pickLang(language, {
        zh: '内测期间，注册需要提供内测码',
        en: 'Beta access code is required during beta testing',
        ja: 'ベータ期間中の登録には招待コードが必要です',
        ko: '베타 기간 중 가입하려면 초대 코드가 필요합니다',
      }))
      return
    }

    setLoading(true)
    try {
      const result = await register(email, password, betaCode.trim() || undefined)

      const isWhitelistError = (msg: string) => {
        const lowerMsg = msg.toLowerCase()
        return (
          lowerMsg.includes('whitelist') ||
          lowerMsg.includes('capacity') ||
          lowerMsg.includes('limit') ||
          lowerMsg.includes('permission denied') ||
          lowerMsg.includes('not on whitelist')
        )
      }

      if (!result.success) {
        const msg = result.message || t('registrationFailed', language)
        if (isWhitelistError(msg)) {
          setView('whitelist-full')
          return
        }
        setError(msg)
        toast.error(msg)
      }
      // success path is handled in AuthContext (auto login + navigation)
    } catch (e) {
      console.error('Registration error:', e)
      const errorMsg = e instanceof Error ? e.message : 'Registration failed due to server error'
      const lowerMsg = errorMsg.toLowerCase()
      if (
        lowerMsg.includes('whitelist') ||
        lowerMsg.includes('capacity') ||
        lowerMsg.includes('limit') ||
        lowerMsg.includes('permission denied') ||
        lowerMsg.includes('not on whitelist')
      ) {
        setView('whitelist-full')
        return
      }
      setError(errorMsg)
      toast.error(errorMsg)
    } finally {
      setLoading(false)
    }
  }

  return (
    <div className="min-h-screen bg-[#F7F7F5] text-[#111111] flex items-center justify-center py-12 px-4">
      <div className="w-full max-w-lg">
        <div className="mb-6">
          <button
            type="button"
            onClick={() => (window.location.href = '/')}
            className="inline-flex items-center gap-1.5 text-xs font-medium text-[#525252] hover:text-[#111111] px-3 py-1.5 rounded-md border border-[#E5E5E2] bg-white transition-colors"
          >
            <ArrowLeft className="w-3.5 h-3.5" />
            <span>{pickLang(language, { zh: '返回首页', en: 'Back to Home', ja: 'ホームに戻る', ko: '홈으로 돌아가기' })}</span>
          </button>
        </div>

        <div className="mb-6 text-center">
          <div className="text-xl font-semibold tracking-tight text-[#111111] mb-1">
            Bunny Trade
          </div>
          <h1 className="text-lg font-semibold text-[#111111]">
            {pickLang(language, { zh: '注册新账户', en: 'Create Account', ja: '新規アカウント登録', ko: '새 계정 만들기' })}
          </h1>
        </div>

        <div className="bg-white border border-[#E5E5E2] rounded-lg overflow-hidden">
          <div className="p-6 md:p-7">
            <form onSubmit={handleRegister} className="space-y-4">
              <div>
                <label className="block text-xs font-medium text-[#262626] mb-1.5">{t('email', language)}</label>
                <input
                  type="email"
                  value={email}
                  onChange={(e) => setEmail(e.target.value)}
                  className="w-full bg-white border border-[#E5E5E2] rounded-md px-3.5 py-2.5 text-sm focus:border-[#111111] outline-none transition-colors placeholder-[#A3A3A0] text-[#111111]"
                  placeholder="user@bunny.trade"
                  required
                />
              </div>

              <div className="grid grid-cols-1 md:grid-cols-2 gap-3.5">
                <div>
                  <label className="block text-xs font-medium text-[#262626] mb-1.5">{t('password', language)}</label>
                  <div className="relative">
                    <input
                      type={showPassword ? 'text' : 'password'}
                      value={password}
                      onChange={(e) => setPassword(e.target.value)}
                      className="w-full bg-white border border-[#E5E5E2] rounded-md px-3.5 py-2.5 text-sm focus:border-[#111111] outline-none transition-colors placeholder-[#A3A3A0] text-[#111111] pr-10"
                      placeholder="••••••••"
                      required
                    />
                    <button
                      type="button"
                      onClick={() => setShowPassword(!showPassword)}
                      className="absolute right-3 top-1/2 -translate-y-1/2 text-[#737373] hover:text-[#111111] transition-colors"
                    >
                      {showPassword ? <EyeOff size={15} /> : <Eye size={15} />}
                    </button>
                  </div>
                </div>

                <div>
                  <label className="block text-xs font-medium text-[#262626] mb-1.5">{t('confirmPassword', language)}</label>
                  <div className="relative">
                    <input
                      type={showConfirmPassword ? 'text' : 'password'}
                      value={confirmPassword}
                      onChange={(e) => setConfirmPassword(e.target.value)}
                      className="w-full bg-white border border-[#E5E5E2] rounded-md px-3.5 py-2.5 text-sm focus:border-[#111111] outline-none transition-colors placeholder-[#A3A3A0] text-[#111111] pr-10"
                      placeholder="••••••••"
                      required
                    />
                    <button
                      type="button"
                      onClick={() => setShowConfirmPassword(!showConfirmPassword)}
                      className="absolute right-3 top-1/2 -translate-y-1/2 text-[#737373] hover:text-[#111111] transition-colors"
                    >
                      {showConfirmPassword ? <EyeOff size={15} /> : <Eye size={15} />}
                    </button>
                  </div>
                </div>
              </div>

              <div className="bg-[#FAFAF9] p-3.5 rounded-md border border-[#E5E5E2]">
                <div className="text-[11px] font-medium text-[#525252] mb-2">
                  {pickLang(language, { zh: '密码安全要求', en: 'Password Requirements', ja: 'パスワード要件', ko: '비밀번호 보안 요구사항' })}
                </div>
                <div className="text-xs text-[#525252]">
                  <PasswordChecklist
                    rules={['minLength', 'capital', 'lowercase', 'number', 'specialChar', 'match']}
                    minLength={8}
                    value={password}
                    valueAgain={confirmPassword}
                    messages={{
                      minLength: t('passwordRuleMinLength', language),
                      capital: t('passwordRuleUppercase', language),
                      lowercase: t('passwordRuleLowercase', language),
                      number: t('passwordRuleNumber', language),
                      specialChar: t('passwordRuleSpecial', language),
                      match: t('passwordRuleMatch', language),
                    }}
                    className="grid grid-cols-2 gap-x-4 gap-y-1.5"
                    onChange={(isValid) => setPasswordValid(isValid)}
                    iconSize={12}
                  />
                </div>
              </div>

              {betaMode && (
                <div>
                  <label className="block text-xs font-medium text-[#111111] mb-1.5">
                    {pickLang(language, { zh: '优先访问码', en: 'Beta Access Code', ja: '先行アクセスコード', ko: '우선 접속 코드' })}
                  </label>
                  <input
                    type="text"
                    value={betaCode}
                    onChange={(e) => setBetaCode(e.target.value.replace(/[^a-z0-9]/gi, '').toLowerCase())}
                    className="w-full bg-white border border-[#E5E5E2] rounded-md px-3.5 py-2.5 text-sm focus:border-[#111111] outline-none transition-colors placeholder-[#A3A3A0] text-[#111111] font-mono tracking-widest"
                    placeholder="XXXXXX"
                    maxLength={6}
                    required={betaMode}
                  />
                  <p className="text-[11px] text-[#737373] font-mono mt-1">
                    {pickLang(language, { zh: '* 不区分大小写字母与数字', en: '* Case-insensitive letters & digits', ja: '* 大文字・小文字を区別しない英数字', ko: '* 대소문자를 구분하지 않는 영문 및 숫자' })}
                  </p>
                </div>
              )}

              {error && (
                <div className="text-xs bg-[#FEF2F2] border border-[#FECACA] text-[#B91C1C] px-3 py-2 rounded-md">
                  {error}
                </div>
              )}

              <button
                type="submit"
                disabled={loading || (betaMode && !betaCode.trim()) || !passwordValid}
                className="w-full bg-[#111111] text-white font-medium py-2.5 px-4 rounded-md text-xs hover:bg-[#262626] transition-colors disabled:opacity-45 disabled:cursor-not-allowed mt-2"
              >
                {loading
                  ? pickLang(language, { zh: '正在创建账户...', en: 'Creating account...', ja: 'アカウント作成中...', ko: '계정 생성 중...' })
                  : pickLang(language, { zh: '创建账户', en: 'Create Account', ja: 'アカウント作成', ko: '계정 만들기' })}
              </button>
            </form>
          </div>
        </div>

        <div className="text-center mt-5">
          <p className="text-xs text-[#737373]">
            {pickLang(language, { zh: '已有账户？', en: 'Already have an account?', ja: 'すでにアカウントをお持ちですか？', ko: '이미 계정이 있으신가요?' })}{' '}
            <button
              type="button"
              onClick={() => (window.location.href = '/login')}
              className="text-[#111111] font-semibold hover:underline ml-1"
            >
              {pickLang(language, { zh: '直接登录', en: 'Sign In', ja: 'ログイン', ko: '바로 로그인' })}
            </button>
          </p>
        </div>
      </div>
    </div>
  )
}
