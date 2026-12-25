package audio

import (
	"fmt"
	"io"
	"os"
	"strings"
	"time"

	"github.com/hajimehoshi/ebiten/v2/audio"
	"github.com/hajimehoshi/ebiten/v2/audio/mp3"
	"github.com/hajimehoshi/ebiten/v2/audio/vorbis"
	"github.com/hajimehoshi/ebiten/v2/audio/wav"
)

// PlayStatus represents the current playback status
type PlayStatus int

const (
	StatusStopped PlayStatus = iota
	StatusPlaying
	StatusPaused
)

// Player handles audio playback
type Player struct {
	audioContext *audio.Context
	audioPlayer  *audio.Player
	status       PlayStatus
	sampleRate   int
	duration     time.Duration
	volume       float64
	audioFile    *os.File  // Keep file open for streaming decoders
	offset       float64   // seconds, added to the underlying player position
	wall         wallClock // WASM only: wall-clock fallback position
}

// SharedContext returns the process-wide audio context, creating it on
// first use. Ebitengine allows only one audio.Context per process
// (NewContext panics otherwise), so playback mode, game mode and any
// chart reloaded later (for example a file dropped into the WASM page)
// must all share it.
func SharedContext() *audio.Context {
	if c := audio.CurrentContext(); c != nil {
		return c
	}
	return audio.NewContext(44100)
}

// NewPlayer creates a new audio player
func NewPlayer(audioContext *audio.Context) *Player {
	return &Player{
		audioContext: audioContext,
		status:       StatusStopped,
		volume:       1.0,
	}
}

// durationFromPCMBytes converts a total PCM byte count to a duration.
// PCM frames are stereo 16-bit (4 bytes per frame), so
// duration = totalBytes / (sampleRate * 4) seconds.
// Non-positive inputs yield 0.
func durationFromPCMBytes(totalBytes int64, sampleRate int) time.Duration {
	if totalBytes <= 0 || sampleRate <= 0 {
		return 0
	}
	const bytesPerFrame = 4
	return time.Duration(totalBytes) * time.Second / (time.Duration(sampleRate) * bytesPerFrame)
}

func clampVolume(volume float64) float64 {
	if volume < 0 {
		return 0
	}
	if volume > 1 {
		return 1
	}
	return volume
}

// Load loads an audio file
func (p *Player) Load(filePath string) error {
	if p.audioContext == nil {
		return fmt.Errorf("audio context is nil")
	}

	// Stop any current playback, close previous file, and clear metadata.
	p.Stop()
	p.duration = 0
	p.sampleRate = 0

	file, err := os.Open(filePath)
	if err != nil {
		return fmt.Errorf("failed to open audio file: %w", err)
	}

	sampleRate := p.audioContext.SampleRate()

	// Decode based on file extension
	var stream io.ReadSeeker
	lowerPath := strings.ToLower(filePath)

	switch {
	case strings.HasSuffix(lowerPath, ".mp3"):
		s, err := mp3.DecodeWithSampleRate(sampleRate, file)
		if err != nil {
			file.Close()
			return fmt.Errorf("failed to decode mp3: %w", err)
		}
		stream = s
	case strings.HasSuffix(lowerPath, ".wav"):
		s, err := wav.DecodeWithSampleRate(sampleRate, file)
		if err != nil {
			file.Close()
			return fmt.Errorf("failed to decode wav: %w", err)
		}
		stream = s
	case strings.HasSuffix(lowerPath, ".ogg"):
		s, err := vorbis.DecodeWithSampleRate(sampleRate, file)
		if err != nil {
			file.Close()
			return fmt.Errorf("failed to decode ogg: %w", err)
		}
		stream = s
	default:
		file.Close()
		return fmt.Errorf("unsupported audio format: %s", filePath)
	}

	p.sampleRate = sampleRate

	// Get total duration from the decoded stream.
	// Length() returns the total number of PCM bytes; the sample rate
	// is always the audio context sample rate after resampling.
	if ss, ok := stream.(interface{ Length() int64 }); ok {
		p.duration = durationFromPCMBytes(ss.Length(), sampleRate)
	}

	// Create audio player
	player, err := p.audioContext.NewPlayer(stream)
	if err != nil {
		file.Close()
		return fmt.Errorf("failed to create audio player: %w", err)
	}
	p.audioPlayer = player
	p.audioFile = file // Keep file open for streaming

	// Apply the stored volume to the new player.
	p.SetVolume(p.volume)

	return nil
}

