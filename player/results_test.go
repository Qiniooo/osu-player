package player

import (
	"strings"
	"testing"

	"osu-player/judge"
	"osu-player/osu"
)

// TestResultsScreenTextForSimulatedStyles checks the text the results
// screen draws for the three scripted play styles on the synthetic chart.
func TestResultsScreenTextForSimulatedStyles(t *testing.T) {
	bm, err := osu.ParseBeatmapFile("../judge/testdata/sim4k.osu")
	if err != nil {
		t.Fatal(err)
	}
	var notes []judge.Note
	for _, h := range bm.HitObjects {
		n := judge.Note{Column: h.Column, Time: float64(h.Time), Hold: h.IsHold}
		if h.IsHold {
			n.EndTime = float64(h.HoldEndTime)
		}
		notes = append(notes, n)
	}
	script := func(shift float64) []judge.Input {
		var in []judge.Input
		for _, n := range notes {
			in = append(in, judge.Input{TimeMs: n.Time + shift, Column: n.Column, Down: true})
			if n.Hold {
				in = append(in, judge.Input{TimeMs: n.EndTime + shift, Column: n.Column})
			} else {
				in = append(in, judge.Input{TimeMs: n.Time + shift + 60, Column: n.Column})
			}
		}
		return in
	}
	cases := []struct {
		name  string
		in    []judge.Input
		wants []string
	}{
		{"all-perfect", script(0), []string{"SS", "Score 7040", "Accuracy 100.00%    Max combo 22", "Perfect  22", "Miss     0", "Extra    0"}},
		{"all-miss", nil, []string{"D", "Score 0", "Accuracy 0.00%    Max combo 0", "Perfect  0", "Miss     22", "Extra    0"}},
		{"50ms-early", script(-50), []string{"D", "Score 4400", "Accuracy 66.67%    Max combo 22", "Good     22", "Miss     0"}},
	}
	for _, c := range cases {
		e := judge.New(notes, bm.GetKeyCount(), bm.OverallDifficulty)
		judge.Replay(e, &judge.FakeClock{}, c.in, 20000)
		lines := ResultsSummary(e.Stats())
		got := strings.Join(lines, "\n")
		t.Logf("%s results screen text:\n%s", c.name, got)
		for _, w := range c.wants {
			found := false
			for _, l := range lines {
				if l == w {
					found = true
				}
			}
			if !found {
				t.Errorf("%s: results text missing %q\n%s", c.name, w, got)
			}
		}
	}
}
