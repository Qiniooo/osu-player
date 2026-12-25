package skin

import (
	"archive/zip"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"testing"
)

func writePNG(t *testing.T, p string, w, h int, c color.RGBA) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			img.SetRGBA(x, y, c)
		}
	}
	f, err := os.Create(p)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if err := png.Encode(f, img); err != nil {
		t.Fatal(err)
	}
}

func TestBuiltinShapes(t *testing.T) {
	for _, sh := range Shapes {
		b := NewBuiltin(sh)
		ln := b.Lane(4, 0)
		for name, s := range map[string]*Sprite{"note": ln.Note, "head": ln.Head, "body": ln.Body, "tail": ln.Tail, "key": ln.Key, "keyD": ln.KeyDown} {
			if s == nil || s.Img == nil {
				t.Fatalf("%s: missing procedural %s", sh, name)
			}
		}
	}
	if NewBuiltin("bogus").Shape() != ShapeBar {
		t.Fatal("invalid shape should fall back to bar")
	}
}

func TestLoadSkinImagesAndFallback(t *testing.T) {
	dir := t.TempDir()
	ini := "[General]\nName: test\n\n[Mania]\nKeys: 4\nColour0: 10,20,30\nNoteImage0: n0\nNoteImage1: missing-file\nNoteImage0H: head\nNoteImage0L: body\nNoteImage0T: tail\nHit300g: judge\nColumnStart: 100\n"
	if err := os.WriteFile(filepath.Join(dir, "skin.ini"), []byte(ini), 0o644); err != nil {
		t.Fatal(err)
	}
	red := color.RGBA{255, 0, 0, 255}
	writePNG(t, filepath.Join(dir, "n0.png"), 20, 10, red)
	writePNG(t, filepath.Join(dir, "n0@2x.png"), 40, 20, red)
	writePNG(t, filepath.Join(dir, "head.png"), 20, 10, red)
	writePNG(t, filepath.Join(dir, "body.png"), 10, 30, red)
	writePNG(t, filepath.Join(dir, "tail.png"), 20, 6, red)
	writePNG(t, filepath.Join(dir, "judge.png"), 30, 12, red)
	s := LoadDir(dir, Options{})
	if s.Name() != "test" {
		t.Errorf("name = %q", s.Name())
	}
	l0 := s.Lane(4, 0)
	if !l0.NoteFromSkin || l0.Note.Scale != 2 {
		t.Errorf("column 0 note should come from @2x skin image")
	}
	if l0.Note.LogicalW() != 20 {
		t.Errorf("logical width = %v, want 20", l0.Note.LogicalW())
	}
	if l0.Colour != (color.RGBA{10, 20, 30, 255}) {
		t.Errorf("colour0 = %v", l0.Colour)
	}
	if l0.Head.Name != "head.png" || l0.Body.Name != "body.png" || l0.Tail.Name != "tail.png" {
		t.Errorf("LN parts: head=%s body=%s tail=%s", l0.Head.Name, l0.Body.Name, l0.Tail.Name)
	}
	l1 := s.Lane(4, 1)
	if l1.NoteFromSkin || l1.Note == nil || l1.Note.FromSkin {
		t.Errorf("missing NoteImage1 should fall back to procedural default")
	}
	if s.JudgementImage("PERFECT") == nil {
		t.Errorf("Hit300g not loaded")
	}
	found := false
	for _, k := range UnsupportedKeys(s) {
		if k == "columnstart" {
			found = true
		}
	}
	if !found {
		t.Errorf("ColumnStart should be reported unsupported, got %v", UnsupportedKeys(s))
	}
}

func TestBrokenSkinDoesNotPanic(t *testing.T) {
	dir := t.TempDir()
	bad := "[Mania\nKeys: abc\nColour0: nope\nNoteImage0: ../../etc/passwd\nrandom garbage\n" + string([]byte{0xff, 0xfe, 0})
	_ = os.WriteFile(filepath.Join(dir, "skin.ini"), []byte(bad), 0o644)
	_ = os.WriteFile(filepath.Join(dir, "broken.png"), []byte("not a png"), 0o644)
	defer func() {
		if r := recover(); r != nil {
			t.Fatalf("panic: %v", r)
		}
	}()
	s := LoadDir(dir, Options{Shape: ShapeCircle})
	for col := 0; col < 4; col++ {
		ln := s.Lane(4, col)
		if ln.Note == nil || ln.Body == nil || ln.Head == nil || ln.Tail == nil {
			t.Fatalf("fallback sprite missing for col %d", col)
		}
	}
	if len(s.Warnings()) == 0 {
		t.Errorf("expected warnings for broken ini")
	}
	missing := LoadDir(filepath.Join(dir, "nope"), Options{})
	if missing.Lane(7, 6).Note == nil {
		t.Fatal("missing folder should still give default lane")
	}
	if Load("/nonexistent", "ghost", Options{}).Lane(4, 0).Note == nil {
		t.Fatal("unknown skin should fall back")
	}
}

func writeZip(t *testing.T, p string, files map[string]string) {
	t.Helper()
	f, err := os.Create(p)
	if err != nil {
		t.Fatal(err)
	}
	zw := zip.NewWriter(f)
	for n, c := range files {
		w, err := zw.Create(n)
		if err != nil {
			t.Fatal(err)
		}
		_, _ = w.Write([]byte(c))
	}
	zw.Close()
	f.Close()
}

func TestImportOSKPathTraversal(t *testing.T) {
	root := t.TempDir()
	osk := filepath.Join(root, "evil.osk")
	writeZip(t, osk, map[string]string{
		"skin.ini":        "[Mania]\nKeys: 4\n",
		"../escape.txt":   "bad",
		"/abs.txt":        "bad",
		"ok/nested.txt":   "good",
		"sub/../../x.txt": "bad",
	})
	skins := filepath.Join(root, "skins")
	dest, warns, err := ImportOSK(osk, skins)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dest, "skin.ini")); err != nil {
		t.Errorf("skin.ini not extracted: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dest, "ok", "nested.txt")); err != nil {
		t.Errorf("nested file not extracted: %v", err)
	}
	for _, p := range []string{filepath.Join(root, "escape.txt"), filepath.Join(skins, "escape.txt"), "/abs.txt", filepath.Join(root, "x.txt"), filepath.Join(skins, "x.txt")} {
		if _, err := os.Stat(p); err == nil {
			t.Errorf("unsafe entry extracted to %s", p)
		}
	}
	if len(warns) < 3 {
		t.Errorf("expected warnings for unsafe entries, got %v", warns)
	}
}

func TestSafeZipPath(t *testing.T) {
	for _, bad := range []string{"../a", "a/../../b", "/etc/passwd", "C:/x", "..", ""} {
		if _, err := SafeZipPath(bad); err == nil {
			t.Errorf("%q should be rejected", bad)
		}
	}
	if p, err := SafeZipPath("dir/file.png"); err != nil || p != "dir/file.png" {
		t.Errorf("good path rejected: %q %v", p, err)
	}
}

func TestListImportsOSK(t *testing.T) {
	dir := t.TempDir()
	writeZip(t, filepath.Join(dir, "pack.osk"), map[string]string{"skin.ini": "[Mania]\nKeys: 4\n"})
	names, w := List(dir)
	if len(w) != 0 {
		t.Logf("warnings %v", w)
	}
	if len(names) != 2 || names[0] != "default" || names[1] != "pack" {
		t.Errorf("names = %v", names)
	}
}
