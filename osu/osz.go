package osu

import (
	"archive/zip"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"strings"
)

const (
	// maxZipEntries limits the number of entries in an .osz archive.
	maxZipEntries = 2000
	// maxUncompressedBytes caps the total uncompressed size (512 MiB).
	maxUncompressedBytes = 512 << 20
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

func isASCIILetter(b byte) bool {
	return (b >= 'A' && b <= 'Z') || (b >= 'a' && b <= 'z')
}

// cleanedZipEntryPath validates a zip entry name and returns the absolute
// destination path inside extractPath. It rejects absolute paths, drive
// letters, backslash traversal, ".." segments, and any cleaned target
// that would escape extractPath (Zip Slip).
func cleanedZipEntryPath(extractPath, name string) (string, error) {
	if name == "" {
		return "", fmt.Errorf("unsafe zip entry: empty name")
	}
	if strings.HasPrefix(name, "/") || strings.HasPrefix(name, "\\") {
		return "", fmt.Errorf("unsafe zip entry %q: absolute path", name)
	}
	if len(name) >= 2 && name[1] == ':' && isASCIILetter(name[0]) {
		return "", fmt.Errorf("unsafe zip entry %q: drive-absolute path", name)
	}

	normalized := strings.ReplaceAll(name, "\\", "/")
	if strings.HasPrefix(normalized, "/") {
		return "", fmt.Errorf("unsafe zip entry %q: absolute path", name)
	}
	if len(normalized) >= 2 && normalized[1] == ':' && isASCIILetter(normalized[0]) {
		return "", fmt.Errorf("unsafe zip entry %q: drive-absolute path", name)
	}
	for _, seg := range strings.Split(normalized, "/") {
		if seg == ".." {
			return "", fmt.Errorf("unsafe zip entry %q: path traversal", name)
		}
	}

	cleaned := path.Clean(normalized)
	dest := filepath.Join(extractPath, filepath.FromSlash(cleaned))

	absExtract, err := filepath.Abs(extractPath)
	if err != nil {
		return "", fmt.Errorf("unsafe zip entry %q: cannot resolve extract path: %w", name, err)
	}
	absDest, err := filepath.Abs(dest)
	if err != nil {
		return "", fmt.Errorf("unsafe zip entry %q: cannot resolve destination path: %w", name, err)
	}
	rel, err := filepath.Rel(absExtract, absDest)
	if err != nil {
		return "", fmt.Errorf("unsafe zip entry %q: cannot resolve destination path: %w", name, err)
	}
	if rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return "", fmt.Errorf("unsafe zip entry %q: path escapes extract directory", name)
	}
	return dest, nil
}

// IsPathWithinDir reports whether target is inside dir (strictly below it).
func IsPathWithinDir(dir, target string) bool {
	absDir, err := filepath.Abs(dir)
	if err != nil {
		return false
	}
	absTarget, err := filepath.Abs(target)
	if err != nil {
		return false
	}
	rel, err := filepath.Rel(absDir, absTarget)
	if err != nil || rel == "." {
		return false
	}
	return rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
}

