// Package cli implements the info / analyze / validate subcommands.
package cli

import (
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"sync"
	"text/tabwriter"

	"osu-player/osu"
)

const usageText = `osu!mania player

Usage:
  osu-player [file.osz]                 play a beatmap (existing playback mode)
  osu-player info <file.osu|file.osz> [--json]
  osu-player analyze <file|dir> [more...] [--json] [--jobs N]
  osu-player validate <file|dir> [more...] [--json]

Subcommands:
  info       show metadata, key count, BPM, duration, notes, hold ratio, NPS
  analyze    same statistics; a directory is parsed concurrently and printed as a summary table
  validate   check beatmaps for errors and warnings (exit code 1 if any error)

Flags may appear before or after the paths. Use "osu-player <subcommand> -h" for details.
`

// IsSubcommand reports whether arg names a CLI subcommand.
func IsSubcommand(arg string) bool {
	switch arg {
	case "info", "analyze", "validate":
		return true
	}
	return false
}

// Run executes a subcommand and returns the process exit code.
func Run(args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		fmt.Fprint(stderr, usageText)
		return 2
	}
	switch args[0] {
	case "info":
		return runInfo(args[1:], stdout, stderr)
	case "analyze":
		return runAnalyze(args[1:], stdout, stderr)
	case "validate":
		return runValidate(args[1:], stdout, stderr)
	case "help", "-h", "--help":
		fmt.Fprint(stdout, usageText)
		return 0
	}
	fmt.Fprintf(stderr, "unknown subcommand %q\n%s", args[0], usageText)
	return 2
}

// chartReport is the per-chart output record.
type chartReport struct {
	Source  string         `json:"source"`
	Name    string         `json:"name"`
	Title   string         `json:"title"`
	Artist  string         `json:"artist"`
	Creator string         `json:"creator"`
	Version string         `json:"version"`
	Mode    int            `json:"mode"`
	Audio   string         `json:"audio_filename"`
	Stats   osu.ChartStats `json:"stats"`
	Issues  []osu.Issue    `json:"issues,omitempty"`
	Valid   bool           `json:"valid"`
	Error   string         `json:"error,omitempty"`
}

// fileReport groups charts that came from one input file.
type fileReport struct {
	Path   string        `json:"path"`
	Charts []chartReport `json:"charts"`
	Error  string        `json:"error,omitempty"`
}

func reportFile(path string) fileReport {
	fr := fileReport{Path: path}
	charts, err := osu.LoadCharts(path)
	if err != nil {
		fr.Error = err.Error()
		return fr
	}
	for _, c := range charts {
		cr := chartReport{Source: path, Name: c.Name}
		issues := osu.ValidateChart(c)
		cr.Issues = issues
		cr.Valid = !osu.HasErrors(issues)
		if c.Err != nil {
			cr.Error = c.Err.Error()
		} else if c.Beatmap != nil {
			b := c.Beatmap
			cr.Title, cr.Artist, cr.Creator, cr.Version = b.Title, b.Artist, b.Creator, b.Version
			cr.Mode, cr.Audio = b.Mode, b.AudioFilename
			cr.Stats = osu.ComputeStats(b)
		}
		fr.Charts = append(fr.Charts, cr)
	}
	return fr
}

func (fr fileReport) failed() bool {
	if fr.Error != "" {
		return true
	}
	for _, c := range fr.Charts {
		if !c.Valid {
			return true
		}
	}
	return false
}

func newFlagSet(name string, stderr io.Writer) *flag.FlagSet {
	fs := flag.NewFlagSet(name, flag.ContinueOnError)
	fs.SetOutput(stderr)
	return fs
}

// parseArgs allows flags to be mixed with positional arguments.
func parseArgs(fs *flag.FlagSet, args []string) ([]string, error) {
	var positional []string
	for {
		if err := fs.Parse(args); err != nil {
			return nil, err
		}
		rest := fs.Args()
		if len(rest) == 0 {
			return positional, nil
		}
		positional = append(positional, rest[0])
		args = rest[1:]
	}
}

func writeJSON(w io.Writer, v any) error {
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	enc.SetEscapeHTML(false)
	return enc.Encode(v)
}

func formatDuration(ms int) string {
	if ms < 0 {
		ms = 0
	}
	m := ms / 60000
	s := (ms % 60000) / 1000
	milli := ms % 1000
	return fmt.Sprintf("%d:%02d.%03d", m, s, milli)
}

