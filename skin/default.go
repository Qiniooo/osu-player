package skin

import (
	"image/color"
	"sync"

	"golang.org/x/image/font/gofont/gobold"
	"golang.org/x/image/font/gofont/gomono"
	"golang.org/x/image/font/gofont/gomonobold"
	"golang.org/x/image/font/gofont/goregular"
)

// DefaultName is the name of the built-in skin in the skin list.
const DefaultName = "default"

// DefaultPalette is the built-in dark blue palette with pink and cyan accents.
func DefaultPalette() Palette {
	return Palette{
		Background:   rgba(0x0a, 0x12, 0x2a, 0xff),
		Track:        rgba(0x0f, 0x1b, 0x3d, 0xff),
		Divider:      rgba(0x2b, 0x3f, 0x73, 0x88),
		JudgeLine:    rgba(0x3e, 0xe0, 0xd0, 0xff),
		JudgeGlow:    rgba(0x3e, 0xe0, 0xd0, 0x30),
		Text:         rgba(0xee, 0xf3, 0xff, 0xff),
		TextDim:      rgba(0x8e, 0xa0, 0xc8, 0xff),
		Accent:       rgba(0xff, 0x5f, 0xa2, 0xff),
		Accent2:      rgba(0x3e, 0xe0, 0xd0, 0xff),
		Warning:      rgba(0xff, 0xd1, 0x66, 0xff),
		Panel:        rgba(0x0c, 0x15, 0x30, 0xf0),
		Health:       rgba(0x3e, 0xe0, 0xd0, 0xff),
		HealthLow:    rgba(0xff, 0x4d, 0x6d, 0xff),
		ProgressBg:   rgba(0x1c, 0x2a, 0x52, 0xff),
		Progress:     rgba(0xff, 0x5f, 0xa2, 0xff),
		Card:         rgba(0x12, 0x1f, 0x45, 0xe6),
		CardSelected: rgba(0x1d, 0x2f, 0x66, 0xf2),
		CardBorder:   rgba(0xff, 0x5f, 0xa2, 0xff),
		MissFlash:    rgba(0xff, 0x2a, 0x3c, 0xff),
		KeyLabel:     rgba(0xee, 0xf3, 0xff, 0xff),
		Overlay:      rgba(0x06, 0x0b, 0x1c, 0xd8),
		ResultsBg:    rgba(0x0a, 0x12, 0x2a, 0xff),
		Judgement: map[string]color.RGBA{
			"PERFECT": rgba(0x7d, 0xf9, 0xff, 0xff),
			"GREAT":   rgba(0xff, 0xd1, 0x66, 0xff),
			"GOOD":    rgba(0x9b, 0xe7, 0x8b, 0xff),
			"OK":      rgba(0x6c, 0xb6, 0xff, 0xff),
			"MEH":     rgba(0xb0, 0xb0, 0xc0, 0xff),
			"MISS":    rgba(0xff, 0x4d, 0x6d, 0xff),
		},
	}
}

// DefaultMetrics returns the built-in sizes.
func DefaultMetrics() Metrics {
	return Metrics{
		NoteGap:         4,
		NoteHeight:      18,
		LaneDivider:     1,
		JudgeLineHeight: 3,
		JudgeGlowHeight: 9,
		KeyAreaHeight:   34,
		BodyWidthRatio:  0.7,
		JudgementAnimMs: 520,
		JudgementRise:   1.45,
		MissFlashMs:     380,
		MissFlashWidth:  26,
		ComboScale:      1.9,
		ScoreAnimMs:     1200,
		CardHeight:      64,
		CardGap:         10,
		CardRadius:      10,
		BarHeight:       14,
		EdgeFlashLayers: 6,
		PressLightBands: 12,
		JudgementOffset: 130,
		JudgementSize:   30,
		ComboOffset:     190,
		ComboDigitH:     26,
		KeyLabelOffset:  22,
		KeyLabelSize:    13,
		PlaybackFade:    36,
	}
}

// DefaultFonts returns the embedded Go fonts: Go (sans-serif) and Go Mono.
func DefaultFonts() Fonts {
	return Fonts{
		Sans: goregular.TTF, SansBold: gobold.TTF,
		Mono: gomono.TTF, MonoBold: gomonobold.TTF,
		SansName: "Go Regular / Go Bold (embedded)", MonoName: "Go Mono / Go Mono Bold (embedded)",
	}
}

