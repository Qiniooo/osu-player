package player

import (
	"image"
	"math"

	"github.com/hajimehoshi/ebiten/v2"

	"osu-player/skin"
)

// fieldNote is one object to draw on the playfield.
type fieldNote struct {
	Column   int
	HeadY    float64 // centre Y of the head at its time
	TailY    float64 // centre Y of the tail (holds)
	Hold     bool
	HeadDone bool
	TailDone bool
	Holding  bool
	Skip     bool
}

// drawStage draws lanes, key-press lights, key receptors and the
// judgement line using the active skin.
func drawStage(dst *ebiten.Image, keys int, colW int, down []bool) {
	t := currentTheme()
	p, m := t.pal(), t.met()
	for col := 0; col < keys; col++ {
		ln := t.sk().Lane(keys, col)
		x := float64(playFieldX + col*colW)
		t.rect(dst, ln.Colour, x, playFieldY, float64(colW), playFieldHeight)
		pressed := col < len(down) && down[col]
		if pressed {
			// Key-press light: stacked bands fading upward from the judgement line.
			bands := m.PressLightBands
			if bands < 1 {
				bands = 1
			}
			h := float64(judgeLineY-playFieldY) / float64(bands)
			for i := 0; i < bands; i++ {
				a := 0.75 * math.Pow(float64(i+1)/float64(bands), 1.6)
				t.rect(dst, alpha(ln.Light, a), x, float64(judgeLineY)-float64(bands-i)*h, float64(colW), h+0.5)
			}
		}
		// Key receptor under the judgement line.
		key := ln.Key
		if pressed && ln.KeyDown != nil {
			key = ln.KeyDown
		}
		if key != nil {
			kw := float64(colW) - 2*m.NoteGap
			sc := noteScale(key, kw)
			kh := key.LogicalH() * sc
			area := m.KeyAreaHeight
			if kh > area {
				sc *= area / kh
				kh = area
			}
			bottom := float64(playFieldY + playFieldHeight)
			t.drawSprite(dst, key, x+float64(colW)/2, bottom-area/2, sc, 1)
		}
	}
	for i := 1; i < keys; i++ {
		x := float64(playFieldX + i*colW)
		t.rect(dst, p.Divider, x-m.LaneDivider/2, playFieldY, m.LaneDivider, playFieldHeight)
	}
	t.rect(dst, p.JudgeGlow, playFieldX, float64(judgeLineY)-m.JudgeGlowHeight/2, playFieldWidth, m.JudgeGlowHeight)
	t.rect(dst, p.JudgeLine, playFieldX, float64(judgeLineY)-m.JudgeLineHeight/2, playFieldWidth, m.JudgeLineHeight)
}

// clipAboveJudge returns a sub-image that only covers rows up to and
// including the judgement line, so nothing in the note layer can be
// drawn below the judgement line.
func clipAboveJudge(dst *ebiten.Image) *ebiten.Image {
	b := dst.Bounds()
	r := image.Rect(b.Min.X, b.Min.Y, b.Max.X, judgeLineY+1)
	sub, ok := dst.SubImage(r).(*ebiten.Image)
	if !ok {
		return dst
	}
	return sub
}

