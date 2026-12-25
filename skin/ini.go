package skin

import (
	"bufio"
	"bytes"
	"image/color"
	"strconv"
	"strings"
	"unicode/utf16"
)

// iniFile is a parsed skin.ini. Section names and keys are matched
// case-insensitively, as osu! does. Multiple [Mania] sections are kept
// separately.
type iniFile struct {
	general  map[string]string
	fonts    map[string]string
	mania    []map[string]string
	other    map[string]map[string]string
	problems []string
}

func decodeText(data []byte) string {
	if len(data) >= 2 && data[0] == 0xff && data[1] == 0xfe {
		u := make([]uint16, 0, (len(data)-2)/2)
		for i := 2; i+1 < len(data); i += 2 {
			u = append(u, uint16(data[i])|uint16(data[i+1])<<8)
		}
		return string(utf16.Decode(u))
	}
	if len(data) >= 2 && data[0] == 0xfe && data[1] == 0xff {
		u := make([]uint16, 0, (len(data)-2)/2)
		for i := 2; i+1 < len(data); i += 2 {
			u = append(u, uint16(data[i])<<8|uint16(data[i+1]))
		}
		return string(utf16.Decode(u))
	}
	return string(bytes.TrimPrefix(data, []byte{0xef, 0xbb, 0xbf}))
}

func parseIni(data []byte) *iniFile {
	f := &iniFile{general: map[string]string{}, fonts: map[string]string{}, other: map[string]map[string]string{}}
	sc := bufio.NewScanner(strings.NewReader(decodeText(data)))
	sc.Buffer(make([]byte, 64*1024), 4*1024*1024)
	section := ""
	var cur map[string]string
	lineNo := 0
	for sc.Scan() {
		lineNo++
		line := strings.TrimSpace(sc.Text())
		if line == "" || strings.HasPrefix(line, "//") || strings.HasPrefix(line, ";") {
			continue
		}
		if strings.HasPrefix(line, "[") {
			end := strings.Index(line, "]")
			if end < 0 {
				f.problems = append(f.problems, "line "+strconv.Itoa(lineNo)+": unterminated section header")
				continue
			}
			section = strings.ToLower(strings.TrimSpace(line[1:end]))
			switch section {
			case "general":
				cur = f.general
			case "fonts":
				cur = f.fonts
			case "mania":
				m := map[string]string{}
				f.mania = append(f.mania, m)
				cur = m
			default:
				m := f.other[section]
				if m == nil {
					m = map[string]string{}
					f.other[section] = m
				}
				cur = m
			}
			continue
		}
		k, v, ok := strings.Cut(line, ":")
		if !ok {
			// osu! ignores lines without ':'; record it.
			f.problems = append(f.problems, "line "+strconv.Itoa(lineNo)+": ignored malformed line "+strconv.Quote(trunc(line, 60)))
			continue
		}
		if cur == nil {
			continue
		}
		key := strings.ToLower(strings.TrimSpace(k))
		val := strings.TrimSpace(v)
		if i := strings.Index(val, "//"); i >= 0 && !strings.Contains(val[:i], ":") {
			// keep '//' inside values only if preceded by something odd; strip comments
			val = strings.TrimSpace(val[:i])
		}
		cur[key] = val
	}
	if err := sc.Err(); err != nil {
		f.problems = append(f.problems, "read error: "+err.Error())
	}
	return f
}

func trunc(s string, n int) string {
	if len(s) > n {
		return s[:n] + "..."
	}
	return s
}

func parseColour(s string) (color.RGBA, bool) {
	parts := strings.Split(s, ",")
	if len(parts) < 3 || len(parts) > 4 {
		return color.RGBA{}, false
	}
	var c [4]int
	c[3] = 255
	for i, p := range parts {
		n, err := strconv.Atoi(strings.TrimSpace(p))
		if err != nil || n < 0 || n > 255 {
			return color.RGBA{}, false
		}
		c[i] = n
	}
	return color.RGBA{uint8(c[0]), uint8(c[1]), uint8(c[2]), uint8(c[3])}, true
}

func parseInt(s string) (int, bool) {
	n, err := strconv.Atoi(strings.TrimSpace(s))
	return n, err == nil
}
