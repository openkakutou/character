package def

import (
	"bytes"
	"strings"
	"testing"
)

// What each [Info] gives is worked out from Ikemen GO's reading (src/char.go:
// 4261 ReadI32, src/common.go:1102-1116, Atoi 191-225, default {320, 240} at
// char.go:3508): the first "localcoord" line of the first [Info] is split on
// commas, each non-empty part is read by Atoi, and a value not given keeps its
// default.
func TestParseReadsTheLocalcoordOfInfoAsIkemenGO(t *testing.T) {
	tests := []struct {
		name  string
		def   string
		width int
		high  int
	}{
		{"absent", "[Info]\nname = \"a\"\n", 320, 240},
		{"two values", "[Info]\nlocalcoord = 854, 480\n", 854, 480},
		{"no space, upper case key", "[Info]\nLocalCoord=640,360\n", 640, 360},
		{"one value", "[Info]\nlocalcoord = 640\n", 640, 240},
		{"comment after", "[Info]\nlocalcoord = 1280, 720 ; hd\n", 1280, 720},
		{"decimals", "[Info]\nlocalcoord = 854.9, 480.2\n", 854, 480},
		{"zero", "[Info]\nlocalcoord = 0, 0\n", 0, 0},
		{"negative", "[Info]\nlocalcoord = -5, -6\n", -5, -6},
		{"text", "[Info]\nlocalcoord = abc\n", 0, 240},
		{"empty width", "[Info]\nlocalcoord = , 480\n", 320, 480},
		{"third value ignored", "[Info]\nlocalcoord = 640, 480, 99\n", 640, 480},
		{"first line wins", "[Info]\nlocalcoord = 854, 480\nlocalcoord = 1280, 720\n", 854, 480},
		{"empty first line wins", "[Info]\nlocalcoord =\nlocalcoord = 1280, 720\n", 320, 240},
		{"name cut at a space", "[Info]\nlocalcoord x = 640, 480\n", 640, 480},
		{"not read from Files", "[Files]\nlocalcoord = 640, 480\n", 320, 240},
		{"first Info only", "[Info]\nname = \"a\"\n[Info]\nlocalcoord = 640, 480\n", 320, 240},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			info, err := Parse(strings.NewReader(tt.def))
			if err != nil {
				t.Fatal(err)
			}
			if info.LocalCoordWidth != tt.width || info.LocalCoordHeight != tt.high {
				t.Errorf("localcoord = %dx%d; want %dx%d", info.LocalCoordWidth, info.LocalCoordHeight, tt.width, tt.high)
			}
		})
	}
}

func TestSerializeEditedLeavesTheLocalcoordAsWritten(t *testing.T) {
	src := "[Info]\nname = \"a\"\nlocalcoord = 854,480 ; hd\n"
	doc, err := ParseDocument(strings.NewReader(src))
	if err != nil {
		t.Fatal(err)
	}
	edited := doc.Info
	edited.Name = "b"
	edited.LocalCoordWidth = 1 // read-only: the editor sends it back, whatever it holds
	var out bytes.Buffer
	if err := doc.SerializeEdited(&out, edited); err != nil {
		t.Fatal(err)
	}
	if want := "[Info]\nname = \"b\"\nlocalcoord = 854,480 ; hd\n"; out.String() != want {
		t.Errorf("SerializeEdited = %q; want %q", out.String(), want)
	}
	out.Reset()
	if err := doc.SerializeEdited(&out, doc.Info); err != nil || out.String() != src {
		t.Errorf("unchanged SerializeEdited = %q, %v; want the source", out.String(), err)
	}
}
