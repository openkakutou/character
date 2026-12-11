package air

import (
	"bytes"
	"errors"
	"slices"
	"strings"
	"testing"
)

func TestParse_MultiActionSample_ProducesExpectedAnimations(t *testing.T) {
	src := `[Begin Action 200]
Clsn2Default: 1
 Clsn2[0] = -6,-92,6,0
0,0, 0,0, 5
0,1, 5,-2, 4, H
Clsn1: 1
 Clsn1[0] = -3,-73,15,-1
0,2, 0,0, 3, , A
Loopstart
0,3, 0,0, 6

[Begin Action 201]
0,0, 0,0, 10, HV, AS
`

	animations, err := Parse(strings.NewReader(src))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(animations) != 2 {
		t.Fatalf("expected 2 animations, got %d", len(animations))
	}

	a0 := animations[0]
	if a0.Number != 200 {
		t.Errorf("expected action number 200, got %d", a0.Number)
	}
	if len(a0.Frames) != 4 {
		t.Fatalf("expected 4 frames in action 200, got %d", len(a0.Frames))
	}
	// Loopstart appeared right before the 4th frame line (index 3).
	if a0.LoopStart != 3 {
		t.Errorf("expected LoopStart 3, got %d", a0.LoopStart)
	}

	defaultClsn2 := []ClsnBox{{Left: -6, Top: -92, Right: 6, Bottom: 0}}

	f0 := a0.Frames[0]
	want0 := Frame{Group: 0, Image: 0, X: 0, Y: 0, Time: 5, Flip: FlipNone, Blend: "", Clsn2: defaultClsn2}
	if f0.Group != want0.Group || f0.Image != want0.Image || f0.X != want0.X || f0.Y != want0.Y || f0.Time != want0.Time {
		t.Errorf("frame 0: expected %+v, got %+v", want0, f0)
	}
	if f0.Flip != FlipNone || f0.Blend != "" {
		t.Errorf("frame 0: expected no flip/blend, got Flip=%q Blend=%q", f0.Flip, f0.Blend)
	}
	if len(f0.Clsn2) != 1 || f0.Clsn2[0] != defaultClsn2[0] {
		t.Errorf("frame 0: expected default Clsn2 %+v, got %+v", defaultClsn2, f0.Clsn2)
	}
	if len(f0.Clsn1) != 0 {
		t.Errorf("frame 0: expected no Clsn1 boxes, got %+v", f0.Clsn1)
	}

	f1 := a0.Frames[1]
	if f1.Group != 0 || f1.Image != 1 || f1.X != 5 || f1.Y != -2 || f1.Time != 4 {
		t.Errorf("frame 1: unexpected geometry, got %+v", f1)
	}
	if f1.Flip != FlipH {
		t.Errorf("frame 1: expected FlipH, got %q", f1.Flip)
	}
	if f1.Blend != "" {
		t.Errorf("frame 1: expected no blend, got %q", f1.Blend)
	}
	if len(f1.Clsn2) != 1 || f1.Clsn2[0] != defaultClsn2[0] {
		t.Errorf("frame 1: expected the Clsn2Default to still apply, got %+v", f1.Clsn2)
	}

	f2 := a0.Frames[2]
	if f2.Group != 0 || f2.Image != 2 || f2.Time != 3 {
		t.Errorf("frame 2: unexpected geometry, got %+v", f2)
	}
	if f2.Flip != FlipNone {
		t.Errorf("frame 2: expected FlipNone (blank flip field), got %q", f2.Flip)
	}
	if f2.Blend != BlendMode("A") {
		t.Errorf("frame 2: expected blend \"A\", got %q", f2.Blend)
	}
	wantClsn1 := ClsnBox{Left: -3, Top: -73, Right: 15, Bottom: -1}
	if len(f2.Clsn1) != 1 || f2.Clsn1[0] != wantClsn1 {
		t.Errorf("frame 2: expected Clsn1 override %+v, got %+v", wantClsn1, f2.Clsn1)
	}
	if len(f2.Clsn2) != 1 || f2.Clsn2[0] != defaultClsn2[0] {
		t.Errorf("frame 2: expected the Clsn2Default to still apply, got %+v", f2.Clsn2)
	}

	f3 := a0.Frames[3]
	if f3.Group != 0 || f3.Image != 3 || f3.Time != 6 {
		t.Errorf("frame 3: unexpected geometry, got %+v", f3)
	}
	if len(f3.Clsn1) != 0 {
		t.Errorf("frame 3: expected the one-shot Clsn1 override from frame 2 not to carry over, got %+v", f3.Clsn1)
	}
	if len(f3.Clsn2) != 1 || f3.Clsn2[0] != defaultClsn2[0] {
		t.Errorf("frame 3: expected the Clsn2Default to still apply, got %+v", f3.Clsn2)
	}

	a1 := animations[1]
	if a1.Number != 201 {
		t.Errorf("expected action number 201, got %d", a1.Number)
	}
	if a1.LoopStart != 0 {
		t.Errorf("expected LoopStart 0 (no Loopstart marker), got %d", a1.LoopStart)
	}
	if len(a1.Frames) != 1 {
		t.Fatalf("expected 1 frame in action 201, got %d", len(a1.Frames))
	}
	g1 := a1.Frames[0]
	if g1.Time != 10 {
		t.Errorf("expected time 10, got %d", g1.Time)
	}
	if g1.Flip != FlipHV {
		t.Errorf("expected FlipHV, got %q", g1.Flip)
	}
	if g1.Blend != BlendMode("AS") {
		t.Errorf("expected blend \"AS\", got %q", g1.Blend)
	}
	if len(g1.Clsn1) != 0 || len(g1.Clsn2) != 0 {
		t.Errorf("expected action 201 to start with no inherited Clsn boxes from action 200, got Clsn1=%+v Clsn2=%+v", g1.Clsn1, g1.Clsn2)
	}
}

