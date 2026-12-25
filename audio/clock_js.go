//go:build js

package audio

import "time"

// Browser clock. In the browser the audio context only starts after a
// user gesture. The WASM build uses wall-clock time plus an anchor
// offset as its position clock.
//
// While the browser AudioContext is locked (suspended, no user gesture
// yet), the clock does not advance: the chart stays where it is instead
// of scrolling silently. When the context starts running again the clock
// continues from the frozen position, so audio and chart stay together.

type wallClock struct {
	base    float64 // position in seconds at the anchor
	anchor  time.Time
	running bool
	set     bool
	frozen  bool // true while held by the audio lock
}

func (p *Player) syncLock() {
	locked := BrowserAudioLocked()
	if locked && !p.wall.frozen {
		p.wall.base = p.wallNow()
		p.wall.running = false
		p.wall.frozen = true
	} else if !locked && p.wall.frozen {
		p.wall.frozen = false
		if p.status == StatusPlaying {
			p.wall.anchor = time.Now()
			p.wall.running = true
		}
	}
}

func (p *Player) wallNow() float64 {
	pos := p.wall.base
	if p.wall.running && !p.wall.frozen {
		pos += time.Since(p.wall.anchor).Seconds()
	}
	if p.duration > 0 && pos > p.duration.Seconds() {
		pos = p.duration.Seconds()
	}
	if pos < 0 {
		pos = 0
	}
	return pos
}

func (p *Player) clockPlay() {
	p.wall.set = true
	if BrowserAudioLocked() {
		p.wall.frozen = true
		p.wall.running = false
		return
	}
	p.wall.frozen = false
	if !p.wall.running {
		p.wall.anchor = time.Now()
		p.wall.running = true
	}
}

func (p *Player) clockPause() {
	p.syncLock()
	p.wall.base = p.wallNow()
	p.wall.running = false
	p.wall.set = true
}

func (p *Player) clockSeek(seconds float64) {
	p.wall.base = seconds
	p.wall.anchor = time.Now()
	p.wall.set = true
}

func (p *Player) clockReset() {
	p.wall = wallClock{}
}

// clockPosition returns the wall-clock position and true when the wall
// clock is in use.
func (p *Player) clockPosition() (float64, bool) {
	p.syncLock()
	if !p.wall.set {
		// Audio loaded but never started: still report locked state via sync.
		return 0, false
	}
	return p.wallNow(), true
}

// clockNearEnd reports whether playback is at the end, using the wall clock.
func (p *Player) clockNearEnd() (bool, bool) {
	if p.duration <= 0 {
		return false, true
	}
	return p.wallNow() >= p.duration.Seconds()-0.1, true
}
