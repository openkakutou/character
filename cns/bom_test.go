package cns

import (
	"bytes"
	"strings"
	"testing"
)

const bomCns = "\xef\xbb\xbf[Statedef 0]\r\ntype = S\r\n[State 0, x]\r\ntype = Null\r\ntrigger1 = 1\r\n"

func TestParseReadsAHeaderRightAfterTheByteOrderMark(t *testing.T) {
	states, err := Parse(strings.NewReader(bomCns))
	if err != nil {
		t.Fatal(err)
	}
	if len(states) != 1 || states[0].Number != 0 || states[0].Type != "S" || len(states[0].Controllers) != 1 {
		t.Errorf("states = %+v; want state 0, type S, one controller", states)
	}
}

func TestDocumentKeepsTheByteOrderMark(t *testing.T) {
	doc, err := ParseDocument(strings.NewReader(bomCns))
	if err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	if err := doc.Serialize(&out); err != nil {
		t.Fatal(err)
	}
	if out.String() != bomCns {
		t.Errorf("Serialize = %q; want %q", out.String(), bomCns)
	}
	out.Reset()
	if err := doc.SerializeEdited(&out, doc.StateDefs); err != nil {
		t.Fatal(err)
	}
	if out.String() != bomCns {
		t.Errorf("SerializeEdited unchanged = %q; want %q", out.String(), bomCns)
	}
}

func TestSerializeEditedKeepsTheByteOrderMarkAndEditsTheFirstState(t *testing.T) {
	doc, err := ParseDocument(strings.NewReader(bomCns))
	if err != nil {
		t.Fatal(err)
	}
	edited := doc.StateDefs
	edited[0].Type = "C"
	var out bytes.Buffer
	if err := doc.SerializeEdited(&out, edited); err != nil {
		t.Fatal(err)
	}
	want := strings.Replace(bomCns, "type = S", "type = C", 1)
	if out.String() != want {
		t.Errorf("SerializeEdited = %q; want %q", out.String(), want)
	}
}
