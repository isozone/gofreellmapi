# GOFREELLMAPI Roadmap (target: full llmfree parity)

This is a **program, not a task** — full parity with llmfree (74+ providers, every API
surface, dashboard, i18n, cli, desktop) is a large multi-phase build. We go phase by phase,
keep the working Node build live, and cut over only at parity. See FEATURE_PARITY.md.

- [x] **P0** Go gateway scaffold (config/provider/router/api), OpenAI-compat adapter,
      SSE + non-stream, cooldown + budgets, graceful shutdown; Vue3 skeleton. Builds & proxies Agnes.
- [x] **P1** Persistence (pure-Go SQLite, WAL, pooled conns) + repository; keys AES-256-GCM;
      unified token; bcrypt admin bootstrap + session auth; /v1 unified-token guard; /v1/models.
- [x] **P2** Multi-source catalog: full document schema (chat/media/embedding/transcription/
      video/search/decision + quirks), Ed25519 verify per source + local re-sign, union merge
      (priority first-writer-wins, user rows + tombstones win, prune absent), CRUD API + Vue UI,
      manual sync, node serves /v1/latest as a source.
- [~] **P3** Operations surface: providers/keys/models admin CRUD + live reload, request logging
      + stats, embedded/static dashboard serving, GOFREELLMAPI_ env prefix. **Routing parity
      still open**: strategies/scoring, unified models, profiles, fusion, per-key rate tracking,
      sticky + handoff, compression, discovery/retirement.
- [~] **P4** Surfaces: **done — /v1/embeddings, /v1/images/generations, /v1/videos (async
      create + poll, jobs persisted), Anthropic /v1/messages (non-stream + SSE with
      message_start/content_block_delta/message_stop event translation), legacy
      /v1/completions**, **OpenAI Responses /v1/responses (string|array input, output
      blocks + output_text, SSE lifecycle events)**, **Gemini /v1beta (models list +
       :generateContent + :streamGenerateContent)**, **audio /v1/audio/speech (TTS raw bytes)
       + /v1/audio/transcriptions (STT multipart)** — all routed by capability + cooldown +
       request logging; unified token now also accepted via the Anthropic-style `x-api-key` header.
       **Open:** MCP. **Ollama emulation done**; **web search done**
       (POST /v1/search via parallel + keenable adapters, priority fallback)
       (/api/tags, /api/version, /api/chat, /api/generate, NDJSON stream). **Response cache done** (non-stream, TTL,
       stats, purge).
- [ ] **P5** Provider adapters: port the 74+ (bespoke quirks) — largest chunk, incremental.
- [ ] **P6** Dashboard parity (Vue3): all pages, analytics, logs, settings, i18n(60), RTL.
- [ ] **P7** CLI + Desktop + Docker + backups + declarative config.
- [x] **P8** Migrated 14 keys + full catalog from Node; **CUT OVER :8001 to Go** (Node
      stopped, preserved for rollback). Boot-persistent via systemd. See docs/MIGRATION.md.
- [x] **P7 (partial)** Backups (VACUUM INTO) + declarative config + 7-language i18n +
      dashboard pages (Analytics/Models/Catalog/Operations/Logs/Settings/Profiles).
      Remaining P7 niceties: CLI, Electron desktop, quota/usage page, auto-key-refresh.
