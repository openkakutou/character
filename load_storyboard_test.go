package character

import (
	"bytes"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"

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
	if want := filepath.Join(filepath.Dir(defPath), "story"); c.Intro.Dir != want {
		t.Errorf("Intro.Dir = %q, want %q", c.Intro.Dir, want)
	}

	if c.Ending == nil || c.Ending.Error != "" || len(c.Ending.Storyboard.Scenes) != 1 {
		t.Fatalf("Ending = %#v", c.Ending)
	}
	if c.Ending.Dir != filepath.Dir(defPath) {
		t.Errorf("Ending.Dir = %q, want the character folder %q", c.Ending.Dir, filepath.Dir(defPath))
	}
}

func TestLoad_StoryboardInFolderOfOtherCase_DirIsTheRealFolder(t *testing.T) {
	defPath := writeStoryboardCharacter(t, "\n[Arcade]\nintro.storyboard = story/intro.def\n", map[string][]byte{
		"Story/intro.def": []byte(introStoryboardText),
	})

	c, err := Load(defPath)
	if err != nil {
		t.Fatalf("Load returned error: %v", err)
	}
	if want := filepath.Join(filepath.Dir(defPath), "Story"); c.Intro.Dir != want {
		t.Errorf("Intro.Dir = %q, want %q", c.Intro.Dir, want)
	}
}

func TestLoadFS_StoryboardInFolder_DirIsAFileSystemPath(t *testing.T) {
	defPath := writeStoryboardCharacter(t, "\n[Arcade]\nintro.storyboard = story/intro.def\n", map[string][]byte{
		"Story/intro.def": []byte(introStoryboardText),
	})
	fsys := mapFSFromDir(t, filepath.Dir(defPath))

	c, err := LoadFS(fsys, filepath.Base(defPath))
	if err != nil {
		t.Fatalf("LoadFS returned error: %v", err)
	}
	if c.Intro.Dir != "Story" {
		t.Errorf("Intro.Dir = %q, want %q", c.Intro.Dir, "Story")
	}
}

