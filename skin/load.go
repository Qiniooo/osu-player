package skin

import (
	"fmt"
	"image"
	"image/color"
	_ "image/jpeg"
	_ "image/png"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
)

const (
	maxImageBytes = 32 << 20
	maxImageSide  = 8192
)

// loaded is a Skin backed by a skin folder, falling back to the built-in.
type loaded struct {
	name        string
	dir         string
	fallback    *Builtin
	warnings    []string
	sections    map[int]map[string]string
	fonts       map[string]string
	general     map[string]string
	files       map[string]string // lower-case slash path -> real path relative to dir
	images      map[string]*Sprite
	judg        map[string]*Sprite
	digits      [10]*Sprite
	digitsOK    bool
	palette     Palette
	fontset     Fonts
	unsupported map[string]bool
}

func (l *loaded) Name() string       { return l.name }
func (l *loaded) Warnings() []string { return append([]string(nil), l.warnings...) }
func (l *loaded) Palette() Palette   { return l.palette }
func (l *loaded) Metrics() Metrics   { return l.fallback.Metrics() }
func (l *loaded) Fonts() Fonts       { return l.fontset }
func (l *loaded) Shape() Shape       { return l.fallback.Shape() }
func (l *loaded) HasManiaSection(keys int) bool {
	_, ok := l.sections[keys]
	return ok
}

// BackgroundDim: osu!mania skins do not define a background dim value in
// skin.ini, so the built-in value is used.
func (l *loaded) BackgroundDim() float64 { return l.fallback.BackgroundDim() }

func (l *loaded) warn(format string, a ...any) {
	l.warnings = append(l.warnings, fmt.Sprintf(format, a...))
}

// indexFiles records every file under dir by lower-case relative path.
func (l *loaded) indexFiles() {
	l.files = map[string]string{}
	_ = filepath.WalkDir(l.dir, func(p string, d os.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if d.IsDir() {
			return nil
		}
		if d.Type()&os.ModeSymlink != 0 {
			// Do not follow symlinks out of the skin folder.
			return nil
		}
		rel, err := filepath.Rel(l.dir, p)
		if err != nil {
			return nil
		}
		rel = filepath.ToSlash(rel)
		l.files[strings.ToLower(rel)] = rel
		return nil
	})
}

// safeRel normalises a skin-relative image reference and rejects paths
// that escape the skin folder.
func safeRel(name string) (string, bool) {
	n := strings.ReplaceAll(strings.TrimSpace(name), "\\", "/")
	n = strings.Trim(n, "\"")
	if n == "" {
		return "", false
	}
	if strings.HasPrefix(n, "/") || (len(n) > 1 && n[1] == ':') {
		return "", false
	}
	c := path.Clean(n)
	if c == ".." || strings.HasPrefix(c, "../") {
		return "", false
	}
	return c, true
}

// findImage resolves an image reference, preferring @2x. It returns the
// relative path and the scale.
func (l *loaded) findImage(ref string) (string, float64, bool) {
	rel, ok := safeRel(ref)
	if !ok {
		if strings.TrimSpace(ref) != "" {
			l.warn("rejected image path %q (outside the skin folder or empty)", ref)
		}
		return "", 1, false
	}
	ext := path.Ext(rel)
	stem := strings.TrimSuffix(rel, ext)
	if strings.HasSuffix(strings.ToLower(stem), "@2x") {
		stem = stem[:len(stem)-3]
	}
	exts := []string{".png", ".jpg", ".jpeg"}
	if ext != "" {
		exts = append([]string{strings.ToLower(ext)}, exts...)
	}
	for _, e := range exts {
		if real, ok := l.files[strings.ToLower(stem+"@2x"+e)]; ok {
			return real, 2, true
		}
	}
	for _, e := range exts {
		if real, ok := l.files[strings.ToLower(stem+e)]; ok {
			return real, 1, true
		}
	}
	if real, ok := l.files[strings.ToLower(rel)]; ok {
		return real, 1, true
	}
	return "", 1, false
}

