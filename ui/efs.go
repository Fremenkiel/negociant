package ui

import "embed"

// Files holds the HTML templates and the static assets.
//
//go:embed "html" all:static
var Files embed.FS
