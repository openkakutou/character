package air

import (
	"bytes"
	"fmt"
	"io"
	"slices"
	"sort"
	"strconv"
	"strings"

	"github.com/openkakutou/character/internal/textbom"
)

// blockSpan locates an explicit per-frame "ClsnN: count" declaration and the
// box lines that follow it.
type blockSpan struct {
	decl  int
	count int   // lines consumed after the declaration
	lines []int // source line that filled each box slot, -1 for an empty slot
}

// frameSpan locates one frame in the source.
type frameSpan struct {
	line   int           // the frame line
	start  int           // first line of the frame: its explicit Clsn blocks, else the frame line
	blocks [2]*blockSpan // explicit Clsn1/Clsn2 blocks right above the frame, if any
	// shadowed are blocks above the frame that Ikemen GO reads and then replaces with another block or a Default
	// before the frame: they draw nothing, and would draw for the next frame if only the frame went.
	shadowed []*blockSpan
	def      [2][]ClsnBox // Clsn1Default/Clsn2Default boxes in effect at the frame
}

// directiveLine is the line of an Interpolate directive and its property.
type directiveLine struct {
	property string
	line     int
}

// defaultDecl is the line of a Clsn1Default or Clsn2Default declaration.
type defaultDecl struct {
	kind string
	line int
}

// actionSpan records where one recognized "[Begin Action N]" block sits in
// the source of a Document. Line numbers are 0-based indexes into the
// source's lines. It lives on Document, never on Animation/Frame (decision
// 033).
type actionSpan struct {
	header int // line of the "[Begin Action N]" header
	start  int // first line owned: the leading comment/blank lines above the header
	end    int // exclusive: the line after the last non-trivia line of the block

	frames     []frameSpan
	markers    []int           // lines of the Loopstart markers, in file order
	directives []directiveLine // the Interpolate directive lines, in file order
	defaults   []defaultDecl   // the Clsn1Default/Clsn2Default declarations, in file order
	ambiguous  bool            // a Copy Action block or an action that takes the frames of the next: only regeneration is safe
}

// splitLines splits source into lines that keep their line ending.
func splitLines(source []byte) []string {
	var lines []string
	for len(source) > 0 {
		i := bytes.IndexByte(source, '\n')
		if i < 0 {
			lines = append(lines, string(source))
			break
		}
		lines = append(lines, string(source[:i+1]))
		source = source[i+1:]
	}
	return lines
}

// lineContent returns line without its line ending.
func lineContent(line string) string {
	return strings.TrimRight(line, "\r\n")
}

// isTrivia reports whether line is blank or comment-only (';' or ':').
func isTrivia(line string) bool {
	s := stripComment(lineContent(line))
	return s == "" || strings.HasPrefix(s, ":")
}

// trivStart walks back from line over the comment/blank lines directly
// above it, down to floor.
func trivStart(lines []string, line, floor int) int {
	for line > floor && isTrivia(lines[line-1]) {
		line--
	}
	return line
}

func frameEqual(a, b Frame) bool {
	return a.Group == b.Group && a.Image == b.Image && a.X == b.X && a.Y == b.Y &&
		a.Time == b.Time && a.Flip == b.Flip && a.Blend == b.Blend &&
		floatEqual(a.XScale, b.XScale) && floatEqual(a.YScale, b.YScale) && floatEqual(a.Angle, b.Angle) &&
		slices.Equal(a.Clsn1, b.Clsn1) && slices.Equal(a.Clsn2, b.Clsn2) && poseEqual(a.Pose, b.Pose)
}

func floatEqual(a, b *float64) bool {
	if a == nil || b == nil {
		return a == b
	}
	return *a == *b
}

func poseEqual(a, b *Pose3D) bool {
	if a == nil || b == nil {
		return a == b
	}
	return *a == *b
}

func animationEqual(a, b Animation) bool {
	if a.Number != b.Number || a.LoopStart != b.LoopStart || len(a.Frames) != len(b.Frames) {
		return false
	}
	if !slices.Equal(a.InterpolateOffset, b.InterpolateOffset) || !slices.Equal(a.InterpolateScale, b.InterpolateScale) ||
		!slices.Equal(a.InterpolateAngle, b.InterpolateAngle) || !slices.Equal(a.InterpolateBlend, b.InterpolateBlend) {
		return false
	}
	for i := range a.Frames {
		if !frameEqual(a.Frames[i], b.Frames[i]) {
			return false
		}
	}
	return true
}

