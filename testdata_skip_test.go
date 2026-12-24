package character

import (
	"os"
	"testing"
)

// skipOrFailWithoutCorpus ends a test that needs an external collection: a skip, or a failure when
// CHARACTER_CORPUS_REQUIRED is set (CI, or a run that must not pass by not running).
func skipOrFailWithoutCorpus(t *testing.T, what string) {
	t.Helper()
	if os.Getenv("CHARACTER_CORPUS_REQUIRED") != "" {
		t.Fatalf("%s, and CHARACTER_CORPUS_REQUIRED is set", what)
	}
	t.Skip(what)
}
