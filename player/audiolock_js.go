//go:build js

package player

import (
	"github.com/hajimehoshi/ebiten/v2"

	audio2 "osu-player/audio"
)

// AudioLocked reports whether browser audio is locked (AudioContext not running).
func AudioLocked() bool { return audio2.BrowserAudioLocked() }

// drawAudioLockOverlay shows "点击开始" while browser audio is locked.
func drawAudioLockOverlay(screen *ebiten.Image) {
	locked := AudioLocked()
	setLockOverlayDOM(locked)
	if !locked {
		return
	}
	t := currentTheme()
	p := t.pal()
	t.rect(screen, alpha(p.Background, 0.72), 0, 0, screenWidth, screenHeight)
	w, h := 360.0, 150.0
	x, y := (screenWidth-w)/2, (screenHeight-h)/2
	t.roundRect(screen, p.Panel, x, y, w, h, 16)
	t.roundRect(screen, p.Accent, x, y, w, 4, 2)
	t.center(screen, "Click or press a key to enable audio", t.face("sans", 15), screenWidth/2, int(y)+112, p.Accent2)
	t.center(screen, "Chart and audio stay paused until then", t.face("sans", 13), screenWidth/2, int(y)+134, p.TextDim)
}
