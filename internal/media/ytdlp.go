// Package media wraps yt-dlp and ffmpeg.
package media

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// SearchSize is the number of results returned by Search.
const SearchSize = 8

// maxFileSize stops a download that would never end or fill the disk.
const maxFileSize = "300M"

var (
	// ErrUnavailable means the video cannot be fetched, now or later: removed,
	// private, age-restricted, members-only, geo-blocked or not yet released.
	ErrUnavailable = errors.New("video unavailable")
	// ErrBlocked means YouTube refused to serve us; trying later may work.
	ErrBlocked = errors.New("blocked by YouTube")
)

// unavailable lists yt-dlp messages for videos that will never download.
// They are checked before the generic "Sign in to confirm" of ErrBlocked.
var unavailable = []string{
	"Video unavailable",
	"Private video",
	"confirm your age",
	"members-only",
	"Join this channel",
	"not available in your country",
	"Premieres in",
	"live event will begin",
	"This video has been removed",
	"live stream recording is not available",
}

// common flags make yt-dlp ignore any configuration file and cache.
var common = []string{"--ignore-config", "--no-cache-dir", "--no-warnings"}

// Result describes a video.
type Result struct {
	ID        string `json:"id"`
	Title     string `json:"title"`
	Channel   string `json:"channel"`
	Duration  int    `json:"duration"`
	Thumbnail string `json:"thumbnail"`
	// Live is true for live streams and upcoming premieres.
	Live bool `json:"-"`
}

// Tool runs the yt-dlp and ffmpeg binaries.
type Tool struct {
	YtDlp  string
	Ffmpeg string
}

type entry struct {
	ID         string   `json:"id"`
	Title      string   `json:"title"`
	Channel    string   `json:"channel"`
	Uploader   string   `json:"uploader"`
	Duration   *float64 `json:"duration"`
	IsLive     bool     `json:"is_live"`
	LiveStatus string   `json:"live_status"`
	Thumbnails []struct {
		URL string `json:"url"`
	} `json:"thumbnails"`
}

func (e entry) result() Result {
	r := Result{ID: e.ID, Title: e.Title, Channel: e.Channel}
	if r.Channel == "" {
		r.Channel = e.Uploader
	}
	if e.Duration != nil {
		r.Duration = int(*e.Duration)
	}
	if n := len(e.Thumbnails); n > 0 {
		r.Thumbnail = e.Thumbnails[n-1].URL
	}
	r.Live = e.IsLive || e.LiveStatus == "is_live" || e.LiveStatus == "is_upcoming"
	return r
}

func videoURL(id string) string {
	return "https://www.youtube.com/watch?v=" + id
}

func (t Tool) run(ctx context.Context, args ...string) ([]byte, error) {
	var stdout, stderr bytes.Buffer
	cmd := command(ctx, t.YtDlp, append(append([]string{}, common...), args...)...)
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	if err := cmd.Run(); err != nil {
		if ctxErr := ctx.Err(); ctxErr != nil {
			return nil, fmt.Errorf("yt-dlp: %w", ctxErr)
		}
		return nil, classify(err, stderr.String())
	}
	return stdout.Bytes(), nil
}

func classify(err error, stderr string) error {
	msg := strings.TrimSpace(stderr)
	for _, s := range unavailable {
		if strings.Contains(msg, s) {
			return fmt.Errorf("%w: %s", ErrUnavailable, msg)
		}
	}
	if strings.Contains(msg, "Sign in to confirm") {
		return fmt.Errorf("%w: %s", ErrBlocked, msg)
	}
	return fmt.Errorf("yt-dlp: %v: %s", err, msg)
}

func (t Tool) searchArgs(query string) []string {
	return []string{"--flat-playlist", "-J", fmt.Sprintf("ytsearch%d:%s", SearchSize, query)}
}

// Search returns the videos matching query, live streams excluded.
func (t Tool) Search(ctx context.Context, query string) ([]Result, error) {
	out, err := t.run(ctx, t.searchArgs(query)...)
	if err != nil {
		return nil, err
	}
	var playlist struct {
		Entries []entry `json:"entries"`
	}
	if err := json.Unmarshal(out, &playlist); err != nil {
		return nil, fmt.Errorf("decode search: %w", err)
	}
	results := []Result{}
	for _, e := range playlist.Entries {
		r := e.result()
		if e.Duration == nil || r.Live || r.ID == "" {
			continue
		}
		results = append(results, r)
	}
	return results, nil
}

// Info returns the metadata of one video.
func (t Tool) Info(ctx context.Context, id string) (Result, error) {
	out, err := t.run(ctx, "--no-playlist", "-J", videoURL(id))
	if err != nil {
		return Result{}, err
	}
	var e entry
	if err := json.Unmarshal(out, &e); err != nil {
		return Result{}, fmt.Errorf("decode info: %w", err)
	}
	return e.result(), nil
}

// DownloadAudio downloads the best audio stream of a video into dir. Videos
// without an audio-only stream fall back to the best combined one.
func (t Tool) DownloadAudio(ctx context.Context, id, dir string) (string, error) {
	if _, err := t.run(ctx, "--no-playlist", "--no-progress",
		"-f", "bestaudio/best", "--match-filter", "!is_live", "--max-filesize", maxFileSize,
		"-P", dir, "-o", "src.%(ext)s", videoURL(id)); err != nil {
		return "", err
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return "", err
	}
	for _, e := range entries {
		if strings.HasPrefix(e.Name(), "src.") && !strings.HasSuffix(e.Name(), ".part") {
			return filepath.Join(dir, e.Name()), nil
		}
	}
	return "", fmt.Errorf("yt-dlp produced no file for %s (filtered out or over %s)", id, maxFileSize)
}
