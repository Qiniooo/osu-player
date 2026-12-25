package player

import (
	"fmt"
	"image"
	"image/color"
	"log"
	"math"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/audio"
	"github.com/hajimehoshi/ebiten/v2/inpututil"
	"github.com/hajimehoshi/ebiten/v2/vector"
	"golang.org/x/image/font"
	"golang.org/x/image/font/gofont/goregular"
	"golang.org/x/image/font/opentype"

	audio2 "osu-player/audio"
	"osu-player/judge"
	"osu-player/osu"
	"osu-player/settings"
	"osu-player/skin"
)

type gmScreen int

const (
	gmSelect gmScreen = iota
	gmPlay
	gmPause
	gmSettings
	gmResults
)

func (s gmScreen) String() string {
	switch s {
	case gmSelect:
		return "select"
	case gmPlay:
		return "play"
	case gmPause:
		return "pause"
	case gmSettings:
		return "settings"
	case gmResults:
		return "results"
	}
	return "?"
}

// Verification-only switches (off unless the environment variable is set):
//
//	OSU_PLAYER_DEBUG_SEEK=<seconds>  once a chart is running, seek to that
//	    chart time and pause, so a frame at an exact time can be captured.
//	OSU_PLAYER_HIDE_PAUSE_OVERLAY=1  do not draw the pause panel, so the
//	    paused playfield (including the area below the judgement line)
//	    is fully visible in screenshots.
var (
	debugSeek, debugSeekSet = parseDebugSeek()
	hidePauseOverlay        = os.Getenv("OSU_PLAYER_HIDE_PAUSE_OVERLAY") == "1"
	debugSeekDone           bool
)

func parseDebugSeek() (float64, bool) {
	v := os.Getenv("OSU_PLAYER_DEBUG_SEEK")
	if v == "" {
		return 0, false
	}
	f, err := strconv.ParseFloat(v, 64)
	if err != nil {
		log.Printf("OSU_PLAYER_DEBUG_SEEK: %v", err)
		return 0, false
	}
	return f, true
}

const gameLeadIn = 1.5 // seconds of lead-in before the audio starts

// GameMode is the desktop game mode: keyboard judgement, scoring,
// health, results, pause/seek/scroll, difficulty selection and settings.
type GameMode struct {
	path    string
	loader  *osu.OszLoader
	loadRes *osu.LoadResult
	charts  []*osu.Beatmap
	sel     int
	cur     int

	audioCtx *audio.Context
	audioPl  *audio2.Player
	hasAudio bool
	audioMsg string

	// Fallback clock used when the chart has no playable audio.
	fbPos     float64
	fbPlaying bool
	fbLast    time.Time
	duration  float64
	leadIn    float64

	engine  *judge.Engine
	keys    int
	binds   []ebiten.Key
	keyDown []bool

	screen     gmScreen
	prevScreen gmScreen
	cfg        *settings.Settings
	cfgPath    string
	cfgMsg     string

	setRow    int
	setKeys   int
	rebinding bool

	scroll float64

	fontLarge, font, fontSmall font.Face
	solid                      *ebiten.Image

	colWidth int
	closed   bool
	exit     bool

	stateLog  *os.File
	lastLog   time.Time
	lastJudge int

	bgImg     *ebiten.Image
	bgTried   bool
	resultsAt time.Time
	skinNames []string
	skinMsg   string
}

func keyByName(name string) (ebiten.Key, bool) {
	for k := ebiten.Key(0); k <= ebiten.KeyMax; k++ {
		if k.String() == name {
			return k, true
		}
	}
	return 0, false
}

func loadEmbeddedFaces() (font.Face, font.Face, font.Face) {
	tt, err := opentype.Parse(goregular.TTF)
	if err != nil {
		return nil, nil, nil
	}
	mk := func(size float64) font.Face {
		f, err := opentype.NewFace(tt, &opentype.FaceOptions{Size: size, DPI: 72, Hinting: font.HintingFull})
		if err != nil {
			return nil
		}
		return f
	}
	return mk(26), mk(16), mk(13)
}

// NewGameMode loads a .osz (or a single .osu with its audio next to it)
// for game mode. cfgPath is the settings file; empty means the default.
func NewGameMode(chartPath, cfgPath string) (*GameMode, error) {
	if cfgPath == "" {
		cfgPath = settings.DefaultPath()
	}
	cfg, err := settings.Load(cfgPath)
	if err != nil {
		log.Printf("settings: %v (using defaults)", err)
	}
	m := &GameMode{path: chartPath, cfg: cfg, cfgPath: cfgPath, setKeys: 4, scroll: cfg.ScrollSpeed}
	ApplySkinSettings(cfg)
	m.fontLarge, m.font, m.fontSmall = loadEmbeddedFaces()
	m.solid = ebiten.NewImage(1, 1)
	m.solid.Fill(color.White)
	if p := os.Getenv("OSU_PLAYER_STATE_LOG"); p != "" {
		if f, err := os.Create(p); err == nil {
			m.stateLog = f
		} else {
			log.Printf("state log: %v", err)
		}
	}

	switch strings.ToLower(filepath.Ext(chartPath)) {
	case ".osz":
		m.loader = osu.NewOszLoader("extracted")
		res, err := m.loader.Load(chartPath)
		if err != nil {
			return nil, err
		}
		m.loadRes = res
		m.charts = res.Beatmaps
	case ".osu":
		bm, err := osu.ParseBeatmapFile(chartPath)
		if err != nil {
			return nil, err
		}
		if bm.Mode != 3 {
			return nil, fmt.Errorf("%s is not a mania beatmap (Mode: %d)", chartPath, bm.Mode)
		}
		m.charts = []*osu.Beatmap{bm}
		dir := filepath.Dir(chartPath)
		res := &osu.LoadResult{ExtractPath: dir}
		if bm.AudioFilename != "" {
			cand := filepath.Join(dir, filepath.FromSlash(path.Clean(strings.ReplaceAll(bm.AudioFilename, "\\", "/"))))
			if _, err := os.Stat(cand); err == nil {
				res.AudioPath = cand
			}
		}
		m.loadRes = res
	default:
		return nil, fmt.Errorf("unsupported file type: %s", chartPath)
	}
	if len(m.charts) == 0 {
		return nil, fmt.Errorf("no mania beatmaps found")
	}
	sort.SliceStable(m.charts, func(i, j int) bool {
		return len(m.charts[i].HitObjects) < len(m.charts[j].HitObjects)
	})
	m.screen = gmSelect
	m.logState("loaded")
	return m, nil
}

