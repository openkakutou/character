package character

import (
	"maps"
	"reflect"
	"strings"
	"testing"
)

const overlayOriginal = `[Info]
name = Kept Name
author = Kept Author

[Files]
sprite = kept.sff
anim = kept.air
cns = kept.cns
stcommon = common1.cns
st = a.cns
st1 = b.cns
`

func TestOverlayDefInfo_ReplacesPresentKeys(t *testing.T) {
	info, err := OverlayDefInfo([]byte(overlayOriginal), []byte(`{"name":"New Name","spriteFile":"new.sff"}`))
	if err != nil {
		t.Fatalf("OverlayDefInfo returned an error: %v", err)
	}
	if info.Name != "New Name" || info.SpriteFile != "new.sff" {
		t.Errorf("present keys not replaced: name=%q spriteFile=%q", info.Name, info.SpriteFile)
	}
}

func TestOverlayDefInfo_KeepsAbsentKeys(t *testing.T) {
	info, err := OverlayDefInfo([]byte(overlayOriginal), []byte(`{"name":"New Name"}`))
	if err != nil {
		t.Fatalf("OverlayDefInfo returned an error: %v", err)
	}
	if info.Author != "Kept Author" || info.AnimationFile != "kept.air" || info.StateCommonFile != "common1.cns" {
		t.Errorf("absent keys not kept: author=%q anim=%q stcommon=%q", info.Author, info.AnimationFile, info.StateCommonFile)
	}
	if want := []string{"a.cns", "b.cns"}; !reflect.DeepEqual(info.StateFiles, want) {
		t.Errorf("absent stateFiles = %v, want %v", info.StateFiles, want)
	}
}

func TestOverlayDefInfo_ExplicitEmptyClears(t *testing.T) {
	info, err := OverlayDefInfo([]byte(overlayOriginal), []byte(`{"author":"","stateFiles":[]}`))
	if err != nil {
		t.Fatalf("OverlayDefInfo returned an error: %v", err)
	}
	if info.Author != "" {
		t.Errorf("explicit empty author = %q, want cleared", info.Author)
	}
	if len(info.StateFiles) != 0 {
		t.Errorf("explicit empty stateFiles = %v, want cleared", info.StateFiles)
	}
	if info.Name != "Kept Name" {
		t.Errorf("name = %q, want kept", info.Name)
	}
}

func TestOverlayDefInfo_EmptyOriginalStartsFromZeroValue(t *testing.T) {
	info, err := OverlayDefInfo(nil, []byte(`{"name":"Only"}`))
	if err != nil {
		t.Fatalf("OverlayDefInfo returned an error: %v", err)
	}
	if info.Name != "Only" || info.Author != "" || info.SpriteFile != "" {
		t.Errorf("info = %+v, want only name set", info)
	}
}

func TestOverlayDefInfo_PaletteKeymap_IsKeptWhenAbsentAndReplacedWhenSent(t *testing.T) {
	original := []byte("[Palette Keymap]\na = 2\nb = 3\n")
	for _, c := range []struct {
		edited string
		want   map[string]int
	}{
		{`{}`, map[string]int{"a": 2, "b": 3}},
		{`{"palKeymap":{"a":5}}`, map[string]int{"a": 5}},
		{`{"palKeymap":{}}`, map[string]int{}},
	} {
		info, err := OverlayDefInfo(original, []byte(c.edited))
		if err != nil {
			t.Fatal(err)
		}
		if !maps.Equal(info.PalKeymap, c.want) {
			t.Errorf("%s: keymap %v; want %v", c.edited, info.PalKeymap, c.want)
		}
	}
}

func TestOverlayDefInfo_MalformedJSONReturnsError(t *testing.T) {
	_, err := OverlayDefInfo([]byte(overlayOriginal), []byte(`{"name":`))
	if err == nil || !strings.Contains(err.Error(), "edited") {
		t.Errorf("error = %v, want one naming the edited JSON", err)
	}
}
