package skin

import (
	"archive/zip"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"
)

const (
	maxOSKFiles = 5000
	maxOSKBytes = 256 << 20
	maxOSKEntry = 64 << 20
)

// SkinsDir returns the skins directory: $OSU_PLAYER_SKINS, otherwise
// ./skins, otherwise <executable dir>/skins if that exists.
func SkinsDir() string {
	if d := os.Getenv("OSU_PLAYER_SKINS"); d != "" {
		return d
	}
	if st, err := os.Stat("skins"); err == nil && st.IsDir() {
		return "skins"
	}
	if exe, err := os.Executable(); err == nil {
		d := filepath.Join(filepath.Dir(exe), "skins")
		if st, err := os.Stat(d); err == nil && st.IsDir() {
			return d
		}
	}
	return "skins"
}

// SafeZipPath validates a zip entry name and returns a clean relative
// slash path. It rejects absolute paths, drive letters, and any entry
// that would escape the destination directory (zip slip).
func SafeZipPath(name string) (string, error) {
	n := strings.ReplaceAll(name, "\\", "/")
	if n == "" {
		return "", fmt.Errorf("empty entry name")
	}
	if strings.HasPrefix(n, "/") || strings.HasPrefix(n, "//") {
		return "", fmt.Errorf("absolute path %q", name)
	}
	if len(n) >= 2 && n[1] == ':' {
		return "", fmt.Errorf("drive path %q", name)
	}
	for _, part := range strings.Split(n, "/") {
		if part == ".." {
			return "", fmt.Errorf("path traversal in %q", name)
		}
	}
	c := path.Clean(n)
	if c == ".." || strings.HasPrefix(c, "../") || path.IsAbs(c) {
		return "", fmt.Errorf("path traversal in %q", name)
	}
	return c, nil
}

// ImportOSK extracts an .osk (zip) skin pack into skinsDir/<name>/.
// If every entry is inside a single top-level folder, that folder is
// stripped only when it does not contain skin.ini itself... entries are
// kept as stored, except a single wrapping folder is flattened so the
// skin folder directly contains skin.ini.
// Unsafe entries are skipped and reported. Returns the skin folder.
func ImportOSK(oskPath, skinsDir string) (string, []string, error) {
	var warnings []string
	zr, err := zip.OpenReader(oskPath)
	if err != nil {
		return "", warnings, fmt.Errorf("open %s: %w", oskPath, err)
	}
	defer zr.Close()

	type entry struct {
		rel string
		f   *zip.File
	}
	var entries []entry
	for _, f := range zr.File {
		rel, err := SafeZipPath(f.Name)
		if err != nil {
			warnings = append(warnings, "skipped unsafe entry: "+err.Error())
			continue
		}
		if f.Mode()&os.ModeSymlink != 0 {
			warnings = append(warnings, "skipped symlink entry: "+rel)
			continue
		}
		if strings.HasSuffix(rel, "/") || f.FileInfo().IsDir() {
			continue
		}
		entries = append(entries, entry{rel, f})
	}
	if len(entries) > maxOSKFiles {
		return "", warnings, fmt.Errorf("%s: too many files (%d)", oskPath, len(entries))
	}
	// Flatten a single wrapping directory.
	prefix := ""
	if len(entries) > 0 {
		first := strings.SplitN(entries[0].rel, "/", 2)
		if len(first) == 2 {
			cand := first[0] + "/"
			all := true
			for _, e := range entries {
				if !strings.HasPrefix(e.rel, cand) {
					all = false
					break
				}
			}
			if all {
				prefix = cand
			}
		}
	}
	base := strings.TrimSuffix(filepath.Base(oskPath), filepath.Ext(oskPath))
	base = sanitizeName(base)
	if base == "" {
		base = "imported-skin"
	}
	dest := filepath.Join(skinsDir, base)
	if err := os.MkdirAll(dest, 0o755); err != nil {
		return "", warnings, err
	}
	var total int64
	for _, e := range entries {
		rel := strings.TrimPrefix(e.rel, prefix)
		if rel == "" {
			continue
		}
		target := filepath.Join(dest, filepath.FromSlash(rel))
		// Defence in depth: the target must stay inside dest.
		r, err := filepath.Rel(dest, target)
		if err != nil || r == ".." || strings.HasPrefix(r, ".."+string(filepath.Separator)) || filepath.IsAbs(r) {
			warnings = append(warnings, "skipped entry escaping destination: "+e.rel)
			continue
		}
		if e.f.UncompressedSize64 > maxOSKEntry {
			warnings = append(warnings, "skipped oversized entry: "+rel)
			continue
		}
		if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
			warnings = append(warnings, err.Error())
			continue
		}
		rc, err := e.f.Open()
		if err != nil {
			warnings = append(warnings, "read "+rel+": "+err.Error())
			continue
		}
		out, err := os.OpenFile(target, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o644)
		if err != nil {
			rc.Close()
			warnings = append(warnings, "write "+rel+": "+err.Error())
			continue
		}
		n, err := io.Copy(out, io.LimitReader(rc, maxOSKEntry+1))
		rc.Close()
		out.Close()
		total += n
		if err != nil || n > maxOSKEntry {
			warnings = append(warnings, "extract "+rel+" failed or too large")
			os.Remove(target)
		}
		if total > maxOSKBytes {
			return dest, warnings, fmt.Errorf("%s: extracted size exceeds limit", oskPath)
		}
	}
	return dest, warnings, nil
}

