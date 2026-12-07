package character

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/openkakutou/sff"
)

const introStoryboardText = `[Info]
name = Intro

[SceneDef]
spr = intro.sff
snd = intro.snd

[Scene 1]
end.time = 30
layer1.anim = 0

[Begin Action 0]
0,0, 0,0, 5
`

// writeStoryboardCharacter writes the fixture character with extraDef added
// as a section, and each of files (slash separated paths relative to the
// character folder). It returns the .def path.
func writeStoryboardCharacter(t *testing.T, extraDef string, files map[string][]byte) string {
	t.Helper()
	defPath := writeFixtureCharacter(t)
	dir := filepath.Dir(defPath)
	f, err := os.OpenFile(defPath, os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		t.Fatalf("test setup: %v", err)
	}
	if _, err := f.WriteString(extraDef); err != nil {
		t.Fatalf("test setup: %v", err)
	}
	f.Close()
	for name, data := range files {
		target := filepath.Join(dir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
			t.Fatalf("test setup: %v", err)
		}
		if err := os.WriteFile(target, data, 0o644); err != nil {
			t.Fatalf("test setup: %v", err)
		}
	}
	return defPath
}

func storyboardSprites(t *testing.T) []byte {
	t.Helper()
	sprites := []sff.V1WriteSprite{
		{Group: 9000, Image: 0, PixelData: mustEncodePCXFixture(t, 2, 2), Palette: make([]byte, sff.V1PaletteBlockSize)},
	}
	var buf bytes.Buffer
	if err := sff.SerializeV1(&buf, [4]byte{1, 0, 0, 1}, false, sprites); err != nil {
		t.Fatalf("test setup: SerializeV1: %v", err)
	}
	return buf.Bytes()
}

func storyboardSounds(t *testing.T) []byte {
	t.Helper()
	return buildV1SndFile(t, []sndFixtureEntry{
		{group: 3, sample: 1, payload: buildWAVFixture(t, 1, 44100, 16, []byte{1, 0, 2, 0})},
	})
}

func TestLoad_IntroAndEndingStoryboards_ResolvedAgainstCharacterFolder(t *testing.T) {
	defPath := writeStoryboardCharacter(t, "\n[Arcade]\nintro.storyboard = story\\Intro.def\nending.storyboard = \"ending.def\"\n", map[string][]byte{
		"story/intro.def": []byte(introStoryboardText),
		"story/intro.sff": storyboardSprites(t),
		"story/intro.snd": storyboardSounds(t),
		"ending.def":      []byte("[Scene 1]\nend.time = 9\n"),
	})

	c, err := Load(defPath)
	if err != nil {
		t.Fatalf("Load returned error: %v", err)
	}

	if c.Intro == nil {
		t.Fatal("Intro is nil")
	}
	if c.Intro.Error != "" {
		t.Errorf("Intro.Error = %q", c.Intro.Error)
	}
	if c.Intro.File != "story\\Intro.def" {
		t.Errorf("Intro.File = %q, want the path as written", c.Intro.File)
	}
	if len(c.Intro.Storyboard.Scenes) != 1 || c.Intro.Storyboard.Scenes[0].EndTime != 30 {
		t.Errorf("Intro scenes = %#v", c.Intro.Storyboard.Scenes)
	}
	if len(c.Intro.Storyboard.Animations) != 1 {
		t.Errorf("Intro animations = %#v", c.Intro.Storyboard.Animations)
	}
	if len(c.Intro.Sprites) != 1 || c.Intro.Sprites[0].Index != 9000 {
		t.Errorf("Intro sprites = %#v", c.Intro.Sprites)
	}
	if len(c.Intro.Sounds) != 1 || c.Intro.Sounds[0].Index != 3 {
		t.Errorf("Intro sounds = %#v", c.Intro.Sounds)
	}

	if c.Ending == nil || c.Ending.Error != "" || len(c.Ending.Storyboard.Scenes) != 1 {
		t.Fatalf("Ending = %#v", c.Ending)
	}
	if len(c.Ending.Sprites) != 0 || len(c.Ending.Sounds) != 0 {
		t.Errorf("Ending has no sprite or sound declared, got %d and %d", len(c.Ending.Sprites), len(c.Ending.Sounds))
	}
}

