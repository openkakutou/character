package zss

import (
	"errors"
	"strings"
	"testing"
	"time"
)

func TestParse_EmptyInput_ReturnsEmptyScript(t *testing.T) {
	script, err := Parse(strings.NewReader(""))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(script.Blocks) != 0 {
		t.Errorf("expected 0 blocks, got %d", len(script.Blocks))
	}
	if script.Preamble != "" {
		t.Errorf("expected empty preamble, got %q", script.Preamble)
	}
}

func TestParse_StatedefBlock_ParsesNumberAndHeaderParams(t *testing.T) {
	src := `[Statedef 200; type: S; physics: N; movetype:A; sprpriority: 2; anim: 200;velSet:0,0;ctrl: 0;]
if AnimElem = 1 {
	mapAdd{map:"chain_5a";value:1}
}
`
	script, err := Parse(strings.NewReader(src))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(script.Blocks) != 1 {
		t.Fatalf("expected 1 block, got %d", len(script.Blocks))
	}

	b := script.Blocks[0]
	if b.Kind != BlockKindStatedef {
		t.Errorf("expected Kind %q, got %q", BlockKindStatedef, b.Kind)
	}
	if b.Number != 200 {
		t.Errorf("expected Number 200, got %d", b.Number)
	}
	wantParams := map[string]string{
		"type":        "S",
		"physics":     "N",
		"movetype":    "A",
		"sprpriority": "2",
		"anim":        "200",
		"velset":      "0,0",
		"ctrl":        "0",
	}
	if len(b.HeaderParams) != len(wantParams) {
		t.Fatalf("expected %d header params, got %d: %v", len(wantParams), len(b.HeaderParams), b.HeaderParams)
	}
	for k, v := range wantParams {
		if got := b.HeaderParams[k]; got != v {
			t.Errorf("header param %q: expected %q, got %q", k, v, got)
		}
	}

	wantBody := "if AnimElem = 1 {\n\tmapAdd{map:\"chain_5a\";value:1}\n}\n"
	if b.Body != wantBody {
		t.Errorf("expected body %q, got %q", wantBody, b.Body)
	}
}

func TestParse_FunctionBlock_ParsesNameParamsAndRet(t *testing.T) {
	src := `[Function AngleConversion(alpha,beta,gamma,delta) xangl,yangl,zangl]
let xangl = 0;
`
	script, err := Parse(strings.NewReader(src))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(script.Blocks) != 1 {
		t.Fatalf("expected 1 block, got %d", len(script.Blocks))
	}

	b := script.Blocks[0]
	if b.Kind != BlockKindFunction {
		t.Errorf("expected Kind %q, got %q", BlockKindFunction, b.Kind)
	}
	if b.Name != "AngleConversion" {
		t.Errorf("expected Name %q, got %q", "AngleConversion", b.Name)
	}
	wantParams := []string{"alpha", "beta", "gamma", "delta"}
	if strings.Join(b.Params, ",") != strings.Join(wantParams, ",") {
		t.Errorf("expected Params %v, got %v", wantParams, b.Params)
	}
	wantRet := []string{"xangl", "yangl", "zangl"}
	if strings.Join(b.Ret, ",") != strings.Join(wantRet, ",") {
		t.Errorf("expected Ret %v, got %v", wantRet, b.Ret)
	}
}

func TestParse_FunctionBlock_NoParamsNoRet_ParsesEmpty(t *testing.T) {
	src := `[Function AirGuardLand()]
helper{stateno: 6721;}
`
	script, err := Parse(strings.NewReader(src))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	b := script.Blocks[0]
	if b.Name != "AirGuardLand" {
		t.Errorf("expected Name %q, got %q", "AirGuardLand", b.Name)
	}
	if len(b.Params) != 0 {
		t.Errorf("expected no Params, got %v", b.Params)
	}
	if len(b.Ret) != 0 {
		t.Errorf("expected no Ret, got %v", b.Ret)
	}
}

func TestParse_ContentBeforeFirstBlock_PreservedAsPreamble(t *testing.T) {
	src := `# Zantei State Script
# Syntax highlighter for Notepad++
#-------------------------------------------------------------------------------
[StateDef 195; type: S; ctrl: 1;]
if time = 0 {
	changeState{value: 0;}
}
`
	script, err := Parse(strings.NewReader(src))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	wantPreamble := "# Zantei State Script\n# Syntax highlighter for Notepad++\n#-------------------------------------------------------------------------------\n"
	if script.Preamble != wantPreamble {
		t.Errorf("expected preamble %q, got %q", wantPreamble, script.Preamble)
	}
	if len(script.Blocks) != 1 {
		t.Fatalf("expected 1 block, got %d", len(script.Blocks))
	}
}

