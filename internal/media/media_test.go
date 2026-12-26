package media

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"testing"
	"time"
)

func fakeTool(t *testing.T, mode string) Tool {
	t.Helper()
	t.Setenv("FAKE_MODE", mode)
	path, err := filepath.Abs("testdata/fake-yt-dlp.sh")
	if err != nil {
		t.Fatal(err)
	}
	return Tool{YtDlp: path, Ffmpeg: "ffmpeg"}
}

func TestSearchMapsEntries(t *testing.T) {
	tool := fakeTool(t, "search")
	results, err := tool.Search(context.Background(), "edith piaf")
	if err != nil {
		t.Fatal(err)
	}
	if len(results) != 8 {
		t.Fatalf("got %d results, want 8", len(results))
	}
	first := results[0]
	if first.ID != "rzeLynj1GYM" || first.Duration != 188 || first.Title == "" || first.Channel == "" || first.Thumbnail == "" {
		t.Errorf("unexpected first result %+v", first)
	}
}

func TestSearchDropsLiveEntries(t *testing.T) {
	dir := t.TempDir()
	script := filepath.Join(dir, "yt-dlp")
	body := `#!/bin/sh
printf '{"entries":[{"id":"aaaaaaaaaaa","title":"Live","channel":"c","duration":null},{"id":"bbbbbbbbbbb","title":"Song","channel":"c","duration":60}]}'`
	if err := os.WriteFile(script, []byte(body), 0o755); err != nil {
		t.Fatal(err)
	}
	results, err := Tool{YtDlp: script}.Search(context.Background(), "x")
	if err != nil {
		t.Fatal(err)
	}
	if len(results) != 1 || results[0].ID != "bbbbbbbbbbb" {
		t.Errorf("got %+v, want only the non-live entry", results)
	}
}

func TestSearchPassesQueryAsSingleArgument(t *testing.T) {
	tool := fakeTool(t, "args")
	out, err := tool.run(context.Background(), tool.searchArgs("a; rm -rf / $(x)")...)
	if err != nil {
		t.Fatal(err)
	}
	want := "ytsearch8:a; rm -rf / $(x)\n"
	if got := string(out); len(got) < len(want) || got[len(got)-len(want):] != want {
		t.Errorf("args = %q, want last argument %q", got, want)
	}
}

func TestInfo(t *testing.T) {
	tool := fakeTool(t, "info")
	r, err := tool.Info(context.Background(), "-0KvBnIvTFs")
	if err != nil {
		t.Fatal(err)
	}
	if r.Duration != 188 || r.Channel != "Edith Piaf" || r.Thumbnail != "https://i.ytimg.com/x.jpg" {
		t.Errorf("unexpected %+v", r)
	}
}

func TestErrorClassification(t *testing.T) {
	tests := []struct {
		stderr string
		want   error
	}{
		{"ERROR: [youtube] x: Video unavailable", ErrUnavailable},
		{"ERROR: [youtube] x: Private video. Sign in if you've been granted access", ErrUnavailable},
		{"ERROR: [youtube] x: Sign in to confirm your age. This video may be inappropriate for some users.", ErrUnavailable},
		{"ERROR: [youtube] x: Join this channel to get access to members-only content", ErrUnavailable},
		{"ERROR: [youtube] x: This live stream recording is not available.", ErrUnavailable},
		{"ERROR: [youtube] x: Sign in to confirm you're not a bot", ErrBlocked},
	}
	for _, tt := range tests {
		tool := fakeTool(t, "fail")
		t.Setenv("FAKE_STDERR", tt.stderr)
		_, err := tool.Info(context.Background(), "xxxxxxxxxxx")
		if !errors.Is(err, tt.want) {
			t.Errorf("stderr %q: got %v, want %v", tt.stderr, err, tt.want)
		}
	}
	tool := fakeTool(t, "fail")
	t.Setenv("FAKE_STDERR", "ERROR: something else")
	if _, err := tool.Info(context.Background(), "xxxxxxxxxxx"); err == nil || errors.Is(err, ErrUnavailable) || errors.Is(err, ErrBlocked) {
		t.Errorf("generic failure classified as %v", err)
	}
}

