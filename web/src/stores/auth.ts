import { reactive } from 'vue'
import { getToken, setToken, clearToken } from '../api'

export interface AuthStatus {
  needsSetup: boolean
  authenticated: boolean
  email?: string
  hasLocalPassword?: boolean
  authSource?: string
}

export const auth = reactive({
  ready: false,
  authed: false,
  email: '',
  needsSetup: false,
})

async function req<T>(method: string, path: string, body?: unknown): Promise<T> {
  const headers: Record<string, string> = { 'Content-Type': 'application/json' }
  const t = getToken()
  if (t) headers['Authorization'] = `Bearer ${t}`
  const r = await fetch(path, { method, headers, body: body === undefined ? undefined : JSON.stringify(body) })
  const text = await r.text()
  const data = text ? JSON.parse(text) : null
  if (!r.ok) {
    const msg = data?.error?.message || data?.error || `${method} ${path} -> ${r.status}`
    const e: any = new Error(typeof msg === 'string' ? msg : 'request failed')
    e.code = data?.error?.code
    throw e
  }
  return data as T
}

export async function refreshStatus() {
  try {
    const s = await req<AuthStatus>('GET', '/api/auth/status')
    auth.authed = s.authenticated
    auth.email = s.email || ''
    auth.needsSetup = s.needsSetup
  } catch {
    auth.authed = false
  } finally {
    auth.ready = true
  }
}

export async function login(email: string, password: string) {
  const r = await req<{ token: string }>('POST', '/api/auth/login', { email, password })
  setToken(r.token); auth.authed = true; auth.email = email
}
export async function setup(email: string, password: string, setupCode?: string) {
  const r = await req<{ token: string }>('POST', '/api/auth/setup', { email, password, setupCode })
  setToken(r.token); auth.authed = true; auth.email = email; auth.needsSetup = false
}
export async function forgot(email: string) {
  await req('POST', '/api/auth/forgot-password', { email })
}
export async function reset(resetCode: string, newPassword: string) {
  const r = await req<{ token: string; email: string }>('POST', '/api/auth/reset-password', { resetCode, newPassword })
  setToken(r.token); auth.authed = true; auth.email = r.email
}
export async function logout() {
  try { await req('POST', '/api/auth/logout') } catch { /* ignore */ }
  clearToken(); auth.authed = false; auth.email = ''
}