// textEdit replaces source[start:end] with text.
type textEdit struct {
	start, end int
	text       string
}

// SerializeEdited writes the source the Document was parsed from to w with
// animations applied as an edit, rewriting only what changed so untouched
// comments, blank lines, ordering and formatting stay byte-exact
// (.vibe/decisions/033-format-preserving-edits-per-format-alignment.md).
// The baseline is the Animations parsed from the retained source, not the
// current value of d.Animations, so mutating d.Animations in place is safe.
//
// Rules:
//   - If animations equals the baseline, the source is written verbatim.
//   - Baseline and edited actions are aligned by longest common subsequence
//     on Number. Unmatched runs between two anchors are paired positionally
//     as modifications: a renumbered action keeps its comments, only the
//     number in its header changes (header spelling and casing are kept).
//   - Surplus edited actions are inserted right after the nearest surviving
//     predecessor's block (a blank line, then the action as Serialize writes
//     it); with no predecessor they go before the first baseline action's
//     block (or at the start of the file when it has none), followed by a
//     blank line. Surplus baseline actions are deleted with the comment and
//     blank lines directly above their header, which belong to them.
//   - Inside a modified action, frames are aligned by LCS on full Frame
//     equality (unmatched runs are paired positionally; equal frame counts
//     pair index-wise). Equal frames keep their lines. A changed frame gets
//     only its changed comma-separated fields rewritten in its frame line:
//     unchanged fields, fields past Blend (Ikemen GO xscale, yscale, angle),
//     the trailing ";comment" and the line ending are kept. Flip/Blend
//     missing from the line are appended after its last field. A box value change in an explicit per-frame
//     Clsn1:/Clsn2: block rewrites only that "ClsnN[i] = ..." line in place;
//     a box count change changes the count on the declaration line and
//     adds or deletes box lines at the end of the block, every other line of
//     the block keeping its text (the block is rewritten whole only when it
//     is not one line per box right under its declaration, or ends up empty). A deleted frame loses its frame line and its own
//     explicit blocks, never shared Default lines. An inserted frame goes
//     right after its predecessor frame's line (or before the first frame),
//     with explicit blocks only where its boxes differ from the Default in
//     effect. A LoopStart change, with or without frames inserted or deleted,
//     takes out the marker that read the old one and the markers that would read
//     after the new one, and puts one marker above the frame that starts the loop
//     when none does already; markers that read before it stay, and a marker
//     after the last frame reads nothing (Serialize never writes one). A deleted frame also
//     takes the blocks right above it that Ikemen GO read and replaced with another
//     block or a Default, which would otherwise draw for the next frame.
//     Interpolate lines and comments stay where they are.
//   - The whole action is regenerated with Serialize's text (keeping its
//     leading comments) only for a Copy Action block, an action that takes the
//     frames of the next one, and a frame inserted before the first when a
//     Clsn default sits between. Interpolate lines and Clsn defaults inside it
//     are then not carried over.
//   - A frame that reads a Clsn1Default/Clsn2Default and whose boxes change
//     gets an explicit "ClsnN:" block of its own just above its line; the
//     other frames keep reading the Default.
//   - A "Copy Action N" block stays verbatim while that action is unchanged,
//     even when its target changes; an edit of the copy action itself
//     regenerates it as explicit frames. A copy Parse drops (missing target,
//     self copy, chain too long) belongs to no action and stays verbatim.
//   - Preamble and embedded non-action bracket sections stay verbatim.
//
// An action with no frame that is not the last cannot be written back: it
// reads as the next action's frames, as in Ikemen GO (anim.go:1341-1354).
//
// Generated lines use the file's dominant line ending (CRLF or LF).
func (d *Document) SerializeEdited(w io.Writer, animations []Animation) error {
	return d.serializeEdited(textbom.WithMark(w, d.mark), animations)
}

