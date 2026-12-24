package air

import (
	"bytes"
	"sort"

	"github.com/openkakutou/character/internal/textbom"
)

// ActionSpan says on which lines an action stands in its .air file. Lines are 1-based, EndLine is inclusive.
type ActionSpan struct {
	// Number is the action number, as Animation.Number; Index its place in the file's animations.
	Number int `json:"number"`
	Index  int `json:"index"`
	// HeaderLine is the line of "[Begin Action N]". StartLine is the first line of the action: the comment and
	// blank lines just above the header belong to it (the rule SerializeEdited uses). EndLine is the last line
	// of the action's own text, without the comment and blank lines that end it, which belong to the next one.
	HeaderLine int `json:"headerLine"`
	StartLine  int `json:"startLine"`
	EndLine    int `json:"endLine"`
	// Defaults are the Clsn1Default and Clsn2Default declarations of the action.
	Defaults []ClsnSpan `json:"defaults"`
	// Frames are the frames the action reads in its own text, in order; an action that copies another
	// ("Copy Action N") or reads the frames of the next one has none.
	Frames []FrameSpan `json:"frames"`
}

// FrameSpan is one frame: Index is its place in Animation.Frames, Line the line of the frame, StartLine the
// first line that belongs to it (its own Clsn blocks come first), Clsn the declarations of those blocks.
type FrameSpan struct {
	Index     int        `json:"index"`
	Line      int        `json:"line"`
	StartLine int        `json:"startLine"`
	Clsn      []ClsnSpan `json:"clsn"`
}

// ClsnSpan is the line of a "Clsn1:", "Clsn2:", "Clsn1Default:" or "Clsn2Default:" declaration.
type ClsnSpan struct {
	Kind string `json:"kind"`
	Line int    `json:"line"`
}

// ActionSpans lists where each action of an .air file stands, in file order, and the line of each of its frames
// and Clsn declarations, for a viewer that says "see the source" and points at the frame that names a missing
// sprite. Lines are counted as Ikemen GO splits them: a byte order mark is not a line, CRLF, LF and a lone CR
// end a line. Text that is no action (a banner, an embedded [Statedef] block) has no span.
func ActionSpans(src []byte) ([]ActionSpan, error) {
	_, src = textbom.Split(src)
	src = bytes.ReplaceAll(src, []byte("\r\n"), []byte("\n"))
	src = bytes.ReplaceAll(src, []byte("\r"), []byte("\n"))
	doc, err := ParseDocument(bytes.NewReader(src))
	if err != nil {
		return nil, err
	}
	spans := make([]ActionSpan, 0, len(doc.spans))
	for i, sp := range doc.spans {
		if i >= len(doc.Animations) {
			break
		}
		out := ActionSpan{Number: doc.Animations[i].Number, Index: i, HeaderLine: sp.header + 1, StartLine: sp.start + 1,
			EndLine: sp.end, Defaults: []ClsnSpan{}, Frames: []FrameSpan{}}
		for _, d := range sp.defaults {
			out.Defaults = append(out.Defaults, ClsnSpan{Kind: d.kind, Line: d.line + 1})
		}
		for k, f := range sp.frames {
			frame := FrameSpan{Index: k, Line: f.line + 1, StartLine: f.start + 1, Clsn: []ClsnSpan{}}
			for t, blk := range f.blocks {
				if blk != nil {
					frame.Clsn = append(frame.Clsn, ClsnSpan{Kind: "Clsn" + string(rune('1'+t)), Line: blk.decl + 1})
				}
			}
			sort.Slice(frame.Clsn, func(a, b int) bool { return frame.Clsn[a].Line < frame.Clsn[b].Line })
			out.Frames = append(out.Frames, frame)
		}
		spans = append(spans, out)
	}
	return spans, nil
}
