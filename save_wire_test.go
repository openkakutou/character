package character

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/openkakutou/character/air"
	"github.com/openkakutou/character/cmd"
	"github.com/openkakutou/character/cns"
	"github.com/openkakutou/character/def"
	"github.com/openkakutou/character/zss"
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

func TestSerializeZss_ModelThroughJSON_KeepsShiftJISBodyOfOtherBlocks(t *testing.T) {
	original := "[Statedef 200; type: S; ctrl: 0;]\nif AnimElem = 1 {\n\tmapAdd{map:\"\x82\xA0\";value:1}\n}\n\n" +
		"[Function Eff()]\nhelper{id: 1;}\n"
	parsed, err := zss.Parse(strings.NewReader(original))
	if err != nil {
		t.Fatalf("test setup: zss.Parse: %v", err)
	}
	script := throughJSON(t, parsed)
	if !strings.Contains(script.Blocks[0].Body, "\uFFFD") {
		t.Fatalf("test setup: the JSON model should hold U+FFFD, got %q", script.Blocks[0].Body)
	}
	script.Blocks[1].Body = strings.Replace(script.Blocks[1].Body, "id: 1", "id: 2", 1)

	out, err := SerializeZss([]byte(original), script)
	if err != nil {
		t.Fatalf("SerializeZss returned an error: %v", err)
	}
	want := strings.Replace(original, "id: 1", "id: 2", 1)
	if string(out) != want {
		t.Fatalf("got %q, want %q", out, want)
	}
}

func TestSerializeZss_EditThatTheTextDoesNotGiveBack_ErrorsNamingTheField(t *testing.T) {
	original := []byte("[Statedef 200; type: S; ctrl: 0;]\nif AnimElem = 1 {\n}\n")
	script, err := zss.Parse(strings.NewReader(string(original)))
	if err != nil {
		t.Fatalf("test setup: zss.Parse: %v", err)
	}
	// a body that holds a block header reads back as two blocks
	script.Blocks[0].Body += "[Function Extra()]\n"
	_, err = SerializeZss(original, script)
	if err == nil || !strings.Contains(err.Error(), "blocks has 2 elements, 1 asked") {
		t.Fatalf("want an error naming blocks, got %v", err)
	}
}

// A comment above a block header reads as the end of the body of the block before it, so removing the block
// before it moves the comment into the body above: the text is right, the model asked had it elsewhere.
func TestSerializeZss_RemovedBlock_KeepsTheCommentAboveTheNextBlock(t *testing.T) {
	original := "[Function A()]\nhelper{id: 1;}\n\n[Function B()]\nhelper{id: 2;}\n\n# about C\n[Function C()]\nhelper{id: 3;}\n"
	script, err := zss.Parse(strings.NewReader(original))
	if err != nil {
		t.Fatalf("test setup: zss.Parse: %v", err)
	}
	script.Blocks = append(script.Blocks[:1], script.Blocks[2:]...)
	out, err := SerializeZss([]byte(original), script)
	if err != nil {
		t.Fatalf("SerializeZss returned an error: %v", err)
	}
	want := "[Function A()]\nhelper{id: 1;}\n\n# about C\n[Function C()]\nhelper{id: 3;}\n"
	if string(out) != want {
		t.Fatalf("got %q, want %q", out, want)
	}
}

// Ikemen GO reads the bytes of a file as they are, and decodes a value of a path (def, cmd, cns, sprite...)
// as Shift-JIS as a whole when the whole is not valid UTF-8. A value that keeps Shift-JIS bytes and gets typed
// text (UTF-8) would be decoded as Shift-JIS and the typed text garbled, so the save refuses it, naming the
// field. A value that only holds typed text, or a typed ASCII change, is written as asked.
func TestSerializeDef_ModelThroughJSON_TextTypedIntoAShiftJISValueIsRefused(t *testing.T) {
	original := "[Info]\nname = \"\x83\x41\x83\x42 v1\"\nauthor = \"Someone\"\n"
	parsed, err := def.Parse(strings.NewReader(original))
	if err != nil {
		t.Fatalf("test setup: def.Parse: %v", err)
	}
	info := throughJSON(t, parsed)
	info.Name = "\uFFFDA\uFFFDB v1 \u3042"
	_, err = SerializeDef([]byte(original), info)
	if err == nil || !strings.Contains(err.Error(), "name") || !strings.Contains(err.Error(), "Shift-JIS") {
		t.Fatalf("want an error naming name and Shift-JIS, got %v", err)
	}

	info = throughJSON(t, parsed)
	info.Name = "\u3042 v1" // every Shift-JIS byte replaced: the value is typed text only
	out, err := SerializeDef([]byte(original), info)
	if err != nil {
		t.Fatalf("a value of typed text only: %v", err)
	}
	if want := "[Info]\nname = \"\u3042 v1\"\nauthor = \"Someone\"\n"; string(out) != want {
		t.Fatalf("got %q, want %q", out, want)
	}
}

// A model that did not go through JSON still holds the raw bytes: a command added with a name that has them is written as it is.
func TestSerializeCmd_ModelWithRawShiftJISBytes_AddedCommandKeepsItsName(t *testing.T) {
	original := "[Command]\r\nname = \"\x82\xA0\"\r\ncommand = a\r\ntime = 1\r\n"
	file, err := cmd.Parse(strings.NewReader(original))
	if err != nil {
		t.Fatalf("test setup: cmd.Parse: %v", err)
	}
	added := file.Commands[0]
	added.Name += "_added"
	file.Commands = append(file.Commands, added)
	out, err := SerializeCmd([]byte(original), file)
	if err != nil {
		t.Fatalf("SerializeCmd returned an error: %v", err)
	}
	if !strings.Contains(string(out), "name = \"\x82\xA0_added\"") {
		t.Fatalf("got %q", out)
	}
}

func TestSerializeCmd_AddedCommandWithACombiningMarkInItsName_IsWrittenAsTyped(t *testing.T) {
	original := "[Command]\r\nname = \"a\"\r\ncommand = a\r\ntime = 1\r\n"
	file, err := cmd.Parse(strings.NewReader(original))
	if err != nil {
		t.Fatalf("test setup: cmd.Parse: %v", err)
	}
	added := file.Commands[0]
	added.Name = "b\u0382\\x"
	file.Commands = append(file.Commands, added)
	out, err := SerializeCmd([]byte(original), file)
	if err != nil {
		t.Fatalf("SerializeCmd returned an error: %v", err)
	}
	if !strings.Contains(string(out), "name = \"b\u0382\\x\"") {
		t.Fatalf("got %q", out)
	}
}
