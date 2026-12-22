package ikemen

import "testing"

// Worked out from Atoi (src/common.go:191-225 @ 54d4148a): an optional sign,
// digits up to the first other character, clamped to the int32 range.
func TestAtoi(t *testing.T) {
	tests := map[string]int{
		"854": 854, " 480 ": 480, "+7": 7, "-5": -5, "854.9": 854, "1e3": 1, "abc": 0, "": 0, "-": 0,
		"12abc": 12, "99999999999": 2147483647, "-99999999999": -2147483648, "-2147483648": -2147483648,
	}
	for in, want := range tests {
		if got := Atoi(in); got != want {
			t.Errorf("Atoi(%q) = %d; want %d", in, got, want)
		}
	}
}
