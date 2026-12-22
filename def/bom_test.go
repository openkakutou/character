package def

import (
	"bytes"
	"strings"
	"testing"
)

const bomDef = "\xef\xbb\xbf[Info]\r\nname = \"Kung\"\r\n[Files]\r\ncns = k.cns\r\n"

func TestParseReadsAHeaderRightAfterTheByteOrderMark(t *testing.T) {
	info, err := Parse(strings.NewReader(bomDef))
	if err != nil {
		t.Fatal(err)
	}
	if info.Name != "Kung" || info.ConstantsFile != "k.cns" {
		t.Errorf("info = %+v; want name Kung and cns k.cns", info)
	}
}

func TestDocumentKeepsTheByteOrderMark(t *testing.T) {
	doc, err := ParseDocument(strings.NewReader(bomDef))
	if err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	if err := doc.Serialize(&out); err != nil {
		t.Fatal(err)
	}
	if out.String() != bomDef {
		t.Errorf("Serialize = %q; want %q", out.String(), bomDef)
	}
	out.Reset()
	if err := doc.SerializeEdited(&out, doc.Info); err != nil {
		t.Fatal(err)
	}
	if out.String() != bomDef {
		t.Errorf("SerializeEdited unchanged = %q; want %q", out.String(), bomDef)
	}
}

func TestSerializeEditedKeepsTheByteOrderMarkAndEditsTheFirstKey(t *testing.T) {
	doc, err := ParseDocument(strings.NewReader(bomDef))
	if err != nil {
		t.Fatal(err)
	}
	edited := doc.Info
	edited.Name = "Fu"
	var out bytes.Buffer
	if err := doc.SerializeEdited(&out, edited); err != nil {
		t.Fatal(err)
	}
	want := strings.Replace(bomDef, `"Kung"`, `"Fu"`, 1)
	if out.String() != want {
		t.Errorf("SerializeEdited = %q; want %q", out.String(), want)
	}
}
