// Parse turns MUGEN/Ikemen GO .cns text into StateDefs — the read-path entry
// point for this package.
package cns

import (
	"bufio"
	"bytes"
	"fmt"
	"io"
	"regexp"
	"strconv"
	"strings"

	"github.com/openkakutou/character/internal/textbom"
)

// statedefNumberPattern reads the state number that follows "[Statedef " in a
// header IsStatedefHeader accepted. Whatever follows the number is ignored,
// as Ikemen GO reads the number with Atoi, which stops at the first
// non-digit (scanStateDef, compiler.go:7759-7792, commit 54d4148a):
// "[Statedef 0, Standing]", "[Statedef 1051 - Throw]" and
// "[Statedef 20005<Shift-JIS label>]" are states 0, 1051 and 20005.
var statedefNumberPattern = regexp.MustCompile(`^\s*(-?\d+)`)

// headerText returns a line the way Ikemen GO reads it before looking for a
// header: its ";" comment cut, outer spaces trimmed, lower-cased.
func headerText(line string) string {
	return strings.ToLower(stripComment(line))
}

// IsStatedefHeader reports whether line is a "[Statedef ...]" header as
// Ikemen GO's stateCompileCNS takes it (compiler.go:7232-7239, commit
// 54d4148a): once its comment and outer spaces are cut and it is
// lower-cased, the line starts with "[", ends with "]", and has "statedef "
// (with its single space) right after the bracket. A line that misses the
// closing "]" ("[Statedef 5, label"), has text after it ("[Statedef 5]yy"),
// a space inside the bracket ("[ Statedef 5]") or no space after the word
// ("[Statedef]") starts no state, and a "]" inside the comment closes nothing.
func IsStatedefHeader(line string) bool {
	text := headerText(line)
	return len(text) >= 11 && text[0] == '[' && text[len(text)-1] == ']' && text[1:10] == "statedef "
}

// IsStateHeader reports whether line is a "[State ...]" controller header as
// Ikemen GO's stateCompileCNS takes it (compiler.go:7280-7290, commit
// 54d4148a): like IsStatedefHeader, with "state " (and its single space)
// right after the bracket. The label after it is free: "[State 1, a]",
// "[State removeexplod]". A closed line that is neither a Statedef nor a
// State header ("[Data]", "[State]", "[ State 1]") ends the state it is in.
func IsStateHeader(line string) bool {
	text := headerText(line)
	return len(text) >= 7 && text[0] == '[' && text[len(text)-1] == ']' && text[1:7] == "state "
}

