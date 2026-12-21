<script setup lang="ts">
import { ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { auth, login, setup, forgot, reset } from '../stores/auth'
const { t } = useI18n()

const isSetup = () => auth.needsSetup
const email = ref('')
const password = ref('')
const setupCode = ref('')
const codeRequired = ref(false)
const showPwd = ref(false)
const err = ref('')
const busy = ref(false)
const attempted = ref(false)
const view = ref<'login' | 'forgot' | 'reset'>('login')
const resetCode = ref('')

const emailErr = () => (!email.value.trim() ? t('auth.required') : (isSetup() && !/^[^@\s]+@[^@\s]+\.[^@\s]+$/.test(email.value) ? t('auth.emailInvalid') : null))
const pwdErr = () => (!password.value ? t('auth.required') : (isSetup() && password.value.length < 8 ? t('auth.passwordMin', { min: 8 }) : null))

async function submit() {
  attempted.value = true; err.value = ''
  if (emailErr() || pwdErr()) return
  busy.value = true
  try {
    if (isSetup()) await setup(email.value, password.value, setupCode.value || undefined)
    else await login(email.value, password.value)
  } catch (e: any) {
    if (isSetup() && e?.code === 'setup_code_required') codeRequired.value = true
    err.value = e.message
  } finally { busy.value = false }
}
async function sendReset() {
  err.value = ''; busy.value = true
  try { await forgot(email.value); view.value = 'reset' }
  catch (e: any) { err.value = e.message } finally { busy.value = false }
}
async function doReset() {
  err.value = ''; busy.value = true
  try { await reset(resetCode.value, password.value) }
  catch (e: any) { err.value = e.message } finally { busy.value = false }
}
</script>
<template>
  <main class="auth-surface">
    <div class="auth-wrap">
      <div class="auth-brand">
        <div class="mark">G</div>
        <span>GOFREELLMAPI</span>
      </div>

      <div class="auth-card">
        <template v-if="view === 'login'">
          <h1>{{ isSetup() ? t('auth.createAccount') : t('auth.signIn') }}</h1>
          <p class="lead">{{ isSetup() ? t('auth.setupDesc') : t('auth.loginDesc') }}</p>
          <form @submit.prevent="submit">
            <div class="field">
              <label>{{ t('auth.email') }}</label>
              <input v-model="email" type="email" autocomplete="username" :placeholder="t('auth.emailPlaceholder')" :aria-invalid="attempted && !!emailErr()" />
              <span v-if="attempted && emailErr()" class="ferr">{{ emailErr() }}</span>
            </div>
            <div class="field">
              <label>{{ t('auth.password') }}</label>
              <div class="pwd">
                <input v-model="password" :type="showPwd ? 'text' : 'password'" :autocomplete="isSetup() ? 'new-password' : 'current-password'" :placeholder="isSetup() ? t('auth.passwordPlaceholderSetup') : t('auth.passwordPlaceholderLogin')" :aria-invalid="attempted && !!pwdErr()" />
                <button type="button" class="eye" @click="showPwd = !showPwd" :aria-label="showPwd ? 'hide' : 'show'">
                  <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8"><path v-if="!showPwd" d="M1 12s4-7 11-7 11 7 11 7-4 7-11 7S1 12 1 12z" stroke-linecap="round" stroke-linejoin="round"/><circle v-if="!showPwd" cx="12" cy="12" r="3"/><g v-else><path d="M17.94 17.94A10.07 10.07 0 0112 20c-7 0-11-8-11-8a18.45 18.45 0 015.06-5.94M1 1l22 22" stroke-linecap="round" stroke-linejoin="round"/></g></svg>
                </button>
              </div>
              <span v-if="attempted && pwdErr()" class="ferr">{{ pwdErr() }}</span>
            </div>
            <div v-if="codeRequired || (isSetup() && codeRequired)" class="field">
              <label>{{ t('auth.setupCode') }}</label>
              <input v-model="setupCode" :placeholder="t('auth.setupCodeHint')" />
            </div>
            <p v-if="err" class="err alert">{{ err }}</p>
            <button type="submit" class="primary" :disabled="busy">{{ busy ? (isSetup() ? t('auth.creating') : t('auth.signingIn')) : t('auth.submit') }}</button>
            <button v-if="!isSetup()" type="button" class="link" @click="view = 'forgot'">{{ t('auth.forgot') }}</button>
          </form>
        </template>

        <template v-else-if="view === 'forgot'">
          <h1>{{ t('auth.forgotTitle') }}</h1>
          <p class="lead">{{ t('auth.forgotDesc') }}</p>
          <form @submit.prevent="sendReset">
            <div class="field">
              <label>{{ t('auth.email') }}</label>
              <input v-model="email" type="email" :placeholder="t('auth.emailPlaceholder')" />
            </div>
            <p v-if="err" class="err alert">{{ err }}</p>
            <button type="submit" class="primary" :disabled="busy">{{ t('auth.sendCode') }}</button>
            <button type="button" class="link" @click="view = 'login'; err = ''">{{ t('auth.back') }}</button>
          </form>
        </template>

        <template v-else>
          <h1>{{ t('auth.forgotTitle') }}</h1>
          <form @submit.prevent="doReset">
            <div class="field">
              <label>{{ t('auth.resetCode') }}</label>
              <input v-model="resetCode" placeholder="ABCDEFGHIJ" />
            </div>
            <div class="field">
              <label>{{ t('auth.newPassword') }}</label>
              <input v-model="password" type="password" :placeholder="t('auth.passwordPlaceholderSetup')" />
            </div>
            <p v-if="err" class="err alert">{{ err }}</p>
            <button type="submit" class="primary" :disabled="busy">{{ t('auth.submit') }}</button>
            <button type="button" class="link" @click="view = 'login'; err = ''">{{ t('auth.back') }}</button>
          </form>
        </template>
      </div>
      <div class="auth-foot">GOFREELLMAPI · self-hosted LLM gateway</div>
    </div>
  </main>
</template>

<style scoped>
.auth-surface { min-height: 100vh; display: grid; place-items: center; padding: 40px 16px; background: var(--bg); }
.auth-wrap { width: 100%; max-width: 26rem; }
.auth-brand { display: flex; align-items: center; justify-content: center; gap: 10px; margin-bottom: 22px; }
.auth-brand .mark { width: 36px; height: 36px; border-radius: 10px; background: linear-gradient(135deg, var(--brand-2), var(--brand-dim)); display: grid; place-items: center; font-weight: 800; color: #fff; }
.auth-brand span { font-size: 18px; font-weight: 650; letter-spacing: -.01em; line-height: 1; }
.auth-card { background: var(--panel); border: 1px solid var(--border); border-radius: 20px; padding: 28px; box-shadow: var(--shadow); }
.auth-card h1 { font-size: 22px; font-weight: 650; text-align: left; }
.lead { color: var(--muted); font-size: 13.5px; margin: 6px 0 22px; text-align: left; }
form { display: flex; flex-direction: column; gap: 16px; }
.field { display: flex; flex-direction: column; gap: 6px; }
.field label { font-size: 12px; color: var(--muted); font-weight: 600; }
.pwd { position: relative; }
.pwd input { padding-right: 42px; }
.eye { position: absolute; right: 4px; top: 50%; transform: translateY(-50%); background: transparent; border: 0; width: 32px; height: 32px; padding: 0; color: var(--muted); } .eye svg { width: 18px; height: 18px; } .eye:hover { color: var(--text); background: transparent; }
.ferr { color: var(--bad); font-size: 12px; }
.alert { background: rgba(239,68,68,.1); border: 1px solid rgba(239,68,68,.4); border-radius: 9px; padding: 8px 11px; font-size: 12.5px; }
button.primary { height: 42px; margin-top: 2px; }
button.link { background: transparent; color: var(--muted); height: auto; padding: 4px; font-weight: 500; }
button.link:hover { background: transparent; color: var(--text); text-decoration: underline; }
.auth-foot { text-align: center; margin-top: 20px; font-size: 12px; color: var(--muted); }
</style>
