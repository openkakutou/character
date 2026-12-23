package character

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/openkakutou/character/air"
	"github.com/openkakutou/character/cmd"
	"github.com/openkakutou/character/cns"
	"github.com/openkakutou/character/def"
)

// The editor holds the model as JSON, which is UTF-8 only: every byte of a
// Shift-JIS name arrives as U+FFFD. A save must still write the original
// bytes back for the names that were not edited (backlog item 108).

func throughJSON[T any](t *testing.T, model T) T {
	t.Helper()
	raw, err := json.Marshal(model)
	if err != nil {
		t.Fatalf("test setup: marshal: %v", err)
	}
	var out T
	if err := json.Unmarshal(raw, &out); err != nil {
		t.Fatalf("test setup: unmarshal: %v", err)
	}
	return out
}

func TestSerializeCmd_ModelThroughJSON_KeepsShiftJISNamesOfOtherCommands(t *testing.T) {
	// Three commands, two of them with the same name, and every name is two
	// bytes that are invalid UTF-8 and read as the same text after JSON.
	original := "\xEF\xBB\xBF[Defaults]\r\ncommand.time = 15\r\n\r\n" +
		"[Command]\r\nname = \"\x82\xA0\"\r\ncommand = a\r\ntime = 1\r\n\r\n" +
		"[Command]\r\nname = \"\x82\xA2\"\r\ncommand = b\r\ntime = 1\r\n\r\n" +
		"[Command]\r\nname = \"\x82\xA0\"\r\ncommand = c\r\ntime = 1 ; keep\r\n\r\n" +
		"[Statedef -1]\r\n\r\n[State -1, x]\r\ntype = VarSet\r\ntrigger1 = 1\r\nvalue = 1"

	parsed, err := cmd.Parse(strings.NewReader(original[3:]))
	if err != nil {
		t.Fatalf("test setup: cmd.Parse: %v", err)
	}
	file := throughJSON(t, parsed)
	if file.Commands[1].Name != "\uFFFD\uFFFD" {
		t.Fatalf("test setup: the JSON model should hold U+FFFD, got %q", file.Commands[1].Name)
	}
	file.Commands[1].Time = 2

	out, err := SerializeCmd([]byte(original), file)
	if err != nil {
		t.Fatalf("SerializeCmd returned an error: %v", err)
	}

	want := strings.Replace(original, "command = b\r\ntime = 1", "command = b\r\ntime = 2", 1)
	if string(out) != want {
		t.Fatalf("saved text differs from the original by more than the edited line\n--- got ---\n%q\n--- want ---\n%q", out, want)
	}
}

func TestSerializeCmd_ModelThroughJSON_RenamingOneCommandKeepsItsHomonyms(t *testing.T) {
	original := "[Command]\nname = \"\x82\xA0\"\ncommand = a\n\n" +
		"[Command]\nname = \"\x82\xA2\"\ncommand = b\n\n" +
		"[Command]\nname = \"\x82\xA0\"\ncommand = c\n"

	parsed, err := cmd.Parse(strings.NewReader(original))
	if err != nil {
		t.Fatalf("test setup: cmd.Parse: %v", err)
	}
	file := throughJSON(t, parsed)
	file.Commands[1].Name = "renamed"

	out, err := SerializeCmd([]byte(original), file)
	if err != nil {
		t.Fatalf("SerializeCmd returned an error: %v", err)
	}

	want := strings.Replace(original, "name = \"\x82\xA2\"", "name = \"renamed\"", 1)
	if string(out) != want {
		t.Fatalf("got %q, want %q", out, want)
	}
}

func TestSerializeCmd_ModelThroughJSON_DeletingACommandKeepsTheOthersBytes(t *testing.T) {
	original := "[Command]\nname = \"\x82\xA0\"\ncommand = a\n\n" +
		"[Command]\nname = \"\x82\xA2\"\ncommand = b\n\n" +
		"[Command]\nname = \"\x82\xA0\"\ncommand = c\n"

	parsed, err := cmd.Parse(strings.NewReader(original))
	if err != nil {
		t.Fatalf("test setup: cmd.Parse: %v", err)
	}
	file := throughJSON(t, parsed)
	file.Commands = append(file.Commands[:1], file.Commands[2:]...)

	out, err := SerializeCmd([]byte(original), file)
	if err != nil {
		t.Fatalf("SerializeCmd returned an error: %v", err)
	}

	want := "[Command]\nname = \"\x82\xA0\"\ncommand = a\n\n[Command]\nname = \"\x82\xA0\"\ncommand = c\n"
	if string(out) != want {
		t.Fatalf("got %q, want %q", out, want)
	}
}

func TestSerializeDef_ModelThroughJSON_KeepsShiftJISName(t *testing.T) {
	original := "[Info]\nname = \"\x83\x41\x83\x42\"\nauthor = \"Someone\"\n\n[Files]\ncns = a.cns\n"

	parsed, err := def.Parse(strings.NewReader(original))
	if err != nil {
		t.Fatalf("test setup: def.Parse: %v", err)
	}
	info := throughJSON(t, parsed)
	info.Author = "Other"

	out, err := SerializeDef([]byte(original), info)
	if err != nil {
		t.Fatalf("SerializeDef returned an error: %v", err)
	}

	want := strings.Replace(original, "\"Someone\"", "\"Other\"", 1)
	if string(out) != want {
		t.Fatalf("got %q, want %q", out, want)
	}
}

