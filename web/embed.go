// Package web embeds the built dashboard so the gateway ships as a single binary.
package web

import "embed"

// Dist holds web/dist (built by `npm run build`). A committed web/dist/.gitkeep
// keeps this compiling before the first build; run `make build` (or npm run build
// then go build) to embed the real dashboard.
//
//go:embed all:dist
var Dist embed.FS
