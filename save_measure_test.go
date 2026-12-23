package character

import (
	"bytes"
	"encoding/json"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"strconv"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/openkakutou/character/air"
	"github.com/openkakutou/character/cmd"
	"github.com/openkakutou/character/cns"
	"github.com/openkakutou/character/def"
)

// This file measures what one editor edit does to a saved file on a real
// collection (backlog item 108). It is opt-in like TestCorpus_SaveRoundTripAndSingleEdit:
// set CHARACTER_CORPUS_DIR to a directory of real characters; set
// CHARACTER_CORPUS_SAMPLE=n to take every nth file of each kind (default: all).
//
// Each edit is made on a model, saved with the original, and the saved bytes
// are compared with the original line by line (a multiset of lines, so a moved
// line counts as unchanged):
//   - noise: lines removed from the original or added beyond the edit's own
//     lines (one changed for a value, a changed count line and a new box
//     line for a box added). A frame that read a Clsn default and needs a
//     list of its own legitimately adds that list; that is all added lines.
//   - removed: original lines beyond the edit's own that are gone from the saved text.
//   - comments: whole-line comments of the original missing from the saved text.
//   - bytes: bytes of original lines absent from the saved text.
//   - high: bytes of the original that are not valid UTF-8 (Shift-JIS) and are gone from the saved text.
//   - readback: the saved text read again does not give the model asked for.
//   - error: the save refused.
// The "json" mode first sends the model through encoding/json, as the WASM host does.

type measureEdit struct {
	name         string
	idealRemoved int // original lines the edit itself changes
	idealAdded   int // lines the edit itself writes
	// apply edits the model of the file in place and reports whether the file has something to edit.
	apply func(model any) bool
}

type measureKind struct {
	ext   string
	edits []measureEdit
	// model returns a model parsed from data; save saves a model; same compares what
	// was read back with what was asked, lossy telling whether the JSON round trip applied.
	model func(data []byte) (any, error)
	save  func(original []byte, model any) ([]byte, error)
	clone func(model any) any // a copy sent through encoding/json
	same  func(readBack []byte, asked any, lossy bool) (read, want any, equal bool)
}

type measureTotal struct {
	files, noisy, noise, maxNoise int
	removed                       int
	comments, bytes, high         int
	readback, errors              int
	example                       string
}

func lineCounts(data []byte) map[string]int {
	counts := map[string]int{}
	for _, l := range strings.SplitAfter(string(data), "\n") {
		counts[l]++
	}
	return counts
}

// measureDiff compares an original with a saved text as multisets of lines.
func measureDiff(original, saved []byte) (removed, added, comments, byteCount, high int) {
	saveCounts := lineCounts(saved)
	origCounts := lineCounts(original)
	for l, c := range origCounts {
		missing := c - saveCounts[l]
		if missing <= 0 {
			continue
		}
		removed += missing
		byteCount += missing * len(l)
		trimmed := strings.TrimSpace(l)
		if strings.HasPrefix(trimmed, ";") {
			comments += missing
		}
	}
	for l, c := range saveCounts {
		extra := c - origCounts[l]
		if extra > 0 {
			added += extra
		}
	}
	if lost := invalidBytes(original) - invalidBytes(saved); lost > 0 {
		high = lost
	}
	return removed, added, comments, byteCount, high
}

// invalidBytes counts the bytes that are not valid UTF-8 (Shift-JIS text, for one).
func invalidBytes(data []byte) int {
	n := 0
	for len(data) > 0 {
		r, size := utf8.DecodeRune(data)
		if r == utf8.RuneError && size == 1 {
			n++
		}
		data = data[size:]
	}
	return n
}

func jsonCopy[T any](model T) T {
	raw, err := json.Marshal(model)
	if err != nil {
		panic(err)
	}
	var out T
	if err := json.Unmarshal(raw, &out); err != nil {
		panic(err)
	}
	return out
}

// noEdit saves the model as it was read: the saved file must be the original.
var noEdit = measureEdit{"no edit", 0, 0, func(any) bool { return true }}