func TestToMP3(t *testing.T) {
	ffmpeg, err := exec.LookPath("ffmpeg")
	if err != nil {
		t.Skip("ffmpeg not installed")
	}
	ffprobe, err := exec.LookPath("ffprobe")
	if err != nil {
		t.Skip("ffprobe not installed")
	}
	dir := t.TempDir()
	src := filepath.Join(dir, "src.wav")
	if out, err := exec.Command(ffmpeg, "-nostdin", "-loglevel", "error", "-f", "lavfi", "-i", "sine=frequency=440:duration=2", "-ar", "48000", src).CombinedOutput(); err != nil {
		t.Fatalf("generate: %v %s", err, out)
	}
	dst := filepath.Join(dir, "out.mp3")
	if err := (Tool{Ffmpeg: ffmpeg}).ToMP3(context.Background(), src, dst, "Edith Piaf", "La vie en rose"); err != nil {
		t.Fatal(err)
	}
	out, err := exec.Command(ffprobe, "-v", "error", "-show_format", "-show_streams", "-of", "json", dst).Output()
	if err != nil {
		t.Fatal(err)
	}
	var probe struct {
		Streams []struct {
			CodecType  string `json:"codec_type"`
			CodecName  string `json:"codec_name"`
			SampleRate string `json:"sample_rate"`
			Channels   int    `json:"channels"`
		} `json:"streams"`
		Format struct {
			BitRate string            `json:"bit_rate"`
			Tags    map[string]string `json:"tags"`
		} `json:"format"`
	}
	if err := json.Unmarshal(out, &probe); err != nil {
		t.Fatal(err)
	}
	if len(probe.Streams) != 1 || probe.Streams[0].CodecType != "audio" || probe.Streams[0].CodecName != "mp3" {
		t.Fatalf("streams = %+v, want a single mp3 audio stream", probe.Streams)
	}
	if probe.Streams[0].SampleRate != "44100" || probe.Streams[0].Channels != 2 {
		t.Errorf("stream = %+v, want 44100 Hz stereo", probe.Streams[0])
	}
	if br, _ := strconv.Atoi(probe.Format.BitRate); br < 185000 || br > 200000 {
		t.Errorf("bit rate = %s, want about 192000", probe.Format.BitRate)
	}
	if probe.Format.Tags["artist"] != "Edith Piaf" || probe.Format.Tags["title"] != "La vie en rose" {
		t.Errorf("tags = %v", probe.Format.Tags)
	}
	data, err := os.ReadFile(dst)
	if err != nil {
		t.Fatal(err)
	}
	if string(data[:4]) != "ID3\x03" {
		t.Errorf("header = %q, want ID3v2.3", data[:4])
	}
	if string(data[len(data)-128:len(data)-125]) != "TAG" {
		t.Error("missing ID3v1 tag")
	}
}

func TestInfoDetectsLive(t *testing.T) {
	dir := t.TempDir()
	script := filepath.Join(dir, "yt-dlp")
	body := `#!/bin/sh
printf '{"id":"aaaaaaaaaaa","title":"Radio en direct","channel":"c","duration":null,"is_live":true,"live_status":"is_live"}'`
	if err := os.WriteFile(script, []byte(body), 0o755); err != nil {
		t.Fatal(err)
	}
	r, err := Tool{YtDlp: script}.Info(context.Background(), "aaaaaaaaaaa")
	if err != nil {
		t.Fatal(err)
	}
	if !r.Live || r.Duration != 0 {
		t.Errorf("got %+v, want a live result", r)
	}
}

func TestCancelKillsChildren(t *testing.T) {
	dir := t.TempDir()
	marker := filepath.Join(dir, "child-survived")
	script := filepath.Join(dir, "yt-dlp")
	// The child outlives its parent unless the whole process group is killed.
	body := "#!/bin/sh\n(sleep 1; touch " + marker + ") &\nsleep 30\n"
	if err := os.WriteFile(script, []byte(body), 0o755); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 200*time.Millisecond)
	defer cancel()
	start := time.Now()
	if _, err := (Tool{YtDlp: script}).Info(ctx, "aaaaaaaaaaa"); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("err = %v, want deadline exceeded", err)
	}
	if time.Since(start) > 3*time.Second {
		t.Fatal("cancellation did not stop yt-dlp")
	}
	time.Sleep(1500 * time.Millisecond)
	if _, err := os.Stat(marker); err == nil {
		t.Error("child process survived cancellation")
	}
}