// ExitRequested reports whether the user asked to leave game mode.
func (m *GameMode) ExitRequested() bool { return m.exit }

func (m *GameMode) logState(event string) {
	if m.stateLog == nil {
		return
	}
	var st judge.Stats
	if m.engine != nil {
		st = m.engine.Stats()
	}
	audioState := "none"
	if m.hasAudio {
		audioState = map[PlayStatus]string{StatusStopped: "stopped", StatusPlaying: "playing", StatusPaused: "paused"}[m.audioPl.GetStatus()]
	} else if m.fbPlaying {
		audioState = "silent-clock-running"
	}
	fmt.Fprintf(m.stateLog, "t=%s event=%s screen=%s pos=%.3f chart_ms=%.0f audio=%s has_audio=%v leadin=%.2f score=%d combo=%d acc=%.4f health=%.3f counts=%v extra=%d scroll=%.0f offset=%+.0f\n",
		time.Now().Format("15:04:05.000"), event, m.screen, m.position(), m.chartTimeMs(), audioState, m.hasAudio, m.leadIn,
		st.Score, st.Combo, st.Accuracy, st.Health, st.Counts, st.ExtraPress, m.scroll, m.cfg.AudioOffsetMs)
}

func (m *GameMode) saveCfg() {
	m.cfg.ScrollSpeed = m.scroll
	m.cfg.Clamp()
	if err := m.cfg.Save(m.cfgPath); err != nil {
		m.cfgMsg = "Could not save settings: " + err.Error()
		log.Printf("settings: save: %v", err)
		return
	}
	m.cfgMsg = "Saved to " + m.cfgPath
}

func (m *GameMode) audioPathFor(bm *osu.Beatmap) string {
	if m.loadRes == nil {
		return ""
	}
	if bm.AudioFilename != "" {
		p := filepath.Join(m.loadRes.ExtractPath, filepath.FromSlash(path.Clean(strings.ReplaceAll(bm.AudioFilename, "\\", "/"))))
		if _, err := os.Stat(p); err == nil {
			return p
		}
	}
	return m.loadRes.AudioPath
}

// startChart prepares difficulty idx from the beginning and starts it.
func (m *GameMode) startChart(idx int) {
	if idx < 0 || idx >= len(m.charts) {
		return
	}
	m.cur = idx
	bm := m.charts[idx]
	m.keys = bm.GetKeyCount()
	if m.keys > 18 {
		m.keys = 18
	}
	if m.keys < 1 {
		m.keys = 1
	}
	m.colWidth = playFieldWidth / m.keys

	names := m.cfg.KeysFor(m.keys)
	m.binds = m.binds[:0]
	for _, n := range names {
		k, ok := keyByName(n)
		if !ok {
			log.Printf("settings: unknown key name %q; column unbound", n)
			k = ebiten.KeyMax + 1
		}
		m.binds = append(m.binds, k)
	}
	m.keyDown = make([]bool, m.keys)

	notes := make([]judge.Note, 0, len(bm.HitObjects))
	last := 0.0
	for _, h := range bm.HitObjects {
		n := judge.Note{Column: h.Column, Time: float64(h.Time), Hold: h.IsHold}
		if h.IsHold {
			n.EndTime = float64(h.HoldEndTime)
		}
		notes = append(notes, n)
		end := n.Time
		if n.Hold && n.EndTime > end {
			end = n.EndTime
		}
		if end > last {
			last = end
		}
	}
	m.engine = judge.New(notes, m.keys, bm.OverallDifficulty)
	m.lastJudge = 0

	if m.audioPl != nil {
		m.audioPl.Stop()
	}
	m.hasAudio = false
	m.audioMsg = ""
	if ap := m.audioPathFor(bm); ap != "" {
		if m.audioCtx == nil {
			m.audioCtx = audio2.SharedContext()
		}
		if m.audioPl == nil {
			m.audioPl = audio2.NewPlayer(m.audioCtx)
		}
		if err := m.audioPl.Load(ap); err != nil {
			m.audioMsg = "Audio failed to load; playing silently"
			log.Printf("game audio: %v", err)
		} else {
			m.hasAudio = true
		}
	} else {
		m.audioMsg = "No audio file; playing silently"
	}
	m.duration = 0
	if m.hasAudio {
		m.duration = m.audioPl.GetDuration()
	}
	if last/1000+2 > m.duration {
		m.duration = last/1000 + 2
	}

	m.leadIn = gameLeadIn
	m.fbPos = -gameLeadIn
	m.fbPlaying = true
	m.fbLast = time.Now()
	if m.hasAudio {
		_ = m.audioPl.Seek(0)
		m.audioPl.Pause()
	}
	m.screen = gmPlay
	m.logState("start")
}

func (m *GameMode) position() float64 {
	if m.engine == nil {
		return 0
	}
	if m.leadIn > 0 {
		return -m.leadIn
	}
	if m.hasAudio {
		return m.audioPl.GetPosition()
	}
	return m.fbPos
}

