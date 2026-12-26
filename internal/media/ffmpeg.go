package media

import (
	"context"
	"fmt"
)

// ToMP3 converts src to an MP3 that old car radios read: CBR 192 kb/s,
// 44.1 kHz stereo, ID3v2.3 + ID3v1 tags and no cover art.
func (t Tool) ToMP3(ctx context.Context, src, dst, artist, title string) error {
	cmd := command(ctx, t.Ffmpeg, "-nostdin", "-loglevel", "error", "-y",
		"-i", src, "-vn", "-map_metadata", "-1",
		"-codec:a", "libmp3lame", "-b:a", "192k", "-ar", "44100", "-ac", "2",
		"-id3v2_version", "3", "-write_id3v1", "1",
		"-metadata", "artist="+artist, "-metadata", "title="+title,
		dst)
	if out, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("ffmpeg: %v: %s", err, out)
	}
	return nil
}
