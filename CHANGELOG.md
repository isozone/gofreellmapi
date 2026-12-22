# Changelog

Format: [Keep a Changelog](https://keepachangelog.com) + [semantic versioning](https://semver.org).
Gateway version is injected at build time (`-ldflags -X main.version=…`); the `-version` flag prints it.

## [0.0.3] — 2026-12-22

### Added
- Shared fake-upstream test harness (`internal/provider/fakeupstream_test.go`) for httptest-based adapter tests: `newFakeUpstream` records path, query, headers and body; `writeJSONResponse` writes a JSON response with a given status. All new tests run fully offline against in-process servers.
- `internal/provider/httpclient.go`: `sharedTransport` (pooled connections, TLS 1.2 minimum, HTTP/2 enabled) + `newAdapterClient(timeout)` — a single shared `http.Client` factory for all bespoke adapters, replacing per-call `&http.Client{}` that opened and discarded transports on every request.
- Per-adapter chat-path test coverage: aclide (success, HTTP error, API code error, decode error, stream success/no-finish/context-cancel), jamai, puter, sail, google (5-platform SSE `?alt=sse` stream), openai-compat (success, stream, context-cancel, timeout) — provider package statement coverage raised from ~9% to 66%.

### Changed
- Bespoke adapters (`aclide`, `google`, `puter`, `sail`, `hfspaces`) now hold an adapter-scoped `*http.Client` field (`s.http`, `g.http`, etc.) instead of creating a new `&http.Client{}` per call. Sail's long-poll client reuses the same instance. `google.go` retains its dedicated 30 s image-fetch client (correct — it is bounded by image size, not by the adapter timeout).
- `WithTestBase(u string)` added to `Aclide`, `Jamai`, `Puter`, `Sail` and `Google` so unit tests can redirect every adapter to an in-process httptest server without touching the real base URL.

### Fixed
- `puter.go` `Stream`: added a missing `resp.StatusCode >= 400` guard — 4xx/5xx responses were previously treated as normal SSE and silently returned a truncated stream instead of an error.

## [0.0.4] — upcoming

### Added
- `GET /metrics` endpoint exposing Prometheus text-format request metrics (total, 5xx, in-flight, per-route+status-class, duration, uptime) with **zero external dependencies** — no `prometheus/client` pulled in, consistent with the project's minimal-dependency policy.
- `X-Request-ID` middleware: every response echoes a request id (forwarded from the client if present, otherwise generated) so a user-reported failure can be traced back to a single request in the terminal log.
- Per-IP brute-force throttle on `/api/auth/login` and `/api/auth/setup` (`auth.LoginRateLimiter`): after 5 failures in 10 min the IP is locked out for 15 min, with a `Retry-After` header on 429 responses.
- Operations dashboard gained a **Metrics** card with a live preview + "copy curl" scrape target.

### Security
- Fixed a regression from 0.0.3: the unknown-account login path actually called `auth.BurnPasswordCheck(password)` — the call was missing before, so timing still disclosed which emails exist.

### Fixed
- `serveStatic` 404'd every page: the path-traversal guard required an absolute prefix, but the default `StaticDir` is relative (`web/dist`), so the single-binary gateway returned 404 for `/` and every route. `SetStatic` now resolves the directory to an absolute path.
- `vue-tsc` build now runs `--noEmit` (tsconfig sets `noEmit`), so the `web/src/**/*.js` build artifacts that kept reappearing next to the `.vue`/`.ts` sources no longer regenerate.

## [0.0.2]

### Added
- RTL support (Arabic / Hebrew locales, `dir` flipping, mirrored layout).
- Commercial-quality split-screen login/setup page (dark brand pane + glass card).
- GitHub Actions `release.yml`: on a `v*` tag, cross-compile darwin/linux/windows (5 targets), embed the dashboard, pack tarball+zip, publish to the matching GitHub Release with `SHA256SUMS.txt`.
- Injectable `version` var + `-version` flag; banner now prints the build version.

## [0.0.1]

- Initial open-source release: Go gateway + Vue3 dashboard, multi-source catalog, unified `/v1` surfaces, request logging & analytics.