func TestParse_ActionWithNoFrames_ProducesEmptyAnimation(t *testing.T) {
	src := "[Begin Action 5]\n"

	animations, err := Parse(strings.NewReader(src))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(animations) != 1 {
		t.Fatalf("expected 1 animation, got %d", len(animations))
	}
	if animations[0].Number != 5 {
		t.Errorf("expected action number 5, got %d", animations[0].Number)
	}
	if len(animations[0].Frames) != 0 {
		t.Errorf("expected no frames, got %d", len(animations[0].Frames))
	}
	if animations[0].LoopStart != 0 {
		t.Errorf("expected LoopStart 0, got %d", animations[0].LoopStart)
	}
}

func TestParse_MultipleDefaultClsnBoxes_PreservesDeclarationOrder(t *testing.T) {
	src := `[Begin Action 0]
Clsn2Default: 2
 Clsn2[0] = -1,-2,3,4
 Clsn2[1] = -5,-6,7,8
0,0, 0,0, 1
`

	animations, err := Parse(strings.NewReader(src))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(animations) != 1 {
		t.Fatalf("expected 1 animation, got %d", len(animations))
	}
	frames := animations[0].Frames
	if len(frames) != 1 {
		t.Fatalf("expected 1 frame, got %d", len(frames))
	}
	got := frames[0].Clsn2
	want := []ClsnBox{
		{Left: -1, Top: -2, Right: 3, Bottom: 4},
		{Left: -5, Top: -6, Right: 7, Bottom: 8},
	}
	if len(got) != 2 || got[0] != want[0] || got[1] != want[1] {
		t.Errorf("expected Clsn2 boxes %+v in declaration order, got %+v", want, got)
	}
}

func TestParse_MisspelledClsnDefaultKeyword_ToleratedAsDefault(t *testing.T) {
	src := `[Begin Action 0]
Clsn2deault: 1
 Clsn2[0] = -38,-125,36,-14
0,0, 0,0, 1
`

	animations, err := Parse(strings.NewReader(src))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(animations) != 1 {
		t.Fatalf("expected 1 animation, got %d", len(animations))
	}
	frames := animations[0].Frames
	if len(frames) != 1 {
		t.Fatalf("expected 1 frame, got %d", len(frames))
	}
	got := frames[0].Clsn2
	want := []ClsnBox{{Left: -38, Top: -125, Right: 36, Bottom: -14}}
	if len(got) != 1 || got[0] != want[0] {
		t.Errorf("expected Clsn2 boxes %+v from misspelled default declaration, got %+v", want, got)
	}
}

func TestParse_FrameLineWithOnlyBlendField_LeavesFlipAsNone(t *testing.T) {
	src := "[Begin Action 0]\n0,0, 0,0, 1, , S\n"

	animations, err := Parse(strings.NewReader(src))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	f := animations[0].Frames[0]
	if f.Flip != FlipNone {
		t.Errorf("expected FlipNone when the flip field is blank, got %q", f.Flip)
	}
	if f.Blend != BlendMode("S") {
		t.Errorf("expected blend \"S\", got %q", f.Blend)
	}
}

func TestParse_FrameLineWithoutOptionalFields_DefaultsFlipAndBlend(t *testing.T) {
	src := "[Begin Action 0]\n1,2, 10,-20, 7\n"

	animations, err := Parse(strings.NewReader(src))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	f := animations[0].Frames[0]
	if f.Group != 1 || f.Image != 2 || f.X != 10 || f.Y != -20 || f.Time != 7 {
		t.Errorf("unexpected frame geometry: %+v", f)
	}
	if f.Flip != FlipNone {
		t.Errorf("expected FlipNone by default, got %q", f.Flip)
	}
	if f.Blend != "" {
		t.Errorf("expected empty Blend by default, got %q", f.Blend)
	}
}

// errReader is an io.Reader that always fails, used to exercise Parse's
// error path when the underlying source cannot be read at all.
type errReader struct{}

func (errReader) Read(_ []byte) (int, error) {
	return 0, errors.New("simulated read failure")
}

func TestParse_ReaderFailure_ReturnsErrorNotPanic(t *testing.T) {
	_, err := Parse(errReader{})
	if err == nil {
		t.Fatal("expected an error when the underlying reader fails, got nil")
	}
}

func TestParse_EmptyFile_ReturnsEmptyResultWithoutError(t *testing.T) {
	animations, err := Parse(strings.NewReader(""))
	if err != nil {
		t.Fatalf("expected no error for an empty file, got: %v", err)
	}
	if len(animations) != 0 {
		t.Errorf("expected an empty result for an empty file, got %d animations", len(animations))
	}
}

func TestParse_CommentLines_AreIgnoredAroundValidData(t *testing.T) {
	src := `; this whole action is a walk cycle
[Begin Action 0]
; the first frame holds the idle pose
0,0, 0,0, 5 ; trailing comment after a frame line
0,1, 3,-2, 4
`

	animations, err := Parse(strings.NewReader(src))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(animations) != 1 {
		t.Fatalf("expected 1 animation, got %d", len(animations))
	}
	frames := animations[0].Frames
	if len(frames) != 2 {
		t.Fatalf("expected 2 frames, got %d", len(frames))
	}
	if frames[0].Group != 0 || frames[0].Image != 0 || frames[0].X != 0 || frames[0].Y != 0 || frames[0].Time != 5 {
		t.Errorf("frame 0: expected trailing comment to be stripped, got %+v", frames[0])
	}
	if frames[1].Group != 0 || frames[1].Image != 1 || frames[1].X != 3 || frames[1].Y != -2 || frames[1].Time != 4 {
		t.Errorf("frame 1: unexpected geometry, got %+v", frames[1])
	}
}

func TestParse_CommentOnlyFile_ReturnsEmptyResultWithoutError(t *testing.T) {
	src := "; nothing but comments here\n; still nothing\n"

	animations, err := Parse(strings.NewReader(src))
	if err != nil {
		t.Fatalf("expected no error for a comment-only file, got: %v", err)
	}
	if len(animations) != 0 {
		t.Errorf("expected an empty result, got %d animations", len(animations))
	}
}

