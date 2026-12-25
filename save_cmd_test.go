package character

import (
	"strings"
	"testing"

	"github.com/openkakutou/character/cmd"
)

func TestSerializeCmd_NoEdits_ProducesByteIdenticalOutput(t *testing.T) {
	original := []byte(`[Defaults]
command.time = 15
command.buffer.time = 1

[Command]
name = "a"
command = a
time = 1

[Statedef -1]

[State -1, HoldBack Detect]
type = VarSet
trigger1 = 1
value = 1
`)

	file, err := cmd.Parse(strings.NewReader(string(original)))
	if err != nil {
		t.Fatalf("test setup: cmd.Parse failed: %v", err)
	}

	out, err := SerializeCmd(original, file)
	if err != nil {
		t.Fatalf("SerializeCmd returned an error: %v", err)
	}

	if string(out) != string(original) {
		t.Fatalf("expected byte-identical output on no edits\n--- got ---\n%s\n--- want ---\n%s", out, original)
	}
}

func TestSerializeCmd_WithEdits_ReflectsEditedValues(t *testing.T) {
	original := []byte(`[Defaults]
command.time = 15
command.buffer.time = 1

[Command]
name = "a"
command = a
time = 1
`)

	file, err := cmd.Parse(strings.NewReader(string(original)))
	if err != nil {
		t.Fatalf("test setup: cmd.Parse failed: %v", err)
	}
	file.Commands[0].Input = "~D, DF, F, a"

	out, err := SerializeCmd(original, file)
	if err != nil {
		t.Fatalf("SerializeCmd returned an error: %v", err)
	}
	if string(out) == string(original) {
		t.Fatalf("expected output to differ from original once edited, got identical bytes")
	}

	roundTripped, err := cmd.Parse(strings.NewReader(string(out)))
	if err != nil {
		t.Fatalf("re-parsing serialized output failed: %v", err)
	}
	if roundTripped.Commands[0].Input != "~D, DF, F, a" {
		t.Fatalf("expected edited Input to survive round trip, got %q", roundTripped.Commands[0].Input)
	}
}

func TestSerializeCmd_EmptyOriginal_SerializesFreshForNewCommandFile(t *testing.T) {
	file := cmd.CommandFile{
		Commands: []cmd.Command{{Name: "QCF_a", Input: "~D, DF, F, a"}},
	}

	out, err := SerializeCmd(nil, file)
	if err != nil {
		t.Fatalf("SerializeCmd returned an error: %v", err)
	}
	if len(out) == 0 {
		t.Fatalf("expected non-empty output for a brand new command file")
	}

	roundTripped, err := cmd.Parse(strings.NewReader(string(out)))
	if err != nil {
		t.Fatalf("re-parsing serialized output failed: %v", err)
	}
	if len(roundTripped.Commands) != 1 || roundTripped.Commands[0].Name != "QCF_a" {
		t.Fatalf("expected the new command to survive round trip, got %+v", roundTripped.Commands)
	}
}

func TestSerializeCmd_WithEdits_KeepsUnrelatedComment(t *testing.T) {
	original := []byte("; my note\n[Command]\nname = \"a\"\ncommand = a\ntime = 1\n")
	file, err := cmd.Parse(strings.NewReader(string(original)))
	if err != nil {
		t.Fatalf("test setup: %v", err)
	}
	file.Commands[0].Time = 5

	out, err := SerializeCmd(original, file)
	if err != nil {
		t.Fatalf("SerializeCmd returned an error: %v", err)
	}
	want := "; my note\n[Command]\nname = \"a\"\ncommand = a\ntime = 5\n"
	if string(out) != want {
		t.Fatalf("got:\n%q\nwant:\n%q", out, want)
	}
}

func TestSerializeCmd_NoEdits_NilVsEmptyDoNotCountAsEdited(t *testing.T) {
	original := []byte("; my note\n[Command]\nname = \"a\"\ncommand = a\n")
	file, err := cmd.Parse(strings.NewReader(string(original)))
	if err != nil {
		t.Fatalf("test setup: %v", err)
	}
	file = normalizeCommandFileForJSON(file)

	out, err := SerializeCmd(original, file)
	if err != nil {
		t.Fatalf("SerializeCmd returned an error: %v", err)
	}
	if string(out) != string(original) {
		t.Fatalf("got:\n%q\nwant:\n%q", out, original)
	}
}

// An editor that knows only the numbers types a time over a written 0 and
// leaves zeroTime as it came.
func TestSerializeCmd_TimeTypedOverAWrittenZero_IsSaved(t *testing.T) {
	original := []byte("[Defaults]\ncommand.time = 0\n[Command]\nname = \"a\"\ncommand = a\ntime = 0]\nbuffer.time = 0\n")
	file, err := ParseCmd(original)
	if err != nil {
		t.Fatal(err)
	}
	file = jsonCopy(file)
	saved, err := SerializeCmd(original, file)
	if err != nil || string(saved) != string(original) {
		t.Fatalf("unchanged: %q, %v; want the original", saved, err)
	}
	file.Defaults.Time = 20
	file.Commands[0].Time = 8
	file.Commands[0].BufferTime = 2
	saved, err = SerializeCmd(original, file)
	want := "[Defaults]\ncommand.time = 20\n[Command]\nname = \"a\"\ncommand = a\ntime = 8\nbuffer.time = 2\n"
	if err != nil || string(saved) != want {
		t.Fatalf("saved %q, %v; want %q", saved, err, want)
	}
	if !file.Commands[0].ZeroTime {
		t.Error("the save changed the caller's commands")
	}
}
