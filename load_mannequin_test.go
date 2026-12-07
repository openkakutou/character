package character

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"os"
	"slices"
	"testing"

	"github.com/openkakutou/character/def"
)

const mannequinDir = "testdata/3d/mannequin/"

// standardActions is the action list of docs/3d-character-extension.md
// section 6, followed by the character's own attack actions.
var standardActions = []int{
	0, 10, 11, 12, 20, 21,
	40, 41, 42, 43, 44, 45, 46, 47,
	100, 105,
	110, 115, 120, 130, 131, 132, 140, 150, 151, 152,
	170, 175, 190,
	5000, 5001, 5002, 5010, 5011, 5012, 5020, 5021, 5022,
	5030, 5035, 5040, 5050, 5051, 5052, 5053, 5054, 5055, 5056, 5057, 5058, 5059,
	5070, 5080, 5090, 5100, 5110, 5120, 5140, 5160, 5170,
	5200, 5210, 5300, 5500,
	200, 210, 230, 400,
}

// glbDocument returns the JSON chunk of a .glb. The library never opens a
// .glb; only this test does, to check what the fixture declares.
func glbDocument(t *testing.T, path string) map[string]any {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if len(data) < 20 || string(data[0:4]) != "glTF" {
		t.Fatalf("%s is not a glb", path)
	}
	length := binary.LittleEndian.Uint32(data[12:16])
	var document map[string]any
	if err := json.Unmarshal(data[20:20+length], &document); err != nil {
		t.Fatal(err)
	}
	return document
}

func namesOf(t *testing.T, document map[string]any, key string) []string {
	t.Helper()
	items, _ := document[key].([]any)
	var names []string
	for _, item := range items {
		names = append(names, item.(map[string]any)["name"].(string))
	}
	return names
}

func TestLoad_MannequinFixture_HasEveryStandardActionAsPoseFrames(t *testing.T) {
	c, err := Load(mannequinDir + "mannequin.def")
	if err != nil {
		t.Fatal(err)
	}
	if c.Model != "mannequin.glb" || c.SpriteFile != "" {
		t.Fatalf("Model %q, SpriteFile %q", c.Model, c.SpriteFile)
	}
	byNumber := map[int]int{}
	for _, animation := range c.Animations {
		byNumber[animation.Number] = len(animation.Frames)
		for i, frame := range animation.Frames {
			if frame.Pose == nil || frame.Pose.Clip == "" {
				t.Fatalf("action %d frame %d is not a Pose3D frame: %+v", animation.Number, i, frame)
			}
		}
	}
	for _, number := range standardActions {
		if byNumber[number] == 0 {
			t.Errorf("action %d is missing", number)
		}
	}
	if len(c.StateDefs) == 0 || len(c.Commands.Commands) == 0 {
		t.Errorf("own states and commands expected, got %d states, %d commands", len(c.StateDefs), len(c.Commands.Commands))
	}
}

func TestMannequinGlb_DeclaresExtensionsAndEveryClipTheAirNames(t *testing.T) {
	document := glbDocument(t, mannequinDir+"mannequin.glb")

	used, _ := document["extensionsUsed"].([]any)
	for _, name := range []string{"OPENKAKUTOU_character", "KHR_materials_variants"} {
		if !slices.Contains(used, any(name)) {
			t.Errorf("extensionsUsed lacks %s: %v", name, used)
		}
	}
	extensions := document["extensions"].(map[string]any)
	character := extensions["OPENKAKUTOU_character"].(map[string]any)
	if character["version"] != float64(1) || character["scale"].(float64) <= 0 {
		t.Errorf("unexpected OPENKAKUTOU_character %v", character)
	}
	if !slices.Contains(namesOf(t, document, "nodes"), character["rootBone"].(string)) {
		t.Errorf("rootBone %v is not a node", character["rootBone"])
	}
	variants := extensions["KHR_materials_variants"].(map[string]any)["variants"].([]any)
	if len(variants) < 2 {
		t.Fatalf("expected at least two variants, got %v", variants)
	}
	for i, variant := range variants {
		if want := "pal" + string(rune('1'+i)); variant.(map[string]any)["name"] != want {
			t.Errorf("variant %d named %v, want %s", i, variant, want)
		}
	}

	clips := namesOf(t, document, "animations")
	c, err := Load(mannequinDir + "mannequin.def")
	if err != nil {
		t.Fatal(err)
	}
	for _, animation := range c.Animations {
		for _, frame := range animation.Frames {
			if !slices.Contains(clips, frame.Pose.Clip) {
				t.Errorf("action %d names clip %q, absent from the glb", animation.Number, frame.Pose.Clip)
			}
		}
	}
}

func TestSave_MannequinFixture_UnmodifiedFilesAreByteExact(t *testing.T) {
	read := func(name string) []byte {
		data, err := os.ReadFile(mannequinDir + name)
		if err != nil {
			t.Fatal(err)
		}
		return data
	}
	defBytes, airBytes, cnsBytes, cmdBytes := read("mannequin.def"), read("mannequin.air"), read("mannequin.cns"), read("mannequin.cmd")
	c, err := Load(mannequinDir + "mannequin.def")
	if err != nil {
		t.Fatal(err)
	}
	info, err := def.Parse(bytes.NewReader(defBytes))
	if err != nil {
		t.Fatal(err)
	}

	saved := map[string][]byte{}
	var saveErr error
	saved["def"], saveErr = SerializeDef(defBytes, info)
	if saveErr != nil {
		t.Fatal(saveErr)
	}
	saved["air"], saveErr = SerializeAir(airBytes, c.Animations)
	if saveErr != nil {
		t.Fatal(saveErr)
	}
	saved["cns"], saveErr = SerializeCns(cnsBytes, c.StateDefs)
	if saveErr != nil {
		t.Fatal(saveErr)
	}
	saved["cmd"], saveErr = SerializeCmd(cmdBytes, c.Commands)
	if saveErr != nil {
		t.Fatal(saveErr)
	}

	originals := map[string][]byte{"def": defBytes, "air": airBytes, "cns": cnsBytes, "cmd": cmdBytes}
	for kind, original := range originals {
		if !bytes.Equal(saved[kind], original) {
			t.Errorf("%s is not byte-exact after an unmodified save", kind)
		}
	}
}
