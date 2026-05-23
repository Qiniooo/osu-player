package audio

import (
	"fmt"
	"io"
	"os"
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
	speed        float64
	volume       float64
	audioFile    *os.File // Keep file open for streaming decoders

	// Track actual playback time ourselves since audio.Player.Current()
	// returns the decoded buffer position (ahead of actual playback)
	playStartTime time.Time
	pausedTime    time.Duration // accumulated time before current pause
}

// NewPlayer creates a new audio player
func NewPlayer(audioContext *audio.Context) *Player {
	return &Player{
		audioContext: audioContext,
		status:       StatusStopped,
		speed:        1.0,
		volume:       1.0,
	}
}

// Load loads an audio file
func (p *Player) Load(filePath string) error {
	// Stop any current playback and close previous file
	p.Stop()

	file, err := os.Open(filePath)
	if err != nil {
		return fmt.Errorf("failed to open audio file: %w", err)
	}

	// Decode based on file extension
	var stream io.ReadSeeker

	switch {
	case len(filePath) > 4 && filePath[len(filePath)-4:] == ".mp3":
		s, err := mp3.Decode(p.audioContext, file)
		if err != nil {
			file.Close()
			return fmt.Errorf("failed to decode mp3: %w", err)
		}
		stream = s
		p.sampleRate = 44100
	case len(filePath) > 4 && filePath[len(filePath)-4:] == ".wav":
		s, err := wav.Decode(p.audioContext, file)
		if err != nil {
			file.Close()
			return fmt.Errorf("failed to decode wav: %w", err)
		}
		stream = s
		p.sampleRate = 44100
	case len(filePath) > 4 && filePath[len(filePath)-4:] == ".ogg":
		s, err := vorbis.Decode(p.audioContext, file)
		if err != nil {
			file.Close()
			return fmt.Errorf("failed to decode ogg: %w", err)
		}
		stream = s
		p.sampleRate = 48000
	default:
		file.Close()
		return fmt.Errorf("unsupported audio format: %s", filePath)
	}

	// Get total duration from the decoded stream
	// Length() returns the total number of PCM bytes (not samples).
	// For stereo 16-bit: bytesPerSample = 2 channels * 2 bytes = 4
	// Duration = totalBytes / (sampleRate * bytesPerSample) seconds
	if ss, ok := stream.(interface{ Length() int64 }); ok {
		totalBytes := ss.Length()
		if totalBytes > 0 {
			// Assume stereo 16-bit PCM (2 channels × 2 bytes = 4 bytes per sample frame)
			const bytesPerFrame = 4
			totalFrames := totalBytes / bytesPerFrame
			p.duration = time.Duration(totalFrames) * time.Second / time.Duration(p.sampleRate)
		}
	}

	// Create audio player
	player, err := audio.NewPlayer(p.audioContext, stream)
	if err != nil {
		file.Close()
		return fmt.Errorf("failed to create audio player: %w", err)
	}
	p.audioPlayer = player
	p.audioFile = file // Keep file open for streaming

	return nil
}

// Play starts or resumes playback
func (p *Player) Play() error {
	if p.audioPlayer == nil {
		return fmt.Errorf("no audio loaded")
	}

	p.audioPlayer.Play()
	p.playStartTime = time.Now()
	p.status = StatusPlaying
	return nil
}

// Pause pauses playback
func (p *Player) Pause() {
	if p.audioPlayer != nil && p.status == StatusPlaying {
		p.audioPlayer.Pause()
		// Accumulate the time that was played
		p.pausedTime += time.Since(p.playStartTime)
		p.status = StatusPaused
	}
}

// Stop stops playback and resets position
func (p *Player) Stop() {
	if p.audioPlayer != nil {
		p.audioPlayer.Pause()
		p.audioPlayer = nil
	}
	// Close the audio file
	if p.audioFile != nil {
		p.audioFile.Close()
		p.audioFile = nil
	}
	p.playStartTime = time.Time{}
	p.pausedTime = 0
	p.status = StatusStopped
}

// SetSpeed sets the playback speed
func (p *Player) SetSpeed(speed float64) {
	p.speed = speed
}

// GetPosition returns the current playback position in seconds.
// Uses wall-clock time instead of audio.Player.Current() because
// Current() returns the decoded buffer position which is ahead of
// actual speaker output, causing desync with beatmap timing.
func (p *Player) GetPosition() float64 {
	if p.status == StatusStopped || p.playStartTime.IsZero() {
		return 0
	}
	if p.status == StatusPaused {
		return p.pausedTime.Seconds()
	}
	// Playing: accumulated paused time + time since last play/resume
	return (p.pausedTime + time.Since(p.playStartTime)).Seconds()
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

// GetSpeed returns the current playback speed
func (p *Player) GetSpeed() float64 {
	return p.speed
}

// SetVolume sets the volume (0.0 to 1.0)
func (p *Player) SetVolume(volume float64) {
	p.volume = volume
	if p.audioPlayer != nil {
		p.audioPlayer.SetVolume(volume)
	}
}

// Close cleans up resources
func (p *Player) Close() {
	p.Stop()
}
