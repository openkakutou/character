package def

import (
	"bytes"
	"fmt"
	"io"
	"maps"
	"slices"
	"sort"
	"strconv"
	"strings"

	"github.com/openkakutou/character/internal/textbom"
)

// srcLine is one source line split into its text and its own line ending
// ("\r\n", "\n", or "" for an unterminated last line).
type srcLine struct {
	body, eol string
}

// sourceLayout records, for the recognized keys of the sections Parse reads, the
// index of the source line holding each one. Scalar keys map "section.key"
// (lowercase) to every line carrying it, in source order (Parse takes the
// value from the first); ignored maps the line of a stateFiles or palettes
// slot to the later lines repeating its key, which Parse ignores; stateFiles and palettes list the lines in
// CharacterInfo order, with maxStateNumber and maxPaletteNumber the highest
// key numbers seen ("st" counts as 0; -1 and 0 when there are none).
type sourceLayout struct {
	lines                            []srcLine
	scalars                          map[string][]int
	stateFiles                       []int
	palettes                         []int
	movelists                        []int // the lines that declare a move list, in CharacterInfo order
	ignored                          map[int][]int
	maxStateNumber, maxPaletteNumber int
	sectionEnd                       map[string]int // last key line (or header) of the section's first occurrence, the one Parse reads
}

func splitLines(source []byte) []srcLine {
	var lines []srcLine
	s := string(source)
	for len(s) > 0 {
		i := strings.IndexByte(s, '\n')
		if i < 0 {
			lines = append(lines, srcLine{body: s})
			break
		}
		body, eol := s[:i], "\n"
		if strings.HasSuffix(body, "\r") {
			body, eol = body[:len(body)-1], "\r\n"
		}
		lines = append(lines, srcLine{body, eol})
		s = s[i+1:]
	}
	return lines
}

// indexSource mirrors Parse's line classification, recording line numbers.
func indexSource(source []byte) sourceLayout {
	l := sourceLayout{lines: splitLines(source), scalars: map[string][]int{}, ignored: map[int][]int{}, sectionEnd: map[string]int{}, maxStateNumber: -1}
	type entry struct{ number, line int }
	var sts, pals []entry
	type moveEntry struct {
		ref  MovelistRef
		line int
	}
	var moves []moveEntry
	seenStateKeys := map[string]bool{}
	firstLine := map[string]int{} // slot key -> line of its first occurrence
	seenSections := map[string]bool{}
	section := ""
	for n, ln := range l.lines {
		text := stripComment(ln.body)
		if text == "" {
			continue
		}
		if strings.HasPrefix(text, "[") {
			section = openSection(seenSections, text) // "" for what Parse ignores: edits never touch it
			if section != "" {
				l.sectionEnd[section] = n
			}
			continue
		}
		if section == "" {
			continue
		}
		key, value, ok := parseKeyValueLine(text)
		if !ok {
			continue
		}
		lk := strings.ToLower(key)
		slotID := section + "." + lk
		isSlotKey := section == "files" && (stateFileKeyPattern.MatchString(key) || paletteKeyPattern.MatchString(key))
		if first, repeated := firstLine[slotID]; isSlotKey && repeated {
			l.ignored[first] = append(l.ignored[first], n)
			l.sectionEnd[section] = n
			continue
		}
		if isSlotKey {
			firstLine[slotID] = n
		}
		switch {
		case scalarKeys[slotID]:
			l.scalars[slotID] = append(l.scalars[slotID], n)
		case section == "files" && stateFileKeyPattern.MatchString(key):
			number, _ := stateFileNumber(key, seenStateKeys)
			sts = append(sts, entry{number, n})
			l.maxStateNumber = max(l.maxStateNumber, number)
		case section == "files" && paletteKeyPattern.MatchString(key):
			number, _ := strconv.Atoi(paletteKeyPattern.FindStringSubmatch(key)[1])
			pals = append(pals, entry{number, n})
			l.maxPaletteNumber = max(l.maxPaletteNumber, number)
		default:
			if ref, isMovelist := movelistRef(key, unquote(value)); section == "files" && isMovelist {
				moves = append(moves, moveEntry{ref, n})
			}
		}
		l.sectionEnd[section] = n
	}
	sort.SliceStable(sts, func(i, j int) bool { return sts[i].number < sts[j].number })
	sort.SliceStable(pals, func(i, j int) bool { return pals[i].number < pals[j].number })
	sort.SliceStable(moves, func(i, j int) bool { return movelistBefore(moves[i].ref, moves[j].ref) })
	for _, m := range moves {
		l.movelists = append(l.movelists, m.line)
	}
	for _, e := range sts {
		l.stateFiles = append(l.stateFiles, e.line)
	}
	for _, e := range pals {
		l.palettes = append(l.palettes, e.line)
	}
	return l
}

