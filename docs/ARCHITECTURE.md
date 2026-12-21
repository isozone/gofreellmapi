# GOFREELLMAPI Architecture

## Request path (data plane)
client → `api` (mux) → `router.Pick(model)` (skip benched) → `provider.OpenAICompat` → upstream.
- **Concurrency**: goroutine-per-request; one shared `http.Transport` per adapter with
  `MaxIdleConnsPerHost`, keep-alive dials, HTTP/2. No global locks on the hot path.
- **Backpressure/timeouts**: per-attempt **first-byte budget** (default 12s) aborts a stalled
  upstream and fails over; a **total retry budget** (default 20s) bounds the whole chain —
  this is the exact tuning that fixed the Node build's 30–78s tails.
- **Cooldown**: transient failures bench a provider for a window; CooldownProbe-style recovery.
- **Streaming**: SSE with early header flush + `: keepalive` comments until first real byte,
  so intermediaries don't idle-close during reasoning.

## Control plane (to build)
- **Store**: SQLite (pure-Go `modernc.org/sqlite`, WAL) behind a repository interface so
  Postgres is a drop-in for multi-instance scale-out. Holds: providers/keys (AES-256-GCM),
  models, catalog sources, settings, request log/analytics.
- **Providers**: `Provider` interface; an OpenAI-compatible adapter covers most free tiers +
  Agnes + custom; bespoke adapters only where the wire differs (Anthropic/Gemini/Ollama/media).
- **Catalog (multi-source)**: `settings.catalog_sources = [{name, baseUrl, publicKey, priority, enabled}]`;
  sync fetches each `/v1/latest`, verifies with its own Ed25519 key, **merges by union with
  priority arbitration** on `platform:model_id`, applies; this instance can re-sign + serve
  `/v1/latest` as a source for downstream installs.
- **Auth**: admin (email/password + optional OIDC) issues a dashboard session; a single
  unified bearer token authorizes `/v1/*`.
- **Observability**: structured logs, `/metrics` (Prometheus), request log with per-model stats.

## Naming
Module/import path is lowercase `gofreellmapi` (Go convention); the product/brand is
**GOFREELLMAPI**. Env prefix `GOFREELLMAPI_*`.