// chartTimeMs is the judgement clock: audio position plus audio offset.
// A positive offset makes the chart clock run ahead of the audio, so
// notes are judged later relative to the audio.
func (m *GameMode) chartTimeMs() float64 {
	return m.position()*1000 + m.cfg.AudioOffsetMs
}

func (m *GameMode) pause() {
	if m.hasAudio {
		m.audioPl.Pause()
	}
	m.fbPlaying = false
}

func (m *GameMode) resume() {
	m.fbLast = time.Now()
	if m.hasAudio {
		if m.leadIn <= 0 {
			_ = m.audioPl.Play()
		}
	} else {
		m.fbPlaying = true
	}
}

func (m *GameMode) seekTo(sec float64) {
	if sec < -gameLeadIn {
		sec = -gameLeadIn
	}
	if m.duration > 0 && sec > m.duration {
		sec = m.duration
	}
	if sec < 0 {
		m.leadIn = -sec
		if m.hasAudio {
			m.audioPl.Pause()
			_ = m.audioPl.Seek(0)
		}
		m.fbPos = sec
	} else {
		m.leadIn = 0
		if m.hasAudio {
			_ = m.audioPl.Seek(sec)
			if m.screen == gmPlay {
				_ = m.audioPl.Play()
			} else {
				m.audioPl.Pause()
			}
		}
		m.fbPos = sec
	}
	m.engine.SeekTo(m.chartTimeMs())
	m.keyDown = make([]bool, m.keys)
	m.logState(fmt.Sprintf("seek(%.2f)", sec))
}

func (m *GameMode) restart() {
	m.logState("restart")
	m.startChart(m.cur)
}

// tick advances clocks and judgement.
func (m *GameMode) tick() {
	if m.screen != gmPlay {
		return
	}
	now := time.Now()
	dt := now.Sub(m.fbLast).Seconds()
	m.fbLast = now
	if dt < 0 || dt > 0.25 {
		dt = 1.0 / 60
	}
	if m.hasAudio && AudioLocked() {
		// Browser audio is locked: hold the chart (lead-in included)
		// until the user unlocks audio, then continue from here.
		return
	}
	if m.leadIn > 0 {
		if !m.hasAudio && !m.fbPlaying {
			return
		}
		m.leadIn -= dt
		if m.leadIn <= 0 {
			m.leadIn = 0
			m.fbPos = 0
			if m.hasAudio {
				_ = m.audioPl.Play()
			}
			m.logState("audio-start")
		}
	} else if !m.hasAudio && m.fbPlaying {
		m.fbPos += dt
	}
	m.engine.Update(m.chartTimeMs())

	st := m.engine.Stats()
	if st.Judged != m.lastJudge {
		m.lastJudge = st.Judged
		m.logState("judgement")
	}

	done := m.engine.Finished() && m.position() >= m.duration-0.05
	if done || m.position() > m.duration+1 {
		m.finish()
	}
	if m.stateLog != nil && now.Sub(m.lastLog) > 500*time.Millisecond {
		m.lastLog = now
		m.logState("tick")
	}
}

func (m *GameMode) finish() {
	m.pause()
	m.screen = gmResults
	m.resultsAt = time.Now()
	m.saveCfg()
	m.logState("results")
}

func (m *GameMode) adjustScroll() {
	if inpututil.IsKeyJustPressed(ebiten.KeyLeftBracket) {
		m.scroll -= 50
	}
	if inpututil.IsKeyJustPressed(ebiten.KeyRightBracket) {
		m.scroll += 50
	}
	if m.scroll < settings.MinScrollSpeed {
		m.scroll = settings.MinScrollSpeed
	}
	if m.scroll > settings.MaxScrollSpeed {
		m.scroll = settings.MaxScrollSpeed
	}
}

func (m *GameMode) handlePlayInput() {
	if inpututil.IsKeyJustPressed(ebiten.KeyEscape) || inpututil.IsKeyJustPressed(ebiten.KeyP) {
		m.pause()
		m.screen = gmPause
		m.logState("pause")
		return
	}
	if inpututil.IsKeyJustPressed(ebiten.KeyBackquote) {
		m.restart()
		return
	}
	if inpututil.IsKeyJustPressed(ebiten.KeyUp) {
		m.seekTo(m.position() + 5)
	}
	if inpututil.IsKeyJustPressed(ebiten.KeyDown) {
		m.seekTo(m.position() - 5)
	}
	m.adjustScroll()

	ct := m.chartTimeMs()
	for col, k := range m.binds {
		if col >= m.keys || k > ebiten.KeyMax {
			continue
		}
		down := ebiten.IsKeyPressed(k)
		if down && !m.keyDown[col] {
			m.engine.Press(col, ct)
			m.logState(fmt.Sprintf("press col=%d key=%s", col, k))
		} else if !down && m.keyDown[col] {
			m.engine.Release(col, ct)
			m.logState(fmt.Sprintf("release col=%d key=%s", col, k))
		}
		m.keyDown[col] = down
	}
}

func (m *GameMode) handlePauseInput() {
	switch {
	case inpututil.IsKeyJustPressed(ebiten.KeyEscape), inpututil.IsKeyJustPressed(ebiten.KeyP), inpututil.IsKeyJustPressed(ebiten.KeyEnter):
		m.screen = gmPlay
		m.resume()
		m.logState("resume")
	case inpututil.IsKeyJustPressed(ebiten.KeyBackquote), inpututil.IsKeyJustPressed(ebiten.KeyR):
		m.restart()
	case inpututil.IsKeyJustPressed(ebiten.KeyS):
		m.prevScreen = gmPause
		m.screen = gmSettings
		m.logState("settings")
	case inpututil.IsKeyJustPressed(ebiten.KeyQ):
		m.pause()
		m.screen = gmSelect
		m.logState("back-to-select")
	}
	if m.screen != gmPause {
		return
	}
	if inpututil.IsKeyJustPressed(ebiten.KeyUp) {
		m.seekTo(m.position() + 5)
	}
	if inpututil.IsKeyJustPressed(ebiten.KeyDown) {
		m.seekTo(m.position() - 5)
	}
	m.adjustScroll()
	if m.stateLog != nil && time.Since(m.lastLog) > 500*time.Millisecond {
		m.lastLog = time.Now()
		m.logState("tick")
	}
}

