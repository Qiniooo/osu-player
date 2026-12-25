package player

import (
	"fmt"
	"math"

	"osu-player/settings"
)

// WebState is a snapshot of the app used by the browser (WASM) host and
// by the demo page to display status. It is plain data so it can be
// serialised to JavaScript.
type WebState struct {
	Loaded   bool    `json:"loaded"`
	Mode     string  `json:"mode"`   // "playback" or "game"
	Screen   string  `json:"screen"` // game mode screen: select/play/pause/settings/results
	Playing  bool    `json:"playing"`
	Position float64 `json:"position"` // seconds
	Duration float64 `json:"duration"` // seconds
	Scroll   float64 `json:"scroll"`   // scroll speed (流速) in px/s
	Title    string  `json:"title"`
	Diff     string  `json:"difficulty"`
	Keys     int     `json:"keys"`
	Charts   int     `json:"charts"`
	HasAudio bool    `json:"hasAudio"`
	Score    int     `json:"score"`
	Combo    int     `json:"combo"`
	Accuracy float64 `json:"accuracy"`
	Health   float64 `json:"health"`
	Error    string  `json:"error"`
}

// SetMode switches between playback mode (game=false) and game mode.
func (a *App) SetMode(game bool) error {
	if a.inGame == game {
		return nil
	}
	a.toggle()
	if a.inGame != game {
		if a.gameErr != nil {
			return a.gameErr
		}
		return fmt.Errorf("could not switch mode")
	}
	return nil
}

// InGame reports whether game mode is active.
func (a *App) InGame() bool { return a.inGame }

// WebPlay starts or resumes playback / the game.
func (a *App) WebPlay() error {
	if a.inGame {
		m := a.game
		switch m.screen {
		case gmSelect:
			m.startChart(m.sel)
		case gmPause:
			m.screen = gmPlay
			m.resume()
			m.logState("resume")
		case gmResults:
			m.restart()
		case gmPlay:
			// already running
		default:
			return fmt.Errorf("cannot play from the settings screen")
		}
		return nil
	}
	if a.play == nil {
		return fmt.Errorf("nothing loaded")
	}
	return a.play.Play()
}

// WebPause pauses playback / the game.
func (a *App) WebPause() error {
	if a.inGame {
		m := a.game
		if m.screen == gmPlay {
			m.pause()
			m.screen = gmPause
			m.logState("pause")
		}
		return nil
	}
	if a.play == nil {
		return fmt.Errorf("nothing loaded")
	}
	return a.play.Pause()
}

// WebSeek seeks to the given position in seconds.
func (a *App) WebSeek(sec float64) error {
	if math.IsNaN(sec) || math.IsInf(sec, 0) {
		return fmt.Errorf("invalid seek position")
	}
	if a.inGame {
		m := a.game
		if m.engine == nil || (m.screen != gmPlay && m.screen != gmPause) {
			return fmt.Errorf("start the chart before seeking")
		}
		m.seekTo(sec)
		return nil
	}
	if a.play == nil {
		return fmt.Errorf("nothing loaded")
	}
	return a.play.Seek(sec)
}

// WebSetScroll sets the scroll speed (流速) in px/s. Playback mode uses
// discrete tiers, so the value is snapped to the nearest tier.
func (a *App) WebSetScroll(px float64) error {
	if math.IsNaN(px) || math.IsInf(px, 0) {
		return fmt.Errorf("invalid scroll speed")
	}
	if a.inGame {
		m := a.game
		if px < settings.MinScrollSpeed {
			px = settings.MinScrollSpeed
		}
		if px > settings.MaxScrollSpeed {
			px = settings.MaxScrollSpeed
		}
		m.scroll = px
		return nil
	}
	if a.play == nil {
		return fmt.Errorf("nothing loaded")
	}
	tier := int(math.Round((px - scrollTierMin) / scrollTierStep))
	maxTier := int((scrollTierMax - scrollTierMin) / scrollTierStep)
	if tier < 0 {
		tier = 0
	}
	if tier > maxTier {
		tier = maxTier
	}
	a.play.scrollTier = tier
	return nil
}

// WebSelectDifficulty selects a difficulty by index. In game mode on the
// select screen it only moves the cursor; during play it restarts with
// that difficulty. In playback mode it switches the beatmap.
func (a *App) WebSelectDifficulty(idx int) error {
	if a.inGame {
		m := a.game
		if idx < 0 || idx >= len(m.charts) {
			return fmt.Errorf("difficulty index %d out of range", idx)
		}
		if m.screen == gmSelect {
			m.sel = idx
			return nil
		}
		m.startChart(idx)
		return nil
	}
	if a.play == nil {
		return fmt.Errorf("nothing loaded")
	}
	if idx < 0 || idx >= len(a.play.beatmaps) {
		return fmt.Errorf("difficulty index %d out of range", idx)
	}
	a.play.selectBeatmap(idx)
	return nil
}

// WebState returns the current status snapshot.
func (a *App) WebState() WebState {
	var s WebState
	if a.gameErr != nil {
		s.Error = a.gameErr.Error()
	}
	if a.inGame {
		m := a.game
		s.Loaded = true
		s.Mode = "game"
		s.Screen = m.screen.String()
		s.Charts = len(m.charts)
		s.Scroll = m.scroll
		idx := m.sel
		if m.screen != gmSelect {
			idx = m.cur
		}
		if idx >= 0 && idx < len(m.charts) {
			s.Title = m.charts[idx].Title
			s.Diff = m.charts[idx].Version
			s.Keys = m.charts[idx].GetKeyCount()
		}
		if m.engine != nil && m.screen != gmSelect {
			s.Position = m.position()
			s.Duration = m.duration
			s.HasAudio = m.hasAudio
			s.Playing = m.screen == gmPlay
			st := m.engine.Stats()
			s.Score = st.Score
			s.Combo = st.Combo
			s.Accuracy = st.Accuracy
			s.Health = st.Health
		}
		return s
	}
	p := a.play
	if p == nil {
		return s
	}
	s.Loaded = true
	s.Mode = "playback"
	s.Screen = "playback"
	s.Charts = len(p.beatmaps)
	s.Scroll = p.getScrollSpeed()
	if p.beatmap != nil {
		s.Title = p.beatmap.Title
		s.Diff = p.beatmap.Version
		s.Keys = p.beatmap.GetKeyCount()
	}
	s.Position = p.GetPosition()
	s.Duration = p.GetDuration()
	s.Playing = p.IsPlaying()
	s.HasAudio = p.audioPl != nil && p.GetDuration() > 0
	return s
}