func TestParse_EmbeddedStatedefBlock_IsToleratedAndSurroundingActionsAreParsed(t *testing.T) {
	// Mirrors a real-world .air file (One Piece "Luffy") that carries a
	// "[Statedef N]" block with its own "[State ...]" sub-blocks embedded
	// between two normal animation actions — item 055.
	src := "[Begin Action 0]\n" +
		"0,0, 0,0, 8\n" +
		"\n" +
		";Blast Shell Explode\n" +
		"[Statedef 1060]\n" +
		"type    = A\n" +
		"movetype= A\n" +
		"\n" +
		"[State 200, a]\n" +
		"type = ChangeAnim\n" +
		"triggerall = prevstateno != 9000\n" +
		"trigger1 = time = 0\n" +
		"value = 2018\n" +
		"\n" +
		"[State Destroy]\n" +
		"type = DestroySelf\n" +
		"trigger1 = AnimTime = 0\n" +
		"\n" +
		"[Begin Action 1]\n" +
		"-1,0, 0,0, 10\n"

	animations, err := Parse(strings.NewReader(src))
	if err != nil {
		t.Fatalf("expected no error, got: %v", err)
	}

	if len(animations) != 2 {
		t.Fatalf("expected 2 animations, got %d", len(animations))
	}

	if animations[0].Number != 0 {
		t.Errorf("expected first animation number 0, got %d", animations[0].Number)
	}
	if len(animations[0].Frames) != 1 {
		t.Fatalf("expected action 0 to have 1 frame, got %d", len(animations[0].Frames))
	}
	if got := animations[0].Frames[0]; got.Group != 0 || got.Image != 0 || got.Time != 8 {
		t.Errorf("unexpected frame for action 0: %+v", got)
	}

	if animations[1].Number != 1 {
		t.Errorf("expected second animation number 1, got %d", animations[1].Number)
	}
	if len(animations[1].Frames) != 1 {
		t.Fatalf("expected action 1 to have 1 frame, got %d", len(animations[1].Frames))
	}
	if got := animations[1].Frames[0]; !got.IsBlank() || got.Time != 10 {
		t.Errorf("unexpected frame for action 1: %+v", got)
	}
}

// actionNumbers returns the action numbers of animations, in order.
func actionNumbers(animations []Animation) []int {
	numbers := []int{}
	for _, a := range animations {
		numbers = append(numbers, a.Number)
	}
	return numbers
}

func TestParse_MalformedActionHeaderAsFirstLine_IsSkippedWithItsFrames(t *testing.T) {
	src := "[Begin Action]\n0,0, 0,0, 1\n[Begin Action 4]\n1,0, 0,0, 2\n"

	animations, err := Parse(strings.NewReader(src))
	if err != nil {
		t.Fatalf("expected no error, got: %v", err)
	}
	if got := actionNumbers(animations); !slices.Equal(got, []int{4}) {
		t.Fatalf("expected only action 4, got %v", got)
	}
	if len(animations[0].Frames) != 1 || animations[0].Frames[0].Group != 1 {
		t.Errorf("unexpected frames for action 4: %+v", animations[0].Frames)
	}
}

func TestParse_RealGokuBrokenHeaderLineMidFile_IsSkippedAndNextActionParses(t *testing.T) {
	// Songoku_US.air line 42900 of the real corpus, CRLF endings. Ikemen GO
	// loads the file: the line is no header, so it ends action 0 and the
	// frames after it belong to no action.
	src := "[Begin Action 0]\r\n0,0, 0,0, 1\r\n" +
		"[Begin   Clsn1[0] = -652, -692, 623, 335\r\n" +
		"9,9, 0,0, 7\r\n" +
		"[Begin Action 1]\r\n2,0, 0,0, 3\r\n"

	animations, err := Parse(strings.NewReader(src))
	if err != nil {
		t.Fatalf("expected no error, got: %v", err)
	}
	if got := actionNumbers(animations); !slices.Equal(got, []int{0, 1}) {
		t.Fatalf("expected actions [0 1], got %v", got)
	}
	if len(animations[0].Frames) != 1 || animations[0].Frames[0].Group != 0 {
		t.Errorf("action 0 must keep only its frame before the broken line, got %+v", animations[0].Frames)
	}
	if len(animations[1].Frames) != 1 || animations[1].Frames[0].Group != 2 {
		t.Errorf("unexpected frames for action 1: %+v", animations[1].Frames)
	}
}

func TestParse_ActionHeaderForms_FollowIkemenSectionRules(t *testing.T) {
	cases := []struct {
		name   string
		header string
		want   []int // action numbers parsed from header + one frame
	}{
		{"non-numeric number reads as 0", "[Begin Action abc]", []int{0}},
		{"number followed by words reads leading digits", "[Begin Action 12 Up]", []int{12}},
		{"negative number", "[Begin Action -3]", []int{-3}},
		{"trailing comment after the bracket", "[Begin Action 7] ; comment", []int{7}},
		{"mixed case keywords", "[BEGIN action 8]", []int{8}},
		{"text after the closing bracket is not a header", "[Begin Action 5] trailing", nil},
		{"space after the opening bracket is not a header", "[ Begin Action 5]", nil},
		{"double space between Begin and Action is not a header", "[Begin  Action 5]", nil},
		{"double space between Action and number is a header", "[Begin Action  5]", []int{5}},
		{"missing Action keyword is not a header", "[Begin Foo]", nil},
		{"bare Begin is not a header", "[Begin]", nil},
		{"Begin without a number after Action", "[Begin Action]", nil},
		{"unclosed bracket is not a header", "[Begin Action 5", nil},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			src := c.header + "\n0,0, 0,0, 1\n"
			animations, err := Parse(strings.NewReader(src))
			if err != nil {
				t.Fatalf("expected no error, got: %v", err)
			}
			got := actionNumbers(animations)
			want := c.want
			if want == nil {
				want = []int{}
			}
			if !slices.Equal(got, want) {
				t.Errorf("header %q: expected actions %v, got %v", c.header, want, got)
			}
		})
	}
}

