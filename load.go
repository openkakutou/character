package character

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"math"
	"os"
	"path"
	"path/filepath"
	"strings"
	"syscall"

	"github.com/openkakutou/character/air"
	"github.com/openkakutou/character/cmd"
	"github.com/openkakutou/character/cns"
	"github.com/openkakutou/character/def"
	"github.com/openkakutou/sff"
)

// Load reads the .def character definition file at path and assembles a
// fully populated Character: its identifying info, its referenced
// animations (.air), its referenced sprites (.sff, either on-disk version),
// its referenced combat logic (.cns, optional when states come from .zss),
// its .zss state scripts (st, stN, stcommon; Character.Scripts) and the
// merged table of every state file it runs (Character.States, see
// .vibe/decisions/035). A state file (st, stN, the .zss fallback, stcommon)
// that is not in the character folder is looked up in each of searchDirs in
// turn, the role of Ikemen GO's motif and data folders: that is where the
// engine's common1.cns is found. A state file found nowhere, or unparseable,
// does not fail the load: it is reported in Character.StateErrors.
// The .def path and the search dirs are trusted roots: neither is checked for
// symbolic links, only what a reference reaches below them is.
// Referenced file paths are resolved relative to the directory containing path itself, matching
// CharacterInfo's own documented convention and real MUGEN/Ikemen character
// folder layout.
//
// A missing or unreadable .def, .air or .sff file, or a declared .cns that
// is missing or unreadable (an empty cns entry is allowed), returns a
// descriptive error naming which file and step failed, rather than
// panicking. A missing or unparseable .cmd file is the exception: it is
// non-fatal and reported in Character.CommandError instead (see
// .vibe/decisions/031); so is a missing or unparseable .zss, reported in its
// ScriptFile.Error (.vibe/decisions/032); and a missing or unreadable move
// list file (Ikemen GO's "movelist" keys), reported in its Movelists entry's
// Error; and so is a missing or unparseable intro or ending storyboard
// (.def [Arcade]), reported in its StoryboardFile.Error (.vibe/decisions/036). See
// .vibe/decisions/010-def-loader-assembles-character-from-referenced-files.md.
func Load(path string, searchDirs ...string) (*Character, error) {
	return loadFrom(osFiles{}, path, filepath.Dir(path), searchDirs, false)
}

// LoadFS does what Load does for a .def stored in fsys instead of on disk:
// name is the slash-separated path of the .def inside fsys, and every file
// it references (.air, .sff, .snd, .cmd, .cns, .zss, ...) is resolved
// relative to the .def's directory, with Windows backslashes accepted and
// the case-insensitive per-component fallback of backlog item 050. A
// reference that leaves its folder (a leading "..") is an error saying so.
// name and searchDirs are trusted roots. searchDirs are slash-separated folders inside fsys, searched
// like Load's. Errors follow Load's. See backlog item 084.
func LoadFS(fsys fs.FS, name string, searchDirs ...string) (*Character, error) {
	return loadFrom(fsFiles{fsys}, name, path.Dir(name), searchDirs, false)
}

// LoadFSLazySounds is LoadFS with the sounds left undecoded: the .snd file's
// index is read at load, so Sounds lists every (Group, Sample) with no PCM,
// and each sound is decoded the first time Character.Sound asks for it. A
// broken .snd file (not a .snd, an index that does not parse) still fails the
// load; a sound whose own data does not decode shows its Error when that
// sound is first asked for, not at load. For a game that plays a few of a
// character's sounds, it saves decoding all of them at the start of a match.
func LoadFSLazySounds(fsys fs.FS, name string, searchDirs ...string) (*Character, error) {
	return loadFrom(fsFiles{fsys}, name, path.Dir(name), searchDirs, true)
}

