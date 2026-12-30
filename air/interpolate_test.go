package air

import (
	"reflect"
	"strings"
	"testing"
)

const interpolateSrc = "[Begin Action 5]\nInterpolate Offset\nInterpolate Blend\n0,0, -640,-640, 10, , as128d128\ninterpolate scale\n0,1, 0,0, 32, , , 2, 3, 45\nInterpolate Offset ;comment\n0,2, 0,0, 10\nLoopstart\n0,3, 0,0, 4\n"

func TestParse_InterpolateDirectivesRecordTheFrameThatFollows(t *testing.T) {
	anims, err := Parse(strings.NewReader(interpolateSrc))
	if err != nil {
		t.Fatal(err)
	}
	a := anims[0]
	if !reflect.DeepEqual(a.InterpolateOffset, []int{0, 2}) || !reflect.DeepEqual(a.InterpolateBlend, []int{0}) ||
		!reflect.DeepEqual(a.InterpolateScale, []int{1}) || a.InterpolateAngle != nil {
		t.Errorf("lists = %v %v %v %v", a.InterpolateOffset, a.InterpolateScale, a.InterpolateAngle, a.InterpolateBlend)
	}
	f := a.Frames[1]
	if f.XScale == nil || *f.XScale != 2 || *f.YScale != 3 || *f.Angle != 45 || a.Frames[0].XScale != nil {
		t.Errorf("frame 1 scale/angle = %v %v %v", f.XScale, f.YScale, f.Angle)
	}
}

func TestSerialize_WritesTheInterpolateDirectivesBeforeTheirFrames_AndReadsBack(t *testing.T) {
	anims, _ := Parse(strings.NewReader(interpolateSrc))
	var out strings.Builder
	if err := Serialize(&out, anims); err != nil {
		t.Fatal(err)
	}
	again, err := Parse(strings.NewReader(out.String()))
	if err != nil || !reflect.DeepEqual(again, anims) {
		t.Errorf("round trip differs (%v):\n%s\n%+v\n%+v", err, out.String(), again, anims)
	}
}

func TestSerializeEdited_NoChange_KeepsTheDirectiveLines(t *testing.T) {
	got := editedOutput(t, interpolateSrc, func(a []Animation) []Animation { return a })
	if got != interpolateSrc {
		t.Errorf("got %q", got)
	}
}

// The directive lines stay attached to the frame that follows them: deleting the frame before one moves its index.
func TestSerializeEdited_DeletingAFrameBeforeADirective_MovesItsIndexWithTheLine(t *testing.T) {
	src := "[Begin Action 0]\n0,0, 0,0, 5\n0,1, 0,0, 5\nInterpolate Offset\n0,2, 0,0, 5\n"
	got := editedOutput(t, src, func(a []Animation) []Animation {
		a[0].Frames = a[0].Frames[1:]
		a[0].InterpolateOffset = []int{1}
		return a
	})
	if want := "[Begin Action 0]\n0,1, 0,0, 5\nInterpolate Offset\n0,2, 0,0, 5\n"; got != want {
		t.Errorf("got %q\nwant %q", got, want)
	}
}

func TestSerializeEdited_AddingAndRemovingDirectives_WritesTheLines(t *testing.T) {
	src := "[Begin Action 0]\n0,0, 0,0, 5\nInterpolate Offset\n0,1, 0,0, 5 ;keep\n0,2, 0,0, 5\n"
	got := editedOutput(t, src, func(a []Animation) []Animation {
		a[0].InterpolateOffset = nil
		a[0].InterpolateAngle = []int{2}
		return a
	})
	if want := "[Begin Action 0]\n0,0, 0,0, 5\n0,1, 0,0, 5 ;keep\nInterpolate Angle\n0,2, 0,0, 5\n"; got != want {
		t.Errorf("got %q\nwant %q", got, want)
	}
}

func TestSerializeEdited_AFrameInsertedWithADirective_GetsItsLine(t *testing.T) {
	src := "[Begin Action 0]\n0,0, 0,0, 5\n0,1, 0,0, 5\n"
	got := editedOutput(t, src, func(a []Animation) []Animation {
		a[0].Frames = []Frame{a[0].Frames[0], {Group: 9, Image: 9, Time: 3}, a[0].Frames[1]}
		a[0].InterpolateScale = []int{1}
		return a
	})
	if want := "[Begin Action 0]\n0,0, 0,0, 5\nInterpolate Scale\n9,9, 0,0, 3\n0,1, 0,0, 5\n"; got != want {
		t.Errorf("got %q\nwant %q", got, want)
	}
}

