<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { useI18n } from 'vue-i18n'
import ModelsTabs from '../components/ModelsTabs.vue'
import {
  delAdminModel, deleteMedia, getSettings, listAdminModels, listMedia,
  toggleAdminModel, toggleMedia,
} from '../api'
const { t } = useI18n()
const route = useRoute(); const router = useRouter()
const kind = computed(() => String(route.params.kind || 'chat'))
const id = computed(() => String(route.params.id || ''))
const rows = ref<any[]>([])
const token = ref(''); const showToken = ref(false)
const err = ref(''); const busy = ref(false)
const isChat = () => kind.value === 'chat'

async function load() {
  err.value = ''
  try {
    if (isChat()) { const { models } = await listAdminModels(); rows.value = models.filter(m => m.ModelID === id.value) }
    else { const { media } = await listMedia(kind.value); rows.value = media.filter(m => m.ModelID === id.value) }
    const s = await getSettings(); token.value = s.unified_token
  } catch (e) { err.value = String(e) }
}
async function act(fn: () => Promise<unknown>) {
  busy.value = true; err.value = ''
  try { await fn(); await load() } catch (e) { err.value = String(e) } finally { busy.value = false }
}
function toggle(r: any) { return act(() => isChat() ? toggleAdminModel(r.ID, !r.Enabled) : toggleMedia(r.ID, !r.Enabled)) }
function remove(r: any) { return act(() => isChat() ? delAdminModel(r.ID) : deleteMedia(r.ID)) }
const base = () => (typeof window !== 'undefined' ? window.location.origin + '/v1' : '/v1')
const curl = computed(() =>
`curl ${base()}/chat/completions \\
  -H "Authorization: Bearer ${showToken.value ? token.value : '<GATEWAY_KEY>'}" \\
  -H "Content-Type: application/json" \\
  -d '{"model":"${id.value}","messages":[{"role":"user","content":"Hello"}]}'`)
function copyCurl(){ navigator.clipboard.writeText(curl.value) }
onMounted(load)
</script>
<template>
  <section class="page">
    <ModelsTabs />
    <div class="page-head">
      <div>
        <button class="back ghost sm" @click="router.back()">← {{ t('models.tabs.' + kind) }}</button>
        <h2><code>{{ id }}</code></h2>
        <p class="sub">{{ rows.length }} {{ t('models.providersHeading') }}</p>
      </div>
    </div>
    <p v-if="err" class="err">{{ err }}</p>

    <div class="table-wrap" v-if="rows.length">
      <table>
        <thead><tr><th>{{ t('models.colSource') }}</th><th>{{ t('models.colPlatform') }}</th><th v-if="isChat()">{{ t('models.colCtx') }}</th><th v-if="isChat()">{{ t('models.colCaps') }}</th><th v-else>{{ t('models.colMeta') }}</th><th>{{ t('models.colStatus') }}</th><th></th></tr></thead>
        <tbody>
          <tr v-for="r in rows" :key="r.ID">
            <td><span class="tag" :class="r.Source">{{ r.Source }}</span></td>
            <td>{{ r.Platform }}</td>
            <td v-if="isChat()">{{ r.ContextWindow || '—' }}</td>
            <td v-if="isChat()">
              <span v-if="r.Vision" class="cap cyan">{{ t('models.vision') }}</span>
              <span v-if="r.Tools" class="cap violet">{{ t('models.tools') }}</span>
            </td>
            <td v-else class="muted">{{ r.QuotaLabel || r.Priority }}</td>
            <td><span class="tag" :class="r.Enabled ? 'ok' : 'off'">{{ r.Enabled ? t('models.enabled') : t('models.disabled') }}</span></td>
            <td class="row-actions">
              <button class="ghost sm" @click="toggle(r)">{{ r.Enabled ? t('models.disable') : t('models.enable') }}</button>
              <button class="danger sm" @click="remove(r)">{{ t('models.del') }}</button>
            </td>
          </tr>
        </tbody>
      </table>
    </div>
    <div class="card" v-else><p class="muted">{{ t('models.noProviders') }}</p></div>

    <div class="card">
      <div class="row" style="justify-content:space-between">
        <h3 style="margin:0">{{ t('models.curlTitle') }}</h3>
        <div class="row">
          <button class="ghost sm" @click="showToken = !showToken">{{ showToken ? t('settings.hide') : t('settings.reveal') }}</button>
          <button class="sm" @click="copyCurl">{{ t('common.copy') }}</button>
        </div>
      </div>
      <pre class="codeblock">{{ curl }}</pre>
    </div>
  </section>
</template>
<style scoped>
.back { background: transparent; color: var(--muted); border: 0; margin-bottom: 6px; }
.cap { display: inline-block; padding: 1px 8px; border-radius: 999px; font-size: 11.5px; font-weight: 600; margin-right: 4px; }
.cap.cyan { background: rgba(34,211,238,.14); color: #22d3ee; }
.cap.violet { background: rgba(167,139,250,.16); color: #a78bfa; }
.codeblock { background: var(--bg); border: 1px solid var(--border); border-radius: 10px; padding: 14px; overflow-x: auto; font-family: ui-monospace, Menlo, monospace; font-size: 12.5px; color: #c9d5e3; white-space: pre; margin: 12px 0 0; }
</style>
