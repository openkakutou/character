package cmd

import (
	"fmt"
	"os"
	"reflect"
	"strings"
	"testing"
)

func TestParse_SampleFixture_ProducesExpectedCommandFile(t *testing.T) {
	f, err := os.Open("testdata/sample.cmd")
	if err != nil {
		t.Fatalf("opening fixture: %v", err)
	}
	defer f.Close()

	file, err := Parse(f)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	wantRemap := map[string]string{"a": "a", "b": "b", "x": "y"}
	if len(file.Remap) != len(wantRemap) {
		t.Fatalf("expected %d Remap entries, got %d: %v", len(wantRemap), len(file.Remap), file.Remap)
	}
	for k, v := range wantRemap {
		if file.Remap[k] != v {
			t.Errorf("Remap[%q]: expected %q, got %q", k, v, file.Remap[k])
		}
	}

	if file.Defaults.Time != 15 {
		t.Errorf("expected Defaults.Time 15, got %d", file.Defaults.Time)
	}
	if file.Defaults.BufferTime != 1 {
		t.Errorf("expected Defaults.BufferTime 1, got %d", file.Defaults.BufferTime)
	}

	if len(file.Commands) != 2 {
		t.Fatalf("expected 2 Commands, got %d: %v", len(file.Commands), file.Commands)
	}
	if file.Commands[0].Name != "a" || file.Commands[0].Input != "a" || file.Commands[0].Time != 1 {
		t.Errorf("Commands[0]: expected {Name: a, Input: a, Time: 1}, got %+v", file.Commands[0])
	}
	if file.Commands[1].Name != "QCF_a" || file.Commands[1].Input != "~D, DF, F, a" {
		t.Errorf("Commands[1]: expected {Name: QCF_a, Input: \"~D, DF, F, a\"}, got %+v", file.Commands[1])
	}
	// Commands[1] never set its own time; it must stay at zero rather than
	// inheriting Defaults.Time — resolving that fallback is a consumer's
	// concern, not Parse's.
	if file.Commands[1].Time != 0 {
		t.Errorf("expected Commands[1].Time to stay 0 (unset), got %d", file.Commands[1].Time)
	}

	if len(file.States) != 1 {
		t.Fatalf("expected 1 linked State (Statedef -1), got %d: %v", len(file.States), file.States)
	}
	if file.States[0].Number != -1 {
		t.Errorf("expected the linked state's Number to be -1, got %d", file.States[0].Number)
	}
	if len(file.States[0].Controllers) != 2 {
		t.Fatalf("expected 2 Controllers under Statedef -1, got %d", len(file.States[0].Controllers))
	}
	// The second controller is the actual command-to-state link: its
	// trigger references the Command's Name via the same unevaluated
	// cns.Controller.Triggers mechanism cns.Parse already provides — Parse
	// does not need any dedicated "link" field.
	linkCtrl := file.States[0].Controllers[1]
	if linkCtrl.Type != "ChangeState" {
		t.Errorf("expected linked controller Type ChangeState, got %q", linkCtrl.Type)
	}
	if len(linkCtrl.Triggers) == 0 || !strings.Contains(linkCtrl.Triggers[0], `command = "QCF_a"`) {
		t.Errorf("expected linked controller's first trigger to reference command \"QCF_a\", got %v", linkCtrl.Triggers)
	}
}

func TestParse_NoRemapSection_LeavesRemapNil(t *testing.T) {
	src := `[Defaults]
command.time = 10

[Command]
name = "a"
command = a
`
	file, err := Parse(strings.NewReader(src))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if file.Remap != nil {
		t.Errorf("expected nil Remap when no [Remap] section is present, got %v", file.Remap)
	}
}

func TestParse_CaseInsensitiveKeysAndSections_StillResolve(t *testing.T) {
	// Real MUGEN-authored .cmd files mix key/section case freely
	// (e.g. "Command.Time" vs "command.time", "[COMMAND]" vs "[Command]").
	src := `[COMMAND]
Name = "b"
Command = b
Time = 2
Buffer.Time = 3
`
	file, err := Parse(strings.NewReader(src))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(file.Commands) != 1 {
		t.Fatalf("expected 1 Command, got %d", len(file.Commands))
	}
	got := file.Commands[0]
	if got.Name != "b" || got.Input != "b" || got.Time != 2 || got.BufferTime != 3 {
		t.Errorf("expected {Name: b, Input: b, Time: 2, BufferTime: 3}, got %+v", got)
	}
}

