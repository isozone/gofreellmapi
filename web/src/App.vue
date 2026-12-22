<script setup lang="ts">
import { ref } from 'vue'
import { RouterLink, RouterView, useRoute } from 'vue-router'
import { useI18n } from 'vue-i18n'
import LanguageSwitcher from './components/LanguageSwitcher.vue'
import ThemeSwitcher from './components/ThemeSwitcher.vue'
import CommandPalette from './components/CommandPalette.vue'
import AuthGate from './components/AuthGate.vue'
import { auth, refreshStatus, logout } from './stores/auth'
import { onMounted, onUnmounted } from 'vue'
const { t } = useI18n()
const route = useRoute()
const onUnauth = () => { auth.authed = false; auth.email = '' }
onMounted(() => { refreshStatus(); window.addEventListener('gw:unauthorized', onUnauth) })
onUnmounted(() => window.removeEventListener('gw:unauthorized', onUnauth))
const modelsOpen = ref(true)
const ic = (d: string) => d
const modelTabs = [
  { to: '/models/chat', k: 'chat', i: 'M21 15a2 2 0 01-2 2H7l-4 4V5a2 2 0 012-2h14a2 2 0 012 2z' },
  { to: '/models/image', k: 'image', i: 'M3 5h18v14H3zM8 11l3 3 3-4 4 5H4z' },
  { to: '/models/video', k: 'video', i: 'M23 7l-7 5 7 5V7zM1 5h15v14H1z' },
  { to: '/models/audio', k: 'audio', i: 'M9 18V5l12-2v13M9 18a3 3 0 11-6 0 3 3 0 016 0z' },
  { to: '/models/embeddings', k: 'embeddings', i: 'M12 2l8 5v10l-8 5-8-5V7z' },
  { to: '/models/search', k: 'search', i: 'M11 4a7 7 0 100 14 7 7 0 000-14zM21 21l-4.35-4.35' },
  { to: '/models/decision', k: 'decision', i: 'M3 6h18M3 12h12M3 18h6' },
  { to: '/models/fusion', k: 'fusion', i: 'M6 3v6a6 6 0 0012 0V3M12 15v6' },
]
const top = [
  { to: '/keys', k: 'keys', i: 'M21 2l-2 2m-7.6 7.6a5 5 0 10-7 7 5 5 0 007-7zm0 0L19 3m-4 6l3 3' },
  { to: '/signals', k: 'signals', i: 'M3 3v18h18M7 14l3-3 3 3 4-6' },
  { to: '/agents', k: 'agents', i: 'M12 8a4 4 0 100-1 4 4 0 000 1zM6 21v-2a4 4 0 014-4h4a4 4 0 014 4v2' },
  { to: '/analytics', k: 'analytics', i: 'M3 3v18h18M7 15l3-4 3 3 4-6' },
  { to: '/logs', k: 'logs', i: 'M6 3h9l4 4v14H6zM9 8h7M9 12h7' },
  { to: '/catalog', k: 'catalog', i: 'M4 5h11a2 2 0 012 2v12M4 5v14h13M8 9h6' },
  { to: '/profiles', k: 'profiles', i: 'M7 8h10M7 12h10M6 4h12v16H6z' },
  { to: '/settings', k: 'settings', i: 'M12 15a3 3 0 100-6 3 3 0 000 6zM19 12a7 7 0 00-.1-1.2l2-1.6-2-3.4-2.4 1a7 7 0 00-2-1.2L14 3h-4l-.5 2.6a7 7 0 00-2 1.2l-2.4-1-2 3.4 2 1.6A7 7 0 005 12c0 .4 0 .8.1 1.2l-2 1.6 2 3.4 2.4-1a7 7 0 002 1.2L10 21h4l.5-2.6a7 7 0 002-1.2l2.4 1 2-3.4-2-1.6c.1-.4.1-.8.1-1.2z' },
]
</script>
<template>
  <AuthGate v-if="!auth.authed" />
  <div v-else class="app">
    <aside class="sidebar">
      <div class="brand">
        <div class="mark">G</div>
        <div><div class="name">GOFREELLMAPI</div><div class="tag">LLM Gateway</div></div>
      </div>
      <nav class="nav">
        <button class="grp-toggle" @click="modelsOpen = !modelsOpen">
          <svg viewBox="0 0 24 24"><path :d="ic(modelTabs[0].i)" stroke-linecap="round" stroke-linejoin="round" /></svg>
          <span>{{ t('nav.models') }}</span>
          <span class="chev" :class="{ open: modelsOpen }">›</span>
        </button>
        <div v-show="modelsOpen" class="subnav">
          <RouterLink v-for="m in modelTabs" :key="m.to" :to="m.to" active-class="active" class="sub">
            <svg viewBox="0 0 24 24"><path :d="ic(m.i)" stroke-linecap="round" stroke-linejoin="round" /></svg>
            <span>{{ t('models.tabs.' + m.k) }}</span>
          </RouterLink>
        </div>
        <RouterLink v-for="it in top" :key="it.to" :to="it.to" active-class="active">
          <svg viewBox="0 0 24 24"><path :d="ic(it.i)" stroke-linecap="round" stroke-linejoin="round" /></svg>
          <span>{{ t('nav.' + it.k) }}</span>
        </RouterLink>
      </nav>
      <div class="side-foot">
        <div class="lbl">{{ t('nav.language') }}</div>
        <LanguageSwitcher />
        <ThemeSwitcher />
        <button class="signout" @click="logout()">{{ t('nav.signOut') }}</button>
        <div class="ver">GOFREELLMAPI · Go</div>
      </div>
    </aside>
    <main class="main"><RouterView /></main>
    <CommandPalette />
  </div>
</template>
<style scoped>
.grp-toggle { display: flex; align-items: center; gap: 11px; width: 100%; background: transparent; color: var(--muted); border: 0; padding: 9px 11px; border-radius: 9px; font: inherit; font-weight: 600; cursor: pointer; height: auto; }
.grp-toggle:hover { background: var(--panel); color: var(--text); }
.grp-toggle svg { width: 18px; height: 18px; stroke: currentColor; fill: none; stroke-width: 2; }
.grp-toggle .chev { margin-left: auto; transition: transform .15s; font-size: 18px; }
.grp-toggle .chev.open { transform: rotate(90deg); }
.subnav { display: flex; flex-direction: column; gap: 2px; margin: 2px 0 6px; padding-left: 14px; border-left: 1px solid var(--border); margin-left: 16px; }
.nav a.sub { padding: 7px 10px; font-size: 13px; }
.nav a.sub svg { width: 16px; height: 16px; }
.signout { margin-top: 12px; width: 100%; background: var(--panel-2); color: var(--muted); border: 1px solid var(--border); }
.signout:hover { background: #7f1d1d; color: #fff; border-color: transparent; }
</style>