// Parse reads .cns text from r and returns the StateDefs ("[Statedef N]"
// blocks) it describes, in file order, each carrying its state controllers
// ("[State N]" blocks) in file order.
//
// Headers are recognized as Ikemen GO's stateCompileCNS recognizes them (see
// IsStatedefHeader and IsStateHeader), and the lines around them are read as
// it reads them (compiler.go:7217-7420 and parseSection, 6201-6380, commit
// 54d4148a):
//   - Outside a Statedef, every line is skipped until the next Statedef
//     header.
//   - Inside one, a closed bracket line that is not a "[State ...]" header
//     ("[Data]", "[Statedef 0]") ends it.
//   - A line starting with "[" that is no header, because it does not end
//     with "]" ("[State 2, b", "[Statedef 5, label") or because of a
//     "]" only in its comment, ends the block being read but not the
//     Statedef: its lines up to the next closed bracket line are skipped,
//     and a controller header after them still belongs to the Statedef
//     before.
//
// Trigger keys ("trigger1", "trigger2", ..., "triggerall", matched by a
// "trigger" prefix) are collected into a Controller's Triggers in file
// order rather than evaluated; the "type" key sets Controller.Type; every
// other key becomes a Parameters entry, normalized to lowercase for
// predictable lookup. A "[Statedef" header whose state number is not a
// number returns a descriptive, line-numbered error. A content line inside a
// block that isn't a valid "key=value" pair (no "=" character) is ignored
// rather than erroring, the same way an unrecognized key already is (see
// backlog item 043). Comment lines (';', whole-line or trailing) are
// ignored. An empty input returns an empty, nil-error result. See
// .vibe/decisions/038-state-headers-recognized-as-ikemen-go.md.
func Parse(r io.Reader) ([]StateDef, error) {
	text, err := textbom.ReadText(r)
	if err != nil {
		return nil, fmt.Errorf("cns: reading combat logic source: %w", err)
	}
	scanner := bufio.NewScanner(bytes.NewReader(text))

	var states []StateDef
	var current *StateDef
	var currentCtrl *Controller
	// reading is false from a line starting with "[" that is no header until
	// the next header: the lines in between belong to no block.
	reading := false

	lineNumber := 0
	for scanner.Scan() {
		lineNumber++
		line := stripComment(scanner.Text())
		if line == "" {
			continue
		}

		if strings.HasPrefix(line, "[") {
			reading = false
			if !strings.HasSuffix(line, "]") {
				continue
			}

			if IsStatedefHeader(line) {
				m := statedefNumberPattern.FindStringSubmatch(line[len("[statedef "):])
				if m == nil {
					return nil, fmt.Errorf("cns: line %d: malformed Statedef header %q", lineNumber, line)
				}
				number, err := strconv.Atoi(m[1])
				if err != nil {
					return nil, fmt.Errorf("cns: line %d: invalid Statedef number %q: %w", lineNumber, m[1], err)
				}
				states = append(states, StateDef{Number: number})
				current = &states[len(states)-1]
				currentCtrl = nil
				reading = true
				continue
			}

			if current != nil && IsStateHeader(line) {
				current.Controllers = append(current.Controllers, Controller{})
				currentCtrl = &current.Controllers[len(current.Controllers)-1]
				reading = true
				continue
			}

			// Any other closed bracket section ends the Statedef; outside a
			// Statedef it is skipped with its lines.
			current = nil
			currentCtrl = nil
			continue
		}

		if current == nil || !reading {
			continue
		}

		key, value, ok := parseKeyValueLine(line)
		if !ok {
			// A content line inside a block that isn't a valid key=value pair
			// (a truncated leftover key, a decorative separator, a comment
			// missing its leading ";") is ignored, the same way an
			// unrecognized key already is — real MUGEN/Ikemen engines
			// tolerate it. See backlog item 043.
			continue
		}

		if currentCtrl != nil {
			applyControllerField(currentCtrl, key, value)
			continue
		}

		if err := applyStatedefField(current, key, value); err != nil {
			return nil, fmt.Errorf("cns: line %d: %w", lineNumber, err)
		}
	}

	if err := scanner.Err(); err != nil {
		return nil, fmt.Errorf("cns: reading combat logic source: %w", err)
	}

	for i := range states {
		for j := range states[i].Controllers {
			truncateTriggerGroups(&states[i].Controllers[j])
		}
	}
	return states, nil
}

// applyControllerField applies a single key=value line to a Controller
// being built: a "trigger..." key appends to Triggers, "type" sets Type,
// and any other key becomes a lowercase-normalized Parameters entry. This
// can never fail — Controller stores everything as unevaluated strings.
func applyControllerField(c *Controller, key, value string) {
	switch {
	case strings.HasPrefix(strings.ToLower(key), "trigger"):
		c.Triggers = append(c.Triggers, value)
		addToTriggerGroup(c, strings.ToLower(key)[len("trigger"):], value)
	case strings.EqualFold(key, "type"):
		c.Type = value
	default:
		if c.Parameters == nil {
			c.Parameters = make(map[string]string)
		}
		c.Parameters[strings.ToLower(key)] = value
	}
}

