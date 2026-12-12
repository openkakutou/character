package character

import (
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

func TestOverlayDefInfo_MalformedOriginalReturnsError(t *testing.T) {
	_, err := OverlayDefInfo([]byte("[Info\nname = x\n"), []byte(`{}`))
	if err == nil || !strings.Contains(err.Error(), "original") {
		t.Errorf("error = %v, want one naming the original", err)
	}
}

func TestOverlayDefInfo_MalformedJSONReturnsError(t *testing.T) {
	_, err := OverlayDefInfo([]byte(overlayOriginal), []byte(`{"name":`))
	if err == nil || !strings.Contains(err.Error(), "edited") {
		t.Errorf("error = %v, want one naming the edited JSON", err)
	}
}
