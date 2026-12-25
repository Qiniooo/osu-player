package cli

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const good = `osu file format v14

[General]
AudioFilename: audio.wav
Mode: 3

[Metadata]
Title:CLI Song
Artist:CLI Artist
Creator:Tester
Version:4K Normal

[Difficulty]
CircleSize:4

[TimingPoints]
0,400,4,1,0,100,1,0

[HitObjects]
64,192,0,1,0
192,192,500,1,0
320,192,1000,129,0,2000:0:0:0:0:
448,192,4000,1,0
`

func mkzip(t *testing.T, path string, files map[string]string) {
	t.Helper()
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	zw := zip.NewWriter(f)
	for n, c := range files {
		w, _ := zw.Create(n)
		w.Write([]byte(c))
	}
	zw.Close()
	f.Close()
}

func run(args ...string) (int, string, string) {
	var out, errb bytes.Buffer
	code := Run(args, &out, &errb)
	return code, out.String(), errb.String()
}

func TestCLIInfoAnalyzeValidate(t *testing.T) {
	dir := t.TempDir()
	osuPath := filepath.Join(dir, "song.osu")
	os.WriteFile(osuPath, []byte(good), 0644)
	oszPath := filepath.Join(dir, "set.osz")
	mkzip(t, oszPath, map[string]string{
		"a.osu":     good,
		"b.osu":     strings.Replace(good, "CircleSize:4", "CircleSize:7", 1),
		"audio.wav": "RIFF",
	})
	badPath := filepath.Join(dir, "bad.osu")
	os.WriteFile(badPath, []byte("[HitObjects]\nzz,1,2,1,0\n"), 0644)
	sub := filepath.Join(dir, "nested")
	os.Mkdir(sub, 0755)
	os.WriteFile(filepath.Join(sub, "badzip.osz"), []byte("garbage"), 0644)

	code, out, errb := run("info", osuPath)
	if code != 0 {
		t.Fatalf("info exit %d: %s", code, errb)
	}
	for _, want := range []string{"Title:       CLI Song", "Keys:        4K", "BPM:         150.00", "Notes:       4", "Long notes:  1 (25.0%)"} {
		if !strings.Contains(out, want) {
			t.Errorf("info output missing %q:\n%s", want, out)
		}
	}

	code, out, _ = run("info", "--json", oszPath)
	if code != 0 {
		t.Fatalf("info --json exit %d", code)
	}
	var fr fileReport
	if err := json.Unmarshal([]byte(out), &fr); err != nil {
		t.Fatalf("info json: %v\n%s", err, out)
	}
	if len(fr.Charts) != 2 {
		t.Errorf("osz charts = %d, want 2", len(fr.Charts))
	}

	code, out, _ = run("analyze", dir, "--jobs", "3")
	if code != 1 {
		t.Errorf("analyze with malformed files exit = %d, want 1", code)
	}
	if !strings.Contains(out, "FILE") || !strings.Contains(out, "ERROR") {
		t.Errorf("analyze table unexpected:\n%s", out)
	}

	code, out, _ = run("analyze", "--json", osuPath, oszPath)
	if code != 0 {
		t.Errorf("analyze valid exit = %d, want 0", code)
	}
	var batch struct {
		Files []fileReport `json:"files"`
	}
	if err := json.Unmarshal([]byte(out), &batch); err != nil || len(batch.Files) != 2 {
		t.Errorf("analyze json: err=%v files=%d\n%s", err, len(batch.Files), out)
	}

	code, out, _ = run("validate", osuPath)
	if code != 0 || !strings.Contains(out, "OK") {
		t.Errorf("validate good: exit %d\n%s", code, out)
	}
	code, out, _ = run("validate", badPath)
	if code != 1 || !strings.Contains(out, "FAIL") {
		t.Errorf("validate bad: exit %d\n%s", code, out)
	}
	code, _, _ = run("validate", "--json", dir)
	if code != 1 {
		t.Errorf("validate dir exit = %d, want 1", code)
	}
	code, _, _ = run("info")
	if code != 2 {
		t.Errorf("info without args exit = %d, want 2", code)
	}
	code, _, _ = run("info", filepath.Join(dir, "nope.osu"))
	if code != 1 {
		t.Errorf("info missing exit = %d, want 1", code)
	}
}
