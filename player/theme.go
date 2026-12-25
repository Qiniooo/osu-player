package player

import (
	"image"
	"image/color"
	"log"
	"math"
	"os"
	"sync"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/text"
	"github.com/hajimehoshi/ebiten/v2/vector"
	"golang.org/x/image/font"
	"golang.org/x/image/font/opentype"

	"osu-player/settings"
	"osu-player/skin"
)

// theme is the process-wide visual system shared by playback mode, game
// mode and the WASM build. All colours, sizes, sprites and fonts come
// from the active skin.
type theme struct {
	mu      sync.Mutex
	skin    skin.Skin
	name    string
	shape   skin.Shape
	dir     string
	sprites map[*skin.Sprite]*ebiten.Image
	faces   map[faceKey]font.Face
	parsed  map[string]*opentype.Font
	solid   *ebiten.Image
	gen     int
}

type faceKey struct {
	kind string
	size float64
}

var (
	themeOnce sync.Once
	themeInst *theme
)

func currentTheme() *theme {
	themeOnce.Do(func() {
		themeInst = &theme{
			dir:     skin.SkinsDir(),
			sprites: map[*skin.Sprite]*ebiten.Image{},
			faces:   map[faceKey]font.Face{},
			parsed:  map[string]*opentype.Font{},
		}
		themeInst.solid = ebiten.NewImage(3, 3)
		themeInst.solid.Fill(color.White)
		themeInst.apply("default", skin.ShapeBar)
	})
	return themeInst
}

func (t *theme) apply(name string, shape skin.Shape) {
	if !skin.ValidShape(string(shape)) {
		shape = skin.ShapeBar
	}
	_, warns := skin.List(t.dir)
	for _, w := range warns {
		log.Printf("skins: %s", w)
	}
	s := skin.Load(t.dir, name, skin.Options{Shape: shape})
	for _, w := range s.Warnings() {
		log.Printf("skin %s: %s", name, w)
	}
	t.skin = s
	t.name = name
	if t.name == "" {
		t.name = skin.DefaultName
	}
	t.shape = shape
	t.sprites = map[*skin.Sprite]*ebiten.Image{}
	t.faces = map[faceKey]font.Face{}
	t.parsed = map[string]*opentype.Font{}
	t.gen++
	log.Printf("skin: using %q (shape %s, dir %s)", t.name, shape, t.dir)
}

// ApplySettings switches the skin and procedural shape without restart.
func ApplySkinSettings(cfg *settings.Settings) {
	t := currentTheme()
	name := cfg.Skin
	shape := skin.Shape(cfg.NoteShape)
	if env := os.Getenv("OSU_PLAYER_SKIN"); env != "" {
		name = env
	}
	if env := os.Getenv("OSU_PLAYER_NOTE_SHAPE"); env != "" {
		shape = skin.Shape(env)
	}
	if t.skin != nil && name == t.name && shape == t.shape {
		return
	}
	t.apply(name, shape)
}

func (t *theme) sk() skin.Skin {
	if t.skin == nil {
		t.apply("default", skin.ShapeBar)
	}
	return t.skin
}

func (t *theme) pal() skin.Palette { return t.sk().Palette() }
func (t *theme) met() skin.Metrics { return t.sk().Metrics() }

func (t *theme) img(s *skin.Sprite) *ebiten.Image {
	if s == nil || s.Img == nil {
		return nil
	}
	if im, ok := t.sprites[s]; ok {
		return im
	}
	im := ebiten.NewImageFromImage(s.Img)
	t.sprites[s] = im
	return im
}

func parseFont(data []byte) *opentype.Font {
	if len(data) == 0 {
		return nil
	}
	if f, err := opentype.Parse(data); err == nil {
		return f
	}
	if c, err := opentype.ParseCollection(data); err == nil && c.NumFonts() > 0 {
		f, err := c.Font(0)
		if err == nil {
			return f
		}
	}
	return nil
}

