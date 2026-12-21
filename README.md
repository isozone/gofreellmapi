# GOFREELLMAPI

A from-scratch, fully self-hostable **OpenAI-compatible multi-provider LLM gateway** in **Go + Vue 3**.
No gating, no paid tier, no telemetry — you control the catalog, the providers, the keys, and the routing.

It exposes one unified API key in front of many upstream providers (OpenAI-compatible, Anthropic,
Gemini, and Ollama dialects), with signed multi-source model catalogs, per-key quotas, health
checks, request logging/analytics, and a built-in admin dashboard.

## Features
- **Unified OpenAI-compatible surface**: `POST /v1/chat/completions` (stream + non-stream), `GET /v1/models`, plus dialects:
  Anthropic (`/v1/messages`), OpenAI Responses (`/v1/responses`), legacy Completions (`/v1/completions`),
  Gemini (`/v1beta`), Ollama (`/api/*`), and an MCP endpoint (`/mcp`).
- **Media**: embeddings, image generation, async video jobs, TTS + speech-to-text.
- **Smart routing**: per-provider cooldown/bench, first-byte watchdog, retry budget, monthly request/token
  caps per key, and `model:"auto"` selection ordered by model quality rank.
- **Fusion**: virtual `model:"fusion"` fans a prompt out to a panel of models in parallel and synthesizes
  (or best-of) a single answer — non-streaming and streaming.
- **Signed catalog**: multi-source Ed25519-signed model feeds merged by priority; operator edits and
  tombstones win; upstream-EOL retirement is reversible.
- **Model discovery**: probe a platform's `/models` and register discovered chat models.
- **Key management**: encrypted-at-rest provider keys (AES-256-GCM), health check-all, per-key egress
  proxy, password-protected export (JSON/ENV/CSV) and import.
- **Operations**: request logs, analytics, response cache, config backups, client profiles, i18n.
- **Dashboard**: self-hosted Vue 3 admin (light Stripe theme), Chinese-first UI.

## Quick start
```bash
# backend
go build -o bin/gofreellmapi ./cmd/gofreellmapi
ADDR=:8001 ./bin/gofreellmapi            # first run prints a setup code for the admin account

# dashboard
cd web && npm install && npm run build    # serve web/dist via the gateway (STATIC_DIR)
```
Then open the dashboard, complete setup (email + password), add provider keys, and sync a catalog.

## Configuration
Every knob has a safe default; see `.env.example`. Highlights:

| Variable | Default | Purpose |
|---|---|---|
| `ADDR` | `:8080` | Listen address |
| `ENCRYPTION_KEY` | auto-generated | 32-byte key for secrets at rest |
| `ADMIN_PASSWORD` | setup flow | First admin password |
| `UPSTREAM_TIMEOUT_MS` | `60000` | Per-provider upstream timeout |
| `FIRST_BYTE_BUDGET_MS` | `12000` | Time-to-first-byte before failover |
| `RETRY_BUDGET_MS` | `60000` | Total selection budget across candidates |
| `ATTEMPT_BUDGET_MS` | `30000` | Per-attempt cap for non-streaming calls |

## Architecture & docs
- `docs/ARCHITECTURE.md` — package layout and request flow.
- `docs/FEATURE_PARITY.md` — capability matrix.
- `docs/ROADMAP.md` — planned work.

## Development
```bash
go test ./...
cd web && npm run dev   # Vite dev server + vue-tsc typecheck
```

## License
See [LICENSE](LICENSE).
