<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { getQuotaSignals, type QuotaSignal, type KeyRateStats } from '../api'

// Per-platform aggregated live rate stats (summed across keys).
function aggRate(stats: KeyRateStats[] | undefined) {
  if (!stats || !stats.length) return null
  const s = { rpm: 0, rpd: 0, tpm: 0, tpd: 0 }
  for (const k of stats) { s.rpm += k.rpm; s.rpd += k.rpd; s.tpm += k.tpm; s.tpd += k.tpd }
  return s
}

const { t } = useI18n()
const signals = ref<QuotaSignal[]>([])
const loading = ref(true)
const err = ref('')
const q = ref('')

async function load() {
  loading.value = true; err.value = ''
  try { signals.value = (await getQuotaSignals()).signals } catch (e) { err.value = String(e) } finally { loading.value = false }
}
onMounted(load)

const totals = computed(() => ({
  platforms: signals.value.length,
  keys: signals.value.reduce((a, s) => a + s.keys, 0),
  healthy: signals.value.reduce((a, s) => a + s.healthy, 0),
  invalid: signals.value.reduce((a, s) => a + s.invalid, 0),
  overCap: signals.value.reduce((a, s) => a + s.overCap, 0),
  benched: signals.value.filter(s => s.benched).length,
}))
const visible = computed(() => {
  const term = q.value.trim().toLowerCase()
  return signals.value.filter(s => !term || s.platform.toLowerCase().includes(term))
})
</script>

<template>
  <section class="page">
    <div class="page-head">
      <div><h2>{{ t('signals.title') }}</h2><p class="sub">{{ t('signals.description') }}</p></div>
      <button class="ghost" @click="load">{{ t('common.refresh') }}</button>
    </div>
    <p v-if="err" class="err">{{ err }}</p>
    <div class="kpis">
      <div class="kpi"><b>{{ totals.platforms }}</b><span>{{ t('signals.platforms') }}</span></div>
      <div class="kpi"><b>{{ totals.keys }}</b><span>{{ t('signals.keys') }}</span></div>
      <div class="kpi ok"><b>{{ totals.healthy }}</b><span>{{ t('signals.healthy') }}</span></div>
      <div class="kpi bad"><b>{{ totals.invalid }}</b><span>{{ t('signals.invalid') }}</span></div>
      <div class="kpi"><b>{{ totals.overCap }}</b><span>{{ t('signals.overCap') }}</span></div>
      <div class="kpi"><b>{{ totals.benched }}</b><span>{{ t('signals.benched') }}</span></div>
    </div>
    <div class="bar"><input v-model="q" :placeholder="t('signals.search')" /></div>
    <div class="table-wrap">
      <table>
        <thead><tr>
          <th>{{ t('signals.colPlatform') }}</th><th>{{ t('signals.colKeys') }}</th>
          <th>{{ t('signals.colHealth') }}</th><th>{{ t('signals.colCap') }}</th><th>{{ t('signals.colCooldown') }}</th>
          <th>{{ t('signals.colRate') }}</th>
        </tr></thead>
        <tbody>
          <tr v-for="s in visible" :key="s.platform">
            <td><b>{{ s.platform }}</b></td>
            <td>{{ s.keys }}</td>
            <td>
              <span class="tag ok">{{ s.healthy }}</span>
              <span v-if="s.invalid" class="tag bad">{{ s.invalid }}</span>
              <span v-if="s.unknown" class="tag off">{{ s.unknown }}</span>
            </td>
            <td><span v-if="s.overCap" class="tag bad">{{ t('signals.overCapOn') }}</span><span v-else class="muted">{{ t('signals.none') }}</span></td>
            <td><span v-if="s.benched" class="tag bad">{{ t('signals.benchedOn', { s: s.cooldownSeconds.toFixed(0) }) }}</span><span v-else class="muted">{{ t('signals.available') }}</span></td>
            <td>
              <template v-if="aggRate(s.rateStats)">
                <span class="tag">{{ aggRate(s.rateStats)!.rpm }} RPM</span>
                <span class="tag">{{ aggRate(s.rateStats)!.tpm.toLocaleString() }} TPM</span>
              </template>
              <span v-else class="muted">{{ t('signals.none') }}</span>
            </td>
          </tr>
          <tr v-if="!visible.length"><td colspan="6" class="empty">{{ t('signals.noData') }}</td></tr>
        </tbody>
      </table>
    </div>
  </section>
</template>
