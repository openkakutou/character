package air

import (
	"bytes"
	"strings"
	"testing"
)

const bomAir = "\xef\xbb\xbf[Begin Action 0]\r\n0,0, 0,0, 5\r\n[Begin Action 1]\r\n1,0, 0,0, 7\r\n"

func TestParseReadsAHeaderRightAfterTheByteOrderMark(t *testing.T) {
	animations, err := Parse(strings.NewReader(bomAir))
	if err != nil {
		t.Fatal(err)
	}
	if len(animations) != 2 || animations[0].Number != 0 || len(animations[0].Frames) != 1 || animations[0].Frames[0].Time != 5 {
		t.Errorf("animations = %+v; want actions 0 (one frame of 5 ticks) and 1", animations)
	}
}

func TestDocumentKeepsTheByteOrderMarkOnSerialize(t *testing.T) {
	doc, err := ParseDocument(strings.NewReader(bomAir))
	if err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	if err := doc.Serialize(&out); err != nil {
		t.Fatal(err)
	}
	if out.String() != bomAir {
		t.Errorf("Serialize = %q; want %q", out.String(), bomAir)
	}
	out.Reset()
	if err := doc.SerializeEdited(&out, doc.Animations); err != nil {
		t.Fatal(err)
	}
	if out.String() != bomAir {
		t.Errorf("SerializeEdited unchanged = %q; want %q", out.String(), bomAir)
	}
}

func TestSerializeEditedKeepsTheByteOrderMarkAndEditsTheFirstAction(t *testing.T) {
	doc, err := ParseDocument(strings.NewReader(bomAir))
	if err != nil {
		t.Fatal(err)
	}
	edited := doc.Animations
	edited[0].Frames[0].Time = 9
	var out bytes.Buffer
	if err := doc.SerializeEdited(&out, edited); err != nil {
		t.Fatal(err)
	}
	want := "\xef\xbb\xbf[Begin Action 0]\r\n0,0, 0,0, 9\r\n[Begin Action 1]\r\n1,0, 0,0, 7\r\n"
	if out.String() != want {
		t.Errorf("SerializeEdited = %q; want %q", out.String(), want)
	}
}
