package character

import (
	"bytes"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/openkakutou/character/air"
	"github.com/openkakutou/character/cns"
	"github.com/openkakutou/character/internal/textbom"
)

// Opt-in like the other corpus tests: CHARACTER_CORPUS_DIR is a directory of real characters. On every
// .cns, .st and .cmd file the spans cover each line once from the first to the last, and after one edit
// of a state the spans of the other states still have their text.
func TestCorpus_StateSpansCoverTheFileAndSurviveAnEdit(t *testing.T) {
	dir := os.Getenv("CHARACTER_CORPUS_DIR")
	if dir == "" {
		t.Skip("CHARACTER_CORPUS_DIR not set")
	}
	files, bad, edited := 0, 0, 0
	filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		ext := strings.ToLower(filepath.Ext(path))
		if err != nil || d.IsDir() || (ext != ".cns" && ext != ".st" && ext != ".cmd") {
			return nil
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return nil
		}
		spans, err := cns.StateSpans(data)
		if err != nil {
			return nil // a file the parser refuses has no spans
		}
		files++
		_, text := textbom.Split(data)
		lines := splitSpanLines(text)
		next := 1
		for _, s := range spans {
			if s.StartLine != next || s.EndLine < s.StartLine {
				t.Errorf("%s: span %+v does not start at line %d", path, s, next)
				bad++
				return nil
			}
			next = s.EndLine + 1
		}
		if len(lines) > 0 && next-1 != len(lines) {
			t.Errorf("%s: spans end at line %d, the file has %d", path, next-1, len(lines))
			bad++
			return nil
		}
		if ext == ".cmd" || len(spans) == 0 {
			return nil
		}
		checkSpansAfterEdit(t, path, data, spans)
		edited++
		return nil
	})
	t.Logf("%d files, %d with a problem, %d edited and compared", files, bad, edited)
}

// splitSpanLines splits text the way the spans count: CRLF, LF and a lone CR end a line.
func splitSpanLines(text []byte) []string {
	text = bytes.ReplaceAll(text, []byte("\r\n"), []byte("\n"))
	text = bytes.ReplaceAll(text, []byte("\r"), []byte("\n"))
	if len(text) == 0 {
		return nil
	}
	return strings.Split(strings.TrimSuffix(string(text), "\n"), "\n")
}

func checkSpansAfterEdit(t *testing.T, path string, data []byte, spans []cns.Span) {
	t.Helper()
	states, err := readCns(data)
	if err != nil || len(states) == 0 {
		return
	}
	target := len(states) / 2
	if len(states[target].Controllers) == 0 {
		return
	}
	ctrl := &states[target].Controllers[0]
	if len(ctrl.Triggers) == 0 {
		return
	}
	ctrl.Triggers[0] += " && 1"
	for g := range ctrl.TriggerGroups {
		ctrl.TriggerGroups[g] = nil
	}
	saved, err := SerializeCns(data, states)
	if err != nil {
		return
	}
	after, err := cns.StateSpans(saved)
	if err != nil {
		t.Errorf("%s: spans of the saved file: %v", path, err)
		return
	}
	before := stateTexts(data, spans)
	now := stateTexts(saved, after)
	for i := range before {
		if i != target && before[i] != now[i] {
			t.Errorf("%s: the text of state %d changed after an edit of state %d", path, i, target)
			return
		}
	}
}

// stateTexts is the text of each state span, by index among the states.
func stateTexts(data []byte, spans []cns.Span) []string {
	_, text := textbom.Split(data)
	lines := splitSpanLines(text)
	var out []string
	for _, s := range spans {
		if s.Kind == cns.SpanState {
			out = append(out, strings.Join(lines[s.StartLine-1:s.EndLine], "\n"))
		}
	}
	return out
}

// On every .air of the collection the action spans stand on real lines: the header line of each is a
// "[Begin Action" line, each frame line starts with a digit, '-' or Pose3D, each Clsn line is a declaration, and
// every action that has frames of its own has as many frame spans as animation frames.
func TestCorpus_ActionSpansStandOnTheLinesTheyName(t *testing.T) {
	dir := os.Getenv("CHARACTER_CORPUS_DIR")
	if dir == "" {
		skipOrFailWithoutCorpus(t, "CHARACTER_CORPUS_DIR not set")
	}
	files, actions, frames := 0, 0, 0
	filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.EqualFold(filepath.Ext(path), ".air") {
			return nil
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return nil
		}
		spans, err := air.ActionSpans(data)
		if err != nil {
			return nil
		}
		doc, _ := air.ParseDocument(bytes.NewReader(data))
		_, text := textbom.Split(data)
		lines := splitSpanLines(text)
		at := func(n int) string { return strings.ToLower(strings.TrimSpace(lines[n-1])) }
		files++
		for _, s := range spans {
			actions++
			if !strings.HasPrefix(at(s.HeaderLine), "[begin action") {
				t.Errorf("%s: action %d header line %d is %q", path, s.Number, s.HeaderLine, at(s.HeaderLine))
				return nil
			}
			if len(s.Frames) > 0 && len(s.Frames) != len(doc.Animations[s.Index].Frames) {
				t.Errorf("%s: action %d has %d frame spans for %d frames", path, s.Number, len(s.Frames), len(doc.Animations[s.Index].Frames))
				return nil
			}
			for _, f := range s.Frames {
				frames++
				l := at(f.Line)
				if l == "" || !(l[0] == '-' || l[0] >= '0' && l[0] <= '9' || strings.HasPrefix(l, "pose3d")) {
					t.Errorf("%s: frame line %d is %q", path, f.Line, l)
					return nil
				}
				for _, c := range f.Clsn {
					if !strings.HasPrefix(at(c.Line), "clsn") {
						t.Errorf("%s: Clsn line %d is %q", path, c.Line, at(c.Line))
						return nil
					}
				}
			}
		}
		return nil
	})
	t.Logf("%d files, %d actions, %d frames checked", files, actions, frames)
}
