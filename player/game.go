package player

import (
	"fmt"
	"image"
	"image/color"
	"math"
	"os"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/audio"
	"github.com/hajimehoshi/ebiten/v2/inpututil"
	"github.com/hajimehoshi/ebiten/v2/text"
	"golang.org/x/image/font"
	"golang.org/x/image/font/opentype"

	audio2 "osu-player/audio"
	"osu-player/osu"
)

const (
	screenWidth  = 800
	screenHeight = 600

	playFieldX      = 60
	playFieldY      = 40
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
	clrMissed     = color.RGBA{0x66, 0x66, 0x66, 0x66}
	clrText       = color.RGBA{0xff, 0xff, 0xff, 0xff}
	clrTextDim    = color.RGBA{0xaa, 0xaa, 0xcc, 0xff}
	clrAccent     = color.RGBA{0xff, 0x6b, 0x9d, 0xff}
	clrSpeed      = color.RGBA{0xff, 0xeb, 0x3b, 0xff}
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
	speed  float64
	volume float64

	notes []NoteAnim

	font      font.Face
	fontSmall font.Face
	fontLarge font.Face

	// backgroundImage is the pre-rendered background image.
	backgroundImage *ebiten.Image
	// backgroundImageOpts are the options for drawing the background image.
	backgroundImageOpts *ebiten.DrawImageOptions
	// showDebugInfo indicates whether to show debug information on screen.
	showDebugInfo bool

	// loadedBeatmaps holds all beatmaps loaded from the .osz file.
	loadedBeatmaps []*osu.Beatmap
	// selectedBeatmapIndex is the index of the currently selected beatmap.
	selectedBeatmapIndex int
	// oszFilePath is the path to the loaded .osz file.
	oszFilePath string

	// currentScrollTier controls the scroll speed of notes.
	currentScrollTier int

	// Pre-rendered images for various game elements to optimize drawing.
	trackImage            *ebiten.Image
	judgeLineImage        *ebiten.Image
	judgeLineGlowImage    *ebiten.Image
	noteSprite            *ebiten.Image
	missedNoteSprite      *ebiten.Image
	progressBarBackground *ebiten.Image
	progressBarFill       *ebiten.Image
	columnWidth           int
	keyCountInBeatmap     int
}

type NoteAnim struct {
	Obj    *osu.HitObject
	Active bool
	Hit    bool
	Missed bool
}

func NewGame(oszPath string) (*Game, error) {
	g := &Game{
		status:            StatusStopped,
		speed:             1.0,
		volume:            1.0,
		oszFilePath:       oszPath,
		currentScrollTier: scrollTierDefault,
		oszLoader:         osu.NewOszLoader("extracted"),
	}

	// Initialize audio context and player once at start
	g.initAudio()

	g.loadFont()
	if err := g.loadOsz(oszPath); err != nil {
		return nil, fmt.Errorf("failed to load .osz: %w", err)
	}

	return g, nil
}

func (g *Game) loadFont() {
	paths := []string{
		"C:\\Windows\\Fonts\\NotoSansSC-VF.ttf",
		"C:\\Windows\\Fonts\\msyh.ttc",
		"C:\\Windows\\Fonts\\arial.ttf",
	}
	var loaded bool
	for _, p := range paths {
		data, err := os.ReadFile(p)
		if err != nil {
			continue
		}
		tt, err := opentype.Parse(data)
		if err != nil {
			continue
		}
		g.fontLarge, _ = opentype.NewFace(tt, &opentype.FaceOptions{Size: 22, DPI: 72, Hinting: font.HintingFull})
		g.font, _ = opentype.NewFace(tt, &opentype.FaceOptions{Size: 16, DPI: 72, Hinting: font.HintingFull})
		g.fontSmall, _ = opentype.NewFace(tt, &opentype.FaceOptions{Size: 13, DPI: 72, Hinting: font.HintingFull})
		loaded = true
		break
	}
	if !loaded {
		fmt.Println("Warning: Could not load any system ttf fonts. UI text may not display.")
	}
}