func runInfo(args []string, stdout, stderr io.Writer) int {
	fs := newFlagSet("info", stderr)
	jsonOut := fs.Bool("json", false, "output JSON")
	paths, err := parseArgs(fs, args)
	if err != nil {
		return 2
	}
	if len(paths) == 0 {
		fmt.Fprintln(stderr, "usage: osu-player info <file.osu|file.osz> [--json]")
		return 2
	}
	reports := make([]fileReport, 0, len(paths))
	code := 0
	for _, p := range paths {
		fr := reportFile(p)
		if fr.Error != "" {
			code = 1
		}
		reports = append(reports, fr)
	}
	if *jsonOut {
		var v any = reports
		if len(reports) == 1 {
			v = reports[0]
		}
		if err := writeJSON(stdout, v); err != nil {
			fmt.Fprintln(stderr, err)
			return 1
		}
		return code
	}
	for _, fr := range reports {
		if fr.Error != "" {
			fmt.Fprintf(stderr, "%s: %s\n", fr.Path, fr.Error)
			continue
		}
		for i, c := range fr.Charts {
			if i > 0 || len(reports) > 1 {
				fmt.Fprintln(stdout)
			}
			printChart(stdout, c)
		}
	}
	return code
}

func printChart(w io.Writer, c chartReport) {
	fmt.Fprintf(w, "File:        %s\n", c.Source)
	if c.Name != filepath.Base(c.Source) {
		fmt.Fprintf(w, "Chart:       %s\n", c.Name)
	}
	if c.Error != "" {
		fmt.Fprintf(w, "Error:       %s\n", c.Error)
		return
	}
	s := c.Stats
	fmt.Fprintf(w, "Title:       %s\n", c.Title)
	fmt.Fprintf(w, "Artist:      %s\n", c.Artist)
	fmt.Fprintf(w, "Creator:     %s\n", c.Creator)
	fmt.Fprintf(w, "Difficulty:  %s\n", c.Version)
	fmt.Fprintf(w, "Mode:        %d\n", c.Mode)
	fmt.Fprintf(w, "Audio:       %s\n", c.Audio)
	fmt.Fprintf(w, "Keys:        %dK\n", s.Keys)
	if s.BPMChanges > 1 && s.BPMMin != s.BPMMax {
		fmt.Fprintf(w, "BPM:         %.2f (min %.2f, max %.2f)\n", s.BPM, s.BPMMin, s.BPMMax)
	} else {
		fmt.Fprintf(w, "BPM:         %.2f\n", s.BPM)
	}
	fmt.Fprintf(w, "Duration:    %s (%d ms)\n", formatDuration(s.DurationMs), s.DurationMs)
	fmt.Fprintf(w, "Notes:       %d\n", s.Notes)
	fmt.Fprintf(w, "Long notes:  %d (%.1f%%)\n", s.Holds, s.HoldRatio*100)
	fmt.Fprintf(w, "NPS peak:    %.2f\n", s.NPSPeak)
	fmt.Fprintf(w, "NPS average: %.2f\n", s.NPSAvg)
}

// collectInputs expands directories into the .osu/.osz files they contain (recursively).
func collectInputs(paths []string) ([]string, []string) {
	var files, errs []string
	seen := map[string]bool{}
	add := func(p string) {
		if !seen[p] {
			seen[p] = true
			files = append(files, p)
		}
	}
	for _, p := range paths {
		info, err := os.Stat(p)
		if err != nil {
			errs = append(errs, fmt.Sprintf("%s: %v", p, err))
			continue
		}
		if !info.IsDir() {
			add(p)
			continue
		}
		var found []string
		walkErr := filepath.WalkDir(p, func(path string, d fs.DirEntry, err error) error {
			if err != nil {
				errs = append(errs, fmt.Sprintf("%s: %v", path, err))
				return nil
			}
			if d.IsDir() {
				return nil
			}
			switch strings.ToLower(filepath.Ext(path)) {
			case ".osu", ".osz":
				found = append(found, path)
			}
			return nil
		})
		if walkErr != nil {
			errs = append(errs, fmt.Sprintf("%s: %v", p, walkErr))
		}
		sort.Strings(found)
		for _, f := range found {
			add(f)
		}
	}
	return files, errs
}

// parseConcurrent parses files with a worker pool and returns reports in input order.
func parseConcurrent(files []string, jobs int) []fileReport {
	if jobs < 1 {
		jobs = 1
	}
	if jobs > len(files) && len(files) > 0 {
		jobs = len(files)
	}
	reports := make([]fileReport, len(files))
	idx := make(chan int)
	var wg sync.WaitGroup
	for w := 0; w < jobs; w++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := range idx {
				reports[i] = safeReport(files[i])
			}
		}()
	}
	for i := range files {
		idx <- i
	}
	close(idx)
	wg.Wait()
	return reports
}

func safeReport(path string) (fr fileReport) {
	defer func() {
		if r := recover(); r != nil {
			fr = fileReport{Path: path, Error: fmt.Sprintf("internal error: %v", r)}
		}
	}()
	return reportFile(path)
}

