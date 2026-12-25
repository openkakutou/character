package cmd

import (
	"bytes"
	"fmt"
	"github.com/openkakutou/character/internal/lineedit"
	"io"
	"maps"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"

	"github.com/openkakutou/character/cns"
	"github.com/openkakutou/character/internal/textbom"
)

// Format-preserving edits (see
// .vibe/decisions/033-format-preserving-edits-per-format-alignment.md).
//
// Rules, all deterministic. Two passes run in sequence on disjoint lines:
// first the linked state (see below), then the Remap/Defaults/Command
// sections; neither touches the other's lines. Unrelated sections, comments,
// blank lines, order and line endings stay byte-exact; an edited file equal
// to the parsed content reproduces the source exactly.
//   - Leading trivia (comments and blank lines directly above a header)
//     belongs to that header's section and is deleted with it. A section runs
//     from its trivia to the trivia of the next bracket line of any kind.
//   - Only the first [Remap] and [Defaults] are edited (Parse reads only
//     those); a later one stays as written. A repeated key is patched on its
//     first line, the one Parse keeps.
//   - [Remap]: a changed value is patched on its source line, keeping
//     key spelling, spacing, the trailing ";" comment and the line ending; a
//     removed key's lines are deleted; new keys are appended, sorted, after
//     the last key line of the [Remap] section. A missing section is
//     created (Serialize's text) just before the first [Defaults], [Command],
//     [Statedef]/[State] section, or at end of file when there is none.
//   - [Defaults]: command.time / command.buffer.time (any key casing) are
//     patched in place; a newly needed key is appended after the last key
//     line (time first); a time that is no longer set (0 without ZeroTime)
//     deletes its line; a missing section is created before the first
//     [Command]/[Statedef]/[State] section, or at end of file.
//   - [Command] (any section whose name starts with "command"): commands are aligned by longest common subsequence on full
//     Command equality; unmatched runs are paired positionally as
//     modifications: only the name/command/time/buffer.time lines that
//     changed are patched, a zero time/buffer.time without its
//     ZeroTime/ZeroBufferTime deletes its line ("not set"), a newly
//     needed key is appended after the section's last key line (name,
//     command, time, buffer.time order). A surplus edited command is inserted,
//     as Serialize writes it, right after the section of the nearest
//     preceding surviving command, else before the first [Command], else
//     before the first [Statedef]/[State] section, else at end of file. A
//     surplus source command is deleted with its leading trivia. Same-name
//     commands (alternative inputs) are ordinary distinct elements.
//   - States: delegated to cns.EditSource over the same source, so the
//     [Statedef -1] block is patched in place. When the source has no
//     [Statedef -1] (implicit header, see ensureImplicitStatedef) a marked
//     synthetic header is given to cns and removed again from its output, so
//     it is never written.
//   - Generated lines use the file's dominant line ending.

const implicitMarker = ";kakutou-implicit-statedef"

var implicitHeaderPattern = regexp.MustCompile(`(?i)^\s*\[\s*statedef\s+-1\s*\]`)

type sectionKind int

const (
	kindOther sectionKind = iota
	kindRemap
	kindDefaults
	kindCommand
	kindState // [Statedef ...] / [State ...]
)

type section struct {
	kind                sectionKind
	trivia, header, end int
	keys                map[string][]int // lowercase key -> lines
	lastKV              int              // last key line, header when none
}

type textIndex struct {
	lines    []string // each keeps its terminator
	eol      string
	sections []section
}

func splitLines(src string) []string {
	var lines []string
	for src != "" {
		n := strings.IndexByte(src, '\n') + 1
		if n == 0 {
			n = len(src)
		}
		lines = append(lines, src[:n])
		src = src[n:]
	}
	return lines
}

func dominantEOL(src []byte) string {
	if crlf := bytes.Count(src, []byte("\r\n")); crlf > bytes.Count(src, []byte("\n"))-crlf {
		return "\r\n"
	}
	return "\n"
}

func indexText(src []byte) *textIndex {
	ix := &textIndex{lines: splitLines(string(src)), eol: dominantEOL(src)}
	var brackets []int
	for i, l := range ix.lines {
		if strings.HasPrefix(stripComment(l), "[") {
			brackets = append(brackets, i)
		}
	}
	trivia := func(i int) int {
		for i > 0 && stripComment(ix.lines[i-1]) == "" {
			i--
		}
		return i
	}
	seenSections := map[sectionKind]bool{}
	for b, h := range brackets {
		end := len(ix.lines)
		if b+1 < len(brackets) {
			end = trivia(brackets[b+1])
		}
		line := stripComment(ix.lines[h])
		s := section{kind: kindOther, trivia: trivia(h), header: h, end: end, keys: map[string][]int{}, lastKV: h}
		switch readSection(line) {
		case "remap":
			s.kind = kindRemap
		case "defaults":
			s.kind = kindDefaults
		case "command":
			s.kind = kindCommand
		}
		if s.kind == kindRemap || s.kind == kindDefaults {
			// A repeated [Remap] or [Defaults] is not read: Parse skips it.
			if seenSections[s.kind] {
				s.kind = kindOther
			} else {
				seenSections[s.kind] = true
			}
		}
		if s.kind == kindOther && (cns.IsStatedefHeader(line) || cns.IsStateHeader(line)) {
			s.kind = kindState
		}
		for i := h + 1; i < end; i++ {
			if key, _, ok := parseKeyValueLine(stripComment(ix.lines[i])); ok {
				s.keys[normalizeCommandKey(key)] = append(s.keys[normalizeCommandKey(key)], i)
				s.lastKV = i
			}
		}
		ix.sections = append(ix.sections, s)
	}
	return ix
}

