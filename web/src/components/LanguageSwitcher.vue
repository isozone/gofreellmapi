<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import { setLocale, supportedLocales, type LocaleCode } from '../i18n'

const { locale } = useI18n()
const locales = supportedLocales()
const labels: Record<LocaleCode, string> = { en: 'English', 'zh-CN': '中文', es: 'Español', fr: 'Français', de: 'Deutsch', ja: '日本語', ru: 'Русский', 'pt-BR': 'Português (Brasil)', it: 'Italiano', nl: 'Nederlands', pl: 'Polski', tr: 'Türkçe', ko: '한국어', ar: 'العربية', he: 'עברית' }
function change(e: Event) {
  setLocale((e.target as HTMLSelectElement).value as LocaleCode)
}
</script>

<template>
  <label class="lang">
    <select :value="locale" @change="change">
      <option v-for="l in locales" :key="l" :value="l">{{ labels[l] }}</option>
    </select>
  </label>
</template>

<style scoped>
select { background: #111; color: #ddd; border: 1px solid #333; border-radius: 6px; padding: 6px 8px; font: inherit; width: 100%; }
</style>
