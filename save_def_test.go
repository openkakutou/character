package character

import (
	"bytes"
	"strings"
	"testing"

	"github.com/openkakutou/character/def"
)

func TestSerializeDef_NoEdits_ProducesByteIdenticalOutput(t *testing.T) {
	original := []byte(`[Info]
name = Test Character
author = Test Author

[Files]
sprite = test.sff
anim = test.air
cns = test.cns
`)

	info, err := def.Parse(strings.NewReader(string(original)))
	if err != nil {
		t.Fatalf("test setup: def.Parse failed: %v", err)
	}

	out, err := SerializeDef(original, info)
	if err != nil {
		t.Fatalf("SerializeDef returned an error: %v", err)
	}

	if string(out) != string(original) {
		t.Fatalf("expected byte-identical output on no edits\n--- got ---\n%s\n--- want ---\n%s", out, original)
	}
}

func TestSerializeDef_WithEdits_ReflectsEditedValues(t *testing.T) {
	original := []byte(`[Info]
name = Test Character
author = Test Author

[Files]
sprite = test.sff
anim = test.air
cns = test.cns
`)

	info, err := def.Parse(strings.NewReader(string(original)))
	if err != nil {
		t.Fatalf("test setup: def.Parse failed: %v", err)
	}
	info.Name = "Renamed Character"

	out, err := SerializeDef(original, info)
	if err != nil {
		t.Fatalf("SerializeDef returned an error: %v", err)
	}

	if string(out) == string(original) {
		t.Fatalf("expected output to differ from original once edited, got identical bytes")
	}

	roundTripped, err := def.Parse(strings.NewReader(string(out)))
	if err != nil {
		t.Fatalf("re-parsing serialized output failed: %v", err)
	}
	if roundTripped.Name != "Renamed Character" {
		t.Fatalf("expected edited Name to survive round trip, got %q", roundTripped.Name)
	}
	if roundTripped.Author != "Test Author" {
		t.Fatalf("expected untouched Author to survive round trip, got %q", roundTripped.Author)
	}
}

func TestSerializeDef_EmptyOriginal_SerializesFreshForNewCharacter(t *testing.T) {
	info := def.CharacterInfo{
		Name:          "Brand New Character",
		Author:        "New Author",
		SpriteFile:    "new.sff",
		AnimationFile: "new.air",
		ConstantsFile: "new.cns",
	}

	out, err := SerializeDef(nil, info)
	if err != nil {
		t.Fatalf("SerializeDef returned an error: %v", err)
	}
	if len(out) == 0 {
		t.Fatalf("expected non-empty output for a brand new character")
	}

	roundTripped, err := def.Parse(strings.NewReader(string(out)))
	if err != nil {
		t.Fatalf("re-parsing serialized output failed: %v", err)
	}
	if roundTripped.Name != info.Name {
		t.Fatalf("expected Name %q, got %q", info.Name, roundTripped.Name)
	}
}

func TestSerializeDef_OriginalWithABrokenHeader_KeepsItAndWritesTheEdit(t *testing.T) {
	original := "[Info\nname = Test\n"

	same, err := SerializeDef([]byte(original), def.CharacterInfo{})
	if err != nil || string(same) != original {
		t.Fatalf("unchanged: %q, %v; want the original", same, err)
	}
	edited, err := SerializeDef([]byte(original), def.CharacterInfo{Name: "New"})
	if err != nil || string(edited) != original+"\n[Info]\nname = \"New\"\n" {
		t.Fatalf("edited: %q, %v", edited, err)
	}
}

// An empty list or map is what a JSON round trip makes of an absent one.
func TestSerializeDef_NamesAndPalettes_SurviveJSON(t *testing.T) {
	original := []byte("[Info]\nname = \"A\"\ndisplayname = \"B\"\npal.defaults = 1, 2x ; p\n[Palette Keymap]\na = 0]\n[Files]\n")
	doc, err := def.ParseDocument(bytes.NewReader(original))
	if err != nil {
		t.Fatal(err)
	}
	info := jsonCopy(doc.Info)
	saved, err := SerializeDef(original, info)
	if err != nil || !bytes.Equal(saved, original) {
		t.Fatalf("unchanged: %q, %v; want the original", saved, err)
	}
	info.DisplayName = ""
	info.PalDefaults = []int{}
	info.PalKeymap = map[string]int{}
	saved, err = SerializeDef(original, info)
	if err != nil || string(saved) != "[Info]\nname = \"A\"\n[Palette Keymap]\n[Files]\n" {
		t.Fatalf("cleared: %q, %v", saved, err)
	}
	info.PalKeymap = map[string]int{"start": 1}
	_, err = SerializeDef(original, info)
	if err == nil || !strings.Contains(err.Error(), "palKeymap") {
		t.Fatalf("a key that is no button: err = %v; want one that names palKeymap", err)
	}
}

// TestSerializeDef_NoEdits_NilVsEmptySlicesDoNotCountAsEdited verifies that
// a caller round-tripping the baseline through JSON — where an absent/empty
// list becomes a non-nil empty slice instead of staying nil — is still
// treated as "no edits", matching how LoadBytes already normalizes its own
// JSON contract (see normalizeForJSON).
func TestSerializeDef_NoEdits_NilVsEmptySlicesDoNotCountAsEdited(t *testing.T) {
	original := []byte(`[Info]
name = Test Character

[Files]
sprite = test.sff
`)

	info, err := def.Parse(strings.NewReader(string(original)))
	if err != nil {
		t.Fatalf("test setup: def.Parse failed: %v", err)
	}
	// info.StateFiles/Palettes are nil here (nothing in the source);
	// simulate what a JSON round trip through a JS caller would produce.
	info.StateFiles = []string{}
	info.Palettes = []string{}

	out, err := SerializeDef(original, info)
	if err != nil {
		t.Fatalf("SerializeDef returned an error: %v", err)
	}
	if string(out) != string(original) {
		t.Fatalf("expected byte-identical output when only nil-vs-empty-slice differs\n--- got ---\n%s\n--- want ---\n%s", out, original)
	}
}

func TestSerializeDef_WithEdits_KeepsUnrelatedComment(t *testing.T) {
	original := []byte("; my note\n[Info]\nname = Test\nauthor = Me\n")
	info, err := def.Parse(strings.NewReader(string(original)))
	if err != nil {
		t.Fatalf("test setup: %v", err)
	}
	info.Author = "You"

	out, err := SerializeDef(original, info)
	if err != nil {
		t.Fatalf("SerializeDef returned an error: %v", err)
	}
	want := "; my note\n[Info]\nname = Test\nauthor = You\n"
	if string(out) != want {
		t.Fatalf("got:\n%q\nwant:\n%q", out, want)
	}
}

func TestSerializeDef_LocalcoordSentBackChanged_LeavesTheLineAsWritten(t *testing.T) {
	original := []byte("[Info]\nname = \"a\"\nlocalcoord = 854, 480 ; hd\n")
	info, err := def.Parse(bytes.NewReader(original))
	if err != nil {
		t.Fatal(err)
	}
	if info.LocalCoordWidth != 854 || info.LocalCoordHeight != 480 {
		t.Fatalf("parsed localcoord = %dx%d; want 854x480", info.LocalCoordWidth, info.LocalCoordHeight)
	}
	info.LocalCoordWidth, info.LocalCoordHeight = 0, 0 // an editor that does not know the field
	got, err := SerializeDef(original, info)
	if err != nil || !bytes.Equal(got, original) {
		t.Errorf("SerializeDef = %q, %v; want the original bytes", got, err)
	}
}
