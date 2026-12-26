// Package server exposes the web page and the JSON API.
package server

import (
	"io/fs"
	"net/http"
)

// Config holds the server dependencies.
type Config struct {
	// Web is the static page served at "/".
	Web fs.FS
}

// New returns the HTTP handler of the application.
func New(cfg Config) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte("ok"))
	})
	if cfg.Web != nil {
		mux.Handle("GET /", http.FileServerFS(cfg.Web))
	}
	return mux
}
