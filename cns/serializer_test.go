package cns

import (
	"bytes"
	"errors"
	"reflect"
	"slices"
	"strings"
	"testing"
)

func TestSerialize_SingleStatedefWithController_ProducesExpectedText(t *testing.T) {
	states := []StateDef{
		{
			Number:   0,
			Type:     StateTypeStanding,
			MoveType: MoveTypeIdle,
			Physics:  PhysicsStanding,
			Ctrl:     true,
			Controllers: []Controller{
				{
					Type:       "ChangeState",
					Triggers:   []string{"Time = 0", "Command = \"holdback\""},
					Parameters: map[string]string{"value": "10"},
				},
			},
		},
	}

	var buf bytes.Buffer
	if err := Serialize(&buf, states); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	want := `[Statedef 0]
type = S
movetype = I
physics = S
ctrl = 1

[State 0]
type = ChangeState
trigger1 = Time = 0
trigger2 = Command = "holdback"
value = 10

`
	if buf.String() != want {
		t.Errorf("unexpected output.\n--- want ---\n%s\n--- got ---\n%s", want, buf.String())
	}
}

func TestSerialize_RoundTripsThroughParse_ProducesEquivalentStateDefs(t *testing.T) {
	states := []StateDef{
		{
			Number:          0,
			Type:            StateTypeStanding,
			MoveType:        MoveTypeIdle,
			Physics:         PhysicsStanding,
			Anim:            0,
			Ctrl:            true,
			PowerAdd:        5,
			Juggle:          2,
			FaceP2:          true,
			HitDefPersist:   true,
			MoveHitPersist:  false,
			HitCountPersist: true,
			SprPriority:     3,
			Controllers: []Controller{
				{
					Type:     "ChangeState",
					Triggers: []string{`Command = "holdback"`, "StateType = S"},
					// Serialize writes Triggers as trigger1, trigger2, ...,
					// so they reparse as one group each (item 080).
					TriggerGroups: [][]string{{`Command = "holdback"`}, {"StateType = S"}},
					TriggerLines:  []TriggerLine{{Group: 1, Text: `Command = "holdback"`}, {Group: 2, Text: "StateType = S"}},
					Parameters: map[string]string{
						"value": "10",
						"ctrl":  "0",
					},
				},
				{
					// Unconditional controller: no triggers at all.
					Type:       "VelSet",
					Parameters: map[string]string{"x": "0", "y": "0"},
				},
			},
		},
		{
			// Negative state number, no controllers at all.
			Number:   -1,
			Type:     StateTypeAir,
			MoveType: MoveTypeHit,
			Physics:  PhysicsAir,
		},
		{
			Number:   200,
			Type:     StateTypeStanding,
			MoveType: MoveTypeAttack,
			Physics:  PhysicsStanding,
			Anim:     200,
		},
	}

	var buf bytes.Buffer
	if err := Serialize(&buf, states); err != nil {
		t.Fatalf("unexpected error serializing: %v", err)
	}

	reparsed, err := Parse(&buf)
	if err != nil {
		t.Fatalf("unexpected error re-parsing serialized output: %v\n--- output ---\n%s", err, buf.String())
	}

	if !reflect.DeepEqual(withoutWritten(reparsed), states) {
		t.Errorf("round trip did not produce an equivalent structure.\n--- original ---\n%+v\n--- reparsed ---\n%+v", states, reparsed)
	}
}

