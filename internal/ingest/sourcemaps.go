package ingest

import (
	"context"
	"encoding/json"
	"path"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"github.com/traction-analytics/traction/internal/store"
)

var (
	// V8/Node/Chrome: "    at funcName (https://example.com/app.js:12:34)" or "    at https://example.com/app.js:12:34"
	reV8WithParen = regexp.MustCompile(`^\s*at\s+(?:async\s+)?(.+?)\s+\((.+?):(\d+):(\d+)\)\s*$`)
	reV8Bare      = regexp.MustCompile(`^\s*at\s+(?:async\s+)?(.+?):(\d+):(\d+)\s*$`)
	// Firefox/Safari: "funcName@https://example.com/app.js:12:34" or "@https://example.com/app.js:12:34"
	reSpider = regexp.MustCompile(`^\s*(.*?)@(.+?):(\d+):(\d+)\s*$`)
	// Fallback: "app.js:12:34" or "app.js:12"
	reSimpleLoc = regexp.MustCompile(`^\s*(.+?\.[a-zA-Z0-9]+):(\d+)(?::(\d+))?\s*$`)
)

// ParseStackFrames extracts structured frames from JS/V8, Firefox/Safari, or simple stack strings.
func ParseStackFrames(stack string) []store.ErrorFrame {
	if strings.TrimSpace(stack) == "" {
		return nil
	}
	lines := strings.Split(stack, "\n")
	frames := make([]store.ErrorFrame, 0, min(len(lines), 30))
	for _, raw := range lines {
		if len(frames) >= 30 {
			break
		}
		if m := reV8WithParen.FindStringSubmatch(raw); m != nil {
			ln, _ := strconv.Atoi(m[3])
			col, _ := strconv.Atoi(m[4])
			frames = append(frames, store.ErrorFrame{
				Function: strings.TrimSpace(m[1]),
				Filename: cleanFrameFile(m[2]),
				Line:     ln,
				Col:      col,
			})
			continue
		}
		if m := reV8Bare.FindStringSubmatch(raw); m != nil {
			ln, _ := strconv.Atoi(m[2])
			col, _ := strconv.Atoi(m[3])
			frames = append(frames, store.ErrorFrame{
				Filename: cleanFrameFile(m[1]),
				Line:     ln,
				Col:      col,
			})
			continue
		}
		if m := reSpider.FindStringSubmatch(raw); m != nil {
			ln, _ := strconv.Atoi(m[3])
			col, _ := strconv.Atoi(m[4])
			frames = append(frames, store.ErrorFrame{
				Function: strings.TrimSpace(m[1]),
				Filename: cleanFrameFile(m[2]),
				Line:     ln,
				Col:      col,
			})
			continue
		}
		if m := reSimpleLoc.FindStringSubmatch(raw); m != nil {
			ln, _ := strconv.Atoi(m[2])
			col := 0
			if m[3] != "" {
				col, _ = strconv.Atoi(m[3])
			}
			frames = append(frames, store.ErrorFrame{
				Filename: cleanFrameFile(m[1]),
				Line:     ln,
				Col:      col,
			})
		}
	}
	return frames
}

func cleanFrameFile(f string) string {
	f = strings.TrimSpace(f)
	if idx := strings.IndexAny(f, "?#"); idx > 0 {
		f = f[:idx]
	}
	return f
}

// --- Source Map v3 VLQ decoder & symbolicator (zero dependencies) ---

type sourceMapV3 struct {
	Version    int      `json:"version"`
	File       string   `json:"file"`
	SourceRoot string   `json:"sourceRoot"`
	Sources    []string `json:"sources"`
	Names      []string `json:"names"`
	Mappings   string   `json:"mappings"`
}

type mappingSeg struct {
	genCol  int
	srcIdx  int
	origLn  int // 0-based
	origCol int // 0-based
	nameIdx int // -1 if absent
}

type parsedSourceMap struct {
	sourceRoot string
	sources    []string
	names      []string
	lines      [][]mappingSeg // indexed by 0-based generated line
}

const vlqAlphabet = "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789+/"

var vlqTable = func() [128]int {
	var t [128]int
	for i := range t {
		t[i] = -1
	}
	for i := 0; i < len(vlqAlphabet); i++ {
		t[vlqAlphabet[i]] = i
	}
	return t
}()

func decodeVLQ(s string, pos *int) (int, bool) {
	result := 0
	shift := 0
	for {
		if *pos >= len(s) {
			return 0, false
		}
		ch := s[*pos]
		*pos++
		if ch >= 128 || vlqTable[ch] < 0 {
			return 0, false
		}
		digit := vlqTable[ch]
		continuation := (digit & 32) != 0
		digit &= 31
		result += digit << shift
		shift += 5
		if !continuation {
			neg := (result & 1) == 1
			val := result >> 1
			if neg {
				return -val, true
			}
			return val, true
		}
		if shift > 30 {
			return 0, false
		}
	}
}

