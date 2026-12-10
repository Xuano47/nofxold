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

describe('i18n translations parity (en / zh / ja / ko)', () => {
  const enEntries = collectLeafEntries(translations.en)
  const jaEntries = collectLeafEntries(translations.ja)
  const koEntries = collectLeafEntries(translations.ko)
  const zhEntries = collectLeafEntries(translations.zh)

  it('defines all supported languages and removes id', () => {
    expect(Object.keys(translations).sort()).toEqual(['en', 'ja', 'ko', 'zh'])
  })

  it('has identical leaf keys between en, ja, and ko without empty strings', () => {
    const enKeys = Object.keys(enEntries).sort()
    const jaKeys = Object.keys(jaEntries).sort()
    const koKeys = Object.keys(koEntries).sort()

    expect(jaKeys).toEqual(enKeys)
    expect(koKeys).toEqual(enKeys)
    for (const key of enKeys) {
      expect(jaEntries[key].trim().length, `empty ja translation for ${key}`).toBeGreaterThan(0)
      expect(koEntries[key].trim().length, `empty ko translation for ${key}`).toBeGreaterThan(0)
    }
  })

  it('preserves all template placeholders across en, ja, and ko', () => {
    for (const [key, enText] of Object.entries(enEntries)) {
      const expected = extractPlaceholders(enText)
      expect(extractPlaceholders(jaEntries[key]), `ja placeholder mismatch for ${key}`).toEqual(expected)
      expect(extractPlaceholders(koEntries[key]), `ko placeholder mismatch for ${key}`).toEqual(expected)
    }
  })

  it('has parity for zh keys present in en and resolves t() cleanly', () => {
    for (const key of Object.keys(enEntries)) {
      expect(typeof zhEntries[key], `missing zh key ${key}`).toBe('string')
      expect(t(key, 'en')).toBe(enEntries[key])
      expect(t(key, 'ja')).toBe(jaEntries[key])
      expect(t(key, 'ko')).toBe(koEntries[key])
      expect(t(key, 'zh')).toBe(zhEntries[key])
    }
  })

  it('supports pickLang and getDateLocale across all four languages', () => {
    const map = { zh: '中文', en: 'English', ja: '日本語', ko: '한국어' }
    const langs: Language[] = ['zh', 'en', 'ja', 'ko']
    expect(langs.map((l) => pickLang(l, map))).toEqual(['中文', 'English', '日本語', '한국어'])
    expect(getDateLocale('zh')).toBe('zh-CN')
    expect(getDateLocale('en')).toBe('en-US')
    expect(getDateLocale('ja')).toBe('ja-JP')
    expect(getDateLocale('ko')).toBe('ko-KR')
  })
})
