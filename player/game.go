package player

import (
	"fmt"
	"image"
	_ "image/jpeg"
	_ "image/png"
	"log"
	"math"
	"os"
	"path/filepath"
	"strings"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/audio"
	"github.com/hajimehoshi/ebiten/v2/inpututil"
	"golang.org/x/image/font"
	"golang.org/x/image/font/gofont/goregular"
	"golang.org/x/image/font/opentype"

	audio2 "osu-player/audio"
	"osu-player/osu"
)

// PlayStatus is an alias for the audio package's playback status type.
type PlayStatus = audio2.PlayStatus

const (
	StatusStopped = audio2.StatusStopped
	StatusPlaying = audio2.StatusPlaying
	StatusPaused  = audio2.StatusPaused
)

const (
	screenWidth  = 800
	screenHeight = 600

	playFieldX      = 60
	playFieldY      = 40
	playFieldWidth  = 420
	playFieldHeight = 520

	judgeLineY = playFieldY + playFieldHeight - 40

	// Scroll speed tiers (pixels per second)
	scrollTierMin     = 200.0
	scrollTierMax     = 1400.0
	scrollTierStep    = 100.0
	scrollTierDefault = 4 // 200+4*100 = 600 px/s
)

type Game struct {
	audioCtx *audio.Context
	audioPl  *audio2.Player

	beatmap    *osu.Beatmap
	loadResult *osu.LoadResult
	oszLoader  *osu.OszLoader

	status PlayStatus
	volume float64
	closed bool

	font      font.Face
	fontSmall font.Face
	fontLarge font.Face

	bgImg   *ebiten.Image
	bgOpt   *ebiten.DrawImageOptions
	showDbg bool

	beatmaps []*osu.Beatmap
	selIdx   int
	oszPath  string

	// Scroll speed tier
	scrollTier int

	colWidth int
	keyCount int
}

func NewGame(oszPath string) (*Game, error) {
	g := &Game{
		status:     StatusStopped,
		volume:     1.0,
		oszPath:    oszPath,
		scrollTier: scrollTierDefault,
		oszLoader:  osu.NewOszLoader("extracted"),
	}

	g.loadFont()
	if err := g.loadOsz(oszPath); err != nil {
		return nil, fmt.Errorf("failed to load .osz: %w", err)
	}

	return g, nil
}

func (g *Game) loadFont() {
	paths := []string{
		// Windows
		`C:\Windows\Fonts\NotoSansSC-VF.ttf`,
		`C:\Windows\Fonts\msyh.ttc`,
		`C:\Windows\Fonts\arial.ttf`,
		// macOS
		"/System/Library/Fonts/PingFang.ttc",
		"/System/Library/Fonts/STHeiti Medium.ttc",
		"/System/Library/Fonts/Supplemental/Arial.ttf",
		"/Library/Fonts/Arial.ttf",
		// Linux
		"/usr/share/fonts/opentype/noto/NotoSansCJK-Regular.ttc",
		"/usr/share/fonts/truetype/noto/NotoSansCJK-Regular.ttc",
		"/usr/share/fonts/noto-cjk/NotoSansCJK-Regular.ttc",
		"/usr/share/fonts/opentype/noto/NotoSansCJKsc-Regular.otf",
		"/usr/share/fonts/truetype/dejavu/DejaVuSans.ttf",
	}
	for _, p := range paths {
		data, err := os.ReadFile(p)
		if err != nil {
			if !os.IsNotExist(err) {
				log.Printf("font: read %s: %v", p, err)
			}
			continue
		}
		tt, err := parseFontData(data, strings.HasSuffix(strings.ToLower(p), ".ttc"))
		if err != nil {
			log.Printf("font: parse %s: %v", p, err)
			continue
		}
		if g.setFontFaces(tt) {
			log.Printf("font: using %s", p)
			return
		}
		log.Printf("font: create faces from %s failed", p)
	}

	// Embedded fallback so at least Latin text is rendered.
	tt, err := opentype.Parse(goregular.TTF)
	if err != nil {
		log.Printf("font: no usable system font found; embedded goregular fallback parse failed: %v", err)
		return
	}
	if g.setFontFaces(tt) {
		log.Printf("font: no usable system font found; using embedded Go Regular (goregular) fallback")
		return
	}
	log.Printf("font: no usable system font found; embedded goregular fallback face creation failed")
}

// parseFontData parses a single font, or the first font of a .ttc collection.
func parseFontData(data []byte, isTTC bool) (*opentype.Font, error) {
	if isTTC {
		coll, err := opentype.ParseCollection(data)
		if err != nil {
			return nil, err
		}
		if coll.NumFonts() == 0 {
			return nil, fmt.Errorf("empty font collection")
		}
		return coll.Font(0)
	}
	return opentype.Parse(data)
}

