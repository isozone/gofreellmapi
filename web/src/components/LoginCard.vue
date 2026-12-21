<script setup lang="ts">
import { ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { login, setToken } from '../api'
const { t } = useI18n()
const emit = defineEmits<{ (e: 'login'): void }>()
const email = ref('')
const password = ref('')
const busy = ref(false)
const err = ref('')
async function submit() {
  busy.value = true; err.value = ''
  try { const r = await login(email.value, password.value); setToken(r.token); emit('login') }
  catch (e) { err.value = String(e) } finally { busy.value = false }
}
</script>
<template>
  <div class="auth-shell">
    <div class="auth-card">
      <div class="brand"><div class="mark">G</div><div><div class="name">GOFREELLMAPI</div></div></div>
      <p class="lead">{{ t('common.signInHint') }}</p>
      <form @submit.prevent="submit">
        <label>{{ t('common.adminEmail') }}
          <input v-model="email" placeholder="admin@example.com" autocomplete="username" />
        </label>
        <label>{{ t('common.password') }}
          <input v-model="password" type="password" placeholder="••••••••" autocomplete="current-password" />
        </label>
        <button type="submit" :disabled="busy" style="margin-top:8px">{{ busy ? t('common.signingIn') : t('common.signIn') }}</button>
        <p v-if="err" class="err" style="margin:6px 0 0">{{ err }}</p>
      </form>
      <div class="foot">GOFREELLMAPI · self-hosted LLM gateway</div>
    </div>
  </div>
</template>
