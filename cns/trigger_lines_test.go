package cns

import (
	"bytes"
	"slices"
	"strings"
	"testing"
)

func TestParseKeepsTheTriggerLinesInFileOrderWithTheirGroup(t *testing.T) {
	ctrl := parseOneControllerWithout(t, "trigger2 = b\ntriggerall = z\ntrigger1 = a\ntrigger3 = c\ntrigger1 = a2\n")
	want := []TriggerLine{
		{Group: 2, Text: "b", LowerGroupMissing: true},
		{Group: 0, Text: "z"},
		{Group: 1, Text: "a"},
		{Group: 3, Text: "c"},
		{Group: 1, Text: "a2"},
	}
	if !slices.Equal(ctrl.TriggerLines, want) {
		t.Errorf("TriggerLines = %+v; want %+v", ctrl.TriggerLines, want)
	}
}

func TestParseFlagsALineReadWhileAnyLowerGroupIsMissing(t *testing.T) {
	ctrl := parseOneControllerWithout(t, "trigger1 = a\ntrigger4 = d\ntrigger2 = b\ntrigger3 = c\ntrigger4 = d2\ntrigger6 = f\n")
	got := make([]bool, len(ctrl.TriggerLines))
	for i, line := range ctrl.TriggerLines {
		got[i] = line.LowerGroupMissing
	}
	// trigger4 comes before 2 and 3; trigger6 after 4 but with no trigger5.
	want := []bool{false, true, false, false, false, true}
	if !slices.Equal(got, want) {
		t.Errorf("LowerGroupMissing = %v; want %v", got, want)
	}
}

func TestParseKeepsInTriggerLinesWhatTheGroupsTruncationDropped(t *testing.T) {
	ctrl := parseOneControllerWithout(t, "trigger1 = a\ntrigger3 =\ntrigger4 = d\n")
	if len(ctrl.TriggerGroups) != 1 {
		t.Fatalf("TriggerGroups = %q; want only group 1", ctrl.TriggerGroups)
	}
	want := []TriggerLine{
		{Group: 1, Text: "a"},
		{Group: 3, Text: "", LowerGroupMissing: true},
		{Group: 4, Text: "d", LowerGroupMissing: true},
	}
	if !slices.Equal(ctrl.TriggerLines, want) {
		t.Errorf("TriggerLines = %+v; want %+v", ctrl.TriggerLines, want)
	}
}

func TestParseLeavesOutOfTriggerLinesTheNamesIkemenGORejects(t *testing.T) {
	ctrl := parseOneControllerWithout(t, "trigger1 = a\ntrigger0 = x\ntrigger01 = y\ntriggerx = z\n")
	if len(ctrl.TriggerLines) != 1 || ctrl.TriggerLines[0].Text != "a" {
		t.Errorf("TriggerLines = %+v; want only trigger1", ctrl.TriggerLines)
	}
	if !slices.Equal(ctrl.Triggers, []string{"a", "x", "y", "z"}) {
		t.Errorf("Triggers = %q; want every trigger line, unchanged", ctrl.Triggers)
	}
}

func TestSerializeEditedIgnoresTriggerLines(t *testing.T) {
	src := "[Statedef 0]\n[State 0, x]\ntype = Null\ntrigger2 = b\ntrigger1 = a\n"
	doc, err := ParseDocument(strings.NewReader(src))
	if err != nil {
		t.Fatal(err)
	}
	edited := doc.StateDefs
	edited[0].Controllers[0].TriggerLines = nil // what an editor sending the JSON back without the field gives
	var out bytes.Buffer
	if err := doc.SerializeEdited(&out, edited); err != nil {
		t.Fatal(err)
	}
	if out.String() != src {
		t.Errorf("SerializeEdited = %q; want the source unchanged", out.String())
	}
}

// parseOneControllerWithout parses a controller made of type = Null and lines.
func parseOneControllerWithout(t *testing.T, lines string) Controller {
	t.Helper()
	states, err := Parse(strings.NewReader("[Statedef 0]\n[State 0, x]\ntype = Null\n" + lines))
	if err != nil {
		t.Fatal(err)
	}
	return states[0].Controllers[0]
}
