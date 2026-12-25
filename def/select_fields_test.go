package def

import (
	"maps"
	"reflect"
	"slices"
	"strings"
	"testing"
)

func parsed(t *testing.T, src string) CharacterInfo {
	t.Helper()
	info, err := Parse(strings.NewReader(src))
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	return info
}

// SectionName and ReadIniSection (common.go:862-881, 1040-1090 @ 54d4148a): a
// line that starts with "[" ends the section before it, and one with no name is
// skipped with its lines.
func TestParse_BrokenSectionHeader_IsSkippedWithItsLines(t *testing.T) {
	for _, broken := range []string{"[State -1", "[Files", "[Info] x", "["} {
		info := parsed(t, "[Info]\nname = \"A\"\n"+broken+"\nauthor = \"lost\"\nsprite = lost.sff\n[Files]\nsprite = a.sff\n")
		if info.Name != "A" || info.Author != "" || info.SpriteFile != "a.sff" {
			t.Errorf("%q: name %q, author %q, sprite %q; want A, none, a.sff", broken, info.Name, info.Author, info.SpriteFile)
		}
	}
}

func TestParse_SectionNameIsTheTextUpToItsFirstBracketOrSpace(t *testing.T) {
	for _, c := range []struct{ header, name string }{
		{"[Info] x]", "A"},
		{"[INFO] ; c", "A"},
		{"[Info ]", ""}, // "info " is no section Ikemen GO reads
		{"[ Info]", ""},
	} {
		info := parsed(t, c.header+"\nname = \"A\"\n")
		if info.Name != c.name {
			t.Errorf("%q: name %q; want %q", c.header, info.Name, c.name)
		}
	}
}

func TestSerializeEdited_BrokenSectionHeader_StaysAndItsLinesAreNotEdited(t *testing.T) {
	src := "[Info]\nname = \"A\"\n[State -1\nname = \"lost\"\nauthor = \"lost\"\n[Files]\nsprite = a.sff\n"
	assertEdited(t, src, src, func(*CharacterInfo) {})
	want := "[Info]\nname = \"B\"\nauthor = \"me\"\n[State -1\nname = \"lost\"\nauthor = \"lost\"\n[Files]\nsprite = a.sff\n"
	assertEdited(t, src, want, func(i *CharacterInfo) { i.Name, i.Author = "B", "me" })
}

func TestParse_NamesOfTheSelectScreenAndTheLifebar(t *testing.T) {
	info := parsed(t, "[Info]\nname = \"Phoenix\"\nDisplayName = \"Dark Phoenix\" ; shown\ndisplayname = \"later\"\nlifebarname = \"DP\"\n")
	if info.DisplayName != "Dark Phoenix" || info.LifebarName != "DP" {
		t.Errorf("displayname %q, lifebarname %q", info.DisplayName, info.LifebarName)
	}
}

// getText takes quotes off only around the whole value, and the comment is cut
// before it (common.go:1076, 1305-1316).
func TestParse_SemicolonInAQuotedAuthor_CutsItAsIkemenGO(t *testing.T) {
	info := parsed(t, "[Info]\nauthor = \"Mouser  ;Edited by The Raven Effect\"\nAuthor Sprite = \"Warner\"\n")
	if info.Author != `"Mouser` {
		t.Errorf("author = %q; want %q", info.Author, `"Mouser`)
	}
}

func TestParse_PalDefaultsAreReadAsIkemenGO(t *testing.T) {
	for _, c := range []struct {
		value string
		want  []int
	}{
		{"1,2,3", []int{1, 2, 3}},
		{"1, 2,3 ; c", []int{1, 2, 3}},
		{"1,2,3x", []int{1, 2, 3}},
		{"1,x,0", []int{1, 0, 0}},
		{"1 ,2,3", []int{1}},
		{"", nil},
	} {
		info := parsed(t, "[Info]\npal.defaults = "+c.value+"\npal.defaults = 9\n")
		if !slices.Equal(info.PalDefaults, c.want) {
			t.Errorf("pal.defaults = %q reads %v; want %v", c.value, info.PalDefaults, c.want)
		}
	}
}

func TestParse_PaletteKeymapHoldsTheKeysWritten(t *testing.T) {
	info := parsed(t, "[Palette Other]\na = 9\n[palette keymap]\nA = 2\nb = 0\nc =\nx = 3f\ny = zz\nz2 = -1\nq = 4\na = 8\n[Palette Keymap]\nz = 7\n")
	want := map[string]int{"a": 2, "b": 0, "x": 3, "y": 0, "z2": -1}
	if !maps.Equal(info.PalKeymap, want) {
		t.Errorf("keymap = %v; want %v", info.PalKeymap, want)
	}
}

func TestParse_LocalcoordInQuotes_IsReadWithThem(t *testing.T) {
	info := parsed(t, "[Info]\nlocalcoord = \"640,480\"\n")
	if info.LocalCoordWidth != 0 || info.LocalCoordHeight != 480 {
		t.Errorf("localcoord = %dx%d; want 0x480, Ikemen GO's Atoi stops at the quote", info.LocalCoordWidth, info.LocalCoordHeight)
	}
}

func TestSerializeEdited_NamesAndPalettes_PatchOnlyTheirLines(t *testing.T) {
	src := "[Info]\r\nname = \"A\"\r\ndisplayname = \"B\" ; shown\r\npal.defaults = \"1\",2 ; pal\r\n\r\n[Palette Keymap]\r\na = 5x ; a\r\nb = 2\r\nb = 3\r\n\r\n[Files]\r\nsprite = a.sff\r\n"
	assertEdited(t, src, src, func(*CharacterInfo) {})
	want := "[Info]\r\nname = \"A\"\r\ndisplayname = \"C\" ; shown\r\npal.defaults = 4,1 ; pal\r\nlifebarname = \"L\"\r\n\r\n[Palette Keymap]\r\na = 6 ; a\r\nx = 0\r\n\r\n[Files]\r\nsprite = a.sff\r\n"
	assertEdited(t, src, want, func(i *CharacterInfo) {
		i.DisplayName, i.LifebarName = "C", "L"
		i.PalDefaults = []int{4, 1}
		i.PalKeymap = map[string]int{"a": 6, "x": 0}
	})
}

func TestSerializeEdited_NoPaletteSection_AddsIt(t *testing.T) {
	src := "[Info]\nname = \"A\"\n"
	want := "[Info]\nname = \"A\"\npal.defaults = 2,3\n\n[Palette Keymap]\na = 1\nz2 = 12\n"
	assertEdited(t, src, want, func(i *CharacterInfo) {
		i.PalDefaults = []int{2, 3}
		i.PalKeymap = map[string]int{"z2": 12, "a": 1}
	})
}

func TestSerialize_NamesAndPalettes_ReadBack(t *testing.T) {
	info := parsed(t, "")
	info.Name, info.DisplayName, info.LifebarName = "A", "B", "C"
	info.PalDefaults = []int{3, 1}
	info.PalKeymap = map[string]int{"a": 2, "z2": 0}
	var out strings.Builder
	if err := Serialize(&out, info); err != nil {
		t.Fatal(err)
	}
	got := parsed(t, out.String())
	if !reflect.DeepEqual(got, info) {
		t.Errorf("%q reads %+v; want %+v", out.String(), got, info)
	}
}