func measureKinds() []measureKind {
	return []measureKind{
		{
			ext: "def",
			edits: []measureEdit{
				noEdit,
				{"definition field", 1, 1, func(m any) bool {
					info := m.(*def.CharacterInfo)
					if info.Author != "" {
						info.Author += "x"
						return true
					}
					if info.Name != "" {
						info.Name += "x"
						return true
					}
					return false
				}},
			},
			model: func(data []byte) (any, error) {
				doc, err := def.ParseDocument(bytes.NewReader(data))
				if err != nil {
					return nil, err
				}
				info := doc.Info
				return &info, nil
			},
			save: func(o []byte, m any) ([]byte, error) { return SerializeDef(o, *m.(*def.CharacterInfo)) },
			clone: func(m any) any {
				c := jsonCopy(*m.(*def.CharacterInfo))
				return &c
			},
			same: func(b []byte, asked any, lossy bool) (any, any, bool) {
				doc, err := def.ParseDocument(bytes.NewReader(b))
				if err != nil {
					return nil, nil, false
				}
				a, w := doc.Info, *asked.(*def.CharacterInfo)
				normalizeCharacterInfoForJSON(&a)
				normalizeCharacterInfoForJSON(&w)
				if lossy {
					a, w = jsonCopy(a), jsonCopy(w)
				}
				return a, w, firstDifference("", reflect.ValueOf(a), reflect.ValueOf(w)) == ""
			},
		},
		{
			ext: "air",
			edits: []measureEdit{
				noEdit,
				{"frame duration", 1, 1, func(m any) bool {
					return editFrame(m, func(f *air.Frame) bool { f.Time++; return true })
				}},
				{"frame sprite", 1, 1, func(m any) bool {
					return editFrame(m, func(f *air.Frame) bool { f.Image++; return f.Pose == nil })
				}},
				{"frame offset", 1, 1, func(m any) bool {
					return editFrame(m, func(f *air.Frame) bool { f.X++; return f.Pose == nil })
				}},
				{"box changed", 1, 1, func(m any) bool {
					return editFrame(m, func(f *air.Frame) bool {
						if len(f.Clsn2) == 0 {
							return false
						}
						f.Clsn2[0].Right++
						return true
					})
				}},
				{"box added", 1, 2, func(m any) bool {
					return editFrame(m, func(f *air.Frame) bool {
						if len(f.Clsn2) == 0 {
							return false
						}
						f.Clsn2 = append(f.Clsn2, air.ClsnBox{Left: -5, Top: -50, Right: 5, Bottom: 0})
						return true
					})
				}},
			},
			model: func(data []byte) (any, error) {
				doc, err := air.ParseDocument(bytes.NewReader(data))
				if err != nil {
					return nil, err
				}
				anims := doc.Animations
				return &anims, nil
			},
			save: func(o []byte, m any) ([]byte, error) { return SerializeAir(o, *m.(*[]air.Animation)) },
			clone: func(m any) any {
				c := jsonCopy(*m.(*[]air.Animation))
				return &c
			},
			same: func(b []byte, asked any, lossy bool) (any, any, bool) {
				doc, err := air.ParseDocument(bytes.NewReader(b))
				if err != nil {
					return nil, nil, false
				}
				a := normalizeAnimationsForJSON(doc.Animations)
				w := normalizeAnimationsForJSON(*asked.(*[]air.Animation))
				if lossy {
					a, w = jsonCopy(a), jsonCopy(w)
				}
				return a, w, firstDifference("", reflect.ValueOf(a), reflect.ValueOf(w)) == ""
			},
		},
		{
			ext: "cmd",
			edits: []measureEdit{
				noEdit,
				{"command time", 1, 1, func(m any) bool {
					return editCommand(m, func(c *cmd.Command) { c.Time++ })
				}},
				{"command input", 1, 1, func(m any) bool {
					return editCommand(m, func(c *cmd.Command) { c.Input += ", z" })
				}},
				{"command name", 1, 1, func(m any) bool {
					return editCommand(m, func(c *cmd.Command) { c.Name += "x" })
				}},
				{"controller parameter", 1, 1, func(m any) bool {
					return editController(m.(*cmd.CommandFile).States, func(c *cns.Controller) bool {
						return editParameter(c)
					})
				}},
				{"controller trigger", 1, 1, func(m any) bool {
					return editController(m.(*cmd.CommandFile).States, editTrigger)
				}},
			},
			model: func(data []byte) (any, error) {
				doc, err := cmd.ParseDocument(bytes.NewReader(data))
				if err != nil {
					return nil, err
				}
				file := doc.File
				return &file, nil
			},
			save: func(o []byte, m any) ([]byte, error) { return SerializeCmd(o, *m.(*cmd.CommandFile)) },
			clone: func(m any) any {
				c := jsonCopy(*m.(*cmd.CommandFile))
				return &c
			},
			same: func(b []byte, asked any, lossy bool) (any, any, bool) {
				doc, err := cmd.ParseDocument(bytes.NewReader(b))
				if err != nil {
					return nil, nil, false
				}
				a := normalizeCommandFileForJSON(doc.File)
				w := normalizeCommandFileForJSON(*asked.(*cmd.CommandFile))
				if lossy {
					a, w = jsonCopy(a), jsonCopy(w)
				}
				return a, w, firstDifference("", reflect.ValueOf(a), reflect.ValueOf(w)) == ""
			},
		},
		{
			ext: "cns",
			edits: []measureEdit{
				noEdit,
				{"controller parameter", 1, 1, func(m any) bool {
					return editController(*m.(*[]cns.StateDef), editParameter)
				}},
				{"controller trigger", 1, 1, func(m any) bool {
					return editController(*m.(*[]cns.StateDef), editTrigger)
				}},
			},
			model: func(data []byte) (any, error) {
				doc, err := cns.ParseDocument(bytes.NewReader(data))
				if err != nil {
					return nil, err
				}
				states := doc.StateDefs
				return &states, nil
			},
			save: func(o []byte, m any) ([]byte, error) { return SerializeCns(o, *m.(*[]cns.StateDef)) },
			clone: func(m any) any {
				c := jsonCopy(*m.(*[]cns.StateDef))
				return &c
			},
			same: func(b []byte, asked any, lossy bool) (any, any, bool) {
				doc, err := cns.ParseDocument(bytes.NewReader(b))
				if err != nil {
					return nil, nil, false
				}
				a := normalizeStateDefsForJSON(doc.StateDefs)
				w := normalizeStateDefsForJSON(*asked.(*[]cns.StateDef))
				if lossy {
					a, w = jsonCopy(a), jsonCopy(w)
				}
				return a, w, firstDifference("", reflect.ValueOf(a), reflect.ValueOf(w)) == ""
			},
		},
	}
}

