// Package frontend embeds the built desktop interface.
package frontend

import "embed"

// Dist is the Vite build output. Run the frontend build before compiling the
// desktop app.
//
//go:embed all:dist
var Dist embed.FS