func (g *Game) loadOsz(path string) error {
	res, err := g.oszLoader.Load(path)
	if err != nil {
		return err
	}
	g.loadResult = res
	g.loadedBeatmaps = res.Beatmaps
	if len(g.loadedBeatmaps) > 0 {
		g.selectBeatmap(0)
	}
	if res.BgImagePath != "" {
		g.loadBg(res.BgImagePath)
	}
	return nil
}

func (g *Game) selectBeatmap(idx int) {
	if idx < 0 || idx >= len(g.loadedBeatmaps) {
		return
	}

	// Stop current playback first
	g.Stop()

	g.selectedBeatmapIndex = idx
	g.beatmap = g.loadedBeatmaps[idx]

	g.notes = make([]NoteAnim, len(g.beatmap.HitObjects))
	for i := range g.beatmap.HitObjects {
		g.notes[i] = NoteAnim{Obj: &g.beatmap.HitObjects[i], Active: true}
	}

	g.preRender()

	if g.loadResult != nil {
		audioPath := g.findAudioPath()
		if audioPath != "" && g.audioPl != nil {
			if err := g.audioPl.Load(audioPath); err != nil {
				fmt.Printf("audio warn: %v\n", err)
			}
		}
	}

}

func (g *Game) preRender() {
	if g.beatmap == nil {
		return
	}

	g.keyCountInBeatmap = g.beatmap.GetKeyCount()
	g.columnWidth = playFieldWidth / g.keyCountInBeatmap

	// Track background
	g.trackImage = ebiten.NewImage(playFieldWidth, playFieldHeight)
	g.trackImage.Fill(clrTrack)

	// Column dividers
	for i := 1; i < g.keyCountInBeatmap; i++ {
		x := i * g.columnWidth
		colImg := ebiten.NewImage(1, playFieldHeight)
		colImg.Fill(clrColumn)
		op := &ebiten.DrawImageOptions{}
		op.GeoM.Translate(float64(x), 0)
		g.trackImage.DrawImage(colImg, op)
	}

	// Judge line
	g.judgeLineImage = ebiten.NewImage(playFieldWidth, 2)
	g.judgeLineImage.Fill(clrJudge)
	g.judgeLineGlowImage = ebiten.NewImage(playFieldWidth, 4)
	g.judgeLineGlowImage.Fill(clrJudgeGlow)

	// Note image
	nw := g.columnWidth - noteGap*2
	if nw < 4 {
		nw = 4
	}
	g.noteSprite = ebiten.NewImage(nw, noteHeight)
	g.noteSprite.Fill(clrNote)

	g.missedNoteSprite = ebiten.NewImage(nw, noteHeight)
	g.missedNoteSprite.Fill(clrMissed)

	// Progress bar
	g.progressBarBackground = ebiten.NewImage(260, 6)
	g.progressBarBackground.Fill(clrProgressBg)
	g.progressBarFill = ebiten.NewImage(260, 6)
	g.progressBarFill.Fill(clrProgress)
}

// loadBg loads the background image from the given path and sets up drawing options.
func (g *Game) loadBg(path string) {
	f, err := os.Open(path)
	if err != nil {
		return // Log this error instead of silently returning
	}
	defer f.Close()
	img, _, err := image.Decode(f)
	if err != nil {
		return // Log this error instead of silently returning
	}
	g.backgroundImage = ebiten.NewImageFromImage(img)

	w, h := g.backgroundImage.Bounds().Dx(), g.backgroundImage.Bounds().Dy()
	sx := float64(screenWidth) / float64(w)
	sy := float64(screenHeight) / float64(h)
	s := sx
	if sy > s {
		s = sy
	}
	g.backgroundImageOpts = &ebiten.DrawImageOptions{}
	g.backgroundImageOpts.ColorM.Scale(0.25, 0.25, 0.3, 0.35)
	g.backgroundImageOpts.GeoM.Scale(s, s)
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
		audioPath := g.loadResult.ExtractPath + "/" + g.beatmap.AudioFilename
		if _, err := os.Stat(audioPath); err == nil {
			return audioPath
		}
	}
	// Fall back to the first audio file found during extraction
	return g.loadResult.AudioPath
}

