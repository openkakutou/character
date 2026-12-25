package ikemen

import (
	"slices"
	"testing"
)

// The expected values are Ikemen GO's, read in src/common.go @ 54d4148a.

func TestSectionName_IsTheTextUpToTheFirstSpaceSpaceKept(t *testing.T) {
	for _, c := range []struct{ line, name, rest string }{
		{"[Info]", "info", ""},
		{"  [INFO]  ; x", "info", ""},
		{"[Info ]", "info ", ""},
		{"[Palette Keymap]", "palette ", "Keymap"},
		{"[Defaults] x]", "defaults", ""},
		{"[Info] x", "", ""},
		{"[Info", "", ""},
		{"[Info ; x]", "", ""},
		{"[]", "", ""},
		{"[", "", ""},
		{"", "", ""},
		{"name = 1", "", ""},
	} {
		name, rest := SectionName(c.line)
		if name != c.name || rest != c.rest {
			t.Errorf("SectionName(%q) = %q, %q; want %q, %q", c.line, name, rest, c.name, c.rest)
		}
	}
}

func TestReadI32_ReadsTheFirstPartOrNothing(t *testing.T) {
	for _, c := range []struct {
		value string
		n     int
		given bool
	}{
		{"0]", 0, true},
		{"12f", 12, true},
		{"abc", 0, true},
		{`"15"`, 0, true},
		{"99999999999", 2147483647, true},
		{"7, 8", 7, true},
		{"", 0, false},
		{" ,5", 0, false},
	} {
		n, given := ReadI32(c.value)
		if n != c.n || given != c.given {
			t.Errorf("ReadI32(%q) = %d, %v; want %d, %v", c.value, n, given, c.n, c.given)
		}
	}
}

func TestReadI32List_StopsAfterAPartThatHoldsASpace(t *testing.T) {
	for _, c := range []struct {
		value string
		want  []int
	}{
		{"1,2,3", []int{1, 2, 3}},
		{"1, 2, 3", []int{1, 2, 3}},
		{"1,2x,3", []int{1, 2, 3}},
		{"1,x,3", []int{1, 0, 3}},
		{"1 ,2", []int{1}},
		{"1,2 3,4", []int{1, 2}},
		{"1,,3,", []int{1, 3}},
		{`"1,2"`, []int{0, 2}},
		{"", nil},
	} {
		got := ReadI32List(c.value)
		if !slices.Equal(got, c.want) {
			t.Errorf("ReadI32List(%q) = %v; want %v", c.value, got, c.want)
		}
	}
}
