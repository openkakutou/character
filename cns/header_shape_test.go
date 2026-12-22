package cns

import (
	"bytes"
	"strings"
	"testing"
)

// Ikemen GO takes a line for a header only when, once its comment and outer
// spaces are cut and it is lower-cased, it starts with "[" and ends with "]",
// and then starts with "statedef " (a Statedef) or "state " (a controller)
// right after the bracket (stateCompileCNS, src/compiler.go:7232-7239 and
// 7280-7290, commit 54d4148a).

func controllerTypes(s StateDef) []string {
	var types []string
	for _, c := range s.Controllers {
		types = append(types, c.Type)
	}
	return types
}

func TestIsStatedefHeader_FollowsTheShapeIkemenGORequires(t *testing.T) {
	tests := []struct {
		line string
		want bool
	}{
		{"[Statedef 0]", true},
		{"[STATEDEF -1]", true},
		{"  [statedef 200, Attack]  ", true},
		{"[Statedef 0] ; trailing ] comment", true},
		{"[Statedef 0, Standing", false},
		{"[Statedef 0]yy", false},
		{"[Statedef 0 ; the closing ]", false},
		{"[ Statedef 0]", false},
		{"[Statedef\t0]", false},
		{"[Statedef]", false},
		{"[State 0]", false},
	}
	for _, tt := range tests {
		if got := IsStatedefHeader(tt.line); got != tt.want {
			t.Errorf("IsStatedefHeader(%q) = %v, want %v", tt.line, got, tt.want)
		}
	}
}

func TestIsStateHeader_FollowsTheShapeIkemenGORequires(t *testing.T) {
	tests := []struct {
		line string
		want bool
	}{
		{"[State 1, a]", true},
		{"[STATE -2, Blocking-12]", true},
		{"[state removeexplod]", true},
		{"[State ]", true},
		{"[State 2, b] ; a ] in the comment", true},
		{"[State -2, Blocking-12", false},
		{"[State 2446, 1]yy", false},
		{"[State 0, zz ; the closing ]", false},
		{"[ State 1]", false},
		{"[State\t1]", false},
		{"[State]", false},
		{"[Statedef 1]", false},
	}
	for _, tt := range tests {
		if got := IsStateHeader(tt.line); got != tt.want {
			t.Errorf("IsStateHeader(%q) = %v, want %v", tt.line, got, tt.want)
		}
	}
}

func TestParse_ControllerHeaderWithoutClosingBracket_SkipsItsLines(t *testing.T) {
	src := `[Statedef 0]
type = S

[State 1, a]
type = Null
trigger1 = 1

[State 2, b
type = ChangeState
trigger1 = 1
value = 5

[State 3, c]
type = VarSet
trigger1 = 1
`
	states, err := Parse(strings.NewReader(src))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(states) != 1 {
		t.Fatalf("expected 1 StateDef, got %d", len(states))
	}
	got := controllerTypes(states[0])
	if len(got) != 2 || got[0] != "Null" || got[1] != "VarSet" {
		t.Errorf("expected controller types [Null VarSet] (the unclosed block skipped), got %v", got)
	}
	for _, c := range states[0].Controllers {
		if _, has := c.Parameters["value"]; has {
			t.Errorf("a line of the skipped block leaked into a controller: %+v", c)
		}
	}
}

func TestParse_ControllerHeaderWithTextAfterBracket_SkipsItsLines(t *testing.T) {
	src := "[Statedef 0]\n[State 2446, 1]yy\ntype = Null\ntrigger1 = 1\n[State 3, c]\ntype = VarSet\ntrigger1 = 1\n"
	states, err := Parse(strings.NewReader(src))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	got := controllerTypes(states[0])
	if len(got) != 1 || got[0] != "VarSet" {
		t.Errorf("expected controller types [VarSet], got %v", got)
	}
}

func TestParse_ControllerHeaderWithCommentAfterBracket_IsStillAHeader(t *testing.T) {
	src := "[Statedef 0]\n[State 2, b] ; see [State 9, x\ntype = Null\ntrigger1 = 1\n"
	states, err := Parse(strings.NewReader(src))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	got := controllerTypes(states[0])
	if len(got) != 1 || got[0] != "Null" {
		t.Errorf("expected controller types [Null], got %v", got)
	}
}