// loadFrom is the single implementation behind Load and LoadFS: files gives
// access to the .def at defPath and to everything it references, resolved
// against dir, and every state file also in searchDirs when it is not in dir.
func loadFrom(files fileAccess, defPath, dir string, searchDirs []string, lazySounds bool) (*Character, error) {
	path := defPath
	f, err := files.open(path)
	if err != nil {
		return nil, fmt.Errorf("character: opening character definition file %q: %w", path, err)
	}
	defer f.Close()

	info, err := def.Parse(f)
	if err != nil {
		return nil, fmt.Errorf("character: parsing character definition file %q: %w", path, err)
	}

	if err := validateFilesSection(path, info); err != nil {
		return nil, err
	}

	src := source{files: files, dir: dir}

	animations, err := loadAnimations(src, info.AnimationFile)
	if err != nil {
		return nil, err
	}

	// A 3D character (model set) may have no sprite sheet at all.
	var sprites []sff.SpriteGroup
	if info.SpriteFile != "" || info.Model == "" {
		sprites, err = loadSprites(src, info.SpriteFile)
		if err != nil {
			return nil, err
		}
	}

	// Ikemen GO reads constants only when cns is set, and a character may
	// carry its states in .zss alone (.vibe/decisions/032).
	var stateDefs []cns.StateDef
	if info.ConstantsFile != "" {
		stateDefs, err = loadStateDefs(src, info.ConstantsFile)
		if err != nil {
			return nil, err
		}
	}

	sounds, lazy, err := loadSounds(src, info.SoundFile, lazySounds)
	if err != nil {
		return nil, err
	}

	commands, commandErr := loadCommands(src, info.CommandFile)

	scripts, states, stateErrs := resolveStateFiles(info, commands, func(entry string) ([]byte, error) {
		return readStateFile(files, append([]string{dir}, searchDirs...), entry)
	})

	movelists := resolveMovelists(info.Movelists, func(file string) ([]byte, error) {
		return readReference(src, file)
	})

	searchFolders := append([]string{dir}, searchDirs...)
	intro := loadStoryboard(files, searchFolders, info.IntroStoryboard)
	ending := loadStoryboard(files, searchFolders, info.EndingStoryboard)

	return &Character{
		Name:             info.Name,
		Author:           info.Author,
		MugenVersion:     info.MugenVersion,
		IkemenVersion:    info.IkemenVersion,
		LocalCoordWidth:  info.LocalCoordWidth,
		LocalCoordHeight: info.LocalCoordHeight,
		SpriteFile:       info.SpriteFile,
		Model:            info.Model,
		AnimationFile:    info.AnimationFile,
		SoundFile:        info.SoundFile,
		CommandFile:      info.CommandFile,
		ConstantsFile:    info.ConstantsFile,
		StateFiles:       info.StateFiles,
		StateCommonFile:  info.StateCommonFile,
		Scripts:          scripts,
		States:           states,
		StateErrors:      stateErrs,
		Palettes:         info.Palettes,
		Animations:       animations,
		Sprites:          sprites,
		StateDefs:        stateDefs,
		Sounds:           sounds,
		lazySounds:       lazy,
		Commands:         commands,
		CommandError:     commandErr,
		Movelists:        movelists,
		Intro:            intro,
		Ending:           ending,
	}, nil
}

// validateFilesSection returns a descriptive error naming path when info's
// referenced file fields are all empty, which happens when a .def file has
// no [Files] section at all — most commonly an Ikemen GO
// storyboard/intro/ending screen definition (a [SceneDef]/[Scene N]-based
// file, an entirely different sub-format) that happens to sit inside a
// character's own folder alongside the real character .def. def.Parse
// correctly returns a zero-value CharacterInfo for these per its own
// documented "skip unrecognized sections" behavior, but leaving that
// unchecked means an empty referenced path later resolves to the .def's own
// containing directory (filepath.Join(dir, "")), which fails with an
// opaque "is a directory" filesystem error instead of naming the real
// problem. A .def with at least one populated [Files] entry is left
// untouched: a missing cns is allowed (states may come from .zss), while a
// missing anim or sprite entry still gets the per-file "opening ... file"
// error further down the load path.
// See backlog item 051.
func validateFilesSection(path string, info def.CharacterInfo) error {
	if info.AnimationFile != "" || info.SpriteFile != "" || info.Model != "" || info.ConstantsFile != "" {
		return nil
	}
	return fmt.Errorf("character: %q doesn't look like a character definition: no [Files] section (or it has no recognized entries)", path)
}

