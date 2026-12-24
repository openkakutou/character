package character

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Real files, committed under testdata/ (Kung Fu Man by Elecbyte, and Ikemen GO's own .zss files; see their README):
// each one saves byte-exact when unmodified and survives a single-value edit, as the corpus test checks on
// a whole collection. This one runs in the default suite and on CI.
func TestRealFiles_SaveByteExactAndSurviveASingleEdit(t *testing.T) {
	handlers := map[string]func(data []byte) (skip, noEdit bool, msg string){
		"def": corpusDef, "air": corpusAir, "cns": corpusCns, "cmd": corpusCmd, "zss": corpusZss,
	}
	files, err := filepath.Glob("testdata/*/*")
	if err != nil {
		t.Fatal(err)
	}
	checked := 0
	for _, path := range files {
		ext := strings.TrimPrefix(strings.ToLower(filepath.Ext(path)), ".")
		handler, ok := handlers[ext]
		if !ok {
			continue
		}
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		skip, _, msg := handler(data)
		if skip {
			t.Errorf("%s: the reader refuses a real file", path)
			continue
		}
		if msg != "" {
			t.Errorf("%s: %s", path, msg)
		}
		checked++
	}
	if checked < 7 {
		t.Errorf("only %d real files were checked, the fixtures are missing", checked)
	}
}
