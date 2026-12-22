package character

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/openkakutou/character/cns"
	"github.com/openkakutou/character/zss"
)

// State is one entry of Character.States: a state number and the parts that
// define it, one per file, in merge order. A state number >= 0 has a single
// part (its first definition across files); a negative state may have
// several, see mergeStates. See .vibe/decisions/035.
type State struct {
	Number int         `json:"number"`
	Parts  []StatePart `json:"parts"`
}

// StatePart is one file's definition of a state: exactly one of CNS (from a
// .cns state file or the .cmd file) or ZSS (a Statedef block of a .zss
// script) is set.
type StatePart struct {
	// File is the name of the file the part was loaded from, as in
	// ScriptFile.File for a .zss, the .def entry as written for a .cns, the
	// .def "cmd" entry for the .cmd file.
	File string        `json:"file"`
	CNS  *cns.StateDef `json:"cns,omitempty"`
	ZSS  *zss.Block    `json:"zss,omitempty"`
}

// StateError reports one state file that could not contribute to States: not
// found anywhere, unreadable, or unparseable, or a ZSS Statedef whose number
// cannot be keyed. It is non-fatal, same shape as ScriptFile.Error
// (.vibe/decisions/030-032).
type StateError struct {
	File  string `json:"file"`
	Error string `json:"error"`
}

// parsedStateFile is one state file's parsed content: cns states for a .cns
// or .cmd file, zss blocks for a .zss script. The caller lists the files in
// merge order.
type parsedStateFile struct {
	file string
	cns  []cns.StateDef
	zss  []zss.Block
}

// mergeStates builds Character.States from files, in the order given, the
// way Ikemen GO compiles them (src/compiler.go, commit 54d4148a):
//
//   - States appear in the order their number is first defined.
//   - A state number >= 0 keeps its first definition; later ones are skipped
//     (compiler.go:7538-7539, 8477-8478).
//   - A negative state accumulates one part per definition, earlier files
//     first, in ZSS always (compiler.go:8477-8478) and in CNS only when
//     ikemen is true, i.e. for an Ikemen GO character (compiler.go:7538-7539);
//     for a MUGEN character's CNS the first definition wins.
//   - A state defined twice inside one CNS file keeps its first definition
//     (compiler.go:7247-7260); inside one ZSS file the repeat is skipped and
//     reported (Ikemen GO rejects that file, compiler.go:8441-8448).
//
// A ZSS Statedef whose number is not a plain integer (zss.Block.NumberRaw)
// cannot be keyed: it is skipped and reported in the returned errors. The
// result is never nil, and its parts are normalized for JSON like the rest
// of a LoadBytes character.
func mergeStates(files []parsedStateFile, ikemen bool) ([]State, []StateError) {
	states := []State{}
	position := map[int]int{}
	var errs []StateError

	add := func(number int, part StatePart, accumulate bool) {
		i, defined := position[number]
		if !defined {
			position[number] = len(states)
			states = append(states, State{Number: number, Parts: []StatePart{part}})
			return
		}
		if accumulate {
			states[i].Parts = append(states[i].Parts, part)
		}
	}

	for _, file := range files {
		seenInFile := map[int]bool{}
		for _, def := range file.cns {
			if _, isConst := def.ConstantName(); isConst {
				errs = append(errs, StateError{
					File:  file.file,
					Error: fmt.Sprintf("character: state file %q: Statedef %q is a constant of the character, which this library does not read", file.file, def.NumberRaw),
				})
				continue
			}
			if seenInFile[def.Number] {
				continue
			}
			seenInFile[def.Number] = true
			normalizeStateDefForJSON(&def) // the copy only: States must marshal without null
			add(def.Number, StatePart{File: file.file, CNS: &def}, ikemen && def.Number < 0)
		}
		zssSeenInFile := map[int]bool{}
		for _, block := range file.zss {
			if block.Kind != zss.BlockKindStatedef {
				continue
			}
			if block.NumberRaw != "" {
				errs = append(errs, StateError{
					File:  file.file,
					Error: fmt.Sprintf("character: state script file %q: Statedef %q has no plain integer number", file.file, block.NumberRaw),
				})
				continue
			}
			if zssSeenInFile[block.Number] {
				// Ikemen GO rejects the whole file (compiler.go:8441-8448);
				// here the first definition stays and the repeat is reported.
				errs = append(errs, StateError{
					File:  file.file,
					Error: fmt.Sprintf("character: state script file %q: state %d already defined in the same file", file.file, block.Number),
				})
				continue
			}
			zssSeenInFile[block.Number] = true
			add(block.Number, StatePart{File: file.file, ZSS: &block}, block.Number < 0)
		}
	}
	return states, errs
}

// isIkemenVersion reports whether a .def "ikemenversion" value marks an
// Ikemen GO character: Ikemen GO parses it as dotted numbers and treats the
// character as legacy MUGEN when the first two are 0 or unreadable
// (common.go ParseIkemenVersion, compiler.go:8779).
func isIkemenVersion(version string) bool {
	parts := strings.Split(version, ".")
	for i := 0; i < len(parts) && i < 2; i++ {
		n, err := strconv.ParseUint(strings.TrimSpace(parts[i]), 10, 16)
		if err != nil {
			return false
		}
		if n != 0 {
			return true
		}
	}
	return false
}
