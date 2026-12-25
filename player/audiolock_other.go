//go:build !js

package player

import "github.com/hajimehoshi/ebiten/v2"

// drawAudioLockOverlay is only used by the browser build.
func drawAudioLockOverlay(screen *ebiten.Image) {}

// AudioLocked is always false on desktop.
func AudioLocked() bool { return false }