// Load loads an .osz file, extracts it, and parses all beatmaps
func (l *OszLoader) Load(oszPath string) (*LoadResult, error) {
	r, err := zip.OpenReader(oszPath)
	if err != nil {
		return nil, fmt.Errorf("failed to open .osz file: %w", err)
	}
	defer r.Close()

	if len(r.File) > maxZipEntries {
		return nil, fmt.Errorf("zip entry count %d exceeds limit %d", len(r.File), maxZipEntries)
	}

	// Create extract directory
	extractPath := filepath.Join(l.ExtractDir, filepath.Base(oszPath)+"_extracted")
	os.RemoveAll(extractPath)
	if err := os.MkdirAll(extractPath, 0755); err != nil {
		return nil, fmt.Errorf("failed to create extract directory: %w", err)
	}

	result := &LoadResult{
		ExtractPath: extractPath,
	}

	var imagePaths []string
	var totalWritten int64

	// Extract all files
	for _, f := range r.File {
		if f.FileInfo().Mode()&os.ModeSymlink != 0 {
			return nil, fmt.Errorf("unsafe zip entry %q: symlink entries are not allowed", f.Name)
		}

		savePath, err := cleanedZipEntryPath(extractPath, f.Name)
		if err != nil {
			return nil, err
		}

		normalized := strings.ReplaceAll(f.Name, "\\", "/")
		isDir := f.FileInfo().IsDir() || strings.HasSuffix(normalized, "/")

		// Directory entries: only create the directory, never a file.
		if isDir {
			if err := os.MkdirAll(savePath, 0755); err != nil {
				return nil, fmt.Errorf("failed to create directory for entry %q: %w", f.Name, err)
			}
			continue
		}

		if !IsPathWithinDir(extractPath, savePath) {
			return nil, fmt.Errorf("unsafe zip entry %q: path escapes extract directory", f.Name)
		}

		// Create directories for the entry's parent
		if err := os.MkdirAll(filepath.Dir(savePath), 0755); err != nil {
			return nil, fmt.Errorf("failed to create directory for entry %q: %w", f.Name, err)
		}

		// Open file from zip
		rc, err := f.Open()
		if err != nil {
			return nil, fmt.Errorf("failed to open entry %q in zip: %w", f.Name, err)
		}

		// Create output file
		outFile, err := os.Create(savePath)
		if err != nil {
			rc.Close()
			return nil, fmt.Errorf("failed to create file for entry %q: %w", f.Name, err)
		}

		// Cap this entry at the remaining uncompressed budget (+1 so an
		// over-limit entry is detected by the actual bytes written).
		remaining := maxUncompressedBytes - totalWritten
		if remaining < 0 {
			remaining = 0
		}
		written, copyErr := io.Copy(outFile, io.LimitReader(rc, remaining+1))
		outFile.Close()
		rc.Close()
		totalWritten += written
		if copyErr != nil {
			return nil, fmt.Errorf("failed to extract entry %q: %w", f.Name, copyErr)
		}
		if totalWritten > maxUncompressedBytes {
			return nil, fmt.Errorf("zip entry %q: total uncompressed size exceeds limit of %d bytes", f.Name, maxUncompressedBytes)
		}

		// Categorize files
		ext := strings.ToLower(filepath.Ext(f.Name))
		switch ext {
		case ".osu":
			beatmap, err := ParseBeatmapFile(savePath)
			if err != nil {
				fmt.Fprintf(os.Stderr, "Warning: failed to parse beatmap %s: %v\n", f.Name, err)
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
			imagePaths = append(imagePaths, savePath)
			if result.BgImagePath == "" {
				result.BgImagePath = savePath
			}
		}
	}

	if len(result.Beatmaps) == 0 {
		return nil, fmt.Errorf("no mania beatmaps found in .osz file")
	}

	// Background image: prefer the file named by any beatmap's
	// BackgroundImage; fall back to the first extracted image.
	for _, beatmap := range result.Beatmaps {
		if beatmap.BackgroundImage == "" {
			continue
		}
		normalized := strings.ReplaceAll(beatmap.BackgroundImage, "\\", "/")
		candidate := filepath.Join(extractPath, filepath.FromSlash(path.Clean(normalized)))
		if IsPathWithinDir(extractPath, candidate) {
			if info, err := os.Stat(candidate); err == nil && !info.IsDir() {
				result.BgImagePath = candidate
				break
			}
		}
		// Fall back to matching by base name among extracted images.
		base := path.Base(normalized)
		matched := false
		for _, img := range imagePaths {
			if filepath.Base(img) == base {
				result.BgImagePath = img
				matched = true
				break
			}
		}
		if matched {
			break
		}
	}

	// Match audio file to first beatmap
	if result.AudioPath == "" && result.Beatmaps[0].AudioFilename != "" {
		audioPath := filepath.Join(extractPath, result.Beatmaps[0].AudioFilename)
		if IsPathWithinDir(extractPath, audioPath) {
			if _, err := os.Stat(audioPath); err == nil {
				result.AudioPath = audioPath
			}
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
