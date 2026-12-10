package player

import (
	"fmt"
	"image"
	"image/color"
	_ "image/jpeg"
	_ "image/png"
	"io/fs"
	"log"
	"math"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/audio"
	"github.com/hajimehoshi/ebiten/v2/inpututil"
	"github.com/hajimehoshi/ebiten/v2/text"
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

	playFieldX = 60
	// Leave room for the fixed top menu bar (menuBarHeight in menu.go).
	playFieldY      = menuBarHeight + 40
	playFieldWidth  = 420
	playFieldHeight = 520

	judgeLineY = playFieldY + playFieldHeight - 40

	noteHeight = 16
	noteGap    = 4

	// Scroll speed tiers (pixels per second)
	scrollTierMin     = 200.0
	scrollTierMax     = 1400.0
	scrollTierStep    = 100.0
	scrollTierDefault = 4 // 200+4*100 = 600 px/s
)

var (
	clrBg         = color.RGBA{0x1a, 0x1a, 0x2e, 0xff}
	clrTrack      = color.RGBA{0x16, 0x21, 0x3e, 0xff}
	clrColumn     = color.RGBA{0x2a, 0x3a, 0x5e, 0x66}
	clrJudge      = color.RGBA{0xff, 0x6b, 0x9d, 0xff}
	clrJudgeGlow  = color.RGBA{0xff, 0x6b, 0x9d, 0x18}
	clrNote       = color.RGBA{0xff, 0x6b, 0x9d, 0xff}
	clrHold       = color.RGBA{0xff, 0x6b, 0x9d, 0x55}
	clrText       = color.RGBA{0xff, 0xff, 0xff, 0xff}
	clrTextDim    = color.RGBA{0xaa, 0xaa, 0xcc, 0xff}
	clrAccent     = color.RGBA{0xff, 0x6b, 0x9d, 0xff}
	clrPaused     = color.RGBA{0xff, 0xeb, 0x3b, 0xff}
	clrProgressBg = color.RGBA{0x2a, 0x2a, 0x3e, 0xff}
	clrProgress   = color.RGBA{0xff, 0x6b, 0x9d, 0xff}
	clrDebug      = color.RGBA{0x00, 0xff, 0x88, 0xff}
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

	// Scroll speed tier (kept across beatmap swaps)
	scrollTier int

	// Toast hint shown briefly at the bottom of the window.
	toastText  string
	toastUntil time.Time

	// Top menu bar state (see menu.go). openMenu is -1 when closed.
	openMenu      int
	quitRequested bool

	// Centered help/about panel (see menu.go).
	showHelp  bool
	helpTopic string

	// Pre-rendered images
	trackImg     *ebiten.Image
	judgeImg     *ebiten.Image
	judgeGlowImg *ebiten.Image
	noteImg      *ebiten.Image
	progressBg   *ebiten.Image
	progressFill *ebiten.Image
	solidImg     *ebiten.Image
	colWidth     int
	keyCount     int
}

func NewGame(oszPath string) (*Game, error) {
	g := &Game{
		status:     StatusStopped,
		volume:     1.0,
		oszPath:    oszPath,
		scrollTier: scrollTierDefault,
		oszLoader:  osu.NewOszLoader("extracted"),
		openMenu:   -1,
	}

	g.loadFont()
	// solidImg must exist even with no beatmap (empty start, menu bar).
	g.ensureSolidImg()
	// An empty path means start with no beatmap and wait for a drop.
	if oszPath != "" {
		if err := g.loadOsz(oszPath); err != nil {
			return nil, fmt.Errorf("failed to load .osz: %w", err)
		}
	}

	return g, nil
}

func (g *Game) ensureSolidImg() {
	if g.solidImg == nil {
		g.solidImg = ebiten.NewImage(1, 1)
		g.solidImg.Fill(color.White)
	}
}

func (g *Game) showToast(msg string) {
	g.toastText = msg
	g.toastUntil = time.Now().Add(3500 * time.Millisecond)
}