func (g *Game) setFontFaces(tt *opentype.Font) bool {
	large, err := opentype.NewFace(tt, &opentype.FaceOptions{Size: 22, DPI: 72, Hinting: font.HintingFull})
	if err != nil {
		return false
	}
	normal, err := opentype.NewFace(tt, &opentype.FaceOptions{Size: 16, DPI: 72, Hinting: font.HintingFull})
	if err != nil {
		return false
	}
	small, err := opentype.NewFace(tt, &opentype.FaceOptions{Size: 13, DPI: 72, Hinting: font.HintingFull})
	if err != nil {
		return false
	}
	g.fontLarge, g.font, g.fontSmall = large, normal, small
	return true
}

func (g *Game) loadOsz(path string) error {
	res, err := g.oszLoader.Load(path)
	if err != nil {
		return err
	}
	g.loadResult = res
	g.beatmaps = res.Beatmaps
	if len(g.beatmaps) > 0 {
		g.selectBeatmap(0)
	}
	if res.BgImagePath != "" {
		g.loadBg(res.BgImagePath)
	}
	return nil
}

func (g *Game) selectBeatmap(idx int) {
	if idx < 0 || idx >= len(g.beatmaps) {
		return
	}

	// Switching difficulty: fully stop (close) the old audio instance
	// before loading the new one. This is intentionally not Rewind,
	// which would keep the old instance alive.
	if g.audioPl != nil {
		g.audioPl.Stop()
	}
	g.status = StatusStopped

	g.selIdx = idx
	g.beatmap = g.beatmaps[idx]
	g.keyCount = g.beatmap.GetKeyCount()
	g.colWidth = playFieldWidth / g.keyCount

	if g.loadResult != nil {
		g.initAudio()
		audioPath := g.findAudioPath()
		if audioPath != "" && g.audioPl != nil {
			if err := g.audioPl.Load(audioPath); err != nil {
				log.Printf("audio: load %s: %v", audioPath, err)
			}
		}
		if g.audioPl != nil {
			g.status = g.audioPl.GetStatus()
		}
	}
}

func (g *Game) loadBg(path string) {
	f, err := os.Open(path)
	if err != nil {
		log.Printf("background: open %s: %v", path, err)
		return
	}
	defer f.Close()
	img, _, err := image.Decode(f)
	if err != nil {
		log.Printf("background: decode %s: %v", path, err)
		return
	}
	g.bgImg = ebiten.NewImageFromImage(img)

	w, h := g.bgImg.Bounds().Dx(), g.bgImg.Bounds().Dy()
	sx := float64(screenWidth) / float64(w)
	sy := float64(screenHeight) / float64(h)
	s := sx
	if sy > s {
		s = sy
	}
	g.bgOpt = &ebiten.DrawImageOptions{}

	g.bgOpt.GeoM.Scale(s, s)
}

func (g *Game) initAudio() {
	if g.audioCtx == nil {
		g.audioCtx = audio2.SharedContext()
	}
	if g.audioPl == nil {
		g.audioPl = audio2.NewPlayer(g.audioCtx)
	}
}

// findAudioPath finds the correct audio file path for the current beatmap
func (g *Game) findAudioPath() string {
	if g.loadResult == nil || g.beatmap == nil {
		return ""
	}
	// First try the beatmap's own AudioFilename
	if g.beatmap.AudioFilename != "" {
		audioPath := filepath.Join(g.loadResult.ExtractPath, g.beatmap.AudioFilename)
		if osu.IsPathWithinDir(g.loadResult.ExtractPath, audioPath) {
			if _, err := os.Stat(audioPath); err == nil {
				return audioPath
			}
		}
	}
	// Fall back to the first audio file found during extraction
	return g.loadResult.AudioPath
}

// getScrollSpeed returns the current scroll speed in px/s
func (g *Game) getScrollSpeed() float64 {
	return scrollTierMin + float64(g.scrollTier)*scrollTierStep
}

func (g *Game) Update() error {
	g.initAudio()
	if g.audioPl != nil {
		g.audioPl.Update()
		g.status = g.audioPl.GetStatus()
	}
	g.handleInput()
	return nil
}