// editFrame applies change to the first suitable frame of the second half of the file.
func editFrame(m any, change func(*air.Frame) bool) bool {
	anims := *m.(*[]air.Animation)
	for pass := 0; pass < 2; pass++ {
		start := 0
		if pass == 0 {
			start = len(anims) / 2
		}
		for i := start; i < len(anims); i++ {
			for j := range anims[i].Frames {
				if change(&anims[i].Frames[j]) {
					return true
				}
			}
		}
	}
	return false
}

func editCommand(m any, change func(*cmd.Command)) bool {
	file := m.(*cmd.CommandFile)
	if len(file.Commands) == 0 {
		return false
	}
	change(&file.Commands[len(file.Commands)/2])
	return true
}

func editController(states []cns.StateDef, change func(*cns.Controller) bool) bool {
	for pass := 0; pass < 2; pass++ {
		start := 0
		if pass == 0 {
			start = len(states) / 2
		}
		for i := start; i < len(states); i++ {
			for j := range states[i].Controllers {
				if change(&states[i].Controllers[j]) {
					return true
				}
			}
		}
	}
	return false
}

func editParameter(c *cns.Controller) bool {
	keys := make([]string, 0, len(c.Parameters))
	for k := range c.Parameters {
		keys = append(keys, k)
	}
	if len(keys) == 0 {
		return false
	}
	sort.Strings(keys)
	c.Parameters[keys[0]] += "+0"
	return true
}

