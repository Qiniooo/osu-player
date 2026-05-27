package osu

// Beatmap represents a parsed osu! beatmap
type Beatmap struct {
	// General
	AudioFilename string
	AudioLeadIn   int
	PreviewTime   int
	Mode          int // 3 = mania

	// Metadata
	Title         string
	TitleUnicode  string
	Artist        string
	ArtistUnicode string
	Creator       string
	Version       string
	BeatmapID     int
	BeatmapSetID  int

	// Difficulty
	HPDrainRate       float64
	KeyCount          int // In mania mode, CircleSize represents the number of keys
	OverallDifficulty float64
	ApproachRate      float64

	// Timing
	TimingPoints []TimingPoint

	// HitObjects
	HitObjects []HitObject

	// Events
	BackgroundImage string
}

// TimingPoint represents a timing point in the beatmap
type TimingPoint struct {
	Time        int     // Start time in milliseconds
	BeatLength  float64 // Milliseconds per beat (negative = inherited)
	Meter       int     // Time signature
	SampleSet   int
	SampleIndex int
	Volume      int
	Uninherited bool // true = uninherited, false = inherited (sliding)
	Effects     int
}

// HitObject represents a hit object in osu!mania
type HitObject struct {
	X               int // X position (determines column)
	Y               int // Y position
	HitTime         int // Hit time in milliseconds
	Type            int // 1=normal, 5=head of hold note, 6=tail of hold note
	HitSound        int
	HitEndTime      int  // For hold notes (long notes), the end time
	Column          int  // Calculated column index (0-based)
	IsHold          bool // Whether this is a hold/long note
	HoldReleaseTime int  // End time (release time) for hold notes
}

// GetKeyCount returns the number of keys for this mania beatmap
func (b *Beatmap) GetKeyCount() int {
	keys := b.KeyCount
	if keys < 1 {
		keys = 4 // default to 4K
	}
	return keys
}

// GetColumn calculates which column a hit object belongs to
func (h *HitObject) GetColumn(keyCount int) int {
	// In osu!mania, the X position determines the column
	// The play field is 512 pixels wide, divided into keyCount columns
	columnWidth := 512 / keyCount
	col := h.X / columnWidth
	if col >= keyCount {
		col = keyCount - 1
	}
	return col
}