func (m *GameMode) handleSelectInput() {
	n := len(m.charts)
	if inpututil.IsKeyJustPressed(ebiten.KeyDown) || inpututil.IsKeyJustPressed(ebiten.KeyRight) {
		m.sel = (m.sel + 1) % n
	}
	if inpututil.IsKeyJustPressed(ebiten.KeyUp) || inpututil.IsKeyJustPressed(ebiten.KeyLeft) {
		m.sel = (m.sel - 1 + n) % n
	}
	if inpututil.IsKeyJustPressed(ebiten.KeyEnter) || inpututil.IsKeyJustPressed(ebiten.KeySpace) {
		m.startChart(m.sel)
		return
	}
	if inpututil.IsKeyJustPressed(ebiten.KeyS) {
		m.prevScreen = gmSelect
		m.screen = gmSettings
		m.logState("settings")
	}
	if inpututil.IsKeyJustPressed(ebiten.KeyEscape) {
		m.exit = true
	}
	m.adjustScroll()
}

// settings rows: 0 offset, 1 scroll, 2 skin, 3 note shape, 4 key count,
// 5.. columns, last reset
const (
	rowSkin  = 2
	rowShape = 3
	rowKeys  = 4
)

func (m *GameMode) settingsRows() int { return rowKeys + 1 + m.setKeys + 1 }

func (m *GameMode) refreshSkinList() {
	names, _ := skin.List(skin.SkinsDir())
	m.skinNames = names
}

func cycle(list []string, cur string, dir int) string {
	if len(list) == 0 {
		return cur
	}
	idx := 0
	for i, n := range list {
		if n == cur {
			idx = i
		}
	}
	idx = (idx + dir + len(list)) % len(list)
	return list[idx]
}

// applySkin switches skin/shape immediately (no restart).
func (m *GameMode) applySkin() {
	ApplySkinSettings(m.cfg)
	t := currentTheme()
	m.skinMsg = fmt.Sprintf("Skin: %s   Shape: %s", t.name, t.shape)
	if w := t.sk().Warnings(); len(w) > 0 {
		m.skinMsg += fmt.Sprintf("   (%d warning(s), see log)", len(w))
	}
}

func reservedKey(k ebiten.Key) bool {
	switch k {
	case ebiten.KeyEscape, ebiten.KeyEnter, ebiten.KeyTab, ebiten.KeyUp, ebiten.KeyDown,
		ebiten.KeyLeft, ebiten.KeyRight, ebiten.KeyF1, ebiten.KeyShift, ebiten.KeyShiftLeft, ebiten.KeyShiftRight:
		return true
	}
	return false
}

func (m *GameMode) handleSettingsInput() {
	if m.rebinding {
		if inpututil.IsKeyJustPressed(ebiten.KeyEscape) {
			m.rebinding = false
			return
		}
		for _, k := range inpututil.AppendJustPressedKeys(nil) {
			if reservedKey(k) {
				m.cfgMsg = k.String() + " is reserved"
				continue
			}
			col := m.setRow - rowKeys - 1
			if err := m.cfg.SetKey(m.setKeys, col, k.String()); err != nil {
				m.cfgMsg = err.Error()
			} else {
				m.cfgMsg = fmt.Sprintf("%dK column %d = %s", m.setKeys, col+1, k.String())
			}
			m.rebinding = false
			m.logState("rebind")
			return
		}
		return
	}
	rows := m.settingsRows()
	if inpututil.IsKeyJustPressed(ebiten.KeyDown) {
		m.setRow = (m.setRow + 1) % rows
	}
	if inpututil.IsKeyJustPressed(ebiten.KeyUp) {
		m.setRow = (m.setRow - 1 + rows) % rows
	}
	step := 1.0
	if ebiten.IsKeyPressed(ebiten.KeyShiftLeft) || ebiten.IsKeyPressed(ebiten.KeyShiftRight) {
		step = 10
	}
	dir := 0.0
	if inpututil.IsKeyJustPressed(ebiten.KeyLeft) {
		dir = -1
	}
	if inpututil.IsKeyJustPressed(ebiten.KeyRight) {
		dir = 1
	}
	switch {
	case m.setRow == 0 && dir != 0:
		m.cfg.AudioOffsetMs += dir * step
	case m.setRow == 1 && dir != 0:
		m.scroll += dir * 50
	case m.setRow == rowSkin && dir != 0:
		m.refreshSkinList()
		m.cfg.Skin = cycle(m.skinNames, m.cfg.Skin, int(dir))
		m.applySkin()
	case m.setRow == rowShape && dir != 0:
		shapes := []string{}
		for _, sh := range skin.Shapes {
			shapes = append(shapes, string(sh))
		}
		m.cfg.NoteShape = cycle(shapes, m.cfg.NoteShape, int(dir))
		m.applySkin()
	case m.setRow == rowKeys && dir != 0:
		m.setKeys += int(dir)
		if m.setKeys < 4 {
			m.setKeys = 4
		}
		if m.setKeys > 7 {
			m.setKeys = 7
		}
	}
	m.cfg.Clamp()
	if m.scroll < settings.MinScrollSpeed {
		m.scroll = settings.MinScrollSpeed
	}
	if m.scroll > settings.MaxScrollSpeed {
		m.scroll = settings.MaxScrollSpeed
	}
	if m.setRow >= m.settingsRows() {
		m.setRow = m.settingsRows() - 1
	}
	if inpututil.IsKeyJustPressed(ebiten.KeyEnter) {
		if m.setRow > rowKeys && m.setRow < rowKeys+1+m.setKeys {
			m.rebinding = true
			m.cfgMsg = "Press the new key (Esc cancels)"
		} else if m.setRow == rowKeys+1+m.setKeys {
			scroll := m.scroll
			*m.cfg = *settings.Default()
			m.applySkin()
			m.scroll = scroll
			m.cfgMsg = "Bindings and offset reset to defaults"
		}
	}
	if inpututil.IsKeyJustPressed(ebiten.KeyEscape) {
		m.saveCfg()
		m.screen = m.prevScreen
		m.applyBindings()
		m.logState("settings-saved")
	}
}

