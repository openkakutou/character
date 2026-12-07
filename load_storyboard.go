package character

import (
	"bytes"
	"fmt"
	"io"
	"path"
	"strings"

	"github.com/openkakutou/character/storyboard"
	"github.com/openkakutou/sff"
)

// StoryboardFile is the intro or ending storyboard a .def [Arcade] section
// names, with the sprites and sounds the storyboard names, which Ikemen GO
// loads with it (src/storyboard.go:561-647 loadFiles). The storyboard's
// fonts, model and background elements are only named in Storyboard.
//
// Ikemen GO opens a storyboard relative to the game's working folder; Load
// resolves it against the character's folder instead, like every other
// referenced file (.vibe/decisions/036). The storyboard's sprite and sound
// files are looked up in the storyboard's own folder, then in the folders
// Load was given.
type StoryboardFile struct {
	// File is the path as written in the .def.
	File       string                `json:"file"`
	Storyboard storyboard.Storyboard `json:"storyboard"`
	Sprites    []sff.SpriteGroup     `json:"sprites"`
	Sounds     []SoundGroup          `json:"sounds"`
	// Error is non-empty when the storyboard, or one of its sprite and
	// sound files, could not be read or parsed, one message per failure.
	// It is non-fatal: the load still succeeds, and Ikemen GO likewise only
	// prints a warning and uses an empty file (src/script.go:4999-5003,
	// src/storyboard.go:561-647).
	Error string `json:"error,omitempty"`
}

// loadStoryboard reads the storyboard referenced, looking in each of dirs
// (the character folder, then the caller's folders). It returns nil when
// referenced is empty.
func loadStoryboard(files fileAccess, dirs []string, referenced string) *StoryboardFile {
	if referenced == "" {
		return nil
	}
	entry := &StoryboardFile{File: referenced}

	f, src, err := openFromDirs(files, dirs, referenced)
	if err != nil {
		entry.Error = fmt.Sprintf("character: opening storyboard file %q: %v", referenced, err)
		return entry
	}
	defer f.Close()
	data, err := io.ReadAll(f)
	if err != nil {
		entry.Error = fmt.Sprintf("character: reading storyboard file %q: %v", referenced, err)
		return entry
	}
	parsed, err := storyboard.Parse(data)
	if err != nil {
		entry.Error = fmt.Sprintf("character: parsing storyboard file %q: %v", referenced, err)
		return entry
	}
	entry.Storyboard = parsed

	folder := src.folderOf(referenced)
	lookup := append([]string{folder.dir}, dirs[1:]...)
	var problems []string
	sprites, err := loadStoryboardSprites(files, lookup, parsed.SceneDef.SpriteFile)
	if err != nil {
		problems = append(problems, err.Error())
	}
	sounds, err := loadStoryboardSounds(files, lookup, parsed.SceneDef.SoundFile)
	if err != nil {
		problems = append(problems, err.Error())
	}
	entry.Sprites = sprites
	entry.Sounds = sounds
	entry.Error = strings.Join(problems, "; ")
	return entry
}

func loadStoryboardSprites(files fileAccess, dirs []string, referenced string) ([]sff.SpriteGroup, error) {
	if referenced == "" {
		return nil, nil
	}
	data, err := readStateFile(files, dirs, referenced)
	if err != nil {
		return nil, fmt.Errorf("character: opening storyboard sprite file %q: %v", referenced, err)
	}
	sprites, err := sff.Load(bytes.NewReader(data))
	if err != nil {
		return nil, fmt.Errorf("character: loading storyboard sprite file %q: %v", referenced, err)
	}
	return sprites, nil
}

func loadStoryboardSounds(files fileAccess, dirs []string, referenced string) ([]SoundGroup, error) {
	if referenced == "" {
		return nil, nil
	}
	data, err := readStateFile(files, dirs, referenced)
	if err != nil {
		return nil, fmt.Errorf("character: opening storyboard sound file %q: %v", referenced, err)
	}
	openExternal := func(ref string) ([]byte, error) {
		return readStateFile(files, dirs, ref)
	}
	sounds, err := decodeSoundGroups(data, referenced, openExternal)
	if err != nil {
		return nil, fmt.Errorf("character: decoding storyboard sound file %q: %v", referenced, err)
	}
	return sounds, nil
}

// folderOf returns the source of the folder holding referenced, matching
// each component of its path case-insensitively like open does. When the
// folder cannot be found it is the folder open would have looked in.
func (s source) folderOf(referenced string) source {
	slashed := strings.ReplaceAll(referenced, "\\", "/")
	folder := path.Dir(slashed)
	if resolved, ok := s.resolveCaseInsensitive(folder); ok {
		return source{files: s.files, dir: resolved}
	}
	return source{files: s.files, dir: s.files.join(s.dir, folder)}
}
