package osu

import (
	"bufio"
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"
)

// ParseBeatmapFile parses a .osu file and returns a Beatmap
func ParseBeatmapFile(filepath string) (*Beatmap, error) {
	file, err := os.Open(filepath)
	if err != nil {
		return nil, fmt.Errorf("failed to open beatmap file: %w", err)
	}
	defer file.Close()
	return ParseBeatmap(file)
}

// ParseBeatmap parses .osu content from r. It never panics: an internal
// panic is converted into an error.
func ParseBeatmap(r io.Reader) (beatmap *Beatmap, err error) {
	defer func() {
		if rec := recover(); rec != nil {
			beatmap = nil
			err = fmt.Errorf("internal parser error: %v", rec)
		}
	}()
	if r == nil {
		return nil, fmt.Errorf("nil beatmap reader")
	}

	beatmap = &Beatmap{}
	scanner := bufio.NewScanner(r)
	scanner.Buffer(make([]byte, 0, 64*1024), 1024*1024)
	var currentSection string
	firstLine := true

	for scanner.Scan() {
		rawLine := scanner.Text()
		if firstLine {
			rawLine = strings.TrimPrefix(rawLine, "\ufeff")
			firstLine = false
		}
		line := strings.TrimSpace(rawLine)

		// Skip empty lines and comments
		if line == "" || strings.HasPrefix(line, "//") {
			continue
		}

		// Check for section headers
		if strings.HasPrefix(line, "[") && strings.HasSuffix(line, "]") {
			currentSection = line[1 : len(line)-1]
			continue
		}

		// Parse based on current section
		var parseErr error
		switch currentSection {
		case "General":
			parseErr = parseGeneral(beatmap, line)
		case "Metadata":
			parseMetadata(beatmap, line)
		case "Difficulty":
			parseErr = parseDifficulty(beatmap, line)
		case "Events":
			parseEvents(beatmap, line)
		case "TimingPoints":
			parseErr = parseTimingPoint(beatmap, line)
		case "HitObjects":
			parseErr = parseHitObject(beatmap, line)
		}
		if parseErr != nil {
			return nil, parseErr
		}
	}

	if err := scanner.Err(); err != nil {
		return nil, fmt.Errorf("error reading beatmap file: %w", err)
	}

	// Calculate columns for all hit objects
	keyCount := beatmap.GetKeyCount()
	for i := range beatmap.HitObjects {
		beatmap.HitObjects[i].Column = beatmap.HitObjects[i].GetColumn(keyCount)
	}

	return beatmap, nil
}

func parseGeneral(b *Beatmap, line string) error {
	parts := strings.SplitN(line, ":", 2)
	if len(parts) != 2 {
		return nil
	}
	key := strings.TrimSpace(parts[0])
	value := strings.TrimSpace(parts[1])

	switch key {
	case "AudioFilename":
		b.AudioFilename = value
	case "AudioLeadIn":
		b.AudioLeadIn, _ = strconv.Atoi(value)
	case "PreviewTime":
		b.PreviewTime, _ = strconv.Atoi(value)
	case "Mode":
		mode, err := strconv.Atoi(value)
		if err != nil {
			return fmt.Errorf("invalid Mode %q: %w", value, err)
		}
		b.Mode = mode
	}
	return nil
}

func parseMetadata(b *Beatmap, line string) {
	parts := strings.SplitN(line, ":", 2)
	if len(parts) != 2 {
		return
	}
	key := strings.TrimSpace(parts[0])
	value := strings.TrimSpace(parts[1])

	switch key {
	case "Title":
		b.Title = value
	case "TitleUnicode":
		b.TitleUnicode = value
	case "Artist":
		b.Artist = value
	case "ArtistUnicode":
		b.ArtistUnicode = value
	case "Creator":
		b.Creator = value
	case "Version":
		b.Version = value
	case "BeatmapID":
		b.BeatmapID, _ = strconv.Atoi(value)
	case "BeatmapSetID":
		b.BeatmapSetID, _ = strconv.Atoi(value)
	}
}

func parseDifficulty(b *Beatmap, line string) error {
	parts := strings.SplitN(line, ":", 2)
	if len(parts) != 2 {
		return nil
	}
	key := strings.TrimSpace(parts[0])
	value := strings.TrimSpace(parts[1])

	switch key {
	case "HPDrainRate":
		b.HPDrainRate, _ = strconv.ParseFloat(value, 64)
	case "CircleSize":
		circleSize, err := strconv.ParseFloat(value, 64)
		if err != nil {
			return fmt.Errorf("invalid CircleSize %q: %w", value, err)
		}
		b.CircleSize = circleSize
	case "OverallDifficulty":
		b.OverallDifficulty, _ = strconv.ParseFloat(value, 64)
	case "ApproachRate":
		b.ApproachRate, _ = strconv.ParseFloat(value, 64)
	}
	return nil
}

