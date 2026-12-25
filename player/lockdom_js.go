//go:build js

package player

import "syscall/js"

// setLockOverlayDOM shows an HTML overlay with the text "点击开始".
// The embedded fonts have no CJK glyphs, so the Chinese text is drawn by
// the browser instead of on the canvas.
func setLockOverlayDOM(show bool) {
	doc := js.Global().Get("document")
	if !doc.Truthy() {
		return
	}
	el := doc.Call("getElementById", "osu-audio-lock")
	if !el.Truthy() {
		if !show {
			return
		}
		el = doc.Call("createElement", "div")
		el.Set("id", "osu-audio-lock")
		el.Set("textContent", "点击开始")
		el.Set("style", "position:fixed;left:50%;top:50%;transform:translate(-50%,-78%);color:#eef3ff;font:700 40px system-ui,'Noto Sans CJK SC','PingFang SC','Microsoft YaHei',sans-serif;pointer-events:none;z-index:10;text-shadow:0 2px 8px rgba(0,0,0,.6);")
		doc.Get("body").Call("appendChild", el)
	}
	if show {
		el.Get("style").Set("display", "block")
	} else {
		el.Get("style").Set("display", "none")
	}
}
