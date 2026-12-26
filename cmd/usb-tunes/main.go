// Command usb-tunes serves the web page that puts YouTube soundtracks on a USB key.
package main

import (
	"context"
	"errors"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/rclsilver/usb-tunes/internal/media"
	"github.com/rclsilver/usb-tunes/internal/server"
	"github.com/rclsilver/usb-tunes/web"
)

func getenv(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

func main() {
	addr := getenv("LISTEN_ADDR", ":8080")
	workDir := getenv("WORK_DIR", "/tmp/usb-tunes")
	// Leftovers of a crash would otherwise stay until the volume is deleted.
	if err := os.RemoveAll(workDir); err != nil {
		log.Fatal(err)
	}
	if err := os.MkdirAll(workDir, 0o700); err != nil {
		log.Fatal(err)
	}
	tool := media.Tool{YtDlp: getenv("YTDLP", "yt-dlp"), Ffmpeg: getenv("FFMPEG", "ffmpeg")}
	srv := &http.Server{
		Addr: addr,
		Handler: server.New(server.Config{
			Searcher:      tool,
			Fetcher:       tool,
			Web:           web.FS,
			WorkDir:       workDir,
			MaxConcurrent: 2,
		}),
		ReadHeaderTimeout: 10 * time.Second,
		IdleTimeout:       2 * time.Minute,
	}

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()
	go func() {
		<-ctx.Done()
		// Let running conversions finish before the pod goes away.
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 25*time.Second)
		defer cancel()
		if err := srv.Shutdown(shutdownCtx); err != nil {
			log.Printf("shutdown: %v", err)
		}
	}()

	log.Printf("listening on %s", addr)
	if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
		log.Fatal(err)
	}
}
