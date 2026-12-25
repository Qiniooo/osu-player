# Stage 3 report: WASM embeddable build

Branch: `stage3-wasm` (from `stage2-game` at 5196547). Nothing was pushed, no PR was opened, no account was logged into. Only self-synthesized charts and audio were used (`stage3_synth.osz`: 4K, two difficulties, 20 s stereo WAV click track).

## What was implemented

- `GOOS=js GOARCH=wasm` build of the same program. `main.go` is now desktop-only (`//go:build !js`); `main_wasm.go` is the browser entry point.
- Browser host (`main_wasm.go`): starts on an idle screen ("Drop a .osz file onto this page to play"), receives file bytes from the page, stores them in an in-memory filesystem, and loads them through the existing desktop loader. Exposes `window.osuPlayer.load(name, bytes, mode)`, `window.osuPlayer.command(name, value)` and `window.osuPlayer.state()`.
- `player/webctl.go`: control methods used by the browser host: mode switch, play, pause, seek, scroll speed, difficulty selection, and a status snapshot.
- `web/memfs.js`: in-memory filesystem for the browser. The browser `wasm_exec.js` ships only a stub `fs` whose `mkdir`/`open` return ENOSYS, so the first load failed with `mkdir dropped: not implemented on js`. This file fixes that.
- `web/player.html`: the embeddable player (fills its frame, accepts drops, implements postMessage).
- `web/index.html`: the demo page. It hosts `player.html` in an 800x600 iframe and has controls for file choice, Playback mode / Game mode, Play, Pause, Seek, Scroll speed and Difficulty. Dropping a file anywhere on the demo page forwards it to the player.
- `web/embed-demo.html`: iframe embed demo with buttons that send postMessage commands, a reply log, and the embed snippet.
- Audio context sharing: playback mode and game mode now share one `audio.Context` (`audio.SharedContext`). Ebitengine panics on a second `audio.NewContext`, which would happen when switching modes or loading a second dropped file in the browser.
- WASM position clock (`audio/clock_js.go`): in the browser the position is wall-clock time plus an anchor offset, updated on play, pause, seek and rewind. Desktop builds keep the old audio-position clock (`audio/clock_other.go`).

## Build

```
GOOS=js GOARCH=wasm go build -o web/osu-player.wasm .
```
Result: `web/osu-player.wasm`, 14404767 bytes, `WebAssembly (wasm) binary module version 0x1 (MVP)`.

Serve the demo (it must be served over HTTP, not opened as a file):
```
cd web && python3 -m http.server 8765
# open http://localhost:8765/index.html
```

## go vet and go test (actual output)

`go vet ./...`: exit code 0, no output.
`GOOS=js GOARCH=wasm go vet ./...`: exit code 0, no output.

`go test ./... -count=1`:
```
?   	osu-player	[no test files]
ok  	osu-player/audio	0.006s
ok  	osu-player/cli	0.007s
ok  	osu-player/judge	0.005s
ok  	osu-player/osu	0.010s
ok  	osu-player/player	0.036s
ok  	osu-player/settings	0.003s
```

`go test ./... -race -count=1`:
```
?   	osu-player	[no test files]
ok  	osu-player/audio	1.019s
ok  	osu-player/cli	1.035s
ok  	osu-player/judge	1.016s
ok  	osu-player/osu	1.041s
ok  	osu-player/player	1.062s
ok  	osu-player/settings	1.013s
```

Known stage 2 issue, still present and not hidden: `OSU_AUDIO_TEST=1 go test ./audio -run TestPlaybackPositionAdvancePauseSeek -count=1 -v` fails on the desktop because the position stays 0 outside the game loop:
```
    position_log_test.go:87: position did not advance: [0 0 0 0 0 0 0 0 0 0 0 0 0 0]
--- FAIL: TestPlaybackPositionAdvancePauseSeek (3.52s)
FAIL	osu-player/audio	3.525s
```
The WASM wall clock does not change desktop behaviour, so this desktop test still fails.

## Browser verification

Headless Google Chrome 157 driven over the DevTools protocol, demo served at http://localhost:8765. Screenshots were captured and inspected.

Demo page (`index.html`), file loaded through the file input (same `File -> arrayBuffer -> load` path as a drop):
- Loaded: playback mode, stopped, 00:00 / 00:20, "Synth - Stage3 Synthetic [Normal] 4K". `stage3-loaded.png`
- Play: position 2.46 s, then 3.96 s 1.5 s later; screen shows Playing and notes moving. `stage3-playing.png`
- Pause: position 4.144 s, still 4.144 s 1.5 s later. `stage3-paused.png`
- Seek to 8: position 8, screen shows 00:08 / 00:20 Paused. `stage3-seek.png`
- Scroll speed 1200: state scroll 1200, screen shows "Scroll: 1200 px/s [Tier 10]". `stage3-speed.png`
- Game mode: difficulty select with Normal and Hard. `stage3-game-select.png`
- Game play: screen shows GAME MODE, score, health, and a MISS because no keys were pressed. `stage3-game-play.png`

Real drag and drop: a synthesized .osz was dropped onto the iframe with `Input.dispatchDragEvent`. The chart loaded (playback mode, stopped). `stage3-drop-loaded.png`