func (l *loaded) loadSprite(ref string) *Sprite {
	rel, scale, ok := l.findImage(ref)
	if !ok {
		return nil
	}
	key := rel
	if s, done := l.images[key]; done {
		return s
	}
	l.images[key] = nil
	p := filepath.Join(l.dir, filepath.FromSlash(rel))
	st, err := os.Stat(p)
	if err != nil || st.Size() > maxImageBytes {
		l.warn("image %s: unreadable or too large", rel)
		return nil
	}
	f, err := os.Open(p)
	if err != nil {
		l.warn("image %s: %v", rel, err)
		return nil
	}
	defer f.Close()
	cfg, _, err := image.DecodeConfig(f)
	if err != nil {
		l.warn("image %s: not a readable PNG/JPEG: %v", rel, err)
		return nil
	}
	if cfg.Width <= 0 || cfg.Height <= 0 || cfg.Width > maxImageSide || cfg.Height > maxImageSide {
		l.warn("image %s: unsupported size %dx%d", rel, cfg.Width, cfg.Height)
		return nil
	}
	if _, err := f.Seek(0, 0); err != nil {
		return nil
	}
	img, _, err := image.Decode(f)
	if err != nil {
		l.warn("image %s: decode failed: %v", rel, err)
		return nil
	}
	s := &Sprite{Img: img, Scale: scale, FromSkin: true, Name: rel}
	l.images[key] = s
	return s
}

// supportedManiaKeys lists the [Mania] keys this player reads.
var supportedManiaKeys = func() map[string]bool {
	m := map[string]bool{"keys": true, "splitstages": true}
	for i := 0; i < 18; i++ {
		n := strconv.Itoa(i)
		for _, k := range []string{"colour" + n, "colourlight" + n, "noteimage" + n, "noteimage" + n + "h", "noteimage" + n + "l", "noteimage" + n + "t", "keyimage" + n, "keyimage" + n + "d"} {
			m[k] = true
		}
	}
	for _, k := range []string{"colourbarline", "colourjudgementline", "colourhold", "hit0", "hit50", "hit100", "hit200", "hit300", "hit300g"} {
		m[k] = true
	}
	return m
}()

// LoadDir loads a skin folder. It never fails outright: problems are
// recorded as warnings and missing pieces fall back to the built-in skin.
func LoadDir(dir string, opt Options) Skin {
	fb := NewBuiltin(opt.Shape)
	l := &loaded{
		name: filepath.Base(dir), dir: dir, fallback: fb,
		sections: map[int]map[string]string{}, images: map[string]*Sprite{},
		judg: map[string]*Sprite{}, palette: DefaultPalette(), fontset: DefaultFonts(),
		unsupported: map[string]bool{},
	}
	st, err := os.Stat(dir)
	if err != nil || !st.IsDir() {
		l.warn("skin folder %s not found; using the built-in skin", dir)
		return l
	}
	l.indexFiles()
	iniRel, hasIni := l.files["skin.ini"]
	if !hasIni {
		l.warn("skin.ini not found; images are not mapped, using built-in defaults")
		return l
	}
	data, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(iniRel)))
	if err != nil {
		l.warn("skin.ini: %v; using built-in defaults", err)
		return l
	}
	ini := parseIni(data)
	for _, p := range ini.problems {
		l.warn("skin.ini %s", p)
	}
	l.general, l.fonts = ini.general, ini.fonts
	if n := strings.TrimSpace(ini.general["name"]); n != "" {
		l.name = n
	}
	if len(ini.mania) == 0 {
		l.warn("skin.ini has no [Mania] section; using built-in defaults")
	}
	for _, m := range ini.mania {
		keys := 4
		if v, ok := m["keys"]; ok {
			n, ok2 := parseInt(v)
			if !ok2 || n < 1 || n > 18 {
				l.warn("[Mania] Keys: invalid value %q ignored", v)
				continue
			}
			keys = n
		}
		if _, dup := l.sections[keys]; dup {
			l.warn("[Mania] duplicate section for %dK; keeping the first", keys)
			continue
		}
		l.sections[keys] = m
		for k := range m {
			if !supportedManiaKeys[k] {
				l.unsupported[k] = true
			}
		}
	}
	if len(l.unsupported) > 0 {
		var ks []string
		for k := range l.unsupported {
			ks = append(ks, k)
		}
		sort.Strings(ks)
		l.warn("unsupported [Mania] keys ignored: " + strings.Join(ks, ", "))
	}
	l.applyColours()
	l.loadJudgements()
	l.loadComboDigits()
	l.loadFonts()
	return l
}

