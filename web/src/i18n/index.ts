import { createI18n } from 'vue-i18n'
import en from './en'
import zhCN from './zh-CN'
import es from './es'
import fr from './fr'
import de from './de'
import ja from './ja'
import ru from './ru'
import ko from './ko'
import ar from './ar'
import he from './he'

// 0.0.3: i18n narrowed to 10 genuinely-translated locales. it/nl/pl/tr/pt-BR
// were thin stubs (landing-copy only, everything else fell back to English);
// they were removed rather than ship a misleading 15-language claim.
const LOCALES = { en, 'zh-CN': zhCN, es, fr, de, ja, ru, ko, ar, he } as const
const RTL_LOCALES: ReadonlySet<string> = new Set(['ar', 'he'])
export type LocaleCode = keyof typeof LOCALES
const STORAGE_KEY = 'gofreellmapi.locale'

export function supportedLocales(): LocaleCode[] {
  return Object.keys(LOCALES) as LocaleCode[]
}

function initial(): LocaleCode {
  const saved = (typeof localStorage !== 'undefined' && localStorage.getItem(STORAGE_KEY)) || ''
  if (saved && saved in LOCALES) return saved as LocaleCode
  const nav = typeof navigator !== 'undefined' ? navigator.language : 'zh-CN'
  if (nav.startsWith('zh')) return 'zh-CN'
  return 'zh-CN' // default to Chinese; an explicit choice saved in localStorage still wins
}

export function setLocale(code: LocaleCode) {
  localStorage.setItem(STORAGE_KEY, code)
  i18n.global.locale.value = code
  if (typeof document !== 'undefined') {
    document.documentElement.lang = code
    document.documentElement.dir = RTL_LOCALES.has(code) ? 'rtl' : 'ltr'
  }
}

export function isRTL(code: LocaleCode) {
  return RTL_LOCALES.has(code)
}

export const i18n = createI18n({
  legacy: false,
  locale: initial(),
  fallbackLocale: 'en',
  messages: LOCALES,
})

if (typeof document !== 'undefined') {
  document.documentElement.lang = i18n.global.locale.value
  document.documentElement.dir = RTL_LOCALES.has(i18n.global.locale.value) ? 'rtl' : 'ltr'
}