func TestParseDocument_BrokenAndOddHeaders_RoundTripByteExact(t *testing.T) {
	src := "[Begin Action 0]\r\n0,0, 0,0, 1\r\n" +
		"[Begin   Clsn1[0] = -652, -692, 623, 335\r\n" +
		"9,9, 0,0, 7\r\n" +
		"; note\r\n[Begin Action 5] trailing\r\n" +
		"[Begin Action abc] ; zero\r\n1,0, 0,0, 2\r\n"

	doc, err := ParseDocument(strings.NewReader(src))
	if err != nil {
		t.Fatalf("ParseDocument: %v", err)
	}
	if got := actionNumbers(doc.Animations); !slices.Equal(got, []int{0, 0}) {
		t.Errorf("expected actions [0 0], got %v", got)
	}
	var buf bytes.Buffer
	if err := doc.Serialize(&buf); err != nil {
		t.Fatalf("Serialize: %v", err)
	}
	if buf.String() != src {
		t.Errorf("Serialize not byte exact:\ngot  %q\nwant %q", buf.String(), src)
	}
	buf.Reset()
	if err := doc.SerializeEdited(&buf, doc.Animations); err != nil {
		t.Fatalf("SerializeEdited: %v", err)
	}
	if buf.String() != src {
		t.Errorf("SerializeEdited not byte exact:\ngot  %q\nwant %q", buf.String(), src)
	}
}

func TestParse_FrameLineFieldWithTrailingGarbageAfterLeadingInteger_UsesLeadingInteger(t *testing.T) {
	// Real-world value found verbatim, copy-pasted across 14 otherwise
	// unrelated real characters (item 048): the Image field has a valid
	// leading integer (143) followed by non-numeric trailing content ("
	// 0"). Real MUGEN/Ikemen engines tolerate this via a C-style
	// leading-integer-prefix scan rather than strict whole-field parsing.
	src := "[Begin Action 0]\n18765, 143 0, 0, 2 ,,A\n"

	animations, err := Parse(strings.NewReader(src))
	if err != nil {
		t.Fatalf("unexpected error parsing a frame line with trailing garbage after a leading integer: %v", err)
	}
	if len(animations[0].Frames) != 1 {
		t.Fatalf("expected 1 frame, got %d", len(animations[0].Frames))
	}
	f := animations[0].Frames[0]
	if f.Group != 18765 || f.Image != 143 {
		t.Errorf("expected Group 18765 and Image 143 (leading integer only), got Group %d Image %d", f.Group, f.Image)
	}
	if f.X != 0 || f.Y != 2 {
		t.Errorf("expected X 0 and Y 2, got X %d Y %d", f.X, f.Y)
	}
}

func TestParse_GroupIndexMoreNegativeThanMinusOne_ParsedAsBlankSentinel(t *testing.T) {
	src := "[Begin Action 0]\n-2,0, 0,0, 5\n"

	animations, err := Parse(strings.NewReader(src))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	f := animations[0].Frames[0]
	if f.Group != -2 || f.Image != 0 {
		t.Errorf("expected Group -2 and Image 0, got Group %d Image %d", f.Group, f.Image)
	}
	if !f.IsBlank() {
		t.Errorf("expected IsBlank true for a negative Group, got false")
	}
}

func TestParse_ImageIndexMoreNegativeThanMinusOne_ParsedAsBlankSentinel(t *testing.T) {
	src := "[Begin Action 0]\n0,-2, 0,0, 5\n"

	animations, err := Parse(strings.NewReader(src))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	f := animations[0].Frames[0]
	if f.Group != 0 || f.Image != -2 {
		t.Errorf("expected Group 0 and Image -2, got Group %d Image %d", f.Group, f.Image)
	}
	if !f.IsBlank() {
		t.Errorf("expected IsBlank true for a negative Image, got false")
	}
}

func TestParse_BlankFrameSentinel_BothFieldsMinusOne_ParsedSuccessfully(t *testing.T) {
	src := "[Begin Action 0]\n-1,-1, 0,0, 5\n"

	animations, err := Parse(strings.NewReader(src))
	if err != nil {
		t.Fatalf("unexpected error parsing the -1,-1 sentinel: %v", err)
	}
	if len(animations[0].Frames) != 1 {
		t.Fatalf("expected 1 frame, got %d", len(animations[0].Frames))
	}
	f := animations[0].Frames[0]
	if f.Group != -1 || f.Image != -1 {
		t.Errorf("expected Group -1 and Image -1, got Group %d Image %d", f.Group, f.Image)
	}
	if !f.IsBlank() {
		t.Errorf("expected the parsed frame to report IsBlank true")
	}
	if f.X != 0 || f.Y != 0 || f.Time != 5 {
		t.Errorf("expected the rest of the frame to still be parsed, got %+v", f)
	}
}

func TestParse_BlankFrameSentinel_OnlyGroupMinusOne_ParsedSuccessfully(t *testing.T) {
	src := "[Begin Action 0]\n-1,3, 0,0, 5\n"

	animations, err := Parse(strings.NewReader(src))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	f := animations[0].Frames[0]
	if f.Group != -1 || f.Image != 3 {
		t.Errorf("expected Group -1 and Image 3, got Group %d Image %d", f.Group, f.Image)
	}
}

func TestParse_BlankFrameSentinel_OnlyImageMinusOne_ParsedSuccessfully(t *testing.T) {
	src := "[Begin Action 0]\n3,-1, 0,0, 5\n"

	animations, err := Parse(strings.NewReader(src))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	f := animations[0].Frames[0]
	if f.Group != 3 || f.Image != -1 {
		t.Errorf("expected Group 3 and Image -1, got Group %d Image %d", f.Group, f.Image)
	}
}

