// Package settings stores game-mode preferences: key bindings for 4K-7K,
// audio offset and scroll speed. Bindings are stored as Ebitengine key
// names so the package does not depend on Ebitengine.
package settings

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// Settings is persisted as JSON.
type Settings struct {
	// Bindings maps key count ("4".."7") to one key name per column.
	Bindings map[string][]string `json:"bindings"`
	// AudioOffsetMs shifts the judgement clock relative to the audio.
	// Positive means notes are judged later than the audio position.
	AudioOffsetMs float64 `json:"audio_offset_ms"`
	// ScrollSpeed is the game-mode scroll speed in pixels per second.
	ScrollSpeed float64 `json:"scroll_speed"`
	// Skin is the folder name under skins/ ("default" = built-in skin).
	Skin string `json:"skin"`
	// NoteShape is the procedural note shape of the built-in skin and of
	// missing skin images: bar, circle, ellipse or arrow.
	NoteShape string `json:"note_shape"`
}

// DefaultBindings returns the default keys for 4K-7K. Every layout
// starts from D F J K; 5K and 7K add Space in the middle, 6K and 7K add
// S and L on the outside.
func DefaultBindings() map[string][]string {
	return map[string][]string{
		"4": {"D", "F", "J", "K"},
		"5": {"D", "F", "Space", "J", "K"},
		"6": {"S", "D", "F", "J", "K", "L"},
		"7": {"S", "D", "F", "Space", "J", "K", "L"},
	}
}

const (
	DefaultScrollSpeed = 600
	MinScrollSpeed     = 100
	MaxScrollSpeed     = 2000
	MaxOffsetMs        = 1000
)

// Default returns default settings.
func Default() *Settings {
	return &Settings{Bindings: DefaultBindings(), AudioOffsetMs: 0, ScrollSpeed: DefaultScrollSpeed, Skin: "default", NoteShape: "bar"}
}

// DefaultPath returns the per-user settings file path.
func DefaultPath() string {
	dir, err := os.UserConfigDir()
	if err != nil || dir == "" {
		dir = "."
	}
	return filepath.Join(dir, "osu-player", "settings.json")
}

// Load reads settings from path. A missing file yields defaults. Invalid
// content yields defaults plus an error. Invalid bindings fall back to
// defaults per key count.
func Load(path string) (*Settings, error) {
	s := Default()
	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return s, nil
		}
		return s, err
	}
	var in Settings
	if err := json.Unmarshal(data, &in); err != nil {
		return s, fmt.Errorf("settings %s: %w", path, err)
	}
	for k, v := range in.Bindings {
		n, err := strconv.Atoi(k)
		if err != nil || n < 4 || n > 7 || len(v) != n {
			continue
		}
		ok := true
		for _, name := range v {
			if name == "" {
				ok = false
			}
		}
		if ok {
			s.Bindings[k] = append([]string(nil), v...)
		}
	}
	if in.AudioOffsetMs >= -MaxOffsetMs && in.AudioOffsetMs <= MaxOffsetMs {
		s.AudioOffsetMs = in.AudioOffsetMs
	}
	if in.ScrollSpeed >= MinScrollSpeed && in.ScrollSpeed <= MaxScrollSpeed {
		s.ScrollSpeed = in.ScrollSpeed
	}
	if in.Skin != "" && !strings.ContainsAny(in.Skin, "/"+string(rune(92))+string(rune(0))) && in.Skin != ".." && in.Skin != "." {
		s.Skin = in.Skin
	}
	switch in.NoteShape {
	case "bar", "circle", "ellipse", "arrow":
		s.NoteShape = in.NoteShape
	}
	return s, nil
}

// Save writes settings to path, creating the directory if needed.
func (s *Settings) Save(path string) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	data, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, append(data, '\n'), 0o644)
}

// KeysFor returns the bindings for a key count. For counts outside 4-7
// it derives a layout: the default 7K layout extended with extra keys,
// or truncated.
func (s *Settings) KeysFor(keys int) []string {
	if keys >= 4 && keys <= 7 {
		if b, ok := s.Bindings[strconv.Itoa(keys)]; ok && len(b) == keys {
			return append([]string(nil), b...)
		}
		return DefaultBindings()[strconv.Itoa(keys)]
	}
	extra := []string{"A", "S", "D", "F", "Space", "J", "K", "L", "Semicolon", "Q", "W", "E", "R", "U", "I", "O", "P", "Z"}
	if keys < 1 {
		keys = 1
	}
	if keys > len(extra) {
		keys = len(extra)
	}
	return append([]string(nil), extra[:keys]...)
}

// SetKey changes one binding. It refuses a key already used by another
// column of the same key count.
func (s *Settings) SetKey(keys, column int, name string) error {
	if keys < 4 || keys > 7 {
		return fmt.Errorf("key count %d is not configurable (4-7)", keys)
	}
	if column < 0 || column >= keys || name == "" {
		return fmt.Errorf("invalid column %d or key", column)
	}
	k := strconv.Itoa(keys)
	b := s.KeysFor(keys)
	for i, n := range b {
		if n == name && i != column {
			return fmt.Errorf("%s is already bound to column %d", name, i+1)
		}
	}
	b[column] = name
	if s.Bindings == nil {
		s.Bindings = DefaultBindings()
	}
	s.Bindings[k] = b
	return nil
}

// Clamp keeps numeric settings in range.
func (s *Settings) Clamp() {
	if s.AudioOffsetMs < -MaxOffsetMs {
		s.AudioOffsetMs = -MaxOffsetMs
	}
	if s.AudioOffsetMs > MaxOffsetMs {
		s.AudioOffsetMs = MaxOffsetMs
	}
	if s.ScrollSpeed < MinScrollSpeed {
		s.ScrollSpeed = MinScrollSpeed
	}
	if s.ScrollSpeed > MaxScrollSpeed {
		s.ScrollSpeed = MaxScrollSpeed
	}
}
