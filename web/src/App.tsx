import { useEffect, useState } from 'react'
import { motion, AnimatePresence } from 'framer-motion'
import useSWR from 'swr'
import { api } from './lib/api'
import { TraderDashboardPage } from './pages/TraderDashboardPage'

import { AITradersPage } from './components/AITradersPage'
import { LoginPage } from './components/LoginPage'
import { RegisterPage } from './components/RegisterPage'
import { CompetitionPage } from './components/CompetitionPage'
import { LandingPage } from './pages/LandingPage'
import { StrategyStudioPage } from './pages/StrategyStudioPage'
import { InboxPage } from './pages/InboxPage'
import { LoginRequiredOverlay } from './components/LoginRequiredOverlay'
import { WorkspaceSidebar, type WorkspacePage } from './components/WorkspaceSidebar'
import { WorkspaceTopbar } from './components/WorkspaceTopbar'
import { LanguageProvider, useLanguage } from './contexts/LanguageContext'
import { AuthProvider, useAuth } from './contexts/AuthContext'
import { ConfirmDialogProvider } from './components/ConfirmDialog'
import { t } from './i18n/translations'
import { useSystemConfig } from './hooks/useSystemConfig'
import { useInboxFeed } from './hooks/useInboxFeed'
import type {
  SystemStatus,
  AccountInfo,
  Position,
  DecisionRecord,
  TraderInfo,
  Exchange,
  AIModel,
} from './types'

type Page = WorkspacePage



