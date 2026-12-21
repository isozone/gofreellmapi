<script setup lang="ts">
import { RouterLink, useRoute } from 'vue-router'
import { useI18n } from 'vue-i18n'
const { t } = useI18n()
const route = useRoute()
const tabs = [
  { to: '/models/chat', k: 'chat' }, { to: '/models/image', k: 'image' }, { to: '/models/video', k: 'video' },
  { to: '/models/audio', k: 'audio' }, { to: '/models/embeddings', k: 'embeddings' }, { to: '/models/search', k: 'search' },
  { to: '/models/decision', k: 'decision' }, { to: '/models/fusion', k: 'fusion' },
]
const current = () => '/models/' + (String(route.params.kind || 'chat'))
</script>
<template>
  <div class="tabs">
    <RouterLink v-for="tb in tabs" :key="tb.to" :to="tb.to" :class="{ on: current() === tb.to }">{{ t('models.tabs.' + tb.k) }}</RouterLink>
  </div>
</template>
<style scoped>
.tabs { display: flex; gap: 4px; flex-wrap: wrap; border-bottom: 1px solid var(--border); margin-bottom: 18px; }
.tabs a { color: var(--muted); padding: 8px 12px; font-size: 13px; font-weight: 550; border-bottom: 2px solid transparent; margin-bottom: -1px; }
.tabs a:hover { color: var(--text); }
.tabs a.on { color: var(--brand-2); border-bottom-color: var(--brand-2); }
</style>