// fileAccess is the file system a character is read from. join builds the
// name of a child (and cleans it lexically); open, stat and readDir take
// names built by join. Two implementations exist: the OS, which keeps the
// caller's own path spelling so Load behaves and words its errors exactly
// as it always did, and an fs.FS.
type fileAccess interface {
	join(dir, child string) string
	open(name string) (fs.File, error)
	stat(name string) (fs.FileInfo, error)
	readDir(name string) ([]fs.DirEntry, error)
	// notExist is the error a name that is missing reports, in the wording
	// of that file system.
	notExist() error
}

// openedVerifier is implemented by a fileAccess that can check that an
// opened file is still the one resolved (a link swapped in between).
type openedVerifier interface {
	verifyOpened(f fs.File, name string) error
}

// osFiles is fileAccess over the operating system, with host path semantics.
type osFiles struct{}

func (osFiles) join(dir, child string) string         { return filepath.Join(dir, child) }
func (osFiles) open(name string) (fs.File, error)     { return os.Open(name) }
func (osFiles) stat(name string) (fs.FileInfo, error) { return os.Stat(name) }
func (osFiles) readDir(name string) ([]fs.DirEntry, error) {
	return os.ReadDir(name)
}
func (osFiles) notExist() error { return syscall.ENOENT }

// verifyOpened refuses a file that is not the one resolve found at name: a
// symbolic link swapped in after the resolution makes Lstat describe the
// link, not the opened file.
func (osFiles) verifyOpened(f fs.File, name string) error {
	opened, err := f.Stat()
	if err != nil {
		return err
	}
	onDisk, err := os.Lstat(name)
	if err != nil {
		return err
	}
	if !os.SameFile(opened, onDisk) {
		return fmt.Errorf("%q changed while it was opened", name)
	}
	return nil
}

// fsFiles is fileAccess over an fs.FS, with slash-separated path semantics.
// A name that leaves the root of the fs.FS (a leading "..") is not valid
// for it and is reported as not found.
type fsFiles struct{ fsys fs.FS }

func (fsFiles) join(dir, child string) string { return path.Join(dir, child) }
func (fsFiles) notExist() error               { return fs.ErrNotExist }

func (f fsFiles) open(name string) (fs.File, error) {
	if !fs.ValidPath(name) {
		return nil, &fs.PathError{Op: "open", Path: name, Err: fs.ErrNotExist}
	}
	return f.fsys.Open(name)
}

func (f fsFiles) stat(name string) (fs.FileInfo, error) {
	if !fs.ValidPath(name) {
		return nil, &fs.PathError{Op: "stat", Path: name, Err: fs.ErrNotExist}
	}
	return fs.Stat(f.fsys, name)
}

func (f fsFiles) readDir(name string) ([]fs.DirEntry, error) {
	if !fs.ValidPath(name) {
		return nil, &fs.PathError{Op: "readdir", Path: name, Err: fs.ErrNotExist}
	}
	return fs.ReadDir(f.fsys, name)
}

// source is where the files referenced from a .def are looked up: through
// files, relative to dir (the .def's directory).
type source struct {
	files fileAccess
	dir   string
}

// shown resolves a reference to the path error messages name, normalizing
// Windows-style backslash separators to forward slashes first. Real .def
// files are authored on Windows, where a backslash is unambiguously a
// separator, but on a forward-slash filesystem (Linux, the browser/WASM
// target) it would be a literal filename character and the referenced
// subdirectory never traversed. dir itself is left untouched: it is already
// in the host's convention. See backlog item 049.
func (s source) shown(referenced string) string {
	return s.files.join(s.dir, strings.ReplaceAll(referenced, "\\", "/"))
}

// maxReferencedFileSize caps every file a .def references. The largest real
// sprite sheets reach 100-150 MB, so 1 GiB leaves room while refusing a
// runaway file.
const maxReferencedFileSize = 1 << 30

