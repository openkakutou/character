package cns

import (
	"bytes"
	"slices"
	"strings"
	"testing"
)

// The name of a line ends where Ikemen GO ends it in parseSection (src/
// compiler.go:6201-6380 @ 54d4148a, state compiled with ignoreMostErrors on,
// system.go:175): the left of the first '=' outside parentheses is trimmed;
// var, fvar, sysvar, sysfvar and map take their parenthesized index (and
// drop what follows it); any other left side with a '(' gives no name and the
// line is skipped; otherwise the name stops at its first space or tab.
func parseControllerLines(t *testing.T, lines string) Controller {
	t.Helper()
	states, err := Parse(strings.NewReader("[Statedef 0]\n[State 0, x]\ntype = VarSet\n" + lines))
	if err != nil {
		t.Fatal(err)
	}
	return states[0].Controllers[0]
}

func TestParseReadsATriggerNameUpToItsFirstSpace(t *testing.T) {
	ctrl := parseControllerLines(t, "trigger1 time = 0\ntrigger2\tx y = 1\ntriggerall  z = 2\n")
	wantLines := []TriggerLine{{Group: 1, Text: "0"}, {Group: 2, Text: "1", LowerGroupMissing: false}, {Group: 0, Text: "2"}}
	if !slices.Equal(ctrl.TriggerLines, wantLines) {
		t.Errorf("TriggerLines = %+v; want %+v", ctrl.TriggerLines, wantLines)
	}
	if !slices.Equal(ctrl.TriggerAll, []string{"2"}) || len(ctrl.TriggerGroups) != 2 || ctrl.TriggerGroups[0][0] != "0" || ctrl.TriggerGroups[1][0] != "1" {
		t.Errorf("TriggerAll = %q, TriggerGroups = %q; want [2] and [[0] [1]]", ctrl.TriggerAll, ctrl.TriggerGroups)
	}
	if !slices.Equal(ctrl.Triggers, []string{"0", "1", "2"}) {
		t.Errorf("Triggers = %q; want [0 1 2]", ctrl.Triggers)
	}
}

func TestParseReadsAParameterNameUpToItsFirstSpace(t *testing.T) {
	ctrl := parseControllerLines(t, "value x = 3\nPersistent\ty = 2\n")
	if ctrl.Parameters["value"] != "3" || ctrl.Parameters["persistent"] != "2" || len(ctrl.Parameters) != 2 {
		t.Errorf("Parameters = %q; want value=3 and persistent=2", ctrl.Parameters)
	}
}

func TestParseReadsAStatedefKeyUpToItsFirstSpace(t *testing.T) {
	states, err := Parse(strings.NewReader("[Statedef 0]\nanim x = 7\nctrl y = 0\n"))
	if err != nil {
		t.Fatal(err)
	}
	if states[0].Anim != 7 || states[0].Written["anim"] != "7" || states[0].Written["ctrl"] != "0" {
		t.Errorf("state = %+v; want anim 7 and ctrl 0 written", states[0])
	}
}

func TestParseKeepsTheIndexOfAVarNameAndDropsWhatFollowsIt(t *testing.T) {
	ctrl := parseControllerLines(t, "var(19):=var(21)\nvar(59)>=1\nFVar( 2 ) x = 4\nvar (1) = 3\n")
	want := map[string]string{"var(19)": "var(21)", "var(59)": "1", "fvar( 2 )": "4", "var (1)": "3"}
	if len(ctrl.Parameters) != len(want) {
		t.Fatalf("Parameters = %q; want %q", ctrl.Parameters, want)
	}
	for k, v := range want {
		if ctrl.Parameters[k] != v {
			t.Errorf("Parameters[%q] = %q; want %q (all: %q)", k, ctrl.Parameters[k], v, ctrl.Parameters)
		}
	}
}

func TestParseSkipsALineWhoseLeftSideHoldsAParenthesisButIsNoVarName(t *testing.T) {
	ctrl := parseControllerLines(t, "trigger1  NumExplod(162) = 1\ntrigger1 = 2\nvalue(1) = 3\nifelse(anim=300021,(animelemno(0)),1)\n")
	if !slices.Equal(ctrl.Triggers, []string{"2"}) || len(ctrl.Parameters) != 0 {
		t.Errorf("Triggers = %q, Parameters = %q; want only trigger1 = 2", ctrl.Triggers, ctrl.Parameters)
	}
}

func TestSerializeEditedKeepsTheNameAsWrittenWhenAValueChanges(t *testing.T) {
	src := "[Statedef 0]\nanim x = 7\n[State 0, x]\ntype = VarSet\ntrigger1 time = 0\nvalue x = 3\n"
	doc, err := ParseDocument(strings.NewReader(src))
	if err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	if err := doc.SerializeEdited(&out, doc.StateDefs); err != nil || out.String() != src {
		t.Fatalf("unchanged SerializeEdited = %q, %v; want the source", out.String(), err)
	}
	edited := doc.StateDefs
	edited[0].Controllers[0].Triggers = []string{"1"}
	edited[0].Controllers[0].Parameters = map[string]string{"value": "4"}
	edited[0].Anim = 8
	out.Reset()
	if err := doc.SerializeEdited(&out, edited); err != nil {
		t.Fatal(err)
	}
	want := "[Statedef 0]\nanim x = 8\n[State 0, x]\ntype = VarSet\ntrigger1 time = 1\nvalue x = 4\n"
	if out.String() != want {
		t.Errorf("SerializeEdited = %q; want %q", out.String(), want)
	}
}
