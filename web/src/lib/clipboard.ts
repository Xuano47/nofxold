import { notify } from './notify'
import { getSavedLanguage, pickLang } from '../i18n/translations'

/**
 * 复制文本到剪贴板，并显示轻量提示。
 */
export async function copyWithToast(text: string, successMsg?: string) {
  const lang = getSavedLanguage()
  const resolvedSuccessMsg =
    successMsg ?? pickLang(lang, { zh: '已复制', en: 'Copied', ja: 'コピーしました', ko: '복사되었습니다' })
  try {
    if (navigator?.clipboard?.writeText) {
      await navigator.clipboard.writeText(text)
    } else {
      // 兼容降级：创建临时文本域执行复制
      const el = document.createElement('textarea')
      el.value = text
      el.style.position = 'fixed'
      el.style.left = '-9999px'
      document.body.appendChild(el)
      el.select()
      document.execCommand('copy')
      document.body.removeChild(el)
    }
    notify.success(resolvedSuccessMsg)
    return true
  } catch (err) {
    console.error('Clipboard copy failed:', err)
    notify.error(pickLang(lang, { zh: '复制失败', en: 'Copy failed', ja: 'コピーに失敗しました', ko: '복사에 실패했습니다' }))
    return false
  }
}

export default { copyWithToast }