func cloneInfo(i CharacterInfo) CharacterInfo {
	i.StateFiles = append([]string(nil), i.StateFiles...)
	i.Palettes = append([]string(nil), i.Palettes...)
	i.Movelists = append([]MovelistRef(nil), i.Movelists...)
	i.PalDefaults = slices.Clone(i.PalDefaults)
	i.PalKeymap = maps.Clone(i.PalKeymap)
	return i
}

// scalarField names one single-line key and the text a CharacterInfo gives it,
// "" when the key has no line.
type scalarField struct {
	section, key string
	kind         valueKind
	get          func(CharacterInfo) string
}

// valueKind says how the value of a key is quoted.
type valueKind int

const (
	plainValue  valueKind = iota // a new line has no quotes, a patched one keeps its own
	quotedValue                  // a new line has quotes, a patched one keeps its own
	numberValue                  // never between quotes, which Ikemen GO's Atoi reads as 0
)

// scalarFields is in Serialize's emission order, which fixes the order of
// inserted lines.
var scalarFields = append([]scalarField{
	{"info", "name", quotedValue, func(i CharacterInfo) string { return i.Name }},
	{"info", "displayname", quotedValue, func(i CharacterInfo) string { return i.DisplayName }},
	{"info", "lifebarname", quotedValue, func(i CharacterInfo) string { return i.LifebarName }},
	{"info", "author", quotedValue, func(i CharacterInfo) string { return i.Author }},
	{"info", "mugenversion", plainValue, func(i CharacterInfo) string { return i.MugenVersion }},
	{"info", "ikemenversion", plainValue, func(i CharacterInfo) string { return i.IkemenVersion }},
	{"info", "pal.defaults", numberValue, palDefaultsText},
	{"arcade", "intro.storyboard", plainValue, func(i CharacterInfo) string { return i.IntroStoryboard }},
	{"arcade", "ending.storyboard", plainValue, func(i CharacterInfo) string { return i.EndingStoryboard }},
	{"files", "sprite", plainValue, func(i CharacterInfo) string { return i.SpriteFile }},
	{"files", "model", plainValue, func(i CharacterInfo) string { return i.Model }},
	{"files", "anim", plainValue, func(i CharacterInfo) string { return i.AnimationFile }},
	{"files", "sound", plainValue, func(i CharacterInfo) string { return i.SoundFile }},
	{"files", "cmd", plainValue, func(i CharacterInfo) string { return i.CommandFile }},
	{"files", "cns", plainValue, func(i CharacterInfo) string { return i.ConstantsFile }},
	{"files", "stcommon", plainValue, func(i CharacterInfo) string { return i.StateCommonFile }},
}, keymapFields()...)

// keymapFields are the keys of [Palette Keymap].
func keymapFields() []scalarField {
	var fields []scalarField
	for _, key := range PaletteKeys {
		fields = append(fields, scalarField{"palette keymap", key, numberValue, func(i CharacterInfo) string {
			palette, written := i.PalKeymap[key]
			if !written {
				return ""
			}
			return strconv.Itoa(palette)
		}})
	}
	return fields
}

// palDefaultsText is the value of "pal.defaults", without a space: one would
// end the list for Ikemen GO.
func palDefaultsText(i CharacterInfo) string {
	var numbers []string
	for _, n := range i.PalDefaults {
		numbers = append(numbers, strconv.Itoa(n))
	}
	return strings.Join(numbers, ",")
}

