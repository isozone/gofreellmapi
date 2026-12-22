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

const emailErr = () => (!email.value.trim() ? t('auth.required') : (isSetup() && !/^[^@\s]+@[^\s]+\.[^\s]+$/.test(email.value) ? t('auth.emailInvalid') : null))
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
  <main class="auth-landing">
    <!-- Left: brand + product story -->
    <section class="brand-pane">
      <div class="brand-inner">
        <div class="brand-mark">
          <span class="mark-dot"></span>
          <span class="mark-name">GOFREELLMAPI</span>
          <span class="mark-sub">LLM Gateway</span>
        </div>

        <h1 class="hero">{{ t('auth.landing.heroTitle') }}</h1>
        <p class="hero-sub">{{ t('auth.landing.heroSub') }}</p>

        <ul class="feats">
          <li><span class="f-ico f1">⌁</span><div><b>{{ t('auth.landing.f1t') }}</b><small>{{ t('auth.landing.f1d') }}</small></div></li>
          <li><span class="f-ico f2">⇄</span><div><b>{{ t('auth.landing.f2t') }}</b><small>{{ t('auth.landing.f2d') }}</small></div></li>
          <li><span class="f-ico f3">◎</span><div><b>{{ t('auth.landing.f3t') }}</b><small>{{ t('auth.landing.f3d') }}</small></div></li>
        </ul>

        <div class="brand-foot">{{ t('auth.landing.ctaNote') }}</div>
      </div>
    </section>

    <!-- Right: auth card -->
    <section class="auth-pane">
      <div class="auth-card">
        <div class="card-head">
          <div>
            <h2>{{ view === 'login' ? (isSetup() ? t('auth.createAccount') : t('auth.signIn')) : t('auth.forgotTitle') }}</h2>
            <p>{{ view === 'reset' ? t('auth.forgotDesc') : (isSetup() ? t('auth.setupDesc') : t('auth.loginDesc')) }}</p>
          </div>
          <button v-if="view === 'login'" class="ghost" @click="sendReset">{{ t('auth.forgot') }}</button>
        </div>

        <form @submit.prevent="view === 'login' ? submit() : doReset()" novalidate>
          <label v-if="isSetup() && view === 'login'" class="field">
            <span>{{ t('auth.setupCode') }}</span>
            <input v-model="setupCode" :placeholder="t('auth.setupCodeHint')" autocomplete="off" />
          </label>

          <label v-if="view === 'reset'" class="field">
            <span>{{ t('auth.resetCode') }}</span>
            <input v-model="resetCode" :placeholder="t('auth.resetCode')" autocomplete="off" />
          </label>

          <label v-if="view !== 'reset'" class="field">
            <span>{{ t('auth.email') }}</span>
            <input v-model="email" :placeholder="t('auth.emailPlaceholder')" autocomplete="email" :class="{ err: attempted && !!emailErr() }" />
            <small v-if="attempted && emailErr()">{{ emailErr() }}</small>
          </label>

          <label class="field">
            <span>{{ t('auth.newPassword') }}</span>
            <div class="pwd">
              <input v-model="password" :type="showPwd ? 'text' : 'password'" :placeholder="view === 'reset' ? t('auth.newPassword') : (isSetup() ? t('auth.passwordPlaceholderSetup') : t('auth.passwordPlaceholderLogin'))" autocomplete="current-password" :class="{ err: attempted && !!pwdErr() }" />
              <button type="button" class="toggle" @click="showPwd = !showPwd">{{ showPwd ? 'Hide' : 'Show' }}</button>
            </div>
            <small v-if="attempted && pwdErr()">{{ pwdErr() }}</small>
          </label>

          <p v-if="err" class="err">{{ err }}</p>

          <button class="primary" :disabled="busy">
            {{ view === 'reset' ? (busy ? 'Saving…' : 'Save new password') : (isSetup() ? (busy ? t('auth.creating') : t('auth.submit')) : (busy ? t('auth.signingIn') : t('auth.submit'))) }}
          </button>
        </form>

        <button v-if="view !== 'login'" class="back" @click="view = 'login'">← {{ t('auth.back') }}</button>
        <p class="card-note">{{ t('auth.landing.ctaNote') }}</p>
      </div>
    </section>
  </main>
</template>

<style scoped>
.auth-landing { min-height: 100vh; display: grid; grid-template-columns: minmax(0,1fr) minmax(0,460px); }
@media (max-width: 900px) { .auth-landing { grid-template-columns: 1fr; } .brand-pane { display: none; } }