// open opens the file a .def references: the single place where a reference
// is resolved (see resolve) and checked. Only a regular file is returned, and
// reading it stops with an error past maxReferencedFileSize, whatever size
// the file system reported. A reference that exists nowhere reports a
// not-exist error spelled with the real-case folders found on the way. The
// trusted roots (the .def's folder, the search dirs) are not checked.
// See backlog items 050, 078 and 084.
func (s source) open(referenced string) (fs.File, error) {
	resolved, err := s.resolve(referenced)
	if err != nil {
		return nil, err
	}
	f, err := s.files.open(resolved)
	if err != nil {
		return nil, err
	}
	if verifier, ok := s.files.(openedVerifier); ok {
		if err := verifier.verifyOpened(f, resolved); err != nil {
			f.Close()
			return nil, err
		}
	}
	info, err := f.Stat()
	if err != nil {
		f.Close()
		return nil, err
	}
	if !info.Mode().IsRegular() {
		f.Close()
		return nil, fmt.Errorf("reference %q is not a regular file", referenced)
	}
	if info.Size() > maxReferencedFileSize {
		f.Close()
		return nil, fmt.Errorf("reference %q is too large (%d bytes, the limit is %d)", referenced, info.Size(), maxReferencedFileSize)
	}
	return &cappedFile{File: f, name: referenced, limit: maxReferencedFileSize}, nil
}

// cappedFile fails a read that goes past limit bytes in total, so a file
// system that understates a size (or a file that grows) cannot bypass the
// cap that open checks on Stat.
type cappedFile struct {
	fs.File
	name  string
	limit int64
	read  int64
}

func (c *cappedFile) Read(p []byte) (int, error) {
	n, err := c.File.Read(p)
	c.read += int64(n)
	if c.read > c.limit {
		return n, fmt.Errorf("reference %q is too large (more than %d bytes)", c.name, c.limit)
	}
	return n, err
}

// cleanReference turns a reference into a clean slash path, resolving ".."
// textually (as Windows does) before anything touches the disk, so a ".."
// hidden behind a missing folder cannot escape. An absolute reference (a
// leading separator or a drive letter) and one that leaves the folder it is
// resolved against are errors. A ".." that stays inside keeps working.
func cleanReference(referenced string) (string, error) {
	slashed := strings.ReplaceAll(referenced, "\\", "/")
	if strings.HasPrefix(slashed, "/") || hasDriveLetter(slashed) {
		return "", fmt.Errorf("reference %q is absolute: it must be relative to the character folder", referenced)
	}
	clean := path.Clean(slashed)
	if clean == ".." || strings.HasPrefix(clean, "../") {
		return "", fmt.Errorf("reference %q leaves its folder", referenced)
	}
	return clean, nil
}

// hasDriveLetter is true for a Windows volume prefix such as "C:".
func hasDriveLetter(p string) bool {
	if len(p) < 2 || p[1] != ':' {
		return false
	}
	c := p[0] | 0x20
	return c >= 'a' && c <= 'z'
}

// resolve walks a reference component by component from the .def's
// directory, listing each folder: a component is matched under its exact
// spelling, else case-insensitively (real .def files are authored on
// Windows), and the name returned carries the spelling stored on disk. A
// symbolic link anywhere on the way, the file itself included, is an error,
// and so is anything cleanReference refuses. A missing component returns a
// not-exist *fs.PathError spelled with the real-case folders found so far
// plus the remaining components, without ever opening a path of the .def's
// own spelling. The folder the .def sits in is the caller's own choice and
// is not checked. An fs.FS whose directory entries cannot report a link
// (their type is never fs.ModeSymlink) cannot have one refused here.
// Entries that are pipes, devices or sockets are refused before opening,
// since opening a FIFO would block; whether the final file is regular is
// decided by open, on the opened handle.
func (s source) resolve(referenced string) (string, error) {
	clean, err := cleanReference(referenced)
	if err != nil {
		return "", err
	}
	current := s.dir
	components := strings.Split(clean, "/")
	for i, component := range components {
		if component == "." {
			continue
		}
		entries, err := s.files.readDir(current)
		if err != nil {
			return "", err
		}
		entry := matchEntry(entries, component)
		if entry == nil {
			return "", s.notFound(s.files.join(current, strings.Join(components[i:], "/")))
		}
		current = s.files.join(current, entry.Name())
		if entry.Type()&fs.ModeSymlink != 0 {
			return "", fmt.Errorf("reference %q goes through the symbolic link %q", referenced, current)
		}
		if entry.Type()&(fs.ModeNamedPipe|fs.ModeDevice|fs.ModeCharDevice|fs.ModeSocket) != 0 {
			return "", fmt.Errorf("reference %q is not a regular file", referenced)
		}
	}
	return current, nil
}

