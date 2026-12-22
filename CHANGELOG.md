# Changelog

Format: [Keep a Changelog](https://keepachangelog.com) + [semantic versioning](https://semver.org).
Gateway version is injected at build time (`-ldflags -X main.version=…`); the `-version` flag prints it.

## [0.0.3] — upcoming

### Added
- `internal/auth` now has unit test coverage (bcrypt round-trip, session lifecycle, token uniqueness, Bearer/APIKey parsing).
- `Sessions.GC` + an hourly GC loop in the gateway so the in-memory session map does not grow unbounded on a long-lived process.
- `auth.SecureEqual` (constant-time compare) used for reset-code matching.

### Changed / Security
- Login burns comparable CPU on the unknown-account path (`auth.BurnPasswordCheck`) so response timing does not disclose which email addresses exist (user enumeration).
- I18n narrowed from 15 locales to 10 genuinely-translated ones: **en, zh-CN, es, fr, de, ja, ru, ko, ar, he**. Removed the thin stubs `it, nl, pl, tr, pt-BR` (landing-copy only — everything else silently fell back to English).

### Removed
- Locales `it`, `nl`, `pl`, `tr`, `pt-BR`.

### Fixed
- Vite dev server now proxies `/api` → `:8080` alongside `/v1` and `/healthz`, so SPA auth calls no longer 404 in dev mode.

## [0.0.2]

### Added
- RTL support (Arabic / Hebrew locales, `dir` flipping, mirrored layout).
- Commercial-quality split-screen login/setup page (dark brand pane + glass card).
- GitHub Actions `release.yml`: on a `v*` tag, cross-compile darwin/linux/windows (5 targets), embed the dashboard, pack tarball+zip, publish to the matching GitHub Release with `SHA256SUMS.txt`.
- Injectable `version` var + `-version` flag; banner now prints the build version.

## [0.0.1]

- Initial open-source release: Go gateway + Vue3 dashboard, multi-source catalog, unified `/v1` surfaces, request logging & analytics.