func TestParse_ControllerHeaderWhoseOnlyBracketIsInTheComment_IsNotAHeader(t *testing.T) {
	src := "[Statedef 0]\n[State 2, b ; closing ]\ntype = Null\ntrigger1 = 1\n"
	states, err := Parse(strings.NewReader(src))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got := controllerTypes(states[0]); len(got) != 0 {
		t.Errorf("expected no controller, got %v", got)
	}
}

func TestParse_MalformedStatedefInsideAState_LeavesItsControllersToTheStateBefore(t *testing.T) {
	src := `[Statedef 0]
type = S
[Statedef 5, x
type = A
[State 1, a]
type = Null
trigger1 = 1
[Statedef 6]
type = C
`
	states, err := Parse(strings.NewReader(src))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(states) != 2 || states[0].Number != 0 || states[1].Number != 6 {
		t.Fatalf("expected Statedefs 0 and 6, got %+v", states)
	}
	if states[0].Type != StateTypeStanding {
		t.Errorf("the skipped Statedef's type leaked into state 0: %q", states[0].Type)
	}
	if got := controllerTypes(states[0]); len(got) != 1 || got[0] != "Null" {
		t.Errorf("expected the controller to belong to state 0, got %v", got)
	}
	if len(states[1].Controllers) != 0 {
		t.Errorf("expected state 6 to hold no controller, got %v", controllerTypes(states[1]))
	}
}

func TestParse_MalformedStatedefOutsideAnyState_SkipsEverythingUpToTheNextStatedef(t *testing.T) {
	src := "[Statedef 5, x\ntype = A\n[State 1, a]\ntype = Null\ntrigger1 = 1\n[Statedef 6]\ntype = C\n"
	states, err := Parse(strings.NewReader(src))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(states) != 1 || states[0].Number != 6 || len(states[0].Controllers) != 0 {
		t.Errorf("expected only Statedef 6 with no controller, got %+v", states)
	}
}

func TestParse_LastBlockOfFileWithoutClosingBracketOrNewline_IsSkipped(t *testing.T) {
	src := "[Statedef 0]\n[State 1, a]\ntype = Null\ntrigger1 = 1\n[State 2, b\ntype = VarSet\ntrigger1 = 1"
	states, err := Parse(strings.NewReader(src))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got := controllerTypes(states[0]); len(got) != 1 || got[0] != "Null" {
		t.Errorf("expected controller types [Null], got %v", got)
	}
}

func TestParse_StatedefWithoutClosingBracketAtEndOfFile_IsNotAState(t *testing.T) {
	states, err := Parse(strings.NewReader("[Statedef 0]\ntype = S\n[Statedef 1"))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(states) != 1 || states[0].Number != 0 {
		t.Errorf("expected only Statedef 0, got %+v", states)
	}
}

func TestParse_HeaderWithSpaceInsideTheBracket_EndsTheStateInsteadOfStartingAController(t *testing.T) {
	src := "[Statedef 0]\n[State 1, a]\ntype = Null\ntrigger1 = 1\n[ State 2, b]\ntype = VarSet\ntrigger1 = 1\n[State 3, c]\ntype = Null\ntrigger1 = 1\n"
	states, err := Parse(strings.NewReader(src))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got := controllerTypes(states[0]); len(got) != 1 {
		t.Errorf("expected only the controller before the line with a space, got %v", got)
	}
}

// Shape of a real file: "[State -2, Blocking-12" in the CVS characters'
// cns files (e.g. cvsyoko.cns), a Windows-1252 file with CRLF line ends.
func TestParse_CVSBlockingStateWithoutBracket_IsNotAController(t *testing.T) {
	src := strings.ReplaceAll(`[Statedef -2]

[State -2, Blocking-1]
type = VarSet
trigger1 = var(10) = [1,4]
var(34) = 1

[State -2, Blocking-12
type = VarSet
trigger1 = var(11) >= 20
trigger2 = (stateno = [4000,4020]) && time = 1
var(35) = 0

[State -2, Blocking-2]
type = VarSet
trigger1 = var(11) >= 20
var(11) = 0
`, "\n", "\r\n")
	states, err := Parse(strings.NewReader(src))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(states) != 1 || len(states[0].Controllers) != 2 {
		t.Fatalf("expected 1 state with 2 controllers, got %+v", states)
	}
	if _, has := states[0].Controllers[0].Parameters["var(35)"]; has {
		t.Error("the skipped block's var(35) leaked into the controller before it")
	}
	if got := states[0].Controllers[1].Parameters["var(11)"]; got != "0" {
		t.Errorf("expected the closed Blocking-2 controller to be read, var(11) = %q", got)
	}
}

