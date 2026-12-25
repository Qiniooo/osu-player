package judge

import (
	"math"
	"testing"
)

// tapResult plays a single tap at noteTime+err and returns the judgement.
func tapResult(t *testing.T, errMs float64) Judgement {
	t.Helper()
	e := New([]Note{{Column: 0, Time: 1000}}, 4, 5)
	c := &FakeClock{}
	Replay(e, c, []Input{{1000 + errMs, 0, true}, {1100 + errMs, 0, false}}, 2000)
	for _, n := range e.Notes() {
		return n.Head
	}
	t.Fatal("no note")
	return None
}

func TestWindowBoundariesEveryJudgement(t *testing.T) {
	w := WindowsForOD(5)
	cases := []struct {
		name string
		edge float64
		at   Judgement
		off1 Judgement // judgement at edge+1 ms
	}{
		{"perfect", w.Perfect, Perfect, Great},
		{"great", w.Great, Great, Good},
		{"good", w.Good, Good, OK},
		{"ok", w.OK, OK, Meh},
		{"meh", w.Meh, Meh, Miss},
		{"miss", w.Miss, Miss, None}, // None: outside window, press is an extra press
	}
	for _, c := range cases {
		for _, sign := range []float64{-1, 1} {
			if got := tapResult(t, 0); got != Perfect {
				t.Fatalf("exact hit: got %v", got)
			}
			if got := tapResult(t, sign*c.edge); got != c.at {
				t.Errorf("%s edge %+vms: got %v want %v", c.name, sign*c.edge, got, c.at)
			}
			got := tapResult(t, sign*(c.edge+1))
			if c.off1 == None {
				// Outside the miss window the note is not consumed by the
				// press; it is later missed automatically, and the press
				// counts as an extra press.
				e := New([]Note{{Column: 0, Time: 1000}}, 4, 5)
				clk := &FakeClock{}
				p := 1000 + sign*(c.edge+1)
				Replay(e, clk, []Input{{p, 0, true}}, 2000)
				s := e.Stats()
				if sign < 0 {
					if s.ExtraPress != 1 || s.Counts[Miss-1] != 2 {
						t.Errorf("early outside miss window: %+v", s)
					}
				} else if s.Counts[Miss-1] != 2 || s.ExtraPress != 1 {
					// late press after auto miss: note missed + extra press
					t.Errorf("late outside miss window: %+v", s)
				}
				continue
			}
			if got != c.off1 {
				t.Errorf("%s edge%+v +1ms: got %v want %v", c.name, sign*c.edge, got, c.off1)
			}
		}
	}
}

func TestHealthIncreaseAndDecrease(t *testing.T) {
	e := New([]Note{{Column: 0, Time: 1000}, {Column: 0, Time: 2000}, {Column: 0, Time: 3000}}, 4, 5)
	h0 := e.Stats().Health
	e.Press(0, 1000)
	h1 := e.Stats().Health
	if !(h1 > h0) {
		t.Fatalf("perfect should increase health: %v -> %v", h0, h1)
	}
	e.Update(2000 + 174)
	h2 := e.Stats().Health
	if !(h2 < h1) {
		t.Fatalf("miss should decrease health: %v -> %v", h1, h2)
	}
	e.Press(1, 2900) // extra press on empty column
	h3 := e.Stats().Health
	if !(h3 < h2) {
		t.Fatalf("extra press should decrease health: %v -> %v", h2, h3)
	}
	e.Press(0, 3060) // good
	if h4 := e.Stats().Health; !(h4 > h3) {
		t.Fatalf("good should increase health: %v -> %v", h3, h4)
	}
}

func TestScoreAndAccuracyCalculation(t *testing.T) {
	// Three notes: perfect, great, good. Combo 1,2,3.
	e := New([]Note{{Column: 0, Time: 1000}, {Column: 1, Time: 2000}, {Column: 2, Time: 3000}}, 4, 5)
	e.Press(0, 1000)
	e.Press(1, 2030)
	e.Press(2, 3060)
	s := e.Stats()
	want := 320*(1+1/100) + 300*(1+2/100) + 200*(1+3/100)
	// integer division: combo/100 is 0 for combo < 100
	if s.Score != want {
		t.Fatalf("score %d want %d", s.Score, want)
	}
	wantAcc := (1 + 1 + 2.0/3.0) / 3
	if math.Abs(s.Accuracy-wantAcc) > 1e-12 {
		t.Fatalf("accuracy %v want %v", s.Accuracy, wantAcc)
	}

	// Combo weighting above 100.
	var notes []Note
	var in []Input
	for i := 0; i < 150; i++ {
		notes = append(notes, Note{Column: i % 4, Time: float64(1000 + i*200)})
		in = append(in, Input{float64(1000 + i*200), i % 4, true}, Input{float64(1050 + i*200), i % 4, false})
	}
	e = New(notes, 4, 5)
	Replay(e, &FakeClock{}, in, 100000)
	s = e.Stats()
	if s.Score != MaxScore(150) || s.Counts[Perfect-1] != 150 || s.Accuracy != 1 {
		t.Fatalf("perfect play score %d want %d stats %+v", s.Score, MaxScore(150), s)
	}
}

func TestComboBreakOnMissAndExtra(t *testing.T) {
	e := New([]Note{{Column: 0, Time: 1000}, {Column: 0, Time: 2000}, {Column: 0, Time: 3000}, {Column: 0, Time: 4000}}, 4, 5)
	e.Press(0, 1000)
	e.Press(0, 2000)
	if e.Stats().Combo != 2 {
		t.Fatal("combo 2")
	}
	e.Press(3, 2500) // extra
	if s := e.Stats(); s.Combo != 0 || s.MaxCombo != 2 {
		t.Fatalf("extra press should break combo: %+v", s)
	}
	e.Press(0, 3000)
	e.Update(4200) // miss last
	if s := e.Stats(); s.Combo != 0 || s.MaxCombo != 2 || s.Counts[Miss-1] != 2 {
		t.Fatalf("miss should break combo: %+v", s)
	}
}

func TestDriverUsesClock(t *testing.T) {
	e := New([]Note{{Column: 0, Time: 1000}}, 4, 5)
	c := &FakeClock{}
	d := &Driver{Engine: e, Clock: c}
	c.Set(1000)
	d.Press(0)
	d.Release(0)
	c.Advance(500)
	d.Tick()
	if s := e.Stats(); s.Counts[Perfect-1] != 1 || !s.Finished {
		t.Fatalf("driver: %+v", s)
	}
}
