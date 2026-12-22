package cmd

import (
	"bytes"
	"strings"
	"testing"
)

const bomRemap = "\xef\xbb\xbf[Remap]\r\nx = y\r\n[Statedef -1]\r\n[State -1, a]\r\ntype = Null\r\ntrigger1 = 1\r\n"

func TestParseReadsARemapRightAfterTheByteOrderMark(t *testing.T) {
	file, err := Parse(strings.NewReader(bomRemap))
	if err != nil {
		t.Fatal(err)
	}
	if file.Remap["x"] != "y" || len(file.States) != 1 {
		t.Errorf("file = %+v; want remap x=y and one state", file)
	}
}

func TestParseKeepsAnImplicitStatedefRightAfterTheByteOrderMark(t *testing.T) {
	file, err := Parse(strings.NewReader("\xef\xbb\xbf[State -1, a]\r\ntype = Null\r\ntrigger1 = 1\r\n"))
	if err != nil {
		t.Fatal(err)
	}
	if len(file.States) != 1 || len(file.States[0].Controllers) != 1 {
		t.Errorf("states = %+v; want the implicit state -1 with one controller", file.States)
	}
}

func TestDocumentKeepsTheByteOrderMark(t *testing.T) {
	doc, err := ParseDocument(strings.NewReader(bomRemap))
	if err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	if err := doc.Serialize(&out); err != nil {
		t.Fatal(err)
	}
	if out.String() != bomRemap {
		t.Errorf("Serialize = %q; want %q", out.String(), bomRemap)
	}
	out.Reset()
	if err := doc.SerializeEdited(&out, doc.File); err != nil {
		t.Fatal(err)
	}
	if out.String() != bomRemap {
		t.Errorf("SerializeEdited unchanged = %q; want %q", out.String(), bomRemap)
	}
}

func TestSerializeEditedKeepsTheByteOrderMarkAndEditsTheRemap(t *testing.T) {
	doc, err := ParseDocument(strings.NewReader(bomRemap))
	if err != nil {
		t.Fatal(err)
	}
	edited := doc.File
	edited.Remap = map[string]string{"x": "z"}
	var out bytes.Buffer
	if err := doc.SerializeEdited(&out, edited); err != nil {
		t.Fatal(err)
	}
	want := strings.Replace(bomRemap, "x = y", "x = z", 1)
	if out.String() != want {
		t.Errorf("SerializeEdited = %q; want %q", out.String(), want)
	}
}
