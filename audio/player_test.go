package audio

import (
	"testing"
	"time"
)

func TestV05DurationFromPCMBytes(t *testing.T) {
	tests := []struct {
		name       string
		totalBytes int64
		sampleRate int
		want       time.Duration
	}{
		{"one second at 44100", 44100 * 4, 44100, time.Second},
		{"two seconds at 44100", 44100 * 4 * 2, 44100, 2 * time.Second},
		{"half second at 44100", 44100 * 4 / 2, 44100, 500 * time.Millisecond},
		{"zero bytes", 0, 44100, 0},
		{"negative bytes", -176400, 44100, 0},
		{"zero sample rate", 176400, 0, 0},
		{"negative sample rate", 176400, -44100, 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := durationFromPCMBytes(tt.totalBytes, tt.sampleRate)
			if got != tt.want {
				t.Errorf("durationFromPCMBytes(%d, %d) = %v, want %v", tt.totalBytes, tt.sampleRate, got, tt.want)
			}
		})
	}
}

func TestPlaybackEnded(t *testing.T) {
	tests := []struct {
		name     string
		status   PlayStatus
		pos      time.Duration
		duration time.Duration
		want     bool
	}{
		{"playing at duration", StatusPlaying, 10 * time.Second, 10 * time.Second, true},
		{"playing past duration", StatusPlaying, 11 * time.Second, 10 * time.Second, true},
		{"playing before duration", StatusPlaying, 9 * time.Second, 10 * time.Second, false},
		{"paused at duration", StatusPaused, 10 * time.Second, 10 * time.Second, false},
		{"stopped at duration", StatusStopped, 10 * time.Second, 10 * time.Second, false},
		{"playing zero duration", StatusPlaying, 10 * time.Second, 0, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := playbackEnded(tt.status, tt.pos, tt.duration)
			if got != tt.want {
				t.Errorf("playbackEnded(%v, %v, %v) = %v, want %v", tt.status, tt.pos, tt.duration, got, tt.want)
			}
		})
	}
}

func TestV05PlayerOffsetAndNoPlayer(t *testing.T) {
	p := NewPlayer(nil)

	if err := p.Play(); err == nil {
		t.Error("Play with no audio loaded: want error, got nil")
	}
	if err := p.Seek(1); err == nil {
		t.Error("Seek with no audio loaded: want error, got nil")
	}
	if err := p.Rewind(); err == nil {
		t.Error("Rewind with no audio loaded: want error, got nil")
	}

	p.SetOffset(-2)
	if p.GetOffset() != -2 {
		t.Errorf("GetOffset() = %v, want -2", p.GetOffset())
	}
	if got := p.GetPosition(); got != 0 {
		t.Errorf("GetPosition() with negative offset = %v, want 0", got)
	}

	p.SetOffset(1.5)
	if got := p.GetPosition(); got != 1.5 {
		t.Errorf("GetPosition() with offset 1.5 and no player = %v, want 1.5", got)
	}

	p.SetVolume(2)
	if p.volume != 1 {
		t.Errorf("volume after SetVolume(2) = %v, want clamped 1", p.volume)
	}
	p.SetVolume(-1)
	if p.volume != 0 {
		t.Errorf("volume after SetVolume(-1) = %v, want clamped 0", p.volume)
	}

	// Stop/Close with nothing loaded must be safe.
	p.Stop()
	p.Close()
	if p.GetStatus() != StatusStopped {
		t.Errorf("status after Stop = %v, want Stopped", p.GetStatus())
	}
}