// A StateDef carrying a numeric header field's unevaluated expression text
// (HeaderExprs) round-trips through Serialize/Parse: the raw expression is
// written out verbatim in place of the typed field's formatted value, and
// re-parsing recovers the same HeaderExprs entry with the typed field left
// at its zero value. See
// .vibe/decisions/023-statedef-numeric-header-fields-unevaluated-expression-escape-hatch.md.
func TestSerialize_NumericHeaderFieldExpression_RoundTripsThroughParse(t *testing.T) {
	states := []StateDef{
		{
			Number: 0,
			Type:   StateTypeStanding,
			HeaderExprs: map[string]string{
				"anim":     "IfElse(ceil(lifemax/2) < life ,181,182)",
				"poweradd": "ifelse(PrevStateNo = 9000, 0, 20)",
			},
		},
	}

	var buf bytes.Buffer
	if err := Serialize(&buf, states); err != nil {
		t.Fatalf("unexpected error serializing: %v", err)
	}

	if !strings.Contains(buf.String(), "anim = IfElse(ceil(lifemax/2) < life ,181,182)") {
		t.Errorf("expected the raw anim expression to be written verbatim, got:\n%s", buf.String())
	}

	reparsed, err := Parse(bytes.NewReader(buf.Bytes()))
	if err != nil {
		t.Fatalf("unexpected error re-parsing serialized output: %v\n--- output ---\n%s", err, buf.String())
	}
	if !reflect.DeepEqual(withoutWritten(reparsed), states) {
		t.Errorf("round trip did not produce an equivalent structure.\n--- original ---\n%+v\n--- reparsed ---\n%+v", states, reparsed)
	}
}

// A StateDef carrying a boolean header field's unevaluated expression text
// (HeaderExprs) round-trips through Serialize/Parse the same way a numeric
// one does: the raw expression is written out verbatim in place of the
// typed field's "1"/"0" formatted value, and re-parsing recovers the same
// HeaderExprs entry with the typed field left at its zero value (false).
// Mirrors TestSerialize_NumericHeaderFieldExpression_RoundTripsThroughParse.
// See item 046.
func TestSerialize_BooleanHeaderFieldExpression_RoundTripsThroughParse(t *testing.T) {
	states := []StateDef{
		{
			Number: 9000,
			Type:   StateTypeStanding,
			HeaderExprs: map[string]string{
				"ctrl":   "0&(var(0):=Cond(parent,var(51)>0,parent,var(51),58))",
				"facep2": "1-(prevstateno=[100,119])",
			},
		},
	}

	var buf bytes.Buffer
	if err := Serialize(&buf, states); err != nil {
		t.Fatalf("unexpected error serializing: %v", err)
	}

	if !strings.Contains(buf.String(), "ctrl = 0&(var(0):=Cond(parent,var(51)>0,parent,var(51),58))") {
		t.Errorf("expected the raw ctrl expression to be written verbatim, got:\n%s", buf.String())
	}
	if !strings.Contains(buf.String(), "facep2 = 1-(prevstateno=[100,119])") {
		t.Errorf("expected the raw facep2 expression to be written verbatim, got:\n%s", buf.String())
	}

	reparsed, err := Parse(bytes.NewReader(buf.Bytes()))
	if err != nil {
		t.Fatalf("unexpected error re-parsing serialized output: %v\n--- output ---\n%s", err, buf.String())
	}
	if !reflect.DeepEqual(withoutWritten(reparsed), states) {
		t.Errorf("round trip did not produce an equivalent structure.\n--- original ---\n%+v\n--- reparsed ---\n%+v", states, reparsed)
	}
}

func TestSerialize_StatedefWithNoControllers_OmitsStateSections(t *testing.T) {
	states := []StateDef{
		{Number: 5, Type: StateTypeStanding},
	}

	var buf bytes.Buffer
	if err := Serialize(&buf, states); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if strings.Contains(buf.String(), "[State ") {
		t.Errorf("expected no [State N] section for a Statedef with no controllers, got:\n%s", buf.String())
	}
}

func TestSerialize_EmptyInput_ProducesEmptyOutput(t *testing.T) {
	var buf bytes.Buffer
	if err := Serialize(&buf, nil); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if buf.Len() != 0 {
		t.Errorf("expected empty output for no StateDefs, got:\n%s", buf.String())
	}
}

func TestSerialize_WriterError_ReturnsWrappedError(t *testing.T) {
	states := []StateDef{{Number: 0, Type: StateTypeStanding}}

	err := Serialize(&failingWriter{}, states)
	if err == nil {
		t.Fatal("expected an error from a failing writer, got nil")
	}
	var target *failingWriterError
	if !errors.As(err, &target) {
		t.Errorf("expected wrapped failingWriterError, got: %v", err)
	}
}

