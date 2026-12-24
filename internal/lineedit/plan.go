package lineedit

import (
	"bytes"
	"strings"
)

// Plan is the line-level result of an edit: which lines of a source go, which are replaced, and what is
// inserted before a line. Apply writes the new text.
type Plan struct {
	Lines []string // the source lines, each with its terminator
	EOL   string   // the line ending of the text a plan generates
	Del   []bool
	Repl  map[int]string
	Ins   map[int][]string
}

// NewPlan returns an empty plan over lines.
func NewPlan(lines []string, eol string) *Plan {
	return &Plan{Lines: lines, EOL: eol, Del: make([]bool, len(lines)), Repl: map[int]string{}, Ins: map[int][]string{}}
}

// Insert puts text before line at (len(Lines) is the end of the source).
func (p *Plan) Insert(at int, text string) { p.Ins[at] = append(p.Ins[at], text) }

// Remove deletes the lines from (included) to to (excluded).
func (p *Plan) Remove(from, to int) {
	for i := from; i < to; i++ {
		p.Del[i] = true
	}
}

// Gen gives text, written with \n, the line ending of the source.
func (p *Plan) Gen(text string) string { return strings.ReplaceAll(text, "\n", p.EOL) }

// Apply writes the lines as the plan changes them; a text that does not end with a line ending
// gets one before the next.
func (p *Plan) Apply() []byte {
	var out bytes.Buffer
	put := func(s string) {
		if out.Len() > 0 && out.Bytes()[out.Len()-1] != '\n' {
			out.WriteString(p.EOL)
		}
		out.WriteString(s)
	}
	for i := 0; i <= len(p.Lines); i++ {
		for _, t := range p.Ins[i] {
			put(t)
		}
		switch {
		case i == len(p.Lines) || p.Del[i]:
		default:
			if r, ok := p.Repl[i]; ok {
				put(r)
			} else {
				put(p.Lines[i])
			}
		}
	}
	return out.Bytes()
}

// PatchLine replaces the value of the "key = value" line raw with val, keeping indentation, the key's
// spelling, spacing, quotes, the trailing ";" comment and the line terminator. equalIndex gives the
// position of the "=" that ends the key in the text before the comment (-1: none).
func PatchLine(raw, val string, equalIndex func(left string) int) string {
	content := strings.TrimRight(raw, "\r\n")
	term := raw[len(content):]
	end := len(content)
	if semi := strings.IndexByte(content, ';'); semi >= 0 {
		end = semi
	}
	vs := equalIndex(content[:end]) + 1
	for vs < end && (content[vs] == ' ' || content[vs] == '\t') {
		vs++
	}
	ve := end
	for ve > vs && (content[ve-1] == ' ' || content[ve-1] == '\t') {
		ve--
	}
	if old := content[vs:ve]; len(old) >= 2 && old[0] == '"' && old[len(old)-1] == '"' {
		val = `"` + val + `"`
	}
	return content[:vs] + val + content[ve:] + term
}
