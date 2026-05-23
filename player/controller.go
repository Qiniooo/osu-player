package player

// PlayStatus represents the current playback status
type PlayStatus int

const (
	StatusStopped PlayStatus = iota
	StatusPlaying
	StatusPaused
)

// PlaybackState represents the current state of playback
type PlaybackState struct {
	Status   PlayStatus // Playing, Paused, Stopped
	Position float64    // Current playback position in seconds
	Duration float64    // Total duration in seconds
	Speed    float64    // Playback speed multiplier
}

// PlaybackController defines the interface for controlling playback
type PlaybackController interface {
	// Play starts or resumes playback
	Play() error

	// Pause pauses playback
	Pause() error

	// Stop stops playback and resets position
	Stop() error

	// Seek seeks to a specific position in seconds
	Seek(seconds float64) error

	// SetSpeed sets the playback speed multiplier
	SetSpeed(rate float64) error

	// GetPosition returns the current playback position in seconds
	GetPosition() float64

	// GetDuration returns the total duration in seconds
	GetDuration() float64

	// IsPlaying returns whether playback is active
	IsPlaying() bool

	// GetState returns the full playback state
	GetState() PlaybackState

	// SetVolume sets the volume (0.0 to 1.0)
	SetVolume(volume float64) error

	// GetVolume returns the current volume
	GetVolume() float64
}
