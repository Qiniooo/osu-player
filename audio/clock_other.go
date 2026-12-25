//go:build !js

package audio

// Desktop builds keep using the underlying audio player's position.
type wallClock struct{}

func (p *Player) clockPlay()                {}
func (p *Player) clockPause()               {}
func (p *Player) clockSeek(seconds float64) {}
func (p *Player) clockReset()               {}

func (p *Player) clockPosition() (float64, bool) { return 0, false }
func (p *Player) clockNearEnd() (bool, bool)     { return false, false }