function App() {
  const { language, setLanguage } = useLanguage()
  const { user, token, logout, isLoading } = useAuth()
  const { loading: configLoading } = useSystemConfig()
  const [route, setRoute] = useState(window.location.pathname)

  // Debug log
  useEffect(() => {
    console.log('[App] Mounted. Route:', window.location.pathname);
  }, []);

  // 从URL路径读取初始页面状态（支持刷新保持页面）
  const getInitialPage = (): Page => {
    const path = window.location.pathname
    const hash = window.location.hash.slice(1) // 去掉 #

    if (path === '/traders' || hash === 'traders') return 'traders'
    if (path === '/inbox' || hash === 'inbox') return 'inbox'
    if (path === '/strategy' || hash === 'strategy') return 'strategy'
    if (path === '/dashboard' || hash === 'trader' || hash === 'details')
      return 'trader'
    return 'trader' // 默认进入自动交易工作台
  }

  // Login required overlay state
  const [loginOverlayOpen, setLoginOverlayOpen] = useState(false)
  const [loginOverlayFeature] = useState('')
  const [inboxTraderFilter, setInboxTraderFilter] = useState<string>('all')
  const [sidebarCollapsed, setSidebarCollapsed] = useState<boolean>(() => {
    try {
      return localStorage.getItem('bunny_sidebar_collapsed') === '1'
    } catch {
      return false
    }
  })

  const handleToggleSidebar = () => {
    setSidebarCollapsed((prev) => {
      const next = !prev
      try {
        localStorage.setItem('bunny_sidebar_collapsed', next ? '1' : '0')
      } catch {
        // ignore storage errors
      }
      return next
    })
  }

  // Unified page navigation handler
  const navigateToPage = (page: Page) => {
    const pathMap: Partial<Record<Page, string>> = {
      'competition': '/competition',
      'traders': '/traders',
      'trader': '/dashboard',
      'inbox': '/inbox',
      'strategy': '/strategy',
      'login': '/login',
      'register': '/register',
    }
    const path = pathMap[page]
    if (path) {
      window.history.pushState({}, '', path)
      setRoute(path)
      setCurrentPage(page)
    }
  }

  const [currentPage, setCurrentPage] = useState<Page>(getInitialPage())
  // 从 URL 参数读取初始 trader 标识（格式: name-id前4位）
  const [selectedTraderSlug, setSelectedTraderSlug] = useState<string | undefined>(() => {
    const params = new URLSearchParams(window.location.search)
    return params.get('trader') || undefined
  })
  const [selectedTraderId, setSelectedTraderId] = useState<string | undefined>()

  // 生成 trader URL slug（name + ID 前 4 位）
  const getTraderSlug = (trader: TraderInfo) => {
    const idPrefix = trader.trader_id.slice(0, 4)
    return `${trader.trader_name}-${idPrefix}`
  }

  // 从 slug 解析并匹配 trader
  const findTraderBySlug = (slug: string, traderList: TraderInfo[]) => {
    // slug 格式: name-xxxx (xxxx 是 ID 前 4 位)
    const lastDashIndex = slug.lastIndexOf('-')
    if (lastDashIndex === -1) {
      // 没有 dash，直接按 name 匹配
      return traderList.find(t => t.trader_name === slug)
    }
    const name = slug.slice(0, lastDashIndex)
    const idPrefix = slug.slice(lastDashIndex + 1)
    return traderList.find(t =>
      t.trader_name === name && t.trader_id.startsWith(idPrefix)
    )
  }
  const [lastUpdate, setLastUpdate] = useState<string>('--:--:--')
  const [decisionsLimit, setDecisionsLimit] = useState<number>(5)

  // 监听URL变化，同步页面状态
  useEffect(() => {
    const handleRouteChange = () => {
      const path = window.location.pathname
      const hash = window.location.hash.slice(1)
      const params = new URLSearchParams(window.location.search)
      const traderParam = params.get('trader')

      if (path === '/traders' || hash === 'traders') {
        setCurrentPage('traders')
      } else if (path === '/inbox' || hash === 'inbox') {
        setCurrentPage('inbox')
      } else if (path === '/strategy' || hash === 'strategy') {
        setCurrentPage('strategy')
      } else if (
        path === '/dashboard' ||
        hash === 'trader' ||
        hash === 'details'
      ) {
        setCurrentPage('trader')
        // 如果 URL 中有 trader 参数（slug 格式），更新选中的 trader
        if (traderParam) {
          setSelectedTraderSlug(traderParam)
        }
      } else if (path === '/competition' || hash === 'competition') {
        setCurrentPage('competition')
      }
      setRoute(path)
    }

    window.addEventListener('hashchange', handleRouteChange)
    window.addEventListener('popstate', handleRouteChange)
    return () => {
      window.removeEventListener('hashchange', handleRouteChange)
      window.removeEventListener('popstate', handleRouteChange)
    }
  }, [])

  // 切换页面时更新URL hash (当前通过按钮直接调用setCurrentPage，这个函数暂时保留用于未来扩展)
  // const navigateToPage = (page: Page) => {
  //   setCurrentPage(page);
  //   window.location.hash = page === 'competition' ? '' : 'trader';
  // };

  // 获取trader列表（仅在用户登录时）
  const { data: traders, error: tradersError } = useSWR<TraderInfo[]>(
    user && token ? 'traders' : null,
    api.getTraders,
    {
      refreshInterval: 10000,
      shouldRetryOnError: false, // 避免在后端未运行时无限重试
    }
  )

  // 获取exchanges列表（用于显示交易所名称）
  const { data: exchanges } = useSWR<Exchange[]>(
    user && token ? 'exchanges' : null,
    api.getExchangeConfigs,
    {
      refreshInterval: 60000, // 1分钟刷新一次
      shouldRetryOnError: false,
    }
  )

  // 获取models列表（用于显示AI模型名称）
  const { data: models } = useSWR<AIModel[]>(
    user && token ? 'models' : null,
    api.getModelConfigs,
    {
      refreshInterval: 60000, // 1分钟刷新一次
      shouldRetryOnError: false,
    }
  )

  const inboxFeed = useInboxFeed(traders, Boolean(user && token))

  useEffect(() => {
    if (
      inboxTraderFilter !== 'all' &&
      traders &&
      !traders.some((tr) => tr.trader_id === inboxTraderFilter)
    ) {
      setInboxTraderFilter('all')
    }
  }, [traders, inboxTraderFilter])

  // 当获取到traders后，根据 URL 中的 trader slug 设置选中的 trader；若当前选中项被删除则自动回退
  useEffect(() => {
    if (!traders) return
    if (traders.length === 0) {
      if (selectedTraderId) {
        setSelectedTraderId(undefined)
      }
      if (selectedTraderSlug) {
        setSelectedTraderSlug(undefined)
      }
      if (window.location.pathname === '/dashboard') {
        const url = new URL(window.location.href)
        if (url.searchParams.has('trader')) {
          url.searchParams.delete('trader')
          window.history.replaceState({}, '', url.pathname + url.search)
        }
      }
      return
    }
    const stillExists =
      !!selectedTraderId && traders.some((t) => t.trader_id === selectedTraderId)
    if (!stillExists) {
      if (selectedTraderSlug) {
        const trader = findTraderBySlug(selectedTraderSlug, traders)
        if (trader) {
          setSelectedTraderId(trader.trader_id)
          return
        }
      }
      const fallback = traders[0]
      const fallbackSlug = getTraderSlug(fallback)
      setSelectedTraderId(fallback.trader_id)
      setSelectedTraderSlug(fallbackSlug)
      if (window.location.pathname === '/dashboard') {
        const url = new URL(window.location.href)
        url.searchParams.set('trader', fallbackSlug)
        window.history.replaceState({}, '', url.pathname + url.search)
      }
    }
  }, [traders, selectedTraderId, selectedTraderSlug])

  // 如果在trader页面，获取该trader的数据
  const { data: status } = useSWR<SystemStatus>(
    currentPage === 'trader' && selectedTraderId
      ? `status-${selectedTraderId}`
      : null,
    () => api.getStatus(selectedTraderId),
    {
      refreshInterval: 15000, // 15秒刷新（配合后端15秒缓存）
      revalidateOnFocus: false, // 禁用聚焦时重新验证，减少请求
      dedupingInterval: 10000, // 10秒去重，防止短时间内重复请求
    }
  )

  const { data: account } = useSWR<AccountInfo>(
    currentPage === 'trader' && selectedTraderId
      ? `account-${selectedTraderId}`
      : null,
    () => api.getAccount(selectedTraderId),
    {
      refreshInterval: 15000, // 15秒刷新（配合后端15秒缓存）
      revalidateOnFocus: false, // 禁用聚焦时重新验证，减少请求
      dedupingInterval: 10000, // 10秒去重，防止短时间内重复请求
    }
  )

  const { data: positions } = useSWR<Position[]>(
    currentPage === 'trader' && selectedTraderId
      ? `positions-${selectedTraderId}`
      : null,
    () => api.getPositions(selectedTraderId),
    {
      refreshInterval: 15000, // 15秒刷新（配合后端15秒缓存）
      revalidateOnFocus: false, // 禁用聚焦时重新验证，减少请求
      dedupingInterval: 10000, // 10秒去重，防止短时间内重复请求
    }
  )

  const { data: decisions } = useSWR<DecisionRecord[]>(
    currentPage === 'trader' && selectedTraderId
      ? `decisions/latest-${selectedTraderId}-${decisionsLimit}`
      : null,
    () => api.getLatestDecisions(selectedTraderId, decisionsLimit),
    {
      refreshInterval: 30000, // 30秒刷新（决策更新频率较低）
      revalidateOnFocus: false,
      dedupingInterval: 20000,
    }
  )

  useEffect(() => {
    if (account) {
      const now = new Date().toLocaleTimeString()
      setLastUpdate(now)
    }
  }, [account])

  const selectedTrader = traders?.find((t) => t.trader_id === selectedTraderId)

  // Handle routing
  useEffect(() => {
    const handlePopState = () => {
      setRoute(window.location.pathname)
    }
    window.addEventListener('popstate', handlePopState)
    return () => window.removeEventListener('popstate', handlePopState)
  }, [])

  // Set current page based on route for consistent navigation state
  useEffect(() => {
    if (route === '/competition') {
      setCurrentPage('competition')
    } else if (route === '/traders') {
      setCurrentPage('traders')
    } else if (route === '/inbox') {
      setCurrentPage('inbox')
    } else if (route === '/strategy') {
      setCurrentPage('strategy')
    } else if (route === '/dashboard') {
      setCurrentPage('trader')
    }
  }, [route])

  // Show loading spinner while checking auth or config
  if (isLoading || configLoading) {
    return (
      <div className="min-h-screen flex items-center justify-center bg-[#F4F6F8] text-[#111827]">
        <div className="text-center">
          <div className="w-8 h-8 border-2 border-[#E5E9EC] border-t-[#111827] rounded-full animate-spin mx-auto mb-3" />
          <p className="text-xs font-medium text-[#6B7280]">{t('loading', language)}</p>
        </div>
      </div>
    )
  }

  // Handle specific routes regardless of authentication
  if (route === '/login') {
    return <LoginPage />
  }
  if (route === '/register') {
    return <RegisterPage />
  }
  // Show landing page for root route
  if (route === '/' || route === '') {
    return <LandingPage />
  }

  // Redirect unauthenticated users to landing page
  if (!user || !token) {
    return <LandingPage />
  }

  return (
    <div className="min-h-screen bg-nofx-bg text-nofx-text flex">
      <WorkspaceSidebar
        currentPage={currentPage}
        language={language}
        onLanguageChange={setLanguage}
        user={user}
        onLogout={logout}
        onPageChange={navigateToPage}
        traders={traders}
        selectedTraderId={selectedTraderId}
        inboxTraderFilter={inboxTraderFilter}
        onTraderSelect={(traderId) => {
          if (currentPage === 'inbox') {
            setInboxTraderFilter((prev) => (prev === traderId ? 'all' : traderId))
            return
          }
          const trader = traders?.find((t) => t.trader_id === traderId)
          const slug = trader ? getTraderSlug(trader) : undefined
          setSelectedTraderSlug(slug)
          setSelectedTraderId(traderId)
          if (slug) {
            const url = new URL(window.location.href)
            if (currentPage === 'trader') {
              url.searchParams.set('trader', slug)
              window.history.replaceState({}, '', url.toString())
            } else {
              window.history.pushState({}, '', `/dashboard?trader=${encodeURIComponent(slug)}`)
              setRoute('/dashboard')
              setCurrentPage('trader')
            }
          }
        }}
        inboxCount={inboxFeed.unreadCount}
        collapsed={sidebarCollapsed}
        onToggleCollapse={handleToggleSidebar}
      />

      {/* Main Workspace Column */}
      <div className="flex-1 min-w-0 flex flex-col min-h-screen pt-14 lg:pt-0">
        <WorkspaceTopbar
          currentPage={currentPage}
          language={language}
          onLanguageChange={setLanguage}
          traders={traders}
          onPageChange={navigateToPage}
        />

        <main className="flex-1 min-w-0">
          <AnimatePresence mode="wait">
            <motion.div
              key={currentPage}
              initial={{ opacity: 0, y: 8 }}
              animate={{ opacity: 1, y: 0 }}
              exit={{ opacity: 0, y: -8 }}
              transition={{ duration: 0.15, ease: 'easeOut' }}
            >
              {currentPage === 'competition' ? (
                <CompetitionPage />
              ) : currentPage === 'inbox' ? (
                <InboxPage
                  traders={traders}
                  language={language}
                  items={inboxFeed.items}
                  isLoading={inboxFeed.isLoading}
                  isValidating={inboxFeed.isValidating}
                  unreadCount={inboxFeed.unreadCount}
                  isUnread={inboxFeed.isUnread}
                  onMarkItemRead={inboxFeed.markItemRead}
                  onMarkAllRead={inboxFeed.markAllRead}
                  onRefresh={inboxFeed.refresh}
                  traderFilter={inboxTraderFilter}
                  onTraderFilterChange={setInboxTraderFilter}
                  onOpenTraderDashboard={(traderId) => {
                    const trader = traders?.find((t) => t.trader_id === traderId)
                    const slug = trader ? getTraderSlug(trader) : undefined
                    setSelectedTraderSlug(slug)
                    setSelectedTraderId(traderId)
                    const nextUrl = slug
                      ? `/dashboard?trader=${encodeURIComponent(slug)}`
                      : '/dashboard'
                    window.history.pushState({}, '', nextUrl)
                    setRoute('/dashboard')
                    setCurrentPage('trader')
                  }}
                  onNavigateToTraders={() => navigateToPage('traders')}
                />
              ) : currentPage === 'traders' ? (
                <AITradersPage
                  onTraderSelect={(traderId) => {
                    const trader = traders?.find((t) => t.trader_id === traderId)
                    const slug = trader ? getTraderSlug(trader) : undefined
                    setSelectedTraderSlug(slug)
                    setSelectedTraderId(traderId)
                    const nextUrl = slug
                      ? `/dashboard?trader=${encodeURIComponent(slug)}`
                      : '/dashboard'
                    window.history.pushState({}, '', nextUrl)
                    setRoute('/dashboard')
                    setCurrentPage('trader')
                  }}
                />
              ) : currentPage === 'strategy' ? (
                <StrategyStudioPage />
              ) : (
                <TraderDashboardPage
                  selectedTrader={selectedTrader}
                  status={status}
                  account={account}
                  positions={positions}
                  decisions={decisions}
                  decisionsLimit={decisionsLimit}
                  onDecisionsLimitChange={setDecisionsLimit}
                  lastUpdate={lastUpdate}
                  language={language}
                  traders={traders}
                  tradersError={tradersError}
                  selectedTraderId={selectedTraderId}
                  onTraderSelect={(traderId) => {
                    const trader = traders?.find((t) => t.trader_id === traderId)
                    const slug = trader ? getTraderSlug(trader) : undefined
                    setSelectedTraderSlug(slug)
                    setSelectedTraderId(traderId)
                    // 更新 URL 参数（使用 slug: name-id前4位）
                    if (slug) {
                      const url = new URL(window.location.href)
                      url.searchParams.set('trader', slug)
                      window.history.replaceState({}, '', url.toString())
                    }
                  }}
                  onNavigateToTraders={() => {
                    window.history.pushState({}, '', '/traders')
                    setRoute('/traders')
                    setCurrentPage('traders')
                  }}
                  exchanges={exchanges}
                  models={models}
                />
              )}
            </motion.div>
          </AnimatePresence>
        </main>

        {/* Footer (hidden on full-viewport split views like Strategy Studio) */}
        {currentPage !== 'strategy' && (
          <footer className="mt-8 bg-white border-t border-[#E5E9EC]">
            <div className="max-w-[1600px] mx-auto px-6 py-5 text-center text-xs">
              <p className="font-semibold text-[#111827]">{t('footerTitle', language)}</p>
              <p className="mt-1 text-xs text-[#6B7280] max-w-xl mx-auto">{t('footerWarning', language)}</p>
            </div>
          </footer>
        )}
      </div>

      {/* Login Required Overlay */}
      <LoginRequiredOverlay
        isOpen={loginOverlayOpen}
        onClose={() => setLoginOverlayOpen(false)}
        featureName={loginOverlayFeature}
      />
    </div>
  )
}


// Wrap App with providers
export default function AppWithProviders() {
  return (
    <LanguageProvider>
      <AuthProvider>
        <ConfirmDialogProvider>
          <App />
        </ConfirmDialogProvider>
      </AuthProvider>
    </LanguageProvider>
  )
}