func parseEvents(b *Beatmap, line string) {
	// Events format: type,starttime,filename,...
	// Only type 0,0 is a background event.
	parts := strings.SplitN(line, ",", 3)
	if len(parts) < 3 {
		return
	}
	if strings.TrimSpace(parts[0]) != "0" || strings.TrimSpace(parts[1]) != "0" {
		return
	}

	rest := strings.TrimSpace(parts[2])
	var bgFile string
	if strings.HasPrefix(rest, "\"") {
		if end := strings.Index(rest[1:], "\""); end >= 0 {
			bgFile = rest[1 : 1+end]
		} else {
			bgFile = strings.Trim(rest, "\"")
		}
	} else {
		bgFile = strings.TrimSpace(strings.SplitN(rest, ",", 2)[0])
	}
	if bgFile != "" {
		b.BackgroundImage = bgFile
	}
}

func parseTimingPoint(b *Beatmap, line string) error {
	parts := strings.Split(line, ",")
	if len(parts) < 2 {
		return nil
	}

	tp := TimingPoint{}
	timeVal, err := strconv.Atoi(strings.TrimSpace(parts[0]))
	if err != nil {
		return fmt.Errorf("invalid TimingPoint time %q: %w", strings.TrimSpace(parts[0]), err)
	}
	tp.Time = timeVal
	beatLength, err := strconv.ParseFloat(strings.TrimSpace(parts[1]), 64)
	if err != nil {
		return fmt.Errorf("invalid TimingPoint beatLength %q: %w", strings.TrimSpace(parts[1]), err)
	}
	tp.BeatLength = beatLength
	// Remaining fields are tolerant: missing/short lines keep zero values.
	if len(parts) > 2 {
		tp.Meter, _ = strconv.Atoi(strings.TrimSpace(parts[2]))
	}
	if len(parts) > 3 {
		tp.SampleSet, _ = strconv.Atoi(strings.TrimSpace(parts[3]))
	}
	if len(parts) > 4 {
		tp.SampleIndex, _ = strconv.Atoi(strings.TrimSpace(parts[4]))
	}
	if len(parts) > 5 {
		tp.Volume, _ = strconv.Atoi(strings.TrimSpace(parts[5]))
	}
	if len(parts) > 6 {
		uninherited, _ := strconv.Atoi(strings.TrimSpace(parts[6]))
		tp.Uninherited = uninherited == 1
	}
	if len(parts) > 7 {
		tp.Effects, _ = strconv.Atoi(strings.TrimSpace(parts[7]))
	}

	b.TimingPoints = append(b.TimingPoints, tp)
	return nil
}

func parseHitObject(b *Beatmap, line string) error {
	parts := strings.Split(line, ",")
	if len(parts) < 5 {
		return nil
	}

	h := HitObject{}
	x, err := strconv.Atoi(strings.TrimSpace(parts[0]))
	if err != nil {
		return fmt.Errorf("invalid HitObject x %q: %w", strings.TrimSpace(parts[0]), err)
	}
	h.X = x
	y, err := strconv.Atoi(strings.TrimSpace(parts[1]))
	if err != nil {
		return fmt.Errorf("invalid HitObject y %q: %w", strings.TrimSpace(parts[1]), err)
	}
	h.Y = y
	timeVal, err := strconv.Atoi(strings.TrimSpace(parts[2]))
	if err != nil {
		return fmt.Errorf("invalid HitObject time %q: %w", strings.TrimSpace(parts[2]), err)
	}
	h.Time = timeVal
	typ, err := strconv.Atoi(strings.TrimSpace(parts[3]))
	if err != nil {
		return fmt.Errorf("invalid HitObject type %q: %w", strings.TrimSpace(parts[3]), err)
	}
	h.Type = typ
	h.HitSound, _ = strconv.Atoi(strings.TrimSpace(parts[4]))

	// Bit 128 of Type marks a mania hold/long note head.
	if h.Type&128 != 0 {
		h.IsHold = true
		if len(parts) < 6 {
			return fmt.Errorf("invalid HitObject hold end time: missing end time field in %q", line)
		}
		extras := strings.Split(parts[5], ":")
		endTime, err := strconv.Atoi(strings.TrimSpace(extras[0]))
		if err != nil {
			return fmt.Errorf("invalid HitObject holdEndTime %q: %w", strings.TrimSpace(extras[0]), err)
		}
		h.HoldEndTime = endTime
	}

	b.HitObjects = append(b.HitObjects, h)
	return nil
}