// loadOszAtomic parses path first; only on success does it stop the old
// audio, clean up the old extraction, swap in the new beatmap, select
// difficulty 0 and load the background. On failure the old beatmap (if
// any) keeps running untouched. scrollTier is intentionally preserved.
func (g *Game) loadOszAtomic(path string, autoplay bool) error {
	res, err := g.oszLoader.Load(path)
	if err != nil {
		return err
	}

	oldPath := g.oszPath
	oldRes := g.loadResult
	if g.audioPl != nil {
		g.audioPl.Stop()
	}
	// The previous drop's temp .osz is no longer current once the new
	// one is adopted; remove it (the new temp path is kept for reload).
	if oldPath != "" && oldPath != path && isDroppedTempPath(oldPath) {
		os.Remove(oldPath)
	}
	// Reloading the same file reuses the same extract path (Load already
	// replaced its contents); cleaning it up here would delete the new
	// extraction, so skip cleanup when the paths coincide.
	if oldRes != nil && oldRes.ExtractPath != res.ExtractPath {
		g.oszLoader.Cleanup(oldRes)
	}

	g.oszPath = path
	g.loadResult = res
	g.beatmaps = res.Beatmaps
	g.bgImg = nil
	g.bgOpt = nil
	if len(g.beatmaps) > 0 {
		g.selectBeatmap(0)
	}
	if res.BgImagePath != "" {
		g.loadBg(res.BgImagePath)
	}
	if autoplay {
		g.initAudio()
		if err := g.Play(); err != nil {
			log.Printf("loadOszAtomic: autoplay: %v", err)
		}
	}
	return nil
}

func (g *Game) reloadCurrent() {
	if g.oszPath == "" {
		g.showToast("没有可重新载入的谱面")
		return
	}
	if err := g.loadOszAtomic(g.oszPath, true); err != nil {
		log.Printf("reload %s: %v", g.oszPath, err)
		g.showToast("重新载入失败，旧谱面继续播放")
		return
	}
	g.showToast("已重新载入当前谱面")
}

// handleDroppedFiles loads the first dropped .osz (case-insensitive).
// ebiten.DroppedFiles returns nil when nothing was dropped.
func (g *Game) handleDroppedFiles() {
	fsys := ebiten.DroppedFiles()
	if fsys == nil {
		return
	}
	entries, err := fs.ReadDir(fsys, ".")
	if err != nil {
		log.Printf("dropped: read dir: %v", err)
		g.showToast("读取拖入文件失败")
		return
	}
	name := ""
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		if strings.HasSuffix(strings.ToLower(e.Name()), ".osz") {
			name = e.Name()
			break
		}
	}
	if name == "" {
		log.Printf("dropped: no .osz file among %d dropped entries", len(entries))
		g.showToast("未找到 .osz 文件，请拖入 .osz 谱面文件")
		return
	}
	data, err := fs.ReadFile(fsys, name)
	if err != nil {
		log.Printf("dropped: read %s: %v", name, err)
		g.showToast("读取拖入的 .osz 失败")
		return
	}
	tmp, err := os.CreateTemp("", "osu-player-drop-*.osz")
	if err != nil {
		log.Printf("dropped: create temp file: %v", err)
		g.showToast("写入临时 .osz 失败")
		return
	}
	tmpPath := tmp.Name()
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		log.Printf("dropped: write temp file: %v", err)
		g.showToast("写入临时 .osz 失败")
		return
	}
	tmp.Close()

	if err := g.loadOszAtomic(tmpPath, true); err != nil {
		// Adopted path stays the old one; drop the failed temp file and
		// any partial extraction derived from it.
		log.Printf("dropped: load %s: %v", name, err)
		os.RemoveAll(filepath.Join("extracted", filepath.Base(tmpPath)+"_extracted"))
		os.Remove(tmpPath)
		g.showToast("加载失败，旧谱面继续播放")
		return
	}
	g.showToast("已加载：" + name)
}

// isDroppedTempPath reports whether path looks like a temp file created
// by handleDroppedFiles, so adopted-then-replaced drops can be removed.
func isDroppedTempPath(path string) bool {
	base := filepath.Base(path)
	return strings.HasPrefix(base, "osu-player-drop-") && strings.HasSuffix(strings.ToLower(base), ".osz")
}

