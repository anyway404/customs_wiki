// Package web embeds the production frontend build (frontend/dist, copied
// here by build.ps1 before `go build`) directly into the backend binary, so
// the packaged app is a single portable EXE with no separate Node.js/Vite
// process required on the target machine.
package web

import "embed"

//go:embed all:dist
var Dist embed.FS
