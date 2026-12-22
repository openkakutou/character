package cns

import (
	"bytes"
	"slices"
	"strings"
	"testing"
)

// Ikemen GO keeps the first line of a name in a Statedef or a controller and
// skips the later ones, type and persistent included (parseSection,
// compiler.go:6339-6350 @ 54d4148a); trigger lines add up instead.
func TestParseKeepsTheFirstLineOfAName(t *testing.T) {
	states, err := Parse(strings.NewReader("[Statedef 0]\nanim = 5\nAnim x = 7\n[State 0, x]\ntype = VarSet\nTYPE = Null\ntrigger1 = a\ntrigger1 = b\nvalue = 1\nvalue x = 2\npersistent = 2\npersistent = 3\nvar(1) = 3\nvar(1):= 4\n[State 0, y]\nvalue = 9\n"))
	if err != nil {
		t.Fatal(err)
	}
	s := states[0]
	if s.Anim != 5 || s.Written["anim"] != "5" {
		t.Errorf("anim = %d, written %q; want 5", s.Anim, s.Written["anim"])
	}
	c := s.Controllers[0]
	if c.Type != "VarSet" || c.Parameters["value"] != "1" || c.Parameters["persistent"] != "2" || c.Parameters["var(1)"] != "3" {
		t.Errorf("Type = %q, Parameters = %q; want VarSet, value 1, persistent 2, var(1) 3", c.Type, c.Parameters)
	}
	if !slices.Equal(c.Triggers, []string{"a", "b"}) || len(c.TriggerGroups) != 1 || len(c.TriggerGroups[0]) != 2 {
		t.Errorf("Triggers = %q, TriggerGroups = %q; want both trigger1 lines", c.Triggers, c.TriggerGroups)
	}
	if s.Controllers[1].Parameters["value"] != "9" {
		t.Errorf("the next controller reads its own value: %q", s.Controllers[1].Parameters)
	}
}

const duplicatesSource = "[Statedef 0]\nanim = 5\nanim = 7\n[State 0, x]\ntype = VarSet\ntype = Null\nvalue = 1 ; first\nvalue = 2\nvar(1) = 3\n"

func editedDuplicates(t *testing.T, mutate func([]StateDef)) string {
	t.Helper()
	doc, err := ParseDocument(strings.NewReader(duplicatesSource))
	if err != nil {
		t.Fatal(err)
	}
	edited := doc.StateDefs
	mutate(edited)
	var out bytes.Buffer
	if err := doc.SerializeEdited(&out, edited); err != nil {
		t.Fatal(err)
	}
	return out.String()
}

func TestSerializeEditedRewritesTheLineThatCountsAndLeavesTheOther(t *testing.T) {
	if got := editedDuplicates(t, func(s []StateDef) {}); got != duplicatesSource {
		t.Errorf("unchanged = %q; want the source", got)
	}
	got := editedDuplicates(t, func(s []StateDef) {
		s[0].Anim = 9
		s[0].Controllers[0].Type = "ChangeState"
		s[0].Controllers[0].Parameters["value"] = "4"
	})
	want := "[Statedef 0]\nanim = 9\nanim = 7\n[State 0, x]\ntype = ChangeState\ntype = Null\nvalue = 4 ; first\nvalue = 2\nvar(1) = 3\n"
	if got != want {
		t.Errorf("edited = %q; want %q", got, want)
	}
}

func TestSerializeEditedRemovingAParameterRemovesItsSkippedLinesToo(t *testing.T) {
	got := editedDuplicates(t, func(s []StateDef) { delete(s[0].Controllers[0].Parameters, "value") })
	want := "[Statedef 0]\nanim = 5\nanim = 7\n[State 0, x]\ntype = VarSet\ntype = Null\nvar(1) = 3\n"
	if got != want {
		t.Errorf("edited = %q; want %q (a skipped line must not come to life)", got, want)
	}
}
