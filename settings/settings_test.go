package settings

import (
	"os"
	"path/filepath"
	"testing"
)

func TestDefaults(t *testing.T) {
	d := Default()
	want := map[string][]string{"4": {"D", "F", "J", "K"}, "5": {"D", "F", "Space", "J", "K"}}
	for k, w := range want {
		got := d.KeysFor(len(w))
		for i := range w {
			if got[i] != w[i] {
				t.Fatalf("%sK defaults %v", k, got)
			}
		}
	}
	if len(d.KeysFor(7)) != 7 || len(d.KeysFor(6)) != 6 || len(d.KeysFor(9)) != 9 {
		t.Fatal("lengths")
	}
}

func TestSaveLoadRoundTrip(t *testing.T) {
	p := filepath.Join(t.TempDir(), "sub", "settings.json")
	s, err := Load(p)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.SetKey(4, 0, "A"); err != nil {
		t.Fatal(err)
	}
	if err := s.SetKey(4, 1, "A"); err == nil {
		t.Fatal("duplicate binding should be refused")
	}
	s.AudioOffsetMs = -35
	s.ScrollSpeed = 900
	if err := s.Save(p); err != nil {
		t.Fatal(err)
	}
	l, err := Load(p)
	if err != nil {
		t.Fatal(err)
	}
	if l.KeysFor(4)[0] != "A" || l.AudioOffsetMs != -35 || l.ScrollSpeed != 900 {
		t.Fatalf("loaded %+v", l)
	}
}

func TestCorruptFileFallsBack(t *testing.T) {
	p := filepath.Join(t.TempDir(), "settings.json")
	os.WriteFile(p, []byte("{not json"), 0o644)
	s, err := Load(p)
	if err == nil || s.KeysFor(4)[0] != "D" {
		t.Fatalf("corrupt: %+v err=%v", s, err)
	}
	os.WriteFile(p, []byte(`{"bindings":{"4":["X"]},"audio_offset_ms":99999,"scroll_speed":-1}`), 0o644)
	s, err = Load(p)
	if err != nil || s.KeysFor(4)[0] != "D" || s.AudioOffsetMs != 0 || s.ScrollSpeed != DefaultScrollSpeed {
		t.Fatalf("invalid values: %+v err=%v", s, err)
	}
}
