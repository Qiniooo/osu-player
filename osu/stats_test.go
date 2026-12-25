package osu

import (
	"archive/zip"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const statsBeatmap = `osu file format v14

[General]
AudioFilename: audio.wav
Mode: 3

[Metadata]
Title:Synth Song
Artist:Synth Artist
Creator:Synth Mapper
Version:Normal

[Difficulty]
CircleSize:4

[TimingPoints]
0,500,4,1,0,100,1,0

[HitObjects]
64,192,1000,1,0
192,192,1500,1,0
320,192,1600,129,0,2600:0:0:0:0:
448,192,3000,1,0
64,192,5000,1,0
`

func almost(a, b float64) bool { return math.Abs(a-b) < 1e-6 }

func TestComputeStats(t *testing.T) {
	bm, err := ParseBeatmap(strings.NewReader(statsBeatmap))
	if err != nil {
		t.Fatalf("ParseBeatmap: %v", err)
	}
	s := ComputeStats(bm)
	if s.Keys != 4 {
		t.Errorf("Keys = %d, want 4", s.Keys)
	}
	if !almost(s.BPM, 120) {
		t.Errorf("BPM = %v, want 120", s.BPM)
	}
	if s.Notes != 5 || s.Holds != 1 {
		t.Errorf("Notes/Holds = %d/%d, want 5/1", s.Notes, s.Holds)
	}
	if !almost(s.HoldRatio, 0.2) {
		t.Errorf("HoldRatio = %v, want 0.2", s.HoldRatio)
	}
	// 1000 .. hold end 5000 => 4000 ms
	if s.DurationMs != 4000 {
		t.Errorf("DurationMs = %d, want 4000", s.DurationMs)
	}
	if !almost(s.NPSAvg, 1.25) {
		t.Errorf("NPSAvg = %v, want 1.25", s.NPSAvg)
	}
	// window [1000,2000): 1000, 1500 and 1600
	if !almost(s.NPSPeak, 3) {
		t.Errorf("NPSPeak = %v, want 3", s.NPSPeak)
	}
}

func TestComputeStatsVariableBPMAndSevenKeys(t *testing.T) {
	content := "[General]\nMode: 3\n[Difficulty]\nCircleSize: 7\n[TimingPoints]\n" +
		"0,500,4,1,0,100,1,0\n" + // 120 BPM until 10000
		"1000,-100,4,1,0,100,0,0\n" + // inherited, ignored for BPM
		"10000,250,4,1,0,100,1,0\n" + // 240 BPM from 10000
		"[HitObjects]\n" +
		"36,192,0,1,0\n" +
		"100,192,11000,1,0\n" +
		"200,192,11500,1,0\n" +
		"300,192,11900,1,0\n" +
		"400,192,12000,1,0\n"
	bm, err := ParseBeatmap(strings.NewReader(content))
	if err != nil {
		t.Fatalf("ParseBeatmap: %v", err)
	}
	s := ComputeStats(bm)
	if s.Keys != 7 {
		t.Errorf("Keys = %d, want 7", s.Keys)
	}
	if !almost(s.BPMMin, 120) || !almost(s.BPMMax, 240) {
		t.Errorf("BPM range = %v..%v, want 120..240", s.BPMMin, s.BPMMax)
	}
	if !almost(s.BPM, 120) {
		t.Errorf("dominant BPM = %v, want 120", s.BPM)
	}
	// window [11000,12000): 11000, 11500, 11900 (12000 is exactly 1 s later)
	if !almost(s.NPSPeak, 3) {
		t.Errorf("NPSPeak = %v, want 3", s.NPSPeak)
	}
}

func TestComputeStatsEmpty(t *testing.T) {
	s := ComputeStats(&Beatmap{})
	if s.Notes != 0 || s.DurationMs != 0 || s.BPM != 0 || s.NPSAvg != 0 || s.NPSPeak != 0 {
		t.Errorf("empty stats = %+v, want zeros", s)
	}
	if z := ComputeStats(nil); z.Keys != 0 {
		t.Errorf("nil stats = %+v", z)
	}
}

func TestParseBeatmapMalformedNoPanic(t *testing.T) {
	cases := []string{
		"",
		"\x00\x01\xff\xfe binary garbage",
		"[",
		"[]",
		"[[[[[]]]]]",
		"[General]",
		"[General]\nMode:",
		"[General]\nMode: 99999999999999999999999",
		"[Difficulty]\nCircleSize: NaN",
		"[Difficulty]\nCircleSize: -5",
		"[TimingPoints]\n,,,,,,,,",
		"[TimingPoints]\n0",
		"[TimingPoints]\n0,0,4,1,0,100,1,0",
		"[TimingPoints]\n:,:,:",
		"[HitObjects]\n,,,,",
		"[HitObjects]\n1,2,3",
		"[HitObjects]\n64,192,1000,129,0",
		"[HitObjects]\n64,192,1000,129,0,:",
		"[HitObjects]\n-1,-1,-1,-1,-1",
		"[HitObjects]\n99999999999999999999,192,1000,1,0",
		"[Events]\n0,0,\"",
		"[Events]\n0,0",
		"[Metadata]\nTitle",
		strings.Repeat("[HitObjects]\n", 1000),
		strings.Repeat("a", 2<<20), // line longer than scanner max => error, no panic
		"\ufeff",
		"osu file format v14\r\n[HitObjects]\r\n64,192,1000,1,0\r\n",
	}
	for i, c := range cases {
		func() {
			defer func() {
				if r := recover(); r != nil {
					t.Errorf("case %d panicked: %v", i, r)
				}
			}()
			bm, _ := ParseBeatmap(strings.NewReader(c))
			_ = ComputeStats(bm)
			_ = ValidateChart(Chart{Beatmap: bm})
		}()
	}
	if _, err := ParseBeatmap(nil); err == nil {
		t.Error("ParseBeatmap(nil): want error")
	}
}

func writeZip(t *testing.T, path string, files map[string]string) {
	t.Helper()
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	zw := zip.NewWriter(f)
	for name, content := range files {
		w, err := zw.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := w.Write([]byte(content)); err != nil {
			t.Fatal(err)
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	f.Close()
}

func TestLoadChartsOszAndMalformed(t *testing.T) {
	dir := t.TempDir()
	osz := filepath.Join(dir, "set.osz")
	writeZip(t, osz, map[string]string{
		"a [Normal].osu": statsBeatmap,
		"b [Hard].osu":   strings.Replace(statsBeatmap, "CircleSize:4", "CircleSize:6", 1),
		"broken.osu":     "[HitObjects]\nxx,192,1000,1,0\n",
		"audio.wav":      "not really audio",
	})
	charts, err := LoadCharts(osz)
	if err != nil {
		t.Fatalf("LoadCharts: %v", err)
	}
	if len(charts) != 3 {
		t.Fatalf("charts = %d, want 3", len(charts))
	}
	bad := 0
	for _, c := range charts {
		if c.Err != nil {
			bad++
		}
	}
	if bad != 1 {
		t.Errorf("broken charts = %d, want 1", bad)
	}

	notZip := filepath.Join(dir, "bad.osz")
	os.WriteFile(notZip, []byte("this is not a zip"), 0644)
	if _, err := LoadCharts(notZip); err == nil {
		t.Error("LoadCharts(non-zip .osz): want error")
	}
	empty := filepath.Join(dir, "empty.osz")
	writeZip(t, empty, map[string]string{"readme.txt": "hi"})
	if _, err := LoadCharts(empty); err == nil {
		t.Error("LoadCharts(osz without .osu): want error")
	}
	if _, err := LoadCharts(filepath.Join(dir, "missing.osu")); err == nil {
		t.Error("LoadCharts(missing): want error")
	}
	txt := filepath.Join(dir, "x.txt")
	os.WriteFile(txt, []byte("x"), 0644)
	if _, err := LoadCharts(txt); err == nil {
		t.Error("LoadCharts(.txt): want error")
	}
	if _, err := LoadCharts(dir); err == nil {
		t.Error("LoadCharts(directory): want error")
	}
}

func TestValidateChart(t *testing.T) {
	bm, _ := ParseBeatmap(strings.NewReader(statsBeatmap))
	if issues := ValidateChart(Chart{Beatmap: bm}); HasErrors(issues) {
		t.Errorf("valid chart reported errors: %+v", issues)
	}
	std, _ := ParseBeatmap(strings.NewReader(strings.Replace(statsBeatmap, "Mode: 3", "Mode: 0", 1)))
	if !HasErrors(ValidateChart(Chart{Beatmap: std})) {
		t.Error("standard-mode chart should be invalid")
	}
	hold, _ := ParseBeatmap(strings.NewReader("[General]\nMode: 3\n[HitObjects]\n64,192,2000,129,0,1000:0:0:0:0:\n"))
	if !HasErrors(ValidateChart(Chart{Beatmap: hold})) {
		t.Error("hold ending before start should be invalid")
	}
	if !HasErrors(ValidateChart(Chart{Beatmap: &Beatmap{Mode: 3}})) {
		t.Error("chart without hit objects should be invalid")
	}
}
