// Package judge implements osu!mania keyboard judgement independently of
// any rendering or audio code, so it can be unit tested.
//
// Rules implemented:
//   - A key press is matched to the earliest unjudged note (tap or long
//     note head) in that column.
//   - If that note is still too far in the future (outside the miss
//     window), or there is no such note, the press is an extra press
//     ("ghost tap"): it breaks combo, counts toward accuracy as 0 and
//     drains health.
//   - A press inside the outer (miss) window but outside the MEH window
//     is a "bad hit": the note is consumed as a miss.
//   - A note that is never pressed before its miss window ends is a miss.
//   - Long notes are judged twice: the head on press and the tail on
//     release. Releasing early is judged by how early; holding past the
//     tail's late window without releasing is a late-release miss.
//     Releasing a key that is not holding a long note does nothing.
package judge

import "math"

// Judgement is the result of one judged event.
type Judgement int

const (
	None Judgement = iota
	Perfect
	Great
	Good
	OK
	Meh
	Miss
)

func (j Judgement) String() string {
	switch j {
	case Perfect:
		return "PERFECT"
	case Great:
		return "GREAT"
	case Good:
		return "GOOD"
	case OK:
		return "OK"
	case Meh:
		return "MEH"
	case Miss:
		return "MISS"
	}
	return ""
}

// Value is the score value of a judgement (320..0).
func (j Judgement) Value() int {
	switch j {
	case Perfect:
		return 320
	case Great:
		return 300
	case Good:
		return 200
	case OK:
		return 100
	case Meh:
		return 50
	}
	return 0
}

// AccuracyWeight is the accuracy contribution (1.0 .. 0.0).
func (j Judgement) AccuracyWeight() float64 {
	switch j {
	case Perfect, Great:
		return 1
	case Good:
		return 2.0 / 3.0
	case OK:
		return 1.0 / 3.0
	case Meh:
		return 1.0 / 6.0
	}
	return 0
}

// Windows holds the maximum hit error in milliseconds for each judgement.
type Windows struct {
	Perfect, Great, Good, OK, Meh, Miss float64
}

// WindowsForOD returns the osu!mania ScoreV1 hit windows for an overall
// difficulty. Values are truncated toward zero like the reference game.
func WindowsForOD(od float64) Windows {
	if math.IsNaN(od) {
		od = 5
	}
	if od < 0 {
		od = 0
	}
	if od > 10 {
		od = 10
	}
	w := func(base float64) float64 { return math.Trunc(base - 3*od) }
	return Windows{Perfect: 16, Great: w(64), Good: w(97), OK: w(127), Meh: w(151), Miss: w(188)}
}

// Classify returns the judgement for an absolute hit error in ms.
// ok is false when the error is outside the miss window.
func (w Windows) Classify(absErr float64) (Judgement, bool) {
	switch {
	case absErr <= w.Perfect:
		return Perfect, true
	case absErr <= w.Great:
		return Great, true
	case absErr <= w.Good:
		return Good, true
	case absErr <= w.OK:
		return OK, true
	case absErr <= w.Meh:
		return Meh, true
	case absErr <= w.Miss:
		return Miss, true
	}
	return None, false
}

// Note is one chart object. Times are milliseconds.
type Note struct {
	Column  int
	Time    float64
	EndTime float64
	Hold    bool
}

type noteState struct {
	Note
	headDone bool
	head     Judgement
	tailDone bool
	tail     Judgement
	holding  bool
	skipped  bool // excluded after a seek past it
}

// Stats is a snapshot of the score state.
type Stats struct {
	Score      int
	Combo      int
	MaxCombo   int
	Accuracy   float64 // 0..1
	Health     float64 // 0..1
	Counts     [6]int  // indexed by Judgement-1: Perfect..Miss
	ExtraPress int
	Judged     int // judgements + extra presses counted for accuracy
	Failed     bool
	Finished   bool
}

