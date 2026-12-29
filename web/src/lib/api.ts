import type {
  SystemStatus,
  AccountInfo,
  Position,
  DecisionRecord,
  Statistics,
  TraderInfo,
  TraderConfigData,
  AIModel,
  Exchange,
  CreateTraderRequest,
  CreateExchangeRequest,
  UpdateModelConfigRequest,
  UpdateExchangeConfigRequest,
  TelegramConfig,
  UpdateTelegramConfigRequest,
  CompetitionData,
  Strategy,
  StrategyConfig,
  PositionHistoryResponse,
} from '../types'
import { CryptoService } from './crypto'
import { httpClient } from './httpClient'
import { getSavedLanguage, pickLang } from '../i18n/translations'

const API_BASE = '/api'

const apiErr = (zh: string, en: string, ja: string, ko: string) =>
  new Error(pickLang(getSavedLanguage(), { zh, en, ja, ko }))

export const api = {
  // AI交易员管理接口
  async getTraders(): Promise<TraderInfo[]> {
    const result = await httpClient.get<TraderInfo[]>(`${API_BASE}/my-traders`)
    if (!result.success) throw apiErr('获取trader列表失败', 'Failed to fetch traders list', 'トレーダー一覧の取得に失敗しました', '트레이더 목록을 불러오지 못했습니다')
    return Array.isArray(result.data) ? result.data : []
  },

  // 获取公开的交易员列表（无需认证）
  async getPublicTraders(): Promise<any[]> {
    const result = await httpClient.get<any[]>(`${API_BASE}/traders`)
    if (!result.success) throw apiErr('获取公开trader列表失败', 'Failed to fetch public traders list', '公開トレーダー一覧の取得に失敗しました', '공개 트레이더 목록을 불러오지 못했습니다')
    return result.data!
  },

  async createTrader(request: CreateTraderRequest): Promise<TraderInfo> {
    const result = await httpClient.post<TraderInfo>(
      `${API_BASE}/traders`,
      request
    )
    if (!result.success) throw apiErr('创建交易员失败', 'Failed to create trader', 'トレーダーの作成に失敗しました', '트레이더 생성에 실패했습니다')
    return result.data!
  },

  async deleteTrader(traderId: string): Promise<void> {
    const result = await httpClient.delete(`${API_BASE}/traders/${traderId}`)
    if (!result.success) throw apiErr('删除交易员失败', 'Failed to delete trader', 'トレーダーの削除に失敗しました', '트레이더 삭제에 실패했습니다')
  },

  async startTrader(traderId: string): Promise<void> {
    const result = await httpClient.post(
      `${API_BASE}/traders/${traderId}/start`
    )
    if (!result.success) throw apiErr('启动交易员失败', 'Failed to start trader', 'トレーダーの起動に失敗しました', '트레이더 시작에 실패했습니다')
  },

  async stopTrader(traderId: string): Promise<void> {
    const result = await httpClient.post(`${API_BASE}/traders/${traderId}/stop`)
    if (!result.success) throw apiErr('停止交易员失败', 'Failed to stop trader', 'トレーダーの停止に失敗しました', '트레이더 중지에 실패했습니다')
  },

  async toggleCompetition(traderId: string, showInCompetition: boolean): Promise<void> {
    const result = await httpClient.put(
      `${API_BASE}/traders/${traderId}/competition`,
      { show_in_competition: showInCompetition }
    )
    if (!result.success) throw apiErr('更新竞技场显示设置失败', 'Failed to update competition visibility', 'アリーナ表示設定の更新に失敗しました', '컴페티션 표시 설정 업데이트에 실패했습니다')
  },

  async closePosition(traderId: string, symbol: string, side: string): Promise<{ message: string }> {
    const result = await httpClient.post<{ message: string }>(
      `${API_BASE}/traders/${traderId}/close-position`,
      { symbol, side }
    )
    if (!result.success) throw apiErr('平仓失败', 'Failed to close position', 'ポジション決済に失敗しました', '포지션 청산에 실패했습니다')
    return result.data!
  },

  async updateTraderPrompt(
    traderId: string,
    customPrompt: string
  ): Promise<void> {
    const result = await httpClient.put(
      `${API_BASE}/traders/${traderId}/prompt`,
      { custom_prompt: customPrompt }
    )
    if (!result.success) throw apiErr('更新自定义策略失败', 'Failed to update custom prompt', 'カスタムプロンプトの更新に失敗しました', '사용자 지정 프롬프트 업데이트에 실패했습니다')
  },

  async getTraderConfig(traderId: string): Promise<TraderConfigData> {
    const result = await httpClient.get<TraderConfigData>(
      `${API_BASE}/traders/${traderId}/config`
    )
    if (!result.success) throw apiErr('获取交易员配置失败', 'Failed to fetch trader config', 'トレーダー設定の取得に失敗しました', '트레이더 설정을 불러오지 못했습니다')
    return result.data!
  },

  async updateTrader(
    traderId: string,
    request: CreateTraderRequest
  ): Promise<TraderInfo> {
    const result = await httpClient.put<TraderInfo>(
      `${API_BASE}/traders/${traderId}`,
      request
    )
    if (!result.success) throw apiErr('更新交易员失败', 'Failed to update trader', 'トレーダーの更新に失敗しました', '트레이더 업데이트에 실패했습니다')
    return result.data!
  },

  // AI模型配置接口
  async getModelConfigs(): Promise<AIModel[]> {
    const result = await httpClient.get<AIModel[]>(`${API_BASE}/models`)
    if (!result.success) throw apiErr('获取模型配置失败', 'Failed to fetch model config', 'モデル設定の取得に失敗しました', '모델 설정을 불러오지 못했습니다')
    return Array.isArray(result.data) ? result.data : []
  },

  // 获取系统支持的AI模型列表（无需认证）
  async getSupportedModels(): Promise<AIModel[]> {
    const result = await httpClient.get<AIModel[]>(
      `${API_BASE}/supported-models`
    )
    if (!result.success) throw apiErr('获取支持的模型失败', 'Failed to fetch supported models', '対応モデルの取得に失敗しました', '지원 모델 목록을 불러오지 못했습니다')
    return result.data!
  },

  async getPromptTemplates(): Promise<string[]> {
    const res = await fetch(`${API_BASE}/prompt-templates`)
    if (!res.ok) throw apiErr('获取提示词模板失败', 'Failed to fetch prompt templates', 'プロンプトテンプレートの取得に失敗しました', '프롬프트 템플릿을 불러오지 못했습니다')
    const data = await res.json()
    if (Array.isArray(data.templates)) {
      return data.templates.map((item: { name: string }) => item.name)
    }
    return []
  },

  async updateModelConfigs(request: UpdateModelConfigRequest): Promise<void> {
    // 检查是否启用了传输加密
    const config = await CryptoService.fetchCryptoConfig()

    if (!config.transport_encryption) {
      // 传输加密禁用时，直接发送明文
      const result = await httpClient.put(`${API_BASE}/models`, request)
      if (!result.success) throw apiErr('更新模型配置失败', 'Failed to update model config', 'モデル設定の更新に失敗しました', '모델 설정 업데이트에 실패했습니다')
      return
    }

    // 获取RSA公钥
    const publicKey = await CryptoService.fetchPublicKey()

    // 初始化加密服务
    await CryptoService.initialize(publicKey)

    // 获取用户信息（从localStorage或其他地方）
    const userId = localStorage.getItem('user_id') || ''
    const sessionId = sessionStorage.getItem('session_id') || ''

    // 加密敏感数据
    const encryptedPayload = await CryptoService.encryptSensitiveData(
      JSON.stringify(request),
      userId,
      sessionId
    )

    // 发送加密数据
    const result = await httpClient.put(`${API_BASE}/models`, encryptedPayload)
    if (!result.success) throw apiErr('更新模型配置失败', 'Failed to update model config', 'モデル設定の更新に失敗しました', '모델 설정 업데이트에 실패했습니다')
  },

  // 交易所配置接口
  async getExchangeConfigs(): Promise<Exchange[]> {
    const result = await httpClient.get<Exchange[]>(`${API_BASE}/exchanges`)
    if (!result.success) throw apiErr('获取交易所配置失败', 'Failed to fetch exchange config', '取引所設定の取得に失敗しました', '거래소 설정을 불러오지 못했습니다')
    return result.data!
  },

  // 获取系统支持的交易所列表（无需认证）
  async getSupportedExchanges(): Promise<Exchange[]> {
    const result = await httpClient.get<Exchange[]>(
      `${API_BASE}/supported-exchanges`
    )
    if (!result.success) throw apiErr('获取支持的交易所失败', 'Failed to fetch supported exchanges', '対応取引所の取得に失敗しました', '지원 거래소 목록을 불러오지 못했습니다')
    return result.data!
  },

  async updateExchangeConfigs(
    request: UpdateExchangeConfigRequest
  ): Promise<void> {
    const result = await httpClient.put(`${API_BASE}/exchanges`, request)
    if (!result.success) throw apiErr('更新交易所配置失败', 'Failed to update exchange config', '取引所設定の更新に失敗しました', '거래소 설정 업데이트에 실패했습니다')
  },

  // 电报通知配置接口
  async getTelegramConfig(): Promise<TelegramConfig> {
    const result = await httpClient.get<TelegramConfig>(`${API_BASE}/telegram`)
    if (!result.success || !result.data) {
      return { enabled: false, has_bot_token: false, chat_id: '', api_url: '' }
    }
    return result.data
  },

  async updateTelegramConfig(request: UpdateTelegramConfigRequest): Promise<TelegramConfig> {
    const result = await httpClient.put<TelegramConfig>(`${API_BASE}/telegram`, request)
    if (!result.success) {
      throw new Error(
        result.message ||
          pickLang(getSavedLanguage(), {
            zh: '保存电报配置失败',
            en: 'Failed to save Telegram config',
            ja: 'Telegram設定の保存に失敗しました',
            ko: '텔레그램 설정 저장에 실패했습니다',
          })
      )
    }
    return result.data!
  },

  async testTelegramConfig(request: {
    bot_token?: string
    chat_id?: string
    api_url?: string
    language?: string
  }): Promise<void> {
    const result = await httpClient.post(`${API_BASE}/telegram/test`, request)
    if (!result.success) {
      throw new Error(
        result.message ||
          pickLang(getSavedLanguage(), {
            zh: '电报测试发送失败',
            en: 'Telegram test message failed',
            ja: 'Telegramテスト送信に失敗しました',
            ko: '텔레그램 테스트 전송에 실패했습니다',
          })
      )
    }
  },

  async syncTelegramLanguage(language: string): Promise<void> {
    await httpClient.put(`${API_BASE}/telegram/language`, { language })
  },

  // 创建新的交易所账户
  async createExchange(request: CreateExchangeRequest): Promise<{ id: string }> {
    const result = await httpClient.post<{ id: string }>(`${API_BASE}/exchanges`, request)
    if (!result.success) throw apiErr('创建交易所账户失败', 'Failed to create exchange account', '取引所アカウントの作成に失敗しました', '거래소 계정 생성에 실패했습니다')
    return result.data!
  },

  // 创建新的交易所账户（加密传输）
  async createExchangeEncrypted(request: CreateExchangeRequest): Promise<{ id: string }> {
    // 检查是否启用了传输加密
    const config = await CryptoService.fetchCryptoConfig()

    if (!config.transport_encryption) {
      // 传输加密禁用时，直接发送明文
      const result = await httpClient.post<{ id: string }>(`${API_BASE}/exchanges`, request)
      if (!result.success) throw apiErr('创建交易所账户失败', 'Failed to create exchange account', '取引所アカウントの作成に失敗しました', '거래소 계정 생성에 실패했습니다')
      return result.data!
    }

    // 获取RSA公钥
    const publicKey = await CryptoService.fetchPublicKey()

    // 初始化加密服务
    await CryptoService.initialize(publicKey)

    // 获取用户信息
    const userId = localStorage.getItem('user_id') || ''
    const sessionId = sessionStorage.getItem('session_id') || ''

    // 加密敏感数据
    const encryptedPayload = await CryptoService.encryptSensitiveData(
      JSON.stringify(request),
      userId,
      sessionId
    )

    // 发送加密数据
    const result = await httpClient.post<{ id: string }>(
      `${API_BASE}/exchanges`,
      encryptedPayload
    )
    if (!result.success) throw apiErr('创建交易所账户失败', 'Failed to create exchange account', '取引所アカウントの作成に失敗しました', '거래소 계정 생성에 실패했습니다')
    return result.data!
  },

  // 删除交易所账户
  async deleteExchange(exchangeId: string): Promise<void> {
    const result = await httpClient.delete(`${API_BASE}/exchanges/${exchangeId}`)
    if (!result.success) throw apiErr('删除交易所账户失败', 'Failed to delete exchange account', '取引所アカウントの削除に失敗しました', '거래소 계정 삭제에 실패했습니다')
  },

  // 使用加密传输更新交易所配置（自动检测是否启用加密）
  async updateExchangeConfigsEncrypted(
    request: UpdateExchangeConfigRequest
  ): Promise<void> {
    // 检查是否启用了传输加密
    const config = await CryptoService.fetchCryptoConfig()

    if (!config.transport_encryption) {
      // 传输加密禁用时，直接发送明文
      const result = await httpClient.put(`${API_BASE}/exchanges`, request)
      if (!result.success) throw apiErr('更新交易所配置失败', 'Failed to update exchange config', '取引所設定の更新に失敗しました', '거래소 설정 업데이트에 실패했습니다')
      return
    }

    // 获取RSA公钥
    const publicKey = await CryptoService.fetchPublicKey()

    // 初始化加密服务
    await CryptoService.initialize(publicKey)

    // 获取用户信息（从localStorage或其他地方）
    const userId = localStorage.getItem('user_id') || ''
    const sessionId = sessionStorage.getItem('session_id') || ''

    // 加密敏感数据
    const encryptedPayload = await CryptoService.encryptSensitiveData(
      JSON.stringify(request),
      userId,
      sessionId
    )

    // 发送加密数据
    const result = await httpClient.put(
      `${API_BASE}/exchanges`,
      encryptedPayload
    )
    if (!result.success) throw apiErr('更新交易所配置失败', 'Failed to update exchange config', '取引所設定の更新に失敗しました', '거래소 설정 업데이트에 실패했습니다')
  },

  // 获取系统状态（支持trader_id）
  async getStatus(traderId?: string): Promise<SystemStatus> {
    const url = traderId
      ? `${API_BASE}/status?trader_id=${traderId}`
      : `${API_BASE}/status`
    const result = await httpClient.get<SystemStatus>(url)
    if (!result.success) throw apiErr('获取系统状态失败', 'Failed to fetch system status', 'システムステータスの取得に失敗しました', '시스템 상태를 불러오지 못했습니다')
    return result.data!
  },

  // 获取账户信息（支持trader_id）
  async getAccount(traderId?: string): Promise<AccountInfo> {
    const url = traderId
      ? `${API_BASE}/account?trader_id=${traderId}`
      : `${API_BASE}/account`
    const result = await httpClient.get<AccountInfo>(url)
    if (!result.success) throw apiErr('获取账户信息失败', 'Failed to fetch account info', '口座情報の取得に失敗しました', '계좌 정보를 불러오지 못했습니다')
    console.log('Account data fetched:', result.data)
    return result.data!
  },

  // 获取持仓列表（支持trader_id）
  async getPositions(traderId?: string): Promise<Position[]> {
    const url = traderId
      ? `${API_BASE}/positions?trader_id=${traderId}`
      : `${API_BASE}/positions`
    const result = await httpClient.get<Position[]>(url)
    if (!result.success) throw apiErr('获取持仓列表失败', 'Failed to fetch positions', 'ポジション一覧の取得に失敗しました', '포지션 목록을 불러오지 못했습니다')
    return result.data!
  },

  // 获取决策日志（支持trader_id）
  async getDecisions(traderId?: string): Promise<DecisionRecord[]> {
    const url = traderId
      ? `${API_BASE}/decisions?trader_id=${traderId}`
      : `${API_BASE}/decisions`
    const result = await httpClient.get<DecisionRecord[]>(url)
    if (!result.success) throw apiErr('获取决策日志失败', 'Failed to fetch decision logs', '判断履歴の取得に失敗しました', '판단 로그를 불러오지 못했습니다')
    return result.data!
  },

  // 获取最新决策（支持trader_id和limit参数）
  async getLatestDecisions(
    traderId?: string,
    limit: number = 5
  ): Promise<DecisionRecord[]> {
    const params = new URLSearchParams()
    if (traderId) {
      params.append('trader_id', traderId)
    }
    params.append('limit', limit.toString())

    const result = await httpClient.get<DecisionRecord[]>(
      `${API_BASE}/decisions/latest?${params}`
    )
    if (!result.success) throw apiErr('获取最新决策失败', 'Failed to fetch latest decision', '最新判断の取得に失敗しました', '최신 판단 내역을 불러오지 못했습니다')
    return result.data!
  },

  // 获取统计信息（支持trader_id）
  async getStatistics(traderId?: string): Promise<Statistics> {
    const url = traderId
      ? `${API_BASE}/statistics?trader_id=${traderId}`
      : `${API_BASE}/statistics`
    const result = await httpClient.get<Statistics>(url)
    if (!result.success) throw apiErr('获取统计信息失败', 'Failed to fetch statistics', '統計情報の取得に失敗しました', '통계 정보를 불러오지 못했습니다')
    return result.data!
  },

  // 获取收益率历史数据（支持trader_id）
  async getEquityHistory(traderId?: string): Promise<any[]> {
    const url = traderId
      ? `${API_BASE}/equity-history?trader_id=${traderId}`
      : `${API_BASE}/equity-history`
    const result = await httpClient.get<any[]>(url)
    if (!result.success) throw apiErr('获取历史数据失败', 'Failed to fetch history data', '履歴データの取得に失敗しました', '기록 데이터를 불러오지 못했습니다')
    return result.data!
  },

  // 批量获取多个交易员的历史数据（无需认证）
  // hours: 可选参数，获取最近N小时的数据（0表示全部数据）
  // 常用值: 24=1天, 72=3天, 168=7天, 720=30天, 0=全部
  async getEquityHistoryBatch(traderIds: string[], hours?: number): Promise<any> {
    const result = await httpClient.post<any>(
      `${API_BASE}/equity-history-batch`,
      { trader_ids: traderIds, hours: hours || 0 }
    )
    if (!result.success) throw apiErr('获取批量历史数据失败', 'Failed to fetch batch history', '一括履歴データの取得に失敗しました', '일괄 기록 데이터를 불러오지 못했습니다')
    return result.data!
  },

  // 获取前5名交易员数据（无需认证）
  async getTopTraders(): Promise<any[]> {
    const result = await httpClient.get<any[]>(`${API_BASE}/top-traders`)
    if (!result.success) throw apiErr('获取前5名交易员失败', 'Failed to fetch top 5 traders', '上位5トレーダーの取得に失敗しました', '상위 5명 트레이더를 불러오지 못했습니다')
    return result.data!
  },

  // 获取公开交易员配置（无需认证）
  async getPublicTraderConfig(traderId: string): Promise<any> {
    const result = await httpClient.get<any>(
      `${API_BASE}/trader/${traderId}/config`
    )
    if (!result.success) throw apiErr('获取公开交易员配置失败', 'Failed to fetch public trader config', '公開トレーダー設定の取得に失敗しました', '공개 트레이더 설정을 불러오지 못했습니다')
    return result.data!
  },

  // 获取竞赛数据（无需认证）
  async getCompetition(): Promise<CompetitionData> {
    const result = await httpClient.get<CompetitionData>(
      `${API_BASE}/competition`
    )
    if (!result.success) throw apiErr('获取竞赛数据失败', 'Failed to fetch competition data', 'アリーナデータの取得に失敗しました', '컴페티션 데이터를 불러오지 못했습니다')
    return result.data!
  },

  // 获取服务器IP（需要认证，用于白名单配置）
  async getServerIP(): Promise<{
    public_ip: string
    message: string
  }> {
    const result = await httpClient.get<{
      public_ip: string
      message: string
    }>(`${API_BASE}/server-ip`)
    if (!result.success) throw apiErr('获取服务器IP失败', 'Failed to fetch server IP', 'サーバーIPの取得に失敗しました', '서버 IP를 불러오지 못했습니다')
    return result.data!
  },

  // Strategy APIs
  async getStrategies(): Promise<Strategy[]> {
    const result = await httpClient.get<{ strategies: Strategy[] }>(`${API_BASE}/strategies`)
    if (!result.success) throw apiErr('获取策略列表失败', 'Failed to fetch strategies', '戦略一覧の取得に失敗しました', '전략 목록을 불러오지 못했습니다')
    const strategies = result.data?.strategies
    return Array.isArray(strategies) ? strategies : []
  },

  async getStrategy(strategyId: string): Promise<Strategy> {
    const result = await httpClient.get<Strategy>(`${API_BASE}/strategies/${strategyId}`)
    if (!result.success) throw apiErr('获取策略失败', 'Failed to fetch strategy', '戦略の取得に失敗しました', '전략을 불러오지 못했습니다')
    return result.data!
  },

  async getActiveStrategy(): Promise<Strategy> {
    const result = await httpClient.get<Strategy>(`${API_BASE}/strategies/active`)
    if (!result.success) throw apiErr('获取激活策略失败', 'Failed to fetch active strategy', '有効な戦略の取得に失敗しました', '활성 전략을 불러오지 못했습니다')
    return result.data!
  },

  async getDefaultStrategyConfig(): Promise<StrategyConfig> {
    const result = await httpClient.get<StrategyConfig>(`${API_BASE}/strategies/default-config`)
    if (!result.success) throw apiErr('获取默认策略配置失败', 'Failed to fetch default strategy config', 'デフォルト戦略設定の取得に失敗しました', '기본 전략 설정을 불러오지 못했습니다')
    return result.data!
  },

  async createStrategy(data: {
    name: string
    description: string
    config: StrategyConfig
  }): Promise<Strategy> {
    const result = await httpClient.post<Strategy>(`${API_BASE}/strategies`, data)
    if (!result.success) throw apiErr('创建策略失败', 'Failed to create strategy', '戦略の作成に失敗しました', '전략 생성에 실패했습니다')
    return result.data!
  },

  async updateStrategy(
    strategyId: string,
    data: {
      name?: string
      description?: string
      config?: StrategyConfig
    }
  ): Promise<Strategy> {
    const result = await httpClient.put<Strategy>(`${API_BASE}/strategies/${strategyId}`, data)
    if (!result.success) throw apiErr('更新策略失败', 'Failed to update strategy', '戦略の更新に失敗しました', '전략 업데이트에 실패했습니다')
    return result.data!
  },

  async deleteStrategy(strategyId: string): Promise<void> {
    const result = await httpClient.delete(`${API_BASE}/strategies/${strategyId}`)
    if (!result.success) throw apiErr('删除策略失败', 'Failed to delete strategy', '戦略の削除に失敗しました', '전략 삭제에 실패했습니다')
  },

  async activateStrategy(strategyId: string): Promise<Strategy> {
    const result = await httpClient.post<Strategy>(`${API_BASE}/strategies/${strategyId}/activate`)
    if (!result.success) throw apiErr('激活策略失败', 'Failed to activate strategy', '戦略の有効化に失敗しました', '전략 활성화에 실패했습니다')
    return result.data!
  },

  async duplicateStrategy(strategyId: string): Promise<Strategy> {
    const result = await httpClient.post<Strategy>(`${API_BASE}/strategies/${strategyId}/duplicate`)
    if (!result.success) throw apiErr('复制策略失败', 'Failed to duplicate strategy', '戦略の複製に失敗しました', '전략 복제에 실패했습니다')
    return result.data!
  },

  // Position History API
  async getPositionHistory(traderId: string, limit: number = 100): Promise<PositionHistoryResponse> {
    const result = await httpClient.get<PositionHistoryResponse>(
      `${API_BASE}/positions/history?trader_id=${traderId}&limit=${limit}`
    )
    if (!result.success) throw apiErr('获取历史仓位失败', 'Failed to fetch position history', 'ポジション履歴の取得に失敗しました', '포지션 기록을 불러오지 못했습니다')
    return result.data!
  },
}
