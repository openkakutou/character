package character

import (
	"encoding/json"
	"os"
	"reflect"
	"sort"
	"strings"
	"testing"
	"time"
)

// TestCorpus_WeightOfTheLoadJSON is opt-in: CHARACTER_WEIGHT_DEFS is a list of .def files separated by ":". For each it
// loads the character and says how many bytes of JSON each field of Character takes, and how long Load and json.Marshal
// take (what the WASM `load` call does), to see what weighs before an app is given less of it at first.
func TestCorpus_WeightOfTheLoadJSON(t *testing.T) {
	defs := os.Getenv("CHARACTER_WEIGHT_DEFS")
	if defs == "" {
		skipOrFailWithoutCorpus(t, "CHARACTER_WEIGHT_DEFS not set")
	}
	for _, def := range strings.Split(defs, ":") {
		start := time.Now()
		c, err := Load(def)
		loaded := time.Since(start)
		if err != nil {
			t.Errorf("%s: %v", def, err)
			continue
		}
		start = time.Now()
		raw, err := json.Marshal(c)
		marshalled := time.Since(start)
		if err != nil {
			t.Fatal(err)
		}
		t.Logf("%s: Load %v, Marshal %v, %d bytes of JSON", def, loaded.Round(time.Millisecond), marshalled.Round(time.Millisecond), len(raw))
		var fields map[string]json.RawMessage
		if err := json.Unmarshal(raw, &fields); err != nil {
			t.Fatal(err)
		}
		type weight struct {
			name string
			size int
		}
		var weights []weight
		for name, value := range fields {
			weights = append(weights, weight{name, len(value)})
		}
		sort.Slice(weights, func(i, j int) bool { return weights[i].size > weights[j].size })
		for _, w := range weights[:min(6, len(weights))] {
			t.Logf("    %-14s %9d bytes (%4.1f%%)", w.name, w.size, 100*float64(w.size)/float64(len(raw)))
		}
		controllers, controllerBytes := 0, 0
		for _, state := range c.States {
			for _, part := range state.Parts {
				if part.CNS == nil {
					continue
				}
				for _, ctrl := range part.CNS.Controllers {
					controllers++
					b, _ := json.Marshal(ctrl)
					controllerBytes += len(b)
				}
			}
		}
		for _, state := range c.StateDefs {
			for _, ctrl := range state.Controllers {
				controllers++
				b, _ := json.Marshal(ctrl)
				controllerBytes += len(b)
			}
		}
		clsn := 0
		for _, a := range c.Animations {
			for _, f := range a.Frames {
				b, _ := json.Marshal(struct{ A, B any }{f.Clsn1, f.Clsn2})
				clsn += len(b)
			}
		}
		t.Logf("    controllers of States: %d, %d bytes; Clsn of the frames: %d bytes; frames: %d; %v", controllers, controllerBytes, clsn, countFrames(c), reflect.TypeOf(c).Name())
	}
}

func countFrames(c *Character) int {
	n := 0
	for _, a := range c.Animations {
		n += len(a.Frames)
	}
	return n
}