func TestParse_CaseInsensitiveKeywords_StateDefAndLowercaseFunction(t *testing.T) {
	src := `[StateDef 20; type: S; physics: S; sprPriority: 0;]
noop{}
[function changeStates()]
noop{}
`
	script, err := Parse(strings.NewReader(src))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(script.Blocks) != 2 {
		t.Fatalf("expected 2 blocks, got %d", len(script.Blocks))
	}
	if script.Blocks[0].Kind != BlockKindStatedef || script.Blocks[0].Number != 20 {
		t.Errorf("expected first block to be Statedef 20, got %+v", script.Blocks[0])
	}
	if script.Blocks[1].Kind != BlockKindFunction || script.Blocks[1].Name != "changeStates" {
		t.Errorf("expected second block to be Function changeStates, got %+v", script.Blocks[1])
	}
}

func TestParse_MultipleBlocks_BodyStopsAtNextHeader(t *testing.T) {
	src := `[Function CancelNormal() ret]
let ret = 0;
if (stateNo = 100 && AnimElem = 3,>= 2) {
	let ret = 1;
}
[Function CancelSpecial() ret]
let ret = 0;
`
	script, err := Parse(strings.NewReader(src))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(script.Blocks) != 2 {
		t.Fatalf("expected 2 blocks, got %d", len(script.Blocks))
	}
	firstBody := script.Blocks[0].Body
	if strings.Contains(firstBody, "CancelSpecial") {
		t.Errorf("expected first block's body to stop before the second header, got %q", firstBody)
	}
	wantFirstBody := "let ret = 0;\nif (stateNo = 100 && AnimElem = 3,>= 2) {\n\tlet ret = 1;\n}\n"
	if firstBody != wantFirstBody {
		t.Errorf("expected first body %q, got %q", wantFirstBody, firstBody)
	}
}

func TestParse_MalformedBracketLine_ReturnsLineNumberedError(t *testing.T) {
	src := `[Statedef 200; type: S;]
noop{}
[NotAKnownHeader something]
`
	_, err := Parse(strings.NewReader(src))
	if err == nil {
		t.Fatal("expected an error for the unrecognized bracket line, got nil")
	}
	if !strings.Contains(err.Error(), "line 3") {
		t.Errorf("expected error to identify line 3, got: %v", err)
	}
}

// Real .zss files (e.g. Melty Blood Type Lumina's "Akiha_TL", surfaced via a
// corpus scan while implementing this package) sometimes wrap a Statedef
// header's semicolon-separated parameters across several physical lines,
// closing the bracket only on a later line — real Ikemen GO engines
// tolerate this. Parse now recovers it, producing the same Block data a
// single-line header would have.
func TestParse_StatedefHeaderSpanningMultipleLines_ParsesAsOneHeader(t *testing.T) {
	src := `[StateDef 801;
type: S; movetype: A; physics: N; VelSet: 0,0;sprpriority: 0;
anim: 801; poweradd: 0;ctrl: 0;]
if AnimElem = 1 {
	targetPowerAdd{value:25}
}
`
	script, err := Parse(strings.NewReader(src))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(script.Blocks) != 1 {
		t.Fatalf("expected 1 block, got %d", len(script.Blocks))
	}
	b := script.Blocks[0]
	if b.Number != 801 {
		t.Errorf("expected Number 801, got %d", b.Number)
	}
	wantParams := map[string]string{
		"type": "S", "movetype": "A", "physics": "N", "velset": "0,0",
		"sprpriority": "0", "anim": "801", "poweradd": "0", "ctrl": "0",
	}
	for k, v := range wantParams {
		if got := b.HeaderParams[k]; got != v {
			t.Errorf("header param %q: expected %q, got %q", k, v, got)
		}
	}
	if !strings.Contains(b.Body, "targetPowerAdd") {
		t.Errorf("expected body to contain the block's own content, got %q", b.Body)
	}
}

func TestParse_UnterminatedHeader_ReturnsLineNumberedError(t *testing.T) {
	src := `[Statedef 200; type: S;]
noop{}
[Statedef 300; type: S
still no closing bracket
`
	_, err := Parse(strings.NewReader(src))
	if err == nil {
		t.Fatal("expected an error for the unterminated header, got nil")
	}
	if !strings.Contains(err.Error(), "line 3") {
		t.Errorf("expected error to identify line 3 (the header's start), got: %v", err)
	}
}

