<script setup lang="ts">
import { computed, onMounted, reactive, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { getFallback, getFusionConfig, runFusion, saveFusionConfig, type FusionConfig } from '../api'

const { t } = useI18n()
const loading = ref(true)
const saving = ref(false)
const running = ref(false)
const err = ref('')
const ok = ref('')
const entries = ref<{ model_id: string; providers: { platform: string; enabled: boolean }[] }[]>([])
const config = reactive<FusionConfig>({ mode: 'auto', models: [], judge: '', k: 4, strategy: 'synthesize', expose_panel: false })
const query = ref('')
const provider = ref('')
const prompt = ref('')
const result = ref<any>(null)

const models = computed(() => entries.value.filter(e => e.providers.some(p => p.enabled)).map(e => {
  const platforms = [...new Set(e.providers.filter(p => p.enabled).map(p => p.platform))]
  return { id: e.model_id, platforms }
}))
const providers = computed(() => [...new Set(models.value.flatMap(m => m.platforms))].sort())
const visible = computed(() => {
  const q = query.value.trim().toLowerCase()
  return models.value.filter(m => (!q || m.id.toLowerCase().includes(q)) && (!provider.value || m.platforms.includes(provider.value)))
})
const selectedCount = computed(() => config.models.length)

async function load() {
  loading.value = true; err.value = ''
  try {
    const [c, f] = await Promise.all([getFusionConfig(), getFallback()])
    Object.assign(config, c.config)
    entries.value = f.entries
  } catch (e) { err.value = String(e) } finally { loading.value = false }
}
onMounted(load)

function toggleModel(id: string) {
  const i = config.models.indexOf(id)
  if (i >= 0) config.models.splice(i, 1)
  else if (config.models.length < 8) config.models.push(id)
}
async function save() {
  saving.value = true; err.value = ''; ok.value = ''
  try {
    const r = await saveFusionConfig(JSON.parse(JSON.stringify(config)))
    Object.assign(config, r.config); ok.value = t('fusion.saved')
  } catch (e) { err.value = String(e) } finally { saving.value = false }
}
async function run() {
  if (!prompt.value.trim()) return
  running.value = true; err.value = ''; result.value = null
  try { result.value = await runFusion(prompt.value.trim(), JSON.parse(JSON.stringify(config))) }
  catch (e) { err.value = String(e) } finally { running.value = false }
}
</script>

<template>
  <section class="page fusion-page">
    <div class="page-head">
      <div><h2>{{ t('fusion.title') }}</h2><p class="sub">{{ t('fusion.description') }}</p></div>
      <button class="primary" :disabled="saving || loading" @click="save">{{ saving ? t('keys.saving') : t('fusion.save') }}</button>
    </div>
    <p v-if="err" class="err">{{ err }}</p><p v-if="ok" class="ok">{{ ok }}</p>
    <p v-if="loading" class="muted">{{ t('keys.loading') }}</p>
    <template v-else>
      <div class="fusion-grid">
        <div class="card">
          <h3>{{ t('fusion.panelSource') }}</h3>
          <div class="mode-grid">
            <button v-for="m in (['auto','explicit'] as const)" :key="m" class="mode" :class="{ on: config.mode === m }" @click="config.mode = m">
              <b>{{ t('fusion.mode.' + m) }}</b><span>{{ t('fusion.mode.' + m + 'Help') }}</span>
            </button>
          </div>
          <label class="field">{{ t('fusion.k') }} <input v-model.number="config.k" type="number" min="1" max="8" /></label>
          <p class="hint">{{ t('fusion.kHelp') }}</p>
        </div>
        <div class="card">
          <h3>{{ t('fusion.strategy') }}</h3>
          <div class="mode-grid">
            <button class="mode" :class="{ on: config.strategy === 'synthesize' }" @click="config.strategy = 'synthesize'"><b>{{ t('fusion.synthesize') }}</b><span>{{ t('fusion.synthesizeHelp') }}</span></button>
            <button class="mode" :class="{ on: config.strategy === 'best_of' }" @click="config.strategy = 'best_of'"><b>{{ t('fusion.bestOf') }}</b><span>{{ t('fusion.bestOfHelp') }}</span></button>
          </div>
          <label class="field">{{ t('fusion.judge') }}
            <select v-model="config.judge"><option value="">{{ t('fusion.autoJudge') }}</option><option v-for="m in models" :key="m.id" :value="m.id">{{ m.id }}</option></select>
          </label>
          <label class="check"><input v-model="config.expose_panel" type="checkbox" /> {{ t('fusion.exposePanel') }}</label>
        </div>
      </div>

      <div v-if="config.mode === 'explicit'" class="card">
        <div class="card-head"><h3 style="margin:0">{{ t('fusion.panelModels') }}</h3><span class="badge">{{ selectedCount }}/8</span></div>
        <div class="bar"><input v-model="query" :placeholder="t('fusion.search')" /><select v-model="provider"><option value="">{{ t('fusion.allProviders') }}</option><option v-for="p in providers" :key="p" :value="p">{{ p }}</option></select></div>
        <div class="model-picker">
          <button v-for="m in visible" :key="m.id" class="model-opt" :class="{ on: config.models.includes(m.id) }" @click="toggleModel(m.id)">
            <span class="check">{{ config.models.includes(m.id) ? '✓' : '' }}</span><span><b>{{ m.id }}</b><small>{{ m.platforms.join(' · ') }}</small></span>
          </button>
          <p v-if="!visible.length" class="muted">{{ t('fusion.noModels') }}</p>
        </div>
      </div>

      <div class="card playground">
        <h3>{{ t('fusion.test') }}</h3>
        <textarea v-model="prompt" rows="4" :placeholder="t('fusion.promptPh')"></textarea>
        <div class="bar"><button class="primary" :disabled="running || !prompt.trim()" @click="run">{{ running ? t('fusion.running') : t('fusion.run') }}</button></div>
        <div v-if="result" class="result">
          <div class="answer">{{ result.choices?.[0]?.message?.content || '（空响应）' }}</div>
          <div v-if="result.x_fusion" class="trace">
            <b>{{ t('fusion.trace') }}</b>
            <p>judge: {{ result.x_fusion.judge || '—' }} · synthesized: {{ result.x_fusion.synthesized }}</p>
            <div v-for="(a,i) in result.x_fusion.panel" :key="i" class="trace-row"><span class="tag" :class="a.status==='ok'?'ok':'bad'">{{ a.status }}</span><b>{{ a.platform }}/{{ a.model }}</b><span>{{ a.error || '' }}</span></div>
          </div>
        </div>
      </div>
    </template>
  </section>
</template>

<style scoped>
.fusion-grid { display: grid; grid-template-columns: 1fr 1fr; gap: 16px; }
@media (max-width: 900px) { .fusion-grid { grid-template-columns: 1fr; } }
.mode-grid { display: grid; grid-template-columns: 1fr 1fr; gap: 10px; margin: 12px 0 18px; }
.mode { text-align: left; padding: 12px; border: 1px solid var(--border); border-radius: 12px; background: var(--panel); color: var(--text); cursor: pointer; }
.mode.on { border-color: var(--brand); background: rgba(83,58,253,.08); }
.mode b, .mode span { display: block; }.mode span { color: var(--muted); font-size: 12px; margin-top: 4px; }
.field { display: flex; flex-direction: column; gap: 6px; margin: 10px 0; color: var(--muted); font-size: 13px; }
.field input, .field select { width: 100%; }.hint { color: var(--muted); font-size: 12px; }
.check { display: flex; gap: 8px; align-items: center; margin-top: 12px; color: var(--muted); }.check input { width: auto; }
.model-picker { max-height: 360px; overflow: auto; display: grid; grid-template-columns: repeat(auto-fill,minmax(260px,1fr)); gap: 8px; }
.model-opt { display: flex; gap: 10px; text-align: left; align-items: center; padding: 9px; border: 1px solid var(--border); border-radius: 10px; background: var(--panel); color: var(--text); cursor: pointer; }
.model-opt.on { border-color: var(--brand); background: rgba(83,58,253,.08); }.model-opt b, .model-opt small { display: block; }.model-opt small { color: var(--muted); }
.model-opt .check { width: 18px; height: 18px; border: 1px solid var(--border-2); border-radius: 4px; align-items: center; justify-content: center; margin: 0; color: var(--brand); }
.playground textarea { width: 100%; resize: vertical; background: var(--bg-2); color: var(--text); border: 1px solid var(--border-2); border-radius: 10px; padding: 12px; font: inherit; }
.answer { white-space: pre-wrap; line-height: 1.7; padding: 16px; background: var(--bg-2); border-radius: 10px; }
.trace { margin-top: 14px; padding-top: 12px; border-top: 1px solid var(--border); }.trace-row { display: flex; gap: 10px; align-items: center; padding: 5px 0; font-size: 12px; }
</style>
