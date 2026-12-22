package cns

import (
	"math"
	"strings"
	"unicode"
)

// parseStatedefNumber reads the state number of a "[Statedef ...]" header
// line IsStatedefHeader accepted, as Ikemen GO's scanStateDef does
// (src/compiler.go:7759-7792, commit 54d4148a), on the tokens its tokenizer
// cuts (compiler.go:494-632):
//   - "const(name)" is the character's constant name: number is 0, as the
//     library does not read the constants (see StateDef.ConstantName);
//   - "+1" is Ikemen GO's special state -10, and "+N" any other N is N;
//   - "-" followed at once by a digit is a negative number, and "- 5" is 0;
//   - any other text is read by Atoi, which stops at the first non-digit:
//     "5, label" is 5 and "abc" is 0.
//
// raw is the number as written, for the forms where it is not the decimal
// of number ("const(name)", "+1", "+5", "abc", "-"), empty for a plain
// integer. start and end are where the number is written in line, so that
// an edit can replace it (end == start when nothing is written).
func parseStatedefNumber(line string) (number int, raw string, start, end int) {
	cut := line
	if i := strings.IndexByte(cut, ';'); i >= 0 {
		cut = cut[:i]
	}
	text := strings.TrimLeftFunc(cut, unicode.IsSpace)
	base := len(cut) - len(text) + len("[statedef ")
	text = strings.TrimRightFunc(text, unicode.IsSpace)
	// Like Ikemen GO's, rest still ends with the closing bracket.
	rest := text[len("[statedef "):]
	limit := len(rest) - 1 // the closing "]" is no part of a number
	r := &tokenReader{s: rest}

	tok, ts, te := r.next()
	ts, te = min(ts, limit), min(te, limit)
	switch {
	case strings.EqualFold(tok, "const"):
		r.next()
		_, _, _ = r.next()
		_, _, e := r.next()
		te = min(e, limit)
		return 0, rest[ts:te], base + ts, base + te
	case tok == "+":
		next, _, ne := r.next()
		ne = min(ne, limit)
		if next == "1" {
			return -10, rest[ts:ne], base + ts, base + ne
		}
		return atoi("+" + next), rest[ts:ne], base + ts, base + ne
	case tok == "-":
		if r.pos < len(r.s) && r.s[r.pos] >= '0' && r.s[r.pos] <= '9' {
			next, _, ne := r.next()
			ne = min(ne, limit)
			return atoi("-" + next), "", base + ts, base + ne
		}
		return 0, "-", base + ts, base + te
	case tok == "" || tok == "]":
		return 0, "", base + limit, base + limit
	case tok[0] >= '0' && tok[0] <= '9':
		return atoi(tok), "", base + ts, base + te
	}
	return 0, rest[ts:te], base + ts, base + te
}

// ConstantName returns the constant a "[Statedef const(name)]" header names,
// lower-cased, which Ikemen GO reads from the character's constants (the
// [Constants] section of its "cns" file) when it compiles the state. It
// reports false for any other number. The library does not read the
// constants: a consumer that does resolves the number from this name, and
// until then Number is 0.
func (s StateDef) ConstantName() (string, bool) {
	r := &tokenReader{s: s.NumberRaw}
	tok, _, _ := r.next()
	if !strings.EqualFold(tok, "const") {
		return "", false
	}
	r.next()
	name, _, _ := r.next()
	return strings.ToLower(name), true
}

// atoi is Ikemen GO's Atoi (src/common.go:191-225): an optional sign, then
// digits up to the first other character, clamped to the int32 range.
func atoi(s string) int {
	s = strings.TrimSpace(s)
	if s == "" {
		return 0
	}
	digits := s
	negative := s[0] == '-'
	if s[0] == '-' || s[0] == '+' {
		digits = s[1:]
	}
	limit := int64(math.MaxInt32)
	if negative {
		limit++
	}
	var n int64
	for i := 0; i < len(digits); i++ {
		if digits[i] < '0' || digits[i] > '9' {
			break
		}
		n = n*10 + int64(digits[i]-'0')
		if n > limit {
			if negative {
				return math.MinInt32
			}
			return math.MaxInt32
		}
	}
	if negative {
		n = -n
	}
	return int(n)
}

// specialSymbols ends a word token (compiler.go:11).
const specialSymbols = " !=<>()|&+-*/%,[]^:;{}#\"\t\r\n"

// tokenReader cuts the tokens of Ikemen GO's tokenizer (compiler.go:494-632)
// out of s, keeping where they are.
type tokenReader struct {
	s   string
	pos int
}

// next returns the next token and where it starts and ends in s; the token
// is empty at the end of s.
func (r *tokenReader) next() (token string, start, end int) {
	for r.pos < len(r.s) && isSpace(r.s[r.pos]) {
		r.pos++
	}
	start = r.pos
	if r.pos >= len(r.s) {
		return "", start, start
	}
	rest := r.s[r.pos:]
	n := symbolLength(rest)
	if n == 0 {
		n = numberLength(rest)
	}
	if n == 0 {
		n = strings.IndexAny(rest, specialSymbols)
		if n < 0 {
			n = len(rest)
		}
	}
	r.pos += n
	return r.s[start:r.pos], start, r.pos
}

func isSpace(c byte) bool {
	return c == ' ' || c == '\t' || c == '\r' || c == '\n' || c == '\v' || c == '\f'
}

// symbolLength is the length of the operator or bracket the tokenizer reads
// at the start of s, 0 when s starts with a word or a number.
func symbolLength(s string) int {
	if len(s) >= 2 {
		switch s[:2] {
		case ":=", "!=", ">=", "<=", "&&", "^^", "||", "**":
			return 2
		}
	}
	if strings.IndexByte("=:;!><~&^|+-*/%,()[]\"{}", s[0]) >= 0 {
		return 1
	}
	return 0
}

// numberLength is the length of the number token at the start of s: digits
// with at most one '.', and an exponent, 0 when s does not start with one.
func numberLength(s string) int {
	i, dot := 0, false
	for ; i < len(s); i++ {
		if s[i] == '.' {
			if dot {
				break
			}
			dot = true
		} else if s[i] < '0' || s[i] > '9' {
			break
		}
	}
	if i > 0 && i < len(s) && (s[i] == 'e' || s[i] == 'E') {
		j := i + 1
		for i++; i < len(s); i++ {
			if (s[i] < '0' || s[i] > '9') && (i != j || (s[i] != '-' && s[i] != '+')) {
				break
			}
		}
	}
	return i
}
