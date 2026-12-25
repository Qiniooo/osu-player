package judge

import (
	"fmt"
	"os"
	"strings"
	"testing"

	"osu-player/osu"
)

func loadSimChart(t *testing.T) ([]Note, int, float64) {
	t.Helper()
	bm, err := osu.ParseBeatmapFile("testdata/sim4k.osu")
	if err != nil {
		t.Fatal(err)
	}
	var notes []Note
	for _, h := range bm.HitObjects {
		n := Note{Column: h.Column, Time: float64(h.Time), Hold: h.IsHold}
		if h.IsHold {
			n.EndTime = float64(h.HoldEndTime)
		}
		notes = append(notes, n)
	}
	return notes, bm.GetKeyCount(), bm.OverallDifficulty
}

// script builds key events that hit every note (head and tail) shifted by shift ms.
func script(notes []Note, shift float64) []Input {
	var in []Input
	for _, n := range notes {
		in = append(in, Input{n.Time + shift, n.Column, true})
		if n.Hold {
			in = append(in, Input{n.EndTime + shift, n.Column, false})
		} else {
			in = append(in, Input{n.Time + shift + 60, n.Column, false})
		}
	}
	return in
}

func summarize(name string, s Stats) string {
	total := 0
	for _, c := range s.Counts {
		total += c
	}
	return fmt.Sprintf("%s: grade=%s score=%d accuracy=%.2f%% maxcombo=%d health=%.3f failed=%v perfect=%d great=%d good=%d ok=%d meh=%d miss=%d extra=%d judged=%d",
		name, Grade(s.Accuracy, s.Counts[0], total), s.Score, s.Accuracy*100, s.MaxCombo, s.Health, s.Failed,
		s.Counts[0], s.Counts[1], s.Counts[2], s.Counts[3], s.Counts[4], s.Counts[5], s.ExtraPress, s.Judged)
}

func TestSimulatedPlayStyles(t *testing.T) {
	notes, keys, od := loadSimChart(t)
	if len(notes) != 19 || JudgementCount(notes) != 22 {
		t.Fatalf("chart: %d notes, %d judgements", len(notes), JudgementCount(notes))
	}
	var report []string

	// Style 1: all perfect.
	e := New(notes, keys, od)
	Replay(e, &FakeClock{}, script(notes, 0), 20000)
	s := e.Stats()
	report = append(report, summarize("all-perfect", s))
	if s.Counts[Perfect-1] != 22 || s.Judged != 22 || s.MaxCombo != 22 || s.Accuracy != 1 || !s.Finished {
		t.Errorf("all-perfect: %+v", s)
	}
	if s.Score != MaxScore(22) {
		t.Errorf("all-perfect score %d want %d", s.Score, MaxScore(22))
	}

	// Style 2: no input at all, every note and hold missed.
	e = New(notes, keys, od)
	Replay(e, &FakeClock{}, nil, 20000)
	s = e.Stats()
	report = append(report, summarize("all-miss", s))
	if s.Counts[Miss-1] != 22 || s.Accuracy != 0 || s.Score != 0 || s.MaxCombo != 0 || !s.Failed {
		t.Errorf("all-miss: %+v", s)
	}

	// Style 3: every press and release 50 ms early. OD5: Great <= 49, so 50 ms is Good.
	e = New(notes, keys, od)
	Replay(e, &FakeClock{}, script(notes, -50), 20000)
	s = e.Stats()
	report = append(report, summarize("50ms-early", s))
	if s.Counts[Good-1] != 22 || s.Judged != 22 || s.MaxCombo != 22 {
		t.Errorf("50ms-early: %+v", s)
	}
	if want := 2.0 / 3.0; s.Accuracy < want-1e-9 || s.Accuracy > want+1e-9 {
		t.Errorf("50ms-early accuracy %v want %v", s.Accuracy, want)
	}

	out := strings.Join(report, "\n") + "\n"
	t.Log("\n" + out)
	if p := os.Getenv("STAGE2_SIM_REPORT"); p != "" {
		if err := os.WriteFile(p, []byte(out), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}
