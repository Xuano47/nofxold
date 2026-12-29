import { useState, useEffect } from 'react'
import { Send, Eye, EyeOff, X as IconX, Loader2, Trash2 } from 'lucide-react'
import { toast } from 'sonner'
import type { TelegramConfig, UpdateTelegramConfigRequest } from '../../types'
import { pickLang, type Language } from '../../i18n/translations'
import { api } from '../../lib/api'

interface TelegramConfigModalProps {
  initialConfig: TelegramConfig | null
  onSave: (cfg: TelegramConfig) => void
  onClose: () => void
  language: Language
}

export function TelegramConfigModal({
  initialConfig,
  onSave,
  onClose,
  language,
}: TelegramConfigModalProps) {
  const [enabled, setEnabled] = useState<boolean>(initialConfig?.enabled ?? false)
  const [botToken, setBotToken] = useState<string>('')
  const [clearToken, setClearToken] = useState<boolean>(false)
  const [showToken, setShowToken] = useState<boolean>(false)
  const [chatId, setChatId] = useState<string>(initialConfig?.chat_id ?? '')
  const [apiUrl, setApiUrl] = useState<string>(initialConfig?.api_url ?? '')
  const [isTesting, setIsTesting] = useState<boolean>(false)
  const [isSaving, setIsSaving] = useState<boolean>(false)

  useEffect(() => {
    setEnabled(initialConfig?.enabled ?? false)
    setChatId(initialConfig?.chat_id ?? '')
    setApiUrl(initialConfig?.api_url ?? '')
    setBotToken('')
    setClearToken(false)
  }, [initialConfig])

  const hasSavedToken = Boolean(initialConfig?.has_bot_token && !clearToken)
  const hasEffectiveToken = Boolean(botToken.trim() || hasSavedToken)

  const handleTest = async () => {
    if (!hasEffectiveToken || !chatId.trim()) {
      toast.error(
        pickLang(language, {
          zh: '请先填写 Bot Token 和 Chat ID',
          en: 'Please enter Bot Token and Chat ID first',
          ja: '先に Bot Token と Chat ID を入力してください',
          ko: '먼저 Bot Token과 Chat ID를 입력해 주세요',
        })
      )
      return
    }

    setIsTesting(true)
    try {
      await api.testTelegramConfig({
        bot_token: botToken.trim() || undefined,
        chat_id: chatId.trim(),
        api_url: apiUrl.trim(),
        language,
      })
      toast.success(
        pickLang(language, {
          zh: '测试消息已发送，请检查你的 Telegram',
          en: 'Test message sent! Check your Telegram',
          ja: 'テストメッセージを送信しました。Telegramを確認してください',
          ko: '테스트 메시지가 전송되었습니다. 텔레그램을 확인하세요',
        })
      )
    } catch (err: any) {
      toast.error(err?.message || 'Test failed')
    } finally {
      setIsTesting(false)
    }
  }

  const handleSave = async () => {
    if (enabled && (!hasEffectiveToken || !chatId.trim())) {
      toast.error(
        pickLang(language, {
          zh: '启用推送时必须填写 Bot Token 和 Chat ID',
          en: 'Bot Token and Chat ID are required when enabled',
          ja: '有効化するには Bot Token と Chat ID が必要です',
          ko: '활성화하려면 Bot Token과 Chat ID가 필요합니다',
        })
      )
      return
    }

    setIsSaving(true)
    try {
      const req: UpdateTelegramConfigRequest = {
        enabled,
        bot_token: botToken.trim() || undefined,
        chat_id: chatId.trim(),
        api_url: apiUrl.trim(),
        language,
        clear_token: clearToken && !botToken.trim(),
      }
      const saved = await api.updateTelegramConfig(req)
      toast.success(
        pickLang(language, {
          zh: '电报配置已保存',
          en: 'Telegram settings saved',
          ja: 'Telegram設定を保存しました',
          ko: '텔레그램 설정이 저장되었습니다',
        })
      )
      onSave(saved)
      onClose()
    } catch (err: any) {
      toast.error(err?.message || 'Save failed')
    } finally {
      setIsSaving(false)
    }
  }

  return (
    <div className="fixed inset-0 z-50 flex items-center justify-center bg-slate-900/40 backdrop-blur-sm p-4 overflow-y-auto">
      <div
        className="bg-white border border-[#E5E9EC] rounded-2xl shadow-xl max-w-lg w-full"
        onClick={(e) => e.stopPropagation()}
      >
        {/* Header */}
        <div className="flex items-center justify-between p-5 border-b border-[#E5E9EC] bg-[#FAFBFB] rounded-t-2xl">
          <div className="flex items-center gap-3">
            <div className="w-9 h-9 rounded-lg bg-[#EEF2F5] text-[#111827] flex items-center justify-center border border-[#E5E9EC]">
              <Send className="w-4 h-4" />
            </div>
            <div>
              <h2 className="text-lg font-bold text-[#111827]">
                {pickLang(language, {
                  zh: '电报通知配置 (Telegram)',
                  en: 'Telegram Notifications',
                  ja: 'Telegram 通知設定',
                  ko: '텔레그램 알림 설정',
                })}
              </h2>
              <p className="text-xs text-[#6B7280] mt-0.5">
                {pickLang(language, {
                  zh: '实盘成交、风控触发与盯盘建议实时弹窗（wait/hold 自动静默）',
                  en: 'Real-time alerts for live fills, risk guards, and Watch AI signals',
                  ja: '実取引・リスク保護・監視AIシグナルをリアルタイム通知（wait/holdは非通知）',
                  ko: '실거래 체결, 리스크 보호 및 관망 AI 신호 실시간 알림 (wait/hold 제외)',
                })}
              </p>
            </div>
          </div>
          <button
            type="button"
            onClick={onClose}
            className="w-8 h-8 rounded-lg text-[#6B7280] hover:text-[#111827] hover:bg-[#EEF2F5] transition-colors flex items-center justify-center"
          >
            <IconX className="w-4 h-4" />
          </button>
        </div>

        {/* Body */}
        <div className="p-5 space-y-4">
          {/* Master Enable Toggle */}
          <div>
            <label className="text-sm font-medium text-[#111827] block mb-2">
              {pickLang(language, {
                zh: '全局电报推送总开关',
                en: 'Global Telegram Push',
                ja: 'Telegram通知マスタースイッチ',
                ko: '전역 텔레그램 알림 스위치',
              })}
            </label>
            <div className="flex gap-2">
              <button
                type="button"
                onClick={() => setEnabled(true)}
                className={`flex-1 py-2 px-3 rounded-md text-xs font-medium transition-colors ${
                  enabled
                    ? 'bg-[#111827] text-white'
                    : 'bg-white text-[#6B7280] border border-[#E5E9EC] hover:bg-[#FAFBFB]'
                }`}
              >
                {pickLang(language, { zh: '已启用', en: 'Enabled', ja: '有効', ko: '활성화' })}
              </button>
              <button
                type="button"
                onClick={() => setEnabled(false)}
                className={`flex-1 py-2 px-3 rounded-md text-xs font-medium transition-colors ${
                  !enabled
                    ? 'bg-[#111827] text-white'
                    : 'bg-white text-[#6B7280] border border-[#E5E9EC] hover:bg-[#FAFBFB]'
                }`}
              >
                {pickLang(language, { zh: '已停用', en: 'Disabled', ja: '無効', ko: '비활성화' })}
              </button>
            </div>
          </div>

          {/* Bot Token */}
          <div>
            <div className="flex items-center justify-between mb-1.5">
              <label className="text-sm font-medium text-[#111827]">Bot Token</label>
              {hasSavedToken && (
                <div className="flex items-center gap-2 text-xs font-mono text-[#6B7280]">
                  <span>
                    {pickLang(language, { zh: '已存', en: 'Saved', ja: '保存済', ko: '저장됨' })}:{' '}
                    {initialConfig?.bot_token_masked}
                  </span>
                  <button
                    type="button"
                    onClick={() => setClearToken(true)}
                    className="text-[#B91C1C] hover:underline inline-flex items-center gap-0.5 font-sans"
                  >
                    <Trash2 className="w-3 h-3" />
                    {pickLang(language, { zh: '清除', en: 'Clear', ja: '削除', ko: '삭제' })}
                  </button>
                </div>
              )}
            </div>
            <div className="relative">
              <input
                type={showToken ? 'text' : 'password'}
                value={botToken}
                onChange={(e) => {
                  setBotToken(e.target.value)
                  if (e.target.value.trim()) setClearToken(false)
                }}
                placeholder={
                  hasSavedToken
                    ? pickLang(language, {
                        zh: '留空保持当前已加密保存的 Token 不变',
                        en: 'Leave empty to keep saved encrypted token',
                        ja: '空欄のままで保存済みのトークンを維持',
                        ko: '비워두면 저장된 암호화 토큰 유지',
                      })
                    : '123456789:ABCdefGHIjklMNOpqrsTUVwxyz'
                }
                className="w-full pl-3.5 pr-9 py-2 bg-white border border-[#E5E9EC] rounded-md text-sm font-mono text-[#111827] focus:border-[#111827] focus:outline-none"
              />
              <button
                type="button"
                onClick={() => setShowToken((v) => !v)}
                className="absolute right-2.5 top-1/2 -translate-y-1/2 text-[#6B7280] hover:text-[#111827]"
              >
                {showToken ? <EyeOff className="w-4 h-4" /> : <Eye className="w-4 h-4" />}
              </button>
            </div>
          </div>

          {/* Chat ID */}
          <div>
            <label className="text-sm font-medium text-[#111827] block mb-1.5">Chat ID</label>
            <input
              type="text"
              value={chatId}
              onChange={(e) => setChatId(e.target.value)}
              placeholder={pickLang(language, {
                zh: '例如 123456789 或群组 -1001234567890',
                en: 'e.g. 123456789 or group -1001234567890',
                ja: '例: 123456789 またはグループ -1001234567890',
                ko: '예: 123456789 또는 그룹 -1001234567890',
              })}
              className="w-full px-3.5 py-2 bg-white border border-[#E5E9EC] rounded-md text-sm font-mono text-[#111827] focus:border-[#111827] focus:outline-none"
            />
            <p className="text-xs text-[#6B7280] mt-1">
              {pickLang(language, {
                zh: '向 @BotFather 申请机器人并先给它发一条消息，再通过 @userinfobot 获取你的数字 Chat ID。',
                en: 'Create a bot via @BotFather, send it one message first, and get your Chat ID via @userinfobot.',
                ja: '@BotFather でボットを作成して一度メッセージを送り、@userinfobot で Chat ID を確認してください。',
                ko: '@BotFather에서 봇을 만든 뒤 먼저 메시지를 한 번 보내고 @userinfobot으로 Chat ID를 확인하세요.',
              })}
            </p>
          </div>

          {/* Optional Proxy / Custom API URL */}
          <div>
            <label className="text-sm font-medium text-[#111827] block mb-1.5">
              {pickLang(language, {
                zh: '自定义 API 地址（选填）',
                en: 'Custom API Base URL (Optional)',
                ja: 'カスタム API URL（任意）',
                ko: '커스텀 API 주소 (선택)',
              })}
            </label>
            <input
              type="text"
              value={apiUrl}
              onChange={(e) => setApiUrl(e.target.value)}
              placeholder="https://api.telegram.org"
              className="w-full px-3.5 py-2 bg-white border border-[#E5E9EC] rounded-md text-sm font-mono text-[#111827] focus:border-[#111827] focus:outline-none"
            />
            <p className="text-xs text-[#6B7280] mt-1">
              {pickLang(language, {
                zh: '海外服务器留空即可；受限网络可填自建 Telegram API 反代地址。',
                en: 'Leave empty by default; set a reverse-proxy URL only if api.telegram.org is blocked.',
                ja: '通常は空欄のままで構いません。制限環境のみプロキシURLを指定してください。',
                ko: '기본적으로 비워두세요. 네트워크 차단 환경에서만 프록시 주소를 입력하세요.',
              })}
            </p>
          </div>
        </div>

        {/* Footer */}
        <div className="flex items-center justify-between gap-3 p-5 border-t border-[#E5E9EC] bg-[#FAFBFB] rounded-b-2xl">
          <button
            type="button"
            onClick={() => void handleTest()}
            disabled={isTesting || isSaving}
            className="px-3.5 py-2 rounded-md text-xs font-medium border border-[#E5E9EC] bg-white text-[#111827] hover:bg-[#EEF2F5] disabled:opacity-50 transition-colors inline-flex items-center gap-1.5"
          >
            {isTesting ? <Loader2 className="w-3.5 h-3.5 animate-spin" /> : <Send className="w-3.5 h-3.5" />}
            <span>
              {pickLang(language, {
                zh: '发送测试消息',
                en: 'Send Test',
                ja: 'テスト送信',
                ko: '테스트 전송',
              })}
            </span>
          </button>

          <div className="flex items-center gap-2.5">
            <button
              type="button"
              onClick={onClose}
              className="px-4 py-2 rounded-md text-xs font-medium border border-[#E5E9EC] bg-white text-[#6B7280] hover:text-[#111827] hover:bg-[#EEF2F5] transition-colors"
            >
              {pickLang(language, { zh: '取消', en: 'Cancel', ja: 'キャンセル', ko: '취소' })}
            </button>
            <button
              type="button"
              onClick={() => void handleSave()}
              disabled={isSaving}
              className="px-4 py-2 rounded-md text-xs font-medium bg-[#111827] text-white hover:bg-[#111827]/90 disabled:opacity-50 transition-colors"
            >
              {isSaving
                ? pickLang(language, { zh: '保存中...', en: 'Saving...', ja: '保存中...', ko: '저장 중...' })
                : pickLang(language, { zh: '保存配置', en: 'Save', ja: '保存', ko: '저장' })}
            </button>
          </div>
        </div>
      </div>
    </div>
  )
}
