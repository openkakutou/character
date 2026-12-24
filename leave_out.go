package character

import (
	"bytes"
	"fmt"

	"github.com/openkakutou/character/cns"
	"github.com/openkakutou/character/zss"
)

// LeaveOut says what an app does not need at once from a loaded Character. The call that loads it stays as it is: an app that
// wants a light first answer leaves these out and asks for what it shows with StatesOfFile.
type LeaveOut struct {
	// Controllers empties the controllers of every state (StateDef.Controllers, in StateDefs and in the parts of States) and
	// keeps their number in StateDef.ControllerCount, and empties the body of every .zss block (Script.Blocks, in
	// Scripts and in the parts of States). They are most of the JSON of a character whose sounds are not loaded.
	Controllers bool
	// Sounds drops the decoded sounds (Character.Sounds): PCM that an app that does not play them does not need.
	Sounds bool
}

// LeaveOut empties in c what o says, in place.
func (c *Character) LeaveOut(o LeaveOut) {
	if o.Sounds {
		c.Sounds = []SoundGroup{}
	}
	if !o.Controllers {
		return
	}
	for i := range c.StateDefs {
		leaveOutControllers(&c.StateDefs[i])
	}
	for i := range c.Commands.States {
		leaveOutControllers(&c.Commands.States[i])
	}
	for i := range c.States {
		for j := range c.States[i].Parts {
			part := &c.States[i].Parts[j]
			if part.CNS != nil {
				leaveOutControllers(part.CNS)
			}
			if part.ZSS != nil {
				part.ZSS.Body = ""
			}
		}
	}
	for i := range c.Scripts {
		for j := range c.Scripts[i].Script.Blocks {
			c.Scripts[i].Script.Blocks[j].Body = ""
		}
	}
}

func leaveOutControllers(state *cns.StateDef) {
	if state.ControllerCount == 0 {
		state.ControllerCount = len(state.Controllers)
	}
	state.Controllers = []cns.Controller{}
}

// StatesOfFile reads the file of a state (its bytes; format "cns" for a .cns or .st, "cmd" for a .cmd, "zss" for a .zss) and
// returns the states whose number is number, with their controllers (or, for a .zss, their blocks with their bodies): the
// on-demand half of Character.LeaveOut. A state of the file with that number is returned once per definition, in file order.
func StatesOfFile(format string, data []byte, number int) ([]cns.StateDef, []zss.Block, error) {
	switch format {
	case "cns":
		states, err := cns.Parse(bytes.NewReader(data))
		if err != nil {
			return nil, nil, err
		}
		return statesNumbered(states, number), nil, nil
	case "cmd":
		file, err := ParseCmd(data)
		if err != nil {
			return nil, nil, err
		}
		return statesNumbered(file.States, number), nil, nil
	case "zss":
		script, err := zss.Parse(bytes.NewReader(data))
		if err != nil {
			return nil, nil, err
		}
		var blocks []zss.Block
		for _, b := range script.Blocks {
			if b.Kind == zss.BlockKindStatedef && b.Number == number && b.NumberRaw == "" {
				blocks = append(blocks, b)
			}
		}
		return nil, blocks, nil
	}
	return nil, nil, fmt.Errorf("character: unknown state file format %q (want cns, cmd or zss)", format)
}

func statesNumbered(states []cns.StateDef, number int) []cns.StateDef {
	var out []cns.StateDef
	for _, s := range states {
		if s.Number == number && s.NumberRaw == "" {
			out = append(out, s)
		}
	}
	return out
}