func TestSerializeCns_ModelThroughJSON_KeepsShiftJISParameter(t *testing.T) {
	original := "[Statedef 0]\n\n[State 0, a]\ntype = Explod\ntrigger1 = 1\ntext = \"\x82\xA0\"\n\n" +
		"[State 0, b]\ntype = VarSet\ntrigger1 = 1\nvalue = 1\n"

	parsed, err := cns.Parse(strings.NewReader(original))
	if err != nil {
		t.Fatalf("test setup: cns.Parse: %v", err)
	}
	states := throughJSON(t, parsed)
	states[0].Controllers[1].Parameters["value"] = "2"

	out, err := SerializeCns([]byte(original), states)
	if err != nil {
		t.Fatalf("SerializeCns returned an error: %v", err)
	}

	want := strings.Replace(original, "value = 1", "value = 2", 1)
	if string(out) != want {
		t.Fatalf("got %q, want %q", out, want)
	}
}

func TestSerializeCmd_NameThatCannotBeWrittenBack_ErrorsNamingTheField(t *testing.T) {
	original := "[Command]\nname = \"a\"\ncommand = a\n\n[Command]\nname = \"b\"\ncommand = b\n"

	parsed, err := cmd.Parse(strings.NewReader(original))
	if err != nil {
		t.Fatalf("test setup: cmd.Parse: %v", err)
	}
	parsed.Commands[1].Name = "two\nlines"

	_, err = SerializeCmd([]byte(original), parsed)
	if err == nil {
		t.Fatal("SerializeCmd should refuse a name that does not read back")
	}
	if !strings.Contains(err.Error(), "commands[1].name") {
		t.Fatalf("the error should name the field commands[1].name, got: %v", err)
	}
}

func TestSerializeAir_BoxEditedOnAFrameThatInheritsTheDefault_KeepsTheDefaultForTheOthers(t *testing.T) {
	original := "[Begin Action 0]\r\n; keep me\r\nClsn2Default: 1\r\n Clsn2[0] = -10,-80,10,0\r\n" +
		"0,0, 0,0, 5\r\n0,1, 0,0, 5 ; mid\r\n0,2, 0,0, 5\r\n\r\n" +
		"[Begin Action 1]\r\n1,0, 0,0, 5"

	anims, err := air.Parse(strings.NewReader(original))
	if err != nil {
		t.Fatalf("test setup: air.Parse: %v", err)
	}
	anims[0].Frames[1].Clsn2 = []air.ClsnBox{{Left: -10, Top: -80, Right: 10, Bottom: 0}, {Left: -5, Top: -50, Right: 5, Bottom: 0}}

	out, err := SerializeAir([]byte(original), anims)
	if err != nil {
		t.Fatalf("SerializeAir returned an error: %v", err)
	}

	want := "[Begin Action 0]\r\n; keep me\r\nClsn2Default: 1\r\n Clsn2[0] = -10,-80,10,0\r\n" +
		"0,0, 0,0, 5\r\n" +
		"Clsn2: 2\r\n Clsn2[0] = -10,-80,10,0\r\n Clsn2[1] = -5,-50,5,0\r\n" +
		"0,1, 0,0, 5 ; mid\r\n0,2, 0,0, 5\r\n\r\n" +
		"[Begin Action 1]\r\n1,0, 0,0, 5"
	if string(out) != want {
		t.Fatalf("got %q\nwant %q", out, want)
	}
}

func TestSerializeAir_FrameWithoutOwnBoxesAfterAnEditedOne_StaysWithoutBlocks(t *testing.T) {
	original := "[Begin Action 0]\nClsn2Default: 1\n Clsn2[0] = -10,-80,10,0\n0,0, 0,0, 5\n0,1, 0,0, 5\n"

	anims, err := air.Parse(strings.NewReader(original))
	if err != nil {
		t.Fatalf("test setup: air.Parse: %v", err)
	}
	anims[0].Frames[0].Clsn2 = nil

	out, err := SerializeAir([]byte(original), anims)
	if err != nil {
		t.Fatalf("SerializeAir returned an error: %v", err)
	}

	want := "[Begin Action 0]\nClsn2Default: 1\n Clsn2[0] = -10,-80,10,0\nClsn2: 0\n0,0, 0,0, 5\n0,1, 0,0, 5\n"
	if string(out) != want {
		t.Fatalf("got %q\nwant %q", out, want)
	}
}

func TestSerializeDef_ModelThroughJSON_EditingAShiftJISNameKeepsItsUntouchedBytes(t *testing.T) {
	original := "[Info]\nname = \"\x83\x41\x83\x42 v1\"\nauthor = \"Someone\"\n"
	cases := []struct{ name, edit, wantName string }{
		{"text added at the end", "\uFFFDA\uFFFDB v12", "\x83A\x83B v12"},
		{"text added at the start", "new \uFFFDA\uFFFDB v1", "new \x83A\x83B v1"},
		{"text changed in the middle", "\uFFFDA\uFFFDB-v1", "\x83A\x83B-v1"},
		{"text removed at the end", "\uFFFDA\uFFFDB", "\x83A\x83B"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			parsed, err := def.Parse(strings.NewReader(original))
			if err != nil {
				t.Fatalf("test setup: def.Parse: %v", err)
			}
			info := throughJSON(t, parsed)
			info.Name = c.edit

			out, err := SerializeDef([]byte(original), info)
			if err != nil {
				t.Fatalf("SerializeDef returned an error: %v", err)
			}

			want := "[Info]\nname = \"" + c.wantName + "\"\nauthor = \"Someone\"\n"
			if string(out) != want {
				t.Fatalf("got %q, want %q", out, want)
			}
		})
	}
}