func (m *GameMode) applyBindings() {
	if m.engine == nil {
		return
	}
	names := m.cfg.KeysFor(m.keys)
	for i, n := range names {
		if i < len(m.binds) {
			if k, ok := keyByName(n); ok {
				m.binds[i] = k
			}
		}
	}
}

func (m *GameMode) handleResultsInput() {
	if inpututil.IsKeyJustPressed(ebiten.KeyEnter) || inpututil.IsKeyJustPressed(ebiten.KeyBackquote) {
		m.restart()
	}
	if inpututil.IsKeyJustPressed(ebiten.KeyEscape) {
		m.screen = gmSelect
		m.logState("back-to-select")
	}
}

// Update advances game mode.
func (m *GameMode) Update() error {
	if m.exit {
		return ebiten.Termination
	}
	switch m.screen {
	case gmSelect:
		m.handleSelectInput()
	case gmPlay:
		m.handlePlayInput()
		m.tick()
		m.applyDebugSeek()
	case gmPause:
		m.handlePauseInput()
		m.applyDebugSeek()
	case gmSettings:
		m.handleSettingsInput()
	case gmResults:
		m.handleResultsInput()
	}
	return nil
}

// applyDebugSeek performs the verification seek requested through
// OSU_PLAYER_DEBUG_SEEK, once, and leaves the chart paused.
func (m *GameMode) applyDebugSeek() {
	if !debugSeekSet || debugSeekDone || m.engine == nil {
		return
	}
	if m.screen != gmPlay && m.screen != gmPause {
		return
	}
	debugSeekDone = true
	m.screen = gmPause
	m.pause()
	m.seekTo(debugSeek)
	m.pause()
	m.logState("debug-seek-pause")
}

// Close releases audio, extracted files and logs.
func (m *GameMode) Close() {
	if m == nil || m.closed {
		return
	}
	m.closed = true
	if m.audioPl != nil {
		m.audioPl.Stop()
	}
	if m.loader != nil {
		m.loader.Cleanup(m.loadRes)
	}
	if m.stateLog != nil {
		m.stateLog.Close()
	}
}

func (m *GameMode) rect(dst *ebiten.Image, clr color.RGBA, x, y, w, h float64) {
	currentTheme().rect(dst, clr, x, y, w, h)
}

func (m *GameMode) str(dst *ebiten.Image, s string, f font.Face, x, y int, clr color.Color) {
	currentTheme().str(dst, s, f, x, y, clr)
}

func (m *GameMode) center(dst *ebiten.Image, s string, f font.Face, cx, y int, clr color.Color) {
	currentTheme().center(dst, s, f, cx, y, clr)
}

// Layout keeps the fixed logical resolution; the window scales it.
func (m *GameMode) Layout(int, int) (int, int) { return screenWidth, screenHeight }

// loadBackground loads the chart background once.
func (m *GameMode) loadBackground() {
	if m.bgTried {
		return
	}
	m.bgTried = true
	if m.loadRes == nil || m.loadRes.BgImagePath == "" {
		// Single .osu: look for the background named in the file.
		for _, bm := range m.charts {
			if bm.BackgroundImage == "" {
				continue
			}
			cand := filepath.Join(filepath.Dir(m.path), filepath.FromSlash(path.Clean(strings.ReplaceAll(bm.BackgroundImage, "\\", "/"))))
			if _, err := os.Stat(cand); err == nil {
				m.bgImg = decodeImageFile(cand)
				return
			}
		}
		return
	}
	m.bgImg = decodeImageFile(m.loadRes.BgImagePath)
}

func decodeImageFile(p string) *ebiten.Image {
	f, err := os.Open(p)
	if err != nil {
		return nil
	}
	defer f.Close()
	img, _, err := image.Decode(f)
	if err != nil {
		log.Printf("background: decode %s: %v", p, err)
		return nil
	}
	return ebiten.NewImageFromImage(img)
}

// Draw renders game mode.
func (m *GameMode) Draw(screen *ebiten.Image) {
	t := currentTheme()
	screen.Fill(t.pal().Background)
	m.loadBackground()
	switch m.screen {
	case gmSelect:
		m.drawSelect(screen)
	case gmSettings:
		m.drawSettings(screen)
	default:
		if m.bgImg != nil {
			t.drawBackground(screen, m.bgImg)
		}
		m.drawPlayfield(screen)
		m.drawHUD(screen)
		switch m.screen {
		case gmPause:
			if !hidePauseOverlay {
				m.drawPause(screen)
			}
		case gmResults:
			m.drawResults(screen)
		}
	}
	drawAudioLockOverlay(screen)
}

