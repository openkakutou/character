package character

import (
	"bytes"
	"fmt"
	"reflect"
	"slices"
	"strings"

	"github.com/openkakutou/character/air"
	"github.com/openkakutou/character/cmd"
	"github.com/openkakutou/character/cns"
	"github.com/openkakutou/character/def"
	"github.com/openkakutou/character/zss"
)

// SerializeDef produces .def bytes for info, the write-path counterpart to
// def.Parse/def.ParseDocument. original is the .def file's own previously
// loaded bytes — empty when info describes a brand new character with no
// original file yet.
//
// When original is non-empty and info, once normalized the same way a JSON
// round trip already normalizes it (see normalizeCharacterInfoForJSON), is
// unchanged from what parsing original itself produces, the original bytes
// are written back out verbatim — a byte-exact round trip, matching
// def.Document's existing guarantee. If info was edited, only
// what differs is rewritten via def.Document.SerializeEdited, keeping the
// rest of original (comments, ordering) — see
// .vibe/decisions/033-format-preserving-edits-per-format-alignment.md. If
// original is empty, fresh text is generated via def.Serialize. Per-format
// exports and the JSON normalization stay as in decision 028.
//
// A malformed original returns a descriptive error (from def.ParseDocument)
// rather than silently falling back to a fresh serialize.
func SerializeDef(original []byte, info def.CharacterInfo) ([]byte, error) {
	edited := info
	normalizeCharacterInfoForJSON(&edited)

	if len(original) > 0 {
		doc, err := def.ParseDocument(bytes.NewReader(original))
		if err != nil {
			return nil, fmt.Errorf("character: parsing original character definition for save: %w", err)
		}

		baseline := doc.Info
		normalizeCharacterInfoForJSON(&baseline)
		if err := restoreLostBytes(reflect.ValueOf(baseline), reflect.ValueOf(&edited).Elem()); err != nil {
			return nil, err
		}

		if reflect.DeepEqual(baseline, edited) {
			var buf bytes.Buffer
			if err := doc.Serialize(&buf); err != nil {
				return nil, fmt.Errorf("character: writing unmodified character definition: %w", err)
			}
			return buf.Bytes(), nil
		}

		var buf bytes.Buffer
		if err := doc.SerializeEdited(&buf, edited); err != nil {
			return nil, fmt.Errorf("character: applying edits to original character definition: %w", err)
		}
		err = checkReadBack("character definition", buf.Bytes(), readDef, edited)
		if err != nil {
			return nil, err
		}
		return buf.Bytes(), nil
	}

	var buf bytes.Buffer
	if err := def.Serialize(&buf, edited); err != nil {
		return nil, fmt.Errorf("character: serializing new character definition: %w", err)
	}
	err := checkReadBack("character definition", buf.Bytes(), readDef, edited)
	if err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// SerializeAir produces .air bytes for animations, the write-path
// counterpart to air.Parse/air.ParseDocument. original is the .air file's
// own previously loaded bytes — empty when animations describes a brand
// new file with no original yet.
//
// Same byte-exact-when-unmodified / format-preserving-edit strategy as
// SerializeDef — see that function's doc comment and
// .vibe/decisions/033-format-preserving-edits-per-format-alignment.md.
func SerializeAir(original []byte, animations []air.Animation) ([]byte, error) {
	edited := normalizeAnimationsForJSON(animations)

	if len(original) > 0 {
		doc, err := air.ParseDocument(bytes.NewReader(original))
		if err != nil {
			return nil, fmt.Errorf("character: parsing original animation file for save: %w", err)
		}

		baseline := normalizeAnimationsForJSON(doc.Animations)
		if err := restoreLostBytes(reflect.ValueOf(baseline), reflect.ValueOf(&edited).Elem()); err != nil {
			return nil, err
		}

		if reflect.DeepEqual(baseline, edited) {
			var buf bytes.Buffer
			if err := doc.Serialize(&buf); err != nil {
				return nil, fmt.Errorf("character: writing unmodified animation file: %w", err)
			}
			return buf.Bytes(), nil
		}

		var buf bytes.Buffer
		if err := doc.SerializeEdited(&buf, edited); err != nil {
			return nil, fmt.Errorf("character: applying edits to original animation file: %w", err)
		}
		err = checkReadBack("animation file", buf.Bytes(), readAir, edited)
		if err != nil {
			return nil, err
		}
		return buf.Bytes(), nil
	}

	var buf bytes.Buffer
	if err := air.Serialize(&buf, edited); err != nil {
		return nil, fmt.Errorf("character: serializing new animation file: %w", err)
	}
	err := checkReadBack("animation file", buf.Bytes(), readAir, edited)
	if err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// normalizeAnimationsForJSON returns animations with every nil slice
// (itself, and each Frame's Clsn1/Clsn2) replaced by its non-nil empty
// equivalent — reusing normalizeAnimationForJSON's existing per-animation
// normalization (see load_bytes.go) across a whole slice, for the same
// reason normalizeCharacterInfoForJSON exists.
func normalizeAnimationsForJSON(animations []air.Animation) []air.Animation {
	if animations == nil {
		animations = []air.Animation{}
	}
	for i := range animations {
		normalizeAnimationForJSON(&animations[i])
	}
	return animations
}

// SerializeCns produces .cns bytes for states, the write-path counterpart
// to cns.Parse/cns.ParseDocument. original is the .cns file's own
// previously loaded bytes — empty when states describes a brand new file
// with no original yet.
//
// Same byte-exact-when-unmodified / format-preserving-edit strategy as
// SerializeDef — see that function's doc comment and
// .vibe/decisions/033-format-preserving-edits-per-format-alignment.md.
func SerializeCns(original []byte, states []cns.StateDef) ([]byte, error) {
	edited := normalizeStateDefsForJSON(states)

	if len(original) > 0 {
		doc, err := cns.ParseDocument(bytes.NewReader(original))
		if err != nil {
			return nil, fmt.Errorf("character: parsing original combat logic file for save: %w", err)
		}

		baseline := normalizeStateDefsForJSON(doc.StateDefs)
		if err := restoreLostBytes(reflect.ValueOf(baseline), reflect.ValueOf(&edited).Elem()); err != nil {
			return nil, err
		}

		if reflect.DeepEqual(baseline, edited) {
			var buf bytes.Buffer
			if err := doc.Serialize(&buf); err != nil {
				return nil, fmt.Errorf("character: writing unmodified combat logic file: %w", err)
			}
			return buf.Bytes(), nil
		}

		var buf bytes.Buffer
		if err := doc.SerializeEdited(&buf, edited); err != nil {
			return nil, fmt.Errorf("character: applying edits to original combat logic file: %w", err)
		}
		err = checkReadBack("combat logic file", buf.Bytes(), readCns, edited)
		if err != nil {
			return nil, err
		}
		return buf.Bytes(), nil
	}

	var buf bytes.Buffer
	if err := cns.Serialize(&buf, edited); err != nil {
		return nil, fmt.Errorf("character: serializing new combat logic file: %w", err)
	}
	err := checkReadBack("combat logic file", buf.Bytes(), readCns, edited)
	if err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// normalizeStateDefsForJSON returns states with every nil slice/map (itself,
// and each StateDef's Controllers/HeaderExprs/Triggers/Parameters) replaced
// by its non-nil empty equivalent — reusing normalizeStateDefForJSON's
// existing per-StateDef normalization (see load_bytes.go) across a whole
// slice, for the same reason normalizeCharacterInfoForJSON exists.
func normalizeStateDefsForJSON(states []cns.StateDef) []cns.StateDef {
	if states == nil {
		states = []cns.StateDef{}
	}
	for i := range states {
		normalizeStateDefForJSON(&states[i])
	}
	return states
}

// SerializeCmd produces .cmd bytes for file, the write-path counterpart to
// cmd.Parse/cmd.ParseDocument. original is the .cmd file's own previously
// loaded bytes — empty when file describes a brand new file with no
// original yet.
//
// Same byte-exact-when-unmodified / format-preserving-edit strategy as
// SerializeDef — see that function's doc comment and
// .vibe/decisions/033-format-preserving-edits-per-format-alignment.md.
func SerializeCmd(original []byte, file cmd.CommandFile) ([]byte, error) {
	edited := withoutStaleZeros(normalizeCommandFileForJSON(file))

	if len(original) > 0 {
		doc, err := cmd.ParseDocument(bytes.NewReader(original))
		if err != nil {
			return nil, fmt.Errorf("character: parsing original command file for save: %w", err)
		}

		baseline := normalizeCommandFileForJSON(doc.File)
		if err := restoreLostBytes(reflect.ValueOf(baseline), reflect.ValueOf(&edited).Elem()); err != nil {
			return nil, err
		}

		if reflect.DeepEqual(baseline, edited) {
			var buf bytes.Buffer
			if err := doc.Serialize(&buf); err != nil {
				return nil, fmt.Errorf("character: writing unmodified command file: %w", err)
			}
			return buf.Bytes(), nil
		}

		var buf bytes.Buffer
		if err := doc.SerializeEdited(&buf, edited); err != nil {
			return nil, fmt.Errorf("character: applying edits to original command file: %w", err)
		}
		err = checkReadBack("command file", buf.Bytes(), readCmd, edited)
		if err != nil {
			return nil, err
		}
		return buf.Bytes(), nil
	}

	var buf bytes.Buffer
	if err := cmd.Serialize(&buf, edited); err != nil {
		return nil, fmt.Errorf("character: serializing new command file: %w", err)
	}
	err := checkReadBack("command file", buf.Bytes(), readCmd, edited)
	if err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// normalizeCommandFileForJSON returns file with every nil slice/map
// (Remap, Commands, and States — via normalizeStateDefsForJSON) replaced by
// its non-nil empty equivalent, for the same reason
// normalizeCharacterInfoForJSON exists.
func normalizeCommandFileForJSON(file cmd.CommandFile) cmd.CommandFile {
	if file.Remap == nil {
		file.Remap = map[string]string{}
	}
	if file.Commands == nil {
		file.Commands = []cmd.Command{}
	}
	file.States = normalizeStateDefsForJSON(file.States)
	return file
}

// withoutStaleZeros is file with the ZeroTime and ZeroBufferTime of a time that
// is not 0 cleared: they say nothing there (see cmd.Command), and an editor that
// types a time over a written 0 may leave them. The caller's file is not changed.
func withoutStaleZeros(file cmd.CommandFile) cmd.CommandFile {
	if file.Defaults.Time != 0 {
		file.Defaults.ZeroTime = false
	}
	file.Commands = slices.Clone(file.Commands)
	for i := range file.Commands {
		c := &file.Commands[i]
		if c.Time != 0 {
			c.ZeroTime = false
		}
		if c.BufferTime != 0 {
			c.ZeroBufferTime = false
		}
	}
	return file
}

// SerializeZss produces .zss bytes for script, the write-path counterpart
// to zss.Parse/zss.ParseDocument. original is the .zss file's own
// previously loaded bytes — empty when script describes a brand new file
// with no original yet.
//
// Same byte-exact-when-unmodified / format-preserving-edit strategy as
// SerializeDef — see that function's doc comment and
// .vibe/decisions/033-format-preserving-edits-per-format-alignment.md.
func SerializeZss(original []byte, script zss.Script) ([]byte, error) {
	edited := normalizeScriptForJSON(script)

	if len(original) > 0 {
		doc, err := zss.ParseDocument(bytes.NewReader(original))
		if err != nil {
			return nil, fmt.Errorf("character: parsing original state script file for save: %w", err)
		}

		baseline := normalizeScriptForJSON(doc.Script)
		if err := restoreLostBytes(reflect.ValueOf(baseline), reflect.ValueOf(&edited).Elem()); err != nil {
			return nil, err
		}

		if reflect.DeepEqual(baseline, edited) {
			var buf bytes.Buffer
			if err := doc.Serialize(&buf); err != nil {
				return nil, fmt.Errorf("character: writing unmodified state script file: %w", err)
			}
			return buf.Bytes(), nil
		}

		var buf bytes.Buffer
		if err := doc.SerializeEdited(&buf, edited); err != nil {
			return nil, fmt.Errorf("character: applying edits to original state script file: %w", err)
		}
		err = checkReadBack("state script file", buf.Bytes(), readZss, withoutTrailingTrivia(edited))
		if err != nil {
			return nil, err
		}
		return buf.Bytes(), nil
	}

	var buf bytes.Buffer
	if err := zss.Serialize(&buf, edited); err != nil {
		return nil, fmt.Errorf("character: serializing new state script file: %w", err)
	}
	err := checkReadBack("state script file", buf.Bytes(), readZss, withoutTrailingTrivia(edited))
	if err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// normalizeScriptForJSON returns script with every nil slice/map (Blocks,
// and each Block's HeaderParams/Params/Ret) replaced by its non-nil empty
// equivalent, for the same reason normalizeCharacterInfoForJSON exists.
func normalizeScriptForJSON(script zss.Script) zss.Script {
	if script.Blocks == nil {
		script.Blocks = []zss.Block{}
	}
	for i := range script.Blocks {
		if script.Blocks[i].HeaderParams == nil {
			script.Blocks[i].HeaderParams = map[string]string{}
		}
		if script.Blocks[i].Params == nil {
			script.Blocks[i].Params = []string{}
		}
		if script.Blocks[i].Ret == nil {
			script.Blocks[i].Ret = []string{}
		}
	}
	return script
}

// normalizeCharacterInfoForJSON replaces every nil slice on info with its
// non-nil empty equivalent, in place — the same normalization LoadBytes
// already applies to Character's own JSON contract (see
// normalizeForJSON), needed here so a caller round-tripping an unmodified
// CharacterInfo through JSON (where an absent/empty list becomes "[]", not
// "null") is never spuriously treated as an edit.
func normalizeCharacterInfoForJSON(info *def.CharacterInfo) {
	if info.StateFiles == nil {
		info.StateFiles = []string{}
	}
	if info.Palettes == nil {
		info.Palettes = []string{}
	}
	if info.PalDefaults == nil {
		info.PalDefaults = []int{}
	}
	if info.PalKeymap == nil {
		info.PalKeymap = map[string]int{}
	}
}

// readDef, readAir, readCns and readCmd read saved text again, for checkReadBack.
func readDef(saved []byte) (def.CharacterInfo, error) {
	doc, err := def.ParseDocument(bytes.NewReader(saved))
	if err != nil {
		return def.CharacterInfo{}, err
	}
	return doc.Info, nil
}

func readAir(saved []byte) ([]air.Animation, error) {
	doc, err := air.ParseDocument(bytes.NewReader(saved))
	if err != nil {
		return nil, err
	}
	return doc.Animations, nil
}

func readCns(saved []byte) ([]cns.StateDef, error) {
	doc, err := cns.ParseDocument(bytes.NewReader(saved))
	if err != nil {
		return nil, err
	}
	return doc.StateDefs, nil
}

func readCmd(saved []byte) (cmd.CommandFile, error) {
	doc, err := cmd.ParseDocument(bytes.NewReader(saved))
	if err != nil {
		return cmd.CommandFile{}, err
	}
	return doc.File, nil
}

func readZss(saved []byte) (zss.Script, error) {
	doc, err := zss.ParseDocument(bytes.NewReader(saved))
	if err != nil {
		return zss.Script{}, err
	}
	return withoutTrailingTrivia(doc.Script), nil
}

// withoutTrailingTrivia is script with the blank and "#" lines that end its
// preamble and each body taken off. A comment above a header reads as the end of
// the body (or preamble) before it, so it moves to another body when the block
// before it goes away, with the text still right: the read-back does not look at
// those lines.
func withoutTrailingTrivia(script zss.Script) zss.Script {
	script.Preamble = trimTrailingTrivia(script.Preamble)
	blocks := make([]zss.Block, len(script.Blocks))
	copy(blocks, script.Blocks)
	for i := range blocks {
		blocks[i].Body = trimTrailingTrivia(blocks[i].Body)
	}
	script.Blocks = blocks
	return script
}

func trimTrailingTrivia(text string) string {
	lines := strings.Split(text, "\n")
	for len(lines) > 0 {
		last := strings.TrimSpace(lines[len(lines)-1])
		if last != "" && !strings.HasPrefix(last, "#") {
			break
		}
		lines = lines[:len(lines)-1]
	}
	return strings.Join(lines, "\n")
}
