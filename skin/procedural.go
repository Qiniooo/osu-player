package skin

import (
	"image"
	"image/color"
	"math"
)

// Procedural sprite resolution. Sprites are generated at 2x so they stay
// smooth when scaled.
const procScale = 2.0

func rgba(r, g, b, a uint8) color.RGBA { return color.RGBA{r, g, b, a} }

func mix(a, b color.RGBA, t float64) color.RGBA {
	l := func(x, y uint8) uint8 { return uint8(math.Round(float64(x) + (float64(y)-float64(x))*t)) }
	return color.RGBA{l(a.R, b.R), l(a.G, b.G), l(a.B, b.B), l(a.A, b.A)}
}

func withAlpha(c color.RGBA, a float64) color.RGBA {
	c.A = uint8(math.Round(float64(c.A) * a))
	return c
}

func lighten(c color.RGBA, t float64) color.RGBA { return mix(c, color.RGBA{255, 255, 255, c.A}, t) }
func darken(c color.RGBA, t float64) color.RGBA  { return mix(c, color.RGBA{0, 0, 0, c.A}, t) }

// coverage returns 0..1 anti-aliased coverage of pixel (x,y) for a signed
// distance function evaluated at the pixel centre.
func coverage(d float64) float64 {
	v := 0.5 - d
	if v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}

func sdRoundRect(px, py, x0, y0, x1, y1, r float64) float64 {
	cx, cy := (x0+x1)/2, (y0+y1)/2
	hx, hy := (x1-x0)/2, (y1-y0)/2
	if r > hx {
		r = hx
	}
	if r > hy {
		r = hy
	}
	qx := math.Abs(px-cx) - (hx - r)
	qy := math.Abs(py-cy) - (hy - r)
	ox, oy := math.Max(qx, 0), math.Max(qy, 0)
	return math.Hypot(ox, oy) + math.Min(math.Max(qx, qy), 0) - r
}

func sdEllipse(px, py, cx, cy, rx, ry float64) float64 {
	// Approximate signed distance to an ellipse boundary.
	nx, ny := (px-cx)/rx, (py-cy)/ry
	k := math.Hypot(nx, ny)
	if k == 0 {
		return -math.Min(rx, ry)
	}
	return (k - 1) * math.Min(rx, ry)
}

// pointInPoly ray casting.
func pointInPoly(px, py float64, pts [][2]float64) bool {
	in := false
	for i, j := 0, len(pts)-1; i < len(pts); j, i = i, i+1 {
		xi, yi := pts[i][0], pts[i][1]
		xj, yj := pts[j][0], pts[j][1]
		if (yi > py) != (yj > py) && px < (xj-xi)*(py-yi)/(yj-yi)+xi {
			in = !in
		}
	}
	return in
}

func sdSegment(px, py, ax, ay, bx, by float64) float64 {
	dx, dy := bx-ax, by-ay
	t := ((px-ax)*dx + (py-ay)*dy) / (dx*dx + dy*dy)
	if t < 0 {
		t = 0
	} else if t > 1 {
		t = 1
	}
	return math.Hypot(px-(ax+t*dx), py-(ay+t*dy))
}

func sdPoly(px, py float64, pts [][2]float64) float64 {
	d := math.Inf(1)
	for i := range pts {
		j := (i + 1) % len(pts)
		d = math.Min(d, sdSegment(px, py, pts[i][0], pts[i][1], pts[j][0], pts[j][1]))
	}
	if pointInPoly(px, py, pts) {
		return -d
	}
	return d
}

// arrowPoly returns a downward pointing arrow/chevron polygon inside
// w x h (procedural default points toward the judgement line below).
func arrowPoly(w, h, inset float64) [][2]float64 {
	x0, y0, x1, y1 := inset, inset, w-inset, h-inset
	hh := y1 - y0
	return [][2]float64{
		{x0, y0},
		{(x0 + x1) / 2, y0 + hh*0.45},
		{x1, y0},
		{x1, y0 + hh*0.55},
		{(x0 + x1) / 2, y1},
		{x0, y0 + hh*0.55},
	}
}

// shapeDist returns the signed distance of the note shape.
func shapeDist(shape Shape, px, py, w, h, inset float64) float64 {
	switch shape {
	case ShapeCircle:
		r := math.Min(w, h)/2 - inset
		return math.Hypot(px-w/2, py-h/2) - r
	case ShapeEllipse:
		return sdEllipse(px, py, w/2, h/2, w/2-inset, h/2-inset)
	case ShapeArrow:
		return sdPoly(px, py, arrowPoly(w, h, inset))
	default:
		r := (h - 2*inset) * 0.38
		return sdRoundRect(px, py, inset, inset, w-inset, h-inset, r)
	}
}

