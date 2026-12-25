package character

import (
	"encoding/json"
	"os"
	"reflect"
	"testing"

	"github.com/openkakutou/character/cmd"
	"github.com/openkakutou/character/cns"
	"github.com/openkakutou/character/zss"
)

type stateFixture struct {
	def, cns, cmd []byte
	files         map[string][]byte
}

func statesFixture(t *testing.T) stateFixture {
	t.Helper()
	read := func(name string) []byte {
		data, err := os.ReadFile(name)
		if err != nil {
			t.Fatal(err)
		}
		return data
	}
	return stateFixture{
		def: []byte("[Info]\nikemenversion = 0.99\n[Files]\nsprite = a.sff\nanim = a.air\ncns = kfm.cns\ncmd = kfm.cmd\nst = kfm.cns\nst1 = extra.zss\nst2 = missing.cns\nstcommon = common.cns\n"),
		cns: read("testdata/kfm/kfm.cns"),
		cmd: read("testdata/kfm/kfm.cmd"),
		files: map[string][]byte{
			"kfm.cns":    read("testdata/kfm/kfm.cns"),
			"extra.zss":  []byte("[Statedef 9000; type: S;]\nif time = 1 {\n}\n[Function F()]\nx\n"),
			"common.cns": []byte("[Statedef -2]\n[State -2, a]\ntype = Null\ntriggerall = 1\ntrigger1 = a\ntriggerx = b\ntrigger3 = c\ntrigger1 = d\n[Statedef 9001]\n"),
		},
	}
}

func marshalJSON(t *testing.T, v any) []byte {
	t.Helper()
	data, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func decodeJSON(t *testing.T, data []byte, v any) {
	t.Helper()
	if err := json.Unmarshal(data, v); err != nil {
		t.Fatal(err)
	}
}

// Every field of the answer is the field of the same name of
// the character LoadBytes gives.
func TestLoadStates_GivesTheStateFieldsOfLoadBytes(t *testing.T) {
	f := statesFixture(t)
	sff, err := os.ReadFile("cmd/wasm/testdata/v1-basic.sff")
	if err != nil {
		t.Fatal(err)
	}
	for _, cmdBytes := range [][]byte{f.cmd, nil} {
		c, err := LoadBytes(f.def, nil, sff, f.cns, nil, cmdBytes, f.files, nil)
		if err != nil {
			t.Fatal(err)
		}
		states, err := LoadStates(f.def, f.cns, cmdBytes, f.files)
		if err != nil {
			t.Fatal(err)
		}
		data, err := states.JSON(false)
		if err != nil {
			t.Fatal(err)
		}
		whole, got := map[string]any{}, map[string]any{}
		decodeJSON(t, marshalJSON(t, c), &whole)
		decodeJSON(t, data, &got)
		for _, name := range []string{"stateDefs", "commands", "scripts", "states", "stateErrors"} {
			if got[name] == nil {
				t.Errorf("no %s", name)
			}
		}
		for name, value := range got {
			if !reflect.DeepEqual(value, whole[name]) {
				t.Errorf("%s is not the one of LoadBytes", name)
			}
		}
	}
}

// The controllers have their own writer: it gives what encoding/json gives,
// whatever the text holds.
func TestCharacterStatesJSON_IsTheJSONOfEncodingJSON(t *testing.T) {
	odd := "a \"b\" \\ <&> \t \x82\xa0 é \u2028"
	controller := cns.Controller{Type: odd, Triggers: []string{odd, ""}, TriggerAll: []string{odd}, TriggerGroups: [][]string{{odd}, {}},
		TriggerLines: []cns.TriggerLine{{Group: 3, Text: odd, LowerGroupMissing: true}}, Parameters: map[string]string{odd: odd, "b": "", "a": "1"}}
	fields := reflect.ValueOf(controller)
	for i := range fields.NumField() {
		if fields.Field(i).IsZero() {
			t.Fatalf("give the controller of this test a %s: the writer must write it", fields.Type().Field(i).Name)
		}
	}
	state := cns.StateDef{Number: -2, HeaderExprs: map[string]string{"anim": `"controllers":null`}, Written: map[string]string{odd: odd}, Controllers: []cns.Controller{controller, {
		Triggers: []string{}, TriggerAll: []string{}, TriggerGroups: [][]string{}, TriggerLines: []cns.TriggerLine{}, Parameters: map[string]string{}}}}
	states := &CharacterStates{
		StateDefs:    []cns.StateDef{state},
		Commands:     cmd.CommandFile{Remap: map[string]string{"a": odd}, Commands: []cmd.Command{{Name: `"states":null`, Input: odd}}, States: []cns.StateDef{state}},
		CommandError: odd,
		Scripts:      []ScriptFile{{File: odd, Error: odd}},
		States:       []State{{Number: 1, Parts: []StatePart{{File: odd, CNS: &state}, {File: "z", ZSS: &zss.Block{Body: odd}}}}},
		StateErrors:  []StateError{{File: odd, Error: odd}},
	}
	data, err := states.JSON(false)
	if err != nil {
		t.Fatal(err)
	}
	var got, want any
	decodeJSON(t, data, &got)
	decodeJSON(t, marshalJSON(t, states), &want)
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got  %s\nwant %s", data, marshalJSON(t, states))
	}
}

// Each controller of the light shape gets its fields back from triggerNumbers,
// as docs/wasm.md tells a host to.
func TestCharacterStatesJSON_LightKeepsWhatTheTriggerFieldsSay(t *testing.T) {
	f := statesFixture(t)
	states, err := LoadStates(f.def, f.cns, f.cmd, f.files)
	if err != nil {
		t.Fatal(err)
	}
	whole, err := states.JSON(false)
	if err != nil {
		t.Fatal(err)
	}
	data, err := states.JSON(true)
	if err != nil {
		t.Fatal(err)
	}
	if len(data) >= len(whole)*2/3 {
		t.Errorf("the light JSON has %d bytes, the whole %d", len(data), len(whole))
	}
	var light, want any
	decodeJSON(t, data, &light)
	decodeJSON(t, whole, &want)
	restoreTriggerFields(light)
	dropTriggerLines(want)
	if !reflect.DeepEqual(light, want) {
		t.Error("the light states do not give triggerAll and triggerGroups back")
	}
}

func restoreTriggerFields(v any) {
	walkControllers(v, func(c map[string]any) {
		all, groups := []any{}, []any{}
		byNumber := map[int][]any{}
		for i, number := range c["triggerNumbers"].([]any) {
			n := int(number.(float64))
			byNumber[n] = append(byNumber[n], c["triggers"].([]any)[i])
		}
		all = append(all, byNumber[0]...)
		for n := 1; len(byNumber[n]) > 0; n++ {
			groups = append(groups, byNumber[n])
		}
		c["triggerAll"], c["triggerGroups"] = all, groups
		delete(c, "triggerNumbers")
	})
}

func dropTriggerLines(v any) {
	walkControllers(v, func(c map[string]any) { delete(c, "triggerLines") })
}

func walkControllers(v any, visit func(map[string]any)) {
	switch v := v.(type) {
	case []any:
		for _, element := range v {
			walkControllers(element, visit)
		}
	case map[string]any:
		if controllers, ok := v["controllers"].([]any); ok {
			for _, c := range controllers {
				visit(c.(map[string]any))
			}
			return
		}
		for _, element := range v {
			walkControllers(element, visit)
		}
	}
}