// getScrollSpeed returns the current scroll speed in px/s based on the current scroll tier.
func (g *Game) getScrollSpeed() float64 {
	return scrollTierMin + float64(g.currentScrollTier)*scrollTierStep
}

// Update updates the game state.
func (g *Game) Update() error {
	g.handleInput()
	if g.status == StatusPlaying {
		g.updateNotes()
	}
	return nil
}

func (g *Game) handleInput() {
	if inpututil.IsKeyJustPressed(ebiten.KeySpace) {
		if g.status == StatusPlaying {
			g.Pause()
		} else {
			g.Play()
		}
	}
	if inpututil.IsKeyJustPressed(ebiten.KeyEscape) {
		g.Stop()
	}
	if inpututil.IsKeyJustPressed(ebiten.KeyMinus) {
		g.SetSpeed(g.speed - 0.25)
	}
	if inpututil.IsKeyJustPressed(ebiten.KeyEqual) {
		g.SetSpeed(g.speed + 0.25)
	}
	if inpututil.IsKeyJustPressed(ebiten.Key0) {
		g.SetSpeed(1.0)
	}
	if inpututil.IsKeyJustPressed(ebiten.KeyLeft) {
		g.selectBeatmap(g.selectedBeatmapIndex - 1)
	}
	if inpututil.IsKeyJustPressed(ebiten.KeyRight) {
		g.selectBeatmap(g.selectedBeatmapIndex + 1)
	}
	if inpututil.IsKeyJustPressed(ebiten.KeyF1) {
		g.showDebugInfo = !g.showDebugInfo
	}
	if inpututil.IsKeyJustPressed(ebiten.KeyUp) {
		g.Seek(g.GetPosition() + 5)
	}
	if inpututil.IsKeyJustPressed(ebiten.KeyDown) {
		g.Seek(g.GetPosition() - 5)
	}

	// Scroll speed tier adjustment with [ and ]
	// Scroll speed tier adjustment with [ and ]
	if inpututil.IsKeyJustPressed(ebiten.KeyLeftBracket) {
		g.currentScrollTier--
		if g.currentScrollTier < 0 {
			g.currentScrollTier = 0
		}
	}
	if inpututil.IsKeyJustPressed(ebiten.KeyRightBracket) {
		maxTier := int((scrollTierMax - scrollTierMin) / scrollTierStep)
		g.currentScrollTier++
		if g.currentScrollTier > maxTier {
			g.currentScrollTier = maxTier
		}
	}
}

// updateNotes checks and updates notes states (like checking missed notes).
func (g *Game) updateNotes() {
	ct := g.GetPosition() * 1000
	for i := range g.notes {
		n := &g.notes[i]
		if !n.Active || n.Hit || n.Missed {
			continue
		}
		// Note passes the judge line -> mark as missed
		if ct >= float64(n.Obj.HitTime) {
			n.Missed = true
		}
	}
}

func (g *Game) Draw(screen *ebiten.Image) {
	screen.Fill(clrBg)

	if g.backgroundImage != nil && g.backgroundImageOpts != nil {
		screen.DrawImage(g.backgroundImage, g.backgroundImageOpts)
	}

	g.drawField(screen)
	g.drawNotes(screen)
	g.drawUI(screen)

	if g.showDebugInfo {
		g.drawDebug(screen)
	}
}

// drawField draws the playfield elements like the track and judge line.
func (g *Game) drawField(screen *ebiten.Image) {
	if g.trackImage == nil {
		return
	}
	op := &ebiten.DrawImageOptions{}
	op.GeoM.Translate(playFieldX, playFieldY)
	screen.DrawImage(g.trackImage, op)

	jop := &ebiten.DrawImageOptions{}
	jop.GeoM.Translate(playFieldX, judgeLineY)
	screen.DrawImage(g.judgeLineImage, jop)

	jgop := &ebiten.DrawImageOptions{}
	jgop.GeoM.Translate(playFieldX, judgeLineY-1)
	screen.DrawImage(g.judgeLineGlowImage, jgop)
}

