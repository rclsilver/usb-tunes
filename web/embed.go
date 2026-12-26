// Package web holds the static page.
package web

import "embed"

// FS is the content served at "/".
//
//go:embed *.html *.css *.js
var FS embed.FS
