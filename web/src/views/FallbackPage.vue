<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import ModelsTabs from '../components/ModelsTabs.vue'
import { getFallback, saveFallback, type FallbackEntry } from '../api'
const { t } = useI18n()
const entries = ref<FallbackEntry[]>([])
const q = ref('')
const err = ref('')
const msg = ref('')
const busy = ref(false)
const open = ref<Set<string>>(new Set())

const filtered = computed(() => {
  const s = q.value.toLowerCase()
  return entries.value.filter(e => !s || e.model_id.toLowerCase().includes(s))
})
async function load() {
  err.value = ''
  try { entries.value = (await getFallback()).entries || [] } catch (e) { err.value = String(e) }
}
function toggleOpen(id: string) { const s = new Set(open.value); s.has(id) ? s.delete(id) : s.add(id); open.value = s }
function move(e: FallbackEntry, i: number, dir: number) {
  const j = i + dir
  if (j < 0 || j >= e.providers.length) return
  const a = [...e.providers]; [a[i], a[j]] = [a[j], a[i]]; e.providers = a
}
async function save() {
  busy.value = true; err.value = ''; msg.value = ''
  try { const r = await saveFallback(entries.value); msg.value = t('fallback.saved', { n: r.updated }); await load() }
  catch (e) { err.value = String(e) } finally { busy.value = false }
}
onMounted(load)
</script>
<template>
  <section class="page">
    <ModelsTabs />
    <div class="page-head">
      <div><h2>{{ t('fallback.title') }}</h2><p class="sub">{{ t('fallback.sub') }}</p></div>
      <div class="actions"><button :disabled="busy" @click="save">{{ t('fallback.save') }}</button></div>
    </div>
    <p v-if="err" class="err">{{ err }}</p>
    <p v-if="msg" class="ok">{{ msg }}</p>
    <div class="bar"><input v-model="q" :placeholder="t('fallback.filter')" /></div>

    <div class="card" v-for="e in filtered" :key="e.model_id">
      <div class="fb-head" @click="toggleOpen(e.model_id)">
        <code>{{ e.model_id }}</code>
        <span class="tag muted">{{ e.providers.length }} {{ t('fallback.providers') }}</span>
        <span class="spacer"></span>
        <span class="chev" :class="{ open: open.has(e.model_id) }">›</span>
      </div>
      <div v-show="open.has(e.model_id)" class="chain">
        <div class="row" v-for="(p, i) in e.providers" :key="p.id">
          <span class="ord">{{ i + 1 }}</span>
          <span class="pf">{{ p.platform }}</span>
          <span class="tag" :class="p.source">{{ p.source }}</span>
          <span class="spacer"></span>
          <button class="ghost sm" :disabled="i === 0" @click="move(e, i, -1)">↑</button>
          <button class="ghost sm" :disabled="i === e.providers.length - 1" @click="move(e, i, 1)">↓</button>
          <label class="chk"><input type="checkbox" v-model="p.enabled" /> {{ p.enabled ? t('models.enabled') : t('models.disabled') }}</label>
        </div>
      </div>
    </div>
    <p v-if="!filtered.length" class="muted">{{ t('fallback.empty') }}</p>
  </section>
</template>
<style scoped>
.fb-head { display: flex; align-items: center; gap: 12px; cursor: pointer; }
.fb-head .chev { transition: transform .15s; font-size: 20px; color: var(--muted); }
.fb-head .chev.open { transform: rotate(90deg); }
.chain { margin-top: 14px; display: flex; flex-direction: column; gap: 8px; border-top: 1px solid var(--border); padding-top: 12px; }
.chain .row { display: flex; align-items: center; gap: 10px; }
.ord { width: 22px; height: 22px; border-radius: 6px; background: var(--brand-dim); color: #fff; display: grid; place-items: center; font-size: 12px; font-weight: 700; }
.pf { font-weight: 600; min-width: 120px; }
.chk { margin-left: 8px; }
.chk input { width: auto; height: auto; }
</style>
