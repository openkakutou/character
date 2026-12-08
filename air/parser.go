package air

import (
	"fmt"
	"io"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode"
)

// stripComment removes a ".air" comment from line — everything from the
// first ';' to the end of the line, whether the comment stands on its own
// line or trails after real content — and trims surrounding whitespace from
// what remains.
func stripComment(line string) string {
	if idx := strings.IndexByte(line, ';'); idx != -1 {
		line = line[:idx]
	}
	return strings.TrimSpace(line)
}

// parseActionHeader reports whether line (comment-stripped and trimmed) is a
// "[Begin Action N]" header and returns its action number. It follows
// Ikemen GO's readAction (src/anim.go:568-592) and SectionName
// (src/common.go:862-881) exactly: the line ends with ']'; the text
// between '[' and the first ']' splits at its first space into a name that
// must be "begin" (case-insensitive) and a rest that must hold a space
// after "action"; the number is read with Atoi (src/common.go:191), which
// takes the leading digits and gives 0 when there are none, so
// "[Begin Action abc]" is action 0. Any other line, e.g. "[Begin  Action 5]"
// or "[Begin Action 5] x", is not a header.
func parseActionHeader(line string) (int, bool) {
	start, end, ok := actionNumberSpan(line)
	if !ok {
		return 0, false
	}
	n, err := parseLeadingInt(line[start:end])
	if err != nil {
		return 0, true
	}
	return n, true
}

// actionNumberSpan applies the header rule of parseActionHeader to line and
// returns the byte range line[start:end] holding the text Atoi reads as the
// action number: optional sign and leading digits, after any blanks. The
// range is empty, positioned where the number would begin, when Atoi finds
// no digits (the action is then 0).
func actionNumberSpan(line string) (start, end int, ok bool) {
	if !strings.HasPrefix(line, "[") || !strings.HasSuffix(line, "]") {
		return 0, 0, false
	}
	closeIdx := strings.Index(line, "]")
	section := line[1:closeIdx]
	name, rest, found := strings.Cut(section, " ")
	if !found || !strings.EqualFold(name, "begin") {
		return 0, 0, false
	}
	keyword, number, found := strings.Cut(rest, " ")
	if !found || !strings.EqualFold(keyword, "action") {
		return 0, 0, false
	}
	start = closeIdx - len(number)
	for start < closeIdx && unicode.IsSpace(rune(line[start])) {
		start++
	}
	end = start
	if end < closeIdx && (line[end] == '-' || line[end] == '+') {
		end++
	}
	for end < closeIdx && line[end] >= '0' && line[end] <= '9' {
		end++
	}
	return start, end, true
}

// Parse reads MUGEN/Ikemen GO .air animation text from r and returns the
// Animations it describes, in file order.
//
// This covers "[Begin Action N]" headers, frame lines,
// Clsn1Default/Clsn2Default declarations, indexed Clsn[i] box lines, the
// Loopstart marker, and Ikemen GO's Interpolate Offset/Blend/Scale/Angle
// directive lines (recognized and skipped, not yet represented on the
// Animation/Frame model). Comment lines (';', whole-line or trailing) are
// ignored, as is a whole line starting with ':' — a real-world ad-hoc
// comment marker some .air files use instead of ';' (item 054).
// An empty input returns an empty, non-nil-error result rather than an
// error. A frame line's group or image field may be -1, the ".air"
// convention for "no sprite shown on this frame" (see Frame.IsBlank).
// A bracket line that is not an exact "[Begin Action N]" header (see
// parseActionHeader) never fails the parse: it and the lines after it, up
// to the next header, belong to no action and are skipped, as Ikemen GO
// does (items 055, 075) — e.g. an embedded "[Statedef N]"/"[State N]" block.
// A line too long for a fixed buffer is read like any other. Only a reader
// that fails outright makes Parse return an error.
func Parse(r io.Reader) ([]Animation, error) {
	source, err := io.ReadAll(r)
	if err != nil {
		return nil, fmt.Errorf("air: reading: %w", err)
	}
	animations, _, err := parseSource(source)
	return animations, err
}