// failingWriterError is a sentinel error type used to verify Serialize wraps
// (rather than discards) the underlying writer's error.
type failingWriterError struct{}

func (e *failingWriterError) Error() string { return "simulated write failure" }

// failingWriter always fails on Write.
type failingWriter struct{}

func (w *failingWriter) Write(p []byte) (int, error) {
	return 0, &failingWriterError{}
}

// withoutWritten drops StateDef.Written, which records the source text's
// written header fields: a fresh Serialize writes every field, so the
// reparsed Written always lists them all (see
// TestSerialize_WritesEveryHeaderField_SoReparsedWrittenListsThemAll).
func withoutWritten(states []StateDef) []StateDef {
	out := slices.Clone(states)
	for i := range out {
		out[i].Written = nil
	}
	return out
}

// Written tells a field written as 0 from one the source left out: Serialize writes the first and not the
// second, because Ikemen GO keeps the fighter's value for an omitted field and sets it for a written one.
func TestSerialize_HeaderFieldsAreWrittenWhenTheModelSaysSo(t *testing.T) {
	read := func(state StateDef) StateDef {
		var buf bytes.Buffer
		if err := Serialize(&buf, []StateDef{state}); err != nil {
			t.Fatal(err)
		}
		reparsed, err := Parse(&buf)
		if err != nil {
			t.Fatal(err)
		}
		return reparsed[0]
	}
	bare := read(StateDef{Number: 20, Type: StateTypeStanding})
	if len(bare.Written) != 0 {
		t.Errorf("a state that sets nothing wrote %v", bare.Written)
	}
	written := read(StateDef{Number: 20, Type: StateTypeStanding, Written: map[string]string{"ctrl": "0", "velset": "1,0"}})
	if written.Written["ctrl"] != "0" || written.Written["velset"] != "1,0" || len(written.Written) != 2 {
		t.Errorf("Written = %v, want ctrl 0 and velset 1,0", written.Written)
	}
	set := read(StateDef{Number: 20, Type: StateTypeStanding, Anim: 200})
	if set.Written["anim"] != "200" || len(set.Written) != 1 {
		t.Errorf("a typed value is written: Written = %v", set.Written)
	}
}

func TestSerialize_TriggerAllAndGroups_AreWrittenAsParsed(t *testing.T) {
	src := "[Statedef 0]\n\n[State 0, a]\ntype = Null\ntriggerall = A\ntrigger1 = B\ntrigger1 = C\ntrigger2 = D\n"
	states, err := Parse(strings.NewReader(src))
	if err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	if err := Serialize(&out, states); err != nil {
		t.Fatal(err)
	}
	want := "triggerall = A\ntrigger1 = B\ntrigger1 = C\ntrigger2 = D\n"
	if !strings.Contains(out.String(), want) {
		t.Fatalf("got %q, want it to contain %q", out.String(), want)
	}
	again, err := Parse(strings.NewReader(out.String()))
	if err != nil || !reflect.DeepEqual(again[0].Controllers[0].TriggerGroups, states[0].Controllers[0].TriggerGroups) ||
		!reflect.DeepEqual(again[0].Controllers[0].TriggerAll, states[0].Controllers[0].TriggerAll) {
		t.Fatalf("groups differ after a round trip: %+v, %v", again, err)
	}
}

func TestSerialize_TriggersChangedByTheEditor_AreWrittenAsNumberedLines(t *testing.T) {
	src := "[Statedef 0]\n\n[State 0, a]\ntype = Null\ntriggerall = A\ntrigger1 = B\n"
	states, _ := Parse(strings.NewReader(src))
	states[0].Controllers[0].Triggers = []string{"X", "Y"} // the lines of the model are stale now
	var out bytes.Buffer
	if err := Serialize(&out, states); err != nil {
		t.Fatal(err)
	}
	if want := "trigger1 = X\ntrigger2 = Y\n"; !strings.Contains(out.String(), want) {
		t.Fatalf("got %q, want it to contain %q", out.String(), want)
	}
}