// addToTriggerGroup files a trigger line by its key suffix ("all" or a
// group number), mirroring Ikemen GO's parseTriggerNumber
// (src/compiler.go, commit 54d4148a): "all" goes to TriggerAll, a number
// from 1 to 65536 with no leading zero goes to TriggerGroups[number-1]
// (growing it with empty groups as needed), anything else to no group.
func addToTriggerGroup(c *Controller, suffix, value string) {
	if suffix == "all" {
		c.TriggerAll = append(c.TriggerAll, value)
		c.TriggerLines = append(c.TriggerLines, TriggerLine{Text: value})
		return
	}
	if suffix == "" || suffix[0] == '0' {
		return
	}
	for _, r := range suffix {
		if r < '0' || r > '9' {
			return
		}
	}
	n, err := strconv.Atoi(suffix)
	if err != nil || n > 65536 {
		return
	}
	c.TriggerLines = append(c.TriggerLines, TriggerLine{Group: n, Text: value, LowerGroupMissing: lowerGroupMissing(c.TriggerLines, n)})
	for len(c.TriggerGroups) < n {
		c.TriggerGroups = append(c.TriggerGroups, nil)
	}
	c.TriggerGroups[n-1] = append(c.TriggerGroups[n-1], value)
}

// lowerGroupMissing reports whether some group below n has no line in lines,
// which is what Ikemen GO checks when it reads a trigger<n> line
// (compiler.go:7350-7383).
func lowerGroupMissing(lines []TriggerLine, n int) bool {
	seen := make(map[int]bool, len(lines))
	for _, line := range lines {
		seen[line.Group] = true
	}
	for g := 1; g < n; g++ {
		if !seen[g] {
			return true
		}
	}
	return false
}

// truncateTriggerGroups drops every group from the first missing number on:
// Ikemen GO's stateCompileCNS stops evaluating groups there ("Loop over
// triggers" breaks on trexist[i] == 0), so trigger3 without trigger2 never
// fires.
func truncateTriggerGroups(c *Controller) {
	for i, group := range c.TriggerGroups {
		if len(group) == 0 {
			c.TriggerGroups = c.TriggerGroups[:i]
			break
		}
	}
	if len(c.TriggerGroups) == 0 {
		c.TriggerGroups = nil
	}
}

// applyStatedefField applies a single key=value line to a StateDef header
// being built. An unrecognized key is ignored. A recognized boolean or
// numeric field whose value doesn't parse as a literal bool/integer never
// errors: it is treated as an unevaluated MUGEN/Ikemen trigger expression
// and stored in HeaderExprs instead — see
// .vibe/decisions/023-statedef-numeric-header-fields-unevaluated-expression-escape-hatch.md
// (numeric fields) and item 046 (boolean fields, extending the same
// pattern).
func applyStatedefField(s *StateDef, key, value string) error {
	name := strings.ToLower(key)
	if writtenFields[name] {
		if s.Written == nil {
			s.Written = make(map[string]string)
		}
		s.Written[name] = value
	}
	switch name {
	case "type":
		s.Type = StateType(value)
	case "movetype":
		s.MoveType = MoveType(value)
	case "physics":
		s.Physics = PhysicsType(value)
	case "anim":
		applyIntOrExprField(s, "anim", value, &s.Anim)
	case "ctrl":
		applyBoolOrExprField(s, "ctrl", value, &s.Ctrl)
	case "poweradd":
		applyIntOrExprField(s, "poweradd", value, &s.PowerAdd)
	case "juggle":
		applyIntOrExprField(s, "juggle", value, &s.Juggle)
	case "facep2":
		applyBoolOrExprField(s, "facep2", value, &s.FaceP2)
	case "hitdefpersist":
		applyBoolOrExprField(s, "hitdefpersist", value, &s.HitDefPersist)
	case "movehitpersist":
		applyBoolOrExprField(s, "movehitpersist", value, &s.MoveHitPersist)
	case "hitcountpersist":
		applyBoolOrExprField(s, "hitcountpersist", value, &s.HitCountPersist)
	case "sprpriority":
		applyIntOrExprField(s, "sprpriority", value, &s.SprPriority)
	}
	// Any other key is unrecognized within a Statedef header and ignored.
	return nil
}