// parseSource is the one scan of an .air source: it returns the Animations
// Parse reads and, in the same order, the span of each one in the source, so
// the two cannot classify a line differently.
//
// The whole input is split with no line length limit: Ikemen GO splits the
// file text on newlines (SplitAndTrim, src/common.go:799), so a very long
// line is read, not rejected.
func parseSource(source []byte) ([]Animation, []actionSpan, error) {
	var animations []Animation
	var spans []actionSpan // parallel to animations until copy actions are resolved
	var current *Animation
	var span *actionSpan

	// Clsn boxes declared via Clsn1Default/Clsn2Default apply to every
	// frame of the current action that doesn't have its own override.
	var defaultClsn1, defaultClsn2 []ClsnBox

	// Clsn boxes declared via a bare Clsn1:/Clsn2: block apply only to the
	// very next frame line, then are consumed. pendingBlocks locates them.
	var pendingClsn1, pendingClsn2 []ClsnBox
	var pendingBlocks [2]*blockSpan

	markers := 0      // Loopstart lines of the current action
	lastBracket := -1 // line of the last bracket line, recognized or not

	lines := splitLines(source)
	for i := range lines {
		lines[i] = lineContent(lines[i])
	}

	// addFrame appends the frame read at line, with the boxes in effect.
	addFrame := func(frame Frame, line int) {
		frame.Clsn1, frame.Clsn2, pendingClsn1, pendingClsn2 = resolveClsn(defaultClsn1, defaultClsn2, pendingClsn1, pendingClsn2)
		current.Frames = append(current.Frames, frame)

		fs := frameSpan{line: line, start: line, blocks: pendingBlocks, def: [2][]ClsnBox{defaultClsn1, defaultClsn2}}
		for _, b := range pendingBlocks {
			if b != nil && b.decl < fs.start {
				fs.start = b.decl
			}
		}
		pendingBlocks = [2]*blockSpan{}
		span.frames = append(span.frames, fs)
	}

	// closeAction ends the current action's span before limit, the line of
	// the next bracket line (or the end of the source).
	closeAction := func(limit int) {
		if span == nil {
			return
		}
		span.end = trivStart(lines, limit, span.header+1)
		if pendingBlocks[0] != nil || pendingBlocks[1] != nil || markers > 1 {
			span.ambiguous = true
		}
	}

	// copyOf records each "Copy Action N" action (index in animations)
	// with N; copying skips the rest of its block.
	copyOf := map[int]int{}
	copying := false

	for i := 0; i < len(lines); i++ {
		line := stripComment(lines[i])

		if line == "" {
			continue
		}

		if strings.HasPrefix(line, ":") {
			// Some real .air files (e.g. King of Fighters "Mai (98)", item
			// 054) use a ':'-prefixed line as an ad-hoc comment instead of
			// the standard ';' marker. Real MUGEN/Ikemen engines don't
			// treat ':' as a comment marker either, but a genuine frame
			// line can only ever start with a digit or '-', so a
			// ':'-prefixed line is never mistaken for one there; it's
			// simply an unrecognized content line, silently ignored rather
			// than erroring. Recognizing it here as a comment-like line
			// produces the same observable result for this specific
			// real-world quirk.
			continue
		}

		if strings.HasPrefix(line, "[") {
			closeAction(i)
			number, isHeader := parseActionHeader(line)
			defaultClsn1, defaultClsn2 = nil, nil
			pendingClsn1, pendingClsn2 = nil, nil
			pendingBlocks = [2]*blockSpan{}
			markers = 0
			if !isHeader {
				// Ikemen GO ends the current action at any line starting
				// with '[' (src/anim.go:352) and only an exact "[Begin
				// Action N]" starts a new one (readAction), so any other
				// bracket line is not an error: it and the lines after it
				// belong to no action until the next header. This covers a
				// malformed header (item 075) as well as the embedded
				// "[Statedef N]"/"[State N]" blocks some real-world .air
				// files carry (item 055).
				current, span = nil, nil
				lastBracket = i
				continue
			}
			animations = append(animations, Animation{Number: number})
			current = &animations[len(animations)-1]
			spans = append(spans, actionSpan{header: i, start: trivStart(lines, i, lastBracket+1), loopLine: -1})
			span = &spans[len(spans)-1]
			lastBracket = i
			copying = false
			continue
		}

		if current == nil || copying {
			// Non-header content before the first action header has no
			// action to attach to; nothing meaningful can be done with it.
			// A Copy Action block ends at its Copy Action line.
			continue
		}

		// Ikemen GO's "Copy Action N" makes the action a copy of action N
		// (anim.go:359-370); an invalid N leaves it as it is.
		if lower := strings.ToLower(line); strings.HasPrefix(lower, "copy action ") {
			copying = true
			if n, err := strconv.Atoi(strings.TrimSpace(lower[len("copy action "):])); err == nil {
				copyOf[len(animations)-1] = n
				// The frames come from the target: the block owns no frame
				// line, and an edit of this action regenerates it.
				span.frames, span.loopLine, span.ambiguous = nil, -1, true
			}
			continue
		}

		// Ikemen GO matches "loopstart" as a prefix (anim.go:395), so
		// "Loopstart:" is one too.
		if len(line) >= 9 && strings.EqualFold(line[:9], "loopstart") {
			current.LoopStart = len(current.Frames)
			markers++
			span.loopLine, span.loopPos = i, current.LoopStart
			continue
		}

		if isInterpolateDirective(line) {
			// Ikemen GO's Interpolate directive lines (Offset/Blend/Scale/
			// Angle) tell the engine to smoothly transition that property
			// across the animation. They carry no data of their own on this
			// line and aren't represented on the Animation/Frame model yet
			// (same "read-path model can't hold everything yet" pattern
			// already applied to Loopstart, which also isn't stored beyond
			// LoopStart) — recognizing and skipping the line is enough.
			continue
		}

		if declType, count, ok := parseClsnDeclarationHeader(line); ok {
			decl := i
			var boxes []ClsnBox
			var boxLines []int
			boxes, boxLines, i = readClsnBoxes(lines, decl, count)
			switch declType {
			case "Clsn1Default":
				defaultClsn1 = boxes
			case "Clsn2Default":
				defaultClsn2 = boxes
			case "Clsn1":
				pendingClsn1 = boxes
			case "Clsn2":
				pendingClsn2 = boxes
			}
			if !strings.HasSuffix(declType, "Default") {
				idx := int(declType[4] - '1')
				if pendingBlocks[idx] != nil {
					span.ambiguous = true
				}
				pendingBlocks[idx] = &blockSpan{decl: decl, count: i - decl, lines: boxLines}
			}
			continue
		}

		if isPoseLine(line) {
			frame, err := parsePoseLine(line)
			if err != nil {
				return nil, nil, fmt.Errorf("air: line %d: %w", i+1, err)
			}
			addFrame(frame, i)
			continue
		}

		// Ikemen GO reads a frame only from a line starting with a digit or
		// '-' and skips any other (anim.go:45-60); a frame line it cannot
		// read is reported but not fatal there, and skipped here.
		if line[0] != '-' && (line[0] < '0' || line[0] > '9') {
			continue
		}
		frame, err := parseFrameLine(line)
		if err != nil {
			continue
		}
		addFrame(frame, i)
	}
	closeAction(len(lines))

	animations, dropped := resolveCopyActions(animations, copyOf)
	kept := spans[:0]
	for i, sp := range spans {
		if !dropped[i] {
			kept = append(kept, sp)
		}
	}
	return animations, kept, nil
}

