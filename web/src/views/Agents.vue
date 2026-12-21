<script setup lang="ts">
import { ref } from 'vue'
import { useI18n } from 'vue-i18n'
const { t } = useI18n()
const origin = typeof window !== 'undefined' ? window.location.origin : ''
const copied = ref('')
function copy(k: string, v: string) { navigator.clipboard.writeText(v); copied.value = k }
const endpoints = [
  { k: 'OpenAI Chat', v: `${origin}/v1/chat/completions` },
  { k: 'OpenAI Responses', v: `${origin}/v1/responses` },
  { k: 'Anthropic Messages', v: `${origin}/v1/messages` },
  { k: 'Gemini', v: `${origin}/v1beta/models/{model}:generateContent` },
  { k: 'Ollama', v: `${origin}/api/chat` },
  { k: 'MCP', v: `${origin}/mcp` },
]
</script>
<template>
  <section class="page">
    <div class="page-head"><div><h2>{{ t('nav.agents') }}</h2><p class="sub">{{ t('agents.sub') }}</p></div></div>
    <div class="card">
      <h3>{{ t('agents.endpoints') }}</h3>
      <div class="table-wrap">
        <table>
          <tbody>
            <tr v-for="e in endpoints" :key="e.k">
              <td>{{ e.k }}</td>
              <td><code class="truncate">{{ e.v }}</code></td>
              <td class="row-actions"><button class="ghost sm" @click="copy(e.k, e.v)">{{ t('common.copy') }}</button></td>
            </tr>
          </tbody>
        </table>
      </div>
      <p class="muted" style="margin-top:10px">{{ t('agents.authHint') }}</p>
    </div>
  </section>
</template>
