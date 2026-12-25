package textbom

import (
	"bufio"
	"bytes"
	"slices"
	"strings"
	"testing"
)

func TestSplit(t *testing.T) {
	tests := []struct {
		name     string
		in       []byte
		wantMark []byte
		wantText string
	}{
		{"mark then text", []byte("\xef\xbb\xbf[Data]"), []byte{0xef, 0xbb, 0xbf}, "[Data]"},
		{"no mark", []byte("[Data]"), nil, "[Data]"},
		{"empty", nil, nil, ""},
		{"two bytes of a mark", []byte("\xef\xbb"), nil, "\xef\xbb"},
		{"mark not at the start", []byte(" \xef\xbb\xbfx"), nil, " \xef\xbb\xbfx"},
		{"two marks, only the first goes", []byte("\xef\xbb\xbf\xef\xbb\xbfx"), []byte{0xef, 0xbb, 0xbf}, "\xef\xbb\xbfx"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			mark, text := Split(tt.in)
			if !bytes.Equal(mark, tt.wantMark) || string(text) != tt.wantText {
				t.Errorf("Split(%q) = %q, %q; want %q, %q", tt.in, mark, text, tt.wantMark, tt.wantText)
			}
		})
	}
}

func TestReadTextDropsTheMark(t *testing.T) {
	text, err := ReadText(strings.NewReader("\xef\xbb\xbfa"))
	if err != nil || string(text) != "a" {
		t.Errorf("ReadText = %q, %v; want \"a\", nil", text, err)
	}
}

func TestWithMarkWritesTheMarkOnceBeforeTheFirstWrite(t *testing.T) {
	var out bytes.Buffer
	w := WithMark(&out, Mark)
	if out.Len() != 0 {
		t.Fatalf("mark written before any write: %q", out.String())
	}
	w.Write([]byte("a"))
	w.Write([]byte("b"))
	if out.String() != "\xef\xbb\xbfab" {
		t.Errorf("out = %q; want the mark once, then ab", out.String())
	}
}

func TestWithMarkWritesTheMarkForAnEmptyWrite(t *testing.T) {
	var out bytes.Buffer
	WithMark(&out, Mark).Write(nil)
	if out.String() != "\xef\xbb\xbf" {
		t.Errorf("out = %q; want the mark", out.String())
	}
}

func TestLinesReadsALineLongerThan64KiB(t *testing.T) {
	long := strings.Repeat("x", 3<<20)
	scanner := Lines([]byte("a\r\n" + long + "\nb"))
	var got []string
	for scanner.Scan() {
		got = append(got, scanner.Text())
	}
	if len(got) != 3 || got[0] != "a" || got[1] != long || got[2] != "b" {
		t.Errorf("lines = %d; want a, the 3 MiB line, b", len(got))
	}
}

func TestLinesReadsEmptyText(t *testing.T) {
	scanner := Lines(nil)
	if scanner.Scan() {
		t.Error("empty text gave a line")
	}
}

func TestLines_GivesTheLinesBufioGives(t *testing.T) {
	for _, text := range []string{"", "\n", "a", "a\n", "a\r\nb", "\r", "a\r", "a\r\r\n\n b\n\n", "\n\na\rb\n"} {
		var want, got []string
		scanner := bufio.NewScanner(strings.NewReader(text))
		for scanner.Scan() {
			want = append(want, scanner.Text())
		}
		lines := Lines([]byte(text))
		for lines.Scan() {
			got = append(got, lines.Text())
		}
		if !slices.Equal(got, want) {
			t.Errorf("Lines(%q) = %q; want %q", text, got, want)
		}
	}
}
