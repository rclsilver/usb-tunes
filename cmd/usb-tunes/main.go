// Command usb-tunes serves the web page that puts YouTube soundtracks on a USB key.
package main

import (
	"log"
	"net/http"
	"os"

	"github.com/rclsilver/usb-tunes/internal/media"
	"github.com/rclsilver/usb-tunes/internal/server"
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
	if err := os.MkdirAll(workDir, 0o700); err != nil {
		log.Fatal(err)
	}
	tool := media.Tool{YtDlp: getenv("YTDLP", "yt-dlp"), Ffmpeg: getenv("FFMPEG", "ffmpeg")}
	h := server.New(server.Config{
		Searcher:      tool,
		Fetcher:       tool,
		WorkDir:       workDir,
		MaxConcurrent: 2,
	})
	log.Printf("listening on %s", addr)
	log.Fatal(http.ListenAndServe(addr, h))
}
