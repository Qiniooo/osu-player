//go:build js

package main

import (
	"encoding/json"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"syscall/js"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/text"
	"golang.org/x/image/font"
	"golang.org/x/image/font/gofont/goregular"
	"golang.org/x/image/font/opentype"

	"osu-player/player"
)

// Browser build. The page drops (or posts) an .osz; the bytes are written
// into the in-memory filesystem that Go's js/wasm runtime provides and
// then loaded through the same code paths as the desktop build.

type command struct {
	kind string
	name string
	data []byte
	mode string
	num  float64
	idx  int
	// reply is called on the game goroutine after the command ran.
	reply func(result map[string]any)
}

type webHost struct {
	mu      sync.Mutex
	queue   []command
	app     *player.App
	name    string
	lastErr string
	loadSeq int

	fontLarge font.Face
	font      font.Face

	funcs []js.Func
}

func main() {
	h := &webHost{}
	tt, err := opentype.Parse(goregular.TTF)
	if err == nil {
		h.fontLarge, _ = opentype.NewFace(tt, &opentype.FaceOptions{Size: 26, DPI: 72, Hinting: font.HintingFull})
		h.font, _ = opentype.NewFace(tt, &opentype.FaceOptions{Size: 16, DPI: 72, Hinting: font.HintingFull})
	}
	h.expose()

	ebiten.SetWindowSize(800, 600)
	ebiten.SetWindowTitle("osu!mania Player")
	ebiten.SetTPS(60)
	if err := ebiten.RunGame(h); err != nil {
		log.Printf("game error: %v", err)
	}
}

func (h *webHost) push(c command) {
	h.mu.Lock()
	h.queue = append(h.queue, c)
	h.mu.Unlock()
}

func safeName(name string) string {
	name = filepath.Base(strings.ReplaceAll(name, "\\", "/"))
	name = strings.Map(func(r rune) rune {
		if r < 32 || strings.ContainsRune(`<>:"|?*`, r) {
			return '_'
		}
		return r
	}, name)
	if name == "" || name == "." || name == "/" {
		name = "dropped.osz"
	}
	return name
}

func (h *webHost) load(c command) error {
	name := safeName(c.name)
	ext := strings.ToLower(filepath.Ext(name))
	if ext != ".osz" && ext != ".osu" {
		return fmt.Errorf("unsupported file %q: drop a .osz (or .osu) file", name)
	}
	if len(c.data) == 0 {
		return fmt.Errorf("file %q is empty", name)
	}
	if err := os.MkdirAll("dropped", 0755); err != nil {
		return err
	}
	path := filepath.Join("dropped", name)
	if err := os.WriteFile(path, c.data, 0644); err != nil {
		return fmt.Errorf("cannot store dropped file: %w", err)
	}
	startGame := c.mode == "game"
	app, err := player.NewApp(path, "", startGame)
	if err != nil {
		return err
	}
	if h.app != nil {
		h.app.Close()
	}
	h.app = app
	h.name = name
	return nil
}

func (h *webHost) state() map[string]any {
	m := map[string]any{"ready": true, "file": h.name, "loaded": false, "mode": "idle", "lastError": h.lastErr, "loadSeq": h.loadSeq}
	if h.app == nil {
		return m
	}
	b, _ := json.Marshal(h.app.WebState())
	var st map[string]any
	_ = json.Unmarshal(b, &st)
	for k, v := range st {
		m[k] = v
	}
	m["file"] = h.name
	m["lastError"] = h.lastErr
	m["loadSeq"] = h.loadSeq
	return m
}

func (h *webHost) run(c command) {
	var err error
	h.loadSeq += 0
	switch c.kind {
	case "load":
		h.loadSeq++
		err = h.load(c)
	case "state":
	default:
		if h.app == nil {
			err = fmt.Errorf("no chart loaded; load a .osz first")
			break
		}
		switch c.kind {
		case "play":
			err = h.app.WebPlay()
		case "pause":
			err = h.app.WebPause()
		case "seek":
			err = h.app.WebSeek(c.num)
		case "speed", "scroll":
			err = h.app.WebSetScroll(c.num)
		case "mode":
			err = h.app.SetMode(c.mode == "game")
		case "difficulty":
			err = h.app.WebSelectDifficulty(c.idx)
		default:
			err = fmt.Errorf("unknown command %q", c.kind)
		}
	}
	if err != nil {
		h.lastErr = err.Error()
	} else if c.kind != "state" {
		h.lastErr = ""
	}
	res := h.state()
	res["command"] = c.kind
	res["ok"] = err == nil
	if err != nil {
		res["error"] = err.Error()
	}
	if c.reply != nil {
		c.reply(res)
	}
	h.postEvent(res)
}

