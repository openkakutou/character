package cns

import (
	"bytes"
	"fmt"
	"sort"
	"strings"

	"github.com/openkakutou/character/internal/textbom"
)

// Span kinds.
const (
	SpanPreamble = "preamble" // the lines before the first header
	SpanState    = "state"    // a [Statedef N] block with its [State ...] blocks
	SpanOther    = "other"    // a closed bracket block that is no Statedef/State ([Command], [Defaults], ...)
)

// Span says on which lines of a file a block stands. Lines are 1-based, EndLine is inclusive.
type Span struct {
	Kind string `json:"kind"`
	// Number and Index are those of the state: Number as StateDef.Number, Index its place among the
	// states of the file (a number may be repeated). Zero for the other kinds.
	Number int `json:"number"`
	Index  int `json:"index"`
	// HeaderLine is the line of the header ("[Statedef N]"); 0 for a preamble.
	HeaderLine int `json:"headerLine"`
	// StartLine is the first line of the block: the blank and comment-only lines just above a
	// header belong to the block they head (the rule SerializeEdited uses); EndLine is the last
	// line before the start of the next block, so the lines of a file are covered once, in order.
	StartLine int `json:"startLine"`
	EndLine   int `json:"endLine"`
	// Section is the name between the brackets of an "other" block, lower case ("command", "defaults",
	// "remap" in a .cmd), and SectionIndex its place among the blocks of that name: the n-th "command" block is the
	// n-th command of the file. Empty and 0 for the other kinds.
	Section      string `json:"section,omitempty"`
	SectionIndex int    `json:"sectionIndex,omitempty"`
	// Controllers are the [State ...] blocks of a state, in file order, with the same rule for their lines
	// (the comments above a [State] header belong to it; the last one runs to the end of the state).
	Controllers []ControllerSpan `json:"controllers,omitempty"`
}

// ControllerSpan says on which lines one controller ([State ...] block) of a state stands. Index is its place in
// StateDef.Controllers.
type ControllerSpan struct {
	Index      int `json:"index"`
	HeaderLine int `json:"headerLine"`
	StartLine  int `json:"startLine"`
	EndLine    int `json:"endLine"`
}

// StateSpans lists where each block of a .cns file (or of a .cmd file, whose
// [Statedef -1] states are .cns states) stands, in file order: an optional preamble, then each
// state and each other bracket block. Joining the lines of the spans gives the file, with no line in two
// spans. Lines are counted as Ikemen GO splits them: a byte order mark is not a line, CRLF,
// LF and a lone CR end a line, and a last line without an ending counts. A .cmd file that has no
// [Statedef -1] header has no state span for its implicit state.
func StateSpans(src []byte) ([]Span, error) {
	_, src = textbom.Split(src)
	src = lonelyCRToLF(src)
	doc, err := ParseDocument(bytes.NewReader(src))
	if err != nil {
		return nil, err
	}
	idx := doc.index
	if len(idx.states) != len(doc.StateDefs) {
		return nil, fmt.Errorf("cns: %d state blocks and %d states", len(idx.states), len(doc.StateDefs))
	}
	var spans []Span
	for i, st := range idx.states {
		span := Span{Kind: SpanState, Number: doc.StateDefs[i].Number, Index: i,
			HeaderLine: st.header + 1, StartLine: st.trivia + 1, EndLine: st.end}
		for k, c := range st.ctrls {
			span.Controllers = append(span.Controllers, ControllerSpan{Index: k, HeaderLine: c.header + 1, StartLine: c.trivia + 1})
		}
		spans = append(spans, span)
	}
	sections := map[string]int{}
	for _, o := range idx.others {
		name := sectionName(idx.lines[o.header])
		spans = append(spans, Span{Kind: SpanOther, HeaderLine: o.header + 1, StartLine: o.trivia + 1, EndLine: o.end,
			Section: name, SectionIndex: sections[name]})
		sections[name]++
	}
	sort.Slice(spans, func(i, j int) bool { return spans[i].StartLine < spans[j].StartLine })
	if len(spans) == 0 {
		if len(idx.lines) == 0 {
			return nil, nil
		}
		return []Span{{Kind: SpanPreamble, StartLine: 1, EndLine: len(idx.lines)}}, nil
	}
	if spans[0].StartLine > 1 {
		spans = append([]Span{{Kind: SpanPreamble, StartLine: 1, EndLine: spans[0].StartLine - 1}}, spans...)
	}
	// a block runs up to the line before the next one starts
	for i := 0; i+1 < len(spans); i++ {
		spans[i].EndLine = spans[i+1].StartLine - 1
	}
	spans[len(spans)-1].EndLine = len(idx.lines)
	for i := range spans {
		ctrls := spans[i].Controllers
		for k := range ctrls {
			ctrls[k].EndLine = spans[i].EndLine
			if k+1 < len(ctrls) {
				ctrls[k].EndLine = ctrls[k+1].StartLine - 1
			}
		}
	}
	return spans, nil
}

// lonelyCRToLF turns a CR that is not followed by LF into LF, so that a file with old
// Mac line endings has the lines Ikemen GO reads.
func lonelyCRToLF(src []byte) []byte {
	out := make([]byte, len(src))
	copy(out, src)
	for i := range out {
		if out[i] == '\r' && (i+1 == len(out) || out[i+1] != '\n') {
			out[i] = '\n'
		}
	}
	return out
}

// sectionName is the lower case text between the brackets of a header line.
func sectionName(line string) string {
	text := stripComment(line)
	text = strings.TrimSuffix(strings.TrimPrefix(text, "["), "]")
	return strings.ToLower(strings.TrimSpace(text))
}