// scalarKeys are the "section.key" of scalarFields.
var scalarKeys = func() map[string]bool {
	keys := map[string]bool{}
	for _, f := range scalarFields {
		keys[f.section+"."+f.key] = true
	}
	return keys
}()

// patchValue replaces only the value of a "key = value ; comment" line body,
// keeping the key, spacing, quoting style and trailing comment. A quoted
// original stays quoted.
func patchValue(body, value string) string { return patchText(body, value, true) }

// patchText is patchValue, with the quotes of the original kept or not.
func patchText(body, value string, keepQuotes bool) string {
	end := len(body)
	comment := ""
	if i := strings.IndexByte(body, ';'); i >= 0 {
		end, comment = i, body[i:]
	}
	eq := strings.IndexByte(body[:end], '=')
	rest := body[eq+1 : end]
	trimmed := strings.TrimSpace(rest)
	lead := rest[:len(rest)-len(strings.TrimLeft(rest, " \t"))]
	trail := rest[len(strings.TrimRight(rest, " \t")):]
	if keepQuotes && len(trimmed) >= 2 && trimmed[0] == '"' && trimmed[len(trimmed)-1] == '"' {
		value = `"` + value + `"`
	}
	return body[:eq+1] + lead + value + trail + comment
}

// SerializeEdited writes the Document's source to w with info applied,
// rewriting only what changed relative to the CharacterInfo as parsed
// (edits made to Document.Info itself are not the baseline). Rules:
//
//   - A field equal to its parsed value leaves its line byte-for-byte as is;
//     with no change at all the output equals the source exactly. Comments,
//     blank lines, ordering and unknown sections/keys are never touched.
//   - A changed value replaces only the value of its line: key spelling and
//     casing, spacing around "=", surrounding quotes (kept if the original
//     was quoted), trailing ";" comment and the line's own ending (CRLF/LF)
//     are kept. When a key repeats, the line Parse takes the value from
//     (the first one) is the one edited.
//   - A field cleared to its zero value has its line removed, every line
//     of the key if it repeats (nothing else).
//   - A field newly set gets a new line placed right after the last key line
//     of its section, in Serialize's field order. The names and Author are
//     quoted as Serialize does; file paths and numbers are not. If the
//     section is absent it is appended at the end of the file, preceded by a
//     blank line, with the header text Serialize writes. New lines use the
//     file's dominant line ending (LF on a tie or an empty file).
//   - StateFiles and Palettes are aligned by index with the existing
//     st/stN and palN lines in CharacterInfo order: differing entries are
//     patched, surplus lines removed (with the later lines repeating their
//     key, which Parse ignores), extra entries appended after the last
//     key line of [Files], each numbered from the highest existing number
//     plus one: "st" (number 0) then "stN", and "palN" starting at pal1.
//     Contiguous files get the numbers Serialize writes; sparse ones never
//     collide or reorder on reparse.
//   - Movelists are read-only here: movelist lines are never changed, added
//     or removed, so they always stay byte-for-byte as in the source.
func (d *Document) SerializeEdited(w io.Writer, info CharacterInfo) error {
	return d.serializeEdited(textbom.WithMark(w, d.mark), info)
}

