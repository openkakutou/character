package cmd

import (
	"strings"
	"testing"
)

func TestParseReadsALineOver64KiB(t *testing.T) {
	long := strings.Repeat("x", 70000)
	src := "[Remap]\nx = " + long + "\n[Command]\nname = \"a\"\ncommand = b\n; " + long + "\n[Statedef -1]\n[State -1, a]\ntype = Null\ntrigger1 = 1\nvalue = " + long + "\n"
	file, err := Parse(strings.NewReader(src))
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if file.Remap["x"] != long || len(file.Commands) != 1 || file.Commands[0].Input != "b" {
		t.Errorf("remap x has %d bytes, commands = %+v; want 70000 bytes and command b", len(file.Remap["x"]), file.Commands)
	}
	if len(file.States) != 1 || file.States[0].Controllers[0].Parameters["value"] != long {
		t.Errorf("states = %d; want the controller with its 70000-byte value", len(file.States))
	}
}

func TestParseReadsACommandKeyUpToItsFirstSpace(t *testing.T) {
	file, err := Parse(strings.NewReader("[Remap]\nx y = z\n[Command]\nname n = \"a\"\ncommand c = b\n"))
	if err != nil {
		t.Fatal(err)
	}
	if file.Remap["x"] != "z" || len(file.Commands) != 1 || file.Commands[0].Name != "a" || file.Commands[0].Input != "b" {
		t.Errorf("remap = %v, commands = %+v; want x=z and command a/b", file.Remap, file.Commands)
	}
}