// face returns a font face. kind: "sans", "sansBold", "mono", "monoBold".
func (t *theme) face(kind string, size float64) font.Face {
	size = math.Round(size*2) / 2
	if size < 6 {
		size = 6
	}
	k := faceKey{kind, size}
	if f, ok := t.faces[k]; ok {
		return f
	}
	fs := t.sk().Fonts()
	var data []byte
	switch kind {
	case "sansBold":
		data = fs.SansBold
	case "mono":
		data = fs.Mono
	case "monoBold":
		data = fs.MonoBold
	default:
		data = fs.Sans
	}
	tt, ok := t.parsed[kind]
	if !ok {
		tt = parseFont(data)
		if tt == nil {
			d := skin.DefaultFonts()
			tt = parseFont(d.Sans)
		}
		t.parsed[kind] = tt
	}
	var f font.Face
	if tt != nil {
		f, _ = opentype.NewFace(tt, &opentype.FaceOptions{Size: size, DPI: 72, Hinting: font.HintingFull})
	}
	t.faces[k] = f
	return f
}

func alpha(c color.RGBA, a float64) color.RGBA {
	if a < 0 {
		a = 0
	}
	if a > 1 {
		a = 1
	}
	c.A = uint8(math.Round(float64(c.A) * a))
	return c
}

func (t *theme) rect(dst *ebiten.Image, c color.RGBA, x, y, w, h float64) {
	if w <= 0 || h <= 0 || c.A == 0 {
		return
	}
	vector.DrawFilledRect(dst, float32(x), float32(y), float32(w), float32(h), c, false)
}

func (t *theme) roundRect(dst *ebiten.Image, c color.RGBA, x, y, w, h, r float64) {
	if w <= 0 || h <= 0 || c.A == 0 {
		return
	}
	if r > w/2 {
		r = w / 2
	}
	if r > h/2 {
		r = h / 2
	}
	if r <= 0 {
		t.rect(dst, c, x, y, w, h)
		return
	}
	var p vector.Path
	fx, fy, fw, fh, fr := float32(x), float32(y), float32(w), float32(h), float32(r)
	p.MoveTo(fx+fr, fy)
	p.LineTo(fx+fw-fr, fy)
	p.ArcTo(fx+fw, fy, fx+fw, fy+fr, fr)
	p.LineTo(fx+fw, fy+fh-fr)
	p.ArcTo(fx+fw, fy+fh, fx+fw-fr, fy+fh, fr)
	p.LineTo(fx+fr, fy+fh)
	p.ArcTo(fx, fy+fh, fx, fy+fh-fr, fr)
	p.LineTo(fx, fy+fr)
	p.ArcTo(fx, fy, fx+fr, fy, fr)
	p.Close()
	vs, is := p.AppendVerticesAndIndicesForFilling(nil, nil)
	for i := range vs {
		vs[i].SrcX = 1
		vs[i].SrcY = 1
		vs[i].ColorR = float32(c.R) / 255
		vs[i].ColorG = float32(c.G) / 255
		vs[i].ColorB = float32(c.B) / 255
		vs[i].ColorA = float32(c.A) / 255
	}
	dst.DrawTriangles(vs, is, t.solid, &ebiten.DrawTrianglesOptions{AntiAlias: true})
}

func (t *theme) str(dst *ebiten.Image, s string, f font.Face, x, y int, c color.Color) {
	if f == nil || s == "" {
		return
	}
	text.Draw(dst, s, f, x, y, c)
}

func textW(f font.Face, s string) int {
	if f == nil {
		return 0
	}
	return text.BoundString(f, s).Dx()
}

func (t *theme) center(dst *ebiten.Image, s string, f font.Face, cx, y int, c color.Color) {
	t.str(dst, s, f, cx-textW(f, s)/2, y, c)
}

// drawSpriteScaled draws a sprite centred at (cx, cy) with uniform scale.
func (t *theme) drawSprite(dst *ebiten.Image, s *skin.Sprite, cx, cy, scale, a float64) (w, h float64) {
	im := t.img(s)
	if im == nil {
		return 0, 0
	}
	sc := s.Scale
	if sc <= 0 {
		sc = 1
	}
	total := scale / sc
	w = float64(im.Bounds().Dx()) * total
	h = float64(im.Bounds().Dy()) * total
	op := &ebiten.DrawImageOptions{}
	op.GeoM.Scale(total, total)
	op.GeoM.Translate(cx-w/2, cy-h/2)
	if a < 1 {
		op.ColorScale.ScaleAlpha(float32(a))
	}
	op.Filter = ebiten.FilterLinear
	dst.DrawImage(im, op)
	return w, h
}

