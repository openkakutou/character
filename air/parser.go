package air

import (
	"fmt"
	"io"
	"math"
	"slices"
	"strconv"
	"strings"
	"unicode"

	"github.com/openkakutou/character/internal/textbom"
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
	return atoi(line[start:end]), true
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
// Numbers are read as Ikemen GO's Atoi does (src/common.go:191-221): the
// leading digits, 0 when there are none, clamped to int32. So a frame line
// is never rejected for a bad field ("1, x, 0,0, 5" is a frame of image 0,
// "Clsn2: 2 boxes" declares 2 boxes); only a line Ikemen GO skips is skipped:
// one not starting with a digit or '-', or a frame line with fewer than 5
// fields (anim.go:35-37). A Loopstart after the last frame leaves the loop
// start in effect at the last frame (anim.go:383, 440-442), so LoopStart is
// always before the last frame (0 for an action with none). An action with
// no frame and no Copy Action takes the frames and loop start of the next
// action in the file (anim.go:1341-1354); the last action stays empty. See
// .vibe/decisions/037-air-actions-compiled-as-ikemen-go.md.
// A line too long for a fixed buffer is read like any other. Only a reader
// that fails outright makes Parse return an error.
func Parse(r io.Reader) ([]Animation, error) {
	source, err := textbom.ReadText(r)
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
	// pendingShadow are blocks the engine read and then replaced before any frame
	// (two blocks in a row, or a Default after a block): their text stays in the file.
	var pendingShadow []*blockSpan

	loopAtLast := 0   // LoopStart in effect when the last frame was read (Ikemen GO's ols)
	lastBracket := -1 // line of the last bracket line, recognized or not

	lines := splitLines(source)
	for i := range lines {
		lines[i] = lineContent(lines[i])
	}

	// addFrame appends the frame read at line, with the boxes in effect.
	addFrame := func(frame Frame, line int) {
		frame.Clsn1, frame.Clsn2, pendingClsn1, pendingClsn2 = resolveClsn(defaultClsn1, defaultClsn2, pendingClsn1, pendingClsn2)
		current.Frames = append(current.Frames, frame)
		loopAtLast = current.LoopStart

		fs := frameSpan{line: line, start: line, blocks: pendingBlocks, shadowed: pendingShadow, def: [2][]ClsnBox{defaultClsn1, defaultClsn2}}
		pendingShadow = nil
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
		// A loop start not before the last frame falls back to the one in
		// effect at the last frame (anim.go:383, 440-442).
		if current.LoopStart >= len(current.Frames) && current.LoopStart > 0 {
			current.LoopStart = loopAtLast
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
			pendingShadow = nil
			loopAtLast = 0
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
			spans = append(spans, actionSpan{header: i, start: trivStart(lines, i, lastBracket+1)})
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
				span.frames, span.markers, span.ambiguous = nil, nil, true
			}
			continue
		}

		// Ikemen GO matches "loopstart" as a prefix (anim.go:395), so
		// "Loopstart:" is one too.
		if len(line) >= 9 && strings.EqualFold(line[:9], "loopstart") {
			current.LoopStart = len(current.Frames)
			span.markers = append(span.markers, i)
			continue
		}

		if property := interpolateProperty(line); property != "" {
			span.directives = append(span.directives, directiveLine{property: property, line: i})
			current.addInterpolation(property, len(current.Frames))
			continue
		}

		if declType, count, ok := parseClsnDeclarationHeader(line); ok {
			decl := i
			var boxes []ClsnBox
			var boxLines []int
			boxes, boxLines, i = readClsnBoxes(lines, decl, count)
			idx := int(declType[4] - '1')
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
			if strings.HasSuffix(declType, "Default") {
				span.defaults = append(span.defaults, defaultDecl{kind: declType, line: decl})
				// The declaration read last before a frame sets its boxes
				// (anim.go:384-391, 419-435): a Default read after a bare
				// block replaces it for that frame. The block's text then
				// owns no frame, so an edit regenerates the action.
				if pendingBlocks[idx] != nil {
					pendingShadow = append(pendingShadow, pendingBlocks[idx])
					pendingBlocks[idx] = nil
				}
				if idx == 0 {
					pendingClsn1 = nil
				} else {
					pendingClsn2 = nil
				}
			} else {
				if pendingBlocks[idx] != nil {
					pendingShadow = append(pendingShadow, pendingBlocks[idx])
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
		// '-' and skips any other (anim.go:45-60), as well as one with
		// fewer than 5 fields (anim.go:35-37).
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

	fillEmptyActions(animations, spans, copyOf)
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

// optionalFloat reads field i of a frame line as a number, nil when the line has no such field, it is empty or it is
// not a number (Ikemen GO keeps the default then, anim.go:127-160).
func optionalFloat(fields []string, i int) *float64 {
	if i >= len(fields) {
		return nil
	}
	text := strings.TrimSpace(fields[i])
	if text == "" {
		return nil
	}
	value, err := strconv.ParseFloat(text, 64)
	if err != nil {
		return nil
	}
	return &value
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

// fillEmptyActions gives each action with no frame and no Copy Action the
// next action's frames, loop start and copy target, as Ikemen GO's
// compileAction does (anim.go:1341-1354): the next action is the next valid
// header in file order, itself already filled, so a run of empty actions
// all take the first frames after it. The last action stays empty.
// shortcut: the next action is taken by position, where Ikemen GO takes the
// first action of a duplicated number; upgrade if a real file shows it.
func fillEmptyActions(animations []Animation, spans []actionSpan, copyOf map[int]int) {
	for i := len(animations) - 2; i >= 0; i-- {
		_, isCopy := copyOf[i]
		if len(animations[i].Frames) > 0 || isCopy {
			continue
		}
		next := i + 1
		animations[i].Frames = copyFrames(animations[next].Frames)
		animations[i].LoopStart = animations[next].LoopStart
		animations[i].copyInterpolation(animations[next])
		if target, nextIsCopy := copyOf[next]; nextIsCopy {
			copyOf[i] = target
		}
		spans[i].ambiguous = true
	}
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
			animations[idx].copyInterpolation(animations[ti])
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

// interpolateProperty is the property ("offset", "scale", "angle" or "blend") of an Interpolate directive line, "" when
// line is none. Ikemen GO matches the lower case line by prefix (anim.go:397-404), so "Interpolate Offset X" is one.
func interpolateProperty(line string) string {
	lower := strings.ToLower(line)
	switch {
	case strings.HasPrefix(lower, "interpolate offset"):
		return "offset"
	case strings.HasPrefix(lower, "interpolate scale"):
		return "scale"
	case strings.HasPrefix(lower, "interpolate angle"):
		return "angle"
	case strings.HasPrefix(lower, "interpolate blend"):
		return "blend"
	}
	return ""
}

// addInterpolation records an Interpolate directive that comes before frame index.
func (a *Animation) addInterpolation(property string, index int) {
	switch property {
	case "offset":
		a.InterpolateOffset = append(a.InterpolateOffset, index)
	case "scale":
		a.InterpolateScale = append(a.InterpolateScale, index)
	case "angle":
		a.InterpolateAngle = append(a.InterpolateAngle, index)
	case "blend":
		a.InterpolateBlend = append(a.InterpolateBlend, index)
	}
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
	n := atoi(lower[colon+1:])
	if n < 0 {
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
	// shortcut: count is untrusted (Atoi clamps it to 2^31-1), so it is capped
	// at the number of lines in the file, which no real block exceeds;
	// upgrade if a truncated file must keep its full declared count.
	count = min(count, len(lines))
	boxes = []ClsnBox{} // grown as boxes are read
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
		boxes[n] = ClsnBox{Left: atoi(values[0]), Top: atoi(values[1]), Right: atoi(values[2]), Bottom: atoi(values[3])}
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

// atoi is Ikemen GO's Atoi (src/common.go:191-221): after trimming blanks,
// an optional sign and the leading digits; no digit reads 0 and a value
// beyond int32 is clamped to its bound.
func atoi(field string) int {
	field = strings.TrimSpace(field)
	if field == "" {
		return 0
	}
	negative := field[0] == '-'
	digits := field
	if negative || field[0] == '+' {
		digits = field[1:]
	}
	limit := int64(math.MaxInt32)
	if negative {
		limit++ // -2147483648 is a valid int32
	}
	var n int64
	for i := 0; i < len(digits) && digits[i] >= '0' && digits[i] <= '9'; i++ {
		n = n*10 + int64(digits[i]-'0')
		if n > limit && negative {
			return math.MinInt32
		}
		if n > limit {
			return math.MaxInt32
		}
	}
	if negative {
		return int(-n)
	}
	return int(n)
}

// parseFrameLine parses a frame line: "Group,Image, X,Y, Time[, Flip][,
// Blend]". Flip and Blend are optional; a blank Flip field (e.g. an empty
// token between two commas) is treated as FlipNone. It fails only when the
// line has fewer than 5 fields.
func parseFrameLine(line string) (Frame, error) {
	fields := strings.Split(line, ",")
	if len(fields) < 5 {
		return Frame{}, fmt.Errorf("malformed frame line %q: expected at least 5 comma-separated fields", line)
	}

	// Every numeric field is read with Atoi (anim.go:58-70), which never
	// fails: no digit reads 0 and the frame is kept. Group/Image are not
	// range-checked: any negative Group means "no sprite shown" whatever
	// Image holds, see .vibe/decisions/024 (Frame.IsBlank is the single
	// recognition point). Only a line with fewer than 5 fields is dropped
	// (anim.go:35-37).
	group, image, x, y, timeVal := atoi(fields[0]), atoi(fields[1]), atoi(fields[2]), atoi(fields[3]), atoi(fields[4])

	frame := Frame{Group: group, Image: image, X: x, Y: y, Time: timeVal}

	if len(fields) >= 6 {
		frame.Flip = Flip(strings.ToUpper(strings.TrimSpace(fields[5])))
	}
	if len(fields) >= 7 {
		frame.Blend = BlendMode(strings.TrimSpace(fields[6]))
	}
	frame.XScale = optionalFloat(fields, 7)
	frame.YScale = optionalFloat(fields, 8)
	if len(fields) >= 10 {
		frame.Angle = optionalFloat([]string{strings.Join(fields[9:], ",")}, 0)
	}

	return frame, nil
}

// copyInterpolation gives a the Interpolate lists of src (a copied action, an action that takes the frames of the next).
func (a *Animation) copyInterpolation(src Animation) {
	a.InterpolateOffset = slices.Clone(src.InterpolateOffset)
	a.InterpolateScale = slices.Clone(src.InterpolateScale)
	a.InterpolateAngle = slices.Clone(src.InterpolateAngle)
	a.InterpolateBlend = slices.Clone(src.InterpolateBlend)
}
