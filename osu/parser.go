package osu

import (
	"bufio"
	"fmt"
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

	beatmap := &Beatmap{}
	scanner := bufio.NewScanner(file)
	var currentSection string

	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())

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
		switch currentSection {
		case "General":
			parseGeneral(beatmap, line)
		case "Metadata":
			parseMetadata(beatmap, line)
		case "Difficulty":
			parseDifficulty(beatmap, line)
		case "Events":
			parseEvents(beatmap, line)
		case "TimingPoints":
			parseTimingPoint(beatmap, line)
		case "HitObjects":
			parseHitObject(beatmap, line)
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

func parseGeneral(b *Beatmap, line string) {
	parts := strings.SplitN(line, ":", 2)
	if len(parts) != 2 {
		return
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
		b.Mode, _ = strconv.Atoi(value)
	}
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

func parseDifficulty(b *Beatmap, line string) {
	parts := strings.SplitN(line, ":", 2)
	if len(parts) != 2 {
		return
	}
	key := strings.TrimSpace(parts[0])
	value := strings.TrimSpace(parts[1])

	switch key {
	case "HPDrainRate":
		b.HPDrainRate, _ = strconv.ParseFloat(value, 64)
	case "CircleSize":
		val, _ := strconv.ParseFloat(value, 64)
		b.KeyCount = int(val)
	case "OverallDifficulty":
		b.OverallDifficulty, _ = strconv.ParseFloat(value, 64)
	case "ApproachRate":
		b.ApproachRate, _ = strconv.ParseFloat(value, 64)
	}
}

func parseEvents(b *Beatmap, line string) {
	// Events format: 0,0,"filename.jpg",0,0
	parts := strings.Split(line, ",")
	if len(parts) >= 3 {
		// Background event
		bgFile := strings.Trim(parts[2], "\"")
		if bgFile != "" {
			b.BackgroundImage = bgFile
		}
	}
}

func parseTimingPoint(b *Beatmap, line string) {
	parts := strings.Split(line, ",")
	if len(parts) < 8 {
		return
	}

	tp := TimingPoint{}
	tp.Time, _ = strconv.Atoi(strings.TrimSpace(parts[0]))
	tp.BeatLength, _ = strconv.ParseFloat(strings.TrimSpace(parts[1]), 64)
	tp.Meter, _ = strconv.Atoi(strings.TrimSpace(parts[2]))
	tp.SampleSet, _ = strconv.Atoi(strings.TrimSpace(parts[3]))
	tp.SampleIndex, _ = strconv.Atoi(strings.TrimSpace(parts[4]))
	tp.Volume, _ = strconv.Atoi(strings.TrimSpace(parts[5]))
	uninherited, _ := strconv.Atoi(strings.TrimSpace(parts[6]))
	tp.Uninherited = uninherited == 1
	tp.Effects, _ = strconv.Atoi(strings.TrimSpace(parts[7]))

	b.TimingPoints = append(b.TimingPoints, tp)
}

func parseHitObject(b *Beatmap, line string) {
	parts := strings.Split(line, ",")
	if len(parts) < 5 {
		return
	}

	h := HitObject{}
	h.X, _ = strconv.Atoi(strings.TrimSpace(parts[0]))
	h.Y, _ = strconv.Atoi(strings.TrimSpace(parts[1]))
	h.HitTime, _ = strconv.Atoi(strings.TrimSpace(parts[2]))
	h.Type, _ = strconv.Atoi(strings.TrimSpace(parts[3]))
	h.HitSound, _ = strconv.Atoi(strings.TrimSpace(parts[4]))

	// Check if it's a hold note (type includes 128 for long note head)
	if h.Type&128 != 0 {
		h.IsHold = true
		// Parse hold note end time from extras
		if len(parts) >= 6 {
			extras := strings.Split(parts[5], ":")
			if len(extras) >= 1 {
				endTime, err := strconv.Atoi(strings.TrimSpace(extras[0]))
				if err == nil {
					h.HoldReleaseTime = endTime
					h.HitEndTime = endTime
				}
			}
		}
	}

	b.HitObjects = append(b.HitObjects, h)
}