func TestParse_ReaderError_ReturnsWrappedError(t *testing.T) {
	_, err := Parse(&failingReader{})
	if err == nil {
		t.Fatal("expected an error from a failing reader, got nil")
	}
	var target *failingReaderError
	if !errors.As(err, &target) {
		t.Errorf("expected wrapped failingReaderError, got: %v", err)
	}
}

// failingReaderError is a sentinel error type used to verify Parse wraps
// (rather than discards) the underlying reader's error.
type failingReaderError struct{}

func (e *failingReaderError) Error() string { return "simulated read failure" }

// failingReader always fails on Read.
type failingReader struct{}

func (r *failingReader) Read(p []byte) (int, error) {
	return 0, &failingReaderError{}
}

func TestParse_StatedefWithoutHeaderParams_ParsesWithEmptyParams(t *testing.T) {
	src := `[Statedef 0]
noop{}
`
	script, err := Parse(strings.NewReader(src))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	b := script.Blocks[0]
	if b.Number != 0 {
		t.Errorf("expected Number 0, got %d", b.Number)
	}
	if len(b.HeaderParams) != 0 {
		t.Errorf("expected no header params, got %v", b.HeaderParams)
	}
}

func TestParse_StatedefSymbolicOrRelativeNumber_KeepsRawTokenAndZeroNumber(t *testing.T) {
	cases := []struct {
		name, header, wantRaw string
		wantNumber            int
		wantParams            map[string]string
	}{
		{"const form", "[StateDef const(StateDizzy); type: S; ctrl: 0]", "const(StateDizzy)", 0, map[string]string{"type": "S", "ctrl": "0"}},
		{"relative plus", "[StateDef +1]", "+1", 0, nil},
		{"relative plus zero", "[Statedef +0]", "+0", 0, nil},
		{"mixed-case keyword extra spaces", "[sTaTeDeF   const(X)   ;  anim: 5 ]", "const(X)", 0, map[string]string{"anim": "5"}},
		{"plain integer", "[Statedef 200; type: S]", "", 200, map[string]string{"type": "S"}},
		{"plain negative", "[Statedef -3]", "", -3, nil},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			script, err := Parse(strings.NewReader(c.header + "\nbody\n"))
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			b := script.Blocks[0]
			if b.NumberRaw != c.wantRaw || b.Number != c.wantNumber {
				t.Errorf("got Number=%d NumberRaw=%q, want %d %q", b.Number, b.NumberRaw, c.wantNumber, c.wantRaw)
			}
			if len(b.HeaderParams) != len(c.wantParams) {
				t.Errorf("params = %v, want %v", b.HeaderParams, c.wantParams)
			}
			for k, v := range c.wantParams {
				if b.HeaderParams[k] != v {
					t.Errorf("param %q = %q, want %q", k, b.HeaderParams[k], v)
				}
			}
		})
	}
}

func TestParse_WrappedStatedefWithSymbolicNumber_ParsesRawTokenAndParams(t *testing.T) {
	script, err := Parse(strings.NewReader("[StateDef const(StateDizzy);\ntype: S;\nanim: 7;]\nbody\n"))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	b := script.Blocks[0]
	if b.NumberRaw != "const(StateDizzy)" || b.HeaderParams["type"] != "S" || b.HeaderParams["anim"] != "7" {
		t.Errorf("got %+v", b)
	}
}

func TestParse_StatedefWithoutNumberToken_ReturnsMalformedHeaderError(t *testing.T) {
	for _, header := range []string{"[Statedef]", "[Statedef ; type: S]", "[Statedef  ]"} {
		_, err := Parse(strings.NewReader("# c\n" + header + "\n"))
		if err == nil || !strings.Contains(err.Error(), "line 2") || !strings.Contains(err.Error(), "malformed block header") {
			t.Errorf("%q: expected line-2 malformed block header error, got %v", header, err)
		}
	}
}

func TestParse_StatedefHeaderWithoutSemicolon_KeepsIntegerNumberAndParams(t *testing.T) {
	script, err := Parse(strings.NewReader("[Statedef 5 type: S]\n"))
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	b := script.Blocks[0]
	if b.Number != 5 || b.NumberRaw != "" || b.HeaderParams["type"] != "S" {
		t.Fatalf("got Number=%d NumberRaw=%q params=%v, want 5, \"\", type=S", b.Number, b.NumberRaw, b.HeaderParams)
	}
}

