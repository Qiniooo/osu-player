//go:build js

package audio

import "syscall/js"

// BrowserAudioLocked reports whether the browser audio context exists and
// is not running (suspended before a user gesture, or interrupted).
// When no AudioContext has been created yet, audio cannot be heard
// either, so that also counts as locked.
func BrowserAudioLocked() bool {
	arr := js.Global().Get("__audioContexts")
	if !arr.Truthy() || arr.Type() != js.TypeObject {
		return true
	}
	n := arr.Get("length").Int()
	if n == 0 {
		return true
	}
	for i := 0; i < n; i++ {
		c := arr.Index(i)
		if c.Truthy() && c.Get("state").String() == "running" {
			return false
		}
	}
	return true
}