func (d *Document) serializeEdited(w io.Writer, animations []Animation) error {
	base, err := Parse(bytes.NewReader(d.source))
	if err != nil {
		return err
	}
	if len(base) != len(d.spans) {
		return fmt.Errorf("air: document index out of sync: %d actions, %d spans", len(base), len(d.spans))
	}

	var out []byte
	if slices.EqualFunc(base, animations, animationEqual) {
		out = d.source
	} else {
		out, err = d.applyEdits(base, animations)
		if err != nil {
			return err
		}
	}
	if _, err := w.Write(out); err != nil {
		return fmt.Errorf("air: writing edited document: %w", err)
	}
	return nil
}

// maxAlignCells bounds the LCS table (n*m cells): above it the items are paired by position.
const maxAlignCells = 4_000_000

// lcsPairs returns the (a, b) index pairs of a longest common subsequence
// of two lists of lengths n and m, where same(i, j) tells whether a[i] and
// b[j] are the same element.
func lcsPairs(n, m int, same func(i, j int) bool) [][2]int {
	if n*m > maxAlignCells {
		return nil // too large for the table: the items are paired by position
	}
	dp := make([][]int, n+1)
	for i := range dp {
		dp[i] = make([]int, m+1)
	}
	for i := n - 1; i >= 0; i-- {
		for j := m - 1; j >= 0; j-- {
			if same(i, j) {
				dp[i][j] = dp[i+1][j+1] + 1
			} else {
				dp[i][j] = max(dp[i+1][j], dp[i][j+1])
			}
		}
	}
	var pairs [][2]int
	for i, j := 0, 0; i < n && j < m; {
		switch {
		case same(i, j):
			pairs = append(pairs, [2]int{i, j})
			i++
			j++
		case dp[i+1][j] >= dp[i][j+1]:
			i++
		default:
			j++
		}
	}
	return pairs
}

// alignment is the result of aligning a baseline list with an edited one.
type alignment struct {
	pairs    [][2]int      // (baseline, edited) kept elements: anchors and positional modifications
	deleted  []int         // surplus baseline indexes
	inserted map[int][]int // nearest surviving predecessor baseline index (-1: none) -> surplus edited indexes
}

// align aligns two lists by LCS; unmatched runs between two anchors are
// paired positionally, the surplus is inserted or deleted.
func align(n, m int, same func(i, j int) bool) alignment {
	al := alignment{inserted: map[int][]int{}}
	anchors := append(lcsPairs(n, m, same), [2]int{n, m})
	prevB, prevE, last := 0, 0, -1
	for _, p := range anchors {
		gapB, gapE := p[0]-prevB, p[1]-prevE
		common := min(gapB, gapE)
		for k := 0; k < common; k++ {
			al.pairs = append(al.pairs, [2]int{prevB + k, prevE + k})
			last = prevB + k
		}
		for e := prevE + common; e < p[1]; e++ {
			al.inserted[last] = append(al.inserted[last], e)
		}
		for b := prevB + common; b < p[0]; b++ {
			al.deleted = append(al.deleted, b)
		}
		if p[0] < n {
			al.pairs = append(al.pairs, p)
			last = p[0]
		}
		prevB, prevE = p[0]+1, p[1]+1
	}
	return al
}

// dominantEOL returns "\r\n" when CRLF endings outnumber bare LF, else "\n".
func dominantEOL(source []byte) string {
	crlf := bytes.Count(source, []byte("\r\n"))
	if crlf > bytes.Count(source, []byte("\n"))-crlf {
		return "\r\n"
	}
	return "\n"
}

// editEnv carries what the action patching needs to compute byte edits.
type editEnv struct {
	source  []byte
	lines   []string
	offsets []int // byte offset of each line start, plus the source length
	eol     string
}

// off returns the byte offset of the start of line i.
func (v *editEnv) off(i int) int { return v.offsets[i] }

// lead returns eol when the byte before offset is not a line end, so text
// inserted there starts on its own line.
func (v *editEnv) lead(offset int) string {
	if offset > 0 && v.source[offset-1] != '\n' {
		return v.eol
	}
	return ""
}

