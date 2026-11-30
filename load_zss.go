package character

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"path"
	"strings"

	"github.com/openkakutou/character/cmd"
	"github.com/openkakutou/character/cns"
	"github.com/openkakutou/character/def"
	"github.com/openkakutou/character/zss"
)

// ScriptFile is one .zss state script referenced from a .def [Files]
// section (st, stN or stcommon), see .vibe/decisions/032.
type ScriptFile struct {
	// File is the name the script was actually loaded under: the .def entry
	// as written, or "<entry>.zss" when the entry was not found and Ikemen
	// GO's fallback applied.
	File string `json:"file"`
	// Script is the parsed script, the normalized empty value when Error is
	// set.
	Script zss.Script `json:"script"`
	// Error is non-empty when the .zss could not be read or parsed. It is
	// non-fatal: the load still succeeds, same shape as CommandError
	// (.vibe/decisions/031).
	Error string `json:"error,omitempty"`
}

// resolveStateFiles applies Ikemen GO's state file selection to info: each
// StateFiles entry in order, then the .cmd file's states (commands.RealStates,
// file info.CommandFile), then StateCommonFile, the order Ikemen GO compiles
// them in (src/compiler.go:8776-8807). It returns the .zss scripts (for
// Character.Scripts), the merged state table (Character.States, see
// mergeStates) and the problems met (Character.StateErrors).
//
// read returns the content of an entry, and must report a missing file with
// an error matching fs.ErrNotExist (only that triggers the fallback below).
//
//   - An entry whose extension is ".zss" (case-insensitive, exact: Ikemen
//     GO's check is an unanchored regex, so ".zssx" would match there) is
//     read as a .zss script; a read or parse failure is reported in
//     ScriptFile.Error and in the state errors.
//   - Any other entry is read as a .cns state file. Only when it is not
//     found is "<entry>.zss" tried, and loaded if present (File =
//     "<entry>.zss"); when neither exists the entry is reported as not
//     found.
//
// A file that fails is left out of the merge, the others are still merged.
// Scripts is never nil, the errors are nil when there are none.
func resolveStateFiles(info def.CharacterInfo, commands cmd.CommandFile, read func(entry string) ([]byte, error)) ([]ScriptFile, []State, []StateError) {
	scripts := []ScriptFile{}
	var files []parsedStateFile
	var errs []StateError

	load := func(entry string) {
		if entry == "" {
			return
		}
		file, script, problem := loadStateFile(entry, read)
		if script != nil {
			scripts = append(scripts, *script)
		}
		if problem != "" {
			errs = append(errs, StateError{File: file.file, Error: problem})
			return
		}
		files = append(files, file)
	}

	for _, entry := range info.StateFiles {
		load(entry)
	}
	// Only the real states: Ikemen GO skips every line of a .cmd before its
	// first real "[Statedef " header (compiler.go:7235-7238).
	if info.CommandFile != "" && len(commands.RealStates) > 0 {
		files = append(files, parsedStateFile{file: info.CommandFile, cns: commands.RealStates})
	}
	load(info.StateCommonFile)

	states, mergeErrs := mergeStates(files, isIkemenVersion(info.IkemenVersion))
	return scripts, states, append(errs, mergeErrs...)
}

// loadStateFile reads and parses one non-empty state file entry, applying the
// .zss selection described on resolveStateFiles. It returns the parsed file,
// the script when the file was read as .zss, and a non-empty problem when the
// file could not be used.
func loadStateFile(entry string, read func(entry string) ([]byte, error)) (parsedStateFile, *ScriptFile, string) {
	if isZssName(entry) {
		data, err := read(entry)
		return parseZssStateFile(entry, data, err)
	}
	data, err := read(entry)
	if !errors.Is(err, fs.ErrNotExist) {
		file, problem := parseCnsStateFile(entry, data, err)
		return file, nil, problem
	}
	fallback := entry + ".zss"
	data, err = read(fallback)
	if !errors.Is(err, fs.ErrNotExist) {
		return parseZssStateFile(fallback, data, err)
	}
	return parsedStateFile{file: entry}, nil, fmt.Sprintf("character: state file %q not found", entry)
}

// parseZssStateFile parses the already-read content of one .zss state file.
func parseZssStateFile(file string, data []byte, readErr error) (parsedStateFile, *ScriptFile, string) {
	script := parseScript(file, data, readErr)
	return parsedStateFile{file: file, zss: script.Script.Blocks}, &script, script.Error
}

// parseCnsStateFile parses the already-read content of one .cns state file.
func parseCnsStateFile(file string, data []byte, readErr error) (parsedStateFile, string) {
	if readErr != nil {
		return parsedStateFile{file: file}, fmt.Sprintf("character: opening state file %q: %v", file, readErr)
	}
	states, err := cns.Parse(bytes.NewReader(data))
	if err != nil {
		return parsedStateFile{file: file}, fmt.Sprintf("character: parsing state file %q: %v", file, err)
	}
	return parsedStateFile{file: file, cns: states}, ""
}

// isZssName reports whether name has the extension ".zss", ignoring case.
func isZssName(name string) bool {
	return strings.EqualFold(path.Ext(strings.ReplaceAll(name, "\\", "/")), ".zss")
}

// parseScript parses the already-read content of one .zss, turning a read
// error (readErr) or a parse failure into the entry's Error.
func parseScript(file string, data []byte, readErr error) ScriptFile {
	empty := ScriptFile{File: file, Script: normalizeScriptForJSON(zss.Script{})}
	if readErr != nil {
		empty.Error = fmt.Sprintf("character: opening state script file %q: %v", file, readErr)
		return empty
	}
	script, err := zss.Parse(bytes.NewReader(data))
	if err != nil {
		empty.Error = fmt.Sprintf("character: parsing state script file %q: %v", file, err)
		return empty
	}
	return ScriptFile{File: file, Script: normalizeScriptForJSON(script)}
}
