package server

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/rclsilver/usb-tunes/internal/media"
)

type fakeSearcher struct {
	results []media.Result
	query   string
}

func (f *fakeSearcher) Search(_ context.Context, q string) ([]media.Result, error) {
	f.query = q
	return f.results, nil
}

type fakeFetcher struct {
	info      media.Result
	infoErr   error
	gate      chan struct{}
	inside    atomic.Int32
	maxInside atomic.Int32
	artist    string
	title     string
}

func (f *fakeFetcher) Info(_ context.Context, id string) (media.Result, error) {
	if f.infoErr != nil {
		return media.Result{}, f.infoErr
	}
	r := f.info
	r.ID = id
	return r, nil
}

func (f *fakeFetcher) DownloadAudio(_ context.Context, _ string, dir string) (string, error) {
	n := f.inside.Add(1)
	defer f.inside.Add(-1)
	for {
		m := f.maxInside.Load()
		if n <= m || f.maxInside.CompareAndSwap(m, n) {
			break
		}
	}
	if f.gate != nil {
		<-f.gate
	}
	path := filepath.Join(dir, "src.webm")
	return path, os.WriteFile(path, []byte("source"), 0o600)
}

func (f *fakeFetcher) ToMP3(_ context.Context, _, dst, artist, title string) error {
	f.artist, f.title = artist, title
	return os.WriteFile(dst, []byte("fake mp3 data"), 0o600)
}

func newTestServer(t *testing.T, s Searcher, f Fetcher) (http.Handler, string) {
	t.Helper()
	dir := t.TempDir()
	return New(Config{Searcher: s, Fetcher: f, WorkDir: dir, MaxConcurrent: 2}), dir
}

func postAudio(h http.Handler, id string) *httptest.ResponseRecorder {
	body, _ := json.Marshal(map[string]string{"id": id})
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/audio", bytes.NewReader(body)))
	return rec
}