// splitTail splits a line into its value part and the trailing
// whitespace + ";comment" + line ending, which an in-place rewrite keeps.
func splitTail(line string) (head, tail string) {
	content := lineContent(line)
	end := len(content)
	if idx := strings.IndexByte(content, ';'); idx >= 0 {
		end = len(strings.TrimRight(content[:idx], " \t"))
	} else {
		end = len(strings.TrimRight(content, " \t"))
	}
	return content[:end], content[end:] + line[len(content):]
}

// patchFrameFields rewrites only the comma-separated fields of a frame line
// head (no comment, no line ending) that differ between o and n, keeping the
// surrounding whitespace of each patched field, every unchanged field's text
// and every field after the last modeled one (Ikemen GO xscale, yscale,
// angle...). Flip and Blend missing from the line are appended after the
// last field, so nothing following them exists to be displaced.
func patchFrameFields(head string, o, n Frame) string {
	fields := strings.Split(head, ",")
	vals := []string{strconv.Itoa(n.Group), strconv.Itoa(n.Image), strconv.Itoa(n.X),
		strconv.Itoa(n.Y), strconv.Itoa(n.Time), string(n.Flip), string(n.Blend),
		floatText(n.XScale), floatText(n.YScale), floatText(n.Angle)}
	changed := []bool{o.Group != n.Group, o.Image != n.Image, o.X != n.X, o.Y != n.Y,
		o.Time != n.Time, o.Flip != n.Flip, o.Blend != n.Blend,
		!floatEqual(o.XScale, n.XScale), !floatEqual(o.YScale, n.YScale), !floatEqual(o.Angle, n.Angle)}
	for i, val := range vals {
		if !changed[i] {
			continue
		}
		for len(fields) <= i {
			fields = append(fields, " ")
		}
		f := fields[i]
		lead := f[:len(f)-len(strings.TrimLeft(f, " \t"))]
		trail := f[len(strings.TrimRight(f, " \t")):]
		if strings.TrimSpace(f) == "" {
			lead, trail = " ", ""
		}
		fields[i] = lead + val + trail
	}
	return strings.Join(fields, ",")
}

// blockText is the "ClsnN: count" declaration and box lines for boxes, or
// nothing when boxes is empty and no default needs overriding.
func (v *editEnv) blockText(name string, boxes, def []ClsnBox) string {
	if len(boxes) == 0 {
		if len(def) == 0 {
			return ""
		}
		return name + ": 0" + v.eol
	}
	var buf bytes.Buffer
	_ = writeClsnBoxes(&buf, name, boxes) // writing to a bytes.Buffer cannot fail
	return strings.ReplaceAll(buf.String(), "\n", v.eol)
}

func frameBoxes(f Frame, t int) []ClsnBox {
	if t == 0 {
		return f.Clsn1
	}
	return f.Clsn2
}

func frameLineEqual(a, b Frame) bool {
	a.Clsn1, a.Clsn2, b.Clsn1, b.Clsn2 = nil, nil, nil, nil
	return frameEqual(a, b)
}

// defaultBetween reports whether a Clsn1Default/Clsn2Default declaration sits
// on a line strictly between lines from and to.
func (v *editEnv) defaultBetween(from, to int) bool {
	for i := from + 1; i < to; i++ {
		if d, _, ok := parseClsnDeclarationHeader(stripComment(lineContent(v.lines[i]))); ok && strings.HasSuffix(d, "Default") {
			return true
		}
	}
	return false
}

// boxLineEdit rewrites the "ClsnN[i] = l,t,r,b" source line ln for box b,
// keeping what comes before the values and the trailing comment. It reports
// false when there is no such line to rewrite.
func (v *editEnv) boxLineEdit(ln int, b ClsnBox) (textEdit, bool) {
	if ln < 0 {
		return textEdit{}, false // the slot has no line to rewrite
	}
	head, tail := splitTail(v.lines[ln])
	eq := strings.IndexByte(head, '=')
	if eq < 0 {
		return textEdit{}, false
	}
	after := head[eq+1:]
	space := after[:len(after)-len(strings.TrimLeft(after, " \t"))]
	text := fmt.Sprintf("%s%s%d,%d,%d,%d%s", head[:eq+1], space, b.Left, b.Top, b.Right, b.Bottom, tail)
	return textEdit{v.off(ln), v.off(ln + 1), text}, true
}