// section returns the [Mania] section for keys, if any.
func (l *loaded) section(keys int) map[string]string { return l.sections[keys] }

func (l *loaded) applyColours() {
	// Colours are per key count; palette-level colours use the 4K
	// section if present, otherwise the first section.
	m := l.sections[4]
	if m == nil {
		best := 0
		for k := range l.sections {
			if m == nil || k < best {
				m, best = l.sections[k], k
			}
		}
	}
	if m == nil {
		return
	}
	get := func(key string, dst *color.RGBA) {
		v, ok := m[key]
		if !ok {
			return
		}
		c, ok := parseColour(v)
		if !ok {
			l.warn("[Mania] %s: invalid colour %q ignored", key, v)
			return
		}
		*dst = c
	}
	get("colourjudgementline", &l.palette.JudgeLine)
	l.palette.JudgeGlow = l.palette.JudgeLine
	l.palette.JudgeGlow.A = 0x30
}

func (l *loaded) colourFor(keys, col int, prefix string, def color.RGBA) color.RGBA {
	m := l.section(keys)
	if m == nil {
		return def
	}
	key := prefix + strconv.Itoa(col)
	v, ok := m[key]
	if !ok {
		return def
	}
	c, ok := parseColour(v)
	if !ok {
		l.warn("[Mania] %dK %s: invalid colour %q ignored", keys, key, v)
		return def
	}
	return c
}

func (l *loaded) imageFor(keys, col int, suffix string) *Sprite {
	m := l.section(keys)
	if m == nil {
		return nil
	}
	key := "noteimage" + strconv.Itoa(col) + suffix
	if suffix == "key" || suffix == "keyd" {
		key = "keyimage" + strconv.Itoa(col)
		if suffix == "keyd" {
			key += "d"
		}
	}
	ref, ok := m[key]
	if !ok || strings.TrimSpace(ref) == "" {
		// Not specified: osu! uses the default element names.
		ref = defaultManiaImage(keys, col, suffix)
		s := l.loadSpriteQuiet(ref)
		if s == nil && suffix == "t" {
			// Default tail is the head image.
			s = l.loadSpriteQuiet(defaultManiaImage(keys, col, "h"))
		}
		return s
	}
	s := l.loadSprite(ref)
	if s == nil {
		s = l.loadSprite(ref + "-0") // first animation frame
	}
	if s == nil {
		l.warn("[Mania] %dK %s: %q not found or unreadable; using default", keys, key, ref)
	}
	return s
}

// defaultStyle returns the default mania element style ("1", "2" or "S")
// for a column, following the osu! wiki default key layout.
func defaultStyle(keys, col int) string {
	layouts := map[int]string{
		1: "S", 2: "11", 3: "1S1", 4: "1221", 5: "12S21",
		6: "121121", 7: "121S121", 8: "12122121", 9: "1212S2121",
	}
	if lay, ok := layouts[keys]; ok && col < len(lay) {
		return string(lay[col])
	}
	if keys%2 == 1 && col == keys/2 {
		return "S"
	}
	if col%2 == 0 {
		return "1"
	}
	return "2"
}

func defaultManiaImage(keys, col int, suffix string) string {
	st := defaultStyle(keys, col)
	switch suffix {
	case "key":
		return "mania-key" + st
	case "keyd":
		return "mania-key" + st + "D"
	}
	return "mania-note" + st + strings.ToUpper(suffix)
}

func (l *loaded) loadSpriteQuiet(ref string) *Sprite {
	rel, scale, ok := l.findImage(ref)
	if !ok {
		rel, scale, ok = l.findImage(ref + "-0")
		if !ok {
			return nil
		}
	}
	_ = scale
	return l.loadSprite(rel)
}

