// Package naming turns YouTube titles into file names old car radios accept.
package naming

import (
	"regexp"
	"strings"
	"unicode"

	"golang.org/x/text/runes"
	"golang.org/x/text/transform"
	"golang.org/x/text/unicode/norm"
)

// maxBaseLen keeps the full name within 60 characters, ".mp3" and a
// duplicate suffix such as " (2)" included.
const maxBaseLen = 52

var (
	// reserved are names Windows refuses for a file, whatever the extension.
	reserved = regexp.MustCompile(`(?i)^(con|prn|aux|nul|com[0-9]|lpt[0-9])$`)

	noise = regexp.MustCompile(`(?i)\s*[(\[]\s*(official( music| lyrics?)? video|official audio|official|lyrics? video|vid[eé]o officielle|audio officiel|clip officiel|officiel|lyrics?|paroles|audio|hd|hq|remaster(ed)?)\s*[)\]]`)

	fileExt = regexp.MustCompile(`(?i)\.(mp4|mp3|avi|mkv|webm)$`)

	ligatures = strings.NewReplacer(
		"œ", "oe", "Œ", "OE", "æ", "ae", "Æ", "AE", "ß", "ss",
		"’", "'", "‘", "'", "“", `"`, "”", `"`, "–", "-", "—", "-",
	)

	forbidden = strings.NewReplacer(`\`, "", "/", "", ":", "", "*", "", "?", "", `"`, "", "<", "", ">", "", "|", "")
)

// stripMarks returns a new transformer each time: a transform.Chain keeps
// state and must not be shared between goroutines.
func stripMarks() transform.Transformer {
	return transform.Chain(norm.NFD, runes.Remove(runes.In(unicode.Mn)), norm.NFC)
}

// Parse guesses the artist and the song title from a video title and its channel.
func Parse(videoTitle, channel string) (artist, title string) {
	clean := fileExt.ReplaceAllString(strings.TrimSpace(videoTitle), "")
	clean = strings.TrimSpace(noise.ReplaceAllString(clean, ""))
	for _, sep := range []string{" - ", " – ", " — "} {
		if a, t, ok := strings.Cut(clean, sep); ok {
			return strings.TrimSpace(a), strings.TrimSpace(t)
		}
	}
	artist = strings.TrimSuffix(strings.TrimSpace(channel), " - Topic")
	artist = strings.TrimSuffix(artist, "VEVO")
	return strings.TrimSpace(artist), clean
}

// ASCII transliterates s to plain ASCII and drops what cannot be transliterated.
func ASCII(s string) string {
	s, _, _ = transform.String(stripMarks(), ligatures.Replace(s))
	var b strings.Builder
	for _, r := range s {
		if r < unicode.MaxASCII && unicode.IsPrint(r) {
			b.WriteRune(r)
		} else {
			b.WriteRune(' ')
		}
	}
	return strings.Join(strings.Fields(b.String()), " ")
}

func cleanPart(s string) string {
	s = strings.Join(strings.Fields(forbidden.Replace(ASCII(s))), " ")
	return strings.Trim(s, " .")
}

// FileName builds "Artist - Title.mp3", or uses fallback when nothing usable remains.
func FileName(artist, title, fallback string) string {
	var parts []string
	for _, p := range []string{cleanPart(artist), cleanPart(title)} {
		if p != "" {
			parts = append(parts, p)
		}
	}
	base := strings.Join(parts, " - ")
	if base == "" {
		base = cleanPart(fallback)
	}
	if len(base) > maxBaseLen {
		base = strings.TrimRight(base[:maxBaseLen], " .-")
	}
	if reserved.MatchString(base) {
		base += "_"
	}
	return base + ".mp3"
}