// firstOf returns the first section of kind, and whether there is one.
func (ix *textIndex) firstOf(kind sectionKind) (section, bool) {
	for _, s := range ix.sections {
		if s.kind == kind {
			return s, true
		}
	}
	return section{}, false
}

// firstSection returns the trivia line of the first section whose kind is in
// kinds, or the line count when there is none.
func (ix *textIndex) firstSection(kinds ...sectionKind) int {
	for _, s := range ix.sections {
		if slices.Contains(kinds, s.kind) {
			return s.trivia
		}
	}
	return len(ix.lines)
}

type editPlan struct {
	ix *textIndex
	*lineedit.Plan
}

// insertSection inserts a whole section (text ends with its last line's
// terminator) at line at, a section's trivia start or the end of file,
// separated from its neighbours by one blank line.
func (p *editPlan) insertSection(at int, text string) {
	if at > 0 {
		text = "\n" + text
	}
	if at < len(p.ix.lines) && stripComment(p.ix.lines[at]) != "" {
		text += "\n"
	}
	p.Insert(at, p.Gen(text))
}

// patchLine replaces the value of the "key = value" line raw with val, keeping the rest of the line.
func patchLine(raw, val string) string {
	return lineedit.PatchLine(raw, val, func(left string) int { return strings.IndexByte(left, '=') })
}

// setKey patches the line Parse retains for the key, its first one (a
// repeated key keeps its first value), or returns false when none exists.
func (p *editPlan) setKey(s section, val, name string) bool {
	lines := s.keys[name]
	if len(lines) == 0 {
		return false
	}
	line := lines[0]
	p.Repl[line] = patchLine(p.ix.lines[line], val)
	return true
}

func (p *editPlan) deleteKey(s section, name string) {
	for _, l := range s.keys[name] {
		p.Del[l] = true
	}
}

func (p *editPlan) editRemap(base, edited map[string]string) {
	remap, found := p.ix.firstOf(kindRemap)
	var added []string
	for k, v := range edited {
		old, had := base[k]
		if !had {
			added = append(added, k)
			continue
		}
		if old != v {
			p.setKey(remap, v, k)
		}
	}
	for k := range base {
		if _, still := edited[k]; !still {
			p.deleteKey(remap, k)
		}
	}
	sort.Strings(added)
	if len(added) == 0 {
		return
	}
	if found {
		for _, k := range added {
			p.Insert(remap.lastKV+1, p.Gen(k+" = "+edited[k]+"\n"))
		}
		return
	}
	text, _ := lineedit.Render(func(w io.Writer) error { return writeRemapSection(w, edited) })
	p.insertSection(p.ix.firstSection(kindDefaults, kindCommand, kindState), text)
}

func (p *editPlan) editDefaults(base, edited CommandDefaults) error {
	if base == edited {
		return nil
	}
	defaults, found := p.ix.firstOf(kindDefaults)
	if !found {
		text, err := lineedit.Render(func(w io.Writer) error { return writeDefaultsSection(w, edited) })
		if err != nil {
			return err
		}
		p.insertSection(p.ix.firstSection(kindCommand, kindState), text)
		return nil
	}
	p.editNumber(defaults, "command.time", numberText(base.Time, base.ZeroTime), numberText(edited.Time, edited.ZeroTime))
	p.editNumber(defaults, "command.buffer.time", numberText(base.BufferTime, false), numberText(edited.BufferTime, false))
	return nil
}

// numberText is the text a number of the model is written as: "" for a 0 that
// is no value, which has no line.
func numberText(n int, writtenZero bool) string {
	if n == 0 && !writtenZero {
		return ""
	}
	return strconv.Itoa(n)
}

// editNumber brings the line of a number from old to val, both as numberText
// gives them: patched, added after the section's last key line, or deleted.
func (p *editPlan) editNumber(s section, name, old, val string) {
	if old == val {
		return
	}
	if val == "" {
		p.deleteKey(s, name)
		return
	}
	if !p.setKey(s, val, name) {
		p.Insert(s.lastKV+1, p.Gen(name+" = "+val+"\n"))
	}
}

func (p *editPlan) editCommand(s section, b, e Command) {
	if v := e.Name; b.Name != v {
		if !p.setKey(s, v, "name") {
			p.Insert(s.lastKV+1, p.Gen("name = "+quoteName(v)+"\n"))
		}
	}
	if b.Input != e.Input {
		if !p.setKey(s, e.Input, "command") {
			p.Insert(s.lastKV+1, p.Gen("command = "+e.Input+"\n"))
		}
	}
	p.editNumber(s, "time", numberText(b.Time, b.ZeroTime), numberText(e.Time, e.ZeroTime))
	p.editNumber(s, "buffer.time", numberText(b.BufferTime, b.ZeroBufferTime), numberText(e.BufferTime, e.ZeroBufferTime))
}