// Engine tracks judgement for one play.
type Engine struct {
	notes   []noteState
	keys    int
	windows Windows
	held    []bool // physical key state per column

	score, combo, maxCombo int
	accSum                 float64
	judged                 int
	counts                 [6]int
	extra                  int
	health                 float64
	failed                 bool
	last                   Judgement
	lastAt                 float64
	lastExtra              bool
	now                    float64
}

const startHealth = 0.8

// New creates an engine. notes need not be sorted.
func New(notes []Note, keys int, od float64) *Engine {
	if keys < 1 {
		keys = 1
	}
	e := &Engine{keys: keys, windows: WindowsForOD(od), held: make([]bool, keys)}
	for _, n := range notes {
		if n.Column < 0 || n.Column >= keys {
			continue
		}
		if n.Hold && n.EndTime < n.Time {
			n.EndTime = n.Time
		}
		e.notes = append(e.notes, noteState{Note: n})
	}
	// insertion sort by time, stable
	for i := 1; i < len(e.notes); i++ {
		for j := i; j > 0 && e.notes[j].Time < e.notes[j-1].Time; j-- {
			e.notes[j], e.notes[j-1] = e.notes[j-1], e.notes[j]
		}
	}
	e.health = startHealth
	return e
}

// Windows returns the hit windows in use.
func (e *Engine) Windows() Windows { return e.windows }

// LastJudgement returns the most recent judgement, when it happened and
// whether it was an extra press.
func (e *Engine) LastJudgement() (Judgement, float64, bool) {
	return e.last, e.lastAt, e.lastExtra
}

func (e *Engine) record(j Judgement, at float64, extra bool) {
	if j == None {
		return
	}
	e.counts[j-1]++
	e.judged++
	e.accSum += j.AccuracyWeight()
	if extra {
		e.extra++
	}
	if j == Miss {
		e.combo = 0
	} else {
		e.combo++
		if e.combo > e.maxCombo {
			e.maxCombo = e.combo
		}
	}
	// Combo-weighted score, normalised later for display.
	e.score += j.Value() * (1 + e.combo/100)
	switch j {
	case Perfect:
		e.health += 0.010
	case Great:
		e.health += 0.008
	case Good:
		e.health += 0.004
	case OK:
		e.health -= 0.010
	case Meh:
		e.health -= 0.030
	case Miss:
		if extra {
			e.health -= 0.040
		} else {
			e.health -= 0.080
		}
	}
	if e.health > 1 {
		e.health = 1
	}
	if e.health <= 0 {
		e.health = 0
		e.failed = true
	}
	e.last, e.lastAt, e.lastExtra = j, at, extra
}

// Update advances automatic judgements (misses) to time nowMs.
func (e *Engine) Update(nowMs float64) {
	e.now = nowMs
	for i := range e.notes {
		n := &e.notes[i]
		if n.skipped {
			continue
		}
		if !n.headDone && nowMs > n.Time+e.windows.Miss {
			n.headDone = true
			n.head = Miss
			e.record(Miss, nowMs, false)
		}
		if n.Hold && !n.tailDone {
			if n.holding && nowMs > n.EndTime+e.windows.Miss {
				// Held through the tail's late window: late release miss.
				n.holding = false
				n.tailDone = true
				n.tail = Miss
				e.record(Miss, nowMs, false)
			} else if !n.holding && n.headDone && n.head == Miss && nowMs > n.EndTime+e.windows.Miss {
				// Head missed and body never grabbed: tail missed too.
				n.tailDone = true
				n.tail = Miss
				e.record(Miss, nowMs, false)
			} else if !n.holding && n.headDone && n.head != Miss && nowMs > n.EndTime+e.windows.Miss {
				// Head hit but key was released before the tail window
				// opened; the release was already judged. Safety net.
				n.tailDone = true
				n.tail = Miss
				e.record(Miss, nowMs, false)
			}
		}
	}
}

