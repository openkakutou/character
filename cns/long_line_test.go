package cns

import (
	"strings"
	"testing"
)

func TestParseReadsALineOver64KiB(t *testing.T) {
	long := strings.Repeat("x", 70000)
	src := "[Statedef 0]\ntype = S\n; " + long + "\n[State 0, a]\ntype = Null\ntrigger1 = 1\nvalue = " + long + "\nanim = 5\n"
	states, err := Parse(strings.NewReader(src))
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if len(states) != 1 || states[0].Type != "S" || len(states[0].Controllers) != 1 {
		t.Fatalf("states = %+v; want state 0 with one controller", states)
	}
	p := states[0].Controllers[0].Parameters
	if p["value"] != long || p["anim"] != "5" {
		t.Errorf("parameters: value has %d bytes, anim = %q; want 70000 bytes and 5", len(p["value"]), p["anim"])
	}
}
