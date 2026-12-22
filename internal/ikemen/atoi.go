// Package ikemen holds readings shared by the parsers that Ikemen GO does
// the same way everywhere.
package ikemen

import (
	"math"
	"strings"
)

// Atoi is Ikemen GO's Atoi (src/common.go:191-225): an optional sign, then
// digits up to the first other character, clamped to the int32 range.
func Atoi(s string) int {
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
