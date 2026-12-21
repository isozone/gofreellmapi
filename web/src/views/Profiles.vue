<script setup lang="ts">
import { onMounted, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import {
  clearToken, createProfile, deleteProfile, getToken, listAdminModels, listProfiles,
  login, setProfileModels, getProfileModels, type AdminModel, type Profile,
} from '../api'
const { t } = useI18n()

const authed = ref(true)
function onLogin() { authed.value = true; load() }
const email = ref('')
const password = ref('')
const err = ref('')
const msg = ref('')
const busy = ref(false)
const profiles = ref<Profile[]>([])
const allModels = ref<AdminModel[]>([])
const newName = ref('')
const newEmoji = ref('')
const editing = ref<number | null>(null)
const selected = ref<number[]>([])       // model DB ids, order = priority
const candidate = ref<number>(0)

async function load() {
  try {
    const [p, m] = await Promise.all([listProfiles(), listAdminModels()])
    profiles.value = p.profiles || []
    allModels.value = m.models || []
  } catch (e) { err.value = String(e) }
}
async function doLogin() {
  busy.value = true; err.value = ''
  try { const r = await login(email.value, password.value); localStorage.setItem('gofreellmapi.session', r.token); authed.value = true; await load() }
  catch (e) { err.value = String(e) } finally { busy.value = false }
}
async function add() {
  if (!newName.value) return
  busy.value = true; err.value = ''
  try { await createProfile({ name: newName.value, emoji: newEmoji.value }); newName.value = ''; newEmoji.value = ''; await load() }
  catch (e) { err.value = String(e) } finally { busy.value = false }
}
async function del(id: number) {
  if (!confirm(t('profiles.del') + '?')) return
  busy.value = true
  try { await deleteProfile(id); if (editing.value === id) editing.value = null; await load() }
  catch (e) { err.value = String(e) } finally { busy.value = false }
}
async function editModels(p: Profile) {
  err.value = ''; msg.value = ''
  editing.value = p.ID
  const pm = await getProfileModels(p.ID)
  selected.value = (pm.models || []).map(x => x.ModelDBID)
}
function addCandidate() {
  const id = Number(candidate.value)
  if (id && !selected.value.includes(id)) selected.value = [...selected.value, id]
  candidate.value = 0
}
function remove(i: number) { selected.value = selected.value.filter((_, k) => k !== i) }
function move(i: number, dir: number) {
  const j = i + dir
  if (j < 0 || j >= selected.value.length) return
  const a = [...selected.value]; [a[i], a[j]] = [a[j], a[i]]; selected.value = a
}
function label(id: number) { const m = allModels.value.find(x => x.ID === id); return m ? `${m.Platform}/${m.ModelID}` : `#${id}` }
async function saveModels() {
  if (editing.value == null) return
  busy.value = true; err.value = ''
  try { await setProfileModels(editing.value, selected.value); msg.value = t('profiles.saved'); await load() }
  catch (e) { err.value = String(e) } finally { busy.value = false }
}
onMounted(() => { if (authed.value) load() })
</script>

<template>
  <section class="page">
    <template v-if="authed">
    <h2>{{ t('profiles.title') }}</h2>
    <p class="muted">{{ t('profiles.summary') }}</p>
    
      <p v-if="err" class="err">{{ err }}</p>
      <div class="card">
        <h3>{{ t('profiles.create') }}</h3>
        <div class="add">
          <input v-model="newName" :placeholder="t('profiles.name')" />
          <input v-model="newEmoji" :placeholder="t('profiles.emoji')" style="max-width:80px" />
          <button :disabled="busy || !newName" @click="add">{{ t('profiles.addBtn') }}</button>
        </div>
      </div>
      <div class="table-wrap"><table>
        <thead><tr><th></th><th>{{ t('profiles.name') }}</th><th>{{ t('profiles.models') }}</th><th></th></tr></thead>
        <tbody>
          <tr v-for="p in profiles" :key="p.ID">
            <td>{{ p.Emoji }}</td>
            <td>{{ p.Name }} <span v-if="p.IsFavorite">★</span></td>
            <td>{{ p.ModelCount }}</td>
            <td class="row-actions">
              <button class="ghost" @click="editModels(p)">{{ t('profiles.editModels') }}</button>
              <button class="ghost" @click="del(p.ID)">{{ t('profiles.del') }}</button>
            </td>
          </tr>
          <tr v-if="!profiles.length"><td colspan="4" class="muted">{{ t('profiles.empty') }}</td></tr>
        </tbody>
      </table></div>

      <div class="card" v-if="editing != null">
        <h3>{{ t('profiles.editModels') }}</h3>
        <p v-if="msg" class="ok">{{ msg }}</p>
        <div class="pick">
          <select v-model.number="candidate">
            <option :value="0">{{ t('profiles.pick') }}</option>
            <option v-for="m in allModels" :key="m.ID" :value="m.ID">{{ m.Platform }}/{{ m.ModelID }}</option>
          </select>
          <button class="ghost" @click="addCandidate" :disabled="!candidate">+ {{ t('profiles.selected') }}</button>
        </div>
        <ol class="sel">
          <li v-for="(id, i) in selected" :key="id">
            <span>{{ label(id) }}</span>
            <span class="ord">
              <button class="ghost" :disabled="i === 0" @click="move(i, -1)">↑</button>
              <button class="ghost" :disabled="i === selected.length - 1" @click="move(i, 1)">↓</button>
              <button class="ghost" @click="remove(i)">×</button>
            </span>
          </li>
        </ol>
        <button :disabled="busy" @click="saveModels">{{ t('profiles.save') }}</button>
      </div>
    </template>
  </section>
</template>

