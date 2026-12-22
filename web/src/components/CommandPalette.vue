<script setup lang="ts">
import { computed, nextTick, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { useRoute, useRouter } from 'vue-router'
import { theme, setTheme, type Theme } from '../stores/theme'

interface Item { id: string; label: string; hint?: string; run: () => void; keywords?: string }

const router = useRouter()
const route = useRoute()
const { t } = useI18n()

const open = ref(false)
const query = ref('')
const active = ref(0)
const inputEl = ref<HTMLInputElement>()

// Static nav palette (the pages) plus a couple of quick actions. Each gets the
// labels in the active locale, so the palette is as translatable as the rest.
const items = computed<Item[]>(() => {
	const nav: Item[] = [
		{ id: 'chat', label: t('nav.models') + ' · ' + t('models.tabs.chat'), hint: '/models/chat', run: () => go('/models/chat') },
		{ id: 'image', label: t('nav.models') + ' · ' + t('models.tabs.image'), hint: '/models/image', run: () => go('/models/image') },
		{ id: 'video', label: t('nav.models') + ' · ' + t('models.tabs.video'), hint: '/models/video', run: () => go('/models/video') },
		{ id: 'audio', label: t('nav.models') + ' · ' + t('models.tabs.audio'), hint: '/models/audio', run: () => go('/models/audio') },
		{ id: 'embeddings', label: t('nav.models') + ' · ' + t('models.tabs.embeddings'), hint: '/models/embeddings', run: () => go('/models/embeddings') },
		{ id: 'search', label: t('nav.models') + ' · ' + t('models.tabs.search'), hint: '/models/search', run: () => go('/models/search') },
		{ id: 'decision', label: t('nav.models') + ' · ' + t('models.tabs.decision'), hint: '/models/decision', run: () => go('/models/decision') },
		{ id: 'fusion', label: t('nav.models') + ' · ' + t('models.tabs.fusion'), hint: '/models/fusion', run: () => go('/models/fusion') },
		{ id: 'keys', label: t('nav.keys'), hint: '/keys', run: () => go('/keys') },
		{ id: 'agents', label: t('nav.agents'), hint: '/agents', run: () => go('/agents') },
		{ id: 'signals', label: t('nav.signals'), hint: '/signals', run: () => go('/signals') },
		{ id: 'analytics', label: t('nav.analytics'), hint: '/analytics', run: () => go('/analytics') },
		{ id: 'logs', label: t('nav.logs'), hint: '/logs', run: () => go('/logs') },
		{ id: 'catalog', label: t('nav.catalog'), hint: '/catalog', run: () => go('/catalog') },
		{ id: 'profiles', label: t('nav.profiles'), hint: '/profiles', run: () => go('/profiles') },
		{ id: 'settings', label: t('nav.settings'), hint: '/settings', run: () => go('/settings') },
	]
	const actions: Item[] = [
		{ id: 'theme-light', label: t('theme.setLight'), run: () => setTheme('light'), keywords: 'theme light' },
		{ id: 'theme-dark', label: t('theme.setDark'), run: () => setTheme('dark'), keywords: 'theme dark' },
		{ id: 'theme-system', label: t('theme.setSystem'), run: () => setTheme('system'), keywords: 'theme system' },
	]
	return [...nav, ...actions]
})

const filtered = computed(() => {
	const q = query.value.trim().toLowerCase()
	if (!q) return items.value
	return items.value.filter((it) => it.label.toLowerCase().includes(q) || (it.keywords || '').toLowerCase().includes(q) || (it.hint || '').toLowerCase().includes(q))
})

function go(path: string) { router.push(path); close() }
function openNow() { open.value = true; query.value = ''; active.value = 0; nextTick(() => inputEl.value?.focus()) }
function close() { open.value = false }
function pick(i: number) { const it = filtered.value[i]; if (!it) return; it.run(); }

function onKey(e: KeyboardEvent) {
	if (e.key === 'ArrowDown') { e.preventDefault(); active.value = Math.min(active.value + 1, filtered.value.length - 1) }
	else if (e.key === 'ArrowUp') { e.preventDefault(); active.value = Math.max(active.value - 1, 0) }
	else if (e.key === 'Enter') { e.preventDefault(); pick(active.value) }
}

function onGlobalKey(e: KeyboardEvent) {
	// Cmd/Ctrl+K opens anywhere; Escape closes; F1 also opens as a no-modifier alt.
	if ((e.metaKey || e.ctrlKey) && e.key.toLowerCase() === 'k') { e.preventDefault(); openNow() }
	else if (e.key === 'Escape' && open.value) close()
}

onMounted(() => window.addEventListener('keydown', onGlobalKey))
onBeforeUnmount(() => window.removeEventListener('keydown', onGlobalKey))

watch(filtered, () => { active.value = 0 }, { immediate: true })
</script>

<template>
  <div class="cp-scrim" v-if="open" @click.self="close">
    <div class="cp" role="dialog" aria-label="command palette">
      <input ref="inputEl" v-model="query" class="cp-in" :placeholder="t('palette.ph')" @keydown="onKey" />
      <ul class="cp-list">
        <li v-for="(it, i) in filtered" :key="it.id" :class="{on: i===active}" @click="pick(i)" @mouseenter="active=i">
          <span class="cp-lbl">{{ it.label }}</span>
          <span class="cp-hint" v-if="it.hint">{{ it.hint }}</span>
        </li>
        <li v-if="!filtered.length" class="cp-empty">{{ t('palette.empty') }}</li>
      </ul>
      <div class="cp-foot"><kbd>↑↓</kbd> {{ t('palette.move') }} <kbd>↵</kbd> {{ t('palette.go') }} <kbd>esc</kbd> {{ t('palette.close') }}</div>
    </div>
  </div>
</template>

<style scoped>
.cp-scrim { position: fixed; inset: 0; background: rgba(8,10,16,.5); backdrop-filter: blur(2px); z-index: 100; display: grid; place-items: start center; padding-top: 12vh; }
.cp { width: min(640px, 92vw); background: var(--panel); border: 1px solid var(--border); border-radius: 14px; box-shadow: var(--shadow); overflow: hidden; }
.cp-in { width: 100%; border: 0; background: transparent; color: var(--text); font: inherit; font-size: 16px; padding: 16px 18px; outline: none; border-bottom: 1px solid var(--border); }
.cp-list { list-style: none; margin: 0; padding: 6px; max-height: 46vh; overflow-y: auto; }
.cp-list li { display: flex; align-items: center; justify-content: space-between; padding: 9px 12px; border-radius: 8px; cursor: pointer; color: var(--text); }
.cp-list li.on, .cp-list li:hover { background: var(--bg-2); color: var(--brand); }
.cp-hint { color: var(--faint); font-size: 12px; font-family: var(--mono, ui-monospace, monospace); }
.cp-empty { color: var(--muted); justify-content: center; }
.cp-foot { padding: 8px 16px; border-top: 1px solid var(--border); color: var(--muted); font-size: 11px; display: flex; gap: 8px; align-items: center; }
.cp-foot kbd { background: var(--panel-2); border: 1px solid var(--border); border-radius: 5px; padding: 1px 6px; font-size: 10px; }
</style>