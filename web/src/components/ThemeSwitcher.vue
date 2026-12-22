<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import { theme, setTheme, type Theme } from '../stores/theme'
const { t } = useI18n()
const opts: { v: Theme; k: string; icon: string }[] = [
	{ v: 'light', k: 'theme.light', icon: '☀' },
	{ v: 'system', k: 'theme.system', icon: '◐' },
	{ v: 'dark', k: 'theme.dark', icon: '☾' },
]
</script>

<template>
  <div class="theme">
    <span class="lbl">{{ t('nav.theme') }}</span>
    <div class="seg">
      <button v-for="o in opts" :key="o.v" :title="t(o.k)" :class="{on: theme===o.v}" @click="setTheme(o.v)">{{ o.icon }}</button>
    </div>
  </div>
</template>

<style scoped>
.theme { display: flex; align-items: center; gap: 8px; }
.lbl { font-size: 11px; color: var(--muted); flex: 1; }
.seg { display: inline-flex; background: var(--panel-2); border: 1px solid var(--border); border-radius: 8px; padding: 2px; }
.seg button { background: transparent; border: 0; color: var(--muted); width: 30px; height: 26px; border-radius: 6px; cursor: pointer; font-size: 13px; line-height: 1; }
.seg button.on { background: var(--brand); color: #fff; }
</style>