func (d *Document) serializeEdited(w io.Writer, info CharacterInfo) error {
	l := d.layout
	eol := dominantEOL(l.lines)
	replace := map[int]string{}
	remove := map[int]bool{}
	adds := map[string][]string{}

	for _, f := range scalarFields {
		oldV, newV := f.get(d.baseline), f.get(info)
		if oldV == newV {
			continue
		}
		idxs := l.scalars[f.section+"."+f.key]
		present := len(idxs) > 0
		switch {
		case present && newV == "":
			for _, idx := range idxs {
				remove[idx] = true
			}
		case present:
			idx := idxs[0]
			replace[idx] = patchText(l.lines[idx].body, newV, f.kind != numberValue)
		case newV != "":
			value := newV
			if f.kind == quotedValue {
				value = fmt.Sprintf("%q", newV)
			}
			adds[f.section] = append(adds[f.section], f.key+" = "+value)
		}
	}

	align := func(lines []int, oldV, newV []string, maxNumber int, keyFor func(int) string) {
		if slices.Equal(oldV, newV) {
			return
		}
		for i := range lines {
			switch {
			case i >= len(newV):
				remove[lines[i]] = true
				for _, dup := range l.ignored[lines[i]] {
					remove[dup] = true // else it would take the slot's place on reparse
				}
			case i < len(oldV) && oldV[i] != newV[i]:
				replace[lines[i]] = patchValue(l.lines[lines[i]].body, newV[i])
			}
		}
		for i := len(lines); i < len(newV); i++ {
			maxNumber++
			adds["files"] = append(adds["files"], keyFor(maxNumber)+" = "+newV[i])
		}
	}
	align(l.stateFiles, d.baseline.StateFiles, info.StateFiles, l.maxStateNumber, func(i int) string {
		if i == 0 {
			return "st"
		}
		return fmt.Sprintf("st%d", i)
	})
	align(l.palettes, d.baseline.Palettes, info.Palettes, l.maxPaletteNumber, func(n int) string { return fmt.Sprintf("pal%d", n) })

	alignMovelists(l, d.baseline.Movelists, info.Movelists, replace, remove, adds)

	headers := map[string]string{"info": "[Info]", "files": "[Files]", "arcade": "[Arcade]", "palette keymap": "[Palette Keymap]"}
	var out bytes.Buffer
	insertAfter := map[int][]string{}
	var tail []string
	for _, sec := range []string{"info", "palette keymap", "files", "arcade"} {
		if len(adds[sec]) == 0 {
			continue
		}
		if anchor, ok := l.sectionEnd[sec]; ok {
			insertAfter[anchor] = adds[sec]
		} else {
			tail = append(tail, headers[sec])
			tail = append(tail, adds[sec]...)
		}
	}

	for n, ln := range l.lines {
		if !remove[n] {
			body := ln.body
			if r, ok := replace[n]; ok {
				body = r
			}
			out.WriteString(body)
			out.WriteString(ln.eol)
		}
		if ins := insertAfter[n]; len(ins) > 0 {
			if ln.eol == "" && !remove[n] {
				out.WriteString(eol)
			}
			for _, s := range ins {
				out.WriteString(s + eol)
			}
		}
	}
	if len(tail) > 0 {
		if len(l.lines) > 0 {
			if last := l.lines[len(l.lines)-1]; last.eol == "" {
				out.WriteString(eol)
			}
			out.WriteString(eol)
		}
		for _, s := range tail {
			out.WriteString(s + eol)
		}
	}

	if _, err := w.Write(out.Bytes()); err != nil {
		return fmt.Errorf("def: writing edited document: %w", err)
	}
	return nil
}

// alignMovelists pairs the move list lines of the file with the move lists asked, in order: a changed one
// is written again whole (its key may have changed), a missing one is removed, a new one goes after the last key of [Files].
func alignMovelists(l sourceLayout, oldV, newV []MovelistRef, replace map[int]string, remove map[int]bool, adds map[string][]string) {
	if slices.Equal(oldV, newV) {
		return
	}
	for i, line := range l.movelists {
		switch {
		case i >= len(newV):
			remove[line] = true
		case i < len(oldV) && oldV[i] != newV[i]:
			if oldV[i].Key == newV[i].Key {
				replace[line] = patchValue(l.lines[line].body, newV[i].File)
			} else {
				replace[line] = movelistLine(newV[i])
			}
		}
	}
	for i := len(l.movelists); i < len(newV); i++ {
		adds["files"] = append(adds["files"], movelistLine(newV[i]))
	}
}

func movelistLine(ref MovelistRef) string {
	key := ref.Key
	if key == "" {
		key = movelistKeyPrefix
		if ref.Index != 0 {
			key += strconv.Itoa(ref.Index)
		}
	}
	return key + " = " + ref.File
}

func dominantEOL(lines []srcLine) string {
	crlf, lf := 0, 0
	for _, ln := range lines {
		switch ln.eol {
		case "\r\n":
			crlf++
		case "\n":
			lf++
		}
	}
	if crlf > lf {
		return "\r\n"
	}
	return "\n"
}