func (l *loaded) Lane(keys, col int) Lane {
	if keys < 1 {
		keys = 1
	}
	if col < 0 || col >= keys {
		col = 0
	}
	d := l.fallback.Lane(keys, col)
	out := d
	out.Colour = l.colourFor(keys, col, "colour", d.Colour)
	out.Light = l.colourFor(keys, col, "colourlight", d.Light)
	if s := l.imageFor(keys, col, ""); s != nil {
		out.Note = s
		out.NoteFromSkin = true
	}
	// osu!mania naming: NoteImageNH = head, NoteImageNL = body, NoteImageNT = tail.
	head := l.imageFor(keys, col, "h")
	body := l.imageFor(keys, col, "l")
	tail := l.imageFor(keys, col, "t")
	switch {
	case head != nil:
		out.Head = head
	case out.NoteFromSkin:
		out.Head = out.Note
	}
	if body != nil {
		out.Body = body
	}
	switch {
	case tail != nil:
		out.Tail = tail
	case head != nil:
		out.Tail = head
	case out.NoteFromSkin:
		out.Tail = out.Note
	}
	if s := l.imageFor(keys, col, "key"); s != nil {
		out.Key = s
	}
	if s := l.imageFor(keys, col, "keyd"); s != nil {
		out.KeyDown = s
	}
	return out
}

var judgementKeys = map[string]string{
	"PERFECT": "hit300g",
	"GREAT":   "hit300",
	"GOOD":    "hit200",
	"OK":      "hit100",
	"MEH":     "hit50",
	"MISS":    "hit0",
}

func (l *loaded) loadJudgements() {
	m := l.sections[4]
	if m == nil {
		for _, s := range l.sections {
			m = s
			break
		}
	}
	if m == nil {
		return
	}
	for name, key := range judgementKeys {
		ref, ok := m[key]
		if !ok || ref == "" {
			ref = "mania-" + key
			if s := l.loadSpriteQuiet(ref); s != nil {
				l.judg[name] = s
			}
			continue
		}
		s := l.loadSprite(ref)
		if s == nil {
			// animated judgements: name-0
			s = l.loadSprite(ref + "-0")
		}
		if s == nil {
			l.warn("[Mania] %s: %q not found; judgement drawn as text", key, ref)
			continue
		}
		l.judg[name] = s
	}
}

func (l *loaded) JudgementImage(name string) *Sprite { return l.judg[strings.ToUpper(name)] }

func (l *loaded) loadComboDigits() {
	prefix := "combo"
	if v := strings.TrimSpace(l.fonts["comboprefix"]); v != "" {
		prefix = v
	}
	ok := true
	for d := 0; d < 10; d++ {
		s := l.loadSprite(fmt.Sprintf("%s-%d", prefix, d))
		if s == nil {
			ok = false
			break
		}
		l.digits[d] = s
	}
	if ok {
		l.digitsOK = true
	} else if _, custom := l.fonts["comboprefix"]; custom {
		l.warn("[Fonts] ComboPrefix %q: digit images incomplete; combo drawn with the font", prefix)
	}
}

func (l *loaded) ComboDigit(d byte) *Sprite {
	if !l.digitsOK || d < '0' || d > '9' {
		return nil
	}
	return l.digits[d-'0']
}

func (l *loaded) loadFontFile(ref string) []byte {
	rel, ok := safeRel(ref)
	if !ok {
		return nil
	}
	real, ok := l.files[strings.ToLower(rel)]
	if !ok {
		return nil
	}
	b, err := os.ReadFile(filepath.Join(l.dir, filepath.FromSlash(real)))
	if err != nil || len(b) > maxImageBytes {
		return nil
	}
	return b
}

// loadFonts reads optional extension keys FontSans / FontMono in [Fonts].
func (l *loaded) loadFonts() {
	if v := l.fonts["fontsans"]; v != "" {
		if b := l.loadFontFile(v); b != nil {
			l.fontset.Sans, l.fontset.SansBold, l.fontset.SansName = b, b, v
		} else {
			l.warn("[Fonts] FontSans %q not found; using embedded font", v)
		}
	}
	if v := l.fonts["fontmono"]; v != "" {
		if b := l.loadFontFile(v); b != nil {
			l.fontset.Mono, l.fontset.MonoBold, l.fontset.MonoName = b, b, v
		} else {
			l.warn("[Fonts] FontMono %q not found; using embedded font", v)
		}
	}
}

// UnsupportedKeys returns the [Mania] keys found in the skin that this
// player ignores.
func UnsupportedKeys(s Skin) []string {
	l, ok := s.(*loaded)
	if !ok {
		return nil
	}
	var ks []string
	for k := range l.unsupported {
		ks = append(ks, k)
	}
	sort.Strings(ks)
	return ks
}
