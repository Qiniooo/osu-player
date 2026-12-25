package osu

import (
	"archive/zip"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

// Chart is one parsed beatmap together with where it came from.
type Chart struct {
	// Source is the .osu or .osz path given by the user.
	Source string
	// Name is the .osu file name inside an .osz, or the base name of a .osu.
	Name    string
	Beatmap *Beatmap
	// Err is set when this chart could not be parsed.
	Err error
}

const maxOsuEntryBytes = 64 << 20

// LoadCharts loads every beatmap contained in a .osu or .osz file.
// For .osz archives, charts that fail to parse are returned with Err set
// rather than dropped, so validation can report them. A returned error
// means the container itself could not be read. It never panics.
func LoadCharts(path string) (charts []Chart, err error) {
	defer func() {
		if r := recover(); r != nil {
			charts = nil
			err = fmt.Errorf("internal error while reading %s: %v", path, r)
		}
	}()

	info, err := os.Stat(path)
	if err != nil {
		return nil, err
	}
	if info.IsDir() {
		return nil, fmt.Errorf("%s is a directory", path)
	}

	switch strings.ToLower(filepath.Ext(path)) {
	case ".osu":
		bm, perr := ParseBeatmapFile(path)
		return []Chart{{Source: path, Name: filepath.Base(path), Beatmap: bm, Err: perr}}, nil
	case ".osz":
		return loadOszCharts(path)
	default:
		return nil, fmt.Errorf("%s: unsupported file type (want .osu or .osz)", path)
	}
}

func loadOszCharts(path string) ([]Chart, error) {
	zr, err := zip.OpenReader(path)
	if err != nil {
		return nil, fmt.Errorf("failed to open .osz file: %w", err)
	}
	defer zr.Close()
	if len(zr.File) > maxZipEntries {
		return nil, fmt.Errorf("zip entry count %d exceeds limit %d", len(zr.File), maxZipEntries)
	}

	var charts []Chart
	var total int64
	for _, f := range zr.File {
		if strings.ToLower(filepath.Ext(f.Name)) != ".osu" || strings.HasSuffix(f.Name, "/") {
			continue
		}
		rc, err := f.Open()
		if err != nil {
			charts = append(charts, Chart{Source: path, Name: f.Name, Err: fmt.Errorf("failed to open entry: %w", err)})
			continue
		}
		data, err := io.ReadAll(io.LimitReader(rc, maxOsuEntryBytes+1))
		rc.Close()
		if err != nil {
			charts = append(charts, Chart{Source: path, Name: f.Name, Err: fmt.Errorf("failed to read entry: %w", err)})
			continue
		}
		total += int64(len(data))
		if len(data) > maxOsuEntryBytes || total > maxUncompressedBytes {
			charts = append(charts, Chart{Source: path, Name: f.Name, Err: fmt.Errorf("entry too large")})
			continue
		}
		bm, perr := ParseBeatmap(strings.NewReader(string(data)))
		charts = append(charts, Chart{Source: path, Name: f.Name, Beatmap: bm, Err: perr})
	}
	if len(charts) == 0 {
		return nil, fmt.Errorf("no .osu files found in .osz archive")
	}
	return charts, nil
}

// Issue is a validation finding.
type Issue struct {
	Level   string `json:"level"` // "error" or "warning"
	Message string `json:"message"`
}

// ValidateChart checks a parsed chart and returns problems found.
func ValidateChart(c Chart) []Issue {
	var issues []Issue
	add := func(level, msg string) { issues = append(issues, Issue{level, msg}) }
	if c.Err != nil {
		add("error", "parse error: "+c.Err.Error())
		return issues
	}
	b := c.Beatmap
	if b == nil {
		add("error", "parse error: empty beatmap")
		return issues
	}
	if b.Mode != 3 {
		add("error", fmt.Sprintf("not a mania beatmap (Mode: %d)", b.Mode))
	}
	if len(b.HitObjects) == 0 {
		add("error", "no hit objects")
	}
	if b.CircleSize <= 0 {
		add("warning", "CircleSize missing or invalid; assuming 4 keys")
	} else if b.CircleSize > 18 {
		add("error", fmt.Sprintf("CircleSize %.0f exceeds 18 keys", b.CircleSize))
	} else if b.CircleSize != float64(int(b.CircleSize)) {
		add("warning", fmt.Sprintf("CircleSize %g is not an integer", b.CircleSize))
	}
	if strings.TrimSpace(b.Title) == "" {
		add("warning", "missing Title")
	}
	if strings.TrimSpace(b.AudioFilename) == "" {
		add("warning", "missing AudioFilename")
	}
	hasBPM := false
	for _, tp := range b.TimingPoints {
		if tp.BeatLength > 0 {
			hasBPM = true
			break
		}
	}
	if !hasBPM {
		add("warning", "no uninherited timing point; BPM unknown")
	}
	for i, h := range b.HitObjects {
		if h.IsHold && h.HoldEndTime < h.Time {
			add("error", fmt.Sprintf("hold note %d ends (%d) before it starts (%d)", i+1, h.HoldEndTime, h.Time))
		}
		if h.Time < 0 {
			add("warning", fmt.Sprintf("hit object %d has negative time %d", i+1, h.Time))
		}
	}
	return issues
}

// HasErrors reports whether any issue is an error.
func HasErrors(issues []Issue) bool {
	for _, is := range issues {
		if is.Level == "error" {
			return true
		}
	}
	return false
}
