<script setup lang="ts">
import {
  computed, onMounted, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import {
  addAdminModel, addMedia, deleteMedia, listAdminModels, listEmbeddings, listMedia,
  retireModel, unretireModel,
  toggleAdminModel, toggleEmbedding, toggleMedia, delAdminModel,
  type AdminModel, type MediaAdminRow, type EmbedAdminRow,
} from '../api'
const props = defineProps<{ kind: string }>() // chat|image|video|audio|search|decision|embeddings
const { t } = useI18n()

type Row = { ID: number; Platform: string; ModelID: string; DisplayName: string; Enabled: boolean; Source: string; Retired: boolean; extra?: string }
const rows = ref<Row[]>([])
const q = ref('')
const src = ref('all')
const err = ref('')
const busy = ref(false)
const form = ref({ platform: '', model_id: '', display_name: '' })

const isEmbed = () => props.kind === 'embeddings'
const isChat = () => props.kind === 'chat'

// source options present in the current set (always offer all + seen values)
const sourceOptions = computed(() => {
  const set = new Set<string>()
  rows.value.forEach(r => r.Source && set.add(r.Source))
  return ['all', ...Array.from(set).sort()]
})

const filtered = computed(() => {
  const s = q.value.toLowerCase()
  return rows.value.filter(r =>
    (!s || r.Platform.toLowerCase().includes(s) || r.ModelID.toLowerCase().includes(s)) &&
    (src.value === 'all' || r.Source === src.value))
})

async function load() {
  err.value = ''
  try {
    if (isChat()) {
      const { models } = await listAdminModels()
      rows.value = (models || []).map((m: AdminModel) => ({ ID: m.ID, Platform: m.Platform, ModelID: m.ModelID, DisplayName: m.DisplayName, Enabled: m.Enabled, Source: m.Source, Retired: !!m.Retired, extra: m.ContextWindow ? String(m.ContextWindow) : '' }))
    } else if (isEmbed()) {
      const { embeddings } = await listEmbeddings()
      rows.value = (embeddings || []).map((e: EmbedAdminRow) => ({ ID: e.ID, Platform: e.Platform, ModelID: e.ModelID, DisplayName: e.DisplayName, Enabled: e.Enabled, Source: e.Source, Retired: false, extra: `${e.Dimensions}d` }))
    } else {
      const { media } = await listMedia(props.kind)
      rows.value = (media || []).map((m: MediaAdminRow) => ({ ID: m.ID, Platform: m.Platform, ModelID: m.ModelID, DisplayName: m.DisplayName, Enabled: m.Enabled, Source: m.Source, Retired: false, extra: m.QuotaLabel }))
    }
  } catch (e) { err.value = String(e) }
}
async function act(fn: () => Promise<unknown>) {
  busy.value = true; err.value = ''
  try { await fn(); await load() } catch (e) { err.value = String(e) } finally { busy.value = false }
}
function doRetire(r: Row) {
  if (!confirm(t('models.retireConfirm', { m: r.ModelID }))) return
  act(async () => { await retireModel(r.ID, 'manual'); await load() })
}
function doUnretire(r: Row) {
  act(async () => { await unretireModel(r.ID); await load() })
}
function toggle(r: Row) {
  if (isChat()) return act(() => toggleAdminModel(r.ID, !r.Enabled))
  if (isEmbed()) return act(() => toggleEmbedding(r.ID, !r.Enabled))
  return act(() => toggleMedia(r.ID, !r.Enabled))
}
function remove(r: Row) {
  if (isChat()) return act(() => delAdminModel(r.ID))
  if (isEmbed()) return
  return act(() => deleteMedia(r.ID))
}
function add() {
  const { platform, model_id, display_name } = form.value
  if (!platform || !model_id) return
  act(async () => {
    if (isChat()) await addAdminModel({ platform, model_id, display_name: display_name || model_id })
    else if (!isEmbed()) await addMedia({ platform, model_id, display_name: display_name || model_id, modality: props.kind })
    form.value = { platform: '', model_id: '', display_name: '' }
  })
}
const canAdd = () => !isEmbed()
const canDelete = () => !isEmbed()
const title = computed(() => t('models.tabs.' + props.kind))
onMounted(load)
</script>

<template>
  <section class="page">
    <div class="page-head">
      <div>
        <h2>{{ title }}</h2>
        <p class="sub">{{ rows.length }} {{ t('models.items') }} · {{ filtered.length }} {{ t('models.shown') }}</p>
      </div>
    </div>
    <p v-if="err" class="err">{{ err }}</p>
    <div class="bar">
      <input v-model="q" :placeholder="t('models.filter')" />
      <div class="segmented" v-if="sourceOptions.length > 2">
        <button v-for="o in sourceOptions" :key="o" :class="['seg', src === o && 'active']" @click="src = o">
          {{ o === 'all' ? t('models.srcAll') : o }}
        </button>
      </div>
      <button class="ghost" @click="load">{{ t('common.refresh') }}</button>
      <RouterLink v-if="isChat()" class="btn ghost" to="/models/chat/fallback">{{ t('fallback.title') }}</RouterLink>
    </div>
    <div class="table-wrap">
      <table>
        <thead><tr><th>{{ t('models.colSource') }}</th><th>{{ t('models.colPlatform') }}</th><th>{{ t('models.colModel') }}</th><th v-if="isEmbed()||kind!=='chat'">{{ t('models.colMeta') }}</th><th>{{ t('models.colStatus') }}</th><th></th></tr></thead>
        <tbody>
          <tr v-for="r in filtered" :key="r.ID">
            <td><span class="tag" :class="r.Source">{{ r.Source }}</span></td>
            <td>{{ r.Platform }}</td>
            <td><RouterLink class="mlink" :to="`/models/${kind}/${encodeURIComponent(r.ModelID)}`"><code class="truncate" :title="r.ModelID">{{ r.ModelID }}</code></RouterLink></td>
            <td v-if="isEmbed()||kind!=='chat'" class="muted">{{ r.extra }}</td>
            <td><span v-if="r.Retired" class="tag retired">{{ t('models.retired') }}</span><span v-else class="tag" :class="r.Enabled ? 'ok' : 'off'">{{ r.Enabled ? t('models.enabled') : t('models.disabled') }}</span></td>
            <td class="row-actions">
              <button class="ghost sm" @click="toggle(r)">{{ r.Enabled ? t('models.disable') : t('models.enable') }}</button>
              <button v-if="isChat() && !r.Retired" class="ghost sm" @click="doRetire(r)">{{ t('models.retireBtn') }}</button>
              <button v-if="isChat() && r.Retired" class="ghost sm" @click="doUnretire(r)">{{ t('models.unretireBtn') }}</button>
              <button v-if="canDelete()" class="danger sm" @click="remove(r)">{{ t('models.del') }}</button>
            </td>
          </tr>
          <tr v-if="!filtered.length"><td colspan="6" class="empty">{{ t('models.empty') }}</td></tr>
        </tbody>
      </table>
    </div>
    <div class="card" v-if="canAdd()">
      <h3>{{ t('models.addTitle') }}</h3>
      <div class="add">
        <input v-model="form.platform" :placeholder="t('models.platform')" />
        <input v-model="form.model_id" :placeholder="t('models.modelId')" />
        <input v-model="form.display_name" :placeholder="t('models.displayName')" />
        <button :disabled="busy || !form.platform || !form.model_id" @click="add">{{ t('models.addBtn') }}</button>
      </div>
    </div>
  </section>
</template>
