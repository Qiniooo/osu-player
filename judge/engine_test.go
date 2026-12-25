package judge

import (
	"math"
	"testing"
)

func TestWindowsOD(t *testing.T) {
	w := WindowsForOD(5)
	if w.Perfect != 16 || w.Great != 49 || w.Good != 82 || w.OK != 112 || w.Meh != 136 || w.Miss != 173 {
		t.Fatalf("OD5 windows = %+v", w)
	}
	w = WindowsForOD(8)
	if w.Great != 40 || w.Miss != 164 {
		t.Fatalf("OD8 windows = %+v", w)
	}
	cases := []struct {
		err  float64
		want Judgement
	}{{0, Perfect}, {16, Perfect}, {16.5, Great}, {49, Great}, {60, Good}, {100, OK}, {130, Meh}, {173, Miss}, {174, None}}
	w = WindowsForOD(5)
	for _, c := range cases {
		got, ok := w.Classify(c.err)
		if c.want == None {
			if ok {
				t.Errorf("err %v: expected outside window, got %v", c.err, got)
			}
			continue
		}
		if !ok || got != c.want {
			t.Errorf("err %v: got %v ok=%v want %v", c.err, got, ok, c.want)
		}
	}
}

func TestTapJudgementsAndCombo(t *testing.T) {
	e := New([]Note{{0, 1000, 0, false}, {1, 2000, 0, false}, {0, 3000, 0, false}}, 4, 5)
	e.Press(0, 1005) // perfect
	e.Release(0, 1050)
	e.Press(1, 2030) // great (30 <= 49)
	e.Press(0, 3070) // good
	s := e.Stats()
	if s.Counts[Perfect-1] != 1 || s.Counts[Great-1] != 1 || s.Counts[Good-1] != 1 {
		t.Fatalf("counts %v", s.Counts)
	}
	if s.Combo != 3 || s.MaxCombo != 3 {
		t.Fatalf("combo %d max %d", s.Combo, s.MaxCombo)
	}
	wantAcc := (1 + 1 + 2.0/3.0) / 3
	if math.Abs(s.Accuracy-wantAcc) > 1e-9 {
		t.Fatalf("accuracy %v want %v", s.Accuracy, wantAcc)
	}
	if s.Score <= 0 {
		t.Fatalf("score not increased")
	}
}

func TestMissedNoteBreaksCombo(t *testing.T) {
	e := New([]Note{{0, 1000, 0, false}, {0, 2000, 0, false}}, 4, 5)
	e.Press(0, 1000)
	e.Update(2000 + 173 + 1) // second note passes unhit
	s := e.Stats()
	if s.Counts[Miss-1] != 1 || s.Combo != 0 || s.MaxCombo != 1 {
		t.Fatalf("stats %+v", s)
	}
	if s.Health >= 1.0-0.0 && s.Counts[Perfect-1] == 0 {
		t.Fatalf("health unexpected %v", s.Health)
	}
	// Late press after the miss is an extra press, not a hit.
	e.Press(0, 2200)
	s = e.Stats()
	if s.ExtraPress != 1 || s.Counts[Miss-1] != 2 {
		t.Fatalf("late press: %+v", s)
	}
}

func TestExtraPressCounts(t *testing.T) {
	e := New([]Note{{0, 1000, 0, false}}, 4, 5)
	e.Press(2, 500)         // empty column
	e.Press(0, 1000-173-50) // too early for the note
	s := e.Stats()
	if s.ExtraPress != 2 || s.Counts[Miss-1] != 2 {
		t.Fatalf("extra presses: %+v", s)
	}
	if s.Accuracy != 0 {
		t.Fatalf("accuracy should be 0, got %v", s.Accuracy)
	}
	// The note itself is still hittable.
	e.Press(0, 1000)
	s = e.Stats()
	if s.Counts[Perfect-1] != 1 || s.Combo != 1 {
		t.Fatalf("note after extras: %+v", s)
	}
	// Pressing again on the same column after the note is consumed is extra.
	e.Release(0, 1010)
	e.Press(0, 1020)
	if e.Stats().ExtraPress != 3 {
		t.Fatalf("expected third extra press: %+v", e.Stats())
	}
}

func TestBadHitInsideMissWindow(t *testing.T) {
	e := New([]Note{{0, 1000, 0, false}}, 4, 5)
	e.Press(0, 1000+150) // between MEH (136) and MISS (173)
	s := e.Stats()
	if s.Counts[Miss-1] != 1 || s.ExtraPress != 0 {
		t.Fatalf("bad hit: %+v", s)
	}
}

func TestHoldPerfectHoldAndRelease(t *testing.T) {
	e := New([]Note{{1, 1000, 2000, true}}, 4, 5)
	e.Press(1, 1000)
	if !e.Holding(1) {
		t.Fatal("should be holding after head hit")
	}
	e.Update(1500)
	if e.Stats().Judged != 1 {
		t.Fatalf("tail judged too early: %+v", e.Stats())
	}
	e.Release(1, 2010)
	s := e.Stats()
	if s.Counts[Perfect-1] != 2 || s.Combo != 2 || !s.Finished {
		t.Fatalf("hold: %+v", s)
	}
}

