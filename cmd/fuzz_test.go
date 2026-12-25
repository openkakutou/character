package cmd

import (
	"bytes"
	"os"
	"testing"
)

// FuzzDocument feeds arbitrary bytes to the reader, and, when they read, checks that the
// document gives the same bytes back, unedited and through SerializeEdited with its own model.
func FuzzDocument(f *testing.F) {
	for _, seed := range fuzzSeeds() {
		f.Add(seed)
	}
	f.Fuzz(func(t *testing.T, data []byte) {
		doc, err := ParseDocument(bytes.NewReader(data))
		if err != nil {
			return
		}
		var plain bytes.Buffer
		if err := doc.Serialize(&plain); err != nil {
			t.Fatalf("Serialize: %v", err)
		}
		if !bytes.Equal(plain.Bytes(), data) {
			t.Fatalf("Serialize gave %q for %q", plain.Bytes(), data)
		}
		var edited bytes.Buffer
		if err := doc.SerializeEdited(&edited, fuzzModel(doc)); err != nil {
			t.Fatalf("SerializeEdited: %v", err)
		}
		if !bytes.Equal(edited.Bytes(), data) {
			t.Fatalf("SerializeEdited gave %q for %q", edited.Bytes(), data)
		}
	})
}

func fuzzSeeds() [][]byte {
	var seeds [][]byte
	for _, path := range fuzzSeedFiles {
		if data, err := os.ReadFile(path); err == nil {
			seeds = append(seeds, data)
		}
	}
	return append(seeds, fuzzSmallSeeds...)
}

var fuzzSeedFiles = []string{}

var fuzzSmallSeeds = [][]byte{
	[]byte("[Defaults] x]\ncommand.time = 0]\n[Command]\nname = \"a\"\ncommand = y, x\ntime = 0\nbuffer.time = ,5\n[Command\n"),
	[]byte("[Remap]\nx = x\n[Defaults]\ncommand.time = 15\n[Command]\nname = \"a\"\ncommand = ~D, F, a\ntime = 20\n[Statedef -1]\n[State -1, x]\ntype = VarSet\ntrigger1 = command = \"a\"\n"),
}

func fuzzModel(doc *Document) CommandFile { return doc.File }
