<script setup lang="ts">
import { logout } from '../stores/auth'
import { useI18n } from 'vue-i18n'
import { onMounted, reactive, ref } from 'vue'
import {
  addAdminModel, addProvider, clearToken, delAdminModel, delProvider,
  getToken, listAdminModels, listProviders, login, reloadProviders, setToken,
  stats as fetchStats, toggleAdminModel,  toggleProvider,
  type AdminModel, type ApiKey, type Provider, type Stats,
} from '../api'
const { t } = useI18n()

const authed = ref(true)
function onLogin() { authed.value = true; refresh() }
const email = ref('')
const password = ref('')
const err = ref('')
const busy = ref(false)

const providers = ref<Provider[]>([])
const models = ref<AdminModel[]>([])
const s = ref<Stats | null>(null)

const np = reactive({ platform: '', base_url: '', timeout_ms: 30000 })
const nm = reactive({ platform: '', model_id: '', display_name: '' })

async function refresh() {
  err.value = ''
  try {
    const [pr, md, st] = await Promise.all([listProviders(), listAdminModels(), fetchStats()])
    providers.value = pr.providers || []
    models.value = md.models || []
    s.value = st
  } catch (e) { err.value = String(e) }
}
async function doLogin() {
  busy.value = true; err.value = ''
  try { const r = await login(email.value, password.value); setToken(r.token); authed.value = true; await refresh() }
  catch (e) { err.value = String(e) } finally { busy.value = false }
}
async function run(fn: () => Promise<unknown>) {
  busy.value = true; err.value = ''
  try { await fn(); await reloadProviders(); await refresh() } catch (e) { err.value = String(e) } finally { busy.value = false }
}
const addP = () => run(() => addProvider({ ...np }))
const addM = () => run(() => addAdminModel({ ...nm }))
const del = (fn: () => Promise<unknown>) => run(fn)
const tog = (id: number, en: boolean) => run(() => toggleProvider(id, en))
const togM = (id: number, en: boolean) => run(() => toggleAdminModel(id, en))

const metricsPreview = ref('')
async function previewMetrics() {
  err.value = ''
  try {
    const r = await fetch('/metrics')
    if (!r.ok) { err.value = t('ops.metricsUnavailable'); return }
    metricsPreview.value = await r.text()
  } catch (e) { err.value = String(e) }
}
async function copyMetrics() {
  try { await navigator.clipboard.writeText('curl ' + location.origin + '/metrics') } catch { /* ignore */ }
}

onMounted(() => { if (authed.value) refresh() })
</script>

<template>
  <section class="page">
    <template v-if="authed">
    <h2>{{ t("ops.title") }}</h2>
    <p class="muted">{{ t("ops.summary") }}</p>

    
      <p v-if="err" class="err">{{ err }}</p>
      <div class="kpis" v-if="s">
        <div class="kpi"><b>{{ s.providers_live }}</b><span>{{ t("ops.providersLive") }}</span></div>
        <div class="kpi"><b>{{ s.requests_total }}</b><span>{{ t("ops.requests") }}</span></div>
        <div class="kpi ok"><b>{{ s.requests_ok }}</b><span>{{ t("ops.ok") }}</span></div>
        <div class="kpi bad"><b>{{ s.requests_fail }}</b><span>{{ t("ops.fail") }}</span></div>
        <div class="kpi"><b>{{ (s.tokens_input + s.tokens_output).toLocaleString() }}</b><span>{{ t("ops.tokens") }}</span></div>
      </div>

      <div class="cols">
        <div class="card">
          <h3>{{ t("ops.providers") }}</h3>
          <div class="table-wrap"><table>
            <tr v-for="p in providers" :key="p.ID">
              <td>{{ p.Platform }}</td><td><code>{{ p.BaseURL }}</code></td>
              <td><button class="ghost" @click="tog(p.ID, p.Enabled !== 1)">{{ p.Enabled ? t('ops.on') : t('ops.off') }}</button></td>
              <td><button class="danger sm" @click="del(() => delProvider(p.ID))">删除</button></td>
            </tr>
            <tr v-if="!providers.length"><td colspan="4" class="muted">{{ t("ops.none") }}</td></tr>
          </table></div>
          <div class="add">
            <input v-model="np.platform" :placeholder="t('ops.platform')" />
            <input v-model="np.base_url" :placeholder="t('ops.baseOptional')" />
            <button :disabled="busy || !np.platform" @click="addP">{{ t("ops.add") }}</button>
          </div>
        </div>

      </div>

      <div class="card">
        <h3>{{ t("ops.metrics") }}</h3>
        <p class="muted">{{ t("ops.metricsDesc") }}</p>
        <div class="add">
          <code class="muted">GET /metrics</code>
          <button class="ghost" @click="copyMetrics">{{ t("ops.metricsCopy") }}</button>
          <button class="ghost" :disabled="busy" @click="previewMetrics">{{ t("ops.metricsPreview") }}</button>
        </div>
        <pre v-if="metricsPreview" class="metrics-preview">{{ metricsPreview }}</pre>
      </div>

      <div class="card">
        <h3>{{ t("ops.models") }} <span class="muted">({{ models.length }})</span></h3>
        <div class="table-wrap"><table>
          <thead><tr><th>{{ t("ops.colSource") }}</th><th>{{ t("ops.colPlatform") }}</th><th>{{ t("ops.colModel") }}</th><th>{{ t("ops.colCtx") }}</th><th></th></tr></thead>
          <tbody>
            <tr v-for="m in models" :key="m.ID">
              <td><span class="tag" :class="m.Source">{{ m.Source }}</span></td>
              <td>{{ m.Platform }}</td><td><code>{{ m.ModelID }}</code></td><td>{{ m.ContextWindow || '—' }}</td>
              <td class="row-actions">
                <button class="ghost" @click="togM(m.ID, !m.Enabled)">{{ m.Enabled ? t('ops.disable') : t('ops.enable') }}</button>
                <button class="danger sm" @click="del(() => delAdminModel(m.ID))">删除</button>
              </td>
            </tr>
            <tr v-if="!models.length"><td colspan="5" class="muted">none {{ t('ops.emptyCatalog') }}</td></tr>
          </tbody>
        </table></div>
        <div class="add">
          <input v-model="nm.platform" :placeholder="t('ops.platform')" />
          <input v-model="nm.model_id" placeholder="model_id" />
          <input v-model="nm.display_name" :placeholder="t('ops.modelName')" />
          <button :disabled="busy || !nm.platform || !nm.model_id" @click="addM">Add user model</button>
        </div>
      </div>

      <div class="bar"><button class="ghost" @click="logout()">{{ t("common.signOut") }}</button></div>
    </template>
  </section>
</template>

