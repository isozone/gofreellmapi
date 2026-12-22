// Thin fetch wrapper for the GOFREELLMAPI gateway.

const TOKEN_KEY = 'gofreellmapi.session'

export function getToken(): string { return localStorage.getItem(TOKEN_KEY) || '' }
export function setToken(t: string): void { localStorage.setItem(TOKEN_KEY, t) }
export function clearToken(): void { localStorage.removeItem(TOKEN_KEY) }

export async function getJSON<T>(path: string): Promise<T> {
  const r = await fetch(path)
  if (!r.ok) throw new Error(`${path} -> ${r.status}`)
  return r.json() as Promise<T>
}

// req sends a session-authenticated request to the /api admin surface.
async function req<T>(method: string, path: string, body?: unknown): Promise<T> {
  const headers: Record<string, string> = { 'Content-Type': 'application/json' }
  const t = getToken()
  if (t) headers['Authorization'] = `Bearer ${t}`
  const r = await fetch(path, { method, headers, body: body === undefined ? undefined : JSON.stringify(body) })
  const text = await r.text()
  const data = text ? JSON.parse(text) : null
  if (!r.ok) {
    // Expired/invalid session -> clear token and bounce to login (App listens).
    if (r.status === 401) { clearToken(); try { window.dispatchEvent(new Event('gw:unauthorized')) } catch { /* noop */ } }
    throw new Error(`${method} ${path} -> ${r.status}: ${text}`)
  }
  return data as T
}

export interface LoginResp { token: string; expires_at: number }
export const login = (email: string, password: string) => req<LoginResp>('POST', '/api/login', { email, password })

export interface CatalogSource {
  ID: number; Name: string; BaseURL: string; PublicKey: string; Priority: number; Enabled: number
  LastSyncAt: string; LastVer: string; LastError: string
}
export interface CatalogState {
  sources: CatalogSource[]; local_version: string; applied_at: string; published: boolean; public_key: string
}
export interface SyncCounts { Inserted: number; Updated: number; Removed: number; SkippedUser: number; Quirks: number }
export interface SyncResp { ok: boolean; counts?: SyncCounts; error?: string; catalog?: CatalogState }
export interface SourceInput { name: string; base_url: string; public_key: string; priority: number; enabled?: number }

export const catalogState = () => req<CatalogState>('GET', '/api/catalog')
export const listSources = () => req<{ sources: CatalogSource[] }>('GET', '/api/catalog/sources')
export const addSource = (s: SourceInput) => req<{ id: number }>('POST', '/api/catalog/sources', s)
export const updateSource = (id: number, s: SourceInput) => req<{ ok: boolean }>('PUT', `/api/catalog/sources/${id}`, s)
export const deleteSource = (id: number) => req<{ ok: boolean }>('DELETE', `/api/catalog/sources/${id}`)
export const syncCatalog = () => req<SyncResp>('POST', '/api/catalog/sync')

export interface SourceCount { SourceID: number; Models: number; Media: number; Embeddings: number }
export interface Tombstone { Kind: string; Platform: string; ModelID: string; CreatedAt: string }
export interface CatalogOverview {
  sources: CatalogSource[]; inventory: SourceCount[]; tombstones: Tombstone[]
  local_version: string; published: boolean
}
export const catalogOverview = () => req<CatalogOverview>('GET', '/api/catalog/overview')
export const clearTombstone = (t: { Kind: string; Platform: string; ModelID: string }) =>
  req<{ ok: boolean }>('POST', '/api/catalog/tombstones/clear', { kind: t.Kind, platform: t.Platform, model_id: t.ModelID })

export interface ModelEntry { id: string; object: string; owned_by: string }
export interface ModelList { object: string; data: ModelEntry[] }