/* Brand pane */
.brand-pane { position: relative; overflow: hidden; display: flex; align-items: center; padding: 56px; background: radial-gradient(1200px 600px at 20% -10%, rgba(99,102,241,.35), transparent 60%), radial-gradient(900px 500px at 100% 120%, rgba(56,189,248,.28), transparent 60%), #0b1020; color: #e6ebff; }
.brand-pane::after { content:''; position:absolute; inset:0; background-image: radial-gradient(rgba(255,255,255,.05) 1px, transparent 1px); background-size: 22px 22px; pointer-events:none; mask-image: radial-gradient(closest-side at 30% 40%, #000, transparent 80%); }
.brand-inner { position: relative; z-index:1; max-width: 460px; }

.brand-mark { display:flex; align-items:center; gap:10px; margin-bottom: 34px; }
.mark-dot { width: 30px; height:30px; border-radius: 9px; background: linear-gradient(135deg,#6366f1,#38bdf8); box-shadow: 0 6px 20px rgba(99,102,241,.5); display:grid; place-items:center; font-weight:800; color:#fff; font-size: 13px; }
.mark-name { font-weight: 800; letter-spacing: .06em; font-size: 17px; }
.mark-sub { font-size: 11px; color:#8b96c9; border:1px solid rgba(255,255,255,.16); border-radius: 999px; padding: 2px 9px; }

.hero { font-size: 40px; line-height: 1.1; font-weight: 800; margin: 0 0 14px; background: linear-gradient(90deg,#fff,#c7d2ff); -webkit-background-clip: text; background-clip: text; color: transparent; }
.hero-sub { font-size: 15px; line-height: 1.6; color: #a7b0d8; margin: 0 0 30px; }

.feats { list-style:none; margin:0; padding:0; display:flex; flex-direction:column; gap:16px; }
.feats li { display:flex; gap:13px; align-items:flex-start; }
.feats b { font-size:14px; color:#eef1ff; display:block; margin-bottom:2px; }
.feats small { font-size:12.5px; color:#8b96c9; line-height:1.45; }
.f-ico { flex:0 0 34px; width:34px; height:34px; border-radius:10px; display:grid; place-items:center; font-size:15px; font-weight:700; }
.f-ico.f1 { background: rgba(99,102,241,.22); color:#a5b4fc; }
.f-ico.f2 { background: rgba(56,189,248,.2); color:#7dd3fc; }
.f-ico.f3 { background: rgba(52,211,153,.18); color:#86efac; }

.brand-foot { margin-top: 40px; font-size: 12.5px; color:#6b76a3; }

/* Auth pane */
.auth-pane { display:flex; align-items:center; justify-content:center; padding: 40px 24px; background: var(--bg, #f6f7fb); color: var(--text, #0f172a); }
.auth-card { width: 100%; max-width: 384px; background: var(--panel, #fff); border: 1px solid var(--border, #e5e7ef); border-radius: 18px; padding: 30px 28px; box-shadow: 0 24px 60px rgba(15,23,42,.08); }

.card-head { display:flex; align-items:flex-start; justify-content:space-between; gap: 14px; margin-bottom: 20px; }
.card-head h2 { font-size: 22px; font-weight: 800; margin: 0 0 5px; }
.card-head p { font-size: 13px; color: var(--muted, #64748b); margin: 0; line-height:1.5; }
button.ghost { background: transparent; border: 0; color: var(--muted, #64748b); font: inherit; font-size: 12.5px; cursor: pointer; padding: 4px 6px; border-radius: 6px; }
button.ghost:hover { color: var(--text, #0f172a); background: rgba(0,0,0,.04); }

.field { display:block; margin-bottom: 14px; }
.field > span { display:block; font-size: 12.5px; font-weight: 600; color: var(--text, #0f172a); margin-bottom: 6px; }
.field input { width:100%; height:42px; border:1px solid var(--border, #d7dbe8); border-radius:10px; padding: 0 12px; font: inherit; font-size:14px; background: var(--bg, #f6f7fb); color: var(--text); outline: none; transition: border-color .15s, box-shadow .15s; }
.field input:focus { border-color: #6366f1; box-shadow: 0 0 0 3px rgba(99,102,241,.16); background: var(--panel, #fff); }
.field input.err { border-color: rgba(239,68,68,.55); }
.field small { display:block; margin-top: 5px; font-size: 11.5px; color: #ef4444; }

.pwd { position: relative; }
.pwd input { padding-inline-end: 58px; }
.toggle { position:absolute; inset-inline-end: 8px; top:50%; transform: translateY(-50%); background: transparent; border:0; color: var(--muted, #64748b); font-size: 12px; cursor: pointer; padding: 4px 6px; }
.toggle:hover { color: var(--text, #0f172a); }

.err { display:block; font-size: 12.5px; color: #ef4444; background: rgba(239,68,68,.08); border: 1px solid rgba(239,68,68,.28); border-radius: 9px; padding: 8px 11px; margin-bottom: 8px; }

button.primary { width:100%; height: 44px; border:0; border-radius: 11px; background: linear-gradient(135deg,#6366f1,#4f46e5); color:#fff; font: inherit; font-weight: 700; font-size: 14px; cursor: pointer; box-shadow: 0 10px 24px rgba(99,102,241,.35); transition: transform .12s, box-shadow .12s; }
button.primary:hover:not(:disabled) { transform: translateY(-1px); box-shadow: 0 14px 30px rgba(99,102,241,.42); }
button.primary:disabled { opacity: .7; cursor: wait; }

button.back { display:block; width:100%; text-align:start; margin-top: 12px; background:transparent; border:0; color: var(--muted, #64748b); font: inherit; font-size: 13px; cursor: pointer; padding: 6px; }
button.back:hover { color: var(--text, #0f172a); }

.card-note { text-align:center; margin-top: 18px; font-size: 12px; color: var(--muted, #64748b); display:none; }
@media (max-width: 900px) { .card-note { display:block; } }
</style>