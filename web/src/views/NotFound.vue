<script setup lang="ts">
import { useI18n } from 'vue-i18n'
const { t } = useI18n()
</script>
<template>
  <section class="page">
    <h2>404</h2>
    <p class="muted">{{ t('common.notFound') }}</p>
    <RouterLink to="/models/chat" class="ghost">{{ t('common.backHome') }}</RouterLink>
  </section>
</template>