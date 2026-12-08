package character

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"path"
	"strings"

	"github.com/openkakutou/character/storyboard"
	"github.com/openkakutou/sff"
)

// StoryboardFile is the intro or ending storyboard a .def [Arcade] section
// names. The storyboard's fonts, model and background elements are only named
// in Storyboard, and its sprite and sound files are not read by Load: a
// consumer that plays the storyboard reads them with LoadStoryboardFiles.
//
// Ikemen GO opens a storyboard relative to the game's working folder; Load
// resolves it against the character's folder instead, like every other
// referenced file (.vibe/decisions/036).
type StoryboardFile struct {
	// File is the path as written in the .def.
	File       string                `json:"file"`
	Storyboard storyboard.Storyboard `json:"storyboard"`
	// Dir is the folder the storyboard file was found in, as a path of the
	// file system Load or LoadFS read, matched case-insensitively. It is
	// empty when the storyboard was not found.
	Dir string `json:"dir"`
	// Error is non-empty when the storyboard could not be read or parsed.
	// It is non-fatal: the load still succeeds, and Ikemen GO likewise only
	// prints a warning and uses an empty file (src/script.go:4999-5003).
	Error string `json:"error,omitempty"`
}

// StoryboardFiles are the sprites and sounds a storyboard's [SceneDef] names.
type StoryboardFiles struct {
	Sprites []sff.SpriteGroup `json:"sprites"`
	Sounds  []SoundGroup      `json:"sounds"`
}

// LoadStoryboardFiles reads the sprite and sound files sb's [SceneDef] names,
// as Ikemen GO loads them with the storyboard (src/storyboard.go:561-647
// loadFiles). They are looked up in sb.Dir, then in searchDirs, in fsys, the
// file system Load read the character from (an os caller passes os.DirFS).
//
// Like Ikemen GO, which prints a warning and uses an empty file, it returns
// what loaded together with one error joining each failure. A nil sb, or one
// whose storyboard was not found, gives the zero value and no error.
func LoadStoryboardFiles(fsys fs.FS, sb *StoryboardFile, searchDirs ...string) (StoryboardFiles, error) {
	if sb == nil || sb.Dir == "" {
		return StoryboardFiles{}, nil
	}
	files := fsFiles{fsys}
	lookup := append([]string{sb.Dir}, searchDirs...)
	var loaded StoryboardFiles
	var problems []error
	sprites, err := loadStoryboardSprites(files, lookup, sb.Storyboard.SceneDef.SpriteFile)
	if err != nil {
		problems = append(problems, err)
	}
	sounds, err := loadStoryboardSounds(files, lookup, sb.Storyboard.SceneDef.SoundFile)
	if err != nil {
		problems = append(problems, err)
	}
	loaded.Sprites = sprites
	loaded.Sounds = sounds
	return loaded, errors.Join(problems...)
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

	entry.Dir = src.folderOf(referenced).dir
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