func (p *editPlan) editCommands(base, edited []Command) error {
	var secs []section
	for _, s := range p.ix.sections {
		if s.kind == kindCommand {
			secs = append(secs, s)
		}
	}
	if len(secs) != len(base) {
		return fmt.Errorf("cmd: source has %d [Command] sections, parsed %d", len(secs), len(base))
	}
	lastSrc := -1
	for _, pr := range lineedit.Align(len(base), len(edited), func(i, j int) bool { return base[i] == edited[j] }) {
		switch {
		case pr.J < 0:
			p.Remove(secs[pr.I].trivia, secs[pr.I].end)
		case pr.I < 0:
			text, err := lineedit.Render(func(w io.Writer) error { return writeCommandSection(w, edited[pr.J]) })
			if err != nil {
				return err
			}
			switch {
			case lastSrc >= 0:
				p.Insert(secs[lastSrc].end, p.Gen("\n"+text))
			case len(secs) > 0:
				p.insertSection(secs[0].trivia, text)
			default:
				p.insertSection(p.ix.firstSection(kindState), text)
			}
		default:
			lastSrc = pr.I
			p.editCommand(secs[pr.I], base[pr.I], edited[pr.J])
		}
	}
	return nil
}

func (ix *textIndex) apply(p *editPlan) []byte { return p.Apply() }

// editStates applies states to source through cns.EditSource, handling the
// implicit [Statedef -1] header.
func editStates(source []byte, states []cns.StateDef) ([]byte, error) {
	withHeader, injected := ensureImplicitStatedef(source)
	if !injected {
		var buf bytes.Buffer
		if err := cns.EditSource(&buf, source, states); err != nil {
			return nil, fmt.Errorf("cmd: editing linked state: %w", err)
		}
		return buf.Bytes(), nil
	}
	// Implicit header: give cns a marked synthetic header at the same spot.
	srcLines, synLines := splitLines(string(source)), splitLines(string(withHeader))
	k := 0
	for k < len(srcLines) && srcLines[k] == synLines[k] {
		k++
	}
	term := srcLines[k][len(strings.TrimRight(srcLines[k], "\r\n")):]
	if term == "" {
		term = "\n"
	}
	marked := slices.Concat(srcLines[:k], []string{"[Statedef -1] " + implicitMarker + term}, srcLines[k:])
	var buf bytes.Buffer
	if err := cns.EditSource(&buf, []byte(strings.Join(marked, "")), states); err != nil {
		return nil, fmt.Errorf("cmd: editing linked state: %w", err)
	}
	var out []string
	outLines := splitLines(buf.String())
	for i, l := range outLines {
		if strings.Contains(l, implicitMarker) {
			// Keep the header only when cns changed it (renumbered, or key
			// lines added to it); otherwise it stays implicit. What follows it
			// (a controller removed or inserted before the first one) does
			// not matter.
			if !implicitHeaderPattern.MatchString(l) || hasKeyLines(outLines[i+1:]) {
				out = append(out, strings.Replace(l, " "+implicitMarker, "", 1))
			}
			continue
		}
		out = append(out, l)
	}
	return []byte(strings.Join(out, "")), nil
}

// hasKeyLines reports whether a key line comes before the next bracket line
// in lines: blank and comment lines do not count.
func hasKeyLines(lines []string) bool {
	for _, l := range lines {
		text := stripComment(l)
		if strings.HasPrefix(text, "[") {
			return false
		}
		if text != "" {
			return true
		}
	}
	return false
}

// SerializeEdited writes the Document's source to w with file applied: only
// what differs from the parsed content is rewritten, everything else
// (comments, blank lines, order, unrelated sections, line endings) stays
// byte-exact. A file equal to the parsed content reproduces the source
// exactly. The rules are documented at the top of edit.go.
func (d *Document) SerializeEdited(w io.Writer, file CommandFile) error {
	base, err := Parse(bytes.NewReader(d.source))
	if err != nil {
		return err
	}
	text, err := editStates(d.source, file.States)
	if err != nil {
		return err
	}
	ix := indexText(text)
	p := &editPlan{ix: ix, Plan: lineedit.NewPlan(ix.lines, ix.eol)}
	if !maps.Equal(base.Remap, file.Remap) {
		p.editRemap(base.Remap, file.Remap)
	}
	if err := p.editDefaults(base.Defaults, file.Defaults); err != nil {
		return err
	}
	if !slices.Equal(base.Commands, file.Commands) {
		if err := p.editCommands(base.Commands, file.Commands); err != nil {
			return err
		}
	}
	if _, err := textbom.WithMark(w, d.mark).Write(ix.apply(p)); err != nil {
		return fmt.Errorf("cmd: writing edited document: %w", err)
	}
	return nil
}
