import type { AIModel } from '../../types'

// 格式化Provider名称
export function formatProviderName(provider: string): string {
  switch (provider.toLowerCase()) {
    case 'deepseek':
      return 'DeepSeek'
    case 'qwen':
      return 'Qwen'
    case 'claude':
      return 'Claude'
    case 'openai':
      return 'OpenAI'
    case 'minimax':
      return 'MiniMax'
    case 'gemini':
      return 'Gemini'
    case 'kimi':
      return 'Kimi'
    case 'grok':
      return 'Grok'
    default:
      return provider ? provider.charAt(0).toUpperCase() + provider.slice(1) : ''
  }
}

// 获取友好的AI模型名称（仅根据provider/ID）
export function getModelDisplayName(modelId: string): string {
  const raw = modelId.split('_').pop() || modelId
  return formatProviderName(raw)
}

// 获取完整的AI模型显示名称（结合配置中的真实自定义模型名）
export function getModelDetailDisplayName(
  modelId: string | undefined,
  models?: AIModel[]
): string {
  if (!modelId) return 'Unknown'

  // 从已配置的模型列表中寻找匹配
  const model = models?.find(
    (m) =>
      m.id === modelId ||
      m.provider === modelId ||
      m.id.endsWith(`_${modelId}`) ||
      modelId.endsWith(`_${m.provider}`)
  )

  if (model) {
    const providerName = formatProviderName(model.provider)
    if (model.customModelName && model.customModelName.trim() !== '') {
      const customName = model.customModelName.trim()
      // 如果自定义名称中已经包含 provider（如 MiniMax-M3.1-Flash-Preview），直接显示自定义名称
      if (customName.toLowerCase().includes(model.provider.toLowerCase())) {
        return customName
      }
      // 否则显示如 OpenAI (mimo-v2.6-flash)
      return `${providerName} (${customName})`
    }
    return model.name || providerName
  }

  // 列表未加载或未匹配到时的回退
  const rawProvider = modelId.split('_').pop() || modelId
  return formatProviderName(rawProvider)
}

// 提取下划线后面的名称部分
export function getShortName(fullName: string): string {
  const parts = fullName.split('_')
  return parts.length > 1 ? parts[parts.length - 1] : fullName
}

