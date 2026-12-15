package player

import (
	"os"
	"path/filepath"
	"testing"

	"osu-player/osu"
)

func TestFindAudioPath(t *testing.T) {
	base := t.TempDir()
	extractPath := filepath.Join(base, "extract")
	if err := os.MkdirAll(extractPath, 0o755); err != nil {
		t.Fatalf("mkdir extract: %v", err)
	}

	outsidePath := filepath.Join(base, "outside.mp3")
	if err := os.WriteFile(outsidePath, []byte("outside"), 0o644); err != nil {
		t.Fatalf("write outside.mp3: %v", err)
	}

	songPath := filepath.Join(extractPath, "song.mp3")
	if err := os.WriteFile(songPath, []byte("song"), 0o644); err != nil {
		t.Fatalf("write song.mp3: %v", err)
	}

	fallback := filepath.Join(extractPath, "fallback.mp3")

	newGame := func(audioFilename string) *Game {
		return &Game{
			loadResult: &osu.LoadResult{
				ExtractPath: extractPath,
				AudioPath:   fallback,
			},
			beatmap: &osu.Beatmap{
				AudioFilename: audioFilename,
			},
		}
	}

	t.Run("path traversal falls back", func(t *testing.T) {
		g := newGame("../outside.mp3")
		if got := g.findAudioPath(); got != fallback {
			t.Errorf("findAudioPath() = %q, want fallback %q", got, fallback)
		}
	})

	t.Run("inside extract dir", func(t *testing.T) {
		g := newGame("song.mp3")
		if got := g.findAudioPath(); got != songPath {
			t.Errorf("findAudioPath() = %q, want %q", got, songPath)
		}
	})
}