func TestSerializeEdited_ChangedScaleOfAFrame_IsWritten(t *testing.T) {
	src := "[Begin Action 0]\n0,0, 0,0, 5\n"
	got := editedOutput(t, src, func(a []Animation) []Animation {
		two := 2.0
		a[0].Frames[0].XScale = &two
		return a
	})
	re, err := Parse(strings.NewReader(got))
	if err != nil || re[0].Frames[0].XScale == nil || *re[0].Frames[0].XScale != 2 {
		t.Errorf("got %q, %v", got, err)
	}
}

func TestInterpolate_OffsetMovesFromTheElementToTheNextOverItsTime(t *testing.T) {
	// the FIGHT call of the default lifebar: the first element is 10 ticks at (-640,-640), the next is at rest
	a := Animation{
		Frames:            []Frame{{X: -640, Y: -640, Time: 10, Blend: "as128d128"}, {X: 0, Y: 0, Time: 32, Blend: "as128d128"}},
		InterpolateOffset: []int{1},
	}
	if got := Interpolate(a, 0, 0); got.OffsetX != 0 || got.OffsetY != 0 {
		t.Errorf("at tick 0: %+v", got)
	}
	if got := Interpolate(a, 0, 5); got.OffsetX != 640*0.5 || got.OffsetY != 640*0.5 {
		t.Errorf("at tick 5: %+v", got)
	}
	if got := Interpolate(a, 1, 5); got.OffsetX != 0 {
		t.Errorf("the second element has no interpolation to a next one that is not listed: %+v", got)
	}
}

func TestInterpolate_AfterTheLastElementItGoesTowardLoopStart_AndHeldOrTimelessElementsDoNotMove(t *testing.T) {
	a := Animation{
		Frames:            []Frame{{X: 0, Time: 4}, {X: 100, Time: 10}},
		LoopStart:         0,
		InterpolateOffset: []int{0},
	}
	if got := Interpolate(a, 1, 5); got.OffsetX != -50 {
		t.Errorf("last element toward loopstart: %+v", got)
	}
	a.Frames[1].Time = -1
	if got := Interpolate(a, 1, 5); got.OffsetX != 0 {
		t.Errorf("a held element: %+v", got)
	}
	a.Frames[1].Time = 0
	if got := Interpolate(a, 1, 5); got.OffsetX != 0 {
		t.Errorf("an element of no time: %+v", got)
	}
}

func TestInterpolate_ScaleAngleAndBlendAlphas(t *testing.T) {
	two, half, ninety := 2.0, 0.5, 90.0
	a := Animation{
		Frames: []Frame{
			{Time: 10, Blend: "AS200D50"},
			{Time: 10, Blend: "AS100D150", XScale: &two, YScale: &half, Angle: &ninety},
		},
		InterpolateScale: []int{1}, InterpolateAngle: []int{1}, InterpolateBlend: []int{1},
	}
	got := Interpolate(a, 0, 5)
	if got.ScaleX != 0.5 || got.ScaleY != -0.25 || got.Angle != 45 || !got.Blended || got.SrcAlpha != 150 || got.DstAlpha != 100 {
		t.Errorf("got %+v", got)
	}
	plain := Animation{Frames: []Frame{{Time: 10}, {Time: 10}}, InterpolateBlend: []int{1}}
	if got := Interpolate(plain, 0, 5); got.Blended || got.SrcAlpha != 255 || got.DstAlpha != 0 {
		t.Errorf("a frame with no blend: %+v", got)
	}
}

func TestFrameAlphas_ReadsTheBlendFieldAsIkemenGODoes(t *testing.T) {
	cases := map[BlendMode][3]int{
		"A": {255, 255, 1}, "A1": {255, 128, 1}, "S": {255, 255, 1}, "AS128D64": {128, 64, 1}, "AS64": {64, 0, 1},
		"SS": {0, 255, 1}, "SA": {255, 255, 1}, "SAS100": {100, 255, 1}, "": {255, 0, 0}, "xyz": {255, 0, 0}, "AS999D999": {255, 255, 1},
	}
	for blend, want := range cases {
		src, dst, blended := Frame{Blend: blend}.Alphas()
		b := 0
		if blended {
			b = 1
		}
		if [3]int{src, dst, b} != want {
			t.Errorf("%q: %d %d %v, want %v", blend, src, dst, blended, want)
		}
	}
}

func TestInterpolate_AnAlphaIsWhatSinglePrecisionGives(t *testing.T) {
	a := Animation{InterpolateBlend: []int{1}, Frames: []Frame{{Time: 5, Blend: "AS25D230"}, {Time: 5, Blend: "AS0D255"}}}
	if got := Interpolate(a, 0, 3).SrcAlpha; int(got) != 9 {
		t.Errorf("source alpha = %v, want just under 10", got)
	}
}