// resolveClsn returns the boxes of the frame being appended: a pending bare
// block wins over the Default one, and is consumed (the returned pending
// values are nil).
func resolveClsn(default1, default2, pending1, pending2 []ClsnBox) (clsn1, clsn2, rest1, rest2 []ClsnBox) {
	clsn1 = default1
	if pending1 != nil {
		clsn1 = pending1
	}
	clsn2 = default2
	if pending2 != nil {
		clsn2 = pending2
	}
	return clsn1, clsn2, nil, nil
}

// poseKeyword is the keyword of a 3D frame line.
const poseKeyword = "pose3d"

// isPoseLine reports whether line (comment-stripped) is a 3D frame line:
// the Pose3D keyword, case-insensitive, then optional blanks and a colon.
func isPoseLine(line string) bool {
	if len(line) < len(poseKeyword) || !strings.EqualFold(line[:len(poseKeyword)], poseKeyword) {
		return false
	}
	rest := strings.TrimSpace(line[len(poseKeyword):])
	return strings.HasPrefix(rest, ":")
}

// parsePoseLine parses "Pose3D: clip, tick, duration" (docs/3d-character-extension.md
// section 2). Unlike sprite frame lines, an invalid 3D line is an error.
func parsePoseLine(line string) (Frame, error) {
	rest := strings.TrimSpace(line[len(poseKeyword):])
	rest = strings.TrimPrefix(rest, ":")
	fields := strings.Split(rest, ",")
	if len(fields) != 3 {
		return Frame{}, fmt.Errorf("malformed Pose3D line %q: expected 3 comma-separated fields (clip, tick, duration), got %d", line, len(fields))
	}
	clip := strings.TrimSpace(fields[0])
	tick, err := strconv.Atoi(strings.TrimSpace(fields[1]))
	if err != nil {
		return Frame{}, fmt.Errorf("malformed Pose3D line %q: invalid tick", line)
	}
	duration, err := strconv.Atoi(strings.TrimSpace(fields[2]))
	if err != nil {
		return Frame{}, fmt.Errorf("malformed Pose3D line %q: invalid duration", line)
	}
	frame := Frame{Group: -1, Image: -1, Time: duration, Pose: &Pose3D{Clip: clip, Tick: tick}}
	if err := validatePose(frame); err != nil {
		return Frame{}, fmt.Errorf("malformed Pose3D line %q: %w", line, err)
	}
	return frame, nil
}