func errorMessage(t *testing.T, rec *httptest.ResponseRecorder) string {
	t.Helper()
	var body struct {
		Error string `json:"error"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("body %q is not a JSON error: %v", rec.Body.String(), err)
	}
	return body.Error
}

func TestSearchOK(t *testing.T) {
	s := &fakeSearcher{results: []media.Result{{ID: "aaaaaaaaaaa", Title: "Song", Duration: 60}}}
	h, _ := newTestServer(t, s, &fakeFetcher{})
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/search?q=+edith+piaf+", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d", rec.Code)
	}
	var got []media.Result
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil || len(got) != 1 || got[0].ID != "aaaaaaaaaaa" {
		t.Fatalf("body %s", rec.Body.String())
	}
	if s.query != "edith piaf" {
		t.Errorf("query = %q, want trimmed", s.query)
	}
}

func TestSearchRejectsEmpty(t *testing.T) {
	h, _ := newTestServer(t, &fakeSearcher{}, &fakeFetcher{})
	for _, q := range []string{"", "   ", strings.Repeat("a", 201)} {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/search?q="+url.QueryEscape(q), nil))
		if rec.Code != http.StatusBadRequest || errorMessage(t, rec) != msgInvalid {
			t.Errorf("q=%q: status %d body %s", q, rec.Code, rec.Body.String())
		}
	}
}

func TestAudioRejectsBadID(t *testing.T) {
	h, _ := newTestServer(t, &fakeSearcher{}, &fakeFetcher{})
	for _, id := range []string{"../../etc", "abc", "", "aaaaaaaaaa;"} {
		if rec := postAudio(h, id); rec.Code != http.StatusBadRequest {
			t.Errorf("id %q: status %d", id, rec.Code)
		}
	}
}

func TestAudioTooLong(t *testing.T) {
	h, _ := newTestServer(t, &fakeSearcher{}, &fakeFetcher{info: media.Result{Duration: 1201}})
	rec := postAudio(h, "aaaaaaaaaaa")
	if rec.Code != http.StatusUnprocessableEntity || errorMessage(t, rec) != msgTooLong {
		t.Fatalf("status %d body %s", rec.Code, rec.Body.String())
	}
}

func TestAudioErrors(t *testing.T) {
	tests := []struct {
		err    error
		status int
		msg    string
	}{
		{media.ErrUnavailable, http.StatusNotFound, msgUnavailable},
		{media.ErrBlocked, http.StatusBadGateway, msgYouTube},
		{errors.New("boom"), http.StatusBadGateway, msgYouTube},
	}
	for _, tt := range tests {
		h, _ := newTestServer(t, &fakeSearcher{}, &fakeFetcher{infoErr: tt.err})
		rec := postAudio(h, "aaaaaaaaaaa")
		if rec.Code != tt.status || errorMessage(t, rec) != tt.msg {
			t.Errorf("%v: status %d body %s", tt.err, rec.Code, rec.Body.String())
		}
	}
}

func TestAudioStreamsAndCleansUp(t *testing.T) {
	f := &fakeFetcher{info: media.Result{Title: "Édith Piaf - La Vie en rose (Official Video)", Channel: "x", Duration: 188}}
	h, dir := newTestServer(t, &fakeSearcher{}, f)
	rec := postAudio(h, "-0KvBnIvTFs")
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d body %s", rec.Code, rec.Body.String())
	}
	if got := rec.Header().Get("X-File-Name"); got != "Edith%20Piaf%20-%20La%20Vie%20en%20rose.mp3" {
		t.Errorf("X-File-Name = %q", got)
	}
	if rec.Header().Get("Content-Type") != "audio/mpeg" || rec.Body.String() != "fake mp3 data" {
		t.Errorf("type %q body %q", rec.Header().Get("Content-Type"), rec.Body.String())
	}
	if f.artist != "Edith Piaf" || f.title != "La Vie en rose" {
		t.Errorf("tags = %q / %q, want ASCII artist and title", f.artist, f.title)
	}
	if entries, _ := os.ReadDir(dir); len(entries) != 0 {
		t.Errorf("work dir not cleaned: %v", entries)
	}
}

func TestAudioConcurrencyLimit(t *testing.T) {
	f := &fakeFetcher{info: media.Result{Title: "a - b", Duration: 10}, gate: make(chan struct{})}
	h, _ := newTestServer(t, &fakeSearcher{}, f)
	var wg sync.WaitGroup
	for range 3 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			postAudio(h, "aaaaaaaaaaa")
		}()
	}
	time.Sleep(100 * time.Millisecond)
	if n := f.inside.Load(); n != 2 {
		t.Errorf("%d jobs running, want 2", n)
	}
	close(f.gate)
	wg.Wait()
	if m := f.maxInside.Load(); m != 2 {
		t.Errorf("max concurrent = %d, want 2", m)
	}
}

func TestAudioRejectsLive(t *testing.T) {
	h, _ := newTestServer(t, &fakeSearcher{}, &fakeFetcher{info: media.Result{Live: true}})
	rec := postAudio(h, "aaaaaaaaaaa")
	if rec.Code != http.StatusUnprocessableEntity || errorMessage(t, rec) != msgLive {
		t.Fatalf("status %d body %s", rec.Code, rec.Body.String())
	}
	h, _ = newTestServer(t, &fakeSearcher{}, &fakeFetcher{info: media.Result{Duration: 0}})
	if rec := postAudio(h, "aaaaaaaaaaa"); rec.Code != http.StatusNotFound {
		t.Fatalf("unknown duration: status %d", rec.Code)
	}
}

func TestSearchCountsCharacters(t *testing.T) {
	h, _ := newTestServer(t, &fakeSearcher{}, &fakeFetcher{})
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/search?q="+url.QueryEscape(strings.Repeat("é", 150)), nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("150 accented characters: status %d", rec.Code)
	}
	if rec.Header().Get("Cache-Control") != "no-store" || rec.Header().Get("X-Content-Type-Options") != "nosniff" {
		t.Errorf("headers = %v", rec.Header())
	}
}
