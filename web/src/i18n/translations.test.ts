import { describe, it, expect } from 'vitest'
import { translations, t, pickLang, getDateLocale, type Language } from './translations'

function collectLeafEntries(obj: unknown, prefix = ''): Record<string, string> {
  const result: Record<string, string> = {}
  if (!obj || typeof obj !== 'object') return result

  for (const [key, val] of Object.entries(obj)) {
    const path = prefix ? `${prefix}.${key}` : key
    if (typeof val === 'string') {
      result[path] = val
    } else if (val && typeof val === 'object') {
      Object.assign(result, collectLeafEntries(val, path))
    }
  }
  return result
}

function extractPlaceholders(text: string): string[] {
  return Array.from(text.matchAll(/\{([a-zA-Z0-9_]+)\}/g))
    .map((m) => m[1])
    .sort()
}

describe('i18n translations parity (en / zh / ja)', () => {
  const enEntries = collectLeafEntries(translations.en)
  const jaEntries = collectLeafEntries(translations.ja)
  const zhEntries = collectLeafEntries(translations.zh)

  it('defines all supported languages and removes id', () => {
    expect(Object.keys(translations).sort()).toEqual(['en', 'ja', 'zh'])
  })

  it('has identical leaf keys between en and ja without empty strings', () => {
    const enKeys = Object.keys(enEntries).sort()
    const jaKeys = Object.keys(jaEntries).sort()

    expect(jaKeys).toEqual(enKeys)
    for (const key of jaKeys) {
      expect(jaEntries[key].trim().length, `empty ja translation for ${key}`).toBeGreaterThan(0)
    }
  })

  it('preserves all template placeholders between en and ja', () => {
    for (const [key, enText] of Object.entries(enEntries)) {
      const jaText = jaEntries[key]
      expect(extractPlaceholders(jaText), `placeholder mismatch for ${key}`).toEqual(
        extractPlaceholders(enText)
      )
    }
  })

  it('has parity for zh keys present in en and resolves t() cleanly', () => {
    for (const key of Object.keys(enEntries)) {
      expect(typeof zhEntries[key], `missing zh key ${key}`).toBe('string')
      expect(t(key, 'en')).toBe(enEntries[key])
      expect(t(key, 'ja')).toBe(jaEntries[key])
      expect(t(key, 'zh')).toBe(zhEntries[key])
    }
  })

  it('supports pickLang and getDateLocale across all three languages', () => {
    const map = { zh: '中文', en: 'English', ja: '日本語' }
    const langs: Language[] = ['zh', 'en', 'ja']
    expect(langs.map((l) => pickLang(l, map))).toEqual(['中文', 'English', '日本語'])
    expect(getDateLocale('zh')).toBe('zh-CN')
    expect(getDateLocale('en')).toBe('en-US')
    expect(getDateLocale('ja')).toBe('ja-JP')
  })
})