// validatePose checks the rules of a 3D frame (docs/3d-character-extension.md
// section 2) shared by the parser and the writer: a non-empty clip with no
// comma, no ';' and no surrounding blanks, a tick of at least 0, and a
// duration of at least 1 or -1.
func validatePose(frame Frame) error {
	clip := frame.Pose.Clip
	if clip == "" {
		return fmt.Errorf("empty clip")
	}
	if strings.ContainsAny(clip, ",;") || clip != strings.TrimSpace(clip) {
		return fmt.Errorf("clip %q must not contain ',' or ';' nor start or end with blanks", clip)
	}
	if frame.Pose.Tick < 0 {
		return fmt.Errorf("negative tick")
	}
	if frame.Time == 0 || frame.Time < -1 {
		return fmt.Errorf("duration must be at least 1, or -1")
	}
	return nil
}

// copyFrames returns a copy of frames that shares no Pose with it.
func copyFrames(frames []Frame) []Frame {
	out := slices.Clone(frames)
	for i := range out {
		if out[i].Pose != nil {
			pose := *out[i].Pose
			out[i].Pose = &pose
		}
	}
	return out
}

// copyChainLimit is how many Copy Action links Ikemen GO follows.
const copyChainLimit = 8

// resolveCopyActions gives each Copy Action action the frames of the action
// it names, following a copy of a copy up to 8 links, as Ikemen GO's
// resolveCopyAction does (anim.go:1386-1424); one whose target is missing,
// itself or too far down the chain is dropped. It returns the kept actions
// and the indexes (in animations) of the dropped ones.
func resolveCopyActions(animations []Animation, copyOf map[int]int) ([]Animation, map[int]bool) {
	if len(copyOf) == 0 {
		return animations, nil
	}
	byNumber := map[int]int{}
	for i, a := range animations {
		if _, seen := byNumber[a.Number]; !seen {
			byNumber[a.Number] = i
		}
	}
	dropped := map[int]bool{}
	for idx := range animations {
		target, isCopy := copyOf[idx]
		if !isCopy {
			continue
		}
		resolved := false
		for range copyChainLimit {
			ti, ok := byNumber[target]
			if !ok || ti == idx {
				break
			}
			if next, chained := copyOf[ti]; chained {
				target = next
				continue
			}
			animations[idx].Frames = copyFrames(animations[ti].Frames)
			animations[idx].LoopStart = animations[ti].LoopStart
			resolved = true
			break
		}
		if !resolved {
			dropped[idx] = true
		}
	}
	kept := animations[:0]
	for i, a := range animations {
		if !dropped[i] {
			kept = append(kept, a)
		}
	}
	return kept, dropped
}

// interpolateDirectives lists the Ikemen GO ".air" Interpolate directive
// keywords: a standalone line (no trailing data) telling the engine to
// smoothly transition that property across the animation.
var interpolateDirectives = []string{
	"Interpolate Offset",
	"Interpolate Blend",
	"Interpolate Scale",
	"Interpolate Angle",
}

