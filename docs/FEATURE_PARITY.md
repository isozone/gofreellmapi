# GOFREELLMAPI — Full parity checklist vs llmfree (Node)

Goal: reimplement **all** llmfree capabilities in Go + Vue 3. Legend: [ ] todo, [~] partial, [x] done.

## API surfaces
- [~] POST /v1/chat/completions (stream + non-stream)  ← scaffold done, needs DB providers
- [ ] POST /v1/responses (Codex)
- [ ] POST /v1/completions (legacy text)
- [ ] POST /v1/embeddings  + rerank
- [ ] POST /v1/images/generations + /v1/images/edits
- [ ] POST /v1/videos/generations (async) + poll
- [ ] POST /v1/audio/speech + /v1/audio/transcriptions
- [ ] GET  /v1/models (+ /v1/models/:id)
- [ ] POST /v1/messages (Anthropic wire) + /v1/messages/count_tokens
- [ ] /v1beta (Gemini: generateContent, stream, countTokens, list)
- [ ] Ollama emulation (/api/chat,/api/generate,/api/tags,/api/version,/api/show,/api/embeddings)
- [ ] /mcp (gateway introspection) + /v1/docs (OpenAPI viewer)

## Routing
- [~] fallback chain + per-provider cooldown/bench + first-byte/retry budgets
- [ ] 7 strategies (priority/balanced/smartest/fastest/reliable/custom/decision) + scoring
- [ ] unified models (same id across providers) + strict in-group failover
- [ ] named profiles (fallback chains) + auto:<profile>
- [ ] fusion (multi-model fan-out + judge)
- [ ] per-key rate tracking RPM/RPD/TPM/TPD + learned ceilings
- [ ] sticky sessions + context handoff
- [ ] prompt compression pipeline (opt-in)
- [ ] model discovery / retirement / egress & proxy (socks) / response cache

## Providers (74+ adapters) — port from llmfree/server/src/providers
- [x] generic OpenAI-compatible (covers Agnes + many)
- [ ] per-provider bespoke quirks (Anthropic/Gemini/Ollama/media/NIM/etc.)

## Security / auth
- [ ] AES-256-GCM key storage; unified bearer token
- [ ] admin auth (email/password) + OIDC; dashboard session
- [ ] key export/import; log redaction; SSRF guards; rate limiting

## Catalog
- [ ] signed multi-source fetch + Ed25519 verify + union merge by priority
- [ ] local re-sign + serve /v1/latest (this instance as a source)
- [ ] scheduled + manual sync; sync state UI

## Dashboard (Vue 3) — port React UI
- [ ] Models(chat/image/video/audio/embeddings/search/decision/fusion), Keys, Agents,
      Analytics, Logs, Catalog, Settings; command palette; themes; auth gate
- [ ] i18n (60 locales) + RTL

## Delivery
- [ ] CLI (setup-*, launch, doctor, keys)
- [ ] Desktop (Electron tray + popover)
- [ ] Docker / single-binary, backups, health checks, declarative config
- [ ] data migration from the Node build (keys/models/settings) + cut-over