const sourceWithUnclosedHeaders = `; kept
[Statedef 0]
type = S

[State 1, a]
type = Null
trigger1 = 1

[State 2, b
type = ChangeState
trigger1 = 1
value = 5
; dead comment

[State 3, c]
type = VarSet
trigger1 = 1
v = 1

[Statedef 6, broken
type = A
`

func TestDocument_UneditedRoundTripWithUnclosedHeaders_IsByteIdentical(t *testing.T) {
	doc, err := ParseDocument(strings.NewReader(sourceWithUnclosedHeaders))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	var plain, edited bytes.Buffer
	if err := doc.Serialize(&plain); err != nil {
		t.Fatal(err)
	}
	if err := doc.SerializeEdited(&edited, doc.StateDefs); err != nil {
		t.Fatal(err)
	}
	if plain.String() != sourceWithUnclosedHeaders || edited.String() != sourceWithUnclosedHeaders {
		t.Errorf("round trip changed the source:\nSerialize:\n%s\nSerializeEdited:\n%s", plain.String(), edited.String())
	}
}

func TestSerializeEdited_FileWithUnclosedHeaders_PatchesTheRightLinesAndKeepsTheSkippedOnes(t *testing.T) {
	doc, err := ParseDocument(strings.NewReader(sourceWithUnclosedHeaders))
	if err != nil {
		t.Fatal(err)
	}
	if len(doc.StateDefs[0].Controllers) != 2 {
		t.Fatalf("expected 2 controllers, got %d", len(doc.StateDefs[0].Controllers))
	}
	edited := doc.StateDefs
	edited[0].Controllers[1].Parameters["v"] = "9"
	var out bytes.Buffer
	if err := doc.SerializeEdited(&out, edited); err != nil {
		t.Fatal(err)
	}
	want := strings.Replace(sourceWithUnclosedHeaders, "v = 1", "v = 9", 1)
	if out.String() != want {
		t.Errorf("expected only the v line patched, got:\n%s", out.String())
	}
}

func TestSerializeEdited_RemovingAControllerBeforeAnUnclosedHeader_KeepsTheSkippedLines(t *testing.T) {
	doc, err := ParseDocument(strings.NewReader(sourceWithUnclosedHeaders))
	if err != nil {
		t.Fatal(err)
	}
	edited := doc.StateDefs
	edited[0].Controllers = edited[0].Controllers[1:]
	var out bytes.Buffer
	if err := doc.SerializeEdited(&out, edited); err != nil {
		t.Fatal(err)
	}
	for _, kept := range []string{"[State 2, b\n", "value = 5\n", "; dead comment\n", "[Statedef 6, broken\n", "type = A\n"} {
		if !strings.Contains(out.String(), kept) {
			t.Errorf("skipped line %q was lost:\n%s", kept, out.String())
		}
	}
	if strings.Contains(out.String(), "type = Null") {
		t.Errorf("the removed controller is still there:\n%s", out.String())
	}
	reparsed, err := Parse(strings.NewReader(out.String()))
	if err != nil {
		t.Fatal(err)
	}
	if got := controllerTypes(reparsed[0]); len(got) != 1 || got[0] != "VarSet" {
		t.Errorf("expected the re-parsed state to hold [VarSet], got %v", got)
	}
}

func TestSerializeEdited_AddingAControllerToAStateWithUnclosedHeaders_ReparsesToTheEditedModel(t *testing.T) {
	doc, err := ParseDocument(strings.NewReader(sourceWithUnclosedHeaders))
	if err != nil {
		t.Fatal(err)
	}
	edited := doc.StateDefs
	edited[0].Controllers = append(edited[0].Controllers, Controller{Type: "Null", Triggers: []string{"1"}})
	var out bytes.Buffer
	if err := doc.SerializeEdited(&out, edited); err != nil {
		t.Fatal(err)
	}
	reparsed, err := Parse(strings.NewReader(out.String()))
	if err != nil {
		t.Fatal(err)
	}
	got := controllerTypes(reparsed[0])
	if len(got) != 3 || got[0] != "Null" || got[1] != "VarSet" || got[2] != "Null" {
		t.Errorf("expected [Null VarSet Null], got %v\n%s", got, out.String())
	}
	if !strings.Contains(out.String(), "value = 5\n") {
		t.Errorf("a skipped line was lost:\n%s", out.String())
	}
}
