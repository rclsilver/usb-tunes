package server

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/rclsilver/usb-tunes/internal/media"
	"github.com/rclsilver/usb-tunes/internal/naming"
)

const (
	maxQueryLen = 200
	// maxDuration is the longest video accepted, in seconds.
	maxDuration = 20 * 60
	// jobTimeout bounds one conversion; searchTimeout one search.
	jobTimeout    = 5 * time.Minute
	searchTimeout = 30 * time.Second
)

// Messages shown as-is to the (French-speaking) users.
const (
	msgInvalid     = "Demande invalide."
	msgTooLong     = "Cette vidéo est trop longue (20 minutes maximum)."
	msgLive        = "Les vidéos en direct ne peuvent pas être mises sur la clé."
	msgUnavailable = "Cette vidéo n'est pas disponible."
	msgYouTube     = "YouTube ne répond pas pour le moment. Réessayez plus tard."
)

var videoID = regexp.MustCompile(`^[A-Za-z0-9_-]{11}$`)

type api struct {
	cfg      Config
	slots    chan struct{}
	searches chan struct{}
}

// acquire takes a slot of sem, or gives up when the request is cancelled.
func acquire(r *http.Request, sem chan struct{}) (release func(), ok bool) {
	select {
	case sem <- struct{}{}:
		return func() { <-sem }, true
	case <-r.Context().Done():
		return nil, false
	}
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeError(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]string{"error": msg})
}

// writeMediaError logs the real cause and answers with a user-facing message.
func writeMediaError(w http.ResponseWriter, what string, err error) {
	log.Printf("%s: %v", what, err)
	if errors.Is(err, media.ErrUnavailable) {
		writeError(w, http.StatusNotFound, msgUnavailable)
		return
	}
	writeError(w, http.StatusBadGateway, msgYouTube)
}

func (a *api) search(w http.ResponseWriter, r *http.Request) {
	q := strings.TrimSpace(r.URL.Query().Get("q"))
	if q == "" || utf8.RuneCountInString(q) > maxQueryLen {
		writeError(w, http.StatusBadRequest, msgInvalid)
		return
	}
	release, ok := acquire(r, a.searches)
	if !ok {
		return
	}
	defer release()
	ctx, cancel := context.WithTimeout(r.Context(), searchTimeout)
	defer cancel()
	results, err := a.cfg.Searcher.Search(ctx, q)
	if err != nil {
		writeMediaError(w, "search", err)
		return
	}
	writeJSON(w, http.StatusOK, results)
}

func (a *api) audio(w http.ResponseWriter, r *http.Request) {
	var req struct {
		ID string `json:"id"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 1024)).Decode(&req); err != nil || !videoID.MatchString(req.ID) {
		writeError(w, http.StatusBadRequest, msgInvalid)
		return
	}

	release, ok := acquire(r, a.slots)
	if !ok {
		return
	}
	defer release()

	ctx, cancel := context.WithTimeout(r.Context(), jobTimeout)
	defer cancel()
	info, err := a.cfg.Fetcher.Info(ctx, req.ID)
	if err != nil {
		writeMediaError(w, "info "+req.ID, err)
		return
	}
	switch {
	case info.Live:
		writeError(w, http.StatusUnprocessableEntity, msgLive)
		return
	case info.Duration <= 0:
		writeError(w, http.StatusNotFound, msgUnavailable)
		return
	case info.Duration > maxDuration:
		writeError(w, http.StatusUnprocessableEntity, msgTooLong)
		return
	}

	dir, err := os.MkdirTemp(a.cfg.WorkDir, "job-")
	if err != nil {
		writeMediaError(w, "workdir", err)
		return
	}
	defer os.RemoveAll(dir)

	src, err := a.cfg.Fetcher.DownloadAudio(ctx, req.ID, dir)
	if err != nil {
		writeMediaError(w, "download "+req.ID, err)
		return
	}
	artist, title := naming.Parse(info.Title, info.Channel)
	artist, title = naming.ASCII(artist), naming.ASCII(title)
	dst := filepath.Join(dir, "out.mp3")
	if err := a.cfg.Fetcher.ToMP3(ctx, src, dst, artist, title); err != nil {
		writeMediaError(w, "convert "+req.ID, err)
		return
	}

	f, err := os.Open(dst)
	if err != nil {
		writeMediaError(w, "open "+req.ID, err)
		return
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil {
		writeMediaError(w, "stat "+req.ID, err)
		return
	}
	w.Header().Set("Content-Type", "audio/mpeg")
	w.Header().Set("Content-Length", strconv.FormatInt(st.Size(), 10))
	w.Header().Set("X-File-Name", url.PathEscape(naming.FileName(artist, title, req.ID)))
	if _, err := io.Copy(w, f); err != nil {
		log.Printf("send %s: %v", req.ID, err)
	}
}