// drawNotes draws the hit objects (notes and hold notes) on the screen.
func (g *Game) drawNotes(screen *ebiten.Image) {
	if g.beatmap == nil || g.noteSprite == nil {
		return
	}

	ct := g.GetPosition() * 1000
	spd := g.getScrollSpeed() * g.speed

	for _, n := range g.notes {
		if !n.Active || n.Hit || n.Missed {
			continue
		}

		td := float64(n.Obj.HitTime) - ct
		yOff := td * spd / 1000.0
		ny := judgeLineY - int(yOff)

		// Don't draw notes that have reached or passed the judge line
		if ny >= judgeLineY {
			continue
		}

		// Don't draw notes above the play field (they should appear from the top of the track)
		if ny < playFieldY {
			continue
		}

		nx := playFieldX + n.Obj.Column*g.columnWidth + noteGap

		if n.Obj.IsHold {
			op := &ebiten.DrawImageOptions{}
			op.GeoM.Translate(float64(nx), float64(ny))
			screen.DrawImage(g.noteSprite, op)

			hd := float64(n.Obj.HoldReleaseTime) - float64(n.Obj.HitTime)
			hh := int(hd * spd / 1000.0)
			if hh > 0 {
				bw := g.columnWidth - noteGap*2 - 8
				if bw < 2 {
					bw = 2
				}
				body := ebiten.NewImage(bw, hh)
				body.Fill(clrHold)
				bop := &ebiten.DrawImageOptions{}
				bop.GeoM.Translate(float64(nx+4), float64(ny+noteHeight))
				screen.DrawImage(body, bop)
			}
		} else {
			op := &ebiten.DrawImageOptions{}
			op.GeoM.Translate(float64(nx), float64(ny))
			screen.DrawImage(g.noteSprite, op)
		}
	}
}

// drawUI draws the user interface elements.
func (g *Game) drawUI(screen *ebiten.Image) {
	if g.beatmap == nil {
		return
	}

	ux := 500 // UI X offset

	title := fmt.Sprintf("%s - %s", g.beatmap.Artist, g.beatmap.Title)
	versionText := fmt.Sprintf("[%s] %dK", g.beatmap.Version, g.keyCountInBeatmap)

	if g.fontLarge != nil {
		text.Draw(screen, title, g.fontLarge, ux, 70, clrText)
	}
	if g.font != nil {
		text.Draw(screen, versionText, g.font, ux, 95, clrAccent)
	}

	if len(g.loadedBeatmaps) > 1 && g.fontSmall != nil {
		selectionText := fmt.Sprintf("< %d / %d >", g.selectedBeatmapIndex+1, len(g.loadedBeatmaps))
		text.Draw(screen, selectionText, g.fontSmall, ux, 118, clrTextDim)
	}

	// Progress bar
	progressBarX, progressBarY := ux, 140
	if g.progressBarBackground != nil {
		op := &ebiten.DrawImageOptions{}
		op.GeoM.Translate(float64(progressBarX), float64(progressBarY))
		screen.DrawImage(g.progressBarBackground, op)
	}

	currentPosition := g.GetPosition()
	totalDuration := g.GetDuration()
	if totalDuration > 0 && g.progressBarFill != nil {
		progressRatio := currentPosition / totalDuration
		if progressRatio > 0.01 {
			currentWidth := int(float64(260) * progressRatio)
			if currentWidth > 260 {
				currentWidth = 260
			}

			// Optimize: Sub-image rather than creating a new image on every frame to avoid high GC pressure.
			part := g.progressBarFill.SubImage(image.Rect(0, 0, currentWidth, 6)).(*ebiten.Image)
			op := &ebiten.DrawImageOptions{}
			op.GeoM.Translate(float64(progressBarX), float64(progressBarY))
			screen.DrawImage(part, op)
		}
	}

	if g.fontSmall != nil {
		timeText := fmt.Sprintf("%s / %s", fmtTime(currentPosition), fmtTime(totalDuration))
		text.Draw(screen, timeText, g.fontSmall, progressBarX, progressBarY+22, clrTextDim)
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
		statusClr = clrSpeed
	}
	if g.font != nil {
		text.Draw(screen, statusText, g.font, ux, 190, statusClr)
	}

	// Speed
	if g.font != nil {
		text.Draw(screen, fmt.Sprintf("Speed: %.2fx", g.speed), g.font, ux, 215, clrSpeed)
	}

	// Scroll speed
	scrollVal := g.getScrollSpeed()
	if g.fontSmall != nil {
		text.Draw(screen, fmt.Sprintf("Scroll: %.0f px/s [Tier %d]", scrollVal, g.currentScrollTier), g.fontSmall, ux, 235, clrTextDim)
	}

	// Controls information for the user.
	controlsInfo := []string{
		"Space  Play / Pause",
		"+ / -  Speed",
		"0      Reset Speed",
		"[ / ]  Scroll Speed",
		"↑ / ↓  Seek ±5s",
		"← / →  Difficulty",
		"Esc    Stop",
		"F1     Debug",
	}
	sy := screenHeight - 30 - len(controlsInfo)*18
	for i, c := range controlsInfo {
		if g.fontSmall != nil {
			text.Draw(screen, c, g.fontSmall, ux, sy+i*18, clrTextDim)
		}
	}
}

