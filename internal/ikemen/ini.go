package ikemen

import (
	"strings"
	"unicode"
)

// SectionName is Ikemen GO's SectionName (src/common.go:862-881 @ 54d4148a):
// the name of a section header in lower case, up to its first space, that space
// kept ("[Info ]" is "info ", which no reader asks for), and the text after the
// space. Both are empty for a line that is no header, or a broken one: it does
// not end with "]" once its comment is cut.
func SectionName(line string) (name, rest string) {
	line, _, _ = strings.Cut(line, ";")
	line = strings.TrimSpace(line)
	if !strings.HasPrefix(line, "[") || !strings.HasSuffix(line, "]") {
		return "", ""
	}
	inner, _, _ := strings.Cut(line[1:], "]")
	space := strings.IndexByte(inner, ' ')
	if space < 0 {
		return strings.ToLower(inner), ""
	}
	return strings.ToLower(inner[:space+1]), inner[space+1:]
}

// ReadI32 reads the one integer of a value as Ikemen GO's ReadI32 does
// (src/common.go:1102-1116): the first part of a comma-separated list, through
// Atoi. given is false when that part is empty, and the field then keeps its
// default. The value is the text of the line, quotes included.
func ReadI32(value string) (n int, given bool) {
	first, _, _ := strings.Cut(value, ",")
	if strings.TrimSpace(first) == "" {
		return 0, false
	}
	return Atoi(first), true
}

// ReadI32List is Ikemen GO's readI32CsvForStage (src/common.go:1211-1223): the
// integers of a comma-separated list, empty parts left out, up to and including
// the first part with a space inside or after it: "1, 2 ,3" is 1 and 2.
func ReadI32List(value string) []int {
	var list []int
	for _, part := range strings.Split(value, ",") {
		part = strings.TrimLeftFunc(part, unicode.IsSpace)
		if part != "" {
			list = append(list, Atoi(part))
		}
		if strings.IndexFunc(part, unicode.IsSpace) >= 0 {
			break
		}
	}
	return list
}
