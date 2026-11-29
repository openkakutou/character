package character

import (
	"bytes"
	"strings"
	"testing"

	"github.com/openkakutou/character/air"
)

func TestSerializeAir_NoEdits_ProducesByteIdenticalOutput(t *testing.T) {
	original := []byte(`[Begin Action 200]
0,0, 0,0, 5
0,1, 10,10, 5
`)

	animations, err := air.Parse(strings.NewReader(string(original)))
	if err != nil {
		t.Fatalf("test setup: air.Parse failed: %v", err)
	}

	out, err := SerializeAir(original, animations)
	if err != nil {
		t.Fatalf("SerializeAir returned an error: %v", err)
	}

	if string(out) != string(original) {
		t.Fatalf("expected byte-identical output on no edits\n--- got ---\n%s\n--- want ---\n%s", out, original)
	}
}

func TestSerializeAir_WithEdits_ReflectsEditedValues(t *testing.T) {
	original := []byte(`[Begin Action 200]
0,0, 0,0, 5
0,1, 10,10, 5
`)

	animations, err := air.Parse(strings.NewReader(string(original)))
	if err != nil {
		t.Fatalf("test setup: air.Parse failed: %v", err)
	}
	animations[0].Frames[0].Time = 99

	out, err := SerializeAir(original, animations)
	if err != nil {
		t.Fatalf("SerializeAir returned an error: %v", err)
	}
	if string(out) == string(original) {
		t.Fatalf("expected output to differ from original once edited, got identical bytes")
	}

	roundTripped, err := air.Parse(strings.NewReader(string(out)))
	if err != nil {
		t.Fatalf("re-parsing serialized output failed: %v", err)
	}
	if roundTripped[0].Frames[0].Time != 99 {
		t.Fatalf("expected edited Time to survive round trip, got %d", roundTripped[0].Frames[0].Time)
	}
}

func TestSerializeAir_EmptyOriginal_SerializesFreshForNewAnimations(t *testing.T) {
	animations := []air.Animation{
		{Number: 0, Frames: []air.Frame{{Group: 0, Image: 0, Time: 3}}},
	}

	out, err := SerializeAir(nil, animations)
	if err != nil {
		t.Fatalf("SerializeAir returned an error: %v", err)
	}
	if len(out) == 0 {
		t.Fatalf("expected non-empty output for brand new animations")
	}

	roundTripped, err := air.Parse(strings.NewReader(string(out)))
	if err != nil {
		t.Fatalf("re-parsing serialized output failed: %v", err)
	}
	if len(roundTripped) != 1 || roundTripped[0].Number != 0 {
		t.Fatalf("expected the new animation to survive round trip, got %+v", roundTripped)
	}
}

func TestSerializeAir_OriginalWithVeryLongLine_KeepsItByteExact(t *testing.T) {
	original := append([]byte("[Begin Action 0]\n; "), bytes.Repeat([]byte("x"), 70000)...)
	original = append(original, []byte("\n0,0, 0,0, 5\n")...)
	doc, err := air.ParseDocument(bytes.NewReader(original))
	if err != nil {
		t.Fatalf("ParseDocument: %v", err)
	}

	out, err := SerializeAir(original, doc.Animations)
	if err != nil {
		t.Fatalf("a line over 64 KiB must not fail the save, got: %v", err)
	}
	if !bytes.Equal(out, original) {
		t.Errorf("unmodified save must be byte exact")
	}
}

func TestSerializeAir_WithEdits_KeepsUnrelatedComment(t *testing.T) {
	original := []byte("; my note\n[Begin Action 200]\n0,0, 0,0, 5\n0,1, 10,10, 5\n")
	animations, err := air.Parse(strings.NewReader(string(original)))
	if err != nil {
		t.Fatalf("test setup: %v", err)
	}
	animations[0].Frames[1].Time = 7

	out, err := SerializeAir(original, animations)
	if err != nil {
		t.Fatalf("SerializeAir returned an error: %v", err)
	}
	want := "; my note\n[Begin Action 200]\n0,0, 0,0, 5\n0,1, 10,10, 7\n"
	if string(out) != want {
		t.Fatalf("got:\n%q\nwant:\n%q", out, want)
	}
}

func TestSerializeAir_NoEdits_NilVsEmptySlicesDoNotCountAsEdited(t *testing.T) {
	original := []byte("; note\n[Begin Action 200]\n0,0, 0,0, 5\n")
	animations, err := air.Parse(strings.NewReader(string(original)))
	if err != nil {
		t.Fatalf("test setup: %v", err)
	}
	animations[0].Frames[0].Clsn1 = []air.ClsnBox{}
	animations[0].Frames[0].Clsn2 = []air.ClsnBox{}

	out, err := SerializeAir(original, animations)
	if err != nil {
		t.Fatalf("SerializeAir returned an error: %v", err)
	}
	if string(out) != string(original) {
		t.Fatalf("got:\n%q\nwant:\n%q", out, original)
	}
}
