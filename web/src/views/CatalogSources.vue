<script setup lang="ts">
import { logout } from '../stores/auth'
import { useI18n } from 'vue-i18n'
import { onMounted, reactive, ref } from 'vue'
import {
  addSource, catalogOverview, catalogState, clearTombstone, clearToken, deleteSource, getToken, listSources,
  login, setToken, syncCatalog, updateSource, type CatalogOverview, type CatalogSource, type CatalogState, type SyncCounts,
} from '../api'
const { t } = useI18n()

const authed = ref(true)
function onLogin() { authed.value = true; refresh() }
const email = ref('')
const password = ref('')
const state = ref<CatalogState | null>(null)
const sources = ref<CatalogSource[]>([])
const overview = ref<CatalogOverview | null>(null)
const busy = ref(false)
const err = ref('')
const msg = ref('')
const counts = ref<SyncCounts | null>(null)

const blank = () => reactive({ id: 0, name: '', base_url: '', public_key: '', priority: 0, enabled: true })
const form = reactive(blank())

async function refresh() {
  err.value = ''
  try {
    const [s, ov] = await Promise.all([listSources(), catalogOverview()])
    sources.value = s.sources
    overview.value = ov
    state.value = await catalogState()
  } catch (e) { err.value = String(e) }
}
async function restore(t: { Kind: string; Platform: string; ModelID: string }) {
  busy.value = true; err.value = ''
  try { await clearTombstone(t); await syncCatalog(); await refresh(); msg.value = 'Tombstone cleared and resynced.' }
  catch (e) { err.value = String(e) } finally { busy.value = false }
}
const nameFor = (id: number) => id === 0 ? 'user / direct' : ((overview.value?.sources || []).find(s => s.ID === id)?.Name || `source #${id}`)

async function doLogin() {
  busy.value = true; err.value = ''
  try {
    const r = await login(email.value, password.value)
    setToken(r.token); authed.value = true
    await refresh()
  } catch (e) { err.value = String(e) } finally { busy.value = false }
}

async function save() {
  busy.value = true; err.value = ''; msg.value = ''
  try {
    const payload = { name: form.name, base_url: form.base_url, public_key: form.public_key, priority: form.priority, enabled: form.enabled ? 1 : 0 }
    if (form.id) await updateSource(form.id, payload)
    else await addSource(payload)
    msg.value = t('catalog.saved')
    Object.assign(form, blank())
    await refresh()
  } catch (e) { err.value = String(e) } finally { busy.value = false }
}

function edit(s: CatalogSource) {
  Object.assign(form, { id: s.ID, name: s.Name, base_url: s.BaseURL, public_key: s.PublicKey, priority: s.Priority, enabled: s.Enabled === 1 })
}

async function remove(id: number) {
  if (!confirm('Delete this source? Its catalog rows may be pruned on next sync.')) return
  busy.value = true; err.value = ''
  try { await deleteSource(id); await refresh() } catch (e) { err.value = String(e) } finally { busy.value = false }
}

async function sync() {
  busy.value = true; err.value = ''; msg.value = ''; counts.value = null
  try {
    const r = await syncCatalog()
    counts.value = r.counts ?? null
    msg.value = r.ok ? t('catalog.syncComplete') : `${t('catalog.syncFailed')} ${r.error}`
    await refresh()
  } catch (e) { err.value = String(e) } finally { busy.value = false }
}

async function copyPub() {
  if (state.value?.public_key) await navigator.clipboard.writeText(state.value.public_key)
}

onMounted(() => { if (authed.value) refresh() })
</script>

