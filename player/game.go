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

	bgImg   *ebiten.Image
	bgOpt   *ebiten.DrawImageOptions
	showDbg bool

	beatmaps []*osu.Beatmap
	selIdx   int
	oszPath  string

	// Scroll speed tier
	scrollTier int

	// Pre-rendered images
	trackImg     *ebiten.Image
	judgeImg     *ebiten.Image
	judgeGlowImg *ebiten.Image
	noteImg      *ebiten.Image
	missedImg    *ebiten.Image
	progressBg   *ebiten.Image
	progressFill *ebiten.Image
	colWidth     int
	keyCount     int
}

type NoteAnim struct {
	Obj    *osu.HitObject
	Active bool
	Hit    bool
	Missed bool
}

func NewGame(oszPath string) (*Game, error) {
	g := &Game{
		status:     StatusStopped,
		speed:      1.0,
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
		"C:\\Windows\\Fonts\\NotoSansSC-VF.ttf",
		"C:\\Windows\\Fonts\\msyh.ttc",
		"C:\\Windows\\Fonts\\arial.ttf",
	}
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
		return
	}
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

	// Stop current playback first
	g.Stop()

	g.selIdx = idx
	g.beatmap = g.beatmaps[idx]

	g.notes = make([]NoteAnim, len(g.beatmap.HitObjects))
	for i := range g.beatmap.HitObjects {
		g.notes[i] = NoteAnim{Obj: &g.beatmap.HitObjects[i], Active: true}
	}

	g.preRender()

	if g.loadResult != nil {
		g.initAudio()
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

	g.missedImg = ebiten.NewImage(nw, noteHeight)
	g.missedImg.Fill(clrMissed)

	// Progress bar
	g.progressBg = ebiten.NewImage(260, 6)
	g.progressBg.Fill(clrProgressBg)
	g.progressFill = ebiten.NewImage(260, 6)
	g.progressFill.Fill(clrProgress)
}

func (g *Game) loadBg(path string) {
	f, err := os.Open(path)
	if err != nil {
		return
	}
	defer f.Close()
	img, _, err := image.Decode(f)
	if err != nil {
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
		audioPath := g.loadResult.ExtractPath + "/" + g.beatmap.AudioFilename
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
		g.selectBeatmap(g.selIdx - 1)
	}
	if inpututil.IsKeyJustPressed(ebiten.KeyRight) {
		g.selectBeatmap(g.selIdx + 1)
	}
	if inpututil.IsKeyJustPressed(ebiten.KeyF1) {
		g.showDbg = !g.showDbg
	}
	if inpututil.IsKeyJustPressed(ebiten.KeyUp) {
		g.Seek(g.GetPosition() + 5)
	}
	if inpututil.IsKeyJustPressed(ebiten.KeyDown) {
		g.Seek(g.GetPosition() - 5)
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

func (g *Game) updateNotes() {
	ct := g.GetPosition() * 1000
	for i := range g.notes {
		n := &g.notes[i]
		if !n.Active || n.Hit || n.Missed {
			continue
		}
		// Note passes the judge line -> mark as missed
		if ct >= float64(n.Obj.Time) {
			n.Missed = true
		}
	}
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

func (g *Game) drawNotes(screen *ebiten.Image) {
	if g.beatmap == nil || g.noteImg == nil {
		return
	}

	ct := g.GetPosition() * 1000
	spd := g.getScrollSpeed() * g.speed

	for _, n := range g.notes {
		if !n.Active || n.Hit || n.Missed {
			continue
		}

		td := float64(n.Obj.Time) - ct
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

		nx := playFieldX + n.Obj.Column*g.colWidth + noteGap

		if n.Obj.IsHold {
			op := &ebiten.DrawImageOptions{}
			op.GeoM.Translate(float64(nx), float64(ny))
			screen.DrawImage(g.noteImg, op)

			hd := float64(n.Obj.HoldEndTime) - float64(n.Obj.Time)
			hh := int(hd * spd / 1000.0)
			if hh > 0 {
				bw := g.colWidth - noteGap*2 - 8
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
			screen.DrawImage(g.noteImg, op)
		}
	}
}

func (g *Game) drawUI(screen *ebiten.Image) {
	if g.beatmap == nil {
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
	if dur > 0 && g.progressFill != nil {
		p := pos / dur
		if p > 0.01 {
			cw := int(float64(260) * p)
			if cw > 260 {
				cw = 260
			}
			part := ebiten.NewImage(cw, 6)
			part.Fill(clrProgress)
			op := &ebiten.DrawImageOptions{}
			op.GeoM.Translate(float64(pbx), float64(pby))
			screen.DrawImage(part, op)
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
		text.Draw(screen, fmt.Sprintf("Scroll: %.0f px/s [Tier %d]", scrollVal, g.scrollTier), g.fontSmall, ux, 235, clrTextDim)
	}

	// Controls
	ctrls := []string{
		"Space  Play / Pause",
		"+ / -  Speed",
		"0      Reset Speed",
		"[ / ]  Scroll Speed",
		"↑ / ↓  Seek ±5s",
		"← / →  Difficulty",
		"Esc    Stop",
		"F1     Debug",
	}
	sy := screenHeight - 30 - len(ctrls)*18
	for i, c := range ctrls {
		if g.fontSmall != nil {
			text.Draw(screen, c, g.fontSmall, ux, sy+i*18, clrTextDim)
		}
	}
}

func (g *Game) drawDebug(screen *ebiten.Image) {
	if g.fontSmall == nil {
		return
	}
	info := []string{
		fmt.Sprintf("FPS: %.1f", ebiten.ActualFPS()),
		fmt.Sprintf("TPS: %.1f", ebiten.ActualTPS()),
		fmt.Sprintf("Notes: %d", len(g.notes)),
		fmt.Sprintf("Pos: %.2fs", g.GetPosition()),
		fmt.Sprintf("Dur: %.2fs", g.GetDuration()),
		fmt.Sprintf("Speed: %.2f", g.speed),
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
