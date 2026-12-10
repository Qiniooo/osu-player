package osu

import (
	"os"
	"path/filepath"
	"testing"
)

func writeV05BeatmapFile(t *testing.T, content string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "test.osu")
	if err := os.WriteFile(path, []byte(content), 0644); err != nil {
		t.Fatalf("write beatmap: %v", err)
	}
	return path
}

const v05MinimalBeatmap = `[General]
AudioFilename: audio.mp3
Mode: 3

[Difficulty]
CircleSize: 4

[Events]
0,0,"bg.jpg",0,0

[TimingPoints]
0,500,4,1,0,100,1,0
1000,-250,4,1,0,100,0,0

[HitObjects]
64,192,1000,1,0
128,192,1500,129,0,2000:0:0:0:0:
512,192,2500,1,0
`

func TestV05GetColumnMapping(t *testing.T) {
	tests := []struct {
		x        int
		keyCount int
		want     int
	}{
		{-200, 4, 0},
		{-1, 4, 0},
		{0, 4, 0},
		{127, 4, 0},
		{128, 4, 1},
		{511, 4, 3},
		{512, 4, 3},
		{1000, 4, 3},
		{512, 7, 6},
		{0, 7, 0},
	}
	for _, tt := range tests {
		h := &HitObject{X: tt.x}
		if got := h.GetColumn(tt.keyCount); got != tt.want {
			t.Errorf("GetColumn(X=%d, keys=%d) = %d, want %d", tt.x, tt.keyCount, got, tt.want)
		}
	}
}

func TestV05ParseHoldNoteAndColumns(t *testing.T) {
	bm, err := ParseBeatmapFile(writeV05BeatmapFile(t, v05MinimalBeatmap))
	if err != nil {
		t.Fatalf("ParseBeatmapFile: %v", err)
	}
	if len(bm.HitObjects) != 3 {
		t.Fatalf("HitObjects = %d, want 3", len(bm.HitObjects))
	}
	normal := bm.HitObjects[0]
	if normal.IsHold {
		t.Error("first object should not be a hold note")
	}
	if normal.Column != 0 {
		t.Errorf("first object column = %d, want 0", normal.Column)
	}
	hold := bm.HitObjects[1]
	if !hold.IsHold {
		t.Error("second object (type 129) should be a hold note")
	}
	if hold.HoldEndTime != 2000 {
		t.Errorf("hold HoldEndTime = %d, want 2000", hold.HoldEndTime)
	}
	if hold.Column != 1 {
		t.Errorf("hold column = %d, want 1", hold.Column)
	}
	// X=512 boundary clamps to the last column.
	if got := bm.HitObjects[2].Column; got != 3 {
		t.Errorf("X=512 column = %d, want 3", got)
	}
	if bm.Mode != 3 {
		t.Errorf("Mode = %d, want 3", bm.Mode)
	}
	if bm.BackgroundImage != "bg.jpg" {
		t.Errorf("BackgroundImage = %q, want bg.jpg", bm.BackgroundImage)
	}
}

func TestV05InheritedTimingPoint(t *testing.T) {
	bm, err := ParseBeatmapFile(writeV05BeatmapFile(t, v05MinimalBeatmap))
	if err != nil {
		t.Fatalf("ParseBeatmapFile: %v", err)
	}
	if len(bm.TimingPoints) != 2 {
		t.Fatalf("TimingPoints = %d, want 2", len(bm.TimingPoints))
	}
	first := bm.TimingPoints[0]
	if !first.Uninherited || first.BeatLength != 500 || first.Time != 0 {
		t.Errorf("first timing point = %+v, want uninherited 500ms at 0", first)
	}
	second := bm.TimingPoints[1]
	if second.Uninherited {
		t.Error("second timing point should be inherited")
	}
	if second.BeatLength != -250 || second.Time != 1000 {
		t.Errorf("inherited timing point = %+v, want -250ms at 1000", second)
	}
}

func TestV05BOMAndCRLF(t *testing.T) {
	// BOM directly before the first section header, CRLF line endings.
	content := "\ufeff[General]\r\n" +
		"AudioFilename: audio.mp3\r\n" +
		"Mode: 3\r\n" +
		"\r\n" +
		"[Difficulty]\r\n" +
		"CircleSize: 4\r\n" +
		"\r\n" +
		"[HitObjects]\r\n" +
		"64,192,1000,1,0\r\n"
	bm, err := ParseBeatmapFile(writeV05BeatmapFile(t, content))
	if err != nil {
		t.Fatalf("ParseBeatmapFile: %v", err)
	}
	if bm.Mode != 3 {
		t.Errorf("Mode = %d, want 3 (BOM/CRLF handling)", bm.Mode)
	}
	if len(bm.HitObjects) != 1 || bm.HitObjects[0].Time != 1000 {
		t.Errorf("HitObjects = %+v, want one object at 1000ms", bm.HitObjects)
	}
}

func TestV05ParseEventsNonBackground(t *testing.T) {
	nonBackground := []string{
		`2,0,click.mp3`,
		`1,1234,notbg.jpg`,
		`0,500,notbg.jpg`,
		`4,0,storyboard.osb`,
	}
	for _, line := range nonBackground {
		bm := &Beatmap{}
		parseEvents(bm, line)
		if bm.BackgroundImage != "" {
			t.Errorf("parseEvents(%q): BackgroundImage = %q, want unset", line, bm.BackgroundImage)
		}
	}

	bm := &Beatmap{}
	parseEvents(bm, `0,0,"real-bg.jpg",0,0`)
	if bm.BackgroundImage != "real-bg.jpg" {
		t.Errorf("parseEvents background: BackgroundImage = %q, want real-bg.jpg", bm.BackgroundImage)
	}
}

func TestV05ParseKeyNumericErrors(t *testing.T) {
	cases := map[string]string{
		"bad Mode":         "[General]\nMode: abc\n",
		"bad CircleSize":   "[Difficulty]\nCircleSize: nope\n",
		"bad timing time":  "[TimingPoints]\nabc,500,4,1,0,100,1,0\n",
		"bad beat length":  "[TimingPoints]\n0,xyz,4,1,0,100,1,0\n",
		"bad hitobject x":  "[HitObjects]\nabc,192,1000,1,0\n",
		"bad hitobject y":  "[HitObjects]\n64,xyz,1000,1,0\n",
		"bad hitobject t":  "[HitObjects]\n64,192,xyz,1,0\n",
		"bad hitobject ty": "[HitObjects]\n64,192,1000,xyz,0\n",
		"bad hold end":     "[HitObjects]\n64,192,1000,129,0,abc:0:0:0:0:\n",
	}
	for name, content := range cases {
		t.Run(name, func(t *testing.T) {
			if _, err := ParseBeatmapFile(writeV05BeatmapFile(t, content)); err == nil {
				t.Errorf("ParseBeatmapFile(%s): want error, got nil", name)
			}
		})
	}
}