// Press handles a key-down in column at time t (ms).
func (e *Engine) Press(column int, t float64) {
	if column < 0 || column >= e.keys {
		return
	}
	e.Update(t)
	e.held[column] = true

	// A long note whose head was missed can still be grabbed by its body.
	for i := range e.notes {
		n := &e.notes[i]
		if n.skipped || n.Column != column || !n.Hold || n.tailDone || n.holding {
			continue
		}
		if n.headDone && n.head == Miss && t >= n.Time && t <= n.EndTime+e.windows.Miss {
			// Only grab if no earlier unjudged head in this column is closer.
			if e.earlierHeadPending(column, i, t) {
				break
			}
			n.holding = true
			return
		}
	}

	idx := -1
	for i := range e.notes {
		n := &e.notes[i]
		if n.skipped || n.Column != column || n.headDone {
			continue
		}
		idx = i
		break
	}
	if idx < 0 {
		e.record(Miss, t, true)
		return
	}
	n := &e.notes[idx]
	if t < n.Time-e.windows.Miss {
		e.record(Miss, t, true)
		return
	}
	j, _ := e.windows.Classify(math.Abs(t - n.Time))
	n.headDone = true
	n.head = j
	if n.Hold && j != Miss {
		n.holding = true
	}
	e.record(j, t, false)
}

func (e *Engine) earlierHeadPending(column, before int, t float64) bool {
	for i := 0; i < before; i++ {
		n := &e.notes[i]
		if !n.skipped && n.Column == column && !n.headDone && t >= n.Time-e.windows.Miss {
			return true
		}
	}
	return false
}

// Release handles a key-up in column at time t (ms).
func (e *Engine) Release(column int, t float64) {
	if column < 0 || column >= e.keys {
		return
	}
	e.Update(t)
	e.held[column] = false
	for i := range e.notes {
		n := &e.notes[i]
		if n.skipped || n.Column != column || !n.Hold || !n.holding || n.tailDone {
			continue
		}
		n.holding = false
		n.tailDone = true
		var j Judgement
		if t < n.EndTime-e.windows.Miss {
			j = Miss // released before the tail window opened
		} else {
			j, _ = e.windows.Classify(math.Abs(t - n.EndTime))
		}
		n.tail = j
		e.record(j, t, false)
		return
	}
}

// Holding reports whether column is currently holding a long note.
func (e *Engine) Holding(column int) bool {
	for i := range e.notes {
		n := &e.notes[i]
		if n.Column == column && n.holding {
			return true
		}
	}
	return false
}

// NoteView exposes note state for rendering.
type NoteView struct {
	Note
	HeadDone, TailDone, Holding, Skipped bool
	Head, Tail                           Judgement
}

// Notes returns the notes in time order with their state.
func (e *Engine) Notes() []NoteView {
	out := make([]NoteView, len(e.notes))
	for i, n := range e.notes {
		out[i] = NoteView{Note: n.Note, HeadDone: n.headDone, TailDone: n.tailDone, Holding: n.holding, Skipped: n.skipped, Head: n.head, Tail: n.tail}
	}
	return out
}

// SeekTo moves judgement to time t. Notes fully passed before t are
// skipped (not counted), everything else is reset to unjudged, and
// score, combo, accuracy and health are reset, so a seek is a practice
// jump rather than a scored continuation.
func (e *Engine) SeekTo(t float64) {
	for i := range e.notes {
		n := &e.notes[i]
		end := n.Time
		if n.Hold {
			end = n.EndTime
		}
		*n = noteState{Note: n.Note, skipped: end+e.windows.Miss < t}
	}
	for i := range e.held {
		e.held[i] = false
	}
	e.score, e.combo, e.maxCombo = 0, 0, 0
	e.accSum, e.judged, e.extra = 0, 0, 0
	e.counts = [6]int{}
	e.health = startHealth
	e.failed = false
	e.last, e.lastExtra = None, false
	e.now = t
}

// Reset returns the engine to its initial state.
func (e *Engine) Reset() { e.SeekTo(math.Inf(-1)) }

