// Parse turns MUGEN/Ikemen GO .def text into a CharacterInfo — the read-path
// entry point for this package.
package def

import (
	"fmt"
	"io"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"

	"github.com/openkakutou/character/internal/ikemen"
	"github.com/openkakutou/character/internal/textbom"
)

// stateFileKeyPattern matches the "st", "st1", "st2", ... keys that
// contribute to CharacterInfo.StateFiles.
var stateFileKeyPattern = regexp.MustCompile(`(?i)^st(\d*)$`)

// paletteKeyPattern matches the "pal1", "pal2", ... keys that contribute to
// CharacterInfo.Palettes, capturing the palette number.
var paletteKeyPattern = regexp.MustCompile(`(?i)^pal(\d+)$`)

// stateFileNumber returns the sort number of a state file key ("st" is 0,
// like "st0": Ikemen GO compiler.go:8595-8601) and whether this is the first
// occurrence of the key, which it records in seen, case-insensitively. Ikemen
// GO keeps only the first value of a duplicated [Files] key (common.go:1085-1088,
// commit 54d4148a), so a later duplicate is ignored.
func stateFileNumber(key string, seen map[string]bool) (number int, first bool) {
	lower := strings.ToLower(key)
	if seen[lower] {
		return 0, false
	}
	seen[lower] = true
	if m := stateFileKeyPattern.FindStringSubmatch(key); m[1] != "" {
		number, _ = strconv.Atoi(m[1])
	}
	return number, true
}

// Ikemen GO's localcoord before a .def sets it (src/char.go:3508).
const (
	defaultLocalCoordWidth  = 320
	defaultLocalCoordHeight = 240
)

// readLocalCoord reads a "localcoord" value as ReadI32 does (src/common.go:
// 1102-1116): split on commas, the first two parts that are not empty set the
// width and the height through Atoi, the others are ignored. An empty value
// sets nothing. The value keeps its quotes, as in Ikemen GO.
func readLocalCoord(info *CharacterInfo, value string) {
	for i, part := range strings.Split(value, ",") {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		switch i {
		case 0:
			info.LocalCoordWidth = ikemen.Atoi(part)
		case 1:
			info.LocalCoordHeight = ikemen.Atoi(part)
		}
	}
}

// firstOfKey reports whether this is the first occurrence of a key the
// parser reads in a section, recording it in seen. Ikemen GO keeps only the
// first value of any duplicated key of a section (IniSection,
// common.go:1079-1088, commit 54d4148a), for [Info] (char.go reads name,
// author, mugenversion, ikemenversion through that map) and [Files]
// (char.go:4279-4290) alike.
func firstOfKey(seen map[string]bool, section, key string) bool {
	id := section + "." + strings.ToLower(key)
	if seen[id] {
		return false
	}
	seen[id] = true
	return true
}