// --- operations surface ---
export interface Provider { ID: number; Platform: string; Name: string; BaseURL: string; TimeoutMS: number; Enabled: number }
export interface ApiKey { id: number; platform: string; label: string; maskedKey: string; baseUrl: string; enabled: number; status: string; lastCheckedAt: string; proxySet: boolean; monthlyRequestCap: number; monthlyTokenCap: number; monthlyUsage: { requests: number; tokens: number; resetsAt: string } }
export interface AdminModel {
  ID: number; Platform: string; ModelID: string; DisplayName: string; ContextWindow: number
  RPM: number; Priority: number; Vision: number; Tools: number; Enabled: boolean; Source: string; Retired: boolean
}
export interface Stats {
  requests_total: number; requests_ok: number; requests_fail: number
  tokens_input: number; tokens_output: number; providers_live: number
  by_platform?: { platform: string; count: number; avg_latency_ms: number }[]
  recent?: { platform: string; model: string; status: string; latency_ms: number; at: string }[]
}

export const listProviders = () => req<{ providers: Provider[] }>('GET', '/api/providers')
export const addProvider = (p: { platform: string; name?: string; base_url?: string; timeout_ms?: number }) => req<{ ok: boolean }>('POST', '/api/providers', p)
export const delProvider = (id: number) => req<{ ok: boolean }>('DELETE', `/api/providers/${id}`)
export const toggleProvider = (id: number, enabled: boolean) => req<{ ok: boolean }>('POST', `/api/providers/${id}/enabled`, { enabled })

export const listKeys = () => req<{ keys: ApiKey[] }>('GET', '/api/keys')
export const addKey = (k: { platform: string; label?: string; key: string; baseUrl?: string; monthlyRequestCap?: number; monthlyTokenCap?: number; proxy?: string }) => req<{ id: number; notice: string }>('POST', '/api/keys', k)
export async function exportKeys(format: string, healthy: boolean, password: string): Promise<string> {
  const headers: Record<string, string> = { Authorization: `Bearer ${getToken()}`, 'x-reauth-password': password }
  const r = await fetch(`/api/keys/export?format=${encodeURIComponent(format)}&healthy=${healthy ? 1 : 0}`, { headers })
  const text = await r.text()
  if (!r.ok) { let m = text; try { m = JSON.parse(text).error?.message || text } catch { /* raw */ } throw new Error(m) }
  return text
}
export const importKeys = (keys: { platform: string; key: string; label?: string }[]) => req<{ imported: number; skipped: number; errors: string[] }>('POST', '/api/keys/import', { keys })

export const revealKey = (id: number) => req<{ key: string }>('GET', `/api/keys/${id}/reveal`)
export const updateKey = (id: number, b: { label?: string; key?: string; enabled?: number; monthlyRequestCap?: number; monthlyTokenCap?: number; proxy?: string }) => req<{ ok: boolean }>('PATCH', `/api/keys/${id}`, b)
export const checkinKey = (id: number) => req<{ ok: boolean; status: string; cooldownCleared: boolean }>('POST', `/api/keys/${id}/checkin`, {})
export interface KeyRateStats { rpm: number; rpd: number; tpm: number; tpd: number }
export interface QuotaSignal { platform: string; keys: number; healthy: number; invalid: number; unknown: number; overCap: number; benched: boolean; cooldownSeconds: number; rateStats?: KeyRateStats[] }
export const getQuotaSignals = () => req<{ signals: QuotaSignal[] }>('GET', '/api/quota-signals')
export interface DiscoveredModel { id: string; kind: string }
export const discoverModels = (platform: string, key?: string, baseUrl?: string) => req<{ models: DiscoveredModel[]; count: number; error?: string }>('POST', '/api/models/discover', { platform, key, baseUrl })
export const registerDiscovered = (platform: string, models: { model: string; kind: string }[]) => req<{ added: number; skipped: number }>('POST', '/api/models/discovered', { platform, models })

export const getUnifiedKey = () => req<{ apiKey: string }>('GET', '/api/settings/api-key')
export const regenerateUnifiedKey = () => req<{ apiKey: string }>('POST', '/api/settings/api-key/regenerate')
export const delKey = (id: number) => req<{ ok: boolean }>('DELETE', `/api/keys/${id}`)
export const toggleKey = (id: number, enabled: boolean) => req<{ ok: boolean }>('POST', `/api/keys/${id}/enabled`, { enabled })

