// Package skin loads osu!mania skins (a documented subset of skin.ini
// plus the skin images) and provides the built-in default skin.
//
// The rendering layer only reads visuals through the Skin interface:
// note sprites, long-note head/body/tail sprites, key sprites, lane
// colours, judgement sprites, combo digit sprites, background dimming,
// fonts, colours and sizes. When a skin does not supply an image the
// built-in default skin supplies a procedurally drawn one, so callers
// always receive a usable sprite.
package skin

import (
	"image"
	"image/color"
)

// Shape is one of the procedural note shapes of the built-in skin.
type Shape string

const (
	ShapeBar     Shape = "bar"
	ShapeCircle  Shape = "circle"
	ShapeEllipse Shape = "ellipse"
	ShapeArrow   Shape = "arrow"
)

// Shapes lists the selectable procedural shapes.
var Shapes = []Shape{ShapeBar, ShapeCircle, ShapeEllipse, ShapeArrow}

// ValidShape reports whether s names a procedural shape.
func ValidShape(s string) bool {
	for _, x := range Shapes {
		if string(x) == s {
			return true
		}
	}
	return false
}

// Sprite is an image supplied by a skin. Scale is 2 when the image was
// loaded from an @2x file, otherwise 1. The logical size is the pixel
// size divided by Scale.
type Sprite struct {
	Img   image.Image
	Scale float64
	// FromSkin is true when the image came from a skin file rather than
	// from the procedural default.
	FromSkin bool
	Name     string
}

// LogicalW and LogicalH return the sprite size in logical pixels.
func (s *Sprite) LogicalW() float64 {
	if s == nil || s.Img == nil {
		return 0
	}
	sc := s.Scale
	if sc <= 0 {
		sc = 1
	}
	return float64(s.Img.Bounds().Dx()) / sc
}

func (s *Sprite) LogicalH() float64 {
	if s == nil || s.Img == nil {
		return 0
	}
	sc := s.Scale
	if sc <= 0 {
		sc = 1
	}
	return float64(s.Img.Bounds().Dy()) / sc
}

// Lane describes one column of one key count.
type Lane struct {
	Colour       color.RGBA // lane background (ColourN)
	Light        color.RGBA // key-press light (ColourLightN)
	Note         *Sprite
	Head         *Sprite // long note head (NoteImageNL)
	Body         *Sprite // long note body (NoteImageNH)
	Tail         *Sprite // long note tail (NoteImageNT)
	Key          *Sprite // unpressed key (KeyImageN)
	KeyDown      *Sprite // pressed key (KeyImageND)
	NoteFromSkin bool
}

// Judgement names used by JudgementImage, matching judge.Judgement.String().
var JudgementNames = []string{"PERFECT", "GREAT", "GOOD", "OK", "MEH", "MISS"}

// Metrics holds sizes used by the renderer, in logical pixels.
type Metrics struct {
	NoteGap         float64 // horizontal gap between a note and the lane edge
	NoteHeight      float64 // nominal note height (visibility checks)
	LaneDivider     float64
	JudgeLineHeight float64
	JudgeGlowHeight float64
	KeyAreaHeight   float64 // height reserved for key sprites under the judgement line
	BodyWidthRatio  float64 // procedural body width relative to the note width
	JudgementAnimMs float64
	JudgementRise   float64 // scale at the start of the judgement animation
	MissFlashMs     float64
	MissFlashWidth  float64
	ComboScale      float64 // combo text size relative to the large font
	ScoreAnimMs     float64
	CardHeight      float64
	CardGap         float64
	CardRadius      float64
	BarHeight       float64 // results distribution bar height
	EdgeFlashLayers int
	PressLightBands int     // bands of the key-press light gradient
	JudgementOffset float64 // judgement display centre, px above the judgement line
	JudgementSize   float64 // judgement text size
	ComboOffset     float64 // combo display centre, px below the top of the playfield
	ComboDigitH     float64 // combo digit image height before ComboScale
	KeyLabelOffset  float64 // key label baseline, px below the judgement line
	KeyLabelSize    float64
	PlaybackFade    float64 // px past the line over which playback notes fade out
}

// Palette holds UI colours.
type Palette struct {
	Background   color.RGBA
	Track        color.RGBA
	Divider      color.RGBA
	JudgeLine    color.RGBA
	JudgeGlow    color.RGBA
	Text         color.RGBA
	TextDim      color.RGBA
	Accent       color.RGBA // pink
	Accent2      color.RGBA // cyan
	Warning      color.RGBA
	Panel        color.RGBA
	Health       color.RGBA
	HealthLow    color.RGBA
	ProgressBg   color.RGBA
	Progress     color.RGBA
	Card         color.RGBA
	CardSelected color.RGBA
	CardBorder   color.RGBA
	MissFlash    color.RGBA
	KeyLabel     color.RGBA
	Overlay      color.RGBA // pause dim overlay
	ResultsBg    color.RGBA // opaque backdrop of the results screen
	Judgement    map[string]color.RGBA
}

// Fonts carries the font files used by the renderer.
type Fonts struct {
	Sans     []byte
	SansBold []byte
	Mono     []byte
	MonoBold []byte
	// SansName and MonoName describe where the fonts came from.
	SansName string
	MonoName string
}

// Skin is the interface the rendering layer uses.
type Skin interface {
	// Name is the display name.
	Name() string
	// Warnings lists problems found while loading (missing images,
	// malformed lines, rejected paths). Never nil-panics.
	Warnings() []string
	Palette() Palette
	Metrics() Metrics
	// BackgroundDim is the multiplier applied to background image
	// brightness, 0 (black) to 1 (unchanged).
	BackgroundDim() float64
	// Lane returns column col (0-based) for the given key count.
	Lane(keys, col int) Lane
	// JudgementImage returns the sprite for a judgement name, or nil to
	// draw the judgement as text.
	JudgementImage(name string) *Sprite
	// ComboDigit returns the sprite for digit '0'-'9', or nil to draw
	// combo numbers with the font.
	ComboDigit(d byte) *Sprite
	Fonts() Fonts
	// Shape is the procedural shape used for missing note images.
	Shape() Shape
	// HasManiaSection reports whether a [Mania] section for keys exists.
	HasManiaSection(keys int) bool
}

// Options control loading.
type Options struct {
	// Shape selects the procedural fallback shape (default bar).
	Shape Shape
}