// blockRewrite replaces the whole explicit block blk with the text of newB,
// keeping the trailing ";comment" of its declaration line.
func (v *editEnv) blockRewrite(blk *blockSpan, name string, newB, def []ClsnBox) textEdit {
	text := v.blockText(name, newB, def)
	if _, tail := splitTail(v.lines[blk.decl]); text != "" {
		comment := strings.TrimRight(tail, "\r\n")
		if comment != "" {
			first := strings.Index(text, v.eol)
			text = text[:first] + comment + text[first:]
		}
	}
	return textEdit{v.off(blk.decl), v.off(blk.decl + blk.count + 1), text}
}

// countChangeEdits turns the explicit block blk from oldB into newB (not
// empty) by changing the count on its declaration line, the box lines whose
// value changed, and by adding or deleting the box lines at its end; every
// other line of the block keeps its text. It reports false when the block is
// not one line per box right under its declaration.
func (v *editEnv) countChangeEdits(blk *blockSpan, name string, oldB, newB []ClsnBox) ([]textEdit, bool) {
	if blk.count != len(oldB) || len(blk.lines) != len(oldB) {
		return nil, false
	}
	for i, ln := range blk.lines {
		if ln != blk.decl+1+i {
			return nil, false
		}
	}
	head, tail := splitTail(v.lines[blk.decl])
	colon := strings.IndexByte(head, ':')
	if colon < 0 {
		return nil, false
	}
	after := head[colon+1:]
	if n, err := strconv.Atoi(strings.TrimSpace(after)); err != nil || n != len(oldB) {
		return nil, false
	}
	space := after[:len(after)-len(strings.TrimLeft(after, " \t"))]
	var out []textEdit
	declText := head[:colon+1] + space + strconv.Itoa(len(newB)) + tail
	out = append(out, textEdit{v.off(blk.decl), v.off(blk.decl + 1), declText})
	for i := 0; i < min(len(oldB), len(newB)); i++ {
		if oldB[i] == newB[i] {
			continue
		}
		edit, ok := v.boxLineEdit(blk.lines[i], newB[i])
		if !ok {
			return nil, false
		}
		out = append(out, edit)
	}
	end := blk.decl + blk.count + 1
	if len(newB) < len(oldB) {
		out = append(out, textEdit{v.off(blk.decl + 1 + len(newB)), v.off(end), ""})
	}
	var added strings.Builder
	for i := len(oldB); i < len(newB); i++ {
		b := newB[i]
		fmt.Fprintf(&added, " %s[%d] = %d,%d,%d,%d%s", name, i, b.Left, b.Top, b.Right, b.Bottom, v.eol)
	}
	if added.Len() > 0 {
		out = append(out, textEdit{v.off(end), v.off(end), added.String()})
	}
	return out, true
}