func (g *Game) adjustScrollTier(delta int) {
	g.scrollTier += delta
	maxTier := int((scrollTierMax - scrollTierMin) / scrollTierStep)
	if g.scrollTier < 0 {
		g.scrollTier = 0
	}
	if g.scrollTier > maxTier {
		g.scrollTier = maxTier
	}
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

	g.preRender()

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

func (g *Game) preRender() {
	if g.beatmap == nil {
		return
	}

	g.keyCount = g.beatmap.GetKeyCount()
	g.colWidth = playFieldWidth / g.keyCount

	// Track background
	g.trackImg = ebiten.NewImage(playFieldWidth, playFieldHeight)
	g.trackImg.Fill(clrTrack)

	// Column dividers
	for i := 1; i < g.keyCount; i++ {
		x := i * g.colWidth
		colImg := ebiten.NewImage(1, playFieldHeight)
		colImg.Fill(clrColumn)
		op := &ebiten.DrawImageOptions{}
		op.GeoM.Translate(float64(x), 0)
		g.trackImg.DrawImage(colImg, op)
	}

	// Judge line
	g.judgeImg = ebiten.NewImage(playFieldWidth, 2)
	g.judgeImg.Fill(clrJudge)
	g.judgeGlowImg = ebiten.NewImage(playFieldWidth, 4)
	g.judgeGlowImg.Fill(clrJudgeGlow)

	// Note image
	nw := g.colWidth - noteGap*2
	if nw < 4 {
		nw = 4
	}
	g.noteImg = ebiten.NewImage(nw, noteHeight)
	g.noteImg.Fill(clrNote)

	// Progress bar
	g.progressBg = ebiten.NewImage(260, 6)
	g.progressBg.Fill(clrProgressBg)
	g.progressFill = ebiten.NewImage(260, 6)
	g.progressFill.Fill(clrProgress)

	// 1x1 solid image stretched with GeoM.Scale for hold bodies and
	// the progress fill in the draw path.
	g.ensureSolidImg()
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
	g.bgOpt.ColorM.Scale(0.25, 0.25, 0.3, 0.35)
	g.bgOpt.GeoM.Scale(s, s)
}

func (g *Game) initAudio() {
	if g.audioCtx == nil {
		g.audioCtx = audio.NewContext(44100)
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
		if _, err := os.Stat(audioPath); err == nil {
			return audioPath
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
	g.handleDroppedFiles()
	if g.showHelp {
		// Click anywhere closes the help/about panel.
		if inpututil.IsMouseButtonJustPressed(ebiten.MouseButtonLeft) {
			g.showHelp = false
		}
	} else {
		g.handleMenuMouse()
	}
	g.handleInput()
	if g.toastText != "" && time.Now().After(g.toastUntil) {
		g.toastText = ""
	}
	if g.quitRequested {
		return ebiten.Termination
	}
	return nil
}

func (g *Game) handleInput() {
	// Esc priority: help panel, then open menu, then back to start.
	if inpututil.IsKeyJustPressed(ebiten.KeyEscape) {
		if g.showHelp {
			g.showHelp = false
		} else if g.openMenu >= 0 {
			g.openMenu = -1
		} else if g.beatmap != nil {
			_ = g.Rewind()
		}
		return
	}
	if g.showHelp {
		return
	}

	hasMap := g.beatmap != nil
	if hasMap && inpututil.IsKeyJustPressed(ebiten.KeySpace) {
		if g.IsPlaying() {
			_ = g.Pause()
		} else {
			_ = g.Play()
		}
	}
	if hasMap && inpututil.IsKeyJustPressed(ebiten.KeyLeft) {
		g.selectBeatmap(g.selIdx - 1)
	}
	if hasMap && inpututil.IsKeyJustPressed(ebiten.KeyRight) {
		g.selectBeatmap(g.selIdx + 1)
	}
	if inpututil.IsKeyJustPressed(ebiten.KeyF1) {
		g.showDbg = !g.showDbg
	}
	if hasMap && inpututil.IsKeyJustPressed(ebiten.KeyUp) {
		_ = g.Seek(g.GetPosition() + 5)
	}
	if hasMap && inpututil.IsKeyJustPressed(ebiten.KeyDown) {
		_ = g.Seek(g.GetPosition() - 5)
	}

	// Scroll speed tier adjustment with [ and ]
	if inpututil.IsKeyJustPressed(ebiten.KeyLeftBracket) {
		g.adjustScrollTier(-1)
	}
	if inpututil.IsKeyJustPressed(ebiten.KeyRightBracket) {
		g.adjustScrollTier(1)
	}
}

// noteY computes the Y position (top edge) of a note head at objMs given
// the current playback time currentMs and scroll speed in px/s. Notes
// keep travelling past the judge line; visibility is purely a function
// of this Y position within the track.
func noteY(objMs, currentMs, pxPerSec float64) float64 {
	return float64(judgeLineY) - (objMs-currentMs)*pxPerSec/1000.0
}

// holdBodyGeometry returns the top edge and height of a hold body. The
// tail is later than the head and therefore above it (smaller Y), so the
// body sits above the head: top is the tail Y and the body extends down
// to the head Y.
func holdBodyGeometry(headY, tailY float64) (top, height float64) {
	height = headY - tailY
	if height < 0 {
		height = 0
	}
	return tailY, height
}

// inTrack reports whether a rect starting at y with the given height
// intersects the play field vertically.
func inTrack(y, height float64) bool {
	return y+height > float64(playFieldY) && y < float64(playFieldY+playFieldHeight)
}

func (g *Game) Draw(screen *ebiten.Image) {
	screen.Fill(clrBg)

	if g.bgImg != nil && g.bgOpt != nil {
		screen.DrawImage(g.bgImg, g.bgOpt)
	}

	g.drawField(screen)
	g.drawNotes(screen)
	g.drawUI(screen)

	if g.showDbg {
		g.drawDebug(screen)
	}

	g.drawMenuBar(screen)
	g.drawToast(screen)
	if g.showHelp {
		g.drawHelpPanel(screen)
	}
}

func (g *Game) drawField(screen *ebiten.Image) {
	if g.trackImg == nil {
		return
	}
	op := &ebiten.DrawImageOptions{}
	op.GeoM.Translate(playFieldX, playFieldY)
	screen.DrawImage(g.trackImg, op)

	jop := &ebiten.DrawImageOptions{}
	jop.GeoM.Translate(playFieldX, judgeLineY)
	screen.DrawImage(g.judgeImg, jop)

	jgop := &ebiten.DrawImageOptions{}
	jgop.GeoM.Translate(playFieldX, judgeLineY-1)
	screen.DrawImage(g.judgeGlowImg, jgop)
}

// drawSolid draws a solid-color rectangle by stretching the pre-rendered
// 1x1 image. It allocates no new images.
func (g *Game) drawSolid(screen *ebiten.Image, clr color.RGBA, x, y, w, h float64) {
	if g.solidImg == nil || w <= 0 || h <= 0 {
		return
	}
	op := &ebiten.DrawImageOptions{}
	op.GeoM.Scale(w, h)
	op.GeoM.Translate(x, y)
	op.ColorM.Scale(float64(clr.R)/255, float64(clr.G)/255, float64(clr.B)/255, float64(clr.A)/255)
	screen.DrawImage(g.solidImg, op)
}

func (g *Game) drawNotes(screen *ebiten.Image) {
	if g.beatmap == nil || g.noteImg == nil {
		return
	}

	ct := g.GetPosition() * 1000
	spd := g.getScrollSpeed()

	for i := range g.beatmap.HitObjects {
		obj := &g.beatmap.HitObjects[i]
		nx := playFieldX + obj.Column*g.colWidth + noteGap
		headY := noteY(float64(obj.Time), ct, spd)

		if obj.IsHold {
			tailY := noteY(float64(obj.HoldEndTime), ct, spd)
			bodyTop, bodyH := holdBodyGeometry(headY, tailY)
			if bodyH > 0 && inTrack(bodyTop, bodyH) {
				bw := g.colWidth - noteGap*2 - 8
				if bw < 2 {
					bw = 2
				}
				g.drawSolid(screen, clrHold, float64(nx+4), bodyTop, float64(bw), bodyH)
			}
		}

		// Draw the head while any part of it is inside the track, even
		// after it has passed the judge line.
		if inTrack(headY, noteHeight) {
			op := &ebiten.DrawImageOptions{}
			op.GeoM.Translate(float64(nx), headY)
			screen.DrawImage(g.noteImg, op)
		}
	}
}

func (g *Game) drawUI(screen *ebiten.Image) {
	if g.beatmap == nil {
		// Empty start: prompt the user to drop a .osz file.
		msg := "将 .osz 文件拖到窗口开始播放"
		if g.fontLarge != nil {
			w := text.BoundString(g.fontLarge, msg).Dx()
			text.Draw(screen, msg, g.fontLarge, (screenWidth-w)/2, screenHeight/2, clrText)
		}
		sub := "也可通过命令参数指定谱面文件"
		if g.font != nil {
			w := text.BoundString(g.font, sub).Dx()
			text.Draw(screen, sub, g.font, (screenWidth-w)/2, screenHeight/2+32, clrTextDim)
		}
		return
	}

	ux := 500

	title := fmt.Sprintf("%s - %s", g.beatmap.Artist, g.beatmap.Title)
	ver := fmt.Sprintf("[%s] %dK", g.beatmap.Version, g.keyCount)

	if g.fontLarge != nil {
		text.Draw(screen, title, g.fontLarge, ux, 70, clrText)
	}
	if g.font != nil {
		text.Draw(screen, ver, g.font, ux, 95, clrAccent)
	}

	if len(g.beatmaps) > 1 && g.fontSmall != nil {
		sel := fmt.Sprintf("< %d / %d >", g.selIdx+1, len(g.beatmaps))
		text.Draw(screen, sel, g.fontSmall, ux, 118, clrTextDim)
	}

	// Progress bar
	pbx, pby := ux, 140
	if g.progressBg != nil {
		op := &ebiten.DrawImageOptions{}
		op.GeoM.Translate(float64(pbx), float64(pby))
		screen.DrawImage(g.progressBg, op)
	}

	pos := g.GetPosition()
	dur := g.GetDuration()
	if dur > 0 {
		p := pos / dur
		if p > 0.01 {
			cw := float64(260) * p
			if cw > 260 {
				cw = 260
			}
			g.drawSolid(screen, clrProgress, float64(pbx), float64(pby), cw, 6)
		}
	}

	if g.fontSmall != nil {
		t := fmt.Sprintf("%s / %s", fmtTime(pos), fmtTime(dur))
		text.Draw(screen, t, g.fontSmall, pbx, pby+22, clrTextDim)
	}

	// Status
	statusText := "■ Stopped"
	statusClr := clrTextDim
	switch g.status {
	case StatusPlaying:
		statusText = "▶ Playing"
		statusClr = clrAccent
	case StatusPaused:
		statusText = "⏸ Paused"
		statusClr = clrPaused
	}
	if g.font != nil {
		text.Draw(screen, statusText, g.font, ux, 190, statusClr)
	}

	// Scroll speed
	scrollVal := g.getScrollSpeed()
	if g.fontSmall != nil {
		text.Draw(screen, fmt.Sprintf("Scroll: %.0f px/s [Tier %d]", scrollVal, g.scrollTier), g.fontSmall, ux, 215, clrTextDim)
	}

	// Controls
	ctrls := []string{
		"Space  Play / Pause",
		"[ / ]  Scroll Speed",
		"↑ / ↓  Seek ±5s",
		"← / →  Difficulty",
		"Esc    Back to Start",
		"F1     Debug",
	}
	sy := screenHeight - 30 - len(ctrls)*18
	for i, c := range ctrls {
		if g.fontSmall != nil {
			text.Draw(screen, c, g.fontSmall, ux, sy+i*18, clrTextDim)
		}
	}
}

func (g *Game) drawToast(screen *ebiten.Image) {
	if g.toastText == "" || time.Now().After(g.toastUntil) {
		return
	}
	if g.fontSmall == nil {
		return
	}
	w := text.BoundString(g.fontSmall, g.toastText).Dx() + 24
	h := 26
	x := (screenWidth - w) / 2
	y := screenHeight - h - 12
	g.drawSolid(screen, clrMenuPanel, float64(x), float64(y), float64(w), float64(h))
	g.drawSolid(screen, clrMenuBorder, float64(x), float64(y), float64(w), 1)
	g.drawSolid(screen, clrMenuBorder, float64(x), float64(y+h-1), float64(w), 1)
	g.drawSolid(screen, clrMenuBorder, float64(x), float64(y), 1, float64(h))
	g.drawSolid(screen, clrMenuBorder, float64(x+w-1), float64(y), 1, float64(h))
	text.Draw(screen, g.toastText, g.fontSmall, x+12, y+18, clrText)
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
		text.Draw(screen, s, g.fontSmall, 10, screenHeight-20-18*(len(info)-1-i), clrDebug)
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
	if isDroppedTempPath(g.oszPath) {
		os.Remove(g.oszPath)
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