// Real-world input syntax: GGX_chipp's "Command.cmd" (Guilty Gear, Ikemen GO
// corpus) uses charge-then-release notation combining "~" (release), "$"
// (any direction of travel counts), and "+" (simultaneous buttons) in a
// single input string — Parse must store it verbatim, not attempt to
// evaluate or decompose it, mirroring cns.Controller's unevaluated
// Triggers/Parameters.
func TestParse_RealChargeInputSyntax_IsStoredVerbatim(t *testing.T) {
	src := `[Command]
name = "charge_hs"
command = ~$D, /$U, a+b~
time = 15
`
	file, err := Parse(strings.NewReader(src))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(file.Commands) != 1 {
		t.Fatalf("expected 1 Command, got %d", len(file.Commands))
	}
	if file.Commands[0].Input != "~$D, /$U, a+b~" {
		t.Errorf("expected Input to be preserved verbatim, got %q", file.Commands[0].Input)
	}
}

func TestParse_NonKeyValueContentLine_IsIgnoredNotError(t *testing.T) {
	// A decorative separator or truncated leftover key inside a [Command]
	// block is tolerated the same way cns.Parse/def.Parse already tolerate
	// it elsewhere in this repo (no "=" character, so not a valid
	// key=value pair).
	src := `[Command]
;----------------------
name = "a"
------------------------
command = a
`
	file, err := Parse(strings.NewReader(src))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(file.Commands) != 1 || file.Commands[0].Name != "a" || file.Commands[0].Input != "a" {
		t.Errorf("expected the decorative line to be ignored, got %+v", file.Commands)
	}
}

func TestParse_UnrecognizedSection_IsSkippedWithoutAbortingKnownSections(t *testing.T) {
	src := `[SomeUnrelatedSection]
foo = bar

[Command]
name = "a"
command = a
`
	file, err := Parse(strings.NewReader(src))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(file.Commands) != 1 || file.Commands[0].Name != "a" {
		t.Errorf("expected the unrecognized section to be skipped and [Command] still parsed, got %+v", file.Commands)
	}
}

func TestParse_EmptyInput_ReturnsZeroValueCommandFile(t *testing.T) {
	file, err := Parse(strings.NewReader(""))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(file.Commands) != 0 || len(file.Remap) != 0 || len(file.States) != 0 {
		t.Errorf("expected an empty CommandFile, got %+v", file)
	}
}

func TestParse_UnclosedCommandHeader_IsSkippedWithItsLines(t *testing.T) {
	src := "[Command\nname = \"a\"\ncommand = a\n\n[Command]\nname = \"b\"\ncommand = b\n"
	file, err := Parse(strings.NewReader(src))
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if len(file.Commands) != 1 || file.Commands[0].Name != "b" {
		t.Errorf("commands = %+v; want only the closed command b", file.Commands)
	}
}

func TestParse_UnclosedRemapAndDefaultsHeaders_AreSkippedAndEndTheSectionBeforeThem(t *testing.T) {
	src := "[Remap]\nx = y\n[Remap\na = b\n[Defaults\ncommand.time = 5\n[Command]\nname = \"c\"\ncommand = c\n"
	file, err := Parse(strings.NewReader(src))
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if len(file.Remap) != 1 || file.Remap["x"] != "y" {
		t.Errorf("remap = %v; want only x=y", file.Remap)
	}
	if file.Defaults.Time != 0 {
		t.Errorf("defaults time = %d; want 0, the unclosed [Defaults is skipped", file.Defaults.Time)
	}
	if len(file.Commands) != 1 || file.Commands[0].Name != "c" {
		t.Errorf("commands = %+v; want c", file.Commands)
	}
}

func TestParse_ClosedHeaderAfterAnUnclosedOne_StillCountsAsTheFirst(t *testing.T) {
	src := "[Remap\na = b\n[Remap]\nx = y\n"
	file, err := Parse(strings.NewReader(src))
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if len(file.Remap) != 1 || file.Remap["x"] != "y" {
		t.Errorf("remap = %v; want only x=y", file.Remap)
	}
}

