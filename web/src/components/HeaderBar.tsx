import { useState, useEffect, useRef } from 'react'
import { useNavigate } from 'react-router-dom'
import { Menu, X, ChevronDown, Coffee, Globe, LogOut } from 'lucide-react'
import { t, pickLang, type Language } from '../i18n/translations'
import { useSystemConfig } from '../hooks/useSystemConfig'
import { CoffeeModal } from './CoffeeModal'

type Page =
  | 'competition'
  | 'traders'
  | 'trader'
  | 'strategy'
  | 'login'
  | 'register'

interface HeaderBarProps {
  onLoginClick?: () => void
  isLoggedIn?: boolean
  isHomePage?: boolean
  currentPage?: Page
  language?: Language
  onLanguageChange?: (lang: Language) => void
  user?: { email: string } | null
  onLogout?: () => void
  onPageChange?: (page: Page) => void
  onLoginRequired?: (featureName: string) => void
}

const LANG_OPTIONS: { code: Language; short: string; label: string }[] = [
  { code: 'zh', short: 'ZH', label: '中文' },
  { code: 'en', short: 'EN', label: 'English' },
  { code: 'ja', short: 'JA', label: '日本語' },
  { code: 'ko', short: 'KO', label: '한국어' },
]

export default function HeaderBar({
  isLoggedIn = false,
  isHomePage = false,
  currentPage,
  language = 'zh' as Language,
  onLanguageChange,
  user,
  onLogout,
  onPageChange,
  onLoginRequired,
}: HeaderBarProps) {
  const navigate = useNavigate()
  const [mobileMenuOpen, setMobileMenuOpen] = useState(false)
  const [languageDropdownOpen, setLanguageDropdownOpen] = useState(false)
  const [userDropdownOpen, setUserDropdownOpen] = useState(false)
  const [coffeeModalOpen, setCoffeeModalOpen] = useState(false)
  const dropdownRef = useRef<HTMLDivElement>(null)
  const userDropdownRef = useRef<HTMLDivElement>(null)
  const { config: systemConfig } = useSystemConfig()
  const registrationEnabled = systemConfig?.registration_enabled !== false

  useEffect(() => {
    function handleClickOutside(event: MouseEvent) {
      if (dropdownRef.current && !dropdownRef.current.contains(event.target as Node)) {
        setLanguageDropdownOpen(false)
      }
      if (userDropdownRef.current && !userDropdownRef.current.contains(event.target as Node)) {
        setUserDropdownOpen(false)
      }
    }

    function handleKeyDown(event: KeyboardEvent) {
      if (event.key === 'Escape') {
        setLanguageDropdownOpen(false)
        setUserDropdownOpen(false)
        setMobileMenuOpen(false)
      }
    }

    document.addEventListener('mousedown', handleClickOutside)
    window.addEventListener('keydown', handleKeyDown)
    return () => {
      document.removeEventListener('mousedown', handleClickOutside)
      window.removeEventListener('keydown', handleKeyDown)
    }
  }, [])

  const navTabs: { page: Page; path: string; label: string; requiresAuth: boolean }[] = [
    { page: 'traders', path: '/traders', label: t('configNav', language), requiresAuth: true },
    { page: 'trader', path: '/dashboard', label: t('dashboardNav', language), requiresAuth: true },
    { page: 'strategy', path: '/strategy', label: t('strategyNav', language), requiresAuth: true },
    { page: 'competition', path: '/competition', label: t('realtimeNav', language), requiresAuth: true },
  ]

  const handleNavClick = (tab: (typeof navTabs)[number]) => {
    if (tab.requiresAuth && !isLoggedIn) {
      onLoginRequired?.(tab.label)
      setMobileMenuOpen(false)
      return
    }
    if (onPageChange) {
      onPageChange(tab.page)
    }
    navigate(tab.path)
    setMobileMenuOpen(false)
  }

  const currentLangShort =
    LANG_OPTIONS.find((l) => l.code === language)?.short || 'EN'

  return (
    <nav className="fixed top-0 w-full z-50 bg-white/95 backdrop-blur-sm border-b border-[#E5E9EC]">
      <div className="flex items-center justify-between h-16 px-4 md:px-6 max-w-[1600px] mx-auto">
        {/* Brand */}
        <button
          type="button"
          onClick={() => {
            window.location.href = '/'
          }}
          className="flex items-center gap-2 hover:opacity-75 transition-opacity"
        >
          <span className="text-lg font-semibold tracking-tight text-[#111827]">
            Bunny Trade
          </span>
        </button>

        {/* Desktop Menu */}
        <div className="hidden md:flex items-center justify-between flex-1 ml-8">
          <div className="flex items-center gap-1">
            {navTabs.map((tab) => {
              const isActive = currentPage === tab.page
              return (
                <button
                  key={tab.page}
                  type="button"
                  onClick={() => handleNavClick(tab)}
                  className={`text-sm font-medium px-3.5 py-1.5 rounded-md transition-colors ${
                    isActive
                      ? 'text-[#111827] bg-[#F0F3F6] font-semibold'
                      : 'text-[#6B7280] hover:text-[#111827] hover:bg-[#FAFBFB]'
                  }`}
                >
                  {tab.label}
                </button>
              )
            })}

            <span className="w-px h-4 bg-[#E5E9EC] mx-1.5" aria-hidden="true" />

            <button
              type="button"
              onClick={() => setCoffeeModalOpen(true)}
              className="inline-flex items-center gap-1.5 text-sm font-semibold px-3.5 py-1.5 rounded-md text-amber-800 bg-gradient-to-r from-amber-50 to-orange-50 border border-amber-300/90 hover:from-amber-100 hover:to-orange-100 hover:border-amber-400 transition-colors"
            >
              <Coffee className="w-4 h-4 text-amber-600" />
              <span>
                {pickLang(language, {
                  zh: '请作者喝咖啡',
                  en: 'Coffee',
                  ja: 'コーヒー',
                  ko: '커피 후원',
                })}
              </span>
            </button>
          </div>

          {/* Right Side */}
          <div className="flex items-center gap-2.5">
            {isLoggedIn && user ? (
              <div className="relative" ref={userDropdownRef}>
                <button
                  type="button"
                  onClick={() => setUserDropdownOpen((v) => !v)}
                  className="flex items-center gap-2 px-2.5 py-1.5 rounded-md transition-colors bg-[#FAFBFB] border border-[#E5E9EC] hover:border-[#D1D9DF] text-[#111827]"
                >
                  <div className="w-5 h-5 rounded-full flex items-center justify-center text-[11px] font-mono font-semibold bg-[#111827] text-white">
                    {user.email[0].toUpperCase()}
                  </div>
                  <span className="text-xs font-medium text-[#111827] max-w-[160px] truncate">
                    {user.email}
                  </span>
                  <ChevronDown className="w-3.5 h-3.5 text-[#6B7280]" />
                </button>

                {userDropdownOpen && (
                  <div className="absolute right-0 top-full mt-1.5 w-52 rounded-lg shadow-lg overflow-hidden z-50 bg-white border border-[#E5E9EC]">
                    <div className="px-3.5 py-2.5 border-b border-[#E9EDF1]">
                      <div className="text-[11px] text-[#6B7280]">
                        {t('loggedInAs', language)}
                      </div>
                      <div className="text-xs font-medium text-[#111827] truncate mt-0.5">
                        {user.email}
                      </div>
                    </div>
                    {onLogout && (
                      <button
                        type="button"
                        onClick={() => {
                          onLogout()
                          setUserDropdownOpen(false)
                        }}
                        className="w-full px-3.5 py-2 text-xs font-medium transition-colors flex items-center justify-center gap-1.5 text-[#6B7280] hover:bg-[#FEF2F2] hover:text-[#B91C1C]"
                      >
                        <LogOut className="w-3.5 h-3.5" />
                        {t('exitLogin', language)}
                      </button>
                    )}
                  </div>
                )}
              </div>
            ) : (
              currentPage !== 'login' &&
              currentPage !== 'register' && (
                <div className="flex items-center gap-2">
                  <a
                    href="/login"
                    className="px-3 py-1.5 text-xs font-medium transition-colors rounded-md text-[#6B7280] hover:text-[#111827] hover:bg-[#FAFBFB]"
                  >
                    {t('signIn', language)}
                  </a>
                  {registrationEnabled && (
                    <a
                      href="/register"
                      className="px-3.5 py-1.5 rounded-md font-medium text-xs transition-colors bg-[#111827] text-white hover:bg-[#111827]"
                    >
                      {t('signUp', language)}
                    </a>
                  )}
                </div>
              )
            )}

            {/* Language Toggle */}
            <div className="relative" ref={dropdownRef}>
              <button
                type="button"
                onClick={() => setLanguageDropdownOpen((v) => !v)}
                className="flex items-center gap-1.5 px-2.5 py-1.5 rounded-md transition-colors text-xs font-mono font-medium text-[#6B7280] hover:text-[#111827] hover:bg-[#FAFBFB] border border-transparent hover:border-[#E5E9EC]"
              >
                <Globe className="w-3.5 h-3.5" />
                <span>{currentLangShort}</span>
                <ChevronDown className="w-3 h-3 text-[#6B7280]" />
              </button>

              {languageDropdownOpen && (
                <div className="absolute right-0 top-full mt-1.5 w-32 rounded-lg shadow-lg overflow-hidden z-50 bg-white border border-[#E5E9EC] py-1">
                  {LANG_OPTIONS.map((opt) => (
                    <button
                      key={opt.code}
                      type="button"
                      onClick={() => {
                        onLanguageChange?.(opt.code)
                        setLanguageDropdownOpen(false)
                      }}
                      className={`w-full flex items-center justify-between px-3 py-1.5 text-xs transition-colors ${
                        language === opt.code
                          ? 'bg-[#F0F3F6] text-[#111827] font-semibold'
                          : 'text-[#6B7280] hover:bg-[#FAFBFB] hover:text-[#111827]'
                      }`}
                    >
                      <span>{opt.label}</span>
                      <span className="font-mono text-[10px] text-[#6B7280]">{opt.short}</span>
                    </button>
                  ))}
                </div>
              )}
            </div>
          </div>
        </div>

        {/* Mobile Menu Button */}
        <button
          type="button"
          onClick={() => setMobileMenuOpen((v) => !v)}
          className="md:hidden text-[#6B7280] hover:text-[#111827] p-1.5 rounded-md hover:bg-[#EEF2F5] transition-colors"
          aria-label="Toggle Menu"
        >
          {mobileMenuOpen ? <X className="w-5 h-5" /> : <Menu className="w-5 h-5" />}
        </button>
      </div>

      {/* Mobile Menu Overlay */}
      {mobileMenuOpen && (
        <div
          className="fixed inset-x-0 bottom-0 z-40 md:hidden bg-white border-t border-[#E5E9EC]"
          style={{ top: '64px' }}
        >
          <div className="flex flex-col h-[calc(100vh-64px)] overflow-y-auto px-5 py-6">
            <div className="flex flex-col gap-1.5 mb-8">
              {navTabs.map((tab) => {
                const isActive = currentPage === tab.page
                return (
                  <button
                    key={tab.page}
                    type="button"
                    onClick={() => handleNavClick(tab)}
                    className={`px-3 py-3 rounded-md text-base font-medium text-left flex items-center justify-between transition-colors ${
                      isActive
                        ? 'bg-[#F0F3F6] text-[#111827] font-semibold'
                        : 'text-[#6B7280] hover:bg-[#FAFBFB] hover:text-[#111827]'
                    }`}
                  >
                    <span>{tab.label}</span>
                    {isActive && <span className="w-1.5 h-1.5 rounded-full bg-[#111827]" />}
                  </button>
                )
              })}

              <button
                type="button"
                onClick={() => {
                  setMobileMenuOpen(false)
                  setCoffeeModalOpen(true)
                }}
                className="px-3 py-3 rounded-md text-base font-semibold text-left flex items-center gap-2.5 text-amber-700 bg-amber-50/70 border border-amber-200 hover:bg-amber-100 transition-colors"
              >
                <Coffee className="w-4 h-4 text-amber-600" />
                <span>
                  {pickLang(language, {
                    zh: '请作者喝咖啡',
                    en: 'Buy Me a Coffee',
                    ja: 'コーヒーを一杯奢る',
                    ko: '커피 한 잔 후원하기',
                  })}
                </span>
              </button>
            </div>

            {isHomePage && (
              <div className="py-4 border-t border-[#E9EDF1] space-y-2 mb-6">
                {[
                  { key: 'features', label: t('features', language) },
                  { key: 'howItWorks', label: t('howItWorks', language) },
                ].map((item) => (
                  <a
                    key={item.key}
                    href={`#${item.key === 'features' ? 'features' : 'how-it-works'}`}
                    className="block px-3 py-2 text-sm font-medium text-[#6B7280] hover:text-[#111827]"
                    onClick={() => setMobileMenuOpen(false)}
                  >
                    {item.label}
                  </a>
                ))}
              </div>
            )}

            <div className="mt-auto space-y-4 pt-4 border-t border-[#E9EDF1]">
              <div className="grid grid-cols-4 gap-1.5 bg-[#F0F3F6] rounded-md p-1 border border-[#E5E9EC]">
                {LANG_OPTIONS.map((opt) => (
                  <button
                    key={opt.code}
                    type="button"
                    onClick={() => {
                      onLanguageChange?.(opt.code)
                      setMobileMenuOpen(false)
                    }}
                    className={`py-1.5 text-xs font-mono font-medium rounded transition-colors ${
                      language === opt.code
                        ? 'bg-[#111827] text-white'
                        : 'text-[#6B7280] hover:text-[#111827]'
                    }`}
                  >
                    {opt.short}
                  </button>
                ))}
              </div>

              {isLoggedIn && user ? (
                <button
                  type="button"
                  onClick={() => {
                    onLogout?.()
                    setMobileMenuOpen(false)
                  }}
                  className="w-full py-2.5 rounded-md border border-[#FECACA] bg-[#FEF2F2] text-[#B91C1C] font-medium text-xs hover:bg-[#FEE2E2] transition-colors"
                >
                  {t('exitLogin', language)}
                </button>
              ) : (
                currentPage !== 'login' &&
                currentPage !== 'register' && (
                  <a
                    href="/login"
                    className="w-full py-2.5 flex items-center justify-center bg-[#111827] text-white rounded-md font-medium text-xs hover:bg-[#111827] transition-colors"
                  >
                    {t('signIn', language)}
                  </a>
                )
              )}
            </div>
          </div>
        </div>
      )}

      <CoffeeModal
        isOpen={coffeeModalOpen}
        onClose={() => setCoffeeModalOpen(false)}
        language={language}
      />
    </nav>
  )
}