func parseSourceMapV3(raw []byte) (*parsedSourceMap, bool) {
	var sm sourceMapV3
	if err := json.Unmarshal(raw, &sm); err != nil || sm.Version != 3 || sm.Mappings == "" {
		return nil, false
	}
	lineStrs := strings.Split(sm.Mappings, ";")
	lines := make([][]mappingSeg, len(lineStrs))
	srcIdx, origLn, origCol, nameIdx := 0, 0, 0, 0
	for li, line := range lineStrs {
		if line == "" {
			continue
		}
		genCol := 0
		parts := strings.Split(line, ",")
		segs := make([]mappingSeg, 0, len(parts))
		for _, part := range parts {
			if part == "" {
				continue
			}
			pos := 0
			gcDelta, ok := decodeVLQ(part, &pos)
			if !ok {
				continue
			}
			genCol += gcDelta
			if pos >= len(part) {
				// 1-field segment has no original position
				continue
			}
			sDelta, ok := decodeVLQ(part, &pos)
			if !ok {
				continue
			}
			olDelta, ok := decodeVLQ(part, &pos)
			if !ok {
				continue
			}
			ocDelta, ok := decodeVLQ(part, &pos)
			if !ok {
				continue
			}
			srcIdx += sDelta
			origLn += olDelta
			origCol += ocDelta
			ni := -1
			if pos < len(part) {
				if nDelta, ok := decodeVLQ(part, &pos); ok {
					nameIdx += nDelta
					ni = nameIdx
				}
			}
			segs = append(segs, mappingSeg{
				genCol:  genCol,
				srcIdx:  srcIdx,
				origLn:  origLn,
				origCol: origCol,
				nameIdx: ni,
			})
		}
		if len(segs) > 1 {
			sort.Slice(segs, func(i, j int) bool { return segs[i].genCol < segs[j].genCol })
		}
		lines[li] = segs
	}
	return &parsedSourceMap{
		sourceRoot: sm.SourceRoot,
		sources:    sm.Sources,
		names:      sm.Names,
		lines:      lines,
	}, true
}

func (p *parsedSourceMap) lookup(line1, col1 int) (filename, fn string, origLine1, origCol1 int, ok bool) {
	li := line1 - 1
	if li < 0 || li >= len(p.lines) || len(p.lines[li]) == 0 {
		return "", "", 0, 0, false
	}
	segs := p.lines[li]
	targetCol := max(0, col1-1)
	best := segs[0]
	for _, s := range segs {
		if s.genCol <= targetCol {
			best = s
		} else {
			break
		}
	}
	if best.srcIdx >= 0 && best.srcIdx < len(p.sources) {
		filename = p.sources[best.srcIdx]
		if p.sourceRoot != "" && !strings.HasPrefix(filename, "/") && !strings.Contains(filename, "://") {
			filename = strings.TrimRight(p.sourceRoot, "/") + "/" + filename
		}
	}
	if best.nameIdx >= 0 && best.nameIdx < len(p.names) {
		fn = p.names[best.nameIdx]
	}
	return filename, fn, best.origLn + 1, best.origCol + 1, filename != ""
}

// SymbolicateFrames deminifies frames using uploaded source maps for the given project & release.
func SymbolicateFrames(ctx context.Context, obs store.ObservabilityStore, projectID, release string, frames []store.ErrorFrame) []store.ErrorFrame {
	if obs == nil || release == "" || len(frames) == 0 {
		return frames
	}
	maps, err := obs.ListSourceMaps(ctx, projectID, release)
	if err != nil || len(maps) == 0 {
		return frames
	}

	parsedCache := map[string]*parsedSourceMap{}
	out := make([]store.ErrorFrame, len(frames))
	copy(out, frames)

	for i, f := range out {
		if f.Line <= 0 || f.Filename == "" {
			continue
		}
		matchName := matchSourceMapFilename(f.Filename, maps)
		if matchName == "" {
			continue
		}
		pm, loaded := parsedCache[matchName]
		if !loaded {
			content, err := obs.LoadSourceMapContent(ctx, projectID, release, matchName)
			if err == nil {
				if parsed, ok := parseSourceMapV3(content); ok {
					pm = parsed
				}
			}
			parsedCache[matchName] = pm
		}
		if pm == nil {
			continue
		}
		origFile, origFn, origLn, origCol, ok := pm.lookup(f.Line, f.Col)
		if ok {
			out[i].Filename = origFile
			out[i].Line = origLn
			out[i].Col = origCol
			if origFn != "" {
				out[i].Function = origFn
			}
		}
	}
	return out
}

func matchSourceMapFilename(frameFile string, maps []store.SourceMapRecord) string {
	clean := cleanFrameFile(frameFile)
	base := path.Base(clean)
	for _, m := range maps {
		mf := strings.TrimSuffix(m.Filename, ".map")
		if mf == clean || strings.HasSuffix(clean, mf) || path.Base(mf) == base {
			return m.Filename
		}
	}
	return ""
}
