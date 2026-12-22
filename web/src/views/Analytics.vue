<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import { computed, onMounted, ref } from 'vue'
import { analyticsRange, type AnalyticsRange, type RangeAnalytics } from '../api'
import { logout } from '../stores/auth'
const { t } = useI18n()

const range = ref<AnalyticsRange>('7d')
const a = ref<RangeAnalytics | null>(null)
const err = ref('')
const RANGES: { v: AnalyticsRange; k: string }[] = [
	{ v: '24h', k: 'range24h' }, { v: '7d', k: 'range7d' }, { v: '30d', k: 'range30d' },
	{ v: '90d', k: 'range90d' }, { v: 'all', k: 'rangeAll' },
]

const maxReq = computed(() => Math.max(1, ...(a.value?.daily.map(d => d.requests) || [1])))
function pct(n: number, d: number) { return d > 0 ? Math.round((n / d) * 100) : 0 }

async function load() {
	err.value = ''
	try { a.value = await analyticsRange(range.value) } catch (e) { err.value = String(e) }
}
function rangeLabel(v: AnalyticsRange) { return t('logs.' + (v==='24h'?'range24h':v==='7d'?'range7d':v==='30d'?'range30d':v==='90d'?'range90d':'rangeAll')) }
onMounted(() => { load() })
</script>

<template>
  <section class="page">
    <h2>{{ t('analytics.title') }}</h2>
    <div class="bar">
      <div class="seg">
        <button v-for="r in RANGES" :key="r.v" :class="{on: range===r.v}" @click="range=r.v; load()">{{ rangeLabel(r.v) }}</button>
      </div>
      <button class="ghost" @click="load">{{ t('common.refresh') }}</button>
      <button class="ghost" @click="logout()">{{ t('common.signOut') }}</button>
    </div>
    <p v-if="err" class="err">{{ err }}</p>

    <div class="kpis" v-if="a">
      <div class="kpi"><b>{{ a.total.requests }}</b><span>{{ t('analytics.requests') }}</span></div>
      <div class="kpi ok"><b>{{ a.total.ok }}</b><span>{{ t('analytics.success') }}</span></div>
      <div class="kpi bad"><b>{{ a.total.fail }}</b><span>{{ t('analytics.failed') }}</span></div>
      <div class="kpi"><b>{{ a.total.tokens.toLocaleString() }}</b><span>{{ t('analytics.tokens') }}</span></div>
      <div class="kpi"><b>{{ pct(a.total.ok, a.total.requests) }}%</b><span>{{ t('analytics.successRate') }}</span></div>
    </div>

    <div class="card" v-if="a">
      <h3>{{ t('analytics.daily') }}</h3>
      <div class="chart chart-axis" v-if="a.daily.length">
        <div class="col" v-for="d in a.daily" :key="d.date" :title="`${d.date}: ${d.requests} req, ${d.fail} fail`">
          <div class="val">{{ d.requests }}</div>
          <div class="bars"><div class="bar-ok" :style="{ height: (d.ok / maxReq * 100) + '%' }"></div><div class="bar-fail" :style="{ height: (d.fail / maxReq * 100) + '%' }"></div></div>
          <div class="lbl">{{ d.date.slice(5) }}</div>
        </div>
      </div>
      <p v-else class="muted">{{ t('analytics.noData') }}</p>
      <div class="legend"><span><i class="dot ok"></i>{{ t('analytics.success') }}</span><span><i class="dot bad"></i>{{ t('analytics.failed') }}</span></div>
    </div>

    <div class="cols" v-if="a">
      <div class="card">
        <h3>{{ t('analytics.byPlatform') }}</h3>
        <div class="table-wrap"><table><thead><tr><th>{{ t('analytics.colPlatform') }}</th><th>{{ t('analytics.colReq') }}</th><th>{{ t('analytics.colTokens') }}</th><th>{{ t('analytics.colAvg') }}</th></tr></thead>
        <tbody><tr v-for="p in a.by_platform" :key="p.platform"><td>{{ p.platform }}</td><td>{{ p.requests }}</td><td>{{ p.tokens }}</td><td>{{ p.avg_latency_ms }}</td></tr>
        <tr v-if="!a.by_platform.length"><td colspan="4" class="muted">none</td></tr></tbody></table></div>
      </div>
      <div class="card">
        <h3>{{ t('analytics.topModels') }}</h3>
        <div class="table-wrap"><table><thead><tr><th>{{ t('analytics.colPlatform') }}</th><th>Model</th><th class="num">Req</th><th class="num">Tokens</th></tr></thead>
        <tbody><tr v-for="(m,i) in a.top_models" :key="i"><td>{{ m.platform }}</td><td><code>{{ m.model }}</code></td><td>{{ m.requests }}</td><td>{{ m.tokens }}</td></tr>
        <tr v-if="!a.top_models.length"><td colspan="4" class="muted">none</td></tr></tbody></table></div>
      </div>
      <div class="card">
        <h3>{{ t('logs.byStatus') }}</h3>
        <div class="table-wrap"><table><thead><tr><th>Status</th><th class="num">{{ t('analytics.colReq') }}</th><th class="num">{{ t('analytics.colTokens') }}</th></tr></thead>
        <tbody><tr v-for="s in a.by_status" :key="s.status"><td><span class="tag" :class="s.status==='ok'?'ok':'bad'">{{ s.status }}</span></td><td>{{ s.requests }}</td><td>{{ s.tokens }}</td></tr>
        <tr v-if="!a.by_status.length"><td colspan="3" class="muted">none</td></tr></tbody></table></div>
      </div>
      <div class="card">
        <h3>{{ t('logs.byKey') }}</h3>
        <div class="table-wrap"><table><thead><tr><th>{{ t('analytics.colPlatform') }}</th><th>Key</th><th class="num">{{ t('analytics.colReq') }}</th><th class="num">{{ t('analytics.colTokens') }}</th></tr></thead>
        <tbody><tr v-for="k in a.by_key" :key="k.key_id"><td>{{ k.platform }}</td><td>{{ k.label }}</td><td>{{ k.requests }}</td><td>{{ k.tokens }}</td></tr>
        <tr v-if="!a.by_key.length"><td colspan="4" class="muted">none</td></tr></tbody></table></div>
      </div>
    </div>
  </section>
</template>

<style scoped>
.seg { display: inline-flex; background: var(--bg-2); border: 1px solid var(--border); border-radius: 9px; padding: 2px; }
.seg button { background: transparent; border: 0; color: var(--muted); padding: 5px 10px; font: inherit; font-size: 12px; border-radius: 7px; cursor: pointer; }
.seg button.on { background: var(--brand); color: #fff; }
</style>