// isInterpolateDirective reports whether line is exactly one of the
// recognized Interpolate directive keywords (case-insensitive). A line that
// merely starts with "Interpolate" but isn't one of these is not
// recognized, and falls through to frame-line parsing (and its error) as
// before.
func isInterpolateDirective(line string) bool {
	for _, keyword := range interpolateDirectives {
		if strings.EqualFold(line, keyword) {
			return true
		}
	}
	return false
}

// parseClsnDeclarationHeader recognizes a Clsn declaration as Ikemen GO
// does (anim.go:405-430, commit 54d4148a): a line starting "Clsn1" or
// "Clsn2" (any case) and holding a ':' followed by the box count; it is a
// default one when "default" follows the digit, so a misspelling such as
// "Clsn2Defailt" or "Clsn1deault" declares the next frame's boxes only.
func parseClsnDeclarationHeader(line string) (declType string, count int, ok bool) {
	lower := strings.ToLower(line)
	if len(lower) < 5 || !strings.HasPrefix(lower, "clsn") || (lower[4] != '1' && lower[4] != '2') {
		return "", 0, false
	}
	colon := strings.IndexByte(lower, ':')
	if colon < 0 {
		return "", 0, false
	}
	n, err := strconv.Atoi(strings.TrimSpace(lower[colon+1:]))
	if err != nil || n < 0 {
		return "", 0, false
	}
	declType = "Clsn" + string(lower[4])
	if strings.HasPrefix(lower[5:], "default") {
		declType += "Default"
	}
	return declType, n, true
}

// readClsnBoxes reads the count box lines following the declaration at
// lines[at] as Ikemen GO's readClsn does (anim.go:469-566, commit
// 54d4148a): blank lines are skipped; a box line starts with "Clsn" and
// holds an "=" followed by four comma-separated numbers, read leniently;
// its optional [n] places it, else (or when n is out of range or taken) the
// first free slot; the first other line ends the boxes and is read again
// as content. Boxes the declaration counts but the file lacks stay empty
// (Ikemen GO warns and keeps the action). It returns the boxes, the line
// that filled each box slot (-1 for an empty one) and the index of the last
// line consumed.
func readClsnBoxes(lines []string, at, count int) (boxes []ClsnBox, boxLines []int, last int) {
	boxes = []ClsnBox{} // count is untrusted: grown as boxes are read
	boxLines = []int{}
	slot := func(n int) int {
		for len(boxes) <= n {
			boxes, boxLines = append(boxes, ClsnBox{}), append(boxLines, -1)
		}
		return n
	}
	read := 0
	i := at + 1
	for ; read < count && i < len(lines); i++ {
		line := strings.ToLower(stripComment(lines[i]))
		if line == "" {
			continue
		}
		eq := strings.IndexByte(line, '=')
		if !strings.HasPrefix(line, "clsn") || eq < 0 {
			break
		}
		values := strings.Split(line[eq+1:], ",")
		if len(values) < 4 {
			break
		}
		n := clsnBoxIndex(line[:eq])
		if n < 0 || n >= count || (n < len(boxLines) && boxLines[n] >= 0) {
			n = firstFree(boxLines, count)
		}
		slot(n)
		boxes[n] = ClsnBox{Left: lenientInt(values[0]), Top: lenientInt(values[1]), Right: lenientInt(values[2]), Bottom: lenientInt(values[3])}
		boxLines[n] = i
		read++
	}
	if read > 0 {
		slot(count - 1)
	}
	return boxes, boxLines, i - 1
}

// clsnBoxIndex is the [n] of a box line's left side, -1 without a valid one.
func clsnBoxIndex(left string) int {
	open := strings.IndexByte(left, '[')
	if open < 0 {
		return -1
	}
	end := strings.IndexByte(left[open:], ']')
	if end <= 0 {
		return -1
	}
	n, err := strconv.Atoi(strings.TrimSpace(left[open+1 : open+end]))
	if err != nil || n < 0 {
		return -1
	}
	return n
}

// firstFree is the first slot of count not filled yet.
func firstFree(boxLines []int, count int) int {
	for k := range count {
		if k >= len(boxLines) || boxLines[k] < 0 {
			return k
		}
	}
	return count - 1
}

