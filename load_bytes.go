package character

import (
	"bytes"
	"fmt"
	"io/fs"
	"strings"

	"github.com/openkakutou/character/air"
	"github.com/openkakutou/character/cmd"
	"github.com/openkakutou/character/cns"
	"github.com/openkakutou/character/def"
	"github.com/openkakutou/sff"
)

// LoadBytes assembles a fully populated Character from .def/.air/.sff/.cns
// content already held in memory as byte buffers, rather than read from a
// filesystem path the way Load does.
//
// It exists for consumers with no filesystem access — chiefly the WASM
// entrypoint (cmd/wasm), whose JS caller has already fetched or selected
// each file's bytes itself. Unlike Load, LoadBytes does not resolve or
// follow the .def file's own referenced file paths: the caller supplies the
// .air/.sff/.cns content directly, already knowing which bytes belong to
// which file.
//
// The returned Character is JSON-marshal-ready for that same JS boundary:
// every slice and map reachable from it is guaranteed non-nil (encoding/json
// renders empty as "[]"/"{}", never "null" — see
// .vibe/decisions/019-wasm-entrypoint-byte-buffer-loading-and-json-contract.md).
//
// A malformed or truncated buffer for defBytes, airBytes or sffBytes, or a
// non-empty malformed cnsBytes, returns a descriptive error naming which one
// failed, rather than panicking; cnsBytes may be empty (no .cns: a character
// may carry its states in .zss alone); on any error the returned Character is always nil, never
// partially populated. sndBytes is the exception: it may be nil or empty,
// meaning "no sound data supplied" (the caller's character has no
// SoundFile, or chose not to fetch it) — not an error, mirroring how an
// empty SoundFile is already optional for Load. A non-empty sndBytes that
// isn't a valid .snd file is a hard error like the others. A v2
// external-file-reference entry cannot be resolved here (LoadBytes has no
// filesystem access, unlike Load) and reports a descriptive error if one is
// actually encountered. See .vibe/decisions/029.
//
// cmdBytes is likewise optional (nil or empty = no .cmd supplied, not an
// error) but, unlike sndBytes, a non-empty malformed one is NOT an error:
// the load succeeds, Commands is the normalized empty value and
// CommandError describes the failure. See .vibe/decisions/031.
//
// stateFiles supplies the state files the .def declares (st, stN, stcommon),
// .cns and .zss alike, keyed by the .def entry text, with separators and
// letter case ignored (nil = none). They are merged into Character.States
// like Load does (see .vibe/decisions/035): the caller supplies stcommon's
// bytes under its .def entry text, as there is no folder to search. A
// declared file that is not supplied, or does not parse, is reported in
// Character.StateErrors (and in its Scripts entry's Error for a .zss), not
// as a failure of the load.
//
// movelistFiles supplies the move list text files the .def declares
// ("movelist", "movelistN"), keyed by the .def value as written, with
// separators and letter case ignored (nil = none). A declared file that is not
// supplied is reported in its Movelists entry's Error, not as a failure of the
// load.
//
// Ikemen GO's fallback applies to a non-.zss entry (e.g.
// "stcommon = common1.cns") that is not found: its "<entry>.zss" sibling is
// loaded. Supply that script under the key "<entry>.zss" (e.g.
// "common1.cns.zss"), matching its name on disk. See .vibe/decisions/032.
func LoadBytes(defBytes, airBytes, sffBytes, cnsBytes, sndBytes, cmdBytes []byte, stateFiles, movelistFiles map[string][]byte) (*Character, error) {
	info, err := def.Parse(bytes.NewReader(defBytes))
	if err != nil {
		return nil, fmt.Errorf("character: parsing character definition bytes: %w", err)
	}

	animations, err := air.Parse(bytes.NewReader(airBytes))
	if err != nil {
		return nil, fmt.Errorf("character: parsing animation bytes: %w", err)
	}

	// A 3D character (model set) may have no sprite sheet at all.
	var sprites []sff.SpriteGroup
	if len(sffBytes) > 0 || info.Model == "" {
		sprites, err = sff.Load(bytes.NewReader(sffBytes))
		if err != nil {
			return nil, fmt.Errorf("character: loading sprite bytes: %w", err)
		}
	}

	stateDefs, err := cns.Parse(bytes.NewReader(cnsBytes))
	if err != nil {
		return nil, fmt.Errorf("character: parsing combat logic bytes: %w", err)
	}

	normalizedMovelists := make(map[string][]byte, len(movelistFiles))
	for name, data := range movelistFiles {
		normalizedMovelists[normalizeFileKey(name)] = data
	}
	movelists := resolveMovelists(info.Movelists, func(file string) ([]byte, error) {
		data, ok := normalizedMovelists[normalizeFileKey(file)]
		if !ok {
			return nil, fmt.Errorf("not supplied: %w", fs.ErrNotExist)
		}
		return data, nil
	})

	var sounds []SoundGroup
	if len(sndBytes) > 0 {
		sounds, err = decodeSoundGroups(sndBytes, "sound bytes", nil)
		if err != nil {
			return nil, err
		}
	}

	var commands cmd.CommandFile
	var commandErr string
	if len(cmdBytes) > 0 {
		var perr error
		commands, perr = ParseCmd(cmdBytes)
		if perr != nil {
			commands, commandErr = cmd.CommandFile{}, perr.Error()
		}
	}

	normalized := make(map[string][]byte, len(stateFiles))
	for name, data := range stateFiles {
		normalized[normalizeFileKey(name)] = data
	}
	scripts, states, stateErrs := resolveStateFiles(info, commands, func(entry string) ([]byte, error) {
		data, ok := normalized[normalizeFileKey(entry)]
		if !ok {
			return nil, fmt.Errorf("not supplied: %w", fs.ErrNotExist)
		}
		return data, nil
	})

	c := &Character{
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
		Commands:         commands,
		CommandError:     commandErr,
		Movelists:        movelists,
	}
	normalizeForJSON(c)
	return c, nil
}