// noteScale returns the uniform scale that fits a sprite to width w.
func noteScale(s *skin.Sprite, w float64) float64 {
	lw := s.LogicalW()
	if lw <= 0 {
		return 1
	}
	return w / lw
}

// drawNote draws a note sprite anchored by its centre on (cx, y).
// Width is fitted to w, aspect ratio is preserved, no rotation.
func (t *theme) drawNote(dst *ebiten.Image, s *skin.Sprite, cx, y, w float64) float64 {
	if s == nil {
		return 0
	}
	_, h := t.drawSprite(dst, s, cx, y, noteScale(s, w), 1)
	return h
}

// drawBody draws a long-note body between yTop and yBottom, centred at
// cx. Skin bodies are tiled vertically (no stretching of the texture
// along the scroll direction beyond whole tiles; the last tile is
// clipped). Procedural bodies are stretched, which does not deform a
// plain strip.
func (t *theme) drawBody(dst *ebiten.Image, s *skin.Sprite, cx, yTop, yBottom, w float64) {
	im := t.img(s)
	if im == nil || yBottom <= yTop {
		return
	}
	scale := noteScale(s, w)
	sc := s.Scale
	if sc <= 0 {
		sc = 1
	}
	total := scale / sc
	bw := float64(im.Bounds().Dx()) * total
	bh := float64(im.Bounds().Dy()) * total
	if !s.FromSkin || bh <= 0 {
		op := &ebiten.DrawImageOptions{}
		op.GeoM.Scale(total, (yBottom-yTop)/float64(im.Bounds().Dy()))
		op.GeoM.Translate(cx-bw/2, yTop)
		dst.DrawImage(im, op)
		return
	}
	// Tile from the bottom (head side) upward, clipping to the body range.
	clip := dst.SubImage(image.Rect(int(cx-bw/2)-2, int(math.Floor(yTop)), int(cx+bw/2)+3, int(math.Ceil(yBottom)))).(*ebiten.Image)
	for y := yBottom - bh; y+bh > yTop; y -= bh {
		op := &ebiten.DrawImageOptions{}
		op.GeoM.Scale(total, total)
		op.GeoM.Translate(cx-bw/2, y)
		op.Filter = ebiten.FilterLinear
		clip.DrawImage(im, op)
		if bh < 1 {
			break
		}
	}
}

// drawBackground draws a darkened cover-scaled background image.
func (t *theme) drawBackground(dst *ebiten.Image, bg *ebiten.Image) {
	if bg == nil {
		return
	}
	w, h := bg.Bounds().Dx(), bg.Bounds().Dy()
	if w == 0 || h == 0 {
		return
	}
	s := math.Max(float64(screenWidth)/float64(w), float64(screenHeight)/float64(h))
	op := &ebiten.DrawImageOptions{}
	op.GeoM.Scale(s, s)
	op.GeoM.Translate((float64(screenWidth)-float64(w)*s)/2, (float64(screenHeight)-float64(h)*s)/2)
	d := t.sk().BackgroundDim()
	op.ColorScale.Scale(float32(d), float32(d), float32(d), 1)
	dst.DrawImage(bg, op)
}

// drawMissFlash draws red flashes along the screen edges.
func (t *theme) drawMissFlash(dst *ebiten.Image, strength float64) {
	if strength <= 0 {
		return
	}
	m := t.met()
	c := t.pal().MissFlash
	layers := m.EdgeFlashLayers
	if layers < 1 {
		layers = 1
	}
	lw := m.MissFlashWidth / float64(layers)
	for i := 0; i < layers; i++ {
		a := strength * (1 - float64(i)/float64(layers)) * 0.85
		cc := alpha(c, a)
		off := float64(i) * lw
		t.rect(dst, cc, 0, off, screenWidth, lw)
		t.rect(dst, cc, 0, screenHeight-off-lw, screenWidth, lw)
		t.rect(dst, cc, off, 0, lw, screenHeight)
		t.rect(dst, cc, screenWidth-off-lw, 0, lw, screenHeight)
	}
}

// IdlePalette returns the active skin palette, for screens drawn outside
// this package (the WASM drop screen shown before a chart is loaded).
func IdlePalette() skin.Palette {
	return currentTheme().pal()
}
