<script setup lang="ts">
import { computed, onMounted, reactive, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import {
  addKey, addProvider, checkAllKeys, delKey, delProvider, discoverModels, getUnifiedKey,
  listKeys, listProviders, registerDiscovered, regenerateUnifiedKey, revealKey, updateKey, exportKeys, importKeys, checkinKey, getPlatforms, type CatalogPlatform,
  type ApiKey, type DiscoveredModel, type Provider,
} from '../api'

const { t } = useI18n()
const keys = ref<ApiKey[]>([])
const providers = ref<Provider[]>([])
const loading = ref(true)
const err = ref('')
const ok = ref('')
const checking = ref(false)

// unified gateway key
const unified = ref('')
const showKey = ref(false)
const regenerating = ref(false)

// export / import
const expOpen = ref(false)
const expFormat = ref('json')
const expHealthy = ref(false)
const expPassword = ref('')
const exporting = ref(false)
const impOpen = ref(false)
const impPreview = ref<{ platform: string; key: string; label: string }[]>([])
const importing = ref(false)
const fileInput = ref<HTMLInputElement | null>(null)

// master-detail selection
const selected = ref('')
const revealed = reactive<Record<number, string>>({})

// add / edit key dialog
type KeyMode = { kind: 'add' } | { kind: 'edit'; key: ApiKey } | null
const dialog = ref<KeyMode>(null)
const kform = reactive({ platform: '', key: '', label: '', baseUrl: '', reqCap: 0, tokCap: 0, proxy: '' })
const notice = ref('')
const saving = ref(false)

// add vendor dialog
const vendorOpen = ref(false)
const vform = reactive({ platform: '', name: '', base_url: '', timeout_ms: 60000 })
const platforms = ref<CatalogPlatform[]>([])
const platformQuery = ref('')
const customMode = ref(false)
const filteredPlatforms = computed(() => {
  const q = platformQuery.value.trim().toLowerCase()
  return platforms.value.filter(p => !q || p.platform.toLowerCase().includes(q) || p.name.toLowerCase().includes(q))
})
const selectedSignup = computed(() => platforms.value.find(p => p.platform === vform.platform)?.signupUrl || '')
const vendorSignup = computed(() => platforms.value.find(p => p.platform === selected.value)?.signupUrl || '')

// discovery dialog
const discOpen = ref(false)
const discModels = ref<DiscoveredModel[]>([])
const discPicked = ref<Set<string>>(new Set())
const discLoading = ref(false)
const discBusy = ref(false)
const discErr = ref('')

const platformName = (p: string) => providers.value.find(x => x.Platform === p)?.Name || p

async function load() {
  loading.value = true; err.value = ''
  try {
    const [k, p] = await Promise.all([listKeys(), listProviders()])
    keys.value = k.keys
    providers.value = p.providers
    if (!selected.value || !vendorList.value.some(v => v.platform === selected.value)) {
      selected.value = vendorList.value[0]?.platform || ''
    }
  } catch (e) { err.value = String(e) } finally { loading.value = false }
}
async function loadKey() { try { unified.value = (await getUnifiedKey()).apiKey } catch { /* ignore */ } }
async function loadPlatforms() { try { platforms.value = (await getPlatforms()).platforms } catch { /* ignore */ } }
onMounted(() => { load(); loadKey(); loadPlatforms() })

// vendors = every platform that has a provider or at least one key
const vendorList = computed(() => {
  const set = new Set<string>()
  providers.value.forEach(p => set.add(p.Platform))
  keys.value.forEach(k => set.add(k.platform))
  return Array.from(set).sort().map(platform => {
    const ks = keys.value.filter(k => k.platform === platform)
    const healthy = ks.filter(k => k.status === 'healthy').length
    const issue = ks.filter(k => k.status && k.status !== 'healthy' && k.status !== 'unknown').length
    const dot = ks.length === 0 ? 'none' : issue > 0 ? 'bad' : healthy > 0 ? 'ok' : 'warn'
    return { platform, name: platformName(platform), count: ks.length, healthy, issue, dot }
  })
})

const selectedKeys = computed(() => keys.value.filter(k => k.platform === selected.value))
function openExport() { expOpen.value = true; expPassword.value = ''; exporting.value = false }
async function doExport() {
  exporting.value = true; err.value = ''
  try {
    const text = await exportKeys(expFormat.value, expHealthy.value, expPassword.value)
    const blob = new Blob([text], { type: 'text/plain' })
    const url = URL.createObjectURL(blob)
    const a = document.createElement('a'); a.href = url; a.download = 'keys.' + expFormat.value; a.click()
    URL.revokeObjectURL(url)
    expOpen.value = false
    ok.value = t('keys.exportDone'); setTimeout(() => ok.value = '', 1500)
  } catch (e) { err.value = String(e) } finally { exporting.value = false }
}
function splitCsvLine(line: string): string[] {
  const out: string[] = []; let cur = ''; let q = false
  for (let i = 0; i < line.length; i++) {
    const ch = line[i]
    if (q) { if (ch === '"' && line[i + 1] === '"') { cur += '"'; i++ } else if (ch === '"') { q = false } else cur += ch }
    else if (ch === '"') q = true
    else if (ch === ',') { out.push(cur); cur = '' }
    else cur += ch
  }
  out.push(cur); return out
}
function parseKeys(text: string, name: string) {
  const ext = (name.split('.').pop() || '').toLowerCase()
  const out: { platform: string; key: string; label: string }[] = []
  const trimmed = text.trim()
  try {
    if (ext === 'json' || trimmed.startsWith('{') || trimmed.startsWith('[')) {
      const o = JSON.parse(trimmed); const arr = Array.isArray(o) ? o : (o.keys || [])
      arr.forEach((k: any) => out.push({ platform: k.platform || '', key: k.key || '', label: k.label || '' }))
    } else if (ext === 'csv') {
      const lines = trimmed.split(/\r?\n/); const start = /^platform,/.test(lines[0] || '') ? 1 : 0
      for (let i = start; i < lines.length; i++) { const c = splitCsvLine(lines[i]); if (c.length >= 3) out.push({ platform: c[0], label: c[1], key: c.slice(2).join(',') }) }
    } else {
      trimmed.split(/\r?\n/).forEach(l => { const s = l.trim(); if (!s || s.startsWith('#')) return; const eq = s.indexOf('='); if (eq < 0) return; const key = s.slice(0, eq); const val = s.slice(eq + 1).split(' #')[0].trim(); const plat = key.replace(/^GOFREE_/i, '').replace(/_\d+$/, '').toLowerCase(); out.push({ platform: plat, key: val, label: '' }) })
    }
  } catch { err.value = t('keys.importParseError') }
  return out.filter(x => x.platform && x.key)
}
function openImport() { impOpen.value = true; impPreview.value = [] }
function onFile(ev: Event) {
  const f = (ev.target as HTMLInputElement).files?.[0]; if (!f) return
  const rd = new FileReader()
  rd.onload = () => { impPreview.value = parseKeys(String(rd.result || ''), f.name) }
  rd.readAsText(f)
}
async function doImport() {
  importing.value = true; err.value = ''
  try {
    const r = await importKeys(impPreview.value)
    ok.value = t('keys.importDone', { n: r.imported, s: r.skipped })
    await load(); impOpen.value = false; impPreview.value = []
    setTimeout(() => ok.value = '', 2000)
  } catch (e) { err.value = String(e) } finally { importing.value = false }
}

const statusOf = (k: ApiKey) => k.status || 'unknown'
const isIssue = (k: ApiKey) => { const s = statusOf(k); return s !== 'healthy' && s !== 'unknown' }

async function checkAll() {
  checking.value = true; err.value = ''
  try { await checkAllKeys(); await load() } catch (e) { err.value = String(e) } finally { checking.value = false }
}

// ---- key add/edit ----
function openAddKey() {
  if (!selected.value) { err.value = t('keys.pickVendorFirst'); return }
  notice.value = ''
  Object.assign(kform, { platform: selected.value, key: '', label: '', baseUrl: '', reqCap: 0, tokCap: 0, proxy: '' })
  dialog.value = { kind: 'add' }
}
function openEditKey(k: ApiKey) {
  notice.value = ''
  Object.assign(kform, { platform: k.platform, key: '', label: k.label || '', baseUrl: k.baseUrl || '', reqCap: k.monthlyRequestCap || 0, tokCap: k.monthlyTokenCap || 0, proxy: '' })
  dialog.value = { kind: 'edit', key: k }
}
async function saveKey() {
  saving.value = true; err.value = ''
  try {
    if (dialog.value?.kind === 'add') {
      const r = await addKey({
        platform: kform.platform, key: kform.key, label: kform.label || undefined,
        baseUrl: kform.baseUrl || undefined, monthlyRequestCap: kform.reqCap || undefined, monthlyTokenCap: kform.tokCap || undefined, proxy: kform.proxy || undefined,
      })
      if (r.notice) notice.value = r.notice
      selected.value = kform.platform
    } else if (dialog.value?.kind === 'edit') {
      const b: any = { label: kform.label, monthlyRequestCap: kform.reqCap, monthlyTokenCap: kform.tokCap }
      if (kform.key) b.key = kform.key
      if (kform.proxy) b.proxy = kform.proxy
      await updateKey(dialog.value.key.id, b)
    }
    await load()
    if (!notice.value) dialog.value = null
  } catch (e) { err.value = String(e) } finally { saving.value = false }
}
async function checkin(k: ApiKey) { err.value = ''; try { const r = await checkinKey(k.id); ok.value = t('keys.checkinDone', { s: r.status }); await load(); setTimeout(() => ok.value = '', 1800) } catch (e) { err.value = String(e) } }
async function togK(k: ApiKey) { await updateKey(k.id, { enabled: k.enabled === 1 ? 0 : 1 }); await load() }
async function delK(k: ApiKey) { if (!confirm(t('keys.confirmDelete'))) return; await delKey(k.id); await load() }

// ---- vendor add ----
async function openAddVendor() {
  Object.assign(vform, { platform: '', name: '', base_url: '', timeout_ms: 60000 })
  platformQuery.value = ''; customMode.value = false
  vendorOpen.value = true
  await loadPlatforms()
}
function pickPlatform(p: CatalogPlatform) { vform.platform = p.platform; if (!vform.name) vform.name = p.name }
async function saveVendor() {
  saving.value = true; err.value = ''
  try {
    await addProvider({ platform: vform.platform.trim(), name: vform.name || undefined, base_url: vform.base_url || undefined, timeout_ms: vform.timeout_ms || undefined })
    vendorOpen.value = false
    await load()
    selected.value = vform.platform.trim()
  } catch (e) { err.value = String(e) } finally { saving.value = false }
}
async function delVendor(platform: string) {
  const pv = providers.value.find(p => p.Platform === platform)
  if (!pv) { err.value = t('keys.noProviderRow'); return }
  if (!confirm(t('keys.confirmDelVendor', { p: platform }))) return
  await delProvider(pv.ID); await load()
}

// ---- discovery ----
async function openDiscover() {
  if (!selected.value) { err.value = t('keys.pickVendorFirst'); return }
  discOpen.value = true; discModels.value = []; discPicked.value = new Set(); discErr.value = ''
  await runDiscover()
}
async function runDiscover() {
  discLoading.value = true; discErr.value = ''
  try {
    const r = await discoverModels(selected.value)
    if (r.error) discErr.value = r.error
    discModels.value = r.models || []
    discPicked.value = new Set(discModels.value.filter(m => m.kind === 'chat').map(m => m.id))
  } catch (e) { discErr.value = String(e) } finally { discLoading.value = false }
}
function togglePick(id: string) { const s = new Set(discPicked.value); if (s.has(id)) s.delete(id); else s.add(id); discPicked.value = s }
async function registerPicked() {
  discBusy.value = true; discErr.value = ''
  try {
    const models = discModels.value.filter(m => discPicked.value.has(m.id)).map(m => ({ model: m.id, kind: m.kind }))
    const r = await registerDiscovered(selected.value, models)
    ok.value = t('keys.discoverAdded', { added: r.added, skipped: r.skipped })
    await load(); discOpen.value = false
  } catch (e) { discErr.value = String(e) } finally { discBusy.value = false }
}

function fallbackCopy(text: string): boolean {
  try {
    const ta = document.createElement('textarea')
    ta.value = text; ta.style.position = 'fixed'; ta.style.opacity = '0'
    document.body.appendChild(ta); ta.focus(); ta.select()
    const done = document.execCommand('copy'); ta.remove(); return done
  } catch { return false }
}
async function copyText(text: string): Promise<boolean> {
  try { if (navigator.clipboard && window.isSecureContext) { await navigator.clipboard.writeText(text); return true } } catch { /* fall through */ }
  return fallbackCopy(text)
}
async function copy(text: string) { ok.value = (await copyText(text)) ? t('keys.copied') : t('keys.copyFailed'); setTimeout(() => ok.value = '', 1500) }
async function toggleReveal(k: ApiKey) {
  if (revealed[k.id] !== undefined) { delete revealed[k.id]; return }
  err.value = ''
  try { revealed[k.id] = (await revealKey(k.id)).key } catch (e) { err.value = String(e) }
}
async function copyKey(k: ApiKey) { err.value = ''; try { const r = await revealKey(k.id); ok.value = (await copyText(r.key)) ? t('keys.copiedKey') : t('keys.copyFailed'); setTimeout(() => ok.value = '', 1500) } catch (e) { err.value = String(e) } }
async function regen() { if (!confirm(t('keys.confirmRegen'))) return; regenerating.value = true; try { unified.value = (await regenerateUnifiedKey()).apiKey; showKey.value = true } finally { regenerating.value = false } }
function pct(u: number, cap: number) { if (!cap || cap <= 0) return 0; return Math.min(100, Math.round((u / cap) * 100)) }
</script>

<template>
  <div class="page">
    <div class="page-head">
      <div>
        <h2>{{ t('keys.title') }}</h2>
        <p class="muted">{{ t('keys.subtitle') }}</p>
      </div>
      <div class="row-gap">
        <button class="ghost" :disabled="checking" @click="checkAll">{{ checking ? t('keys.checking') : t('keys.checkAll') }}</button>
        <button class="ghost" @click="openImport">{{ t('keys.import') }}</button>
        <button class="ghost" @click="openExport">{{ t('keys.export') }}</button>
        <button class="ghost" @click="openAddVendor">{{ t('keys.addVendor') }}</button>
        <button class="primary" @click="openAddKey">{{ t('keys.addKey') }}</button>
      </div>
    </div>
    <p v-if="err" class="bad">{{ err }}</p>
    <p v-if="ok" class="okmsg">{{ ok }}</p>

    <div class="card unified">
      <div>
        <h3 style="margin:0 0 4px">{{ t('keys.gatewayKey') }}</h3>
        <div class="mono key-line"><span>{{ showKey ? unified : (unified ? '••••••••••••••••' : '—') }}</span></div>
      </div>
      <div class="row-gap">
        <button class="ghost sm" @click="showKey = !showKey">{{ showKey ? t('keys.hide') : t('keys.show') }}</button>
        <button class="ghost sm" @click="copy(unified)">{{ t('keys.copy') }}</button>
        <button class="ghost sm" :disabled="regenerating" @click="regen">{{ t('keys.regenerate') }}</button>
      </div>
    </div>

    <div class="md">
      <!-- master: vendor list -->
      <aside class="card vendors">
        <div class="vhead"><span>{{ t('keys.vendors') }}</span><span class="badge">{{ vendorList.length }}</span></div>
        <div v-if="loading" class="muted">{{ t('keys.loading') }}</div>
        <div v-else-if="!vendorList.length" class="muted small">{{ t('keys.noVendor') }}</div>
        <button v-for="v in vendorList" :key="v.platform" class="vendor" :class="{ on: v.platform === selected }" @click="selected = v.platform">
          <span class="dot" :class="v.dot"></span>
          <span class="vname">{{ v.name }}</span>
          <span class="vcount">{{ v.count }}</span>
        </button>
      </aside>

      <!-- detail: selected vendor's keys -->
      <section class="mdetail">
        <div v-if="!selected" class="card empty-state muted">{{ t('keys.noVendor') }}</div>
        <div v-else class="card">
          <div class="dhead">
            <h3 style="margin:0">{{ platformName(selected) }} <span class="muted small">({{ selected }})</span></h3>
            <div class="row-gap">
              <button class="ghost sm" @click="openDiscover">{{ t('keys.discover') }}</button>
              <button class="ghost sm" @click="delVendor(selected)">{{ t('keys.delVendor') }}</button>
              <button class="primary sm" @click="openAddKey">{{ t('keys.anotherKey') }}</button>
            </div>
          </div>
          <div class="table-wrap">
            <table>
              <thead><tr>
                <th>{{ t('keys.colLabel') }}</th><th>{{ t('keys.colKey') }}</th><th>{{ t('keys.colHealth') }}</th>
                <th>{{ t('keys.colUsage') }}</th><th class="ta-r">{{ t('keys.colActions') }}</th>
              </tr></thead>
              <tbody>
                <tr v-for="k in selectedKeys" :key="k.id">
                  <td>
                    <div class="klabel">{{ k.label || t('keys.unlabeled') }}</div>
                    <div v-if="k.baseUrl" class="mono small muted">{{ k.baseUrl }}</div>
                  </td>
                  <td><span v-if="revealed[k.id] !== undefined" class="mono selectable" :title="t('keys.clickToHide')" @click="toggleReveal(k)">{{ revealed[k.id] }}</span><span v-else class="mono">{{ k.maskedKey }}</span></td>
                  <td><span class="tag" :class="k.enabled !== 1 ? 'off' : statusOf(k) === 'healthy' ? 'ok' : isIssue(k) ? 'bad' : ''">{{ statusOf(k) }}</span></td>
                  <td>
                    <div v-if="k.monthlyRequestCap > 0 || k.monthlyTokenCap > 0" class="caps">
                      <div v-if="k.monthlyRequestCap > 0" class="cap">
                        <span class="muted small">{{ t('keys.reqCap') }} {{ k.monthlyUsage.requests }}/{{ k.monthlyRequestCap }}</span>
                        <div class="bar"><i :class="{ warn: pct(k.monthlyUsage.requests, k.monthlyRequestCap) >= 80, bad: pct(k.monthlyUsage.requests, k.monthlyRequestCap) >= 100 }" :style="{ width: pct(k.monthlyUsage.requests, k.monthlyRequestCap) + '%' }"></i></div>
                      </div>
                      <div v-if="k.monthlyTokenCap > 0" class="cap">
                        <span class="muted small">{{ t('keys.tokenCap') }} {{ k.monthlyUsage.tokens }}/{{ k.monthlyTokenCap }}</span>
                        <div class="bar"><i :class="{ warn: pct(k.monthlyUsage.tokens, k.monthlyTokenCap) >= 80, bad: pct(k.monthlyUsage.tokens, k.monthlyTokenCap) >= 100 }" :style="{ width: pct(k.monthlyUsage.tokens, k.monthlyTokenCap) + '%' }"></i></div>
                      </div>
                    </div>
                    <span v-else class="muted small">{{ k.monthlyUsage.requests }} {{ t('keys.reqCap') }} · {{ k.monthlyUsage.tokens }} {{ t('keys.tokenCap') }}</span>
                  </td>
                  <td class="ta-r">
                    <button class="ghost sm" @click="toggleReveal(k)">{{ revealed[k.id] !== undefined ? t('keys.hide') : t('keys.show') }}</button>
                    <button class="ghost sm" @click="copyKey(k)">{{ t('keys.copy') }}</button>
                    <button class="ghost sm" @click="checkin(k)">{{ t('keys.checkin') }}</button>
                    <button class="ghost sm" @click="togK(k)">{{ k.enabled === 1 ? t('keys.disable') : t('keys.enable') }}</button>
                    <button class="ghost sm" @click="openEditKey(k)">{{ t('keys.edit') }}</button>
                    <button class="danger sm" @click="delK(k)">{{ t('keys.delete') }}</button>
                  </td>
                </tr>
                <tr v-if="!selectedKeys.length"><td colspan="5" class="empty">
                  <div class="empty-inner">
                    <p>{{ t('keys.noKeysForVendor') }}</p>
                    <div class="row-gap" style="justify-content:center">
                      <button class="primary sm" @click="openAddKey()">{{ t('keys.addKey') }}</button>
                      <a v-if="vendorSignup" class="btn ghost sm" :href="vendorSignup" target="_blank" rel="noopener noreferrer">{{ t('keys.gotoSignup') }} ↗</a>
                    </div>
                  </div>
                </td></tr>
              </tbody>
            </table>
          </div>
        </div>
      </section>
    </div>

    <!-- export dialog -->
    <div v-if="expOpen" class="overlay" @click.self="expOpen = false">
      <div class="modal card">
        <h3>{{ t('keys.export') }}</h3>
        <label>{{ t('keys.format') }}
          <select v-model="expFormat"><option value="json">JSON</option><option value="env">ENV</option><option value="csv">CSV</option></select>
        </label>
        <label class="chk"><input v-model="expHealthy" type="checkbox" /> {{ t('keys.healthyOnly') }}</label>
        <label>{{ t('keys.reauthPassword') }}<input v-model="expPassword" type="password" autocomplete="new-password" :placeholder="t('keys.reauthHint')" /></label>
        <div class="modal-foot">
          <button class="ghost" @click="expOpen = false">{{ t('keys.cancel') }}</button>
          <button class="primary" :disabled="exporting || !expPassword" @click="doExport">{{ exporting ? t('keys.saving') : t('keys.exportDownload') }}</button>
        </div>
      </div>
    </div>

    <!-- import dialog -->
    <div v-if="impOpen" class="overlay" @click.self="impOpen = false">
      <div class="modal card">
        <h3>{{ t('keys.import') }}</h3>
        <input ref="fileInput" type="file" accept=".json,.env,.csv,text/plain" style="display:none" @change="onFile" />
        <button class="ghost" @click="fileInput?.click()">{{ t('keys.chooseFile') }}</button>
        <p v-if="impPreview.length" class="muted small">{{ t('keys.importParsed', { n: impPreview.length }) }}</p>
        <div v-if="impPreview.length" class="imp-list">
          <div v-for="(it, i) in impPreview.slice(0, 50)" :key="i" class="imp-row"><span class="mono">{{ it.platform }}</span><span class="muted">{{ it.label }}</span><span class="mono">{{ it.key.slice(0, 6) }}…{{ it.key.slice(-4) }}</span></div>
        </div>
        <div class="modal-foot">
          <button class="ghost" @click="impOpen = false">{{ t('keys.cancel') }}</button>
          <button class="primary" :disabled="importing || !impPreview.length" @click="doImport">{{ importing ? t('keys.saving') : t('keys.importGo', { n: impPreview.length }) }}</button>
        </div>
      </div>
    </div>

    <!-- key dialog -->
    <div v-if="dialog" class="overlay" @click.self="dialog = null">
      <div class="modal card">
        <h3>{{ dialog.kind === 'add' ? t('keys.addKey') : t('keys.editKey') }}</h3>
        <label>{{ t('keys.platform') }}
          <input v-if="dialog.kind === 'add'" v-model="kform.platform" :placeholder="t('keys.platformPh')" />
          <span v-else>{{ platformName(kform.platform) }}</span>
        </label>
        <label>{{ t('keys.secret') }}<input v-model="kform.key" type="password" :placeholder="dialog.kind === 'edit' ? t('keys.leaveBlankKeep') : t('keys.pasteKey')" autocomplete="off" /></label>
        <label>{{ t('keys.label') }}<input v-model="kform.label" :placeholder="t('keys.optional')" /></label>
        <label>{{ t('keys.baseUrl') }}<input v-model="kform.baseUrl" placeholder="https://… (optional)" /></label>
        <label>{{ t('keys.proxy') }}<input v-model="kform.proxy" type="text" autocomplete="off" :placeholder="dialog.kind === 'edit' ? t('keys.proxyKeepHint') : 'http://user:pass@host:port (optional)'" /></label>
        <div class="row-gap">
          <label class="grow">{{ t('keys.reqCap') }}<input v-model.number="kform.reqCap" type="number" min="0" /></label>
          <label class="grow">{{ t('keys.tokenCap') }}<input v-model.number="kform.tokCap" type="number" min="0" /></label>
        </div>
        <p v-if="notice" class="warn-text">{{ notice }}</p>
        <div class="modal-foot">
          <button class="ghost" @click="dialog = null">{{ t('keys.cancel') }}</button>
          <button class="primary" :disabled="saving || (dialog.kind === 'add' && (!kform.platform || !kform.key))" @click="saveKey">{{ saving ? t('keys.saving') : t('keys.save') }}</button>
        </div>
      </div>
    </div>

    <!-- vendor dialog -->
    <div v-if="vendorOpen" class="overlay" @click.self="vendorOpen = false">
      <div class="modal card">
        <h3>{{ t('keys.addVendor') }}</h3>
        <template v-if="!customMode">
          <input v-model="platformQuery" :placeholder="t('keys.pickPlatformPh')" class="pf-search" />
          <div class="pf-list">
            <button v-for="p in filteredPlatforms" :key="p.platform" class="pf-item" :class="{ on: vform.platform === p.platform }" @click="pickPlatform(p)">
              <span class="pf-name">{{ p.name }} <small class="muted">{{ p.platform }}</small></span>
              <span class="pf-meta">
                <span class="badge">{{ p.models }}</span>
                <span v-if="p.hasKey" class="tag ok">{{ t('keys.hasKey') }}</span>
                <span v-if="p.signupUrl" class="pf-signup" @click.stop="copy(p.signupUrl)">{{ t('keys.getSignup') }} ↗</span>
              </span>
            </button>
            <p v-if="!filteredPlatforms.length" class="muted small">{{ t('keys.noPlatformMatch') }}</p>
          </div>
          <button class="linklike" @click="customMode = true">{{ t('keys.customPlatform') }}</button>
        </template>
        <label>{{ t('keys.platform') }} *<input v-model="vform.platform" :readonly="!customMode" :placeholder="customMode ? t('keys.platformPh') : ''" autocomplete="off" /></label>
        <p v-if="selectedSignup" class="signup-hint">
          {{ t('keys.signupHint', { p: vform.platform }) }}
          <a :href="selectedSignup" target="_blank" rel="noopener noreferrer">{{ selectedSignup }}</a>
          <button class="linklike" @click="copy(selectedSignup)">{{ t('keys.copy') }}</button>
        </p>
        <label>{{ t('keys.vendorName') }}<input v-model="vform.name" :placeholder="t('keys.optional')" /></label>
        <label>{{ t('keys.baseUrl') }}<input v-model="vform.base_url" placeholder="https://api.example.com/v1" /></label>
        <label>{{ t('keys.timeoutMs') }}<input v-model.number="vform.timeout_ms" type="number" min="1000" /></label>
        <div class="modal-foot">
          <button class="ghost" @click="vendorOpen = false">{{ t('keys.cancel') }}</button>
          <button class="primary" :disabled="saving || !vform.platform.trim()" @click="saveVendor">{{ saving ? t('keys.saving') : t('keys.save') }}</button>
        </div>
      </div>
    </div>

    <!-- discover dialog -->
    <div v-if="discOpen" class="overlay" @click.self="discOpen = false">
      <div class="modal card">
        <div class="disc-head"><h3 style="margin:0">{{ t('keys.discoverTitle') }} — {{ platformName(selected) }}</h3>
          <button class="ghost sm" :disabled="discLoading" @click="runDiscover">{{ t('keys.redo') }}</button></div>
        <p class="muted disc-hint">{{ t('keys.discoverHint') }}</p>
        <div v-if="discLoading" class="muted">{{ t('keys.discovering') }}</div>
        <p v-else-if="discErr" class="warn-text">{{ discErr }}</p>
        <p v-else-if="discModels.length === 0" class="muted">{{ t('keys.discoverEmpty') }}</p>
        <div v-else class="disc-list">
          <label v-for="m in discModels" :key="m.id" class="disc-item">
            <input type="checkbox" :checked="discPicked.has(m.id)" @change="togglePick(m.id)" />
            <span class="mono">{{ m.id }}</span><span class="kbadge" :class="m.kind">{{ m.kind }}</span>
          </label>
        </div>
        <div class="modal-foot">
          <span class="muted">{{ t('keys.selected') }} {{ discPicked.size }}/{{ discModels.length }}</span>
          <button class="ghost" @click="discOpen = false">{{ t('keys.cancel') }}</button>
          <button class="primary" :disabled="discBusy || discPicked.size === 0" @click="registerPicked">{{ discBusy ? t('keys.saving') : t('keys.addSelected') }}</button>
        </div>
      </div>
    </div>
  </div>
</template>

<style scoped>
.page-head { display: flex; justify-content: space-between; align-items: flex-start; gap: 16px; margin-bottom: 18px; flex-wrap: wrap; }
.row-gap { display: flex; gap: 8px; align-items: center; flex-wrap: wrap; }
.unified { display: flex; justify-content: space-between; align-items: center; gap: 16px; flex-wrap: wrap; margin-bottom: 14px; }
.key-line { font-size: 14px; }
.md { display: grid; grid-template-columns: 260px 1fr; gap: 16px; align-items: start; }
@media (max-width: 900px) { .md { grid-template-columns: 1fr; } }
.vendors { padding: 12px; position: sticky; top: 12px; }
.vhead { display: flex; align-items: center; justify-content: space-between; font-weight: 600; padding: 4px 8px 10px; }
.badge { background: var(--surface-2); color: var(--muted); border-radius: 999px; padding: 1px 8px; font-size: 12px; }
.vendor { display: flex; align-items: center; gap: 10px; width: 100%; text-align: left; padding: 9px 10px; border-radius: 8px; border: 0; background: transparent; color: var(--text); cursor: pointer; }
.vendor:hover { background: var(--surface-2); }
.vendor.on { background: rgba(99, 91, 255, .20); }
.vname { flex: 1; font-weight: 550; }
.vcount { color: var(--muted); font-size: 12px; }
.dot { width: 9px; height: 9px; border-radius: 50%; flex: none; background: var(--muted); }
.dot.ok { background: var(--ok); } .dot.bad { background: var(--bad); } .dot.warn { background: var(--warn); } .dot.none { background: var(--border); }
.mdetail { min-width: 0; }
.dhead { display: flex; justify-content: space-between; align-items: center; gap: 12px; margin-bottom: 12px; flex-wrap: wrap; }
.empty-state { text-align: center; padding: 40px; }
.klabel { font-weight: 550; }
.small { font-size: 12px; }
.ta-r { text-align: right; }
.caps { display: flex; flex-direction: column; gap: 6px; min-width: 150px; }
.cap .bar { height: 6px; background: var(--surface-2); border-radius: 999px; margin-top: 3px; overflow: hidden; }
.bar i { display: block; height: 100%; background: var(--ok); }
.bar i.warn { background: var(--warn); } .bar i.bad { background: var(--bad); }
.overlay { position: fixed; inset: 0; background: rgba(0,0,0,.55); display: flex; align-items: center; justify-content: center; z-index: 50; padding: 20px; }
.modal { max-width: 480px; width: 100%; display: flex; flex-direction: column; gap: 12px; }
.modal label { display: flex; flex-direction: column; gap: 4px; font-size: 13px; color: var(--muted); }
.modal label.chk { flex-direction: row; align-items: center; gap: 8px; }
.modal button.primary:disabled { background: #c7c9d9; opacity: 1; }
.modal input { padding: 8px 10px; border-radius: 8px; border: 1px solid var(--border); background: var(--surface-2); color: var(--text); }
.modal-foot { display: flex; justify-content: flex-end; gap: 8px; margin-top: 4px; align-items: center; }
.warn-text { color: var(--warn); font-size: 13px; }
.okmsg { color: var(--ok); } .mono { font-family: ui-monospace, monospace; }
.selectable { user-select: all; cursor: pointer; color: var(--brand); }
.disc-head { display: flex; justify-content: space-between; align-items: center; gap: 12px; }
.disc-hint { font-size: 12px; margin: 0; }
.disc-list { max-height: 46vh; overflow: auto; display: flex; flex-direction: column; gap: 4px; }
.disc-item { flex-direction: row !important; align-items: center; gap: 8px; padding: 4px 6px; border-radius: 6px; cursor: pointer; }
.disc-item:hover { background: var(--surface-2); }
.kbadge { margin-left: auto; font-size: 11px; padding: 1px 8px; border-radius: 999px; background: var(--surface-2); color: var(--muted); }
.kbadge.chat { color: var(--ok); } .kbadge.embedding { color: var(--accent); } .kbadge.audio { color: var(--warn); }
.pf-search { margin-bottom: 8px; }
.pf-list { max-height: 42vh; overflow: auto; display: flex; flex-direction: column; gap: 4px; margin-bottom: 8px; border: 1px solid var(--border); border-radius: 8px; padding: 4px; }
.pf-item { display: flex; justify-content: space-between; align-items: center; gap: 10px; width: 100%; text-align: left; padding: 8px 10px; border: 0; border-radius: 6px; background: transparent; color: var(--text); cursor: pointer; }
.pf-item:hover { background: var(--surface-2); }
.pf-item.on { background: rgba(99,91,255,.14); }
.pf-name b, .pf-name { font-weight: 550; }
.pf-meta { display: flex; gap: 8px; align-items: center; }
.pf-signup { color: var(--brand); font-size: 12px; cursor: pointer; }
.linklike { background: none; border: 0; color: var(--brand); cursor: pointer; padding: 4px 0; height: auto; }
.signup-hint { font-size: 12.5px; color: var(--muted); display: flex; gap: 6px; align-items: center; flex-wrap: wrap; }
.signup-hint a { color: var(--brand); word-break: break-all; }
.empty-inner { display: flex; flex-direction: column; gap: 10px; align-items: center; padding: 8px 0; }
.btn.ghost.sm { display: inline-flex; align-items: center; height: 30px; padding: 5px 13px; border: 1px solid var(--border-2); border-radius: 9999px; color: var(--text); text-decoration: none; font-size: 12.5px; }
</style>