// Parse reads MUGEN/Ikemen GO .def character definition text from r and
// returns the CharacterInfo it describes.
//
// Only the first "[Info]", "[Files]", "[Arcade]" and "[Palette Keymap]" sections (matched case-insensitively) are
// recognized; any other section's lines are skipped without validation, and
// parsing continues into the next known section rather than aborting — see
// .vibe/decisions/009-def-parse-ignores-unknown-sections.md. Within a known
// section, an unrecognized key is likewise ignored. Comment lines (';',
// whole-line or trailing) are stripped before parsing. Values may optionally
// be wrapped in double quotes, which are removed. StateFiles are ordered by
// numeric suffix, "st" counting as 0; for every key read from [Info] and
// [Files] only the first value of a duplicated key is kept; Palettes by numeric suffix; ties keep file order (per CharacterInfo's documented field order). An empty
// input returns a zero-value CharacterInfo and a nil error. A header that does
// not end with "]" ends the section before it and is skipped with its lines, as
// in Ikemen GO; only a reader that fails is an error. A content line inside a known section
// that isn't a valid key=value pair (missing "=") is ignored rather than
// erroring, the same way an unrecognized key already is — real MUGEN/Ikemen
// engines tolerate it.
func Parse(r io.Reader) (CharacterInfo, error) {
	text, err := textbom.ReadText(r)
	if err != nil {
		return CharacterInfo{}, fmt.Errorf("def: reading character definition source: %w", err)
	}
	scanner := textbom.Lines(text)

	info := CharacterInfo{LocalCoordWidth: defaultLocalCoordWidth, LocalCoordHeight: defaultLocalCoordHeight}
	var currentSection string

	type paletteEntry struct {
		number int
		path   string
	}
	var palettes []paletteEntry
	var stateFiles []paletteEntry
	seenStateKeys := map[string]bool{}
	seenKeys := map[string]bool{}
	seenSections := map[string]bool{}
	var movelists []MovelistRef

	for scanner.Scan() {
		line := stripComment(scanner.Text())
		if line == "" {
			continue
		}

		if strings.HasPrefix(line, "[") {
			currentSection = openSection(seenSections, line)
			continue
		}

		if currentSection == "" {
			// Content of an unrecognized section has no place in
			// CharacterInfo; skip it without validation.
			continue
		}

		key, value, ok := parseKeyValueLine(line)
		if !ok {
			// A content line inside a known section that isn't a valid
			// key=value pair (a decorative separator, a truncated leftover
			// key) is ignored, the same way an unrecognized key already is —
			// real MUGEN/Ikemen engines tolerate it. See backlog item 044.
			continue
		}

		switch currentSection {
		case "arcade":
			switch {
			case strings.EqualFold(key, "intro.storyboard") && firstOfKey(seenKeys, currentSection, key):
				info.IntroStoryboard = unquote(value)
			case strings.EqualFold(key, "ending.storyboard") && firstOfKey(seenKeys, currentSection, key):
				info.EndingStoryboard = unquote(value)
			}
		case "info":
			lowerKey := strings.ToLower(key)
			if !firstOfKey(seenKeys, currentSection, lowerKey) {
				continue
			}
			switch lowerKey {
			case "name":
				info.Name = unquote(value)
			case "displayname":
				info.DisplayName = unquote(value)
			case "lifebarname":
				info.LifebarName = unquote(value)
			case "author":
				info.Author = unquote(value)
			case "mugenversion":
				info.MugenVersion = unquote(value)
			case "ikemenversion":
				info.IkemenVersion = unquote(value)
			case "pal.defaults":
				info.PalDefaults = ikemen.ReadI32List(value)
			case "localcoord":
				readLocalCoord(&info, value)
			}
		case "palette keymap":
			lowerKey := strings.ToLower(key)
			if !firstOfKey(seenKeys, currentSection, lowerKey) || value == "" {
				continue
			}
			if !slices.Contains(PaletteKeys[:], lowerKey) {
				continue
			}
			if info.PalKeymap == nil {
				info.PalKeymap = map[string]int{}
			}
			// A value whose first part is empty (",5") leaves ReadI32's 0.
			info.PalKeymap[lowerKey], _ = ikemen.ReadI32(value)
		case "files":
			value = unquote(value)
			if !stateFileKeyPattern.MatchString(key) && !firstOfKey(seenKeys, currentSection, key) {
				continue
			}
			switch {
			case strings.EqualFold(key, "sprite"):
				info.SpriteFile = value
			case strings.EqualFold(key, "model"):
				info.Model = value
			case strings.EqualFold(key, "anim"):
				info.AnimationFile = value
			case strings.EqualFold(key, "sound"):
				info.SoundFile = value
			case strings.EqualFold(key, "cmd"):
				info.CommandFile = value
			case strings.EqualFold(key, "cns"):
				info.ConstantsFile = value
			case strings.EqualFold(key, "stcommon"):
				info.StateCommonFile = value
			case stateFileKeyPattern.MatchString(key):
				number, first := stateFileNumber(key, seenStateKeys)
				if first {
					stateFiles = append(stateFiles, paletteEntry{number: number, path: value})
				}
			case paletteKeyPattern.MatchString(key):
				m := paletteKeyPattern.FindStringSubmatch(key)
				number, _ := strconv.Atoi(m[1])
				palettes = append(palettes, paletteEntry{number: number, path: value})
			default:
				if ref, ok := movelistRef(key, value); ok {
					movelists = append(movelists, ref)
				}
			}
			// Any other key within [Files] is unrecognized and ignored.
		}
	}

	if len(stateFiles) > 0 {
		sort.SliceStable(stateFiles, func(i, j int) bool { return stateFiles[i].number < stateFiles[j].number })
		info.StateFiles = make([]string, len(stateFiles))
		for i, s := range stateFiles {
			info.StateFiles[i] = s.path
		}
	}

	if len(palettes) > 0 {
		sort.SliceStable(palettes, func(i, j int) bool { return palettes[i].number < palettes[j].number })
		info.Palettes = make([]string, len(palettes))
		for i, p := range palettes {
			info.Palettes[i] = p.path
		}
	}

	sort.SliceStable(movelists, func(i, j int) bool { return movelistBefore(movelists[i], movelists[j]) })
	info.Movelists = movelists

	return info, nil
}