func keyLabel(k ebiten.Key) string {
	if k > ebiten.KeyMax {
		return "-"
	}
	switch s := k.String(); s {
	case "Space":
		return "Spc"
	case "Semicolon":
		return ";"
	default:
		return s
	}
}

func (m *GameMode) drawPlayfield(screen *ebiten.Image) {
	if m.engine == nil {
		return
	}
	t := currentTheme()
	p := t.pal()
	drawStage(screen, m.keys, m.colWidth, m.keyDown)
	for col := 0; col < m.keys && col < len(m.binds); col++ {
		ln := t.sk().Lane(m.keys, col)
		c := p.KeyLabel
		if col < len(m.keyDown) && m.keyDown[col] {
			c = ln.Light
			c.A = 0xff
		}
		m.center(screen, keyLabel(m.binds[col]), t.face("monoBold", t.met().KeyLabelSize), playFieldX+col*m.colWidth+m.colWidth/2, judgeLineY+int(t.met().KeyLabelOffset), c)
	}

	ct := m.chartTimeMs()
	var notes []fieldNote
	for _, n := range m.engine.Notes() {
		notes = append(notes, fieldNote{
			Column: n.Column, HeadY: noteY(n.Time, ct, m.scroll), TailY: noteY(n.EndTime, ct, m.scroll),
			Hold: n.Hold, HeadDone: n.HeadDone, TailDone: n.TailDone, Holding: n.Holding, Skip: n.Skipped,
		})
	}
	drawFieldNotes(screen, m.keys, m.colWidth, notes, false)

	if j, at, extra := m.engine.LastJudgement(); j != judge.None && m.screen != gmResults {
		drawJudgement(screen, j.String(), ct-at, extra)
		if j == judge.Miss {
			age := ct - at
			if age >= 0 && age < t.met().MissFlashMs {
				t.drawMissFlash(screen, 1-age/t.met().MissFlashMs)
			}
		}
	}
	if st := m.engine.Stats(); m.screen == gmPlay || m.screen == gmPause {
		drawCombo(screen, st.Combo)
	}
	if m.leadIn > 0 && m.screen == gmPlay {
		m.center(screen, "Get ready", t.face("sansBold", 20), playFieldX+playFieldWidth/2, playFieldY+60, p.Warning)
	}
}

func (m *GameMode) drawHUD(screen *ebiten.Image) {
	t := currentTheme()
	p := t.pal()
	sans, sansB := t.face("sans", 16), t.face("sansBold", 18)
	small, mono := t.face("sans", 13), t.face("mono", 13)
	bm := m.charts[m.cur]
	ux := 500
	m.str(screen, "GAME MODE", t.face("monoBold", 12), ux, 24, p.Accent2)
	m.str(screen, fmt.Sprintf("%s - %s", bm.Artist, bm.Title), sansB, ux, 50, p.Text)
	m.str(screen, fmt.Sprintf("[%s] %dK  OD %.1f", bm.Version, m.keys, bm.OverallDifficulty), small, ux, 72, p.Accent)

	st := m.engine.Stats()
	m.str(screen, fmt.Sprintf("%07d", st.Score), t.face("monoBold", 30), ux, 115, p.Text)
	m.str(screen, fmt.Sprintf("Accuracy %.2f%%", st.Accuracy*100), mono, ux, 140, p.Text)
	m.str(screen, fmt.Sprintf("Combo %d   Max %d", st.Combo, st.MaxCombo), mono, ux, 162, p.Text)

	m.str(screen, "Health", small, ux, 190, p.TextDim)
	t.roundRect(screen, p.ProgressBg, float64(ux), 198, 260, 12, 6)
	hc := p.Health
	if st.Health < 0.3 {
		hc = p.HealthLow
	}
	if st.Health > 0 {
		t.roundRect(screen, hc, float64(ux), 198, math.Max(12, 260*st.Health), 12, 6)
	}
	if st.Failed {
		m.str(screen, "FAILED (health depleted)", small, ux, 226, p.HealthLow)
	}

	names := []string{"Perfect", "Great", "Good", "OK", "Meh", "Miss"}
	jkeys := []string{"PERFECT", "GREAT", "GOOD", "OK", "MEH", "MISS"}
	for i, n := range names {
		m.str(screen, fmt.Sprintf("%-8s %3d", n, st.Counts[i]), mono, ux, 250+i*17, p.Judgement[jkeys[i]])
	}
	m.str(screen, fmt.Sprintf("%-8s %3d", "Extra", st.ExtraPress), mono, ux, 250+6*17, p.TextDim)

	pos := m.position()
	m.str(screen, fmt.Sprintf("%s / %s", fmtTime(pos), fmtTime(m.duration)), mono, ux, 390, p.TextDim)
	t.roundRect(screen, p.ProgressBg, float64(ux), 398, 260, 6, 3)
	if m.duration > 0 && pos > 0 {
		pr := pos / m.duration
		if pr > 1 {
			pr = 1
		}
		t.roundRect(screen, p.Progress, float64(ux), 398, math.Max(6, 260*pr), 6, 3)
	}
	m.str(screen, fmt.Sprintf("Scroll %.0f px/s   Music 1.00x", m.scroll), mono, ux, 425, p.TextDim)
	m.str(screen, fmt.Sprintf("Audio offset %+.0f ms", m.cfg.AudioOffsetMs), mono, ux, 442, p.TextDim)
	m.str(screen, fmt.Sprintf("Skin %s", t.name), small, ux, 459, p.TextDim)
	if m.audioMsg != "" {
		m.str(screen, m.audioMsg, small, ux, 476, p.Warning)
	}
	_ = sans

	ctrls := []string{"Esc/P pause", "` (backquote) restart", "Up/Down seek 5s", "[ / ] scroll speed"}
	for i, c := range ctrls {
		m.str(screen, c, small, ux, 500+i*17, p.TextDim)
	}
}