// A "[State ...]" header missing its closing "]" is a real-world .cmd
// authoring pattern (the same typo backlog item 042 documented for .cns,
// since a .cmd file's "[Statedef -1]" block shares the exact same syntax)
// — it must not be misreported as a malformed [Command]/[Defaults]/[Remap]
// attempt; cns.Parse (delegated to for the States field) skips it as Ikemen
// GO does (backlog item 098).
func TestParse_StateHeaderMissingClosingBracket_DoesNotErrorInSectionScan(t *testing.T) {
	src := `[Statedef -1]

[State -1, Roll Forward
type = ChangeState
value = 715
trigger1 = command = "holdback"
`
	file, err := Parse(strings.NewReader(src))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(file.States) != 1 || len(file.States[0].Controllers) != 0 {
		t.Fatalf("expected the unclosed [State ...] block to be skipped by cns.Parse, got %+v", file.States)
	}
}

// Real-world .cmd files sometimes omit the "[Statedef -1]" header entirely
// before their "[State ...]" controllers, since -1 is the only Statedef
// number a .cmd file's "always" section can ever use — the header adds
// nothing a reader doesn't already know. Reproduces the exact structure
// found via a 520-file real-character corpus scan (Marvel's "Jean Grey" and
// "Nova"): every "[State -1, ...]" controller sits directly after the last
// "[Command]" block, with no "[Statedef -1]" line anywhere in the file.
// cns.Parse alone rejects this ("[State ...] block found outside of any
// Statedef") since a bare .cns file has no such implicit-numbering
// convention; Parse must compensate before delegating.
func TestParse_MissingImplicitStatedefHeader_IsToleratedForCmdFiles(t *testing.T) {
	src := `[Command]
name = "a"
command = a

[State -1, AI]
type = VarSet
trigger1 = 1
value = 1
`
	file, err := Parse(strings.NewReader(src))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(file.States) != 1 {
		t.Fatalf("expected the implicit Statedef -1 to be recovered as 1 State, got %d: %+v", len(file.States), file.States)
	}
	if file.States[0].Number != -1 {
		t.Errorf("expected the recovered State's Number to be -1, got %d", file.States[0].Number)
	}
	if len(file.States[0].Controllers) != 1 {
		t.Fatalf("expected 1 Controller under the recovered State, got %d", len(file.States[0].Controllers))
	}
}

// A file that already declares "[Statedef -1]" explicitly must not have a
// second, synthetic one injected — that would silently produce two States
// (both numbered -1) instead of one.
func TestParse_ExplicitStatedefHeader_IsNotDuplicated(t *testing.T) {
	src := `[Statedef -1]

[State -1, First]
type = VarSet
trigger1 = 1
value = 1

[State -1, Second]
type = VarSet
trigger1 = 1
value = 2
`
	file, err := Parse(strings.NewReader(src))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(file.States) != 1 {
		t.Fatalf("expected a single Statedef -1 (not duplicated), got %d: %+v", len(file.States), file.States)
	}
	if len(file.States[0].Controllers) != 2 {
		t.Fatalf("expected both [State -1, ...] blocks under the one Statedef, got %d Controllers", len(file.States[0].Controllers))
	}
}

// Ikemen GO skips every line of a .cmd until a real "[Statedef " header
// (compiler.go:7235-7238): RealStates leaves out the synthesized -1 only.
func TestParse_RealStates_LeavesOutOnlyTheSynthesizedState(t *testing.T) {
	stray := "[State -1, a]\ntype = StrayA\ntrigger1 = 1\n\n"
	real := "[Statedef -1]\n\n[State -1, b]\ntype = RealB\ntrigger1 = 1\n"
	for name, tc := range map[string]struct {
		src       string
		wantTypes []string
	}{
		"headerless":      {stray, nil},
		"real header":     {real, []string{"RealB"}},
		"stray then real": {stray + real, []string{"RealB"}},
		"no state at all": {"[Command]\nname = \"a\"\ncommand = a\n", nil},
	} {
		file, err := Parse(strings.NewReader(tc.src))
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		var got []string
		for _, s := range file.RealStates {
			for _, c := range s.Controllers {
				got = append(got, c.Type)
			}
		}
		if strings.Join(got, ",") != strings.Join(tc.wantTypes, ",") {
			t.Errorf("%s: RealStates controllers = %v, want %v", name, got, tc.wantTypes)
		}
	}
}

