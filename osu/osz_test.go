package osu

import (
	"archive/zip"
	"os"
	"path/filepath"
	"testing"
)

func createV05Osz(t *testing.T, dir string, entries map[string]string, order []string) string {
	t.Helper()
	oszPath := filepath.Join(dir, "test.osz")
	f, err := os.Create(oszPath)
	if err != nil {
		t.Fatalf("create osz: %v", err)
	}
	defer f.Close()

	zw := zip.NewWriter(f)
	for _, name := range order {
		w, err := zw.Create(name)
		if err != nil {
			t.Fatalf("create zip entry %q: %v", name, err)
		}
		if _, err := w.Write([]byte(entries[name])); err != nil {
			t.Fatalf("write zip entry %q: %v", name, err)
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatalf("close zip writer: %v", err)
	}
	return oszPath
}

func TestV05MaliciousZipSlipRejected(t *testing.T) {
	dir := t.TempDir()
	extractDir := filepath.Join(dir, "extract")
	oszPath := createV05Osz(t, dir, map[string]string{
		"../evil.txt": "evil",
	}, []string{"../evil.txt"})

	loader := NewOszLoader(extractDir)
	if _, err := loader.Load(oszPath); err == nil {
		t.Fatal("Load(malicious zip): want error, got nil")
	}

	// The evil file must not have been written outside the extract dir.
	candidates := []string{
		filepath.Join(dir, "evil.txt"),
		filepath.Join(extractDir, "evil.txt"),
		filepath.Join(filepath.Dir(dir), "evil.txt"),
	}
	for _, candidate := range candidates {
		if _, err := os.Stat(candidate); !os.IsNotExist(err) {
			t.Errorf("evil file exists at %s (stat err=%v), want it absent", candidate, err)
		}
	}
}

func TestV05LoadBackgroundPreferenceAndDirEntry(t *testing.T) {
	dir := t.TempDir()
	extractDir := filepath.Join(dir, "extract")
	beatmap := "[General]\nAudioFilename: audio.mp3\nMode: 3\n\n" +
		"[Difficulty]\nCircleSize: 4\n\n" +
		"[Events]\n0,0,\"second.jpg\",0,0\n\n" +
		"[HitObjects]\n64,192,1000,1,0\n"
	oszPath := createV05Osz(t, dir, map[string]string{
		"first.jpg":  "first image bytes",
		"subdir/":    "",
		"map.osu":    beatmap,
		"second.jpg": "second image bytes",
		"audio.mp3":  "fake audio bytes",
	}, []string{"first.jpg", "subdir/", "map.osu", "second.jpg", "audio.mp3"})

	result, err := NewOszLoader(extractDir).Load(oszPath)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if len(result.Beatmaps) != 1 {
		t.Fatalf("Beatmaps = %d, want 1", len(result.Beatmaps))
	}
	if filepath.Base(result.BgImagePath) != "second.jpg" {
		t.Errorf("BgImagePath = %q, want the beatmap-referenced second.jpg", result.BgImagePath)
	}
	if filepath.Base(result.AudioPath) != "audio.mp3" {
		t.Errorf("AudioPath = %q, want audio.mp3", result.AudioPath)
	}
	// Directory entry should exist as a directory, not a regular file.
	info, err := os.Stat(filepath.Join(result.ExtractPath, "subdir"))
	if err != nil {
		t.Fatalf("stat subdir entry: %v", err)
	}
	if !info.IsDir() {
		t.Error("subdir entry should be a directory")
	}
}