func TestLoad_NoStoryboardDeclared_LeavesIntroAndEndingEmpty(t *testing.T) {
	c, err := Load(writeFixtureCharacter(t))
	if err != nil {
		t.Fatalf("Load returned error: %v", err)
	}
	if c.Intro != nil || c.Ending != nil {
		t.Errorf("Intro = %v, Ending = %v, want nil", c.Intro, c.Ending)
	}
}

func TestLoad_MissingStoryboardFile_ReportedWithoutFailingLoad(t *testing.T) {
	defPath := writeStoryboardCharacter(t, "\n[Arcade]\nintro.storyboard = gone.def\n", nil)

	c, err := Load(defPath)
	if err != nil {
		t.Fatalf("Load must not fail on a missing storyboard, got: %v", err)
	}
	if c.Intro == nil || c.Intro.File != "gone.def" || !strings.Contains(c.Intro.Error, "gone.def") {
		t.Fatalf("Intro = %#v, want File gone.def and an Error naming it", c.Intro)
	}
	if len(c.Intro.Storyboard.Scenes) != 0 {
		t.Errorf("Intro scenes = %#v, want none", c.Intro.Storyboard.Scenes)
	}
	if c.Ending != nil {
		t.Errorf("Ending = %#v, want nil", c.Ending)
	}
}

func TestLoad_MissingStoryboardSprite_ReportedKeepingTheStoryboard(t *testing.T) {
	defPath := writeStoryboardCharacter(t, "\n[Arcade]\nintro.storyboard = intro.def\n", map[string][]byte{
		"intro.def": []byte(introStoryboardText),
	})

	c, err := Load(defPath)
	if err != nil {
		t.Fatalf("Load returned error: %v", err)
	}
	if len(c.Intro.Storyboard.Scenes) != 1 {
		t.Errorf("storyboard lost: %#v", c.Intro.Storyboard)
	}
	if !strings.Contains(c.Intro.Error, "intro.sff") || !strings.Contains(c.Intro.Error, "intro.snd") {
		t.Errorf("Error = %q, want both missing files named", c.Intro.Error)
	}
}

func TestLoadBytes_DefDeclaringStoryboards_LeavesThemEmpty(t *testing.T) {
	_, airBytes, sffBytes, cnsBytes := fixtureCharacterBytes(t)
	defBytes := []byte("[Info]\nname = X\n[Arcade]\nintro.storyboard = intro.def\nending.storyboard = end.def\n")

	c, err := LoadBytes(defBytes, airBytes, sffBytes, cnsBytes, nil, nil, nil, nil)
	if err != nil {
		t.Fatalf("LoadBytes returned error: %v", err)
	}
	if c.Intro != nil || c.Ending != nil {
		t.Errorf("Intro = %v, Ending = %v, want nil: LoadBytes has no file access", c.Intro, c.Ending)
	}
}

func TestLoad_StoryboardSpriteAndSoundOnlyInSearchDirs_AreFoundThere(t *testing.T) {
	defPath := writeStoryboardCharacter(t, "\n[Arcade]\nintro.storyboard = intro.def\n", map[string][]byte{
		"intro.def": []byte(introStoryboardText),
	})
	shared := t.TempDir()
	for name, data := range map[string][]byte{"intro.sff": storyboardSprites(t), "intro.snd": storyboardSounds(t)} {
		if err := os.WriteFile(filepath.Join(shared, name), data, 0o644); err != nil {
			t.Fatalf("test setup: %v", err)
		}
	}

	c, err := Load(defPath, shared)
	if err != nil {
		t.Fatalf("Load returned error: %v", err)
	}
	if c.Intro.Error != "" {
		t.Errorf("Intro.Error = %q, want none", c.Intro.Error)
	}
	if len(c.Intro.Sprites) != 1 || len(c.Intro.Sounds) != 1 {
		t.Errorf("sprites %d sounds %d, want 1 and 1", len(c.Intro.Sprites), len(c.Intro.Sounds))
	}
}