// noteColour returns the procedural note colour for a column: pink and
// cyan alternate, with the middle column of odd key counts in cyan.
func noteColour(keys, col int) color.RGBA {
	p := DefaultPalette()
	if keys%2 == 1 && col == keys/2 {
		return p.Accent2
	}
	if col < keys/2 {
		if col%2 == 0 {
			return p.Accent
		}
		return p.Accent2
	}
	// mirror
	m := keys - 1 - col
	if m%2 == 0 {
		return p.Accent
	}
	return p.Accent2
}

type procKey struct {
	shape     Shape
	keys, col int
	kind      string
}

// Builtin is the built-in default skin. It draws every element
// procedurally in the selected shape.
type Builtin struct {
	shape Shape
	mu    sync.Mutex
	cache map[procKey]*Sprite
}

// NewBuiltin returns the built-in skin with the given procedural shape.
func NewBuiltin(shape Shape) *Builtin {
	if !ValidShape(string(shape)) {
		shape = ShapeBar
	}
	return &Builtin{shape: shape, cache: map[procKey]*Sprite{}}
}

func (b *Builtin) Name() string                  { return DefaultName }
func (b *Builtin) Warnings() []string            { return nil }
func (b *Builtin) Palette() Palette              { return DefaultPalette() }
func (b *Builtin) Metrics() Metrics              { return DefaultMetrics() }
func (b *Builtin) BackgroundDim() float64        { return 0.28 }
func (b *Builtin) Fonts() Fonts                  { return DefaultFonts() }
func (b *Builtin) Shape() Shape                  { return b.shape }
func (b *Builtin) HasManiaSection(int) bool      { return false }
func (b *Builtin) JudgementImage(string) *Sprite { return nil }
func (b *Builtin) ComboDigit(byte) *Sprite       { return nil }

func (b *Builtin) sprite(keys, col int, kind string) *Sprite {
	b.mu.Lock()
	defer b.mu.Unlock()
	k := procKey{b.shape, keys, col, kind}
	if s, ok := b.cache[k]; ok {
		return s
	}
	base := noteColour(keys, col)
	const w = 120 // logical width 60 at 2x
	var img *Sprite
	switch kind {
	case "note":
		h := 40
		if b.shape == ShapeCircle {
			h = w
		} else if b.shape == ShapeEllipse || b.shape == ShapeArrow {
			h = 64
		}
		img = &Sprite{Img: renderShape(b.shape, w, h, base), Scale: procScale, Name: "default-" + string(b.shape)}
	case "head":
		h := 40
		if b.shape == ShapeCircle {
			h = w
		} else if b.shape == ShapeEllipse || b.shape == ShapeArrow {
			h = 64
		}
		img = &Sprite{Img: renderCap(b.shape, w, h, lighten(base, 0.1), false), Scale: procScale, Name: "default-head"}
	case "tail":
		h := 40
		if b.shape == ShapeCircle {
			h = w
		} else if b.shape == ShapeEllipse || b.shape == ShapeArrow {
			h = 64
		}
		img = &Sprite{Img: renderCap(b.shape, w, h, base, true), Scale: procScale, Name: "default-tail"}
	case "body":
		img = &Sprite{Img: renderBody(int(w*7/10), 32, base), Scale: procScale, Name: "default-body"}
	case "key":
		img = &Sprite{Img: renderKey(w, 60, base, false), Scale: procScale, Name: "default-key"}
	case "keydown":
		img = &Sprite{Img: renderKey(w, 60, base, true), Scale: procScale, Name: "default-keyD"}
	}
	b.cache[k] = img
	return img
}

func (b *Builtin) Lane(keys, col int) Lane {
	if keys < 1 {
		keys = 1
	}
	if col < 0 || col >= keys {
		col = 0
	}
	base := noteColour(keys, col)
	bg := rgba(0x0f, 0x1b, 0x3d, 0xff)
	if col%2 == 1 {
		bg = rgba(0x13, 0x21, 0x4a, 0xff)
	}
	return Lane{
		Colour:  bg,
		Light:   withAlpha(base, 0.55),
		Note:    b.sprite(keys, col, "note"),
		Head:    b.sprite(keys, col, "head"),
		Body:    b.sprite(keys, col, "body"),
		Tail:    b.sprite(keys, col, "tail"),
		Key:     b.sprite(keys, col, "key"),
		KeyDown: b.sprite(keys, col, "keydown"),
	}
}