// notFound reports that missing, built from the resolved real-case prefix and
// the cleaned remainder of a reference (so it cannot leave the folder), does
// not exist. missing is also asked to the file system through open: a reader
// that learns which files a character needs from the opens that miss (the
// game's web probe) sees it. A race that makes the open succeed is closed and
// still reported as not found.
func (s source) notFound(missing string) error {
	f, err := s.files.open(missing)
	if err == nil {
		f.Close()
	}
	return &fs.PathError{Op: "open", Path: missing, Err: s.files.notExist()}
}

// matchEntry returns the entry called name, preferring the exact spelling
// over one equal ignoring case, or nil when there is none.
func matchEntry(entries []fs.DirEntry, name string) fs.DirEntry {
	var folded fs.DirEntry
	for _, entry := range entries {
		if entry.Name() == name {
			return entry
		}
		if folded == nil && strings.EqualFold(entry.Name(), name) {
			folded = entry
		}
	}
	return folded
}

// loadAnimations opens and parses the .air file the reference points to.
func loadAnimations(src source, referenced string) ([]air.Animation, error) {
	path := src.shown(referenced)
	f, err := src.open(referenced)
	if err != nil {
		return nil, fmt.Errorf("character: opening animation file %q: %w", path, err)
	}
	defer f.Close()

	animations, err := air.Parse(f)
	if err != nil {
		return nil, fmt.Errorf("character: parsing animation file %q: %w", path, err)
	}
	return animations, nil
}

// loadSprites opens and loads the .sff file the reference points to.
func loadSprites(src source, referenced string) ([]sff.SpriteGroup, error) {
	path := src.shown(referenced)
	f, err := src.open(referenced)
	if err != nil {
		return nil, fmt.Errorf("character: opening sprite file %q: %w", path, err)
	}
	defer f.Close()

	// sff.Load needs random access: a file that has it (an os file, a map
	// file system's) is read where the headers are, not whole; any other is
	// read whole, once, at its size.
	var at io.ReaderAt
	if readerAt, ok := f.(io.ReaderAt); ok {
		at = readerAt
	} else {
		data, err := readSized(f)
		if err != nil {
			return nil, fmt.Errorf("character: loading sprite file %q: %w", path, err)
		}
		at = bytes.NewReader(data)
	}
	sprites, err := sff.Load(at)
	if err != nil {
		return nil, fmt.Errorf("character: loading sprite file %q: %w", path, err)
	}
	return sprites, nil
}

// readStateFile returns the content of a state file entry, looked up in each
// of dirs in turn (the character folder first, then the caller's folders),
// with the usual case-insensitive resolution. A file found nowhere reports
// the first folder's not-found error; any other error stops the search.
func readStateFile(files fileAccess, dirs []string, entry string) ([]byte, error) {
	f, _, err := openFromDirs(files, dirs, entry)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	return readSized(f)
}

// openFromDirs opens entry in the first of dirs that has it, and returns the
// source of that folder. A file found nowhere reports the first folder's
// not-found error; any other error stops the search.
func openFromDirs(files fileAccess, dirs []string, entry string) (fs.File, source, error) {
	var notFound error
	for _, dir := range dirs {
		src := source{files: files, dir: dir}
		f, err := src.open(entry)
		if errors.Is(err, fs.ErrNotExist) {
			if notFound == nil {
				notFound = err
			}
			continue
		}
		if err != nil {
			return nil, source{}, err
		}
		return f, src, nil
	}
	return nil, source{}, notFound
}