func (g *Game) handleInput() {
	if inpututil.IsKeyJustPressed(ebiten.KeySpace) {
		if g.IsPlaying() {
			_ = g.Pause()
		} else {
			_ = g.Play()
		}
	}
	if inpututil.IsKeyJustPressed(ebiten.KeyEscape) {
		_ = g.Rewind()
	}
	if inpututil.IsKeyJustPressed(ebiten.KeyLeft) {
		g.selectBeatmap(g.selIdx - 1)
	}
	if inpututil.IsKeyJustPressed(ebiten.KeyRight) {
		g.selectBeatmap(g.selIdx + 1)
	}
	if inpututil.IsKeyJustPressed(ebiten.KeyF1) {
		g.showDbg = !g.showDbg
	}
	if inpututil.IsKeyJustPressed(ebiten.KeyUp) {
		_ = g.Seek(g.GetPosition() + 5)
	}
	if inpututil.IsKeyJustPressed(ebiten.KeyDown) {
		_ = g.Seek(g.GetPosition() - 5)
	}

	// Scroll speed tier adjustment with [ and ]
	if inpututil.IsKeyJustPressed(ebiten.KeyLeftBracket) {
		g.scrollTier--
		if g.scrollTier < 0 {
			g.scrollTier = 0
		}
	}
	if inpututil.IsKeyJustPressed(ebiten.KeyRightBracket) {
		maxTier := int((scrollTierMax - scrollTierMin) / scrollTierStep)
		g.scrollTier++
		if g.scrollTier > maxTier {
			g.scrollTier = maxTier
		}
	}
}

// noteY computes the Y position (centre) of a note head at objMs given
// the current playback time currentMs and scroll speed in px/s. Notes
// keep travelling past the judge line; visibility is purely a function
// of this Y position within the track.
func noteY(objMs, currentMs, pxPerSec float64) float64 {
	return float64(judgeLineY) - (objMs-currentMs)*pxPerSec/1000.0
}

func (g *Game) Draw(screen *ebiten.Image) {
	t := currentTheme()
	screen.Fill(t.pal().Background)

	if g.bgImg != nil {
		t.drawBackground(screen, g.bgImg)
	}

	g.drawField(screen)
	g.drawNotes(screen)
	g.drawUI(screen)

	if g.showDbg {
		g.drawDebug(screen)
	}
	drawAudioLockOverlay(screen)
}

func (g *Game) drawField(screen *ebiten.Image) {
	if g.beatmap == nil {
		return
	}
	drawStage(screen, g.keyCount, g.colWidth, nil)
}

func (g *Game) drawNotes(screen *ebiten.Image) {
	if g.beatmap == nil {
		return
	}
	ct := g.GetPosition() * 1000
	spd := g.getScrollSpeed()
	notes := make([]fieldNote, 0, len(g.beatmap.HitObjects))
	for i := range g.beatmap.HitObjects {
		obj := &g.beatmap.HitObjects[i]
		notes = append(notes, fieldNote{
			Column: obj.Column,
			HeadY:  noteY(float64(obj.Time), ct, spd),
			TailY:  noteY(float64(obj.HoldEndTime), ct, spd),
			Hold:   obj.IsHold,
		})
	}
	drawFieldNotes(screen, g.keyCount, g.colWidth, notes, true)
}

func (g *Game) drawUI(screen *ebiten.Image) {
	if g.beatmap == nil {
		return
	}
	t := currentTheme()
	p := t.pal()
	ux := 500

	title := fmt.Sprintf("%s - %s", g.beatmap.Artist, g.beatmap.Title)
	ver := fmt.Sprintf("[%s] %dK", g.beatmap.Version, g.keyCount)

	t.str(screen, "PLAYBACK", t.face("monoBold", 12), ux, 40, p.Accent2)
	t.str(screen, title, t.face("sansBold", 20), ux, 70, p.Text)
	t.str(screen, ver, t.face("sans", 16), ux, 95, p.Accent)

	if len(g.beatmaps) > 1 {
		sel := fmt.Sprintf("< %d / %d >", g.selIdx+1, len(g.beatmaps))
		t.str(screen, sel, t.face("mono", 13), ux, 118, p.TextDim)
	}

	pbx, pby := ux, 140
	t.roundRect(screen, p.ProgressBg, float64(pbx), float64(pby), 260, 6, 3)

	pos := g.GetPosition()
	dur := g.GetDuration()
	if dur > 0 {
		pr := pos / dur
		if pr > 0.01 {
			cw := 260 * pr
			if cw > 260 {
				cw = 260
			}
			t.roundRect(screen, p.Progress, float64(pbx), float64(pby), math.Max(6, cw), 6, 3)
		}
	}
	t.str(screen, fmt.Sprintf("%s / %s", fmtTime(pos), fmtTime(dur)), t.face("mono", 13), pbx, pby+22, p.TextDim)

	statusText := "Stopped"
	statusClr := p.TextDim
	switch g.status {
	case StatusPlaying:
		statusText = "Playing"
		statusClr = p.Accent2
	case StatusPaused:
		statusText = "Paused"
		statusClr = p.Warning
	}
	t.str(screen, statusText, t.face("sansBold", 16), ux, 190, statusClr)
	t.str(screen, fmt.Sprintf("Scroll: %.0f px/s [Tier %d]", g.getScrollSpeed(), g.scrollTier), t.face("mono", 13), ux, 215, p.TextDim)
	t.str(screen, fmt.Sprintf("Skin: %s", t.name), t.face("sans", 13), ux, 250, p.TextDim)

	ctrls := []string{
		"Space  Play / Pause",
		"[ / ]  Scroll Speed",
		"Up / Down  Seek +/-5s",
		"Left / Right  Difficulty",
		"Esc    Back to Start",
		"F1     Debug",
	}
	sy := screenHeight - 30 - len(ctrls)*18
	for i, c := range ctrls {
		t.str(screen, c, t.face("sans", 13), ux, sy+i*18, p.TextDim)
	}
}

