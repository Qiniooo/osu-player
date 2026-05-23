package osu

import (
	"archive/zip"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

// OszLoader handles loading and extracting .osz files
type OszLoader struct {
	ExtractDir string
}

// NewOszLoader creates a new OszLoader
func NewOszLoader(extractDir string) *OszLoader {
	return &OszLoader{ExtractDir: extractDir}
}

// LoadResult contains the result of loading an .osz file
type LoadResult struct {
	Beatmaps    []*Beatmap
	AudioPath   string
	BgImagePath string
	ExtractPath string
}

// Load loads an .osz file, extracts it, and parses all beatmaps
func (l *OszLoader) Load(oszPath string) (*LoadResult, error) {
	r, err := zip.OpenReader(oszPath)
	if err != nil {
		return nil, fmt.Errorf("failed to open .osz file: %w", err)
	}
	defer r.Close()

	// Create extract directory
	extractPath := filepath.Join(l.ExtractDir, filepath.Base(oszPath)+"_extracted")
	os.RemoveAll(extractPath)
	if err := os.MkdirAll(extractPath, 0755); err != nil {
		return nil, fmt.Errorf("failed to create extract directory: %w", err)
	}

	result := &LoadResult{
		ExtractPath: extractPath,
	}

	// Extract all files
	for _, f := range r.File {
		savePath := filepath.Join(extractPath, f.Name)

		// Create directories
		if err := os.MkdirAll(filepath.Dir(savePath), 0755); err != nil {
			return nil, fmt.Errorf("failed to create directory: %w", err)
		}

		// Open file from zip
		rc, err := f.Open()
		if err != nil {
			return nil, fmt.Errorf("failed to open file in zip: %w", err)
		}

		// Create output file
		outFile, err := os.Create(savePath)
		if err != nil {
			rc.Close()
			return nil, fmt.Errorf("failed to create file: %w", err)
		}

		_, err = io.Copy(outFile, rc)
		outFile.Close()
		rc.Close()
		if err != nil {
			return nil, fmt.Errorf("failed to extract file: %w", err)
		}

		// Categorize files
		ext := strings.ToLower(filepath.Ext(f.Name))
		switch ext {
		case ".osu":
			beatmap, err := ParseBeatmapFile(savePath)
			if err != nil {
				fmt.Printf("Warning: failed to parse beatmap %s: %v\n", f.Name, err)
				continue
			}
			// Only include mania mode beatmaps (mode 3)
			if beatmap.Mode == 3 {
				result.Beatmaps = append(result.Beatmaps, beatmap)
			}
		case ".mp3", ".ogg", ".wav":
			if result.AudioPath == "" {
				result.AudioPath = savePath
			}
		case ".png", ".jpg", ".jpeg":
			if result.BgImagePath == "" {
				result.BgImagePath = savePath
			}
		}
	}

	if len(result.Beatmaps) == 0 {
		return nil, fmt.Errorf("no mania beatmaps found in .osz file")
	}

	// Match audio file to first beatmap
	if result.AudioPath == "" && result.Beatmaps[0].AudioFilename != "" {
		audioPath := filepath.Join(extractPath, result.Beatmaps[0].AudioFilename)
		if _, err := os.Stat(audioPath); err == nil {
			result.AudioPath = audioPath
		}
	}

	return result, nil
}

// Cleanup removes the extracted files
func (l *OszLoader) Cleanup(result *LoadResult) {
	if result != nil && result.ExtractPath != "" {
		os.RemoveAll(result.ExtractPath)
	}
}