func TestParse_NegativeXYAndTime_AreStillAccepted(t *testing.T) {
	src := "[Begin Action 0]\n0,0, -5,-10, -1\n"

	animations, err := Parse(strings.NewReader(src))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	f := animations[0].Frames[0]
	if f.X != -5 || f.Y != -10 || f.Time != -1 {
		t.Errorf("expected negative X/Y/Time to be accepted, got %+v", f)
	}
}

// Reproduces the real .air file layout found in Ragna (BlazBlue, an Ikemen
// GO character): "Interpolate Blend"/"Interpolate Scale"/"Interpolate
// Angle" marker lines sit between two frame lines, describing a smooth
// transition of that property across the animation. air.Parse must
// recognize and skip them rather than misreading them as a malformed frame
// line (see item 045).
func TestParse_RealRagnaInterpolateSequence_ParsedSuccessfully(t *testing.T) {
	src := "[Begin Action 6009]\n" +
		"6010,50,0,0,12,,A, 0.5,0.5, 1\n" +
		"Interpolate Blend\n" +
		"Interpolate Scale\n" +
		"Interpolate Angle\n" +
		"6010,50,0,0,1,,AS0D256, 1.5,1.5, -4\n"

	animations, err := Parse(strings.NewReader(src))
	if err != nil {
		t.Fatalf("unexpected error parsing a real-world Interpolate directive sequence: %v", err)
	}
	frames := animations[0].Frames
	if len(frames) != 2 {
		t.Fatalf("expected 2 frames (Interpolate lines produce no frame), got %d", len(frames))
	}
	if frames[0].Image != 50 || frames[1].Image != 50 {
		t.Errorf("expected both surrounding frame lines to still parse correctly, got %+v / %+v", frames[0], frames[1])
	}
}

// Each of the four documented Ikemen GO Interpolate directive keywords must
// be recognized on its own, standing alone between two frame lines.
func TestParse_EachInterpolateDirectiveKeyword_IsIgnored(t *testing.T) {
	for _, keyword := range []string{"Interpolate Offset", "Interpolate Blend", "Interpolate Scale", "Interpolate Angle"} {
		t.Run(keyword, func(t *testing.T) {
			src := "[Begin Action 0]\n0,0, 0,0, 5\n" + keyword + "\n0,1, 0,0, 5\n"

			animations, err := Parse(strings.NewReader(src))
			if err != nil {
				t.Fatalf("unexpected error for directive %q: %v", keyword, err)
			}
			if len(animations[0].Frames) != 2 {
				t.Fatalf("expected 2 frames, got %d", len(animations[0].Frames))
			}
		})
	}
}

// Reproduces a real .air file (Bardock, from a community MUGEN character)
// which widely uses Group -1 with a varying, more-negative-than -1 Image
// (-1,0 / -1,-1 / -1,-2 / -1,-3 / -1,-4 / -1,-5, one per frame in the same
// action) as its blank-frame convention. Real MUGEN/Ikemen engines treat
// any negative Group as "no sprite shown", regardless of Image's value.
func TestParse_RealBardockBlankFrameSequence_ParsedSuccessfully(t *testing.T) {
	src := "[Begin Action 5900]\n" +
		"-1,0, 0,0, 2\n" +
		"-1,-1, 0,0, 1\n" +
		"-1,-2, 0,0, 1\n" +
		"-1,-3, 0,0, 1\n" +
		"-1,-4, 0,0, 1,, A\n" +
		"-1,-5, 0,0, 1,, A\n"

	animations, err := Parse(strings.NewReader(src))
	if err != nil {
		t.Fatalf("unexpected error parsing a real-world blank-frame sequence: %v", err)
	}
	frames := animations[0].Frames
	if len(frames) != 6 {
		t.Fatalf("expected 6 frames, got %d", len(frames))
	}
	wantImages := []int{0, -1, -2, -3, -4, -5}
	for i, want := range wantImages {
		f := frames[i]
		if f.Group != -1 || f.Image != want {
			t.Errorf("frame %d: expected Group -1 Image %d, got Group %d Image %d", i, want, f.Group, f.Image)
		}
		if !f.IsBlank() {
			t.Errorf("frame %d: expected IsBlank true for Group -1 Image %d", i, want)
		}
	}
}

// Reproduces a real .air file (King of Fighters "Mai (98)", from a real
// character corpus) which has a space between the Clsn1/Clsn2 keyword and
// its "[index]" bracket. Real MUGEN/Ikemen engines tolerate this; this
// parser previously rejected it as a malformed Clsn box line.
func TestParse_ClsnBoxLineWithSpaceBeforeBracket_ParsedSuccessfully(t *testing.T) {
	src := "[Begin Action 0]\n" +
		"Clsn2: 1\n" +
		" Clsn2 [0] = -17, -97, 18, 2\n" +
		"0,0, 0,0, 5\n"

	animations, err := Parse(strings.NewReader(src))
	if err != nil {
		t.Fatalf("unexpected error parsing a Clsn box line with a space before the bracket: %v", err)
	}
	want := ClsnBox{Left: -17, Top: -97, Right: 18, Bottom: 2}
	got := animations[0].Frames[0].Clsn2
	if len(got) != 1 || got[0] != want {
		t.Errorf("expected Clsn2 box %+v, got %+v", want, got)
	}
}

