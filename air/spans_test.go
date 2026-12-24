package air

import (
	"reflect"
	"testing"
)

func TestActionSpans_GiveTheLinesOfActionsFramesAndClsnDeclarations(t *testing.T) {
	src := "; banner\n\n; stand\n[Begin Action 0]\nClsn2Default: 1\n Clsn2[0] = 1,2,3,4\n0,0, 0,0, 5\nClsn2: 1\n Clsn2[0] = 5,6,7,8\nClsn1: 1\n Clsn1[0] = 1,1,2,2\n0,1, 0,0, 5\n\n; walk\n[Begin Action 20]\n1,0, 0,0, 3\n"
	got, err := ActionSpans([]byte(src))
	if err != nil {
		t.Fatal(err)
	}
	want := []ActionSpan{
		{Number: 0, Index: 0, HeaderLine: 4, StartLine: 1, EndLine: 12,
			Defaults: []ClsnSpan{{"Clsn2Default", 5}},
			Frames: []FrameSpan{
				{Index: 0, Line: 7, StartLine: 7, Clsn: []ClsnSpan{}},
				{Index: 1, Line: 12, StartLine: 8, Clsn: []ClsnSpan{{"Clsn2", 8}, {"Clsn1", 10}}},
			}},
		{Number: 20, Index: 1, HeaderLine: 15, StartLine: 13, EndLine: 16, Defaults: []ClsnSpan{},
			Frames: []FrameSpan{{Index: 0, Line: 16, StartLine: 16, Clsn: []ClsnSpan{}}}},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got  %+v\nwant %+v", got, want)
	}
}

func TestActionSpans_BomCRLFAndLoneCRAreCountedAsLines(t *testing.T) {
	for name, src := range map[string]string{
		"bom":  "\xEF\xBB\xBF[Begin Action 1]\n0,0, 0,0, 5\n",
		"crlf": "[Begin Action 1]\r\n0,0, 0,0, 5\r\n",
		"cr":   "[Begin Action 1]\r0,0, 0,0, 5\r",
	} {
		got, err := ActionSpans([]byte(src))
		if err != nil || len(got) != 1 || got[0].HeaderLine != 1 || got[0].Frames[0].Line != 2 || got[0].EndLine != 2 {
			t.Errorf("%s: %+v, %v", name, got, err)
		}
	}
}

func TestActionSpans_AnActionThatCopiesAnotherHasNoFrameOfItsOwn(t *testing.T) {
	got, err := ActionSpans([]byte("[Begin Action 0]\n0,0, 0,0, 5\n[Begin Action 1]\nCopy Action 0\n"))
	if err != nil || len(got) != 2 || len(got[1].Frames) != 0 || got[1].HeaderLine != 3 {
		t.Errorf("%+v, %v", got, err)
	}
}
