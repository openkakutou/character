package character

import (
	"bytes"
	"encoding/json"
	"os"
	"strings"
	"testing"

	"github.com/openkakutou/character/air"
	"github.com/openkakutou/character/def"
)

func TestLoad_3DCharacter_ExposesModelAndMixedFrames(t *testing.T) {
	c, err := Load("testdata/char3d/hero.def")
	if err != nil {
		t.Fatalf("a .def with model and no sprite must load: %v", err)
	}
	if c.Model != "hero.glb" || c.SpriteFile != "" {
		t.Fatalf("Model %q, SpriteFile %q", c.Model, c.SpriteFile)
	}
	frames := c.Animations[0].Frames
	if len(frames) != 5 || frames[3].Pose != nil || frames[3].Time != 3 || frames[4].Time != -1 {
		t.Fatalf("unexpected frames %+v", frames)
	}
	for i, f := range frames {
		if i != 3 && (f.Pose == nil || !f.IsBlank()) {
			t.Fatalf("frame %d must be a blank pose frame: %+v", i, f)
		}
	}
	if len(frames[0].Clsn1) != 1 || len(frames[3].Clsn2) != 1 {
		t.Fatalf("Clsn must resolve as for sprite frames: %+v", frames)
	}
}

func TestLoad_DefWithNeitherSpriteNorModel_StillFailsOnSprite(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(dir+"/a.def", []byte("[Files]\nanim = a.air\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(dir+"/a.air", []byte("[Begin Action 0]\n0,0, 0,0, 1\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := Load(dir + "/a.def"); err == nil || !strings.Contains(err.Error(), "sprite file") {
		t.Fatalf("expected the sprite error as before, got %v", err)
	}
}

func TestLoadBytes_3DCharacter_NoSffAndJSONCarriesModelAndPose(t *testing.T) {
	defBytes, _ := os.ReadFile("testdata/char3d/hero.def")
	airBytes, _ := os.ReadFile("testdata/char3d/hero.air")
	c, err := LoadBytes(defBytes, airBytes, nil, nil, nil, nil, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	out, err := json.Marshal(c)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{`"model":"hero.glb"`, `"pose":{"clip":"kick_light","tick":0}`} {
		if !strings.Contains(string(out), want) {
			t.Errorf("JSON lacks %s", want)
		}
	}
	if strings.Count(string(out), `"pose"`) != 4 {
		t.Errorf("sprite frames must omit pose: %s", out)
	}
}

func TestSave_3DCharacter_UnmodifiedIsByteExactAndEditsRoundTrip(t *testing.T) {
	defBytes, _ := os.ReadFile("testdata/char3d/hero.def")
	airBytes, _ := os.ReadFile("testdata/char3d/hero.air")
	c, err := LoadBytes(defBytes, airBytes, nil, nil, nil, nil, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	info, err := def.Parse(bytes.NewReader(defBytes))
	if err != nil {
		t.Fatal(err)
	}
	if out, err := SerializeDef(defBytes, info); err != nil || !bytes.Equal(out, defBytes) {
		t.Fatalf("def not byte-exact: %v\n%s", err, out)
	}
	if out, err := SerializeAir(airBytes, c.Animations); err != nil || !bytes.Equal(out, airBytes) {
		t.Fatalf("air not byte-exact: %v\n%s", err, out)
	}

	info.Model = "knight.glb"
	out, err := SerializeDef(defBytes, info)
	if err != nil || !strings.Contains(string(out), "model = knight.glb     ; glTF binary") {
		t.Fatalf("changed model: %v\n%s", err, out)
	}
	c.Animations[0].Frames[1].Pose.Tick = 6
	out, err = SerializeAir(airBytes, c.Animations)
	if err != nil || !strings.Contains(string(out), "Pose3D: kick_light, 6, 3\n") {
		t.Fatalf("changed pose: %v\n%s", err, out)
	}
	if _, err := air.Parse(bytes.NewReader(out)); err != nil {
		t.Fatal(err)
	}
}

func TestSerializeAir_InvalidPoseFrame_ReturnsError(t *testing.T) {
	airBytes, _ := os.ReadFile("testdata/char3d/hero.air")
	animations, err := air.Parse(bytes.NewReader(airBytes))
	if err != nil {
		t.Fatal(err)
	}
	animations[0].Frames[0].Pose.Clip = "a;b"
	if out, err := SerializeAir(airBytes, animations); err == nil {
		t.Fatalf("expected an error, wrote %q", out)
	}
	if out, err := SerializeAir(nil, animations); err == nil {
		t.Fatalf("expected an error for a new file, wrote %q", out)
	}
}