// lenientInt is Ikemen GO's Atoi: the leading integer, 0 without one.
func lenientInt(field string) int {
	n, err := parseLeadingInt(field)
	if err != nil {
		return 0
	}
	return n
}

// leadingIntPattern matches an optionally-signed run of digits at the start
// of a string, after leading whitespace.
var leadingIntPattern = regexp.MustCompile(`^\s*[+-]?\d+`)

// parseLeadingInt parses the leading integer of field, tolerating trailing
// non-numeric content after it (e.g. "143 0" parses as 143). This mirrors
// real MUGEN/Ikemen engines' own number parsing (Ikemen GO's Atoi, in
// src/common.go, scans a leading digit run and stops at the first
// non-digit character rather than requiring the whole field to be
// numeric) — see item 048. A field with no usable leading digits at all
// (e.g. "abc") still returns an error, distinguishing "trailing garbage
// after a real number" from "not a number".
func parseLeadingInt(field string) (int, error) {
	if strings.TrimSpace(field) == "" {
		// Ikemen GO's own Atoi (src/common.go) returns 0 for an empty/
		// blank field rather than erroring. A required field can end up
		// blank in a real-world file that is missing a comma, which
		// shifts a later field's content into an earlier one and leaves
		// this one empty (item 048's exact Goku/axl-kofa/baiken-kofa
		// fixture: the shared frame line is missing the comma between
		// Image and X, leaving Time blank).
		return 0, nil
	}
	m := leadingIntPattern.FindString(field)
	if m == "" {
		return 0, fmt.Errorf("strconv.Atoi: parsing %q: invalid syntax", field)
	}
	// m is a valid integer literal (optional sign + digits only), so this
	// Atoi cannot fail.
	return strconv.Atoi(strings.TrimSpace(m))
}

// parseFrameLine parses a frame line: "Group,Image, X,Y, Time[, Flip][,
// Blend]". Flip and Blend are optional; a blank Flip field (e.g. an empty
// token between two commas) is treated as FlipNone.
func parseFrameLine(line string) (Frame, error) {
	fields := strings.Split(line, ",")
	if len(fields) < 5 {
		return Frame{}, fmt.Errorf("malformed frame line %q: expected at least 5 comma-separated fields", line)
	}

	// Group/Image are not range-checked beyond being valid integers: real
	// MUGEN/Ikemen engines treat *any* negative Group as "no sprite shown
	// this frame" regardless of Image's value, and real-world .air files
	// use varying negative values (-1, -2, -3, ...), not just the -1,-1
	// convention. Frame.IsBlank() (Group < 0 || Image < 0) is the single
	// recognition point for this state — see
	// .vibe/decisions/014-blank-frame-sentinel-accepts-any-negative-value.md.
	//
	// Each field's leading integer is used even if non-numeric content
	// trails it (item 048) — a field with no usable leading digits at all
	// still returns the descriptive error below.
	group, err := parseLeadingInt(fields[0])
	if err != nil {
		return Frame{}, fmt.Errorf("malformed frame line %q: invalid group: %w", line, err)
	}
	image, err := parseLeadingInt(fields[1])
	if err != nil {
		return Frame{}, fmt.Errorf("malformed frame line %q: invalid image: %w", line, err)
	}
	x, err := parseLeadingInt(fields[2])
	if err != nil {
		return Frame{}, fmt.Errorf("malformed frame line %q: invalid x: %w", line, err)
	}
	y, err := parseLeadingInt(fields[3])
	if err != nil {
		return Frame{}, fmt.Errorf("malformed frame line %q: invalid y: %w", line, err)
	}
	timeVal, err := parseLeadingInt(fields[4])
	if err != nil {
		return Frame{}, fmt.Errorf("malformed frame line %q: invalid time: %w", line, err)
	}

	frame := Frame{Group: group, Image: image, X: x, Y: y, Time: timeVal}

	if len(fields) >= 6 {
		frame.Flip = Flip(strings.ToUpper(strings.TrimSpace(fields[5])))
	}
	if len(fields) >= 7 {
		frame.Blend = BlendMode(strings.TrimSpace(fields[6]))
	}

	return frame, nil
}