func TestParse_StrayStateBeforeRealStatedef_StatesKeepsTheSynthesizedStateForDecision026(t *testing.T) {
	src := "[State -1, a]\ntype = StrayA\ntrigger1 = 1\n\n[Statedef -1]\n\n[State -1, b]\ntype = RealB\ntrigger1 = 1\n"
	file, err := Parse(strings.NewReader(src))
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, s := range file.States {
		var types []string
		for _, c := range s.Controllers {
			types = append(types, c.Type)
		}
		got = append(got, fmt.Sprintf("%d:%s", s.Number, strings.Join(types, "+")))
	}
	want := "-1:StrayA,-1:RealB"
	if strings.Join(got, ",") != want {
		t.Errorf("States = %q, want %q (synthesized state, then the real one)", strings.Join(got, ","), want)
	}
}

// Ikemen GO names a section by its header up to the first space
// (SectionName, common.go:862-881) and reads every section whose name starts
// with "command" as a command (compiler.go:8709-8713, commit 54d4148a), so
// "[Command 1]" is a command and "[Remap 1]" is no remap.
func TestParse_SectionNamedCommandAnything_IsACommand(t *testing.T) {
	src := "[Remap 1]\nx = y\n[Command 1]\nname = \"a\"\ncommand = a\n[Commands]\nname = \"b\"\ncommand = b\n"
	got, err := Parse(strings.NewReader(src))
	if err != nil {
		t.Fatal(err)
	}
	want := []Command{{Name: "a", Input: "a"}, {Name: "b", Input: "b"}}
	if !reflect.DeepEqual(got.Commands, want) || got.Remap != nil {
		t.Errorf("Commands = %+v, Remap = %v, want %+v and no remap", got.Commands, got.Remap, want)
	}
}

// Ikemen GO reads only the first [Remap] and [Defaults] (compiler.go:8648,
// 8657, 8696) and keeps a repeated key's first value (IniSection.Parse,
// common.go:1085-1088).
func TestParse_RepeatedSectionsAndKeys_FirstWins(t *testing.T) {
	src := `[Remap]
a = b
a = c
[Remap]
x = y
[Defaults]
command.time = 15
command.time = 30
[Defaults]
command.buffer.time = 4
[Command]
name = "first"
command = a
time = 10
name = "second"
command = b
time = 20
`
	got, err := Parse(strings.NewReader(src))
	if err != nil {
		t.Fatal(err)
	}
	if want := map[string]string{"a": "b"}; !reflect.DeepEqual(got.Remap, want) {
		t.Errorf("Remap = %v, want %v", got.Remap, want)
	}
	if want := (CommandDefaults{Time: 15}); got.Defaults != want {
		t.Errorf("Defaults = %+v, want %+v", got.Defaults, want)
	}
	if want := []Command{{Name: "first", Input: "a", Time: 10}}; !reflect.DeepEqual(got.Commands, want) {
		t.Errorf("Commands = %+v, want %+v", got.Commands, want)
	}
}

// A [Command] reads "time" and "buffer.time" only (compiler.go:8735-8745):
// the [Defaults] spellings "command.time" and "command.buffer.time" are not
// read there.
func TestParse_CommandWithDefaultsSpellings_IgnoresThem(t *testing.T) {
	src := "[Command]\nname = \"a\"\ncommand = a\ncommand.time = 5\ncommand.buffer.time = 2\n"
	got, err := Parse(strings.NewReader(src))
	if err != nil {
		t.Fatal(err)
	}
	if want := []Command{{Name: "a", Input: "a"}}; !reflect.DeepEqual(got.Commands, want) {
		t.Errorf("Commands = %+v, want %+v", got.Commands, want)
	}
}

func TestParse_VarAssignmentWithAnExpressionIndexInTheStatePart_IsSplitOutsideParentheses(t *testing.T) {
	src := "[Statedef -1]\n[State -1, x]\ntype = VarSet\ntrigger1 = 1\nvar(42+(var(42)>=1))=(enemynear,stateno)\n"
	file, err := Parse(strings.NewReader(src))
	if err != nil {
		t.Fatal(err)
	}
	if got := file.States[0].Controllers[0].Parameters["var(42+(var(42)>=1))"]; got != "(enemynear,stateno)" {
		t.Errorf("Parameters = %q; want the var assignment under its full key", file.States[0].Controllers[0].Parameters)
	}
}