Keyboard judgement in the browser: in game mode, Enter started the chart and scripted D/F/J/K key presses were sent. Result: score 4800, Perfect 15, Max combo 6, "PERFECT" shown. `stage3-keyboard-game.png`

Idle screen: `stage3-idle.png`.

## postMessage results (iframe demo `embed-demo.html`)

| message | result |
|---|---|
| `{type:"load", name, data: base64}` | ok, loaded, playback mode, 2 charts, duration 20 |
| `{type:"play"}` | playing, position 2.48 s then 3.99 s |
| `{type:"pause"}` | paused at 4.22 s, unchanged 1.5 s later |
| `{type:"seek", time:6}` | position 6 |
| `{type:"speed", value:1000}` | scroll 1000 |
| `{type:"mode", mode:"game"}` | game select |
| `{type:"play"}` in game mode | game started (lead-in position -1.5) |
| `{type:"seek", time:5}` in game mode | position 5 |
| `{type:"pause"}` in game mode | pause screen, position frozen at 6.21 s |
| `{type:"seek", time:"abc"}` | ok false, "invalid seek position" |
| `{type:"bogus"}` | ok false, "unknown message type bogus" |
| `{type:"state"}` | ok true with state |
| load of `broken.osz` (no charts) | ok false, "failed to load .osz: no mania beatmaps found in .osz file"; previous chart kept |
| load again with mode game | ok, game select |

Every command produced a reply to the parent frame of the form `{source:"osu-player", type:"result", command, ok, ...state}`. Screenshots: `stage3-iframe-play.png`, `stage3-iframe-game.png`, `stage3-embed-snippet.png`.

## Embed snippet

```html
<iframe id="osu" src="https://example.com/osu-player/player.html" width="800" height="600" allow="autoplay"></iframe>
<script>
  const frame = document.getElementById("osu");
  // Load an .osz (ArrayBuffer, Uint8Array, Blob or base64 string).
  async function loadOsz(file) {
    const buf = await file.arrayBuffer();
    frame.contentWindow.postMessage({ type: "load", name: file.name, data: buf }, "*");
  }
  frame.contentWindow.postMessage({ type: "play" }, "*");
  frame.contentWindow.postMessage({ type: "pause" }, "*");
  frame.contentWindow.postMessage({ type: "seek", time: 3.0 }, "*"); // seconds

  window.addEventListener("message", (e) => {
    if (e.source !== frame.contentWindow) return;
    if (!e.data || e.data.source !== "osu-player") return;
    console.log("osu-player reply", e.data);
  });
</script>
```
Serve the whole `web/` directory: `player.html`, `memfs.js`, `wasm_exec.js` and `osu-player.wasm` must sit together.

## postMessage API

Messages sent to the iframe's `contentWindow`:
- `{type:"load", name:"song.osz", data:ArrayBuffer|Uint8Array|Blob|base64 string, mode?:"playback"|"game"}`
- `{type:"play"}`: start or resume. In game mode on the difficulty screen it starts the selected difficulty.
- `{type:"pause"}`
- `{type:"seek", time:<seconds>}` (`position` is accepted as an alias)
- Extra, not required: `{type:"speed", value:<px/s>}`, `{type:"mode", mode:"playback"|"game"}`, `{type:"difficulty", index:<n>}`, `{type:"state"}`

Reply to the sender: `{source:"osu-player", type:"result", command, ok, error?, loaded, mode, screen, playing, position, duration, scroll, title, difficulty, keys, charts, hasAudio, score, combo, accuracy, health, file}`.

## Audio and file pitfalls

- Browser file system: Go's browser runtime has no filesystem. Without `web/memfs.js`, loading fails with `mkdir dropped: not implemented on js`. Files live in memory only and disappear on reload.
- Autoplay: with `--autoplay-policy=document-user-activation-required` and no user gesture, the page's AudioContext stayed `suspended` while the position still advanced (2.49 s, then 4.00 s) because of the wall clock. So the chart plays silently until audio is unlocked. A click inside the iframe changed the AudioContext to `running`. Whether a click on the demo page's own buttons (outside the iframe) unlocks audio was not established: that click landed on the Game mode button in the test, so it is unverified.
- Sync after unlock: because the wall clock keeps running while audio is suspended, once sound starts it may be offset from the chart by the time spent suspended. Not measured.
- Audible output was not verified. The test machine has no way to listen; only the AudioContext state and the reported position were checked.
- Wall clock vs audio clock: the browser position follows wall time, so it does not follow audio device latency or drift.
- Scroll speed in playback mode is tiered (200 to 1400 px/s in steps of 100), so a requested value is snapped to the nearest tier. Game mode accepts 100 to 2000 px/s.
- The demo's scroll slider label is not updated when the speed is changed through postMessage.
- The difficulty dropdown shows "Difficulty 1", "Difficulty 2" rather than difficulty names.
- Seeking in game mode only works after the chart has started.
- Fonts: the browser has no system fonts, so the embedded Go Regular font is used; Latin text only.
- Page must be served over HTTP. Opening the HTML from disk will not load the wasm.

## Not done / not verified

- Sound output itself was not verified (see above).
- Stage 4 (cross compilation packaging, README) was not started.
- README was not changed; that belongs to stage 4.
