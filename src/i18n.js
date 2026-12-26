import { ref, watch } from 'vue'
import zh from './locales/zh-CN.json' with { type: 'json' }
import en from './locales/en-US.json' with { type: 'json' }
import ja from './locales/ja.json' with { type: 'json' }
import de from './locales/de.json' with { type: 'json' }
import fr from './locales/fr.json' with { type: 'json' }
import es from './locales/es.json' with { type: 'json' }
import pt from './locales/pt.json' with { type: 'json' }
import ru from './locales/ru.json' with { type: 'json' }

export const languages = {
  'zh-CN': '简体中文', 'en-US': 'English', ja: '日本語', de: 'Deutsch',
  fr: 'Français', es: 'Español', pt: 'Português', ru: 'Русский',
}
export const catalogs = { 'zh-CN': zh, 'en-US': en, ja, de, fr, es, pt, ru }
const storageKey = 'oak.webadmin.language'

export function resolveLocale(saved, preferred = []) {
  if (Object.hasOwn(languages, saved)) return saved
  for (const tag of preferred) {
    const base = tag.toLowerCase().split('-')[0]
    const match = Object.keys(languages).find(code => code.split('-')[0] === base)
    if (match) return match
  }
  return 'en-US'
}

export const locale = ref('en-US')

export function initLanguage() {
  let saved
  try { saved = localStorage.getItem(storageKey) } catch { /* Storage may be blocked. */ }
  locale.value = resolveLocale(saved, navigator.languages || [navigator.language])
  watch(locale, (code, previous) => {
    document.documentElement.lang = code
    document.title = t('Oak 控制面')
    if (previous) {
      try { localStorage.setItem(storageKey, code) } catch { /* Keep this tab's choice. */ }
    }
  }, { immediate: true })
}

export function t(key, values = {}) {
  const messages = catalogs[locale.value]
  if (!Object.hasOwn(messages, key)) return key
  return messages[key].replace(/\{(\w+)\}/g, (_, name) => values[name] ?? '')
}