func TestHoldEarlyRelease(t *testing.T) {
	e := New([]Note{{1, 1000, 2000, true}}, 4, 5)
	e.Press(1, 1000)
	e.Release(1, 1500) // far too early
	s := e.Stats()
	if s.Counts[Perfect-1] != 1 || s.Counts[Miss-1] != 1 || s.Combo != 0 {
		t.Fatalf("early release: %+v", s)
	}
	// Early but inside a window: graded by error.
	e = New([]Note{{1, 1000, 2000, true}}, 4, 5)
	e.Press(1, 1000)
	e.Release(1, 2000-60) // good window
	s = e.Stats()
	if s.Counts[Good-1] != 1 {
		t.Fatalf("graded early release: %+v", s)
	}
}

func TestHoldLateReleaseAndNeverRelease(t *testing.T) {
	e := New([]Note{{1, 1000, 2000, true}}, 4, 5)
	e.Press(1, 1000)
	e.Release(1, 2000+100) // OK window (<=112)
	if e.Stats().Counts[OK-1] != 1 {
		t.Fatalf("late graded release: %+v", e.Stats())
	}

	e = New([]Note{{1, 1000, 2000, true}}, 4, 5)
	e.Press(1, 1000)
	e.Update(2000 + 173 + 1) // never released
	s := e.Stats()
	if s.Counts[Miss-1] != 1 || s.Counts[Perfect-1] != 1 || !s.Finished {
		t.Fatalf("never released: %+v", s)
	}
	// Releasing afterwards does nothing more.
	e.Release(1, 2300)
	if e.Stats().Judged != 2 {
		t.Fatalf("release after tail miss counted again: %+v", e.Stats())
	}
}

func TestHoldMissedHeadThenGrabBody(t *testing.T) {
	e := New([]Note{{1, 1000, 2000, true}}, 4, 5)
	e.Update(1000 + 174) // head missed
	if e.Stats().Counts[Miss-1] != 1 {
		t.Fatalf("head miss: %+v", e.Stats())
	}
	e.Press(1, 1500) // grab body late
	if !e.Holding(1) {
		t.Fatal("late grab should hold")
	}
	if e.Stats().ExtraPress != 0 {
		t.Fatalf("late grab counted as extra: %+v", e.Stats())
	}
	e.Release(1, 2000)
	s := e.Stats()
	if s.Counts[Perfect-1] != 1 || s.Counts[Miss-1] != 1 {
		t.Fatalf("tail after late grab: %+v", s)
	}

	// Missed head and never grabbed: tail misses too.
	e = New([]Note{{1, 1000, 2000, true}}, 4, 5)
	e.Update(2000 + 174)
	s = e.Stats()
	if s.Counts[Miss-1] != 2 || !s.Finished {
		t.Fatalf("fully missed hold: %+v", s)
	}
}

func TestReleaseWithoutHoldIsIgnored(t *testing.T) {
	e := New([]Note{{0, 1000, 0, false}}, 4, 5)
	e.Release(0, 900)
	e.Press(0, 1000)
	e.Release(0, 1010)
	s := e.Stats()
	if s.Judged != 1 || s.Counts[Perfect-1] != 1 {
		t.Fatalf("tap release affected judgement: %+v", s)
	}
}

func TestHealthFails(t *testing.T) {
	var notes []Note
	for i := 0; i < 20; i++ {
		notes = append(notes, Note{0, float64(1000 + i*500), 0, false})
	}
	e := New(notes, 4, 5)
	e.Update(100000)
	s := e.Stats()
	if !s.Failed || s.Health != 0 || s.Counts[Miss-1] != 20 {
		t.Fatalf("fail: %+v", s)
	}
}

func TestSeekSkipsPassedNotesAndResets(t *testing.T) {
	e := New([]Note{{0, 1000, 0, false}, {0, 5000, 0, false}}, 4, 5)
	e.Press(0, 1000)
	e.SeekTo(3000)
	s := e.Stats()
	if s.Judged != 0 || s.Score != 0 {
		t.Fatalf("seek should reset score: %+v", s)
	}
	e.Update(6000)
	s = e.Stats()
	if s.Counts[Miss-1] != 1 {
		t.Fatalf("only the note after seek should be missable: %+v", s)
	}
	e.Reset()
	e.Update(6000)
	if e.Stats().Counts[Miss-1] != 2 {
		t.Fatalf("reset should restore all notes: %+v", e.Stats())
	}
}

func TestMalformedNotesDoNotPanic(t *testing.T) {
	defer func() {
		if r := recover(); r != nil {
			t.Fatalf("panic: %v", r)
		}
	}()
	e := New([]Note{{-1, 0, 0, false}, {9, 0, 0, true}, {0, 1000, 500, true}, {3, math.NaN(), 0, false}}, 4, math.NaN())
	e.Press(-5, 0)
	e.Press(7, 0)
	e.Release(-1, 0)
	e.Press(0, 1000)
	e.Release(0, 1000)
	e.Update(math.Inf(1))
	_ = e.Stats()
	_ = e.Notes()
}

func TestGrade(t *testing.T) {
	if Grade(1, 10, 10) != "SS" || Grade(0.96, 5, 10) != "S" || Grade(0.5, 0, 10) != "D" {
		t.Fatal("grade boundaries")
	}
	if MaxScore(1) != 320 || JudgementCount([]Note{{Hold: true}, {}}) != 3 {
		t.Fatal("max score / count")
	}
}