// kfmStandLightPunch is an excerpt of Ikemen GO's kfm_zss/kfm.zss (commit
// 54d4148a): lines 212-222 (state 200's header, each line ending in a "#"
// comment), one body line (224), then lines 279-283 (state 210's header).
const kfmStandLightPunch = `[StateDef 200;
type: S;                              #State-type: S-stand, C-crouch, A-air, L-liedown
movetype: A;                          #Move-type: A-attack, I-idle, H-gethit
physics: S;                           #Physics: S-stand, C-crouch, A-air
juggle: 1;                            #Number of air juggle points move takes
#Commonly-used controllers:
velset: 0, 0;                         #Set velocity (x, y) (Def: no change)
ctrl: 0;                              #Set ctrl (Def: no change)
anim: 200;                            #Change animation (Def: no change)
poweradd: 10;                         #Power to add (Def: 0)
sprpriority: 2;]                      #Set p1's sprite layering priority to 2 (in front)

if animElem = 3 { 
[StateDef 210;
type: S; movetype: A; physics: S;
juggle: 4; poweradd: 30; ctrl: 0;
velset: 0, 0; anim: 210;
sprpriority: -1;]
`

func TestParse_RealKfmStatedefHeaderWithTrailingComments_EndsAtItsOwnBracket(t *testing.T) {
	script, err := Parse(strings.NewReader(kfmStandLightPunch))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(script.Blocks) != 2 {
		t.Fatalf("expected 2 blocks (states 200 and 210), got %d", len(script.Blocks))
	}
	s200 := script.Blocks[0]
	if s200.Number != 200 {
		t.Errorf("expected first block Number 200, got %d", s200.Number)
	}
	want := map[string]string{
		"type": "S", "movetype": "A", "physics": "S", "juggle": "1",
		"velset": "0, 0", "ctrl": "0", "anim": "200", "poweradd": "10", "sprpriority": "2",
	}
	if len(s200.HeaderParams) != len(want) {
		t.Errorf("expected exactly %d header params, got %v", len(want), s200.HeaderParams)
	}
	for k, v := range want {
		if got := s200.HeaderParams[k]; got != v {
			t.Errorf("state 200 header param %q: expected %q, got %q", k, v, got)
		}
	}
	if s200.Body != "\nif animElem = 3 { \n" {
		t.Errorf("state 200 body: got %q", s200.Body)
	}
	if script.Blocks[1].Number != 210 || script.Blocks[1].HeaderParams["anim"] != "210" {
		t.Errorf("expected second block to be state 210 with anim 210, got %+v", script.Blocks[1])
	}
}

func TestParse_CommentHoldingBracketInsideHeader_DoesNotEndHeader(t *testing.T) {
	src := "[StateDef 200; # first [line]\ntype: S; # see [State 210]\nanim: 200;]\nbody\n"
	script, err := Parse(strings.NewReader(src))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(script.Blocks) != 1 {
		t.Fatalf("expected 1 block, got %d", len(script.Blocks))
	}
	got := script.Blocks[0].HeaderParams
	if got["type"] != "S" || got["anim"] != "200" || len(got) != 2 {
		t.Errorf("expected only type/anim header params, got %v", got)
	}
	if script.Blocks[0].Body != "body\n" {
		t.Errorf("expected body %q, got %q", "body\n", script.Blocks[0].Body)
	}
}

func TestParse_HeaderClosedOnlyInsideComment_ReturnsUnterminatedError(t *testing.T) {
	src := "[StateDef 200;\ntype: S; # closed here? ]\n"
	_, err := Parse(strings.NewReader(src))
	if err == nil || !strings.Contains(err.Error(), "line 1") || !strings.Contains(err.Error(), "unterminated") {
		t.Fatalf("expected line-numbered unterminated header error, got %v", err)
	}
}

// A header that never closes takes the rest of the file as its text: that must cost time in proportion
// to the file, not to its square (40,000 lines took 26 s when each line copied the text again).
func TestParse_HeaderThatNeverCloses_IsReadInTimeProportionalToTheFile(t *testing.T) {
	src := "[Statedef 1;\n" + strings.Repeat("type: S;\n", 40000)
	start := time.Now()
	_, err := ParseDocument(strings.NewReader(src))
	if err == nil {
		t.Fatal("want an error for the unterminated header")
	}
	if took := time.Since(start); took > 3*time.Second {
		t.Errorf("took %v", took)
	}
}
