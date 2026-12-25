package osu

import (
	"math"
	"sort"
)

// ChartStats holds derived statistics for one beatmap.
type ChartStats struct {
	Keys       int     `json:"keys"`
	BPM        float64 `json:"bpm"` // dominant BPM (longest-lasting uninherited timing)
	BPMMin     float64 `json:"bpm_min"`
	BPMMax     float64 `json:"bpm_max"`
	BPMChanges int     `json:"bpm_changes"` // number of distinct uninherited timing points
	DurationMs int     `json:"duration_ms"` // first note start to last note end
	StartMs    int     `json:"start_ms"`
	EndMs      int     `json:"end_ms"`
	Notes      int     `json:"notes"`
	Holds      int     `json:"holds"`
	HoldRatio  float64 `json:"hold_ratio"` // holds / notes, 0..1
	NPSPeak    float64 `json:"nps_peak"`   // max notes whose start falls in any 1 s window
	NPSAvg     float64 `json:"nps_avg"`    // notes / duration seconds
}

func round3(v float64) float64 {
	if math.IsNaN(v) || math.IsInf(v, 0) {
		return 0
	}
	return math.Round(v*1000) / 1000
}

// noteEnd returns the end time of a hit object (hold end for holds).
func noteEnd(h HitObject) int {
	if h.IsHold && h.HoldEndTime > h.Time {
		return h.HoldEndTime
	}
	return h.Time
}

// ComputeStats derives key count, BPM, duration, note counts and NPS.
// It never panics on empty or unusual beatmaps.
func ComputeStats(b *Beatmap) ChartStats {
	var s ChartStats
	if b == nil {
		return s
	}
	s.Keys = b.GetKeyCount()
	s.Notes = len(b.HitObjects)
	for _, h := range b.HitObjects {
		if h.IsHold {
			s.Holds++
		}
	}
	if s.Notes > 0 {
		s.HoldRatio = round3(float64(s.Holds) / float64(s.Notes))
	}

	// Time span.
	if s.Notes > 0 {
		start := b.HitObjects[0].Time
		end := noteEnd(b.HitObjects[0])
		for _, h := range b.HitObjects[1:] {
			if h.Time < start {
				start = h.Time
			}
			if e := noteEnd(h); e > end {
				end = e
			}
		}
		s.StartMs, s.EndMs = start, end
		if end > start {
			s.DurationMs = end - start
		}
	}

	computeBPM(b, &s)
	computeNPS(b, &s)
	return s
}

type bpmPoint struct {
	time int
	bpm  float64
}

func computeBPM(b *Beatmap, s *ChartStats) {
	var pts []bpmPoint
	for _, tp := range b.TimingPoints {
		// Positive beat length marks an uninherited (BPM) timing point.
		if tp.BeatLength > 0 && !math.IsInf(tp.BeatLength, 0) && !math.IsNaN(tp.BeatLength) {
			bpm := 60000 / tp.BeatLength
			if math.IsInf(bpm, 0) || math.IsNaN(bpm) || bpm <= 0 {
				continue
			}
			pts = append(pts, bpmPoint{tp.Time, bpm})
		}
	}
	if len(pts) == 0 {
		return
	}
	sort.SliceStable(pts, func(i, j int) bool { return pts[i].time < pts[j].time })
	s.BPMChanges = len(pts)
	s.BPMMin, s.BPMMax = pts[0].bpm, pts[0].bpm
	for _, p := range pts {
		s.BPMMin = math.Min(s.BPMMin, p.bpm)
		s.BPMMax = math.Max(s.BPMMax, p.bpm)
	}

	// Weight each timing point by how long it is in effect within the chart.
	chartEnd := s.EndMs
	weights := map[float64]float64{}
	for i, p := range pts {
		segStart := p.time
		if i == 0 && segStart > s.StartMs && s.Notes > 0 {
			segStart = s.StartMs
		}
		segEnd := chartEnd
		if i+1 < len(pts) {
			segEnd = pts[i+1].time
		}
		w := float64(segEnd - segStart)
		if w < 0 {
			w = 0
		}
		weights[round3(p.bpm)] += w
	}
	best := round3(pts[0].bpm)
	bestW := -1.0
	for _, p := range pts {
		k := round3(p.bpm)
		if weights[k] > bestW {
			best, bestW = k, weights[k]
		}
	}
	if bestW <= 0 {
		best = round3(pts[0].bpm)
	}
	s.BPM = best
	s.BPMMin = round3(s.BPMMin)
	s.BPMMax = round3(s.BPMMax)
}

func computeNPS(b *Beatmap, s *ChartStats) {
	n := len(b.HitObjects)
	if n == 0 {
		return
	}
	times := make([]int, n)
	for i, h := range b.HitObjects {
		times[i] = h.Time
	}
	sort.Ints(times)
	peak := 0
	j := 0
	for i := 0; i < n; i++ {
		if j < i {
			j = i
		}
		for j < n && times[j]-times[i] < 1000 {
			j++
		}
		if c := j - i; c > peak {
			peak = c
		}
	}
	s.NPSPeak = float64(peak)
	if s.DurationMs > 0 {
		s.NPSAvg = round3(float64(n) / (float64(s.DurationMs) / 1000))
	} else {
		s.NPSAvg = float64(n)
	}
}