export const listAdminModels = () => req<{ models: AdminModel[] }>('GET', '/api/admin/models')
export const addAdminModel = (m: { platform: string; model_id: string; display_name?: string; context_window?: number; priority?: number }) => req<{ id: number }>('POST', '/api/admin/models', m)
export const delAdminModel = (id: number) => req<{ ok: boolean }>('DELETE', `/api/admin/models/${id}`)
export const toggleAdminModel = (id: number, enabled: boolean) => req<{ ok: boolean }>('POST', `/api/admin/models/${id}/enabled`, { enabled })
export const retireModel = (id: number, reason?: string) => req<{ ok: boolean; rowsOff: number }>('POST', `/api/models/${id}/retire`, { reason })
export const unretireModel = (id: number) => req<{ ok: boolean; lifted: boolean }>('POST', `/api/models/${id}/unretire`, {})

export const stats = () => req<Stats>('GET', '/api/stats')

export interface MediaAdminRow { ID: number; Platform: string; ModelID: string; DisplayName: string; Modality: string; QuotaLabel: string; Priority: number; Enabled: boolean; Source: string }
export interface EmbedAdminRow { ID: number; Family: string; Platform: string; ModelID: string; DisplayName: string; Dimensions: number; Priority: number; Enabled: boolean; QuotaLabel: string; Source: string }
export const listMedia = (modality: string) => req<{ media: MediaAdminRow[] }>('GET', `/api/admin/media?modality=${modality}`)
export const addMedia = (m: { platform: string; model_id: string; display_name?: string; modality: string; quota_label?: string }) => req<{ id: number }>('POST', '/api/admin/media', m)
export const toggleMedia = (id: number, enabled: boolean) => req<{ ok: boolean }>('POST', `/api/admin/media/${id}/enabled`, { enabled })
export const deleteMedia = (id: number) => req<{ ok: boolean }>('DELETE', `/api/admin/media/${id}`)
export const listEmbeddings = () => req<{ embeddings: EmbedAdminRow[] }>('GET', '/api/admin/embeddings')
export const toggleEmbedding = (id: number, enabled: boolean) => req<{ ok: boolean }>('POST', `/api/admin/embeddings/${id}/enabled`, { enabled })

export interface FallbackProvider { id: number; platform: string; priority: number; enabled: boolean; source: string; rank: number }
export interface FallbackEntry { model_id: string; providers: FallbackProvider[] }
export const getFallback = () => req<{ entries: FallbackEntry[] }>('GET', '/api/fallback')

export interface HealthKey { id: number; platform: string; label: string; status: string }
export const getHealth = () => req<{ keys: HealthKey[] }>('GET', '/api/health')
export const checkAllKeys = () => req<{ ok: boolean; result: Record<string, number>; checked: number }>('POST', '/api/health/check-all')
export const saveFallback = (entries: FallbackEntry[]) => req<{ ok: boolean; updated: number }>('PUT', '/api/fallback', entries)
export const reloadProviders = () => req<{ ok: boolean; providers: number }>('POST', '/api/reload')

export interface RequestRow {
  ID: number; Platform: string; ModelID: string; Status: string
  Input: number; Output: number; Latency: number; Error: string; CreatedAt: string
}
export const listLogs = (limit = 200) => req<{ requests: RequestRow[] }>('GET', `/api/logs?limit=${limit}`)

export interface AnalyticsDaily { date: string; requests: number; ok: number; fail: number; tokens: number }
export interface Analytics {
  days: number
  daily: AnalyticsDaily[]
  by_platform: { platform: string; requests: number; tokens: number; avg_latency_ms: number }[]
  top_models: { platform: string; model: string; requests: number; tokens: number }[]
  total: { requests: number; ok: number; fail: number; tokens: number }
}
export const analytics = (days: number) => req<Analytics>('GET', `/api/analytics?days=${days}`)

export interface SettingsOut {
  cache_enabled: boolean; cache_ttl_sec: number; unified_token: string
  counts: Record<string, number>; providers_live: number
  catalog_version?: string; catalog_public_key?: string; catalog_published?: boolean
}
export const getSettings = () => req<SettingsOut>('GET', '/api/settings')

