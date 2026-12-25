//go:build !js

package audio

// BrowserAudioLocked is always false outside the browser.
func BrowserAudioLocked() bool { return false }
