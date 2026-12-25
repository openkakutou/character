package def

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
	[]byte("[Info]\ndisplayname = \"B\"\npal.defaults = 1, 2x\n[State -1\nname = x\n[Palette Keymap]\na = 0]\nz2 = 3\n"),
	[]byte("[Info]\nname = \"A\"\nmugenversion = 1.1\n[Files]\nsprite = a.sff\nst = a.cns\nst1 = b.cns\npal1 = a.act\nmovelist = m.dat\n[Arcade]\nintro.storyboard = i.def\n"),
	[]byte("\xEF\xBB\xBF[Info]\r\nname = \"\x82\xA0\"\r\n"),
}

func fuzzModel(doc *Document) CharacterInfo { return doc.Info }