func blend(dst *image.RGBA, x, y int, c color.RGBA, cov float64) {
	if cov <= 0 {
		return
	}
	if cov > 1 {
		cov = 1
	}
	sa := float64(c.A) / 255 * cov
	o := dst.PixOffset(x, y)
	da := float64(dst.Pix[o+3]) / 255
	outA := sa + da*(1-sa)
	if outA <= 0 {
		return
	}
	// Pix is premultiplied.
	for i, sc := range []uint8{c.R, c.G, c.B} {
		dv := float64(dst.Pix[o+i]) / 255
		v := float64(sc)/255*sa + dv*(1-sa)
		dst.Pix[o+i] = uint8(math.Round(v * 255))
	}
	dst.Pix[o+3] = uint8(math.Round(outA * 255))
}

// renderShape draws a filled shape with a top highlight and a darker rim.
func renderShape(shape Shape, w, h int, base color.RGBA) *image.RGBA {
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	fw, fh := float64(w), float64(h)
	inset := 1.5 * procScale
	rim := 1.6 * procScale
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			px, py := float64(x)+0.5, float64(y)+0.5
			d := shapeDist(shape, px, py, fw, fh, inset)
			cov := coverage(d)
			if cov <= 0 {
				continue
			}
			// vertical gradient: lighter at top
			t := py / fh
			c := mix(lighten(base, 0.18), darken(base, 0.18), t)
			// rim
			if d > -rim {
				c = darken(c, 0.35)
			}
			blend(img, x, y, c, cov)
			// highlight: a soft band in the upper part, inside the rim
			inner := coverage(d + rim)
			if inner > 0 {
				var hd float64
				switch shape {
				case ShapeCircle, ShapeEllipse:
					hd = sdEllipse(px, py, fw/2, fh*0.34, fw*0.26, fh*0.11)
				case ShapeArrow:
					hd = sdSegment(px, py, fw*0.22, fh*0.30, fw*0.40, fh*0.42) - fh*0.05
				default:
					hd = sdRoundRect(px, py, fw*0.12, fh*0.18, fw*0.88, fh*0.40, fh*0.11)
				}
				hc := coverage(hd)
				if hc > 0 {
					blend(img, x, y, color.RGBA{255, 255, 255, 150}, hc*inner)
				}
			}
		}
	}
	return img
}

// renderCap draws a long-note head or tail. Heads are the full note
// shape; tails are flatter caps so head and tail can be told apart.
func renderCap(shape Shape, w, h int, base color.RGBA, tail bool) *image.RGBA {
	if !tail {
		return renderShape(shape, w, h, base)
	}
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	fw, fh := float64(w), float64(h)
	inset := 1.5 * procScale
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			px, py := float64(x)+0.5, float64(y)+0.5
			var d float64
			switch shape {
			case ShapeCircle:
				r := math.Min(fw, fh)/2 - inset
				d = math.Hypot(px-fw/2, py-fh/2) - r*0.8
			case ShapeEllipse:
				d = sdEllipse(px, py, fw/2, fh/2, fw/2-inset, (fh/2-inset)*0.75)
			default:
				d = sdRoundRect(px, py, inset+fw*0.06, fh*0.22, fw-inset-fw*0.06, fh*0.78, fh*0.2)
			}
			cov := coverage(d)
			if cov <= 0 {
				continue
			}
			c := lighten(base, 0.35)
			if d > -1.4*procScale {
				c = color.RGBA{255, 255, 255, 230}
			}
			blend(img, x, y, c, cov)
		}
	}
	return img
}

// renderBody draws a long-note body strip (tileable vertically).
func renderBody(w, h int, base color.RGBA) *image.RGBA {
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	fw := float64(w)
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			px := float64(x) + 0.5
			t := math.Abs(px-fw/2) / (fw / 2) // 0 centre, 1 edge
			c := mix(lighten(base, 0.25), darken(base, 0.1), t)
			a := 0.82
			edge := 1.5 * procScale
			if px < edge || px > fw-edge {
				c = lighten(base, 0.55)
				a = 0.95
			}
			c.A = uint8(math.Round(255 * a))
			blend(img, x, y, c, 1)
		}
	}
	return img
}

// renderKey draws a key receptor: unpressed is a dark rounded plate with
// a coloured outline, pressed is filled with the lane light colour.
func renderKey(w, h int, tint color.RGBA, pressed bool) *image.RGBA {
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	fw, fh := float64(w), float64(h)
	inset := 2 * procScale
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			px, py := float64(x)+0.5, float64(y)+0.5
			d := sdRoundRect(px, py, inset, inset, fw-inset, fh-inset, 5*procScale)
			cov := coverage(d)
			if cov <= 0 {
				continue
			}
			var c color.RGBA
			if pressed {
				c = mix(lighten(tint, 0.25), tint, py/fh)
				c.A = 235
			} else {
				c = color.RGBA{18, 28, 58, 220}
			}
			if d > -1.6*procScale {
				if pressed {
					c = color.RGBA{255, 255, 255, 240}
				} else {
					c = withAlpha(tint, 0.85)
				}
			}
			blend(img, x, y, c, cov)
		}
	}
	return img
}
