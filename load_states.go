package character

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io/fs"
	"slices"
	"strconv"

	"github.com/openkakutou/character/cmd"
	"github.com/openkakutou/character/cns"
	"github.com/openkakutou/character/def"
)

// CharacterStates is what a Character holds of its state files, under the same
// names, in the same shape and the same order: an app that loaded a character
// without its controllers (Character.LeaveOut) puts these fields in place of
// the character's.
type CharacterStates struct {
	StateDefs    []cns.StateDef  `json:"stateDefs"`
	Commands     cmd.CommandFile `json:"commands"`
	CommandError string          `json:"commandError,omitempty"`
	Scripts      []ScriptFile    `json:"scripts"`
	States       []State         `json:"states"`
	StateErrors  []StateError    `json:"stateErrors,omitempty"`
}

// LoadStates reads the state files of a character and nothing else: no
// animation, sprite or sound. The arguments are those of LoadBytes, and so is
// the answer, JSON included; the .def says which state files count and in what
// order.
func LoadStates(defBytes, cnsBytes, cmdBytes []byte, stateFiles map[string][]byte) (*CharacterStates, error) {
	info, err := def.Parse(bytes.NewReader(defBytes))
	if err != nil {
		return nil, fmt.Errorf("character: parsing character definition bytes: %w", err)
	}
	states, err := readStates(info, cnsBytes, cmdBytes, stateFiles)
	if err != nil {
		return nil, err
	}
	states.StateDefs = normalizeStateDefsForJSON(states.StateDefs)
	states.Commands = normalizeCommandFileForJSON(states.Commands)
	return states, nil
}

// readStates reads the state files for LoadBytes and LoadStates.
func readStates(info def.CharacterInfo, cnsBytes, cmdBytes []byte, stateFiles map[string][]byte) (*CharacterStates, error) {
	stateDefs, err := cns.Parse(bytes.NewReader(cnsBytes))
	if err != nil {
		return nil, fmt.Errorf("character: parsing combat logic bytes: %w", err)
	}
	read := &CharacterStates{StateDefs: stateDefs}

	if len(cmdBytes) > 0 {
		commands, err := ParseCmd(cmdBytes)
		if err != nil {
			read.CommandError = err.Error()
		} else {
			read.Commands = commands
		}
	}

	normalized := make(map[string][]byte, len(stateFiles))
	for name, data := range stateFiles {
		normalized[normalizeFileKey(name)] = data
	}
	read.Scripts, read.States, read.StateErrors = resolveStateFiles(info, read.Commands, func(entry string) ([]byte, error) {
		data, ok := normalized[normalizeFileKey(entry)]
		if !ok {
			return nil, fmt.Errorf("not supplied: %w", fs.ErrNotExist)
		}
		return data, nil
	})
	return read, nil
}

// JSON is s as encoding/json writes it, but that "<", ">" and "&" are not
// escaped, which a JSON reader gives back the same. light writes a controller
// as type, triggers, triggerNumbers and parameters, without triggerAll,
// triggerGroups and triggerLines: each of its trigger lines once, where the
// whole shape has it three times, which is most of the JSON of the states.
// triggerNumbers says what each line of triggers is: 0 for a triggerall, N for a
// trigger<N>, -1 for a name that is neither ("triggerx").
//
// The controllers are written here and not by encoding/json, which spends most
// of its time on their maps (see .vibe/decisions/048).
func (s *CharacterStates) JSON(light bool) ([]byte, error) {
	w := statesWriter{light: light}
	w.text(`{"stateDefs":`)
	w.states(s.StateDefs)

	commands := s.Commands
	commands.States = nil
	w.text(`,"commands":`)
	w.object(commands, `"states":null`, func() {
		w.text(`"states":`)
		w.states(s.Commands.States)
	})
	if s.CommandError != "" {
		w.text(`,"commandError":`)
		w.value(s.CommandError)
	}
	w.text(`,"scripts":`)
	w.value(s.Scripts)

	w.text(`,"states":[`)
	for i, state := range s.States {
		w.comma(i)
		w.text(`{"number":` + strconv.Itoa(state.Number) + `,"parts":[`)
		for j, part := range state.Parts {
			w.comma(j)
			w.text(`{"file":`)
			w.value(part.File)
			if part.CNS != nil {
				w.text(`,"cns":`)
				w.state(*part.CNS)
			}
			if part.ZSS != nil {
				w.text(`,"zss":`)
				w.value(part.ZSS)
			}
			w.text(`}`)
		}
		w.text(`]}`)
	}
	w.text(`]`)
	if len(s.StateErrors) > 0 {
		w.text(`,"stateErrors":`)
		w.value(s.StateErrors)
	}
	w.text(`}`)
	return w.out, w.err
}

