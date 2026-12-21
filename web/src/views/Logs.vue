<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import { onMounted, ref } from 'vue'
import { clearToken, getToken, listLogs, login, stats, type RequestRow, type Stats } from '../api'
import LoginCard from '../components/LoginCard.vue'
import { logout } from '../stores/auth'
const { t } = useI18n()

const authed = ref(true)
function onLogin() { authed.value = true; refresh() }
const email = ref('')
const password = ref('')
const rows = ref<RequestRow[]>([])
const s = ref<Stats | null>(null)
const err = ref('')
const busy = ref(false)
const auto = ref(false)
let timer: number | undefined

async function refresh() {
  try {
    const [l, st] = await Promise.all([listLogs(300), stats()])
    rows.value = l.requests || []
    s.value = st
  } catch (e) { err.value = String(e) }
}
async function doLogin() {
  busy.value = true; err.value = ''
  try { const r = await login(email.value, password.value); localStorage.setItem('gofreellmapi.session', r.token); authed.value = true; await refresh() }
  catch (e) { err.value = String(e) } finally { busy.value = false }
}
function toggleAuto() {
  auto.value = !auto.value
  if (auto.value) timer = window.setInterval(refresh, 5000)
  else if (timer) clearInterval(timer)
}
onMounted(() => { if (authed.value) refresh() })
</script>

<template>
  <section class="page">
    <template v-if="authed">
    <h2>{{ t("logs.title") }}</h2>
    
      <div class="bar">
        <button class="ghost" @click="refresh">{{ t("common.refresh") }}</button>
        <button :class="{ghost:!auto}" @click="toggleAuto">{{ auto ? t('logs.stop') : t('logs.auto') }}</button>
        <span class="muted" v-if="s">{{ t('logs.total') }} {{ s.requests_total }} · ok {{ s.requests_ok }} · fail {{ s.requests_fail }} · {{ t('logs.tokens') }} {{ (s.tokens_input + s.tokens_output).toLocaleString() }}</span>
        <button class="ghost" @click="logout()">{{ t("common.signOut") }}</button>
      </div>
      <p v-if="err" class="err">{{ err }}</p>
      <div class="table-wrap"><table>
        <thead><tr><th>{{ t("logs.colWhen") }}</th><th>{{ t("logs.colPlatform") }}</th><th>{{ t("logs.colModel") }}</th><th>{{ t("logs.colStatus") }}</th><th class="num">{{ t("logs.colIn") }}</th><th class="num">{{ t("logs.colOut") }}</th><th class="num">{{ t("logs.colMs") }}</th><th>{{ t("logs.colDetail") }}</th></tr></thead>
        <tbody>
          <tr v-for="r in rows" :key="r.ID">
            <td class="muted">{{ r.CreatedAt }}</td>
            <td>{{ r.Platform }}</td>
            <td><code>{{ r.ModelID }}</code></td>
            <td><span class="tag" :class="r.Status === 'ok' ? 'ok' : 'bad'">{{ r.Status }}</span></td>
            <td>{{ r.Input || '' }}</td><td>{{ r.Output || '' }}</td><td>{{ r.Latency }}</td>
            <td class="detail">{{ r.Error }}</td>
          </tr>
          <tr v-if="!rows.length"><td colspan="8" class="muted">{{ t("logs.empty") }}</td></tr>
        </tbody>
      </table></div>
    </template>
  </section>
</template>