<template>
  <section class="page">
    <template v-if="authed">
    <h2>{{ t("catalog.title") }}</h2>
    <p class="muted">{{ t("catalog.summary") }}</p>

    
      <div class="bar">
        <button :disabled="busy" @click="sync">{{ t("catalog.syncNow") }}</button>
        <span class="muted">{{ t('catalog.version') }}: {{ state?.local_version || '—' }} · {{ t('catalog.published') }}: {{ state?.published ? t('catalog.yes') : t('catalog.no') }}</span>
        <button class="ghost" @click="copyPub">{{ t("catalog.copyPub") }}</button>
      </div>
      <p v-if="counts" class="counts">merged → +{{ counts.Inserted }} updated {{ counts.Updated }} removed {{ counts.Removed }} skipped-user {{ counts.SkippedUser }} quirks {{ counts.Quirks }}</p>
      <p v-if="msg" class="ok">{{ msg }}</p>
      <p v-if="err" class="err">{{ err }}</p>

      <div class="table-wrap"><table>
        <thead><tr><th>{{ t("catalog.colName") }}</th><th>{{ t("catalog.colBase") }}</th><th>{{ t("catalog.colPriority") }}</th><th>{{ t("catalog.colEnabled") }}</th><th>{{ t("catalog.colSync") }}</th><th>{{ t("catalog.colVer") }}</th><th>{{ t("catalog.colSigner") }}</th><th></th></tr></thead>
        <tbody>
          <tr v-for="s in sources" :key="s.ID">
            <td>{{ s.Name }}</td>
            <td><code>{{ s.BaseURL }}</code></td>
            <td>{{ s.Priority }}</td>
            <td>{{ s.Enabled ? '✓' : '✗' }}</td>
            <td>{{ s.LastSyncAt || t('catalog.never') }}<br /><span v-if="s.LastError" class="err">{{ s.LastError }}</span></td>
            <td>{{ s.LastVer || '—' }}</td>
            <td>{{ s.PublicKey ? t('catalog.pinned') : t('catalog.unsigned') }}</td>
            <td class="row-actions"><button class="ghost" @click="edit(s)">{{ t('catalog.edit') }}</button><button class="ghost" @click="remove(s.ID)">{{ t('catalog.del') }}</button></td>
          </tr>
          <tr v-if="!sources.length"><td colspan="8" class="muted">{{ t('catalog.empty') }}</td></tr>
        </tbody>
      </table></div>

      <div class="cols" v-if="overview">
        <div class="card">
          <h3>{{ t("catalog.merged") }}</h3>
          <p class="muted">{{ t("catalog.localVersion") }}: {{ overview.local_version || '—' }} · published /v1/latest: {{ overview.published ? t('catalog.yes') : t('catalog.no') }}</p>
          <div class="table-wrap"><table>
            <thead><tr><th>{{ t("catalog.colName") }}</th><th>{{ t("catalog.colModels") }}</th><th>{{ t("catalog.colMedia") }}</th><th>{{ t("catalog.colEmbed") }}</th></tr></thead>
            <tbody>
              <tr v-for="c in (overview.inventory || [])" :key="c.SourceID">
                <td>{{ nameFor(c.SourceID) }}</td><td>{{ c.Models }}</td><td>{{ c.Media }}</td><td>{{ c.Embeddings }}</td>
              </tr>
              <tr v-if="!(overview.inventory || []).length"><td colspan="4" class="muted">{{ t('catalog.emptyInventory') }}</td></tr>
            </tbody>
          </table></div>
        </div>
        <div class="card">
          <h3>{{ t('catalog.tombstones', { n: (overview.tombstones || []).length }) }}</h3>
          <p class="muted">{{ t('catalog.tombHint') }}</p>
          <div class="table-wrap"><table>
            <thead><tr><th>{{ t("catalog.colKind") }}</th><th>{{ t("catalog.colPlatform") }}</th><th>{{ t("catalog.colModel") }}</th><th></th></tr></thead>
            <tbody>
              <tr v-for="(tb, i) in (overview.tombstones || []).slice(0, 40)" :key="i">
                <td>{{ tb.Kind }}</td><td>{{ tb.Platform }}</td><td><code>{{ tb.ModelID }}</code></td>
                <td><button class="ghost" :disabled="busy" @click="restore(tb)">{{ t("catalog.restore") }}</button></td>
              </tr>
              <tr v-if="!(overview.tombstones || []).length"><td colspan="4" class="muted">none</td></tr>
            </tbody>
          </table></div>
        </div>
      </div>

      <div class="card">
        <h3>{{ form.id ? t('catalog.editTitle') : t('catalog.addTitle') }}</h3>
        <div class="grid">
          <label>{{ t("catalog.name") }}<input v-model="form.name" /></label>
          <label>{{ t("catalog.baseUrl") }}<input v-model="form.base_url" placeholder="http://host:port" /></label>
          <label>{{ t("catalog.priority") }}<input v-model.number="form.priority" type="number" /></label>
          <label class="chk"><input v-model="form.enabled" type="checkbox" /> {{ t("catalog.enabledLabel") }}</label>
          <label class="full">{{ t('catalog.pubKey') }}<textarea v-model="form.public_key" rows="3" spellcheck="false" /></label>
        </div>
        <div class="bar">
          <button :disabled="busy || !form.base_url" @click="save">{{ form.id ? t('catalog.edit') : t('catalog.add') }}</button>
          <button class="ghost" @click="Object.assign(form, blank())">{{ t("catalog.clear") }}</button>
          <button class="ghost" @click="logout()">{{ t("common.signOut") }}</button>
        </div>
      </div>
    </template>
  </section>
</template>