// statesWriter writes the JSON of the states; err is the first failure.
type statesWriter struct {
	light bool
	out   []byte
	err   error
}

func (w *statesWriter) text(s string) { w.out = append(w.out, s...) }

func (w *statesWriter) comma(i int) {
	if i > 0 {
		w.out = append(w.out, ',')
	}
}

// value writes v as encoding/json does.
func (w *statesWriter) value(v any) {
	data, err := json.Marshal(v)
	if err != nil && w.err == nil {
		w.err = err
	}
	w.out = append(w.out, data...)
}

// object writes v as encoding/json does, with write in the place of its field
// placeholder, the last text of that form in it.
func (w *statesWriter) object(v any, placeholder string, write func()) {
	start := len(w.out)
	w.value(v)
	at := bytes.LastIndex(w.out[start:], []byte(placeholder))
	if at < 0 {
		if w.err == nil {
			w.err = fmt.Errorf("character: no %s in the JSON of a %T", placeholder, v)
		}
		return
	}
	after := string(w.out[start+at+len(placeholder):])
	w.out = w.out[:start+at]
	write()
	w.text(after)
}

func (w *statesWriter) states(states []cns.StateDef) {
	w.text(`[`)
	for i := range states {
		w.comma(i)
		w.state(states[i])
	}
	w.text(`]`)
}

func (w *statesWriter) state(state cns.StateDef) {
	controllers := state.Controllers
	state.Controllers = nil
	w.object(state, `"controllers":null`, func() {
		w.text(`"controllers":[`)
		for i := range controllers {
			w.comma(i)
			w.controller(&controllers[i])
		}
		w.text(`]`)
	})
}

func (w *statesWriter) controller(c *cns.Controller) {
	w.text(`{"type":`)
	w.string(c.Type)
	w.text(`,"triggers":`)
	w.strings(c.Triggers)
	if w.light {
		w.text(`,"triggerNumbers":[`)
		for i, number := range triggerNumbers(c) {
			w.comma(i)
			w.out = strconv.AppendInt(w.out, int64(number), 10)
		}
		w.text(`]`)
	} else {
		w.triggerFields(c)
	}
	w.text(`,"parameters":{`)
	names := make([]string, 0, len(c.Parameters))
	for name := range c.Parameters {
		names = append(names, name)
	}
	slices.Sort(names)
	for i, name := range names {
		w.comma(i)
		w.string(name)
		w.text(`:`)
		w.string(c.Parameters[name])
	}
	w.text(`}}`)
}

// triggerFields writes the fields the light shape leaves out.
func (w *statesWriter) triggerFields(c *cns.Controller) {
	w.text(`,"triggerAll":`)
	w.strings(c.TriggerAll)
	w.text(`,"triggerGroups":[`)
	for i, group := range c.TriggerGroups {
		w.comma(i)
		w.strings(group)
	}
	w.text(`],"triggerLines":[`)
	for i, line := range c.TriggerLines {
		w.comma(i)
		w.text(`{"group":`)
		w.out = strconv.AppendInt(w.out, int64(line.Group), 10)
		w.text(`,"text":`)
		w.string(line.Text)
		w.text(`,"lowerGroupMissing":`)
		w.out = strconv.AppendBool(w.out, line.LowerGroupMissing)
		w.text(`}`)
	}
	w.text(`]`)
}

func (w *statesWriter) strings(list []string) {
	w.text(`[`)
	for i, s := range list {
		w.comma(i)
		w.string(s)
	}
	w.text(`]`)
}

// string writes s, by encoding/json when a character of it needs an escape or
// is not ASCII.
func (w *statesWriter) string(s string) {
	for i := 0; i < len(s); i++ {
		if s[i] < ' ' || s[i] > '~' || s[i] == '"' || s[i] == '\\' {
			w.value(s)
			return
		}
	}
	w.out = append(w.out, '"')
	w.out = append(w.out, s...)
	w.out = append(w.out, '"')
}

// triggerNumbers pairs Triggers with TriggerLines, which holds the same lines in
// the same order but for those whose name is no trigger's.
func triggerNumbers(c *cns.Controller) []int {
	numbers := make([]int, len(c.Triggers))
	next := 0
	for i, text := range c.Triggers {
		if next == len(c.TriggerLines) || c.TriggerLines[next].Text != text {
			numbers[i] = -1
			continue
		}
		numbers[i] = c.TriggerLines[next].Group
		next++
	}
	return numbers
}
