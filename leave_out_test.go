package character

import (
	"encoding/json"
	"os"
	"testing"
)

func loadKfmFixture(t *testing.T) *Character {
	t.Helper()
	read := func(name string) []byte {
		data, err := os.ReadFile(name)
		if err != nil {
			t.Fatal(err)
		}
		return data
	}
	// the text files of Kung Fu Man with a small sprite sheet: the sprites do not matter here
	c, err := LoadBytes(read("testdata/kfm/kfm.def"), read("testdata/kfm/kfm.air"), read("cmd/wasm/testdata/v1-basic.sff"),
		read("testdata/kfm/kfm.cns"), nil, read("testdata/kfm/kfm.cmd"), nil, nil)
	if err != nil {
		t.Fatalf("LoadBytes: %v", err)
	}
	return c
}

func TestCharacterLeaveOut_ControllersAreEmptiedAndCounted(t *testing.T) {
	c := loadKfmFixture(t)
	if len(c.StateDefs) == 0 || len(c.StateDefs[0].Controllers) == 0 {
		t.Fatal("fixture has no controllers")
	}
	count := len(c.StateDefs[0].Controllers)
	before, _ := json.Marshal(c)
	c.LeaveOut(LeaveOut{Controllers: true})
	after, _ := json.Marshal(c)
	if len(c.StateDefs[0].Controllers) != 0 || c.StateDefs[0].ControllerCount != count {
		t.Errorf("controllers %d, count %d, want 0 and %d", len(c.StateDefs[0].Controllers), c.StateDefs[0].ControllerCount, count)
	}
	if len(after) >= len(before)*7/10 {
		t.Errorf("JSON went from %d to %d bytes", len(before), len(after))
	}
	for _, s := range c.States {
		for _, p := range s.Parts {
			if p.CNS != nil && len(p.CNS.Controllers) != 0 {
				t.Errorf("state %d part %s still has controllers", s.Number, p.File)
			}
		}
	}
}

func TestStatesOfFile_GivesTheControllersOfOneState(t *testing.T) {
	data, err := os.ReadFile("testdata/kfm/kfm.cns")
	if err != nil {
		t.Fatal(err)
	}
	states, blocks, err := StatesOfFile("cns", data, 170)
	if err != nil || len(blocks) != 0 || len(states) == 0 || len(states[0].Controllers) == 0 || states[0].Number != 170 {
		t.Errorf("%d states, %d blocks, %v", len(states), len(blocks), err)
	}
	cmdData, _ := os.ReadFile("testdata/kfm/kfm.cmd")
	if states, _, err := StatesOfFile("cmd", cmdData, -1); err != nil || len(states) == 0 {
		t.Errorf("the .cmd state -1: %d, %v", len(states), err)
	}
	zssData := []byte("[Statedef 200; type: S;]\nif AnimElem = 1 {\n}\n[Function F()]\nx\n[Statedef 201]\ny\n")
	if _, blocks, err := StatesOfFile("zss", zssData, 200); err != nil || len(blocks) != 1 || blocks[0].Body == "" {
		t.Errorf("zss: %d blocks, %v", len(blocks), err)
	}
	if _, _, err := StatesOfFile("png", nil, 0); err == nil {
		t.Error("an unknown format must fail")
	}
}
