package air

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

var fuzzSeedFiles = []string{"testdata/sample.air"}

var fuzzSmallSeeds = [][]byte{
	[]byte("[Begin Action 0]\nClsn2Default: 1\n Clsn2[0] = 1,2,3,4\n0,0, 0,0, 5\nLoopstart\n0,1, 0,0, 5\n\n[Begin Action 1]\nCopy Action 0\n"),
	[]byte("[Begin Action 0]\nClsn1: 2000000000\n Clsn1[1999999999] = 1,2,3,4\n0,0, 0,0, 5\n"),
}

func fuzzModel(doc *Document) []Animation { return doc.Animations }
