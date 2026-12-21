import { createI18n } from 'vue-i18n'
import en from './en'
import zhCN from './zh-CN'
import es from './es'
import fr from './fr'
import de from './de'
import ja from './ja'
import ru from './ru'
import ptBR from './pt-BR'
import it from './it'
import nl from './nl'
import pl from './pl'
import tr from './tr'
import ko from './ko'

const LOCALES = { en, 'zh-CN': zhCN, es, fr, de, ja, ru, 'pt-BR': ptBR, it, nl, pl, tr, ko } as const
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
  if (typeof document !== 'undefined') document.documentElement.lang = code
}

export const i18n = createI18n({
  legacy: false,
  locale: initial(),
  fallbackLocale: 'en',
  messages: LOCALES,
})

if (typeof document !== 'undefined') document.documentElement.lang = i18n.global.locale.value
