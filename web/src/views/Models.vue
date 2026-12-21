<script setup lang="ts">
import { logout } from '../stores/auth'
import { useI18n } from 'vue-i18n'
import { computed, onMounted, ref } from 'vue'
import {
  addAdminModel, clearToken, delAdminModel, getToken, listAdminModels, login,
  setToken, toggleAdminModel, type AdminModel,
} from '../api'
const { t } = useI18n()

const authed = ref(true)
function onLogin() { authed.value = true; load() }
const email = ref('')
const password = ref('')
const models = ref<AdminModel[]>([])
const err = ref('')
const busy = ref(false)
const q = ref('')
const srcFilter = ref('')
const nm = { platform: '', model_id: '', display_name: '' }
const form = ref({ ...nm })

const platforms = computed(() => [...new Set(models.value.map(m => m.Platform))].sort())
const filtered = computed(() => {
  const s = q.value.toLowerCase()
  return models.value.filter(m =>
    (!srcFilter.value || m.Source === srcFilter.value) &&
    (!s || m.Platform.toLowerCase().includes(s) || m.ModelID.toLowerCase().includes(s)))
})

async function load() {
  try { models.value = (await listAdminModels()).models || [] } catch (e) { err.value = String(e) }
}
async function doLogin() {
  busy.value = true; err.value = ''
  try { const r = await login(email.value, password.value); setToken(r.token); authed.value = true; await load() }
  catch (e) { err.value = String(e) } finally { busy.value = false }
}
async function act(fn: () => Promise<unknown>) {
  busy.value = true; err.value = ''
  try { await fn(); await load() } catch (e) { err.value = String(e) } finally { busy.value = false }
}
function add() {
  const { platform, model_id, display_name } = form.value
  if (!platform || !model_id) return
  act(async () => { await addAdminModel({ platform, model_id, display_name: display_name || model_id }); form.value = { ...nm } })
}
onMounted(() => { if (authed.value) load() })
</script>

<template>
  <section class="page">
    <template v-if="authed">
    <h2>{{ t("models.title") }}</h2>
    <p class="muted">{{ t('models.summary', { total: models.length, shown: filtered.length }) }}</p>

    
      <p v-if="err" class="err">{{ err }}</p>
      <div class="bar">
        <input v-model="q" :placeholder="t('models.filter')" />
        <select v-model="srcFilter">
          <option value="">{{ t("models.allSources") }}</option>
          <option value="catalog">{{ t("models.srcCatalog") }}</option>
          <option value="user">{{ t("models.srcUser") }}</option>
        </select>
        <button class="ghost" @click="load">{{ t("common.refresh") }}</button>
        <button class="ghost" @click="logout()">{{ t("common.signOut") }}</button>
      </div>

      <div class="table-wrap"><table>
        <thead><tr><th>{{ t("models.colSource") }}</th><th>{{ t("models.colPlatform") }}</th><th>{{ t("models.colModel") }}</th><th class="num">{{ t("models.colCtx") }}</th><th>{{ t("models.colStatus") }}</th><th></th></tr></thead>
        <tbody>
          <tr v-for="m in filtered" :key="m.ID">
            <td><span class="tag" :class="m.Source">{{ m.Source }}</span></td>
            <td>{{ m.Platform }}</td>
            <td><code class="truncate" :title="m.ModelID">{{ m.ModelID }}</code></td>
            <td>{{ m.ContextWindow || '—' }}</td>
            <td><span :class="m.Enabled ? 'ok' : 'off'">{{ m.Enabled ? t('models.enabled') : t('models.disabled') }}</span></td>
            <td class="row-actions">
              <button class="ghost" @click="act(() => toggleAdminModel(m.ID, !m.Enabled))">{{ m.Enabled ? t('models.disable') : t('models.enable') }}</button>
              <button class="ghost" @click="act(() => delAdminModel(m.ID))">×</button>
            </td>
          </tr>
          <tr v-if="!filtered.length"><td colspan="6" class="muted">{{ t("models.empty") }}</td></tr>
        </tbody>
      </table></div>

      <div class="card">
        <h3>{{ t("models.addTitle") }}</h3>
        <div class="add">
          <input v-model="form.platform" :placeholder="t('models.platform')" />
          <input v-model="form.model_id" :placeholder="t('models.modelId')" />
          <input v-model="form.display_name" :placeholder="t('models.displayName')" />
          <button :disabled="busy || !form.platform || !form.model_id" @click="add">{{ t("models.addBtn") }}</button>
        </div>
        <p class="muted">{{ t('models.note') }}</p>
      </div>
    </template>
  </section>
</template>