// Play starts or resumes playback
func (p *Player) Play() error {
	if p.audioPlayer == nil {
		return fmt.Errorf("no audio loaded")
	}

	// If playback has reached (or is very near) the end, restart from 0.
	atEnd := p.duration > 0 && p.audioPlayer.Position() >= p.duration-100*time.Millisecond
	if end, ok := p.clockNearEnd(); ok {
		atEnd = end
	}
	if atEnd {
		if err := p.audioPlayer.SetPosition(0); err != nil {
			return fmt.Errorf("failed to rewind audio player: %w", err)
		}
		p.clockSeek(0)
	}

	p.audioPlayer.Play()
	p.status = StatusPlaying
	p.clockPlay()
	return nil
}

// playbackEnded reports whether playback has naturally reached the end:
// only a Playing player with a known duration at or past that duration.
func playbackEnded(status PlayStatus, pos, duration time.Duration) bool {
	return status == StatusPlaying && duration > 0 && pos >= duration
}

// Update syncs a naturally finished playback to Stopped. Paused at the
// end is left untouched. The underlying player is not closed.
func (p *Player) Update() {
	if p == nil || p.audioPlayer == nil {
		return
	}
	if playbackEnded(p.status, p.audioPlayer.Position(), p.duration) {
		p.status = StatusStopped
	}
}

// Pause pauses playback
func (p *Player) Pause() {
	if p.audioPlayer != nil && p.status == StatusPlaying {
		p.audioPlayer.Pause()
		p.status = StatusPaused
		p.clockPause()
	}
}

// Seek seeks to the given position in seconds, clamped to [0, duration].
// The current play/pause status is preserved.
func (p *Player) Seek(seconds float64) error {
	if p.audioPlayer == nil {
		return fmt.Errorf("no audio loaded")
	}

	if seconds < 0 {
		seconds = 0
	}
	// Only clamp above when the duration is known.
	if p.duration > 0 && seconds > p.duration.Seconds() {
		seconds = p.duration.Seconds()
	}

	if err := p.audioPlayer.SetPosition(time.Duration(seconds * float64(time.Second))); err != nil {
		return fmt.Errorf("failed to seek audio player: %w", err)
	}
	p.clockSeek(seconds)
	return nil
}

// Rewind pauses playback and resets the position to 0, keeping the
// underlying player and audio file alive. Status becomes Stopped.
func (p *Player) Rewind() error {
	if p.audioPlayer == nil {
		return fmt.Errorf("no audio loaded")
	}

	p.audioPlayer.Pause()
	if err := p.audioPlayer.SetPosition(0); err != nil {
		return fmt.Errorf("failed to rewind audio player: %w", err)
	}
	p.status = StatusStopped
	p.clockPause()
	p.clockSeek(0)
	return nil
}

// Stop stops playback and fully releases resources: the underlying
// player is closed, then the audio file is closed, and both are nilled.
func (p *Player) Stop() {
	if p.audioPlayer != nil {
		_ = p.audioPlayer.Close()
		p.audioPlayer = nil
	}
	if p.audioFile != nil {
		_ = p.audioFile.Close()
		p.audioFile = nil
	}
	p.status = StatusStopped
	p.clockReset()
}

// SetOffset sets the position offset in seconds added by GetPosition.
func (p *Player) SetOffset(seconds float64) {
	p.offset = seconds
}

// GetOffset returns the position offset in seconds.
func (p *Player) GetOffset() float64 {
	return p.offset
}

// GetPosition returns the current playback position in seconds.
// The underlying audio.Player.Position() is the sole clock; the
// configured offset is added and the result is never negative.
func (p *Player) GetPosition() float64 {
	pos := p.offset
	if wp, ok := p.clockPosition(); ok && p.audioPlayer != nil {
		pos += wp
	} else if p.audioPlayer != nil {
		pos += p.audioPlayer.Position().Seconds()
	}
	if pos < 0 {
		return 0
	}
	return pos
}

// GetDuration returns the total duration in seconds
func (p *Player) GetDuration() float64 {
	if p.duration > 0 {
		return p.duration.Seconds()
	}
	return 0
}

// IsPlaying returns whether the audio is currently playing
func (p *Player) IsPlaying() bool {
	return p.status == StatusPlaying
}

// GetStatus returns the current playback status
func (p *Player) GetStatus() PlayStatus {
	return p.status
}

// SetVolume sets the volume (0.0 to 1.0), clamped to that range
func (p *Player) SetVolume(volume float64) {
	p.volume = clampVolume(volume)
	if p.audioPlayer != nil {
		p.audioPlayer.SetVolume(p.volume)
	}
}

// Close cleans up resources
func (p *Player) Close() {
	p.Stop()
}