func sanitizeName(s string) string {
	s = strings.Map(func(r rune) rune {
		if r < 32 || strings.ContainsRune(`<>:"/\\|?*`, r) {
			return '_'
		}
		return r
	}, s)
	s = strings.Trim(s, ". ")
	return s
}

// List returns the selectable skin names: "default" first, then each
// subfolder of dir, sorted. .osk files in dir are imported first.
func List(dir string) (names []string, warnings []string) {
	names = []string{DefaultName}
	ents, err := os.ReadDir(dir)
	if err != nil {
		return names, nil
	}
	for _, e := range ents {
		if e.IsDir() || !strings.EqualFold(filepath.Ext(e.Name()), ".osk") {
			continue
		}
		folder := sanitizeName(strings.TrimSuffix(e.Name(), filepath.Ext(e.Name())))
		if st, err := os.Stat(filepath.Join(dir, folder)); err == nil && st.IsDir() {
			continue
		}
		_, w, err := ImportOSK(filepath.Join(dir, e.Name()), dir)
		warnings = append(warnings, w...)
		if err != nil {
			warnings = append(warnings, "import "+e.Name()+": "+err.Error())
		}
	}
	ents, _ = os.ReadDir(dir)
	var dirs []string
	for _, e := range ents {
		if !e.IsDir() || strings.HasPrefix(e.Name(), ".") || e.Name() == DefaultName {
			continue
		}
		dirs = append(dirs, e.Name())
	}
	sort.Strings(dirs)
	return append(names, dirs...), warnings
}

// Load returns the named skin. "default" or "" returns the built-in
// skin. Unknown names return the built-in skin with a warning.
func Load(dir, name string, opt Options) Skin {
	if name == "" || name == DefaultName {
		return NewBuiltin(opt.Shape)
	}
	if strings.ContainsAny(name, "/\\") || name == "." || name == ".." {
		b := &warned{Skin: NewBuiltin(opt.Shape), w: []string{fmt.Sprintf("invalid skin name %q; using default", name)}}
		return b
	}
	p := filepath.Join(dir, name)
	if strings.EqualFold(filepath.Ext(p), ".osk") {
		if d, _, err := ImportOSK(p, dir); err == nil {
			p = d
		}
	}
	if st, err := os.Stat(p); err != nil || !st.IsDir() {
		return &warned{Skin: NewBuiltin(opt.Shape), w: []string{fmt.Sprintf("skin %q not found in %s; using default", name, dir)}}
	}
	return LoadDir(p, opt)
}

type warned struct {
	Skin
	w []string
}

func (w *warned) Warnings() []string { return append(w.w, w.Skin.Warnings()...) }