// Finished reports whether every note has been fully judged.
func (e *Engine) Finished() bool {
	for i := range e.notes {
		n := &e.notes[i]
		if n.skipped {
			continue
		}
		if !n.headDone || (n.Hold && !n.tailDone) {
			return false
		}
	}
	return true
}

// Stats returns the current score state.
func (e *Engine) Stats() Stats {
	s := Stats{
		Score: e.score, Combo: e.combo, MaxCombo: e.maxCombo,
		Health: e.health, Counts: e.counts, ExtraPress: e.extra,
		Judged: e.judged, Failed: e.failed, Finished: e.Finished(),
		Accuracy: 1,
	}
	if e.judged > 0 {
		s.Accuracy = e.accSum / float64(e.judged)
	}
	return s
}

// MaxScore is the score a perfect play of n judgements would reach.
func MaxScore(n int) int {
	total := 0
	for c := 1; c <= n; c++ {
		total += 320 * (1 + c/100)
	}
	return total
}

// JudgementCount returns how many judgements a chart produces (long
// notes count twice).
func JudgementCount(notes []Note) int {
	c := 0
	for _, n := range notes {
		c++
		if n.Hold {
			c++
		}
	}
	return c
}

// Grade returns SS/S/A/B/C/D for an accuracy in 0..1, with SS only for
// a full-perfect play.
func Grade(acc float64, perfects, total int) string {
	switch {
	case total > 0 && perfects == total:
		return "SS"
	case acc >= 0.95:
		return "S"
	case acc >= 0.90:
		return "A"
	case acc >= 0.80:
		return "B"
	case acc >= 0.70:
		return "C"
	}
	return "D"
}

// Clock supplies the current chart time in milliseconds. The engine
// itself never reads wall-clock time; callers pass times in, and a
// Driver can pull them from a Clock, real or fake.
type Clock interface {
	NowMs() float64
}

// FakeClock is a manually advanced clock for tests and simulations.
type FakeClock struct{ ms float64 }

// NowMs returns the fake time.
func (c *FakeClock) NowMs() float64 { return c.ms }

// Set moves the fake clock to ms.
func (c *FakeClock) Set(ms float64) { c.ms = ms }

// Advance moves the fake clock forward by ms.
func (c *FakeClock) Advance(ms float64) { c.ms += ms }

// Input is one scripted key event.
type Input struct {
	TimeMs float64
	Column int
	Down   bool
}

// Driver applies inputs and automatic misses in time order using a clock.
type Driver struct {
	Engine *Engine
	Clock  Clock
}

// Tick runs automatic judgements up to the clock's current time.
func (d *Driver) Tick() { d.Engine.Update(d.Clock.NowMs()) }

// Press sends a key-down at the clock's current time.
func (d *Driver) Press(col int) { d.Engine.Press(col, d.Clock.NowMs()) }

// Release sends a key-up at the clock's current time.
func (d *Driver) Release(col int) { d.Engine.Release(col, d.Clock.NowMs()) }

// Replay feeds inputs sorted by time into the engine, advancing the fake
// clock to each event and finally to endMs. It never sleeps.
func Replay(e *Engine, c *FakeClock, inputs []Input, endMs float64) {
	in := append([]Input(nil), inputs...)
	for i := 1; i < len(in); i++ {
		for j := i; j > 0 && in[j].TimeMs < in[j-1].TimeMs; j-- {
			in[j], in[j-1] = in[j-1], in[j]
		}
	}
	for _, ev := range in {
		if ev.TimeMs > c.NowMs() {
			c.Set(ev.TimeMs)
		}
		e.Update(c.NowMs())
		if ev.Down {
			e.Press(ev.Column, c.NowMs())
		} else {
			e.Release(ev.Column, c.NowMs())
		}
	}
	if endMs > c.NowMs() {
		c.Set(endMs)
	}
	e.Update(c.NowMs())
}
