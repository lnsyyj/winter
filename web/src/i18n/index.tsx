// Internationalization store: holds the active locale and provides t().
//
// Design: dictionaries are plain objects typed by TranslationKey (derived from
// the zh-CN dictionary), so a missing key is a compile error. Locale is chosen
// from localStorage, falling back to the browser language. The chosen locale is
// written to <html lang> and persisted.
//
// IMPORTANT: this provider must wrap every component that calls useI18n —
// including other providers (Toast/Confirm/Auth) that localize their messages.
import { createContext, useCallback, useContext, useEffect, useState, type ReactNode } from 'react'
import { zhCN, type TranslationKey } from './zh-CN'
import { enUS } from './en-US'

export type Locale = 'zh-CN' | 'en-US'

const dictionaries = { 'zh-CN': zhCN, 'en-US': enUS } as const

// STORAGE_KEY is the localStorage key for the persisted locale preference.
const STORAGE_KEY = 'winter.locale' 

// I18nState is the context value.
//   - locale: currently active locale.
//   - setLocale: switches locale (state + DOM + storage handled by provider).
//   - t: translates a key, optionally substituting {name} placeholders.
type I18nState = {
  locale: Locale
  setLocale: (locale: Locale) => void
  t: (key: TranslationKey, vars?: Record<string, string | number>) => string
}

const I18nContext = createContext<I18nState | null>(null)

// detectLocale resolves the initial locale: a valid persisted value wins,
// otherwise browser language (zh* -> zh-CN) with en-US as default.
// Side effect: none (reads only).
function detectLocale(): Locale {
  const saved = localStorage.getItem(STORAGE_KEY)
  if (saved === 'zh-CN' || saved === 'en-US') return saved
  return navigator.language.toLowerCase().startsWith('zh') ? 'zh-CN' : 'en-US'
}

// interpolate replaces {name} placeholders in a translation template.
// Parameters: template (dictionary string), vars (runtime values keyed by name).
// Returns: the string with known placeholders substituted; unknown {tokens}
//   are left intact so a missing value is visible rather than silently blank.
// Side effects: none. Pure function.
function interpolate(template: string, vars?: Record<string, string | number>): string {
  if (!vars) return template
  return template.replace(/\{(\w+)\}/g, (match, key: string) =>
    key in vars ? String(vars[key]) : match,
  )
}

// I18nProvider owns locale state and exposes t().
// Props: children — app tree that may call useI18n().
// Side effects: updates document.documentElement.lang and localStorage on locale change.
export function I18nProvider({ children }: { children: ReactNode }) {
  const [locale, setLocaleState] = useState<Locale>(detectLocale)

  useEffect(() => {
    document.documentElement.lang = locale
    localStorage.setItem(STORAGE_KEY, locale)
  }, [locale])

  const setLocale = useCallback((next: Locale) => setLocaleState(next), [])

  const t = useCallback(
    (key: TranslationKey, vars?: Record<string, string | number>) =>
      interpolate(dictionaries[locale][key], vars),
    [locale],
  )

  return (
    <I18nContext.Provider value={{ locale, setLocale, t }}>
      {children}
    </I18nContext.Provider>
  )
}

// useI18n reads the i18n store; throws outside I18nProvider (this guard caught
// a real white-screen bug caused by wrong provider order — keep it).
// Returns: I18nState. Side effects: none.
export function useI18n(): I18nState {
  const ctx = useContext(I18nContext)
  if (!ctx) throw new Error('useI18n must be used within I18nProvider')
  return ctx
}
