package audio

import (
	"encoding/binary"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"testing"
	"time"

	eaudio "github.com/hajimehoshi/ebiten/v2/audio"
)

func writeWAV(path string, seconds int, sr int) error {
	n := seconds * sr
	data := make([]byte, 44+n*4)
	copy(data[0:], "RIFF")
	binary.LittleEndian.PutUint32(data[4:], uint32(36+n*4))
	copy(data[8:], "WAVEfmt ")
	binary.LittleEndian.PutUint32(data[16:], 16)
	binary.LittleEndian.PutUint16(data[20:], 1)
	binary.LittleEndian.PutUint16(data[22:], 2)
	binary.LittleEndian.PutUint32(data[24:], uint32(sr))
	binary.LittleEndian.PutUint32(data[28:], uint32(sr*4))
	binary.LittleEndian.PutUint16(data[32:], 4)
	binary.LittleEndian.PutUint16(data[34:], 16)
	copy(data[36:], "data")
	binary.LittleEndian.PutUint32(data[40:], uint32(n*4))
	for i := 0; i < n; i++ {
		v := int16(6000 * math.Sin(2*math.Pi*440*float64(i)/float64(sr)))
		binary.LittleEndian.PutUint16(data[44+i*4:], uint16(v))
		binary.LittleEndian.PutUint16(data[46+i*4:], uint16(v))
	}
	return os.WriteFile(path, data, 0o644)
}

// TestPlaybackPositionAdvancePauseSeek plays synthesized audio through
// the default output (a PulseAudio null sink on the test machine) and
// checks that the position advances, freezes while paused, and lands on
// the seek target. It is skipped when OSU_AUDIO_TEST is not set because
// it needs an audio server and takes several seconds of real time.
func TestPlaybackPositionAdvancePauseSeek(t *testing.T) {
	if os.Getenv("OSU_AUDIO_TEST") == "" {
		t.Skip("set OSU_AUDIO_TEST=1 to run the audio device test")
	}
	p := filepath.Join(t.TempDir(), "tone.wav")
	if err := writeWAV(p, 20, 44100); err != nil {
		t.Fatal(err)
	}
	var logf *os.File
	if lp := os.Getenv("OSU_AUDIO_LOG"); lp != "" {
		var err error
		logf, err = os.Create(lp)
		if err != nil {
			t.Fatal(err)
		}
		defer logf.Close()
	}
	logln := func(format string, a ...any) {
		s := fmt.Sprintf(format, a...)
		t.Log(s)
		if logf != nil {
			fmt.Fprintln(logf, s)
		}
	}

	ctx := eaudio.NewContext(44100)
	pl := NewPlayer(ctx)
	if err := pl.Load(p); err != nil {
		t.Fatal(err)
	}
	defer pl.Close()
	logln("loaded duration=%.3fs", pl.GetDuration())
	if err := pl.Play(); err != nil {
		t.Fatal(err)
	}
	start := time.Now()
	var samples []float64
	for i := 0; i < 14; i++ {
		time.Sleep(250 * time.Millisecond)
		pos := pl.GetPosition()
		samples = append(samples, pos)
		logln("playing wall=%.3fs pos=%.3fs status=%d", time.Since(start).Seconds(), pos, pl.GetStatus())
	}
	if !(samples[len(samples)-1] > samples[0]+0.5) {
		t.Fatalf("position did not advance: %v", samples)
	}

	pl.Pause()
	time.Sleep(200 * time.Millisecond)
	p1 := pl.GetPosition()
	time.Sleep(800 * time.Millisecond)
	p2 := pl.GetPosition()
	logln("paused pos1=%.3fs pos2=%.3fs delta=%.4fs status=%d", p1, p2, p2-p1, pl.GetStatus())
	if math.Abs(p2-p1) > 0.01 {
		t.Fatalf("position moved while paused: %.3f -> %.3f", p1, p2)
	}

	if err := pl.Seek(10); err != nil {
		t.Fatal(err)
	}
	p3 := pl.GetPosition()
	logln("seek(10) while paused pos=%.3fs status=%d", p3, pl.GetStatus())
	if math.Abs(p3-10) > 0.05 {
		t.Fatalf("seek while paused: pos %.3f want 10", p3)
	}
	time.Sleep(500 * time.Millisecond)
	p4 := pl.GetPosition()
	logln("still paused after seek pos=%.3fs", p4)
	if math.Abs(p4-10) > 0.05 {
		t.Fatalf("paused position drifted after seek: %.3f", p4)
	}

	if err := pl.Play(); err != nil {
		t.Fatal(err)
	}
	time.Sleep(700 * time.Millisecond)
	p5 := pl.GetPosition()
	logln("resumed pos=%.3fs status=%d", p5, pl.GetStatus())
	if !(p5 > 10.3 && p5 < 11.2) {
		t.Fatalf("after resume pos %.3f, expected about 10.7", p5)
	}
	if err := pl.Seek(3); err != nil {
		t.Fatal(err)
	}
	p6 := pl.GetPosition()
	logln("seek(3) while playing pos=%.3fs status=%d", p6, pl.GetStatus())
	if math.Abs(p6-3) > 0.1 {
		t.Fatalf("seek while playing: pos %.3f want 3", p6)
	}
	time.Sleep(500 * time.Millisecond)
	p7 := pl.GetPosition()
	logln("playing after seek pos=%.3fs", p7)
	if !(p7 > p6+0.2) {
		t.Fatalf("did not continue after seek: %.3f -> %.3f", p6, p7)
	}
}
