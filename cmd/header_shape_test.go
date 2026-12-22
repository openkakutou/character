package cmd

import (
	"bytes"
	"strings"
	"testing"
)

// The state part of a .cmd is compiled by Ikemen GO's stateCompileCNS like a
// .cns: a header is a line that ends with "]" once its comment is cut (backlog
// item 098, compiler.go:7232-7290 @54d4148a). The command sections are read by
// another function (ReadIniSection, common.go:1054-1069), which takes a name
// from a line that ends with "]" too: nothing changes for them.

const cmdWithUnclosedStateHeaders = `[Command]
name = "a"
command = a
time = 1

[Statedef -1]

[State -1, kept]
type = VarSet
trigger1 = 1
v = 1

[State -1, Blocking-12
type = ChangeState
trigger1 = 1
value = 5

[State -1, after]
type = Null
trigger1 = 1
`

func TestParse_UnclosedStateHeaderInStatedefMinus1_SkipsItsController(t *testing.T) {
	file, err := Parse(strings.NewReader(cmdWithUnclosedStateHeaders))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(file.States) != 1 || len(file.States[0].Controllers) != 2 {
		t.Fatalf("expected 1 state with 2 controllers, got %+v", file.States)
	}
	if got := file.States[0].Controllers[1].Type; got != "Null" {
		t.Errorf("expected the second controller to be the closed one (Null), got %q", got)
	}
	if len(file.RealStates) != 1 || len(file.RealStates[0].Controllers) != 2 {
		t.Errorf("expected RealStates to read the same, got %+v", file.RealStates)
	}
}

func TestParse_OnlyStatedefIsUnclosed_ReadsNoRealState(t *testing.T) {
	src := "[Command]\nname = \"a\"\ncommand = a\n\n[Statedef -1\n\n[State -1, a]\ntype = Null\ntrigger1 = 1\n"
	file, err := Parse(strings.NewReader(src))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(file.RealStates) != 0 {
		t.Errorf("expected no real state (Ikemen GO skips the whole file after an unclosed Statedef), got %+v", file.RealStates)
	}
}

func TestParse_UnclosedStateHeaderBeforeTheFirstClosedOneWithoutStatedef_InjectsTheStatedefBeforeTheClosedOne(t *testing.T) {
	src := "[Command]\nname = \"a\"\ncommand = a\n\n[State -1, x\ntype = VarSet\ntrigger1 = 1\nv = 7\n\n[State -1, y]\ntype = Null\ntrigger1 = 1\n"
	file, err := Parse(strings.NewReader(src))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(file.States) != 1 || len(file.States[0].Controllers) != 1 || file.States[0].Controllers[0].Type != "Null" {
		t.Errorf("expected only the closed controller under the implicit Statedef -1, got %+v", file.States)
	}
}

func TestDocument_UneditedRoundTripWithUnclosedStateHeaders_IsByteIdentical(t *testing.T) {
	doc, err := ParseDocument(strings.NewReader(cmdWithUnclosedStateHeaders))
	if err != nil {
		t.Fatal(err)
	}
	var plain, edited bytes.Buffer
	if err := doc.Serialize(&plain); err != nil {
		t.Fatal(err)
	}
	if err := doc.SerializeEdited(&edited, doc.File); err != nil {
		t.Fatal(err)
	}
	if plain.String() != cmdWithUnclosedStateHeaders || edited.String() != cmdWithUnclosedStateHeaders {
		t.Errorf("round trip changed the source:\n%q\n%q", plain.String(), edited.String())
	}
}

func TestSerializeEdited_FileWithUnclosedStateHeaders_PatchesTheRightLineAndKeepsTheSkippedOnes(t *testing.T) {
	want := strings.Replace(cmdWithUnclosedStateHeaders, "v = 1", "v = 2", 1)
	expectEdit(t, cmdWithUnclosedStateHeaders, want, func(f *CommandFile) {
		f.States[0].Controllers[0].Parameters["v"] = "2"
	})
}

func TestSerializeEdited_AddingACommandToAFileWithUnclosedStateHeader_PlacesItBeforeTheStates(t *testing.T) {
	src := "[Statedef -1]\n\n[State -1, x\ntype = VarSet\n\n[State -1, y]\ntype = Null\ntrigger1 = 1\n"
	got := editedWith(t, src, func(f *CommandFile) {
		f.Commands = append(f.Commands, Command{Name: "b", Input: "b", Time: 1})
	})
	if !strings.HasSuffix(got, src[strings.Index(src, "[Statedef"):]) {
		t.Errorf("the state lines changed or the command was put after them:\n%s", got)
	}
	reparsed, err := Parse(strings.NewReader(got))
	if err != nil || len(reparsed.Commands) != 1 || len(reparsed.States) != 1 || len(reparsed.States[0].Controllers) != 1 {
		t.Errorf("re-parse = %+v, %v", reparsed, err)
	}
}