// Reproduces a real .air file (King of Fighters "Mai (98)", from a real
// character corpus) which uses a line starting with ':' instead of the
// standard ';' as an ad-hoc comment between two actions (found at 98Mai.air
// line 2445). This parser previously misread it as an attempted, malformed
// frame line. Real MUGEN/Ikemen engines don't treat ':' as a comment marker
// either, but they silently ignore any content line that doesn't start with
// a digit or '-' (the only characters that can start a real frame line)
// rather than erroring on it — recognizing this specific ':'-prefixed
// pattern as a comment-like line produces the same observable result (item
// 054).
func TestParse_ColonPrefixedLine_TreatedAsComment(t *testing.T) {
	src := "[Begin Action 0]\n" +
		"0,0, 0,0, 5\n" +
		": Kagerou No Mai (RBS version)\n" +
		"[Begin Action 1]\n" +
		"0,1, 0,0, 4\n"

	animations, err := Parse(strings.NewReader(src))
	if err != nil {
		t.Fatalf("unexpected error parsing a ':'-prefixed comment-like line: %v", err)
	}
	if len(animations) != 2 {
		t.Fatalf("expected 2 animations, got %d", len(animations))
	}
	if len(animations[0].Frames) != 1 {
		t.Fatalf("expected 1 frame in action 0, got %d", len(animations[0].Frames))
	}
	if animations[0].Frames[0].Image != 0 {
		t.Errorf("expected action 0's frame to still parse correctly, got %+v", animations[0].Frames[0])
	}
	if len(animations[1].Frames) != 1 {
		t.Fatalf("expected 1 frame in action 1, got %d", len(animations[1].Frames))
	}
	if animations[1].Frames[0].Image != 1 {
		t.Errorf("expected action 1's frame to still parse correctly, got %+v", animations[1].Frames[0])
	}
}

// Ikemen GO's readClsn (anim.go:469-566) stops at a box line with fewer
// than four values, warns, and keeps the action: the frame after it still
// loads, without that box.
func TestParse_ClsnBoxLineWithMissingCoordinate_IsDroppedNotFatal(t *testing.T) {
	src := "[Begin Action 0]\n" +
		"Clsn2: 1\n" +
		" Clsn2[0] = -17, -97, 18\n" +
		"0,0, 0,0, 5\n"

	animations, err := Parse(strings.NewReader(src))
	if err != nil {
		t.Fatal(err)
	}
	if len(animations) != 1 || len(animations[0].Frames) != 1 || len(animations[0].Frames[0].Clsn2) != 0 {
		t.Errorf("animations = %+v, want one frame without boxes", animations)
	}
}

// readClsn accepts any line starting "Clsn" with an "=": Blanka (SFA)'s
// "Clsn[0]=-35,-42,36,4" has no 1 or 2; the [n] places a box, blank lines
// between boxes are skipped and numbers are read as Atoi does.
func TestParse_ClsnBoxLinesAsIkemenGOReadsThem(t *testing.T) {
	src := "[Begin Action 100]\n" +
		"Clsn2: 3\n" +
		"Clsn[1]=-25,-71,41,-33\n" +
		"\n" +
		"Clsn[0]=-35,-42,36,4\n" +
		"clsn2 = 1.5, 2x, 3, 4\n" +
		"10,0,0,0,2\n"

	animations, err := Parse(strings.NewReader(src))
	if err != nil {
		t.Fatal(err)
	}
	got := animations[0].Frames[0].Clsn2
	want := []ClsnBox{{-35, -42, 36, 4}, {-25, -71, 41, -33}, {1, 2, 3, 4}}
	if len(got) != 3 || got[0] != want[0] || got[1] != want[1] || got[2] != want[2] {
		t.Errorf("boxes = %+v, want %+v", got, want)
	}
}

// Fewer box lines than declared: the boxes found are kept, the frame line
// after them is read as a frame.
func TestParse_FewerClsnBoxesThanDeclared(t *testing.T) {
	src := "[Begin Action 0]\n" +
		"Clsn1: 2\n" +
		"Clsn1[0] = 1, 2, 3, 4\n" +
		"5,6, 0,0, 7\n"

	animations, err := Parse(strings.NewReader(src))
	if err != nil {
		t.Fatal(err)
	}
	fr := animations[0].Frames
	if len(fr) != 1 || fr[0].Group != 5 || len(fr[0].Clsn1) != 2 || fr[0].Clsn1[0] != (ClsnBox{1, 2, 3, 4}) {
		t.Errorf("frames = %+v, want frame 5,6 with the box found and an empty one", fr)
	}
}

// anim.go:45-60, 395-430 (Ikemen GO 54d4148a): a line that is not a frame
// Ikemen GO can read is skipped, never an error, as real corpus files carry
// them (labels, "Loopstart:", stray controller lines, Shift-JIS notes); a
// header's text after the action number is ignored; "Loopstart:" starts the
// loop; a misspelled Clsn default declares the next frame's boxes only.
func TestParse_LinesIkemenGOSkipsAreSkipped(t *testing.T) {
	src := "[Begin Action 1045 Up]\nShield Jump forward/back start frame\nabc,0, 0,0, 5\n0,0\nabc def,0, 0,0, 5\nInterpolate Foo\ntype = ChangeAnim\n\x83_\x83E\n0,0, 0,0, 3\nLoopstart:\nClsn2Defailt: 1\n Clsn2[0] = -1,-2,3,4\n0,1, 0,0, 4\n0,2, 0,0, 5\n"
	anims, err := Parse(strings.NewReader(src))
	if err != nil {
		t.Fatal(err)
	}
	if len(anims) != 1 || anims[0].Number != 1045 {
		t.Fatalf("animations = %+v, want action 1045", anims)
	}
	a := anims[0]
	if len(a.Frames) != 3 || a.LoopStart != 1 {
		t.Fatalf("frames %d loopstart %d, want 3 frames, loop from 1", len(a.Frames), a.LoopStart)
	}
	if len(a.Frames[1].Clsn2) != 1 || len(a.Frames[2].Clsn2) != 0 {
		t.Errorf("Clsn2 per frame = %d, %d; want the misspelled default on the next frame only", len(a.Frames[1].Clsn2), len(a.Frames[2].Clsn2))
	}
}