func (m *GameMode) drawSelect(screen *ebiten.Image) {
	t := currentTheme()
	p, mt := t.pal(), t.met()
	if m.bgImg != nil {
		t.drawBackground(screen, m.bgImg)
	}
	m.center(screen, "GAME MODE", t.face("monoBold", 13), screenWidth/2, 36, p.Accent2)
	bm0 := m.charts[m.sel]
	m.center(screen, fmt.Sprintf("%s - %s", bm0.Artist, bm0.Title), t.face("sansBold", 26), screenWidth/2, 68, p.Text)
	m.center(screen, "Select difficulty", t.face("sans", 15), screenWidth/2, 92, p.TextDim)

	n := len(m.charts)
	cardW := 560.0
	x := (float64(screenWidth) - cardW) / 2
	top := 110.0
	avail := float64(screenHeight) - top - 70
	ch := mt.CardHeight
	gap := mt.CardGap
	perPage := int((avail + gap) / (ch + gap))
	if perPage < 1 {
		perPage = 1
	}
	first := 0
	if m.sel >= perPage {
		first = m.sel - perPage + 1
	}
	for i := first; i < n && i < first+perPage; i++ {
		bm := m.charts[i]
		y := top + float64(i-first)*(ch+gap)
		sel := i == m.sel
		bg := p.Card
		if sel {
			bg = p.CardSelected
		}
		t.roundRect(screen, bg, x, y, cardW, ch, mt.CardRadius)
		if sel {
			t.roundRect(screen, p.CardBorder, x, y, 6, ch, 3)
			vector.StrokeRect(screen, float32(x), float32(y), float32(cardW), float32(ch), 2, p.CardBorder, true)
		}
		st := osu.ComputeStats(bm)
		nameClr := p.Text
		if !sel {
			nameClr = p.TextDim
		}
		m.str(screen, bm.Version, t.face("sansBold", 20), int(x)+22, int(y)+28, nameClr)
		m.str(screen, fmt.Sprintf("%d objects  (%d LN)", len(bm.HitObjects), st.Holds), t.face("sans", 13), int(x)+22, int(y)+50, p.TextDim)
		// stat chips
		chips := []struct {
			label, value string
			c            color.RGBA
		}{
			{"KEYS", fmt.Sprintf("%dK", bm.GetKeyCount()), p.Accent2},
			{"OD", fmt.Sprintf("%.1f", bm.OverallDifficulty), p.Accent},
			{"NPS", fmt.Sprintf("%.1f", st.NPSAvg), p.Accent2},
			{"PEAK", fmt.Sprintf("%.0f", st.NPSPeak), p.Accent},
		}
		cx := x + cardW - 16
		for k := len(chips) - 1; k >= 0; k-- {
			c := chips[k]
			w := 64.0
			cx -= w
			t.roundRect(screen, alpha(c.c, 0.16), cx, y+12, w-8, ch-24, 8)
			m.center(screen, c.value, t.face("monoBold", 18), int(cx+(w-8)/2), int(y)+36, c.c)
			m.center(screen, c.label, t.face("mono", 10), int(cx+(w-8)/2), int(y)+51, p.TextDim)
			cx -= 4
		}
	}
	if n > perPage {
		m.str(screen, fmt.Sprintf("%d / %d", m.sel+1, n), t.face("mono", 12), int(x+cardW)-50, int(top+avail)+14, p.TextDim)
	}
	lines := []string{
		"Up/Down: choose    Enter: start    S: settings    Esc: quit",
		fmt.Sprintf("Scroll %.0f px/s    Audio offset %+.0f ms    Skin %s", m.scroll, m.cfg.AudioOffsetMs, t.name),
	}
	for i, l := range lines {
		m.center(screen, l, t.face("sans", 13), screenWidth/2, screenHeight-44+i*20, p.TextDim)
	}
}

func (m *GameMode) drawPause(screen *ebiten.Image) {
	t := currentTheme()
	p := t.pal()
	t.rect(screen, p.Overlay, 0, 0, screenWidth, screenHeight)
	t.roundRect(screen, p.Panel, 170, 150, 460, 300, 14)
	m.center(screen, "PAUSED", t.face("sansBold", 32), screenWidth/2, 200, p.Warning)
	lines := []string{
		"Esc / P / Enter   Resume",
		"` (backquote) / R  Restart",
		"Up / Down         Seek +/-5s",
		"[ / ]             Scroll speed",
		"S                 Settings (keys, skin, offset)",
		"Q                 Back to difficulty select",
	}
	for i, l := range lines {
		m.center(screen, l, t.face("mono", 15), screenWidth/2, 245+i*30, p.Text)
	}
}