func editTrigger(c *cns.Controller) bool {
	if len(c.Triggers) == 0 {
		return false
	}
	old := c.Triggers[0]
	c.Triggers[0] += " && 1"
	// TriggerGroups and TriggerLines are read-only copies of the same lines:
	// the model an editor sends back changes them together with Triggers.
	for g := range c.TriggerGroups {
		for i := range c.TriggerGroups[g] {
			if c.TriggerGroups[g][i] == old {
				c.TriggerGroups[g][i] = c.Triggers[0]
			}
		}
	}
	for i := range c.TriggerLines {
		if c.TriggerLines[i].Text == old {
			c.TriggerLines[i].Text = c.Triggers[0]
		}
	}
	return true
}

func TestCorpus_MeasureOneEditSave(t *testing.T) {
	dir := os.Getenv("CHARACTER_CORPUS_DIR")
	if dir == "" {
		t.Skip("CHARACTER_CORPUS_DIR not set")
	}
	sample := 1
	if s := os.Getenv("CHARACTER_CORPUS_SAMPLE"); s != "" {
		n, err := strconv.Atoi(s)
		if err != nil || n < 1 {
			t.Fatalf("CHARACTER_CORPUS_SAMPLE %q is not a positive integer", s)
		}
		sample = n
	}

	kinds := measureKinds()
	files := map[string][]string{}
	err := filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return nil
		}
		ext := strings.ToLower(strings.TrimPrefix(filepath.Ext(path), "."))
		files[ext] = append(files[ext], path)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}

	for _, kind := range kinds {
		paths := files[kind.ext]
		sort.Strings(paths)
		for _, mode := range []string{"direct", "json"} {
			totals := make([]measureTotal, len(kind.edits))
			for p := 0; p < len(paths); p += sample {
				data, err := os.ReadFile(paths[p])
				if err != nil {
					continue
				}
				if _, err := kind.model(data); err != nil {
					continue
				}
				for e, edit := range kind.edits {
					model, _ := kind.model(data)
					if mode == "json" {
						model = kind.clone(model)
					}
					if !edit.apply(model) {
						continue
					}
					tot := &totals[e]
					tot.files++
					saved, err := kind.save(data, model)
					if err != nil {
						tot.errors++
						if tot.example == "" {
							tot.example = paths[p] + ": " + err.Error()
						}
						continue
					}
					removed, added, comments, byteCount, high := measureDiff(data, saved)
					lostLines := max(0, removed-edit.idealRemoved)
					noise := lostLines + max(0, added-edit.idealAdded)
					if noise > 0 {
						tot.noisy++
						tot.noise += noise
						tot.maxNoise = max(tot.maxNoise, noise)
					}
					tot.removed += lostLines
					tot.comments += comments
					tot.bytes += byteCount
					tot.high += high
					read, want, equal := kind.same(saved, model, mode == "json")
					if !equal {
						tot.readback++
						if tot.example == "" {
							tot.example = firstDifference("", reflect.ValueOf(read), reflect.ValueOf(want))
						}
					}
				}
			}
			for e, edit := range kind.edits {
				tot := totals[e]
				t.Logf("%-3s %-6s %-20s files=%d noisy=%d noiseLines=%d maxNoise=%d removed=%d commentsLost=%d bytesChanged=%d highBytesLost=%d readbackDiff=%d errors=%d %s",
					kind.ext, mode, edit.name, tot.files, tot.noisy, tot.noise, tot.maxNoise, tot.removed, tot.comments, tot.bytes, tot.high, tot.readback, tot.errors, tot.example)
			}
		}
	}
}