// movelistKeyPrefix starts every move list key: "movelist", "movelist0",
// "movelist1", ...
const movelistKeyPrefix = "movelist"

// movelistRef reads a [Files] key/value as a move list declaration the way
// Ikemen GO's loadMovelists does (src/char.go:3425-3452, commit
// 54d4148a728153c2097a0fb899a06812b2d3e193): the key is matched
// case-insensitively, "movelist" alone is index 0, a decimal suffix is the
// index, and an empty value, a negative index or any other suffix declares
// nothing.
func movelistRef(key, value string) (MovelistRef, bool) {
	lower := strings.ToLower(key)
	if !strings.HasPrefix(lower, movelistKeyPrefix) || value == "" {
		return MovelistRef{}, false
	}
	suffix := lower[len(movelistKeyPrefix):]
	if suffix == "" {
		return MovelistRef{Key: key, Index: 0, File: value}, true
	}
	index, err := strconv.Atoi(suffix)
	if err != nil || index < 0 {
		return MovelistRef{}, false
	}
	return MovelistRef{Key: key, Index: index, File: value}, true
}

// movelistBefore is the order Parse lists move lists in: by index, the bare key first.
func movelistBefore(a, b MovelistRef) bool {
	if a.Index != b.Index {
		return a.Index < b.Index
	}
	return isBareMovelistKey(a.Key) && !isBareMovelistKey(b.Key)
}

// isBareMovelistKey reports whether key is "movelist" without an index, which
// Ikemen GO tries before "movelist0" (src/char.go:3445-3446).
func isBareMovelistKey(key string) bool {
	return strings.EqualFold(key, movelistKeyPrefix)
}

// stripComment removes a ".def" comment from line — everything from the
// first ';' to the end of the line, whether the comment stands on its own
// line or trails after real content — and trims surrounding whitespace from
// what remains.
func stripComment(line string) string {
	if idx := strings.IndexByte(line, ';'); idx != -1 {
		line = line[:idx]
	}
	return strings.TrimSpace(line)
}

// parseKeyValueLine splits a "key = value" line on its first '=', trimming
// whitespace from both sides and cutting the key at its first space. The value
// keeps its quotes: Ikemen GO takes them off a text (see unquote) and not off a
// number. ok is false if line has no '=' or an empty key.
func parseKeyValueLine(line string) (key, value string, ok bool) {
	idx := strings.IndexByte(line, '=')
	if idx == -1 {
		return "", "", false
	}
	key = strings.TrimSpace(line[:idx])
	if key == "" {
		return "", "", false
	}
	// Ikemen GO's ReadIniSection ends a name at its first space or tab
	// (common.go:1075): "name x = y" is name = y.
	if i := strings.IndexAny(key, " \t"); i >= 0 {
		key = key[:i]
	}
	return key, strings.TrimSpace(line[idx+1:]), true
}

// unquote removes a matching pair of surrounding double quotes from s, if
// present.
func unquote(s string) string {
	if len(s) >= 2 && s[0] == '"' && s[len(s)-1] == '"' {
		return s[1 : len(s)-1]
	}
	return s
}

// openSection is the section a header line opens: "info", "files", "arcade" or
// "palette keymap" for the first of each, recorded in seen, and "" for any
// other line that starts with "[", whose lines are not read: another section, a
// later one of the same name, or a header Ikemen GO gives no name to because it
// does not end with "]". Ikemen GO reads only the first of each
// (compiler.go:8580-8593, system.go:5573-5652 @ 54d4148a) and any [Palette ...]
// whose text starts with "keymap" (system.go:5622-5623).
func openSection(seen map[string]bool, line string) string {
	name, rest := ikemen.SectionName(line)
	switch name {
	case "info", "files", "arcade":
	case "palette ":
		if !strings.HasPrefix(strings.ToLower(rest), "keymap") {
			return ""
		}
		name = "palette keymap"
	default:
		return ""
	}
	if seen[name] {
		return ""
	}
	seen[name] = true
	return name
}
