// Command usb-tunes serves the web page that puts YouTube soundtracks on a USB key.
package main

import (
	"log"
	"net/http"
	"os"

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
	h := server.New(server.Config{})
	log.Printf("listening on %s", addr)
	log.Fatal(http.ListenAndServe(addr, h))
}