// normalizeFileKey folds a .def entry to the form the stateFiles and movelistFiles keys are compared
// in: forward slashes, lower case.
func normalizeFileKey(name string) string {
	return strings.ToLower(strings.ReplaceAll(name, "\\", "/"))
}

// normalizeForJSON replaces every nil slice/map reachable from c with its
// non-nil, empty equivalent, in place. Parsers are free to leave a nil slice
// or map when a file declares nothing for it (idiomatic, zero-cost Go); this
// function exists solely so LoadBytes's JSON output never surprises a JS
// caller with "null" where an empty, iterable collection was expected.
func normalizeForJSON(c *Character) {
	if c.Animations == nil {
		c.Animations = []air.Animation{}
	}
	for i := range c.Animations {
		normalizeAnimationForJSON(&c.Animations[i])
	}

	if c.Sprites == nil {
		c.Sprites = []sff.SpriteGroup{}
	}
	for i := range c.Sprites {
		if c.Sprites[i].Sprites == nil {
			c.Sprites[i].Sprites = []sff.Sprite{}
		}
	}

	if c.StateDefs == nil {
		c.StateDefs = []cns.StateDef{}
	}
	for i := range c.StateDefs {
		normalizeStateDefForJSON(&c.StateDefs[i])
	}

	if c.StateFiles == nil {
		c.StateFiles = []string{}
	}
	if c.Palettes == nil {
		c.Palettes = []string{}
	}

	c.Commands = normalizeCommandFileForJSON(c.Commands)

	if c.Scripts == nil {
		c.Scripts = []ScriptFile{}
	}

	if c.Sounds == nil {
		c.Sounds = []SoundGroup{}
	}
	for i := range c.Sounds {
		if c.Sounds[i].Sounds == nil {
			c.Sounds[i].Sounds = []Sound{}
		}
		for j := range c.Sounds[i].Sounds {
			if c.Sounds[i].Sounds[j].PCM == nil {
				c.Sounds[i].Sounds[j].PCM = []int16{}
			}
		}
	}
}

func normalizeAnimationForJSON(a *air.Animation) {
	if a.Frames == nil {
		a.Frames = []air.Frame{}
	}
	for i := range a.Frames {
		if a.Frames[i].Clsn1 == nil {
			a.Frames[i].Clsn1 = []air.ClsnBox{}
		}
		if a.Frames[i].Clsn2 == nil {
			a.Frames[i].Clsn2 = []air.ClsnBox{}
		}
	}
}

func normalizeStateDefForJSON(s *cns.StateDef) {
	if s.HeaderExprs == nil {
		s.HeaderExprs = map[string]string{}
	}
	if s.Written == nil {
		s.Written = map[string]string{}
	}
	if s.Controllers == nil {
		s.Controllers = []cns.Controller{}
	}
	for i := range s.Controllers {
		if s.Controllers[i].Triggers == nil {
			s.Controllers[i].Triggers = []string{}
		}
		if s.Controllers[i].TriggerAll == nil {
			s.Controllers[i].TriggerAll = []string{}
		}
		if s.Controllers[i].TriggerGroups == nil {
			s.Controllers[i].TriggerGroups = [][]string{}
		}
		if s.Controllers[i].TriggerLines == nil {
			s.Controllers[i].TriggerLines = []cns.TriggerLine{}
		}
		if s.Controllers[i].Parameters == nil {
			s.Controllers[i].Parameters = map[string]string{}
		}
	}
}
