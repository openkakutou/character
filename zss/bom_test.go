package zss

import (
	"bytes"
	"strings"
	"testing"
)

const bomZss = "\xef\xbb\xbf[Statedef 200; type: S;]\r\nnull\r\n[Statedef 210; type: S;]\r\nnull\r\n"

func TestParseReadsAHeaderRightAfterTheByteOrderMark(t *testing.T) {
	script, err := Parse(strings.NewReader(bomZss))
	if err != nil {
		t.Fatal(err)
	}
	if len(script.Blocks) != 2 || script.Blocks[0].Number != 200 || script.Preamble != "" {
		t.Errorf("script = %+v; want blocks 200 and 210, no preamble", script)
	}
}

func TestDocumentKeepsTheByteOrderMark(t *testing.T) {
	doc, err := ParseDocument(strings.NewReader(bomZss))
	if err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	if err := doc.Serialize(&out); err != nil {
		t.Fatal(err)
	}
	if out.String() != bomZss {
		t.Errorf("Serialize = %q; want %q", out.String(), bomZss)
	}
	out.Reset()
	if err := doc.SerializeEdited(&out, doc.Script); err != nil {
		t.Fatal(err)
	}
	if out.String() != bomZss {
		t.Errorf("SerializeEdited unchanged = %q; want %q", out.String(), bomZss)
	}
}

func TestSerializeEditedKeepsTheByteOrderMarkAndEditsTheFirstBlock(t *testing.T) {
	doc, err := ParseDocument(strings.NewReader(bomZss))
	if err != nil {
		t.Fatal(err)
	}
	edited := doc.Script
	edited.Blocks = append([]Block(nil), edited.Blocks...)
	edited.Blocks[0].Body = "map(x) := 1\r\n"
	var out bytes.Buffer
	if err := doc.SerializeEdited(&out, edited); err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(out.String(), "\xef\xbb\xbf[Statedef 200; type: S;]\r\nmap(x) := 1") || strings.Count(out.String(), "\xef\xbb\xbf") != 1 {
		t.Errorf("SerializeEdited = %q; want one mark, then the first block edited", out.String())
	}
}
