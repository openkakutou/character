package def

import (
	"strings"
	"testing"
)

func TestParse_ModelKey_ReadAsWrittenFirstValueWins(t *testing.T) {
	info, err := Parse(strings.NewReader("[Files]\nMODEL = Models\\hero.glb\nmodel = other.glb\nanim = a.air\n"))
	if err != nil {
		t.Fatal(err)
	}
	if info.Model != `Models\hero.glb` {
		t.Fatalf("Model = %q", info.Model)
	}
}

func TestParse_NoModelKey_ModelEmpty(t *testing.T) {
	info, err := Parse(strings.NewReader("[Files]\nsprite = a.sff\n"))
	if err != nil || info.Model != "" {
		t.Fatalf("Model = %q, err %v", info.Model, err)
	}
}

func TestSerialize_Model_RoundTrips(t *testing.T) {
	var buf strings.Builder
	if err := Serialize(&buf, CharacterInfo{Model: "hero.glb", AnimationFile: "a.air"}); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(buf.String(), "model = hero.glb\n") {
		t.Fatalf("model line missing:\n%s", buf.String())
	}
	info, err := Parse(strings.NewReader(buf.String()))
	if err != nil || info.Model != "hero.glb" {
		t.Fatalf("Model = %q, err %v", info.Model, err)
	}
}

func TestSerializeEdited_Model(t *testing.T) {
	src := "[Files]\nmodel = a.glb ; 3d\nanim = a.air\n"
	assertEdited(t, src, src, func(*CharacterInfo) {})
	assertEdited(t, src, "[Files]\nmodel = b.glb ; 3d\nanim = a.air\n", func(i *CharacterInfo) { i.Model = "b.glb" })
	assertEdited(t, src, "[Files]\nanim = a.air\n", func(i *CharacterInfo) { i.Model = "" })
	assertEdited(t, "[Files]\nanim = a.air\n", "[Files]\nanim = a.air\nmodel = n.glb\n", func(i *CharacterInfo) { i.Model = "n.glb" })
}
