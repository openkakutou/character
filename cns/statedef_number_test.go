package cns

import (
	"bytes"
	"strings"
	"testing"
)

// Each number is what Ikemen GO's scanStateDef gives for the header
// (src/compiler.go:7759-7792 @ 54d4148a), worked out by hand from its tokenizer
// and Atoi, not by the code under test.
func TestParseReadsAStatedefNumberAsIkemenGO(t *testing.T) {
	tests := []struct {
		header    string
		number    int
		numberRaw string
	}{
		{"[Statedef 200]", 200, ""},
		{"[Statedef -3]", -3, ""},
		{"[Statedef 05]", 5, ""},
		{"[Statedef 5, label]", 5, ""},
		{"[Statedef 1051 - Throw]", 1051, ""},
		{"[Statedef 1e3]", 1, ""},
		{"[Statedef +1]", -10, "+1"},
		{"[Statedef + 1]", -10, "+ 1"},
		{"[Statedef +5]", 5, "+5"},
		{"[Statedef +1.5]", 1, "+1.5"},
		{"[Statedef abc]", 0, "abc"},
		{"[Statedef - 5]", 0, "-"},
		{"[Statedef const(StateDizzy)]", 0, "const(StateDizzy)"},
		{"[Statedef Const ( Foo )]", 0, "Const ( Foo )"},
		{"[Statedef 99999999999]", 2147483647, ""},
		{"[Statedef -99999999999]", -2147483648, ""},
		{"[Statedef ]", 0, ""},
	}
	for _, tt := range tests {
		t.Run(tt.header, func(t *testing.T) {
			states, err := Parse(strings.NewReader(tt.header + "\ntype = S\n"))
			if err != nil {
				t.Fatal(err)
			}
			if len(states) != 1 || states[0].Number != tt.number || states[0].NumberRaw != tt.numberRaw || states[0].Type != "S" {
				t.Errorf("states = %+v; want number %d, numberRaw %q, type S", states, tt.number, tt.numberRaw)
			}
		})
	}
}

func TestConstantNameGivesTheLowerCasedNameOfAConstStatedef(t *testing.T) {
	for _, tt := range []struct {
		raw  string
		name string
		ok   bool
	}{
		{"const(StateDizzy)", "statedizzy", true},
		{"Const ( Foo.Bar )", "foo.bar", true},
		{"+1", "", false},
		{"", "", false},
	} {
		name, ok := StateDef{NumberRaw: tt.raw}.ConstantName()
		if name != tt.name || ok != tt.ok {
			t.Errorf("ConstantName(%q) = %q, %v; want %q, %v", tt.raw, name, ok, tt.name, tt.ok)
		}
	}
}

func TestSerializeWritesAStatedefNumberAsItWasWritten(t *testing.T) {
	var out bytes.Buffer
	states := []StateDef{{Number: -10, NumberRaw: "+1"}, {NumberRaw: "const(Foo)"}, {Number: 7}}
	if err := Serialize(&out, states); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"[Statedef +1]\n", "[Statedef const(Foo)]\n", "[Statedef 7]\n"} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("Serialize = %q; want it to contain %q", out.String(), want)
		}
	}
}

const constAndRelativeSource = "[Statedef +1] ; relative\r\nanim = 1\r\n\r\n[Statedef const(Foo)]\r\nanim = 2\r\n\r\n[Statedef 5]\r\nanim = 3\r\n"

func editedStates(t *testing.T, src string, mutate func([]StateDef) []StateDef) string {
	t.Helper()
	doc, err := ParseDocument(strings.NewReader(src))
	if err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	if err := doc.SerializeEdited(&out, mutate(doc.StateDefs)); err != nil {
		t.Fatal(err)
	}
	return out.String()
}

func TestSerializeEditedKeepsHowAStatedefNumberWasWritten(t *testing.T) {
	got := editedStates(t, constAndRelativeSource, func(s []StateDef) []StateDef { return s })
	if got != constAndRelativeSource {
		t.Errorf("unchanged SerializeEdited = %q; want the source", got)
	}
	got = editedStates(t, constAndRelativeSource, func(s []StateDef) []StateDef {
		s[0].Anim, s[1].Anim = 10, 20
		s[0].Written["anim"], s[1].Written["anim"] = "10", "20"
		return s
	})
	want := strings.Replace(strings.Replace(constAndRelativeSource, "anim = 1", "anim = 10", 1), "anim = 2", "anim = 20", 1)
	if got != want {
		t.Errorf("SerializeEdited = %q; want %q", got, want)
	}
}

func TestSerializeEditedRewritesOnlyTheNumberOfARenumberedStatedef(t *testing.T) {
	got := editedStates(t, constAndRelativeSource, func(s []StateDef) []StateDef {
		s[0].Number, s[0].NumberRaw = 7, ""
		s[1].NumberRaw = "const(Bar)"
		return s
	})
	want := strings.Replace(strings.Replace(constAndRelativeSource, "[Statedef +1]", "[Statedef 7]", 1), "const(Foo)", "const(Bar)", 1)
	if got != want {
		t.Errorf("SerializeEdited = %q; want %q", got, want)
	}
}

func TestSerializeEditedTellsTwoConstStatesApart(t *testing.T) {
	src := "[Statedef const(a)]\nanim = 1\n\n[Statedef const(b)]\nanim = 2\n"
	got := editedStates(t, src, func(s []StateDef) []StateDef { return s[1:] })
	if want := "\n[Statedef const(b)]\nanim = 2\n"; got != want {
		t.Errorf("SerializeEdited = %q; want %q", got, want)
	}
}
