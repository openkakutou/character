package character

import (
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/openkakutou/character/def"
)

// TestCorpus_Storyboards_EveryResolvableStoryboardParses reads every
// intro.storyboard and ending.storyboard of the real characters of the
// ikemen-quick-versus corpus. A storyboard file that exists must parse and
// hold at least one scene; references to files absent from the corpus, and
// storyboard sprites or sounds that fail to load, are only counted.
func TestCorpus_Storyboards_EveryResolvableStoryboardParses(t *testing.T) {
	root := filepath.Join(os.Getenv("HOME"), "workspace", "ikemen-quick-versus", "chars")
	if _, err := os.Stat(root); err != nil {
		skipOrFailWithoutCorpus(t, "ikemen-quick-versus corpus not found")
	}

	fsys := os.DirFS(root)
	references, parsed, absent, assetErrors, withSprites := 0, 0, 0, 0, 0
	_ = filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.EqualFold(filepath.Ext(path), ".def") {
			return nil
		}
		f, err := os.Open(path)
		if err != nil {
			return nil
		}
		info, err := def.Parse(f)
		f.Close()
		if err != nil {
			return nil
		}
		for _, ref := range []string{info.IntroStoryboard, info.EndingStoryboard} {
			if ref == "" {
				continue
			}
			references++
			rel, err := filepath.Rel(root, filepath.Dir(path))
			if err != nil {
				t.Fatalf("relative path of %s: %v", path, err)
			}
			entry := loadStoryboard(fsFiles{fsys}, []string{filepath.ToSlash(rel)}, ref)
			switch {
			case strings.Contains(entry.Error, "opening storyboard file"):
				absent++
				t.Logf("absent from the corpus: %s -> %s", path, ref)
			case len(entry.Storyboard.Scenes) == 0:
				t.Errorf("%s -> %s: no scene (error %q)", path, ref, entry.Error)
			default:
				parsed++
				loaded, err := LoadStoryboardFiles(fsys, entry)
				if len(loaded.Sprites) > 0 {
					withSprites++
				}
				if err != nil {
					assetErrors++
					t.Logf("asset problem: %s -> %s: %v", path, ref, err)
				}
			}
		}
		return nil
	})
	t.Logf("storyboard references: %d, parsed: %d, absent from the corpus: %d, parsed with a sprite or sound problem: %d, with sprites loaded: %d", references, parsed, absent, assetErrors, withSprites)
	if parsed == 0 {
		t.Error("no storyboard of the corpus was read")
	}
}