func (g *Game) drawDebug(screen *ebiten.Image) {
	if g.fontSmall == nil {
		return
	}
	noteCount := 0
	if g.beatmap != nil {
		noteCount = len(g.beatmap.HitObjects)
	}
	info := []string{
		fmt.Sprintf("FPS: %.1f", ebiten.ActualFPS()),
		fmt.Sprintf("TPS: %.1f", ebiten.ActualTPS()),
		fmt.Sprintf("Notes: %d", noteCount),
		fmt.Sprintf("Pos: %.2fs", g.GetPosition()),
		fmt.Sprintf("Dur: %.2fs", g.GetDuration()),
		fmt.Sprintf("Scroll: %.0f (Tier %d)", g.getScrollSpeed(), g.scrollTier),
	}
	for i, s := range info {
		currentTheme().str(screen, s, g.fontSmall, 10, screenHeight-20-18*(len(info)-1-i), currentTheme().pal().Accent2)
	}
}

func (g *Game) Layout(outsideWidth, outsideHeight int) (int, int) {
	return screenWidth, screenHeight
}

// Playback methods

func (g *Game) Play() error {
	if g.audioPl == nil {
		err := fmt.Errorf("no audio")
		log.Printf("play: %v", err)
		return err
	}
	if err := g.audioPl.Play(); err != nil {
		log.Printf("play: %v", err)
		return err
	}
	g.status = g.audioPl.GetStatus()
	return nil
}

func (g *Game) Pause() error {
	if g.audioPl == nil {
		err := fmt.Errorf("no audio")
		log.Printf("pause: %v", err)
		return err
	}
	g.audioPl.Pause()
	g.status = g.audioPl.GetStatus()
	return nil
}

// Rewind returns to the start, paused, keeping the audio instance alive
// so Space can play from the beginning again.
func (g *Game) Rewind() error {
	if g.audioPl == nil {
		err := fmt.Errorf("no audio")
		log.Printf("rewind: %v", err)
		return err
	}
	if err := g.audioPl.Rewind(); err != nil {
		log.Printf("rewind: %v", err)
		return err
	}
	g.status = g.audioPl.GetStatus()
	return nil
}

func (g *Game) Seek(seconds float64) error {
	if g.audioPl == nil {
		err := fmt.Errorf("no audio")
		log.Printf("seek: %v", err)
		return err
	}
	if err := g.audioPl.Seek(seconds); err != nil {
		log.Printf("seek to %.2fs: %v", seconds, err)
		return err
	}
	g.status = g.audioPl.GetStatus()
	return nil
}

// Close fully stops the audio player and removes extracted files.
// It is safe to call more than once.
func (g *Game) Close() {
	if g == nil || g.closed {
		return
	}
	g.closed = true
	if g.audioPl != nil {
		g.audioPl.Stop()
	}
	if g.oszLoader != nil {
		g.oszLoader.Cleanup(g.loadResult)
	}
	g.status = StatusStopped
}

func (g *Game) GetPosition() float64 {
	if g.audioPl != nil {
		return g.audioPl.GetPosition()
	}
	return 0
}

func (g *Game) GetDuration() float64 {
	if g.audioPl != nil {
		return g.audioPl.GetDuration()
	}
	return 0
}

func (g *Game) IsPlaying() bool {
	if g.audioPl != nil {
		return g.audioPl.IsPlaying()
	}
	return g.status == StatusPlaying
}

func (g *Game) SetVolume(vol float64) error {
	g.volume = math.Max(0, math.Min(1, vol))
	if g.audioPl != nil {
		g.audioPl.SetVolume(g.volume)
	}
	return nil
}

func (g *Game) GetVolume() float64 {
	return g.volume
}

func fmtTime(s float64) string {
	if s < 0 {
		s = 0
	}
	return fmt.Sprintf("%02d:%02d", int(s)/60, int(s)%60)
}

// drawHint shows how to reach game mode without changing playback controls.
func (g *Game) drawHint(screen *ebiten.Image) {
	if g.fontSmall != nil {
		currentTheme().str(screen, "Tab  Game mode", currentTheme().face("sans", 13), 500, 232, currentTheme().pal().TextDim)
	}
}