func TestLoad_MissingStoryboardFile_DirIsEmpty(t *testing.T) {
	defPath := writeStoryboardCharacter(t, "\n[Arcade]\nintro.storyboard = gone.def\n", nil)

	c, err := Load(defPath)
	if err != nil {
		t.Fatalf("Load returned error: %v", err)
	}
	if c.Intro.Dir != "" {
		t.Errorf("Intro.Dir = %q, want empty", c.Intro.Dir)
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

func TestLoad_StoryboardWithSpriteAndSound_DoesNotReadThem(t *testing.T) {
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
	if c.Intro.Error != "" {
		t.Errorf("Intro.Error = %q, want none: the missing sprite and sound files are not read by Load", c.Intro.Error)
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

// storyboardFS returns a file system holding the fixture character with an
// intro storyboard intro.def, and the extra files given.
func storyboardFS(t *testing.T, files map[string][]byte) fstest.MapFS {
	t.Helper()
	defPath := writeStoryboardCharacter(t, "\n[Arcade]\nintro.storyboard = intro.def\n", files)
	return mapFSFromDir(t, filepath.Dir(defPath))
}

func loadedIntro(t *testing.T, fsys fs.FS) *StoryboardFile {
	t.Helper()
	c, err := LoadFS(fsys, "char.def")
	if err != nil {
		t.Fatalf("LoadFS returned error: %v", err)
	}
	if c.Intro == nil || c.Intro.Error != "" {
		t.Fatalf("Intro = %#v", c.Intro)
	}
	return c.Intro
}

func TestLoadStoryboardFiles_SpriteAndSoundBesideStoryboard_AreLoaded(t *testing.T) {
	fsys := storyboardFS(t, map[string][]byte{
		"intro.def": []byte(introStoryboardText),
		"intro.sff": storyboardSprites(t),
		"intro.snd": storyboardSounds(t),
	})

	got, err := LoadStoryboardFiles(fsys, loadedIntro(t, fsys))
	if err != nil {
		t.Fatalf("LoadStoryboardFiles returned error: %v", err)
	}
	if len(got.Sprites) != 1 || got.Sprites[0].Index != 9000 {
		t.Errorf("Sprites = %#v", got.Sprites)
	}
	if len(got.Sounds) != 1 || got.Sounds[0].Index != 3 {
		t.Errorf("Sounds = %#v", got.Sounds)
	}
}

func TestLoadStoryboardFiles_FilesInFolderOfStoryboard_AreLoadedFromThere(t *testing.T) {
	defPath := writeStoryboardCharacter(t, "\n[Arcade]\nintro.storyboard = story/intro.def\n", map[string][]byte{
		"story/intro.def": []byte(introStoryboardText),
		"story/intro.sff": storyboardSprites(t),
		"story/intro.snd": storyboardSounds(t),
	})
	fsys := mapFSFromDir(t, filepath.Dir(defPath))

	got, err := LoadStoryboardFiles(fsys, loadedIntro(t, fsys))
	if err != nil {
		t.Fatalf("LoadStoryboardFiles returned error: %v", err)
	}
	if len(got.Sprites) != 1 || len(got.Sounds) != 1 {
		t.Errorf("sprites %d sounds %d, want 1 and 1", len(got.Sprites), len(got.Sounds))
	}
}

func TestLoadStoryboardFiles_FilesOnlyInSearchDirs_AreFoundThere(t *testing.T) {
	fsys := storyboardFS(t, map[string][]byte{
		"intro.def":        []byte(introStoryboardText),
		"shared/intro.sff": storyboardSprites(t),
		"shared/intro.snd": storyboardSounds(t),
	})

	got, err := LoadStoryboardFiles(fsys, loadedIntro(t, fsys), "shared")
	if err != nil {
		t.Fatalf("LoadStoryboardFiles returned error: %v", err)
	}
	if len(got.Sprites) != 1 || len(got.Sounds) != 1 {
		t.Errorf("sprites %d sounds %d, want 1 and 1", len(got.Sprites), len(got.Sounds))
	}
}

func TestLoadStoryboardFiles_MissingSprite_ReportedKeepingTheSounds(t *testing.T) {
	fsys := storyboardFS(t, map[string][]byte{
		"intro.def": []byte(introStoryboardText),
		"intro.snd": storyboardSounds(t),
	})

	got, err := LoadStoryboardFiles(fsys, loadedIntro(t, fsys))
	if err == nil || !strings.Contains(err.Error(), "intro.sff") {
		t.Fatalf("error = %v, want one naming intro.sff", err)
	}
	if strings.Contains(err.Error(), "intro.snd") {
		t.Errorf("error = %v, must not name the sound file that loaded", err)
	}
	if len(got.Sprites) != 0 || len(got.Sounds) != 1 {
		t.Errorf("sprites %d sounds %d, want 0 and 1", len(got.Sprites), len(got.Sounds))
	}
}

func TestLoadStoryboardFiles_BothFilesMissing_ErrorNamesBoth(t *testing.T) {
	fsys := storyboardFS(t, map[string][]byte{"intro.def": []byte(introStoryboardText)})

	_, err := LoadStoryboardFiles(fsys, loadedIntro(t, fsys))
	if err == nil || !strings.Contains(err.Error(), "intro.sff") || !strings.Contains(err.Error(), "intro.snd") {
		t.Errorf("error = %v, want both missing files named", err)
	}
}

func TestLoadStoryboardFiles_NilOrUnfoundStoryboard_ReturnsNothing(t *testing.T) {
	fsys := fstest.MapFS{}
	for name, sb := range map[string]*StoryboardFile{"nil": nil, "not found": {File: "gone.def", Error: "missing"}} {
		got, err := LoadStoryboardFiles(fsys, sb)
		if err != nil || len(got.Sprites) != 0 || len(got.Sounds) != 0 {
			t.Errorf("%s: got %#v, %v, want zero value and no error", name, got, err)
		}
	}
}
