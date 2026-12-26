// Package server exposes the web page and the JSON API.
package server

import (
	"context"
	"io/fs"
	"net/http"
	"strings"

	"github.com/rclsilver/usb-tunes/internal/media"
)

// maxSearches caps concurrent searches: each one is a full yt-dlp process.
const maxSearches = 4

// Searcher finds videos.
type Searcher interface {
	Search(ctx context.Context, query string) ([]media.Result, error)
}

// Fetcher downloads and converts the soundtrack of a video.
type Fetcher interface {
	Info(ctx context.Context, id string) (media.Result, error)
	DownloadAudio(ctx context.Context, id, dir string) (string, error)
	ToMP3(ctx context.Context, src, dst, artist, title string) error
}

// Config holds the server dependencies.
type Config struct {
	Searcher Searcher
	Fetcher  Fetcher
	// Web is the static page served at "/".
	Web fs.FS
	// WorkDir receives the temporary files of each conversion.
	WorkDir string
	// MaxConcurrent caps the number of conversions running at once.
	MaxConcurrent int
}

// securityHeaders forbids MIME sniffing everywhere and caching of the API.
func securityHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		if strings.HasPrefix(r.URL.Path, "/api/") {
			w.Header().Set("Cache-Control", "no-store")
		}
		next.ServeHTTP(w, r)
	})
}

// New returns the HTTP handler of the application.
func New(cfg Config) http.Handler {
	if cfg.MaxConcurrent < 1 {
		cfg.MaxConcurrent = 1
	}
	a := &api{
		cfg:      cfg,
		slots:    make(chan struct{}, cfg.MaxConcurrent),
		searches: make(chan struct{}, maxSearches),
	}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte("ok"))
	})
	mux.HandleFunc("GET /api/search", a.search)
	mux.HandleFunc("POST /api/audio", a.audio)
	if cfg.Web != nil {
		mux.Handle("GET /", http.FileServerFS(cfg.Web))
	}
	return securityHeaders(mux)
}