// patchAction computes in-place edits turning action old into nu. It
// reports false when the change is ambiguous and the action must be
// regenerated instead.
func (v *editEnv) patchAction(sp actionSpan, old, nu Animation) ([]textEdit, bool, error) {
	if sp.ambiguous || len(sp.frames) != len(old.Frames) {
		return nil, false, nil
	}
	var edits []textEdit

	if old.Number != nu.Number {
		hl := v.lines[sp.header]
		content := stripComment(lineContent(hl))
		if start, end, ok := actionNumberSpan(content); ok {
			shift := v.off(sp.header) + strings.Index(hl, content)
			edits = append(edits, textEdit{shift + start, shift + end, fmt.Sprint(nu.Number)})
		}
	}

	var al alignment
	if len(old.Frames) == len(nu.Frames) {
		al = alignment{inserted: map[int][]int{}}
		for i := range old.Frames {
			al.pairs = append(al.pairs, [2]int{i, i})
		}
	} else {
		al = align(len(old.Frames), len(nu.Frames), func(i, j int) bool { return frameEqual(old.Frames[i], nu.Frames[j]) })
	}

	// Where each run of inserted frames goes: right after its predecessor's line.
	type insertion struct {
		at  int
		def [2][]ClsnBox
	}
	points := map[int]insertion{}
	for pred := range al.inserted {
		var point insertion
		switch {
		case pred >= 0:
			point = insertion{v.off(sp.frames[pred].line + 1), sp.frames[pred].def}
		case len(sp.frames) > 0:
			first := sp.frames[0].start
			// A marker above the first frame reads the inserted frames above it too: they go above
			// it when the loop starts at the old first frame, below it otherwise.
			if nu.LoopStart == len(al.inserted[-1]) && nu.LoopStart > 0 {
				for _, line := range sp.markers {
					if line < first {
						first = line
						break
					}
				}
			}
			// shortcut: a Clsn*Default between the insertion line and frame 0
			// would not apply to a frame placed above it, so regenerate; upgrade
			// by computing the defaults in effect at the insertion line.
			if v.defaultBetween(first-1, sp.frames[0].line) {
				return nil, false, nil
			}
			point = insertion{v.off(first), sp.frames[0].def}
		default:
			point = insertion{v.off(sp.header + 1), [2][]ClsnBox{}}
		}
		points[pred] = point
	}

	markerEdits, markerAt, ok := v.markerEdits(sp, nu, al, func(pred int) int { return points[pred].at })
	if !ok {
		return nil, false, nil
	}
	edits = append(edits, markerEdits...)

	directiveEdits, directiveText, ok := v.directiveEdits(sp, nu, al, func(pred int) int { return points[pred].at })
	if !ok {
		return nil, false, nil
	}
	edits = append(edits, directiveEdits...)

	// Inserted frames first, so they precede edits at the same offset.
	for pred, idxs := range al.inserted {
		at, def := points[pred].at, points[pred].def
		text := v.lead(at)
		for _, e := range idxs {
			f := nu.Frames[e]
			if markerAt == e && markerAt >= 0 {
				text += "Loopstart" + v.eol
			}
			text += directiveText[e]
			for t, name := range [2]string{"Clsn1", "Clsn2"} {
				if !slices.Equal(frameBoxes(f, t), def[t]) {
					text += v.blockText(name, frameBoxes(f, t), def[t])
				}
			}
			var fb bytes.Buffer
			if err := writeFrameLine(&fb, f); err != nil {
				return nil, false, err
			}
			text += strings.TrimSuffix(fb.String(), "\n") + v.eol
		}
		edits = append(edits, textEdit{at, at, text})
	}

	for _, b := range al.deleted {
		fs := sp.frames[b]
		edits = append(edits, textEdit{v.off(fs.line), v.off(fs.line + 1), ""})
		for _, blk := range fs.blocks {
			if blk != nil {
				edits = append(edits, textEdit{v.off(blk.decl), v.off(blk.decl + blk.count + 1), ""})
			}
		}
		for _, blk := range fs.shadowed {
			edits = append(edits, textEdit{v.off(blk.decl), v.off(blk.decl + blk.count + 1), ""})
		}
	}

	for _, p := range al.pairs {
		o, n := old.Frames[p[0]], nu.Frames[p[1]]
		if frameEqual(o, n) {
			continue
		}
		fs := sp.frames[p[0]]
		if !frameLineEqual(o, n) {
			head, tail := splitTail(v.lines[fs.line])
			text := patchFrameFields(head, o, n)
			if o.Pose != nil || n.Pose != nil {
				// A 3D line has other fields than a sprite line: rewrite it
				// whole in canonical form, keeping its trailing comment.
				var fb bytes.Buffer
				if err := writeFrameLine(&fb, n); err != nil {
					return nil, false, err
				}
				text = strings.TrimSuffix(fb.String(), "\n")
			}
			edits = append(edits, textEdit{v.off(fs.line), v.off(fs.line + 1), text + tail})
		}
		for t, name := range [2]string{"Clsn1", "Clsn2"} {
			oldB, newB := frameBoxes(o, t), frameBoxes(n, t)
			if slices.Equal(oldB, newB) {
				continue
			}
			blk := fs.blocks[t]
			switch {
			case blk == nil:
				// The frame has no block of its own (it has none, or it reads
				// the Default): it gets one, which only this frame reads.
				at := v.off(fs.line)
				edits = append(edits, textEdit{at, at, v.blockText(name, newB, fs.def[t])})
			case len(oldB) == len(newB):
				for i := range newB {
					if oldB[i] == newB[i] {
						continue
					}
					edit, ok := v.boxLineEdit(blk.lines[i], newB[i])
					if !ok {
						return nil, false, nil
					}
					edits = append(edits, edit)
				}
			case len(newB) > 0:
				blockEdits, ok := v.countChangeEdits(blk, name, oldB, newB)
				if !ok {
					blockEdits = []textEdit{v.blockRewrite(blk, name, newB, fs.def[t])}
				}
				edits = append(edits, blockEdits...)
			default:
				edits = append(edits, v.blockRewrite(blk, name, newB, fs.def[t]))
			}
		}
	}
	return edits, true, nil
}

