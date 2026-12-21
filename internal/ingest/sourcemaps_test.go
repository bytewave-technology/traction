package ingest

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/traction-analytics/traction/internal/store"
)

type fakeObsStore struct {
	store.ObservabilityStore
	maps     []store.SourceMapRecord
	contents map[string][]byte
}

func (f *fakeObsStore) ListSourceMaps(ctx context.Context, projectID, release string) ([]store.SourceMapRecord, error) {
	return f.maps, nil
}

func (f *fakeObsStore) LoadSourceMapContent(ctx context.Context, projectID, release, filename string) ([]byte, error) {
	return f.contents[filename], nil
}

func encodeVLQ(v int) string {
	var vlq int
	if v < 0 {
		vlq = ((-v) << 1) | 1
	} else {
		vlq = v << 1
	}
	var b strings.Builder
	for {
		digit := vlq & 31
		vlq >>= 5
		if vlq > 0 {
			digit |= 32
		}
		b.WriteByte(vlqAlphabet[digit])
		if vlq == 0 {
			break
		}
	}
	return b.String()
}

func TestParseStackFrames(t *testing.T) {
	stack := strings.Join([]string{
		"TypeError: boom",
		"    at submitOrder (https://cdn.example.com/assets/app.min.js?v=1:1:16)",
		"    at async https://cdn.example.com/assets/app.min.js:2:5",
		"handleClick@https://cdn.example.com/assets/vendor.js#top:12:4",
	}, "\n")
	frames := ParseStackFrames(stack)
	if len(frames) != 3 {
		t.Fatalf("expected 3 frames, got %d: %+v", len(frames), frames)
	}
	if frames[0].Function != "submitOrder" || frames[0].Filename != "https://cdn.example.com/assets/app.min.js" || frames[0].Line != 1 || frames[0].Col != 16 {
		t.Fatalf("unexpected frame 0: %+v", frames[0])
	}
	if frames[1].Line != 2 || frames[1].Col != 5 {
		t.Fatalf("unexpected frame 1: %+v", frames[1])
	}
	if frames[2].Function != "handleClick" || frames[2].Filename != "https://cdn.example.com/assets/vendor.js" || frames[2].Line != 12 || frames[2].Col != 4 {
		t.Fatalf("unexpected frame 2: %+v", frames[2])
	}
}

func TestSymbolicateFramesVLQ(t *testing.T) {
	// Generated line 1 (index 0), col 16 (0-based 15) -> source 0, origLine 42 (0-based 41), origCol 9 (0-based 8), name 0
	seg := encodeVLQ(15) + encodeVLQ(0) + encodeVLQ(41) + encodeVLQ(8) + encodeVLQ(0)
	smJSON, _ := json.Marshal(map[string]any{
		"version":    3,
		"sourceRoot": "src/",
		"sources":    []string{"checkout.ts"},
		"names":      []string{"submitOrder"},
		"mappings":   seg,
	})
	obs := &fakeObsStore{
		maps: []store.SourceMapRecord{{Release: "1.0.0", Filename: "app.min.js.map"}},
		contents: map[string][]byte{
			"app.min.js.map": smJSON,
		},
	}

	in := []store.ErrorFrame{{
		Filename: "https://cdn.example.com/assets/app.min.js",
		Function: "t",
		Line:     1,
		Col:      16,
	}}
	out := SymbolicateFrames(context.Background(), obs, "proj_1", "1.0.0", in)
	if len(out) != 1 {
		t.Fatalf("expected 1 frame, got %d", len(out))
	}
	got := out[0]
	if got.Filename != "src/checkout.ts" || got.Function != "submitOrder" || got.Line != 42 || got.Col != 9 {
		t.Fatalf("expected src/checkout.ts submitOrder 42:9, got %+v", got)
	}
}