export interface Profile { ID: number; Name: string; Emoji: string; Color: string; AutoSort: string; SortOrder: number; IsFavorite: boolean; ModelCount: number }
export interface ProfileModel { ModelDBID: number; Platform: string; ModelID: string; Priority: number; Enabled: boolean }
export const listProfiles = () => req<{ profiles: Profile[] }>('GET', '/api/profiles')
export const createProfile = (p: { name: string; emoji?: string; color?: string; sort_order?: number }) => req<{ id: number }>('POST', '/api/profiles', p)
export const deleteProfile = (id: number) => req<{ ok: boolean }>('DELETE', `/api/profiles/${id}`)
export const getProfileModels = (id: number) => req<{ models: ProfileModel[] }>('GET', `/api/profiles/${id}/models`)
export const setProfileModels = (id: number, modelIds: number[]) => req<{ ok: boolean; count: number }>('PUT', `/api/profiles/${id}/models`, { model_ids: modelIds })
export const putSettings = (b: { cache_enabled?: boolean; cache_ttl_sec?: number }) => req<{ ok: boolean }>('POST', '/api/settings', b)

export interface FusionConfig { mode: 'auto'|'explicit'; models: string[]; judge?: string; k: number; strategy: 'synthesize'|'best_of'; expose_panel: boolean }
export const getFusionConfig = () => req<{config: FusionConfig; maxK:number}>('GET','/api/settings/fusion')
export const saveFusionConfig = (config: FusionConfig) => req<{config: FusionConfig; maxK:number}>('PUT','/api/settings/fusion',{config})
export async function runFusion(prompt:string, config:FusionConfig) {
  const key=(await getUnifiedKey()).apiKey
  const r=await fetch('/v1/chat/completions',{method:'POST',headers:{'Content-Type':'application/json',Authorization:'Bearer '+key},body:JSON.stringify({model:'fusion',messages:[{role:'user',content:prompt}],fusion:config})})
  const text=await r.text(); const data=text?JSON.parse(text):null
  if(!r.ok) throw new Error(data?.error?.message||text)
  return data
}


// --- P6: dashboard parity ---
// Server-log stream: the dashboard polls /api/logs?mode=server with a sinceId
// cursor. The client keeps nextId and sends it back; a caught-up poll returns
// empty entries for the cost of one comparison.
export interface ServerLogEntry {
	id: number; ts: string; level: string
	source?: string; provider?: string; model?: string; event?: string; requestId?: string
	message: string
}
export interface ServerLogPage {
	entries: ServerLogEntry[]
	nextId: number
	counts: Record<string, number>
	dropped: number
	available: boolean
}
export const serverLogs = (sinceId: number, q?: { levels?: string[]; provider?: string; search?: string; limit?: number }) => {
	const p = new URLSearchParams({ mode: 'server', sinceId: String(sinceId) })
	if (q?.levels?.length) p.set('levels', q.levels.join(','))
	if (q?.provider) p.set('provider', q.provider)
	if (q?.search) p.set('q', q.search)
	if (q?.limit) p.set('limit', String(q.limit))
	return req<ServerLogPage>('GET', `/api/logs?${p.toString()}`)
}
export const clearServerLogs = () => req<{ ok: boolean }>('DELETE', '/api/logs')

// Range analytics: 24h/7d/30d/90d/all with by_status + by_key breakdowns.
export type AnalyticsRange = '24h' | '7d' | '30d' | '90d' | 'all'
export interface RangeAnalytics {
	range: string
	daily: AnalyticsDaily[]
	by_platform: { platform: string; requests: number; tokens: number; avg_latency_ms: number }[]
	top_models: { platform: string; model: string; requests: number; tokens: number }[]
	by_status: { status: string; requests: number; tokens: number }[]
	by_key: { key_id: number; platform: string; label: string; requests: number; tokens: number }[]
	total: { requests: number; ok: number; fail: number; tokens: number }
}
export const analyticsRange = (range: AnalyticsRange) => req<RangeAnalytics>('GET', `/api/analytics?range=${encodeURIComponent(range)}`)
export interface CatalogPlatform { platform: string; name: string; models: number; hasKey: boolean; configured: boolean; signupUrl: string }
export const getPlatforms = () => req<{ platforms: CatalogPlatform[] }>('GET', '/api/platforms')