// drawDebug draws debug information on the screen if showDebugInfo is true.
func (g *Game) drawDebug(screen *ebiten.Image) {
	if g.fontSmall == nil {
		return
	}
	debugInfo := []string{
		fmt.Sprintf("FPS: %.1f", ebiten.ActualFPS()),
		fmt.Sprintf("TPS: %.1f", ebiten.ActualTPS()),
		fmt.Sprintf("Notes: %d", len(g.notes)),
		fmt.Sprintf("Pos: %.2fs", g.GetPosition()),
		fmt.Sprintf("Dur: %.2fs", g.GetDuration()),
		fmt.Sprintf("Speed: %.2f", g.speed),
		fmt.Sprintf("Scroll: %.0f (Tier %d)", g.getScrollSpeed(), g.currentScrollTier),
	}
	for i, s := range debugInfo {
		text.Draw(screen, s, g.fontSmall, 10, screenHeight-20-18*(len(debugInfo)-1-i), clrDebug)
	}
}

func (g *Game) Layout(outsideWidth, outsideHeight int) (int, int) {
	return screenWidth, screenHeight
}

// Playback methods

func (g *Game) Play() error {
	if g.audioPl == nil {
		return fmt.Errorf("no audio")
	}
	if err := g.audioPl.Play(); err != nil {
		return err
	}
	g.status = StatusPlaying
	return nil
}

func (g *Game) Pause() error {
	if g.audioPl != nil {
		g.audioPl.Pause()
	}
	g.status = StatusPaused
	return nil
}

func (g *Game) Stop() error {
	if g.audioPl != nil {
		g.audioPl.Stop()
	}
	g.status = StatusStopped
	for i := range g.notes {
		g.notes[i].Active = true
		g.notes[i].Hit = false
		g.notes[i].Missed = false
	}
	return nil
}

func (g *Game) Seek(seconds float64) error {
	return nil
}

func (g *Game) SetSpeed(rate float64) error {
	g.speed = math.Max(0.25, math.Min(3.0, rate))
	if g.audioPl != nil {
		g.audioPl.SetSpeed(g.speed)
	}
	return nil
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
	return g.status == StatusPlaying
}

func (g *Game) GetState() PlaybackState {
	return PlaybackState{
		Status:   g.status,
		Position: g.GetPosition(),
		Duration: g.GetDuration(),
		Speed:    g.speed,
	}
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

func init() {
	image.RegisterFormat("png", "png", nil, nil)
	image.RegisterFormat("jpeg", "jpeg", nil, nil)
}