// anim.go:359-370, 1386-1424: "Copy Action N" makes the action a copy of
// action N, through a chain of copies; a missing or self target drops it.
func TestParse_CopyActionCopiesTheNamedAction(t *testing.T) {
	src := "[Begin Action 1]\n1,0, 0,0, 5\nLoopstart\n1,1, 0,0, 6\n" +
		"[Begin Action 2]\nCopy Action 1\n9,9, 0,0, 9\n" +
		"[Begin Action 3]\ncopy action 2\n" +
		"[Begin Action 4]\nCopy Action 77\n" +
		"[Begin Action 5]\nCopy Action 5\n"
	animations, err := Parse(strings.NewReader(src))
	if err != nil {
		t.Fatal(err)
	}
	byNumber := map[int]Animation{}
	for _, a := range animations {
		byNumber[a.Number] = a
	}
	for _, n := range []int{2, 3} {
		a, ok := byNumber[n]
		if !ok || len(a.Frames) != 2 || a.Frames[1].Image != 1 || a.LoopStart != 1 {
			t.Errorf("action %d = %+v, want action 1's two frames and loop start", n, a)
		}
	}
	for _, n := range []int{4, 5} {
		if _, ok := byNumber[n]; ok {
			t.Errorf("action %d kept, want it dropped (missing or self target)", n)
		}
	}
}

// anim.go:58-70, common.go:191-221: every numeric field of a frame line is
// read with Atoi, which gives 0 when there are no digits, so the frame stays.
func TestParse_FrameLineFieldWithoutDigits_KeepsFrameReadingZero(t *testing.T) {
	src := "[Begin Action 0]\n0,1, 0,0, 5\n7, y, 2,3, abc\n-x, 4, 0,0, 6\n0,2, 0,0, 7\n"
	animations, err := Parse(strings.NewReader(src))
	if err != nil {
		t.Fatal(err)
	}
	frames := animations[0].Frames
	if len(frames) != 4 {
		t.Fatalf("got %d frames, want 4: %+v", len(frames), frames)
	}
	if f := frames[1]; f.Group != 7 || f.Image != 0 || f.X != 2 || f.Y != 3 || f.Time != 0 {
		t.Errorf("frame 1 = %+v, want group 7 image 0 x 2 y 3 time 0", f)
	}
	if f := frames[2]; f.Group != 0 || f.Image != 4 || f.Time != 6 {
		t.Errorf("frame 2 = %+v, want group 0 image 4 time 6", f)
	}
	if f := frames[3]; f.Image != 2 || f.Time != 7 {
		t.Errorf("frame 3 = %+v, want the next frame at index 3 (image 2, time 7)", f)
	}
}

// anim.go:58-70: a field beyond int32 is clamped, not an error.
func TestParse_FrameLineFieldBeyondInt32_ClampsLikeIkemenGO(t *testing.T) {
	src := "[Begin Action 0]\n99999999999,-99999999999, 0,0, 5\n"
	animations, err := Parse(strings.NewReader(src))
	if err != nil {
		t.Fatal(err)
	}
	f := animations[0].Frames[0]
	if f.Group != 2147483647 || f.Image != -2147483648 {
		t.Errorf("group %d image %d, want 2147483647 and -2147483648", f.Group, f.Image)
	}
}

// anim.go:58-62: fewer than 5 fields is the only frame line Ikemen GO drops.
func TestParse_FrameLineWithFewerThanFiveFields_IsSkipped(t *testing.T) {
	src := "[Begin Action 0]\n0,1, 0,0\n0,2, 0,0, 5\n"
	animations, err := Parse(strings.NewReader(src))
	if err != nil {
		t.Fatal(err)
	}
	if len(animations[0].Frames) != 1 || animations[0].Frames[0].Image != 2 {
		t.Errorf("frames = %+v, want only the 5-field line", animations[0].Frames)
	}
}

// anim.go:411: the Clsn count is read with Atoi, so "2 boxes" declares 2.
func TestParse_ClsnCountWithTrailingText_DeclaresThatManyBoxes(t *testing.T) {
	src := "[Begin Action 0]\nClsn2: 2 boxes\n Clsn2[0] = 1,2,3,4\n Clsn2[1] = 5,6,7,8\n0,0, 0,0, 5\n"
	animations, err := Parse(strings.NewReader(src))
	if err != nil {
		t.Fatal(err)
	}
	got := animations[0].Frames[0].Clsn2
	want := []ClsnBox{{Left: 1, Top: 2, Right: 3, Bottom: 4}, {Left: 5, Top: 6, Right: 7, Bottom: 8}}
	if !slices.Equal(got, want) {
		t.Errorf("Clsn2 = %+v, want %+v", got, want)
	}
}

// anim.go:383, 440-442: a loop start that is not before the last frame is
// replaced by the loop start in effect when the last frame was read.
func TestParse_LoopstartAfterLastFrame_KeepsLoopStartOfLastFrame(t *testing.T) {
	cases := map[string]struct {
		body string
		want int
	}{
		"only marker after the last frame": {"0,0, 0,0, 1\n0,1, 0,0, 1\nLoopstart\n", 0},
		"earlier marker then one after":    {"0,0, 0,0, 1\nLoopstart\n0,1, 0,0, 1\n0,2, 0,0, 1\nLoopstart\n", 1},
		"marker before the last frame":     {"0,0, 0,0, 1\n0,1, 0,0, 1\nLoopstart\n0,2, 0,0, 1\n", 2},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			animations, err := Parse(strings.NewReader("[Begin Action 0]\n" + c.body))
			if err != nil {
				t.Fatal(err)
			}
			if got := animations[0].LoopStart; got != c.want {
				t.Errorf("LoopStart = %d, want %d", got, c.want)
			}
		})
	}
}

// anim.go:1341-1354: an action with no frame and no Copy Action takes the
// frames of the next action in the file, itself resolved; the last one stays empty.
func TestParse_ActionWithoutFrames_TakesNextActionFrames(t *testing.T) {
	src := "[Begin Action 1]\n; nothing\n" +
		"[Begin Action 2]\n" +
		"[Statedef 9]\n" +
		"[Begin Action 3]\n5,0, 0,0, 3\nLoopstart\n5,1, 0,0, 4\n" +
		"[Begin Action 4]\n"
	animations, err := Parse(strings.NewReader(src))
	if err != nil {
		t.Fatal(err)
	}
	byNumber := map[int]Animation{}
	for _, a := range animations {
		byNumber[a.Number] = a
	}
	for _, n := range []int{1, 2, 3} {
		a := byNumber[n]
		if len(a.Frames) != 2 || a.Frames[0].Group != 5 || a.Frames[1].Image != 1 || a.LoopStart != 1 {
			t.Errorf("action %d = %+v, want action 3's two frames and loop start 1", n, a)
		}
	}
	if a, ok := byNumber[4]; !ok || len(a.Frames) != 0 {
		t.Errorf("action 4 = %+v (kept %v), want kept and empty (no action after it)", a, ok)
	}
}