// markerEdits makes the Loopstart markers of an action read as nu.LoopStart once the frames
// are inserted and deleted. A marker sets the loop start to the number of frames
// read before it, and the last one before the last frame wins, so: it counts the frames
// that come before each marker in the text as it will be, takes out the markers
// after the one wanted (all the ones that read a frame but the first, for no loop
// start) and, when none is on the wanted frame, puts a marker above that frame.
// markerAt is the index in nu.Frames of an inserted frame the marker goes above
// (-1 when it goes above a frame that is in the file or is not needed); ok is false
// when it cannot be written (a loop start past the frames is written as none).
func (v *editEnv) markerEdits(sp actionSpan, nu Animation, al alignment, insertAt func(pred int) int) (edits []textEdit, markerAt int, ok bool) {
	markerAt = -1
	frames := len(nu.Frames)
	if frames == 0 {
		return nil, -1, true
	}
	want := nu.LoopStart
	if want >= frames {
		want = 0
	}
	// positions: for each marker, the number of frames before it
	positions := make([]int, len(sp.markers))
	for m, line := range sp.markers {
		for _, p := range al.pairs {
			if sp.frames[p[0]].line < line {
				positions[m]++
			}
		}
		for pred, idxs := range al.inserted {
			if insertAt(pred) <= v.off(line) {
				positions[m] += len(idxs)
			}
		}
	}
	effective := 0
	for _, position := range positions {
		if position <= frames-1 {
			effective = position
		}
	}
	if effective == want {
		return nil, -1, true
	}
	moved := -1 // the marker that read the old loop start
	for m, position := range positions {
		if position <= frames-1 {
			moved = m
		}
	}
	present := false
	for m, position := range positions {
		switch {
		case m == moved && position != want, position > want && position <= frames-1:
			edits = append(edits, textEdit{v.off(sp.markers[m]), v.off(sp.markers[m] + 1), ""})
		case position == want:
			present = true
		}
	}
	if want == 0 || present {
		return edits, -1, true
	}
	for _, p := range al.pairs {
		if p[1] == want {
			at := v.off(sp.frames[p[0]].start)
			return append(edits, textEdit{at, at, v.lead(at) + "Loopstart" + v.eol}), -1, true
		}
	}
	return edits, want, true
}

// directiveEdits makes the Interpolate directives of an action read as the lists of nu once the frames are inserted
// and deleted. A directive line points at the frame that follows it, so each existing line is given the number of
// frames that come before it in the text as it will be, as markerEdits does for Loopstart: a line whose place is wanted
// stays, the others go, and a place wanted with no line gets one right above its frame. text gives the lines to put above
// an inserted frame, by its index in nu.Frames; ok is false when a line would go after an inserted last frame.
func (v *editEnv) directiveEdits(sp actionSpan, nu Animation, al alignment, insertAt func(pred int) int) (edits []textEdit, text map[int]string, ok bool) {
	text = map[int]string{}
	frames := len(nu.Frames)
	lists := map[string][]int{"offset": nu.InterpolateOffset, "scale": nu.InterpolateScale, "angle": nu.InterpolateAngle, "blend": nu.InterpolateBlend}
	names := map[string]string{"offset": "Offset", "scale": "Scale", "angle": "Angle", "blend": "Blend"}
	for _, property := range []string{"offset", "scale", "angle", "blend"} {
		wanted := map[int]int{}
		for _, at := range lists[property] {
			wanted[min(at, frames)]++
		}
		for _, d := range sp.directives {
			if d.property != property {
				continue
			}
			position := 0
			for _, p := range al.pairs {
				if sp.frames[p[0]].line < d.line {
					position++
				}
			}
			for pred, idxs := range al.inserted {
				if insertAt(pred) <= v.off(d.line) {
					position += len(idxs)
				}
			}
			if wanted[position] > 0 {
				wanted[position]--
				continue
			}
			edits = append(edits, textEdit{v.off(d.line), v.off(d.line + 1), ""})
		}
		var missing []int
		for at, n := range wanted {
			for ; n > 0; n-- {
				missing = append(missing, at)
			}
		}
		sort.Ints(missing)
		for _, at := range missing {
			line := "Interpolate " + names[property] + v.eol
			switch {
			case at >= frames:
				last := al.pairedWith(frames - 1)
				if last < 0 {
					return nil, nil, false
				}
				point := v.off(sp.frames[last].line + 1)
				edits = append(edits, textEdit{point, point, v.lead(point) + line})
			default:
				if b := al.pairedWith(at); b >= 0 {
					point := v.off(sp.frames[b].start)
					edits = append(edits, textEdit{point, point, v.lead(point) + line})
				} else {
					text[at] += line
				}
			}
		}
	}
	return edits, text, true
}