func toJS(m map[string]any) js.Value {
	b, _ := json.Marshal(m)
	return js.Global().Get("JSON").Call("parse", string(b))
}

// postEvent notifies the page and, when embedded, the parent frame.
func (h *webHost) postEvent(res map[string]any) {
	msg := map[string]any{"source": "osu-player", "type": "result"}
	for k, v := range res {
		msg[k] = v
	}
	v := toJS(msg)
	js.Global().Call("dispatchEvent", js.Global().Get("CustomEvent").New("osu-player", map[string]any{"detail": v}))
	// The page decides the parent origin (never "*"); see player.html.
	if f := js.Global().Get("__osuPostToParent"); f.Type() == js.TypeFunction {
		f.Invoke(v)
	}
}

func bytesFromJS(v js.Value) ([]byte, error) {
	if !v.Truthy() {
		return nil, fmt.Errorf("missing data")
	}
	u8 := js.Global().Get("Uint8Array")
	if v.InstanceOf(u8) {
		b := make([]byte, v.Get("length").Int())
		js.CopyBytesToGo(b, v)
		return b, nil
	}
	if ab := js.Global().Get("ArrayBuffer"); v.InstanceOf(ab) {
		arr := u8.New(v)
		b := make([]byte, arr.Get("length").Int())
		js.CopyBytesToGo(b, arr)
		return b, nil
	}
	return nil, fmt.Errorf("data must be an ArrayBuffer or Uint8Array")
}

func (h *webHost) expose() {
	api := js.Global().Get("Object").New()

	loadFn := js.FuncOf(func(this js.Value, args []js.Value) any {
		if len(args) < 2 {
			return "load(name, bytes, mode?) requires 2 arguments"
		}
		data, err := bytesFromJS(args[1])
		if err != nil {
			return err.Error()
		}
		mode := ""
		if len(args) > 2 && args[2].Type() == js.TypeString {
			mode = args[2].String()
		}
		h.push(command{kind: "load", name: args[0].String(), data: data, mode: mode})
		return nil
	})
	cmdFn := js.FuncOf(func(this js.Value, args []js.Value) any {
		if len(args) < 1 {
			return "command(name, value?) requires a command name"
		}
		c := command{kind: args[0].String()}
		if len(args) > 1 {
			switch args[1].Type() {
			case js.TypeNumber:
				c.num = args[1].Float()
				c.idx = args[1].Int()
			case js.TypeString:
				c.mode = args[1].String()
			}
		}
		h.push(c)
		return nil
	})
	stateFn := js.FuncOf(func(this js.Value, args []js.Value) any {
		// State is read directly; fields are only mutated on the game
		// goroutine, and JS callbacks run on the same thread in wasm.
		return toJS(h.state())
	})
	api.Set("load", loadFn)
	api.Set("command", cmdFn)
	api.Set("state", stateFn)
	api.Set("version", "stage3-wasm")
	js.Global().Set("osuPlayer", api)
	h.funcs = append(h.funcs, loadFn, cmdFn, stateFn)

	js.Global().Set("__osuPlayerReady", true)
	js.Global().Get("document").Call("dispatchEvent", js.Global().Get("CustomEvent").New("osu-player-ready"))
}

func (h *webHost) Update() error {
	for {
		h.mu.Lock()
		if len(h.queue) == 0 {
			h.mu.Unlock()
			break
		}
		c := h.queue[0]
		h.queue = h.queue[1:]
		h.mu.Unlock()
		h.run(c)
	}
	if h.app != nil {
		return h.app.Update()
	}
	return nil
}

func (h *webHost) Draw(screen *ebiten.Image) {
	if h.app != nil {
		h.app.Draw(screen)
		return
	}
	p := player.IdlePalette()
	screen.Fill(p.Background)
	if h.fontLarge != nil {
		text.Draw(screen, "osu!mania Player (web)", h.fontLarge, 250, 260, p.Text)
	}
	if h.font != nil {
		text.Draw(screen, "Drop a .osz file onto this page to play", h.font, 240, 310, p.TextDim)
		if h.lastErr != "" {
			text.Draw(screen, "Error: "+h.lastErr, h.font, 60, 350, p.HealthLow)
		}
	}
}

func (h *webHost) Layout(int, int) (int, int) { return 800, 600 }
