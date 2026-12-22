package def

import (
	"strings"
	"testing"
)

func TestParseReadsALineOver64KiB(t *testing.T) {
	long := strings.Repeat("x", 70000)
	src := "[Info]\nname = \"Kung\"\n; " + long + "\n[Files]\ncns = " + long + "\nsprite = k.sff\n"
	info, err := Parse(strings.NewReader(src))
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if info.Name != "Kung" || info.ConstantsFile != long || info.SpriteFile != "k.sff" {
		t.Errorf("info: name %q, cns %d bytes, sprite %q; want Kung, 70000 bytes, k.sff", info.Name, len(info.ConstantsFile), info.SpriteFile)
	}
}

func TestParseReadsAKeyUpToItsFirstSpace(t *testing.T) {
	info, err := Parse(strings.NewReader("[Info]\nname x = \"Kung\"\n[Files]\ncns y = k.cns\n"))
	if err != nil {
		t.Fatal(err)
	}
	if info.Name != "Kung" || info.ConstantsFile != "k.cns" {
		t.Errorf("info = %+v; want name Kung and cns k.cns (ReadIniSection ends a name at its first space)", info)
	}
}