func (m *GameMode) drawSettings(screen *ebiten.Image) {
	t := currentTheme()
	p := t.pal()
	m.center(screen, "SETTINGS", t.face("sansBold", 28), screenWidth/2, 56, p.Text)
	if len(m.skinNames) == 0 {
		m.refreshSkinList()
	}
	rows := []string{
		fmt.Sprintf("Audio offset: %+.0f ms   (Left/Right 1 ms, Shift 10 ms)", m.cfg.AudioOffsetMs),
		fmt.Sprintf("Scroll speed: %.0f px/s   (independent of music speed)", m.scroll),
		fmt.Sprintf("Skin: %s   (Left/Right to switch, applies immediately)", m.cfg.Skin),
		fmt.Sprintf("Note shape: %s   (bar / circle / ellipse / arrow)", m.cfg.NoteShape),
		fmt.Sprintf("Edit bindings for: %dK", m.setKeys),
	}
	for i, b := range m.cfg.KeysFor(m.setKeys) {
		rows = append(rows, fmt.Sprintf("   %dK column %d: %s", m.setKeys, i+1, b))
	}
	rows = append(rows, "Reset bindings, offset, skin and shape to defaults (Enter)")
	for i, r := range rows {
		clr := p.TextDim
		y := 96 + i*27
		if i == m.setRow {
			clr = p.Accent
			t.roundRect(screen, alpha(p.Accent, 0.14), 110, float64(y)-19, 580, 26, 6)
		}
		m.str(screen, r, t.face("sans", 16), 130, y, clr)
	}
	if m.rebinding {
		m.center(screen, "Press the new key (Esc cancels)", t.face("sans", 16), screenWidth/2, 500, p.Warning)
	}
	msg := m.cfgMsg
	if m.skinMsg != "" {
		msg = m.skinMsg + "    " + msg
	}
	if msg != "" {
		m.center(screen, msg, t.face("sans", 13), screenWidth/2, 522, p.TextDim)
	}
	m.center(screen, "Up/Down: select   Left/Right: change   Enter: rebind   Esc: save and back", t.face("sans", 13), screenWidth/2, 546, p.TextDim)
	m.center(screen, fmt.Sprintf("Skins folder: %s    Offset: positive = notes judged later relative to the audio", skin.SkinsDir()), t.face("sans", 12), screenWidth/2, 566, p.TextDim)
}

// ResultsSummary is the text shown on the results screen.
func ResultsSummary(st judge.Stats) []string {
	total := 0
	for _, c := range st.Counts {
		total += c
	}
	lines := []string{
		judge.Grade(st.Accuracy, st.Counts[0], total),
		fmt.Sprintf("Score %d", st.Score),
		fmt.Sprintf("Accuracy %.2f%%    Max combo %d", st.Accuracy*100, st.MaxCombo),
	}
	names := []string{"Perfect", "Great", "Good", "OK", "Meh", "Miss"}
	for i, n := range names {
		lines = append(lines, fmt.Sprintf("%-8s %d", n, st.Counts[i]))
	}
	lines = append(lines, fmt.Sprintf("%-8s %d", "Extra", st.ExtraPress))
	return lines
}

func (m *GameMode) drawResults(screen *ebiten.Image) {
	t := currentTheme()
	p := t.pal()
	// Opaque backdrop: the playfield drawn underneath must not show through.
	bg := p.ResultsBg
	bg.A = 0xff
	t.rect(screen, bg, 0, 0, screenWidth, screenHeight)
	st := m.engine.Stats()
	bm := m.charts[m.cur]
	title := "RESULTS"
	if st.Failed {
		title = "FAILED"
	}
	m.center(screen, title, t.face("monoBold", 16), screenWidth/2, 44, p.Accent2)
	m.center(screen, fmt.Sprintf("%s - %s [%s] %dK", bm.Artist, bm.Title, bm.Version, m.keys), t.face("sans", 16), screenWidth/2, 70, p.Text)
	lines := ResultsSummary(st)

	// Large centred grade letter.
	grade := lines[0]
	gc := p.Accent
	switch grade {
	case "SS", "S":
		gc = p.Warning
	case "A":
		gc = p.Accent2
	case "D", "F":
		gc = p.HealthLow
	}
	m.center(screen, grade, t.face("sansBold", 120), screenWidth/2-190, 215, gc)

	// Score count-up animation.
	elapsed := time.Since(m.resultsAt).Seconds() * 1000
	frac := 1.0
	if d := t.met().ScoreAnimMs; d > 0 && elapsed < d {
		frac = elapsed / d
		frac = 1 - (1-frac)*(1-frac)
	}
	shown := int(math.Round(float64(st.Score) * frac))
	rx := screenWidth/2 + 60
	m.str(screen, "SCORE", t.face("mono", 12), rx-150, 125, p.TextDim)
	m.str(screen, fmt.Sprintf("%07d", shown), t.face("monoBold", 40), rx-150, 168, p.Text)
	m.str(screen, fmt.Sprintf("Accuracy %.2f%%", st.Accuracy*100), t.face("mono", 16), rx-150, 198, p.Text)
	m.str(screen, fmt.Sprintf("Max combo %d", st.MaxCombo), t.face("mono", 16), rx-150, 222, p.Text)

	// Judgement distribution as horizontal bars.
	names := []string{"Perfect", "Great", "Good", "OK", "Meh", "Miss"}
	jkeys := []string{"PERFECT", "GREAT", "GOOD", "OK", "MEH", "MISS"}
	maxc := 1
	for _, c := range st.Counts {
		if c > maxc {
			maxc = c
		}
	}
	bx := 150.0
	bw := 420.0
	bh := t.met().BarHeight
	for i, n := range names {
		y := 290 + float64(i)*(bh+12)
		m.str(screen, n, t.face("sans", 14), int(bx)-70, int(y+bh)-2, p.Judgement[jkeys[i]])
		t.roundRect(screen, p.ProgressBg, bx, y, bw, bh, bh/2)
		w := bw * float64(st.Counts[i]) / float64(maxc) * frac
		if st.Counts[i] > 0 && w > 0 {
			t.roundRect(screen, p.Judgement[jkeys[i]], bx, y, math.Max(bh, w), bh, bh/2)
		}
		m.str(screen, fmt.Sprintf("%d", st.Counts[i]), t.face("monoBold", 14), int(bx+bw)+14, int(y+bh)-2, p.Text)
	}
	m.str(screen, fmt.Sprintf("Extra presses %d", st.ExtraPress), t.face("mono", 13), int(bx)-70, 290+6*int(bh+12)+int(bh), p.TextDim)
	m.center(screen, "Enter: retry    Esc: difficulty select", t.face("sans", 13), screenWidth/2, 560, p.TextDim)
}
