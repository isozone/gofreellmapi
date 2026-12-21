<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import { onMounted, ref } from 'vue'
import { clearToken, getSettings, getToken, login, putSettings, type SettingsOut } from '../api'
import LoginCard from '../components/LoginCard.vue'
const { t } = useI18n()

const authed = ref(true)
function onLogin() { authed.value = true; load() }
const email = ref('')
const password = ref('')
const s = ref<SettingsOut | null>(null)
const err = ref('')
const msg = ref('')
const busy = ref(false)
const showToken = ref(false)
const cacheOn = ref(true)
const cacheTTL = ref(300)

async function load() {
  try {
    s.value = await getSettings()
    cacheOn.value = s.value.cache_enabled
    cacheTTL.value = s.value.cache_ttl_sec
  } catch (e) { err.value = String(e) }
}
async function doLogin() {
  busy.value = true; err.value = ''
  try { const r = await login(email.value, password.value); localStorage.setItem('gofreellmapi.session', r.token); authed.value = true; await load() }
  catch (e) { err.value = String(e) } finally { busy.value = false }
}
async function save() {
  busy.value = true; err.value = ''; msg.value = ''
  try { await putSettings({ cache_enabled: cacheOn.value, cache_ttl_sec: cacheTTL.value }); msg.value = t('settings.applied'); await load() }
  catch (e) { err.value = String(e) } finally { busy.value = false }
}
function copy(v?: string) { if (v) navigator.clipboard.writeText(v) }
onMounted(() => { if (authed.value) load() })
</script>

<template>
  <section class="page">
    <template v-if="authed">
    <h2>{{ t("settings.title") }}</h2>
    
      <p v-if="err" class="err">{{ err }}</p>
      <p v-if="msg" class="ok">{{ msg }}</p>

      <div class="card" v-if="s">
        <h3>{{ t("settings.cacheTitle") }}</h3>
        <label class="chk"><input type="checkbox" v-model="cacheOn" /> Enabled</label>
        <label>{{ t("settings.ttl") }} <input type="number" v-model.number="cacheTTL" min="1" style="width:120px" /></label>
        <button :disabled="busy" @click="save">{{ t("common.apply") }}</button>
      </div>

      <div class="card" v-if="s">
        <h3>{{ t("settings.gatewayKey") }}</h3>
        <p class="muted">{{ t("settings.gatewayKeyHint") }}</p>
        <code>{{ showToken ? s.unified_token : s.unified_token.slice(0,12) + '••••••••••••••••' }}</code>
        <button class="ghost" @click="showToken = !showToken">{{ showToken ? t('settings.hide') : t('settings.reveal') }}</button>
        <button class="ghost" @click="copy(s!.unified_token)">{{ t("common.copy") }}</button>
      </div>

      <div class="card" v-if="s">
        <h3>{{ t("settings.catalog") }}</h3>
        <p>{{ t("settings.catalogVersion") }}: <b>{{ s.catalog_version || '—' }}</b> · {{ t("settings.catalogPublished") }}: <b>{{ s.catalog_published ? t('catalog.yes') : t('catalog.no') }}</b></p>
        <div v-if="s.catalog_public_key">
          <textarea readonly rows="4" spellcheck="false">{{ s.catalog_public_key }}</textarea>
          <button class="ghost" @click="copy(s!.catalog_public_key)">{{ t("settings.copyPub") }}</button>
        </div>
      </div>

      <div class="card" v-if="s">
        <h3>{{ t("settings.inventory") }}</h3>
        <div class="grid">
          <div><b>{{ s.providers_live }}</b> {{ t("settings.providersLive") }}</div>
          <div><b>{{ s.counts.models }}</b> {{ t("settings.models") }} ({{ s.counts.enabled }} enabled)</div>
          <div><b>{{ s.counts.media }}</b> {{ t("settings.media") }}</div>
          <div><b>{{ s.counts.embeddings }}</b> {{ t("settings.embeddings") }}</div>
          <div><b>{{ s.counts.keys }}</b> {{ t("settings.activeKeys") }}</div>
          <div><b>{{ s.counts.sources }}</b> {{ t("settings.sources") }}</div>
        </div>
      </div>
    </template>
  </section>
</template>