// pairedWith is the baseline index of the frame e of the edited list, -1 when e is an inserted frame.
func (al alignment) pairedWith(e int) int {
	for _, p := range al.pairs {
		if p[1] == e {
			return p[0]
		}
	}
	return -1
}

func (d *Document) applyEdits(base, edited []Animation) ([]byte, error) {
	lines := splitLines(d.source)
	offsets := make([]int, len(lines)+1)
	for i, l := range lines {
		offsets[i+1] = offsets[i] + len(l)
	}
	env := &editEnv{source: d.source, lines: lines, offsets: offsets, eol: dominantEOL(d.source)}
	eol := env.eol

	// actionText is Serialize's text for one action, without a trailing
	// line ending, using the file's line ending.
	// The first error (an invalid 3D frame) is kept in firstErr and stops
	// the edit; after it, actionText returns "".
	var firstErr error
	actionText := func(a Animation) string {
		var buf bytes.Buffer
		if err := Serialize(&buf, []Animation{a}); err != nil {
			if firstErr == nil {
				firstErr = err
			}
			return ""
		}
		text := strings.TrimRight(buf.String(), "\n")
		return strings.ReplaceAll(text, "\n", eol)
	}

	var edits []textEdit
	modify := func(b, e int) {
		sp, old, nu := d.spans[b], base[b], edited[e]
		if animationEqual(old, nu) {
			return
		}
		patch, ok, err := env.patchAction(sp, old, nu)
		if err != nil {
			if firstErr == nil {
				firstErr = err
			}
			return
		}
		if ok {
			edits = append(edits, patch...)
			return
		}
		edits = append(edits, textEdit{offsets[sp.header], offsets[sp.end], actionText(nu) + eol})
	}

	al := align(len(base), len(edited), func(i, j int) bool { return base[i].Number == edited[j].Number })
	for _, p := range al.pairs {
		modify(p[0], p[1])
	}
	for _, b := range al.deleted {
		sp := d.spans[b]
		edits = append(edits, textEdit{offsets[sp.start], offsets[sp.end], ""})
	}
	for after, idxs := range al.inserted {
		var sb strings.Builder
		var offset int
		if after < 0 {
			if len(d.spans) > 0 {
				offset = offsets[d.spans[0].start]
			}
			for _, e := range idxs {
				sb.WriteString(actionText(edited[e]) + eol + eol)
			}
		} else {
			offset = offsets[d.spans[after].end]
			sb.WriteString(env.lead(offset))
			for _, e := range idxs {
				sb.WriteString(eol + actionText(edited[e]) + eol)
			}
		}
		edits = append(edits, textEdit{offset, offset, sb.String()})
	}

	if firstErr != nil {
		return nil, firstErr
	}

	sort.SliceStable(edits, func(i, j int) bool {
		if edits[i].start != edits[j].start {
			return edits[i].start < edits[j].start
		}
		return edits[i].end-edits[i].start < edits[j].end-edits[j].start
	})
	var out bytes.Buffer
	pos := 0
	for _, e := range edits {
		out.Write(d.source[pos:e.start])
		out.WriteString(e.text)
		pos = e.end
	}
	out.Write(d.source[pos:])
	return out.Bytes(), nil
}