// drawFieldNotes draws notes, long-note bodies, heads and tails.
// The judgement anchor is the note centre: a note is on time when its
// centre is on the judgement line. HeadY/TailY are centre positions.
// The note layer is clipped at the judgement line.
//
// playback=true: after the centre passes the line the note fades out
// and is removed. playback=false (game mode): a note is removed as soon
// as it is judged or missed (HeadDone), and a finished long note
// (TailDone) is removed.
func drawFieldNotes(dst *ebiten.Image, keys, colW int, notes []fieldNote, playback bool) {
	t := currentTheme()
	m := t.met()
	nw := float64(colW) - 2*m.NoteGap
	if nw < 4 {
		nw = 4
	}
	top := float64(playFieldY)
	line := float64(judgeLineY)
	layer := clipAboveJudge(dst)
	fadeDist := m.PlaybackFade
	if fadeDist <= 0 {
		fadeDist = 1
	}
	visible := func(y, h float64) bool { return y+h/2 > top && y-h/2 <= line }
	fade := func(center float64) float64 {
		if center <= line {
			return 1
		}
		if !playback {
			return 0
		}
		a := 1 - (center-line)/fadeDist
		if a < 0 {
			return 0
		}
		return a
	}
	spriteH := func(s *skin.Sprite) float64 {
		if s == nil {
			return 0
		}
		return s.LogicalH() * noteScale(s, nw)
	}
	for _, n := range notes {
		if n.Skip || n.Column < 0 || n.Column >= keys {
			continue
		}
		ln := t.sk().Lane(keys, n.Column)
		cx := float64(playFieldX+n.Column*colW) + float64(colW)/2
		if n.Hold {
			if n.TailDone {
				continue
			}
			headY := n.HeadY
			if n.Holding && headY > line {
				headY = line
			}
			// Body runs between the tail centre and the head centre,
			// clipped at the judgement line.
			bodyTop, bodyBot := n.TailY, headY
			if bodyBot > line {
				bodyBot = line
			}
			if bodyBot > bodyTop && ln.Body != nil {
				bw := nw
				if !ln.Body.FromSkin {
					bw = nw * m.BodyWidthRatio
				}
				if bodyTop < top {
					bodyTop = top
				}
				t.drawBody(layer, ln.Body, cx, bodyTop, bodyBot, bw)
			}
			if ln.Tail != nil {
				a := fade(n.TailY)
				if a > 0 && visible(n.TailY, spriteH(ln.Tail)) {
					t.drawSprite(layer, ln.Tail, cx, n.TailY, noteScale(ln.Tail, nw), a)
				}
			}
			if !n.Holding && !(n.HeadDone && !playback) && ln.Head != nil {
				a := fade(n.HeadY)
				if a > 0 && visible(n.HeadY, spriteH(ln.Head)) {
					t.drawSprite(layer, ln.Head, cx, n.HeadY, noteScale(ln.Head, nw), a)
				}
			}
			continue
		}
		if ln.Note == nil {
			continue
		}
		if n.HeadDone && !playback {
			continue
		}
		a := fade(n.HeadY)
		if a <= 0 {
			continue
		}
		if visible(n.HeadY, spriteH(ln.Note)) {
			t.drawSprite(layer, ln.Note, cx, n.HeadY, noteScale(ln.Note, nw), a)
		}
	}
}

// drawJudgement draws the judgement with a scale-in and fade-out animation.
// age is milliseconds since the judgement.
func drawJudgement(dst *ebiten.Image, name string, age float64, extra bool) {
	t := currentTheme()
	m := t.met()
	if age < 0 || age > m.JudgementAnimMs {
		return
	}
	prog := age / m.JudgementAnimMs
	scale := 1.0
	if prog < 0.25 {
		scale = m.JudgementRise - (m.JudgementRise-1)*(prog/0.25)
	}
	a := 1.0
	if prog > 0.55 {
		a = 1 - (prog-0.55)/0.45
	}
	cx := float64(playFieldX + playFieldWidth/2)
	cy := float64(judgeLineY) - m.JudgementOffset
	if img := t.sk().JudgementImage(name); img != nil {
		t.drawSprite(dst, img, cx, cy, scale, a)
		return
	}
	label := name
	if extra {
		label = "MISS (extra press)"
	}
	base := m.JudgementSize
	f := t.face("sansBold", base*scale)
	c := alpha(t.pal().Judgement[name], a)
	t.center(dst, label, f, int(cx), int(cy)+int(base*scale/3), c)
}

// drawCombo draws the combo number enlarged and centred on the playfield.
func drawCombo(dst *ebiten.Image, combo int) {
	if combo < 2 {
		return
	}
	t := currentTheme()
	m := t.met()
	s := itoa(combo)
	cx := float64(playFieldX + playFieldWidth/2)
	cy := float64(playFieldY) + m.ComboOffset
	var sprites []*skin.Sprite
	total, maxH := 0.0, 0.0
	useImg := true
	for i := 0; i < len(s); i++ {
		sp := t.sk().ComboDigit(s[i])
		if sp == nil {
			useImg = false
			break
		}
		sprites = append(sprites, sp)
		total += sp.LogicalW()
		if sp.LogicalH() > maxH {
			maxH = sp.LogicalH()
		}
	}
	if useImg && len(sprites) > 0 && maxH > 0 {
		sc := m.ComboDigitH * m.ComboScale / maxH
		x := cx - total*sc/2
		for _, sp := range sprites {
			w := sp.LogicalW() * sc
			t.drawSprite(dst, sp, x+w/2, cy, sc, 0.95)
			x += w
		}
		return
	}
	f := t.face("monoBold", m.ComboDigitH*m.ComboScale)
	t.center(dst, s, f, int(cx), int(cy)+int(m.ComboDigitH*m.ComboScale/3), alpha(t.pal().Text, 0.92))
}
