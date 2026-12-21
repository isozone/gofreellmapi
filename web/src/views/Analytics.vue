<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import { computed, onMounted, ref } from 'vue'
import { analytics, clearToken, getToken, login, type Analytics } from '../api'
import LoginCard from '../components/LoginCard.vue'
import { logout } from '../stores/auth'
const { t } = useI18n()

const authed = ref(true)
function onLogin() { authed.value = true; load() }
const email = ref('')
const password = ref('')
const days = ref(7)
const a = ref<Analytics | null>(null)
const err = ref('')
const busy = ref(false)

const maxReq = computed(() => Math.max(1, ...(a.value?.daily.map(d => d.requests) || [1])))
function pct(n: number, d: number) { return d > 0 ? Math.round((n / d) * 100) : 0 }

async function load() {
  err.value = ''
  try { a.value = await analytics(days.value) } catch (e) { err.value = String(e) }
}
async function doLogin() {
  busy.value = true; err.value = ''
  try { const r = await login(email.value, password.value); localStorage.setItem('gofreellmapi.session', r.token); authed.value = true; await load() }
  catch (e) { err.value = String(e) } finally { busy.value = false }
}
onMounted(() => { if (authed.value) load() })
</script>

<template>
  <section class="page">
    <template v-if="authed">
    <h2>{{ t("analytics.title") }}</h2>
    
      <div class="bar">
        <label>{{ t("analytics.range") }}
          <select v-model.number="days" @change="load">
            <option :value="1">{{ t("analytics.r24h") }}</option><option :value="7">{{ t("analytics.r7d") }}</option><option :value="30">{{ t("analytics.r30d") }}</option>
          </select>
        </label>
        <button class="ghost" @click="load">{{ t("common.refresh") }}</button>
        <button class="ghost" @click="logout()">{{ t("common.signOut") }}</button>
      </div>
      <p v-if="err" class="err">{{ err }}</p>

      <div class="kpis" v-if="a">
        <div class="kpi"><b>{{ a.total.requests }}</b><span>{{ t("analytics.requests") }}</span></div>
        <div class="kpi ok"><b>{{ a.total.ok }}</b><span>{{ t("analytics.success") }}</span></div>
        <div class="kpi bad"><b>{{ a.total.fail }}</b><span>{{ t("analytics.failed") }}</span></div>
        <div class="kpi"><b>{{ a.total.tokens.toLocaleString() }}</b><span>{{ t("analytics.tokens") }}</span></div>
        <div class="kpi"><b>{{ pct(a.total.ok, a.total.requests) }}%</b><span>{{ t("analytics.successRate") }}</span></div>
      </div>

      <div class="card" v-if="a">
        <h3>{{ t("analytics.daily") }}</h3>
        <div class="chart chart-axis" v-if="a.daily.length">
          <div class="col" v-for="d in a.daily" :key="d.date" :title="`${d.date}: ${d.requests} req, ${d.fail} fail`">
            <div class="val">{{ d.requests }}</div>
            <div class="bars">
              <div class="bar-ok" :style="{ height: (d.ok / maxReq * 100) + '%' }"></div>
              <div class="bar-fail" :style="{ height: (d.fail / maxReq * 100) + '%' }"></div>
            </div>
            <div class="lbl">{{ d.date.slice(5) }}</div>
          </div>
        </div>
        <p v-else class="muted">{{ t("analytics.noData") }}</p>
        <div class="legend"><span><i class="dot ok"></i>{{ t("analytics.success") }}</span><span><i class="dot bad"></i>{{ t("analytics.failed") }}</span></div>
      </div>

      <div class="cols" v-if="a">
        <div class="card">
          <h3>{{ t("analytics.byPlatform") }}</h3>
          <div class="table-wrap"><table><thead><tr><th>{{ t("analytics.colPlatform") }}</th><th>{{ t("analytics.colReq") }}</th><th>{{ t("analytics.colTokens") }}</th><th>{{ t("analytics.colAvg") }}</th></tr></thead>
          <tbody><tr v-for="p in a.by_platform" :key="p.platform"><td>{{ p.platform }}</td><td>{{ p.requests }}</td><td>{{ p.tokens }}</td><td>{{ p.avg_latency_ms }}</td></tr>
          <tr v-if="!a.by_platform.length"><td colspan="4" class="muted">none</td></tr></tbody></table></div>
        </div>
        <div class="card">
          <h3>{{ t("analytics.topModels") }}</h3>
          <div class="table-wrap"><table><thead><tr><th>{{ t("analytics.colPlatform") }}</th><th>Model</th><th class="num">Req</th><th class="num">Tokens</th></tr></thead>
          <tbody><tr v-for="(m,i) in a.top_models" :key="i"><td>{{ m.platform }}</td><td><code>{{ m.model }}</code></td><td>{{ m.requests }}</td><td>{{ m.tokens }}</td></tr>
          <tr v-if="!a.top_models.length"><td colspan="4" class="muted">none</td></tr></tbody></table></div>
        </div>
      </div>
    </template>
  </section>
</template>