// writtenFields are the optional Statedef header fields StateDef.Written
// records (Ikemen GO compiler.go:7020-7130, commit 54d4148a).
var writtenFields = map[string]bool{
	"anim": true, "ctrl": true, "velset": true, "poweradd": true, "juggle": true, "facep2": true,
	"sprpriority": true, "hitdefpersist": true, "movehitpersist": true, "hitcountpersist": true,
}

// applyIntOrExprField sets *dst from value when value parses as a literal
// integer. Otherwise it leaves *dst untouched (at its zero value) and
// records value verbatim in s.HeaderExprs under name instead — value is
// treated as an unevaluated MUGEN/Ikemen trigger expression, since Parse has
// no expression grammar to tell a real expression apart from a malformed
// value. See
// .vibe/decisions/023-statedef-numeric-header-fields-unevaluated-expression-escape-hatch.md.
func applyIntOrExprField(s *StateDef, name, value string, dst *int) {
	n, err := strconv.Atoi(value)
	if err != nil {
		if s.HeaderExprs == nil {
			s.HeaderExprs = make(map[string]string)
		}
		s.HeaderExprs[name] = value
		return
	}
	*dst = n
}

// applyBoolOrExprField sets *dst from value when value parses as a literal
// bool. Otherwise it leaves *dst untouched (at its zero value, false) and
// records value verbatim in s.HeaderExprs under name instead — value is
// treated as an unevaluated MUGEN/Ikemen trigger expression, mirroring
// applyIntOrExprField for the numeric header fields. See item 046.
func applyBoolOrExprField(s *StateDef, name, value string, dst *bool) {
	b, err := strconv.ParseBool(value)
	if err != nil {
		if s.HeaderExprs == nil {
			s.HeaderExprs = make(map[string]string)
		}
		s.HeaderExprs[name] = value
		return
	}
	*dst = b
}

// stripComment removes a ".cns" comment from line — everything from the
// first ';' to the end of the line, whether the comment stands on its own
// line or trails after real content — and trims surrounding whitespace from
// what remains.
func stripComment(line string) string {
	if idx := strings.IndexByte(line, ';'); idx != -1 {
		line = line[:idx]
	}
	return strings.TrimSpace(line)
}

// equalIndex returns where a "key = value" line splits: its first '=' outside
// parentheses, as Ikemen GO's parseSection does (findTopLevelEqual,
// src/compiler.go:6204-6222, commit 54d4148a), so that
// "var(1+(var(2)>=1)) = 3" is a var assignment whose index is an expression.
// Only parentheses count, a ')' with none open is ignored. A line with no
// such '=' (a continuation line, which Ikemen GO skips) splits at its first
// '=' as before; -1 when it has none.
func equalIndex(line string) int {
	open := 0
	for i := 0; i < len(line); i++ {
		switch line[i] {
		case '(':
			open++
		case ')':
			if open > 0 {
				open--
			}
		case '=':
			if open == 0 && i > 0 {
				return i
			}
			if open == 0 {
				return 0
			}
		}
	}
	return strings.IndexByte(line, '=')
}

// parseKeyValueLine splits a "key = value" line at equalIndex, trimming
// whitespace from both sides and removing a matching pair of surrounding
// double quotes from the value. ok is false if line has no '=' or an empty
// key.
func parseKeyValueLine(line string) (key, value string, ok bool) {
	idx := equalIndex(line)
	if idx == -1 {
		return "", "", false
	}
	key = strings.TrimSpace(line[:idx])
	if key == "" {
		return "", "", false
	}
	value = unquote(strings.TrimSpace(line[idx+1:]))
	return key, value, true
}

// unquote removes a matching pair of surrounding double quotes from s, if
// present.
func unquote(s string) string {
	if len(s) >= 2 && s[0] == '"' && s[len(s)-1] == '"' {
		return s[1 : len(s)-1]
	}
	return s
}
