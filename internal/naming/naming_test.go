package naming

import (
	"strings"
	"sync"
	"testing"
)

func TestParse(t *testing.T) {
	tests := []struct {
		title, channel, artist, song string
	}{
		{"Édith Piaf - La Vie en rose (Official Video)", "x", "Édith Piaf", "La Vie en rose"},
		{"La Vie en rose", "Édith Piaf - Topic", "Édith Piaf", "La Vie en rose"},
		{"La Vie en rose", "EdithPiafVEVO", "EdithPiaf", "La Vie en rose"},
		{"Edith Piaf – Non, je ne regrette rien [HD]", "x", "Edith Piaf", "Non, je ne regrette rien"},
		{"Joe Dassin - Les Champs-Élysées (Audio officiel)", "x", "Joe Dassin", "Les Champs-Élysées"},
		{"Johnny Hallyday - Que je t'aime (Clip officiel) (Remastered)", "x", "Johnny Hallyday", "Que je t'aime"},
		{"La Mer (Paroles)", "Charles Trenet", "Charles Trenet", "La Mer"},
		{"Joe Dassin - Les Champs-Elysées (Lyrics Video)", "x", "Joe Dassin", "Les Champs-Elysées"},
		{"Aux Champs Elysees - Joe Dassin (1970).mp4", "x", "Aux Champs Elysees", "Joe Dassin (1970)"},
		{"Dalida - Bambino (Vidéo officielle)", "x", "Dalida", "Bambino"},
		{"Renaud - Mistral gagnant (Official Lyric Video)", "x", "Renaud", "Mistral gagnant"},
	}
	for _, tt := range tests {
		artist, song := Parse(tt.title, tt.channel)
		if artist != tt.artist || song != tt.song {
			t.Errorf("Parse(%q, %q) = %q, %q; want %q, %q", tt.title, tt.channel, artist, song, tt.artist, tt.song)
		}
	}
}

func TestASCII(t *testing.T) {
	tests := map[string]string{
		"Édith Piaf":      "Edith Piaf",
		"Cœur  de pirate": "Coeur de pirate",
		"Straße":          "Strasse",
		"l’été":           "l'ete",
		"米津玄師 Lemon":      "Lemon",
		"Æon":             "AEon",
	}
	for in, want := range tests {
		if got := ASCII(in); got != want {
			t.Errorf("ASCII(%q) = %q; want %q", in, got, want)
		}
	}
}

func TestFileName(t *testing.T) {
	if got := FileName("Édith Piaf", "La Vie en rose", "id"); got != "Edith Piaf - La Vie en rose.mp3" {
		t.Errorf("got %q", got)
	}
	if got := FileName("Cœur de pirate", "Ça ira", "id"); got != "Coeur de pirate - Ca ira.mp3" {
		t.Errorf("got %q", got)
	}
}

func TestFileNameFallbacks(t *testing.T) {
	tests := []struct{ artist, title, fallback, want string }{
		{"", "", "dQw4w9WgXcQ", "dQw4w9WgXcQ.mp3"},
		{"米津玄師", "Lemon", "id", "Lemon.mp3"},
		{"米津玄師", "", "abcdefghijk", "abcdefghijk.mp3"},
		{"AC/DC", "Back: In Black?", "id", "ACDC - Back In Black.mp3"},
		{"...", "Song.", "id", "Song.mp3"},
		{"", "Con", "id", "Con_.mp3"},
		{"Nul", "", "id", "Nul_.mp3"},
		{"Nul", "Song", "id", "Nul - Song.mp3"},
	}
	for _, tt := range tests {
		if got := FileName(tt.artist, tt.title, tt.fallback); got != tt.want {
			t.Errorf("FileName(%q, %q) = %q; want %q", tt.artist, tt.title, got, tt.want)
		}
	}
	long := FileName("Artist", strings.Repeat("abcdefghij", 20), "id")
	if len(long) != 56 || !strings.HasSuffix(long, ".mp3") || strings.HasSuffix(long, " .mp3") {
		t.Errorf("long name = %q (%d chars)", long, len(long))
	}
}

func TestASCIIConcurrent(t *testing.T) {
	var wg sync.WaitGroup
	for range 50 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for range 100 {
				if got := ASCII("Édith Piaf"); got != "Edith Piaf" {
					t.Errorf("got %q", got)
					return
				}
			}
		}()
	}
	wg.Wait()
}