// anim.go:1352: the copy flag travels with the frames taken from a Copy Action.
func TestParse_ActionWithoutFrames_BeforeCopyAction_CopiesTheSameTarget(t *testing.T) {
	src := "[Begin Action 1]\n7,0, 0,0, 3\n" +
		"[Begin Action 5]\n8,0, 0,0, 3\n" +
		"[Begin Action 2]\n" +
		"[Begin Action 3]\nCopy Action 1\n"
	animations, err := Parse(strings.NewReader(src))
	if err != nil {
		t.Fatal(err)
	}
	if len(animations) != 4 {
		t.Fatalf("animations = %+v, want 4", animations)
	}
	for _, i := range []int{2, 3} {
		a := animations[i]
		if len(a.Frames) != 1 || a.Frames[0].Group != 7 {
			t.Errorf("action %d = %+v, want action 1's frame (group 7), not action 5's", a.Number, a)
		}
	}
}

// The next action is the next in the file, not the next number.
func TestParse_ActionWithoutFrames_TakesNextActionInFileOrder(t *testing.T) {
	src := "[Begin Action 9]\n[Begin Action 2]\n4,0, 0,0, 3\n"
	animations, err := Parse(strings.NewReader(src))
	if err != nil {
		t.Fatal(err)
	}
	if len(animations) != 2 || len(animations[0].Frames) != 1 || animations[0].Frames[0].Group != 4 {
		t.Errorf("animations = %+v, want action 9 to hold action 2's frame", animations)
	}
}

// anim.go:411-414, 419-435: a count with no digit reads 0, a declaration of
// no box that still replaces the Default for the next frame.
func TestParse_ClsnCountWithoutDigitsAfterDefault_DeclaresNoBoxForNextFrame(t *testing.T) {
	src := "[Begin Action 0]\nClsn2Default: 1\n Clsn2[0] = 1,1,1,1\nClsn2: abc\n0,0, 0,0, 1\n0,1, 0,0, 1\n"
	animations, err := Parse(strings.NewReader(src))
	if err != nil {
		t.Fatal(err)
	}
	f := animations[0].Frames
	if len(f[0].Clsn2) != 0 || len(f[1].Clsn2) != 1 {
		t.Errorf("Clsn2 per frame = %+v, %+v; want none, then the Default box", f[0].Clsn2, f[1].Clsn2)
	}
}

// anim.go:384-391, 419-435: the declaration read last before a frame sets its boxes.
func TestParse_ClsnDefaultAfterBareBlock_WinsForTheFrame(t *testing.T) {
	src := "[Begin Action 0]\nClsn2: 1\n Clsn2[0] = 1,1,1,1\nClsn2Default: 1\n Clsn2[0] = 2,2,2,2\n0,0, 0,0, 1\n0,1, 0,0, 1\n"
	animations, err := Parse(strings.NewReader(src))
	if err != nil {
		t.Fatal(err)
	}
	want := []ClsnBox{{2, 2, 2, 2}}
	for i, f := range animations[0].Frames {
		if !slices.Equal(f.Clsn2, want) {
			t.Errorf("frame %d Clsn2 = %+v, want %+v", i, f.Clsn2, want)
		}
	}
}

func TestParse_BareBlockAfterClsnDefault_WinsForOneFrameOnly(t *testing.T) {
	src := "[Begin Action 0]\nClsn2Default: 1\n Clsn2[0] = 2,2,2,2\nClsn2: 1\n Clsn2[0] = 1,1,1,1\n0,0, 0,0, 1\n0,1, 0,0, 1\n"
	animations, err := Parse(strings.NewReader(src))
	if err != nil {
		t.Fatal(err)
	}
	f := animations[0].Frames
	if !slices.Equal(f[0].Clsn2, []ClsnBox{{1, 1, 1, 1}}) || !slices.Equal(f[1].Clsn2, []ClsnBox{{2, 2, 2, 2}}) {
		t.Errorf("Clsn2 per frame = %+v, %+v; want the bare box, then the Default", f[0].Clsn2, f[1].Clsn2)
	}
}

// A declared count is untrusted: it must not size the boxes.
func TestParse_HostileClsnCountWithOneBoxLine_StaysBounded(t *testing.T) {
	src := "[Begin Action 0]\nClsn1: 9999999999\n Clsn1[0] = 1,2,3,4\n0,0, 0,0, 1\n" +
		"Clsn2: 5\n Clsn2[2000000000] = 1,2,3,4\n0,1, 0,0, 1\n"
	animations, err := Parse(strings.NewReader(src))
	if err != nil {
		t.Fatal(err)
	}
	f := animations[0].Frames
	if len(f) != 2 || len(f[0].Clsn1) > 100 || len(f[1].Clsn2) > 100 || f[0].Clsn1[0] != (ClsnBox{1, 2, 3, 4}) {
		t.Errorf("frames = %+v, want a few boxes at most with the box line read", f)
	}
}

func TestAtoi_ReadsLikeIkemenGO(t *testing.T) {
	cases := map[string]int{
		"2147483647": 2147483647, "2147483648": 2147483647,
		"-2147483648": -2147483648, "-2147483649": -2147483648,
		"+5": 5, "-5x": -5, "  7 ": 7, "": 0, "x": 0, "-": 0, "12 3": 12,
	}
	for in, want := range cases {
		if got := atoi(in); got != want {
			t.Errorf("atoi(%q) = %d, want %d", in, got, want)
		}
	}
}