func runBatch(name string, args []string, stdout, stderr io.Writer, validate bool) int {
	fs := newFlagSet(name, stderr)
	jsonOut := fs.Bool("json", false, "output JSON")
	jobs := fs.Int("jobs", runtime.NumCPU(), "number of concurrent workers")
	paths, err := parseArgs(fs, args)
	if err != nil {
		return 2
	}
	if len(paths) == 0 {
		fmt.Fprintf(stderr, "usage: osu-player %s <file|dir> [more...] [--json] [--jobs N]\n", name)
		return 2
	}
	if *jobs < 1 {
		fmt.Fprintln(stderr, "--jobs must be >= 1")
		return 2
	}
	files, inputErrs := collectInputs(paths)
	reports := parseConcurrent(files, *jobs)

	code := 0
	if len(inputErrs) > 0 || len(files) == 0 {
		code = 1
	}
	for _, fr := range reports {
		if fr.Error != "" || (validate && fr.failed()) {
			code = 1
		}
		if !validate && fr.Error == "" {
			// analyze: a container that parsed but holds an unparsable chart is still reported.
			for _, c := range fr.Charts {
				if c.Error != "" {
					code = 1
				}
			}
		}
	}

	if *jsonOut {
		out := struct {
			Files  []fileReport `json:"files"`
			Errors []string     `json:"errors,omitempty"`
		}{reports, inputErrs}
		if out.Files == nil {
			out.Files = []fileReport{}
		}
		if err := writeJSON(stdout, out); err != nil {
			fmt.Fprintln(stderr, err)
			return 1
		}
		return code
	}

	for _, e := range inputErrs {
		fmt.Fprintln(stderr, e)
	}
	if len(files) == 0 {
		fmt.Fprintln(stderr, "no .osu or .osz files found")
		return code
	}

	if validate {
		printValidation(stdout, reports)
	} else {
		printTable(stdout, reports)
	}
	return code
}

func runAnalyze(args []string, stdout, stderr io.Writer) int {
	return runBatch("analyze", args, stdout, stderr, false)
}

func runValidate(args []string, stdout, stderr io.Writer) int {
	return runBatch("validate", args, stdout, stderr, true)
}

func printTable(w io.Writer, reports []fileReport) {
	tw := tabwriter.NewWriter(w, 0, 0, 2, ' ', 0)
	fmt.Fprintln(tw, "FILE\tCHART\tTITLE\tKEYS\tBPM\tDURATION\tNOTES\tLN%\tNPS AVG\tNPS PEAK\tSTATUS")
	files, charts, failed, notes := 0, 0, 0, 0
	for _, fr := range reports {
		files++
		if fr.Error != "" {
			failed++
			fmt.Fprintf(tw, "%s\t-\t-\t-\t-\t-\t-\t-\t-\t-\tERROR: %s\n", fr.Path, fr.Error)
			continue
		}
		for _, c := range fr.Charts {
			charts++
			if c.Error != "" {
				failed++
				fmt.Fprintf(tw, "%s\t%s\t-\t-\t-\t-\t-\t-\t-\t-\tERROR: %s\n", fr.Path, c.Name, c.Error)
				continue
			}
			s := c.Stats
			status := "ok"
			if !c.Valid {
				status = "invalid"
				failed++
			}
			notes += s.Notes
			fmt.Fprintf(tw, "%s\t%s\t%s\t%dK\t%.1f\t%s\t%d\t%.1f\t%.2f\t%.0f\t%s\n",
				fr.Path, c.Name, c.Title, s.Keys, s.BPM, formatDuration(s.DurationMs), s.Notes, s.HoldRatio*100, s.NPSAvg, s.NPSPeak, status)
		}
	}
	tw.Flush()
	fmt.Fprintf(w, "\n%d file(s), %d chart(s), %d note(s), %d failed\n", files, charts, notes, failed)
}

func printValidation(w io.Writer, reports []fileReport) {
	okCount, badCount := 0, 0
	for _, fr := range reports {
		if fr.Error != "" {
			badCount++
			fmt.Fprintf(w, "FAIL %s\n  error: %s\n", fr.Path, fr.Error)
			continue
		}
		for _, c := range fr.Charts {
			label := fr.Path
			if c.Name != filepath.Base(fr.Path) {
				label = fr.Path + " :: " + c.Name
			}
			if c.Valid {
				okCount++
				fmt.Fprintf(w, "OK   %s\n", label)
			} else {
				badCount++
				fmt.Fprintf(w, "FAIL %s\n", label)
			}
			for _, is := range c.Issues {
				fmt.Fprintf(w, "  %s: %s\n", is.Level, is.Message)
			}
		}
	}
	fmt.Fprintf(w, "\n%d valid, %d invalid\n", okCount, badCount)
}
