import { t } from './i18n.js'
import { reactive } from 'vue'

export const state = reactive({
  ready: false,
  configured: false,
  initialized: false,
  user: null,
  csrf: '',
  expiresAt: null,
})

export async function api(path, options = {}) {
  const headers = { Accept: 'application/json', ...(options.headers || {}) }
  if (options.body) headers['Content-Type'] = 'application/json'
  if (options.method && !['GET', 'HEAD'].includes(options.method.toUpperCase())) {
    headers['X-CSRF-Token'] = state.csrf
  }
  const response = await fetch(path, { credentials: 'same-origin', ...options, headers })
  const data = await response.json().catch(() => ({}))
  if (!response.ok) {
    const error = new Error(data.error || t('请求失败 ({name})', { name: response.status }))
    error.status = response.status
    throw error
  }
  return data
}

export async function bootstrap() {
  const [setup, session] = await Promise.all([
    api('/api/v1/setup/status'),
    api('/api/v1/session'),
  ])
  state.configured = setup.configured
  state.initialized = setup.initialized
  state.user = session.user
  state.csrf = session.csrf_token
  state.expiresAt = session.expires_at
  state.ready = true
}

export function acceptSession(session) {
  state.user = session.user
  state.csrf = session.csrf_token
  state.expiresAt = session.expires_at
  state.initialized = true
  state.configured = true
}

export async function logout() {
  await api('/api/v1/session/logout', { method: 'POST' })
  state.user = null
  const session = await api('/api/v1/session')
  state.csrf = session.csrf_token
}
