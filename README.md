# GOFREELLMAPI

[![Release](https://img.shields.io/github/v/release/isozone/gofreellmapi?label=release&color=blue)](https://github.com/isozone/gofreellmapi/releases/latest)
[![License: MIT](https://img.shields.io/badge/License-MIT-yellow.svg)](LICENSE)

**English | [简体中文](README.zh-CN.md)**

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

## Download & run (single file)

Prebuilt binaries are **fully self-contained** — the admin dashboard is embedded, so there is
nothing to install and no extra files. Grab the one for your platform from the
[latest release](https://github.com/isozone/gofreellmapi/releases):

| Platform | Archive |
|---|---|
| Linux x86_64 | `gofreellmapi-0.0.3-linux_amd64.tar.gz` |
| Linux arm64 | `gofreellmapi-0.0.3-linux_arm64.tar.gz` |
| macOS Intel | `gofreellmapi-0.0.3-darwin_amd64.tar.gz` |
| macOS Apple Silicon | `gofreellmapi-0.0.3-darwin_arm64.tar.gz` |
| Windows x86_64 | `gofreellmapi-0.0.3-windows_amd64.zip` |

```bash
# Linux / macOS — each archive contains the single 'gofreellmapi' binary
tar -xzf gofreellmapi-0.0.3-<os>_<arch>.tar.gz
chmod +x gofreellmapi && ./gofreellmapi -version

# Windows
unzip gofreellmapi-0.0.3-windows_amd64.zip && gofreellmapi.exe -version
```

Then open **http://localhost:8080**, complete setup (email + password), add provider keys, and
start routing. Verify a download with `sha256sum -c SHA256SUMS.txt` from the release page.

> On first run the gateway creates its database and a signing key in the current directory and
> prints a one-time setup code. Set `ENCRYPTION_KEY` to make secrets portable across machines.

## Build from source
Requires Go 1.24+ and Node. `go:embed` bundles the dashboard, so the result is a single binary:

```bash
cd web && npm install && npm run build && cd ..   # produces web/dist (embedded below)
go build -trimpath -ldflags="-s -w" -o gofreellmapi ./cmd/gofreellmapi
./gofreellmapi
```

Cross-compile any target with `CGO_ENABLED=0 GOOS=<os> GOARCH=<arch> go build ...` (pure-Go SQLite,
no cgo needed).

## Docker
A multi-stage build produces a small distroless image (dashboard included):

```bash
docker build -t gofreellmapi .
docker run -p 8080:8080 \
  -v gofreellmapi-data:/data \
  -e DB_PATH=/data/gofreellmapi.db \
  -e ENCRYPTION_KEY=<64-hex> \
  gofreellmapi
```
Then open http://localhost:8080. **Persist** the database and set a stable `ENCRYPTION_KEY` (32-byte
hex) so encrypted provider keys survive container restarts; without a volume the default `DB_PATH=/tmp/...`
is ephemeral.

## Configuration
Every knob has a safe default; see `.env.example`. Highlights:

| Variable | Default | Purpose |
|---|---|---|
| `ADDR` | `:8080` | Listen address |
| `STATIC_DIR` | embedded | Serve dashboard from disk instead of the embedded copy |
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