// loadStateDefs opens and parses the .cns file the reference points to.
func loadStateDefs(src source, referenced string) ([]cns.StateDef, error) {
	path := src.shown(referenced)
	f, err := src.open(referenced)
	if err != nil {
		return nil, fmt.Errorf("character: opening combat logic file %q: %w", path, err)
	}
	defer f.Close()

	stateDefs, err := cns.Parse(f)
	if err != nil {
		return nil, fmt.Errorf("character: parsing combat logic file %q: %w", path, err)
	}
	return stateDefs, nil
}

// loadSounds opens and decodes the .snd file the reference points to.
//
// Unlike loadAnimations/loadSprites/loadStateDefs, referenced == "" is not
// an error: SoundFile is genuinely optional (validateFilesSection has never
// required it, unlike AnimationFile/SpriteFile/ConstantsFile) — many real
// characters have no dedicated sound file, or reference a shared one that
// isn't always present. Once referenced is non-empty, though, a missing or
// undecodable .snd file is a hard error, exactly like the other three
// referenced files. See .vibe/decisions/029.
//
// A resolved v2 external-file-reference entry (Ikemen GO's extension) is
// looked up relative to the .def directory, the same base every other referenced file
// already uses.
func loadSounds(src source, referenced string, lazy bool) ([]SoundGroup, *lazySounds, error) {
	if referenced == "" {
		return nil, nil, nil
	}

	path := src.shown(referenced)
	f, err := src.open(referenced)
	if err != nil {
		return nil, nil, fmt.Errorf("character: opening sound file %q: %w", path, err)
	}
	defer f.Close()

	data, err := readSized(f)
	if err != nil {
		return nil, nil, fmt.Errorf("character: reading sound file %q: %w", path, err)
	}

	openExternal := func(ref string) ([]byte, error) {
		return readReference(src, ref)
	}
	if lazy {
		return indexSoundGroups(data, path, openExternal)
	}
	groups, err := decodeSoundGroups(data, path, openExternal)
	return groups, nil, err
}

// readSized reads f whole into a buffer of its size, when it says its size:
// io.ReadAll grows its buffer a piece at a time and copies it each time.
func readSized(f fs.File) ([]byte, error) {
	info, err := f.Stat()
	if err != nil || info.Size() <= 0 || info.Size() > math.MaxInt32 {
		return io.ReadAll(f)
	}
	data := make([]byte, info.Size())
	n, err := io.ReadFull(f, data)
	if err == io.ErrUnexpectedEOF || err == io.EOF {
		return data[:n], nil
	}
	if err != nil {
		return nil, err
	}
	// A file that grew since Stat: take the rest.
	rest, err := io.ReadAll(f)
	if err != nil {
		return nil, err
	}
	return append(data, rest...), nil
}

// loadCommands opens and parses the .cmd file the reference points to.
//
// Unlike the other referenced files, a failure is non-fatal: it returns the
// normalized empty CommandFile plus a descriptive message naming the file and
// the failing step, which Load stores in Character.CommandError.
// referenced == "" (no cmd declared) yields the empty value and no message.
// See .vibe/decisions/031.
func loadCommands(src source, referenced string) (cmd.CommandFile, string) {
	empty := normalizeCommandFileForJSON(cmd.CommandFile{})
	if referenced == "" {
		return empty, ""
	}

	path := src.shown(referenced)
	f, err := src.open(referenced)
	if err != nil {
		return empty, fmt.Sprintf("character: opening command file %q: %v", path, err)
	}
	defer f.Close()

	file, err := cmd.Parse(f)
	if err != nil {
		return empty, fmt.Sprintf("character: parsing command file %q: %v", path, err)
	}
	return normalizeCommandFileForJSON(file), ""
}

// readReference reads the whole file a reference points to, opened like
// every other reference.
func readReference(src source, referenced string) ([]byte, error) {
	f, err := src.open(referenced)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	return readSized(f)
}
