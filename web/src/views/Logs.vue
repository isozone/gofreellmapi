<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import { onMounted, onUnmounted, ref } from 'vue'
import { listLogs, serverLogs, stats, type RequestRow, type ServerLogEntry, type Stats } from '../api'
import { logout } from '../stores/auth'
const { t } = useI18n()

// Tab: 'server' = the live server-log stream (P6 parity), 'requests' = the audit trail.
const tab = ref<'server' | 'requests'>('server')

// --- server-log stream ---
const entries = ref<ServerLogEntry[]>([])
const sinceId = ref(0)
const levels = ref<string[]>([]) // empty = all
const search = ref('')
const counts = ref<Record<string, number>>({})
const LEVELS = ['debug', 'info', 'warn', 'error']
let serverTimer: number | undefined

async function refreshServer() {
	try {
		const page = await serverLogs(sinceId.value, { levels: levels.value, search: search.value || undefined, limit: 200 })
		entries.value = page.entries
		sinceId.value = page.nextId
		counts.value = page.counts || {}
	} catch { /* transient; next poll retries */ }
}
function toggleLevel(l: string) {
	const i = levels.value.indexOf(l)
	if (i >= 0) levels.value.splice(i, 1); else levels.value.push(l)
	refreshServer()
}
function fmtTs(ts: string) { return ts ? ts.replace('T', ' ').slice(0, 19) : '' }

// --- request audit trail ---
const rows = ref<RequestRow[]>([])
const s = ref<Stats | null>(null)
const auto = ref(false)
let timer: number | undefined
async function refresh() {
	try { const [l, st] = await Promise.all([listLogs(300), stats()]); rows.value = l.requests || []; s.value = st } catch { /* ignore */ }
}
function toggleAuto() {
	auto.value = !auto.value
	if (auto.value) timer = window.setInterval(refresh, 5000); else if (timer) clearInterval(timer)
}
onMounted(() => { refreshServer(); refresh() })
onUnmounted(() => { if (timer) clearInterval(timer); if (serverTimer) clearInterval(serverTimer) })
</script>

<template>
  <section class="page">
    <h2>{{ t('logs.title') }}</h2>
    <div class="tabs">
      <button :class="{active: tab==='server'}" @click="tab='server'; refreshServer()">{{ t('logs.tabServer') }}</button>
      <button :class="{active: tab==='requests'}" @click="tab='requests'; refresh()">{{ t('logs.tabRequests') }}</button>
    </div>

    <template v-if="tab==='server'">
      <div class="bar">
        <button class="ghost" @click="refreshServer">{{ t('common.refresh') }}</button>
        <div class="lvl">
          <button v-for="l in LEVELS" :key="l" :class="['lv', levels.includes(l)?'on':'']" @click="toggleLevel(l)">{{ l }}<span v-if="counts[l]" class="n">{{ counts[l] }}</span></button>
        </div>
        <input v-model="search" @keyup.enter="refreshServer" :placeholder="t('logs.searchPh')" class="in" />
        <button class="ghost" @click="logout()">{{ t('common.signOut') }}</button>
      </div>
      <div class="console">
        <div v-for="e in entries" :key="e.id" class="row" :class="e.level">
          <span class="ts">{{ fmtTs(e.ts) }}</span>
          <span class="lvt" :class="e.level">{{ e.level }}</span>
          <span v-if="e.source" class="src">[{{ e.source }}]</span>
          <span v-if="e.provider" class="prov">{{ e.provider }}/{{ e.model }}</span>
          <span class="msg">{{ e.message }}</span>
        </div>
        <div v-if="!entries.length" class="muted empty">{{ t('logs.serverEmpty') }}</div>
      </div>
    </template>

    <template v-if="tab==='requests'">
      <div class="bar">
        <button class="ghost" @click="refresh">{{ t('common.refresh') }}</button>
        <button :class="{ghost:!auto}" @click="toggleAuto">{{ auto ? t('logs.stop') : t('logs.auto') }}</button>
        <span class="muted" v-if="s">{{ t('logs.total') }} {{ s.requests_total }} · ok {{ s.requests_ok }} · fail {{ s.requests_fail }} · {{ t('logs.tokens') }} {{ (s.tokens_input + s.tokens_output).toLocaleString() }}</span>
        <button class="ghost" @click="logout()">{{ t('common.signOut') }}</button>
      </div>
      <div class="table-wrap"><table>
        <thead><tr><th>{{ t('logs.colWhen') }}</th><th>{{ t('logs.colPlatform') }}</th><th>{{ t('logs.colModel') }}</th><th>{{ t('logs.colStatus') }}</th><th class="num">{{ t('logs.colIn') }}</th><th class="num">{{ t('logs.colOut') }}</th><th class="num">{{ t('logs.colMs') }}</th><th>{{ t('logs.colDetail') }}</th></tr></thead>
        <tbody>
          <tr v-for="r in rows" :key="r.ID">
            <td class="muted">{{ r.CreatedAt }}</td>
            <td>{{ r.Platform }}</td>
            <td><code>{{ r.ModelID }}</code></td>
            <td><span class="tag" :class="r.Status === 'ok' ? 'ok' : 'bad'">{{ r.Status }}</span></td>
            <td>{{ r.Input || '' }}</td><td>{{ r.Output || '' }}</td><td>{{ r.Latency }}</td>
            <td class="detail">{{ r.Error }}</td>
          </tr>
          <tr v-if="!rows.length"><td colspan="8" class="muted">{{ t('logs.empty') }}</td></tr>
        </tbody>
      </table></div>
    </template>
  </section>
</template>

<style scoped>
.tabs { display: flex; gap: 4px; margin: 14px 0; border-bottom: 1px solid var(--border); }
.tabs button { background: transparent; border: 0; padding: 8px 14px; color: var(--muted); font: inherit; border-bottom: 2px solid transparent; cursor: pointer; }
.tabs button.active { color: var(--text); border-bottom-color: var(--brand); }
.console { max-height: 62vh; overflow-y: auto; background: var(--bg-2); border: 1px solid var(--border); border-radius: 10px; padding: 8px 12px; font-family: var(--mono, ui-monospace, monospace); font-size: 12px; }
.console .row { display: flex; gap: 10px; padding: 3px 0; border-bottom: 1px solid var(--border-2, transparent); }
.console .ts { color: var(--muted); flex: 0 0 auto; }
.console .lvt { flex: 0 0 48px; font-weight: 600; text-transform: uppercase; font-size: 10px; letter-spacing: .04em; }
.console .row.debug .lvt { color: var(--muted); }
.console .row.info .lvt { color: #38bdf8; }
.console .row.warn .lvt, .console .row.warning .lvt { color: #f59e0b; }
.console .row.error .lvt { color: #ef4444; }
.console .src { color: var(--muted); }
.console .prov { color: var(--brand); }
.console .msg { color: var(--text); white-space: pre-wrap; word-break: break-word; flex: 1; }
.console .empty { padding: 16px; }
.lvl { display: flex; gap: 4px; }
.lvl .lv { background: var(--bg-2); border: 1px solid var(--border); color: var(--muted); border-radius: 10px; padding: 5px 9px; font-size: 11px; text-transform: lowercase; }
.lvl .lv.on { color: var(--text); border-color: var(--brand); }
.lvl .lv .n { color: var(--brand); margin-left: 4px; font-weight: 600; }
.in { background: var(--bg-2); border: 1px solid var(--border); color: var(--text); border-radius: 9px; padding: 6px 10px; width: 220px; }
</style>