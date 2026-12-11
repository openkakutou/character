package character

import (
	"bytes"
	"encoding/binary"
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/openkakutou/character/cns"
	"github.com/openkakutou/sff"
)

// writeFixtureCharacter creates a .def, .air, and .sff file inside a fresh
// temp directory, referencing each other exactly as a real character folder
// would, and returns the .def file's path.
func writeFixtureCharacter(t *testing.T) string {
	t.Helper()

	dir := t.TempDir()

	defContent := `[Info]
name = Test Character
author = Test Author

[Files]
sprite = char.sff
anim = char.air
cns = char.cns
`
	if err := os.WriteFile(filepath.Join(dir, "char.def"), []byte(defContent), 0o644); err != nil {
		t.Fatalf("test setup: writing .def fixture: %v", err)
	}

	cnsContent := `[Statedef 200, Attack]
type = S
movetype = A
physics = S
anim = 200
ctrl = 0

[State 200, ChangeState]
type = ChangeState
trigger1 = Time = 0
value = 0
`
	if err := os.WriteFile(filepath.Join(dir, "char.cns"), []byte(cnsContent), 0o644); err != nil {
		t.Fatalf("test setup: writing .cns fixture: %v", err)
	}

	airContent := `[Begin Action 200]
0,0, 0,0, 5
0,1, 10,10, 5
`
	if err := os.WriteFile(filepath.Join(dir, "char.air"), []byte(airContent), 0o644); err != nil {
		t.Fatalf("test setup: writing .air fixture: %v", err)
	}

	sprites := []sff.V1WriteSprite{
		{Group: 0, Image: 0, AxisX: 32, AxisY: 128, PixelData: mustEncodePCXFixture(t, 4, 2), Palette: make([]byte, sff.V1PaletteBlockSize)},
		{Group: 0, Image: 1, AxisX: 33, AxisY: 130, PixelData: mustEncodePCXFixture(t, 6, 3), Palette: make([]byte, sff.V1PaletteBlockSize)},
	}
	var sffBuf bytes.Buffer
	if err := sff.SerializeV1(&sffBuf, [4]byte{1, 0, 0, 1}, false, sprites); err != nil {
		t.Fatalf("test setup: SerializeV1 failed: %v", err)
	}
	if err := os.WriteFile(filepath.Join(dir, "char.sff"), sffBuf.Bytes(), 0o644); err != nil {
		t.Fatalf("test setup: writing .sff fixture: %v", err)
	}

	return filepath.Join(dir, "char.def")
}

// writeFixtureCharacterWithSoundFile is writeFixtureCharacter plus a
// "sound = char.snd" [Files] entry, with sndBytes written as char.snd's
// content — used to test Load's SoundFile wiring without duplicating the
// rest of the fixture setup.
func writeFixtureCharacterWithSoundFile(t *testing.T, sndBytes []byte) string {
	t.Helper()

	dir := t.TempDir()

	defContent := `[Info]
name = Test Character
author = Test Author

[Files]
sprite = char.sff
anim = char.air
cns = char.cns
sound = char.snd
`
	if err := os.WriteFile(filepath.Join(dir, "char.def"), []byte(defContent), 0o644); err != nil {
		t.Fatalf("test setup: writing .def fixture: %v", err)
	}

	cnsContent := `[Statedef 200, Attack]
type = S
movetype = A
physics = S
anim = 200
ctrl = 0

[State 200, ChangeState]
type = ChangeState
trigger1 = Time = 0
value = 0
`
	if err := os.WriteFile(filepath.Join(dir, "char.cns"), []byte(cnsContent), 0o644); err != nil {
		t.Fatalf("test setup: writing .cns fixture: %v", err)
	}

	airContent := `[Begin Action 200]
0,0, 0,0, 5
0,1, 10,10, 5
`
	if err := os.WriteFile(filepath.Join(dir, "char.air"), []byte(airContent), 0o644); err != nil {
		t.Fatalf("test setup: writing .air fixture: %v", err)
	}

	sprites := []sff.V1WriteSprite{
		{Group: 0, Image: 0, AxisX: 32, AxisY: 128, PixelData: mustEncodePCXFixture(t, 4, 2), Palette: make([]byte, sff.V1PaletteBlockSize)},
		{Group: 0, Image: 1, AxisX: 33, AxisY: 130, PixelData: mustEncodePCXFixture(t, 6, 3), Palette: make([]byte, sff.V1PaletteBlockSize)},
	}
	var sffBuf bytes.Buffer
	if err := sff.SerializeV1(&sffBuf, [4]byte{1, 0, 0, 1}, false, sprites); err != nil {
		t.Fatalf("test setup: SerializeV1 failed: %v", err)
	}
	if err := os.WriteFile(filepath.Join(dir, "char.sff"), sffBuf.Bytes(), 0o644); err != nil {
		t.Fatalf("test setup: writing .sff fixture: %v", err)
	}

	if sndBytes != nil {
		if err := os.WriteFile(filepath.Join(dir, "char.snd"), sndBytes, 0o644); err != nil {
			t.Fatalf("test setup: writing .snd fixture: %v", err)
		}
	}

	return filepath.Join(dir, "char.def")
}

// mustEncodePCXFixture builds valid PCX-encoded pixel data of the given
// dimensions for use as fixture sprite data.
func mustEncodePCXFixture(t *testing.T, width, height int) []byte {
	t.Helper()
	pixels := make([]byte, width*height)
	for i := range pixels {
		pixels[i] = byte(i)
	}
	data, err := sff.EncodePCX(&sff.PCXImage{Width: width, Height: height, Pixels: pixels})
	if err != nil {
		t.Fatalf("test setup: EncodePCX failed: %v", err)
	}
	return data
}

func TestLoad_ValidDefFile_ProducesFullyPopulatedCharacter(t *testing.T) {
	defPath := writeFixtureCharacter(t)

	c, err := Load(defPath)
	if err != nil {
		t.Fatalf("Load returned error: %v", err)
	}

	if c.Name != "Test Character" {
		t.Errorf("expected Name %q, got %q", "Test Character", c.Name)
	}

	if len(c.Animations) != 1 {
		t.Fatalf("expected 1 animation, got %d", len(c.Animations))
	}
	if c.Animations[0].Number != 200 {
		t.Errorf("expected action 200, got %d", c.Animations[0].Number)
	}
	if len(c.Animations[0].Frames) != 2 {
		t.Fatalf("expected 2 frames, got %d", len(c.Animations[0].Frames))
	}

	if len(c.Sprites) != 1 || len(c.Sprites[0].Sprites) != 2 {
		t.Fatalf("expected 1 sprite group with 2 sprites, got %+v", c.Sprites)
	}
	if w := c.Sprites[0].Sprites[0].Width; w != 4 {
		t.Errorf("expected sprite (0,0) width 4, got %d", w)
	}

	// The loaded animations/sprites must actually resolve against each
	// other through the existing ResolveSprite path.
	for _, frame := range c.Animations[0].Frames {
		if _, err := c.ResolveSprite(frame); err != nil {
			t.Errorf("frame (group %d, image %d): unexpected ResolveSprite error: %v", frame.Group, frame.Image, err)
		}
	}

	if len(c.StateDefs) != 1 {
		t.Fatalf("expected 1 state def, got %d", len(c.StateDefs))
	}
	state := c.StateDefs[0]
	if state.Number != 200 {
		t.Errorf("expected state number 200, got %d", state.Number)
	}
	if state.MoveType != cns.MoveTypeAttack {
		t.Errorf("expected move type %q, got %q", cns.MoveTypeAttack, state.MoveType)
	}
	if len(state.Controllers) != 1 {
		t.Fatalf("expected 1 controller, got %d", len(state.Controllers))
	}
	if state.Controllers[0].Type != "ChangeState" {
		t.Errorf("expected controller type %q, got %q", "ChangeState", state.Controllers[0].Type)
	}
}

// TestLoad_ValidDefFile_ThreadsAuthorAndReferencedFilePathsToCharacter pins
// backlog item 038 for the filesystem-based loader too: Load and LoadBytes
// share the same Character type, so a field threaded through one must be
// threaded through the other, not just the WASM-facing entrypoint.
func TestLoad_ValidDefFile_ThreadsAuthorAndReferencedFilePathsToCharacter(t *testing.T) {
	defPath := writeFixtureCharacter(t)

	c, err := Load(defPath)
	if err != nil {
		t.Fatalf("Load returned error: %v", err)
	}

	if c.Author != "Test Author" {
		t.Errorf("expected Author %q, got %q", "Test Author", c.Author)
	}
	if c.SpriteFile != "char.sff" {
		t.Errorf("expected SpriteFile %q, got %q", "char.sff", c.SpriteFile)
	}
	if c.AnimationFile != "char.air" {
		t.Errorf("expected AnimationFile %q, got %q", "char.air", c.AnimationFile)
	}
	if c.ConstantsFile != "char.cns" {
		t.Errorf("expected ConstantsFile %q, got %q", "char.cns", c.ConstantsFile)
	}
	// The fixture's .def has no sound/cmd/st/pal entries: those fields
	// must stay empty/zero rather than erroring.
	if c.SoundFile != "" || c.CommandFile != "" {
		t.Errorf("expected empty SoundFile/CommandFile, got %+v", c)
	}
	if len(c.StateFiles) != 0 {
		t.Errorf("expected empty StateFiles, got %v", c.StateFiles)
	}
	if len(c.Palettes) != 0 {
		t.Errorf("expected empty Palettes, got %v", c.Palettes)
	}
}

func TestLoad_DefReferencesMissingAnimationFile_ReturnsDescriptiveErrorNotPanic(t *testing.T) {
	defPath := writeFixtureCharacter(t)
	dir := filepath.Dir(defPath)
	if err := os.Remove(filepath.Join(dir, "char.air")); err != nil {
		t.Fatalf("test setup: removing .air fixture: %v", err)
	}

	_, err := Load(defPath)
	if err == nil {
		t.Fatal("expected an error when the referenced .air file is missing, got nil")
	}
}

func TestLoad_DefReferencesMissingSpriteFile_ReturnsDescriptiveErrorNotPanic(t *testing.T) {
	defPath := writeFixtureCharacter(t)
	dir := filepath.Dir(defPath)
	if err := os.Remove(filepath.Join(dir, "char.sff")); err != nil {
		t.Fatalf("test setup: removing .sff fixture: %v", err)
	}

	_, err := Load(defPath)
	if err == nil {
		t.Fatal("expected an error when the referenced .sff file is missing, got nil")
	}
}

func TestLoad_DefReferencesMissingCnsFile_ReturnsDescriptiveErrorNotPanic(t *testing.T) {
	defPath := writeFixtureCharacter(t)
	dir := filepath.Dir(defPath)
	if err := os.Remove(filepath.Join(dir, "char.cns")); err != nil {
		t.Fatalf("test setup: removing .cns fixture: %v", err)
	}

	_, err := Load(defPath)
	if err == nil {
		t.Fatal("expected an error when the referenced .cns file is missing, got nil")
	}
}

func TestLoad_DefReferencesConstantsFileWithBackslashPath_ResolvesNestedFile(t *testing.T) {
	dir := t.TempDir()

	defContent := `[Info]
name = Test Character
author = Test Author

[Files]
sprite = char.sff
anim = char.air
cns = states\constants.cns
`
	if err := os.WriteFile(filepath.Join(dir, "char.def"), []byte(defContent), 0o644); err != nil {
		t.Fatalf("test setup: writing .def fixture: %v", err)
	}

	statesDir := filepath.Join(dir, "states")
	if err := os.Mkdir(statesDir, 0o755); err != nil {
		t.Fatalf("test setup: creating states subdirectory: %v", err)
	}

	cnsContent := `[Statedef 200, Attack]
type = S
movetype = A
physics = S
anim = 200
ctrl = 0

[State 200, ChangeState]
type = ChangeState
trigger1 = Time = 0
value = 0
`
	if err := os.WriteFile(filepath.Join(statesDir, "constants.cns"), []byte(cnsContent), 0o644); err != nil {
		t.Fatalf("test setup: writing .cns fixture: %v", err)
	}

	airContent := `[Begin Action 200]
0,0, 0,0, 5
0,1, 10,10, 5
`
	if err := os.WriteFile(filepath.Join(dir, "char.air"), []byte(airContent), 0o644); err != nil {
		t.Fatalf("test setup: writing .air fixture: %v", err)
	}

	sprites := []sff.V1WriteSprite{
		{Group: 0, Image: 0, AxisX: 32, AxisY: 128, PixelData: mustEncodePCXFixture(t, 4, 2), Palette: make([]byte, sff.V1PaletteBlockSize)},
		{Group: 0, Image: 1, AxisX: 33, AxisY: 130, PixelData: mustEncodePCXFixture(t, 6, 3), Palette: make([]byte, sff.V1PaletteBlockSize)},
	}
	var sffBuf bytes.Buffer
	if err := sff.SerializeV1(&sffBuf, [4]byte{1, 0, 0, 1}, false, sprites); err != nil {
		t.Fatalf("test setup: SerializeV1 failed: %v", err)
	}
	if err := os.WriteFile(filepath.Join(dir, "char.sff"), sffBuf.Bytes(), 0o644); err != nil {
		t.Fatalf("test setup: writing .sff fixture: %v", err)
	}

	c, err := Load(filepath.Join(dir, "char.def"))
	if err != nil {
		t.Fatalf("Load returned error for a backslash-separated .def path: %v", err)
	}

	if len(c.StateDefs) != 1 {
		t.Fatalf("expected 1 state def loaded from the nested states/constants.cns file, got %d", len(c.StateDefs))
	}
	if c.StateDefs[0].Number != 200 {
		t.Errorf("expected state number 200, got %d", c.StateDefs[0].Number)
	}
}

func TestLoad_DefReferencesFileWithDifferentCasing_ResolvesCaseInsensitively(t *testing.T) {
	dir := t.TempDir()

	// The .def references the animation file with different letter casing
	// than the actual file on disk — a real-world authoring pattern left
	// over from Windows' case-insensitive filesystem (backlog item 050).
	defContent := `[Info]
name = Test Character
author = Test Author

[Files]
sprite = char.sff
anim = Char.AIR
cns = char.cns
`
	if err := os.WriteFile(filepath.Join(dir, "char.def"), []byte(defContent), 0o644); err != nil {
		t.Fatalf("test setup: writing .def fixture: %v", err)
	}

	cnsContent := `[Statedef 200, Attack]
type = S
movetype = A
physics = S
anim = 200
ctrl = 0

[State 200, ChangeState]
type = ChangeState
trigger1 = Time = 0
value = 0
`
	if err := os.WriteFile(filepath.Join(dir, "char.cns"), []byte(cnsContent), 0o644); err != nil {
		t.Fatalf("test setup: writing .cns fixture: %v", err)
	}

	airContent := `[Begin Action 200]
0,0, 0,0, 5
0,1, 10,10, 5
`
	// Actual on-disk filename is lowercase "char.air", but the .def above
	// references "Char.AIR".
	if err := os.WriteFile(filepath.Join(dir, "char.air"), []byte(airContent), 0o644); err != nil {
		t.Fatalf("test setup: writing .air fixture: %v", err)
	}

	sprites := []sff.V1WriteSprite{
		{Group: 0, Image: 0, AxisX: 32, AxisY: 128, PixelData: mustEncodePCXFixture(t, 4, 2), Palette: make([]byte, sff.V1PaletteBlockSize)},
		{Group: 0, Image: 1, AxisX: 33, AxisY: 130, PixelData: mustEncodePCXFixture(t, 6, 3), Palette: make([]byte, sff.V1PaletteBlockSize)},
	}
	var sffBuf bytes.Buffer
	if err := sff.SerializeV1(&sffBuf, [4]byte{1, 0, 0, 1}, false, sprites); err != nil {
		t.Fatalf("test setup: SerializeV1 failed: %v", err)
	}
	if err := os.WriteFile(filepath.Join(dir, "char.sff"), sffBuf.Bytes(), 0o644); err != nil {
		t.Fatalf("test setup: writing .sff fixture: %v", err)
	}

	c, err := Load(filepath.Join(dir, "char.def"))
	if err != nil {
		t.Fatalf("Load returned error for a case-mismatched referenced file: %v", err)
	}

	if len(c.Animations) != 1 {
		t.Fatalf("expected 1 animation loaded via case-insensitive fallback, got %d", len(c.Animations))
	}
	if c.Animations[0].Number != 200 {
		t.Errorf("expected action 200, got %d", c.Animations[0].Number)
	}
}

func TestLoad_DefReferencesFileWithNoCaseInsensitiveMatch_ReturnsDescriptiveErrorNotPanic(t *testing.T) {
	defPath := writeFixtureCharacter(t)
	dir := filepath.Dir(defPath)
	if err := os.Remove(filepath.Join(dir, "char.air")); err != nil {
		t.Fatalf("test setup: removing .air fixture: %v", err)
	}

	_, err := Load(defPath)
	if err == nil {
		t.Fatal("expected an error when the referenced file has no case-insensitive match either, got nil")
	}
	if !os.IsNotExist(errors.Unwrap(err)) {
		t.Errorf("expected a not-exist error, got: %v", err)
	}
}

func TestLoad_DefFileItselfMissing_ReturnsDescriptiveErrorNotPanic(t *testing.T) {
	_, err := Load(filepath.Join(t.TempDir(), "does-not-exist.def"))
	if err == nil {
		t.Fatal("expected an error when the .def file itself does not exist, got nil")
	}
}

// TestLoad_DefWithoutFilesSection_ReturnsClearDiagnosticNotFilesystemError
// covers backlog item 051: an Ikemen GO storyboard/intro/ending screen .def
// (a [SceneDef]/[Scene N]-based file, an entirely different sub-format) has
// no [Files] section at all. def.Parse correctly skips those unrecognized
// sections per its own documented contract, leaving CharacterInfo's file
// fields empty — Load must catch that before attempting to open an empty
// referenced path (which resolves to the containing directory itself) and
// name the real problem, instead of surfacing a raw, confusing
// "is a directory" filesystem error.
// TestLoad_DefReferencesSoundFile_DecodesAndExposesSoundGroups covers
// backlog item 057's nominal path: Load resolves and decodes SoundFile via
// the snd library, exposing the result as Character.Sounds keyed by
// (Group, Sample) the same way sff-resolved Sprites are keyed by
// (Group, Image).
func TestLoad_DefReferencesSoundFile_DecodesAndExposesSoundGroups(t *testing.T) {
	sample0 := []int16{100, -100, 200}
	sample1 := []int16{1, 2, 3, 4}
	raw0 := make([]byte, len(sample0)*2)
	for i, s := range sample0 {
		binary.LittleEndian.PutUint16(raw0[i*2:i*2+2], uint16(s))
	}
	raw1 := make([]byte, len(sample1)*2)
	for i, s := range sample1 {
		binary.LittleEndian.PutUint16(raw1[i*2:i*2+2], uint16(s))
	}

	sndBytes := buildV1SndFile(t, []sndFixtureEntry{
		{group: 0, sample: 0, payload: buildWAVFixture(t, 1, 44100, 16, raw0)},
		{group: 0, sample: 1, payload: buildWAVFixture(t, 1, 22050, 16, raw1)},
		{group: 1, sample: 5, payload: buildWAVFixture(t, 1, 44100, 16, raw0)},
	})

	defPath := writeFixtureCharacterWithSoundFile(t, sndBytes)

	c, err := Load(defPath)
	if err != nil {
		t.Fatalf("Load returned error: %v", err)
	}

	if c.SoundFile != "char.snd" {
		t.Errorf("expected SoundFile %q, got %q", "char.snd", c.SoundFile)
	}
	if len(c.Sounds) != 2 {
		t.Fatalf("expected 2 sound groups (0 and 1), got %d: %+v", len(c.Sounds), c.Sounds)
	}

	group0 := c.Sounds[0]
	if group0.Index != 0 {
		t.Errorf("expected first group index 0, got %d", group0.Index)
	}
	if len(group0.Sounds) != 2 {
		t.Fatalf("expected 2 sounds in group 0, got %d", len(group0.Sounds))
	}
	if group0.Sounds[0].Sample != 0 || group0.Sounds[1].Sample != 1 {
		t.Errorf("expected samples 0 and 1 in group 0, got %d and %d", group0.Sounds[0].Sample, group0.Sounds[1].Sample)
	}
	if got := group0.Sounds[0].PCM; !equalInt16Slices(got, sample0) {
		t.Errorf("expected group 0 sample 0 PCM %v, got %v", sample0, got)
	}
	if group0.Sounds[0].SampleRate != 44100 {
		t.Errorf("expected sample rate 44100, got %d", group0.Sounds[0].SampleRate)
	}
	if group0.Sounds[1].SampleRate != 22050 {
		t.Errorf("expected sample rate 22050, got %d", group0.Sounds[1].SampleRate)
	}
	if group0.Sounds[0].Channels != 1 {
		t.Errorf("expected 1 channel, got %d", group0.Sounds[0].Channels)
	}

	group1 := c.Sounds[1]
	if group1.Index != 1 || len(group1.Sounds) != 1 || group1.Sounds[0].Sample != 5 {
		t.Fatalf("expected group 1 with a single sample 5, got %+v", group1)
	}
}

func equalInt16Slices(a, b []int16) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

// TestLoad_DefWithoutSoundFile_LoadsSuccessfullyWithNoSounds covers backlog
// item 057's optionality requirement: unlike AnimationFile/SpriteFile/
// ConstantsFile, an empty SoundFile is not an error — every other file kind
// still loads normally, and Sounds is simply empty.
func TestLoad_DefWithoutSoundFile_LoadsSuccessfullyWithNoSounds(t *testing.T) {
	defPath := writeFixtureCharacter(t)

	c, err := Load(defPath)
	if err != nil {
		t.Fatalf("Load returned error for a character with no SoundFile: %v", err)
	}
	if len(c.Sounds) != 0 {
		t.Errorf("expected no sounds for a character with no SoundFile, got %+v", c.Sounds)
	}
	if len(c.Animations) == 0 || len(c.Sprites) == 0 || len(c.StateDefs) == 0 {
		t.Errorf("expected every other file kind to still load, got %+v", c)
	}
}

// TestLoad_DefReferencesMissingSoundFile_ReturnsDescriptiveErrorNotPanic
// covers the "once referenced" half of item 057's optionality decision
// (.vibe/decisions/029): a declared but missing SoundFile is a hard error,
// matching the existing convention for the other referenced files.
func TestLoad_DefReferencesMissingSoundFile_ReturnsDescriptiveErrorNotPanic(t *testing.T) {
	defPath := writeFixtureCharacterWithSoundFile(t, nil) // sound = char.snd, but char.snd is never written

	_, err := Load(defPath)
	if err == nil {
		t.Fatal("expected an error when the referenced .snd file is missing, got nil")
	}
	if !strings.Contains(err.Error(), "char.snd") {
		t.Errorf("expected error to name the missing sound file, got: %v", err)
	}
}

// TestLoad_DefReferencesMalformedSoundFile_ReturnsDescriptiveErrorNotPanic
// covers the error path for a SoundFile that exists but isn't a valid .snd
// file (e.g. truncated or corrupted).
func TestLoad_DefReferencesMalformedSoundFile_ReturnsDescriptiveErrorNotPanic(t *testing.T) {
	defPath := writeFixtureCharacterWithSoundFile(t, []byte("not a sound file"))

	_, err := Load(defPath)
	if err == nil {
		t.Fatal("expected an error when the referenced .snd file is malformed, got nil")
	}
	if !strings.Contains(err.Error(), "char.snd") {
		t.Errorf("expected error to name the malformed sound file, got: %v", err)
	}
}

func TestLoad_DefWithoutFilesSection_ReturnsClearDiagnosticNotFilesystemError(t *testing.T) {
	dir := t.TempDir()

	defContent := `[SceneDef]
spr = system.sff
fadein.time = 30
fadeout.time = 30

[Scene 0]
type = layerinfo
`
	defPath := filepath.Join(dir, "Ending.def")
	if err := os.WriteFile(defPath, []byte(defContent), 0o644); err != nil {
		t.Fatalf("test setup: writing .def fixture: %v", err)
	}

	_, err := Load(defPath)
	if err == nil {
		t.Fatal("expected an error when the .def file has no [Files] section, got nil")
	}
	if !strings.Contains(err.Error(), defPath) {
		t.Errorf("expected error to name the .def path %q, got: %v", defPath, err)
	}
	if strings.Contains(err.Error(), "is a directory") {
		t.Errorf("expected a clear diagnostic instead of a raw filesystem error, got: %v", err)
	}
	if !strings.Contains(err.Error(), "[Files]") {
		t.Errorf("expected error to mention the missing [Files] section, got: %v", err)
	}
}

// setDefLine replaces one line of the .def at defPath.
func setDefLine(t *testing.T, defPath, oldLine, newLine string) {
	t.Helper()
	data, err := os.ReadFile(defPath)
	if err != nil {
		t.Fatalf("test setup: %v", err)
	}
	if !strings.Contains(string(data), oldLine) {
		t.Fatalf("test setup: %q not in the .def", oldLine)
	}
	if err := os.WriteFile(defPath, []byte(strings.Replace(string(data), oldLine, newLine, 1)), 0o644); err != nil {
		t.Fatalf("test setup: %v", err)
	}
}

// symlinkOrSkip creates link -> target, skipping the test where symbolic
// links cannot be created.
func symlinkOrSkip(t *testing.T, target, link string) {
	t.Helper()
	if err := os.Symlink(target, link); err != nil {
		t.Skipf("symbolic links unavailable: %v", err)
	}
}

func TestLoad_SymlinkedReferencedFile_ReturnsErrorNamingTheLink(t *testing.T) {
	for _, file := range []string{"char.sff", "char.air", "char.cns", "char.snd"} {
		t.Run(file, func(t *testing.T) {
			defPath := writeFixtureCharacterWithSoundFile(t, buildV1SndFile(t, nil))
			dir := filepath.Dir(defPath)
			elsewhere := filepath.Join(t.TempDir(), file)
			if err := os.Rename(filepath.Join(dir, file), elsewhere); err != nil {
				t.Fatal(err)
			}
			symlinkOrSkip(t, elsewhere, filepath.Join(dir, file))

			_, err := Load(defPath)
			if err == nil {
				t.Fatal("expected an error for a symbolic link, got nil")
			}
			if !strings.Contains(err.Error(), "symbolic link") || !strings.Contains(err.Error(), file) {
				t.Errorf("expected an error naming the symbolic link %s, got: %v", file, err)
			}
		})
	}
}

func TestLoad_ReferenceThroughSymlinkedFolder_ReturnsError(t *testing.T) {
	defPath := writeFixtureCharacter(t)
	dir := filepath.Dir(defPath)
	real := filepath.Join(t.TempDir(), "real")
	if err := os.Mkdir(real, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(filepath.Join(dir, "char.air"), filepath.Join(real, "char.air")); err != nil {
		t.Fatal(err)
	}
	symlinkOrSkip(t, real, filepath.Join(dir, "data"))
	setDefLine(t, defPath, "anim = char.air", `anim = data\char.air`)

	_, err := Load(defPath)
	if err == nil || !strings.Contains(err.Error(), "symbolic link") || !strings.Contains(err.Error(), "data") {
		t.Errorf("expected an error naming the symbolic link data, got: %v", err)
	}
}

func TestLoad_ReferenceLeavingOrOutsideTheFolder_ReturnsDescriptiveError(t *testing.T) {
	cases := map[string]string{
		"dot dot":                         `../outside.air`,
		"dot dot with backslashes":        `..\outside.air`,
		"dot dot behind a missing folder": `missing/../../outside.air`,
		"absolute":                        "", // filled below with the real path
		"drive letter backslash":          `C:\outside.air`,
		"drive letter slash":              `c:/outside.air`,
	}
	for name, ref := range cases {
		t.Run(name, func(t *testing.T) {
			defPath := writeFixtureCharacter(t)
			dir := filepath.Dir(defPath)
			outside := filepath.Join(filepath.Dir(dir), "outside.air")
			if err := os.WriteFile(outside, []byte("[Begin Action 1]\n0,0, 0,0, 5\n"), 0o644); err != nil {
				t.Fatal(err)
			}
			if name == "absolute" {
				ref = outside
			}
			setDefLine(t, defPath, "anim = char.air", "anim = "+ref)

			_, err := Load(defPath)
			if err == nil {
				t.Fatal("expected an error, got nil")
			}
			if !strings.Contains(err.Error(), "opening animation file") {
				t.Errorf("expected the opening-animation-file message, got: %v", err)
			}
			if !strings.Contains(err.Error(), "leaves its folder") && !strings.Contains(err.Error(), "is absolute") {
				t.Errorf("expected the reason (leaves its folder / is absolute), got: %v", err)
			}
		})
	}
}

func TestLoad_ReferenceToAbsoluteDevicePath_ReturnsErrorWithoutReading(t *testing.T) {
	defPath := writeFixtureCharacter(t)
	setDefLine(t, defPath, "cns = char.cns", "cns = /dev/zero")

	_, err := Load(defPath)
	if err == nil || !strings.Contains(err.Error(), "is absolute") {
		t.Errorf("expected an absolute-reference error, got: %v", err)
	}
}

func TestLoad_ReferencedFileOverTheSizeCap_ReturnsErrorNamingTheFile(t *testing.T) {
	defPath := writeFixtureCharacter(t)
	cnsPath := filepath.Join(filepath.Dir(defPath), "char.cns")
	if err := os.Truncate(cnsPath, maxReferencedFileSize+1); err != nil { // sparse: nothing is written
		t.Skipf("cannot make a sparse file: %v", err)
	}

	_, err := Load(defPath)
	if err == nil || !strings.Contains(err.Error(), "char.cns") || !strings.Contains(err.Error(), "too large") {
		t.Errorf("expected a too-large error naming char.cns, got: %v", err)
	}
}

func TestLoad_ReferencedDirectory_ReturnsNotRegularFileError(t *testing.T) {
	defPath := writeFixtureCharacter(t)
	if err := os.Mkdir(filepath.Join(filepath.Dir(defPath), "folder.cns"), 0o755); err != nil {
		t.Fatal(err)
	}
	setDefLine(t, defPath, "cns = char.cns", "cns = folder.cns")

	_, err := Load(defPath)
	if err == nil || !strings.Contains(err.Error(), "not a regular file") {
		t.Errorf("expected a not-a-regular-file error, got: %v", err)
	}
}

func TestLoad_V2SoundExternalReference_FoundCaseInsensitivelyAndContained(t *testing.T) {
	wav := buildWAVFixture(t, 1, 22050, 16, []byte{1, 0, 2, 0})
	load := func(t *testing.T, ref string, files map[string][]byte) Sound {
		t.Helper()
		snd := buildV2SndFile(t, []sndFixtureEntry{{group: 1, sample: 0, payload: []byte(ref)}})
		defPath := writeFixtureCharacterWithSoundFile(t, snd)
		dir := filepath.Dir(defPath)
		for name, data := range files {
			target := filepath.Join(dir, filepath.FromSlash(name))
			if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(target, data, 0o644); err != nil {
				t.Fatal(err)
			}
		}
		c, err := Load(defPath)
		if err != nil {
			t.Fatalf("Load: %v", err)
		}
		if len(c.Sounds) != 1 || len(c.Sounds[0].Sounds) != 1 {
			t.Fatalf("expected one sound, got %+v", c.Sounds)
		}
		return c.Sounds[0].Sounds[0]
	}

	t.Run("found with other case and backslash", func(t *testing.T) {
		s := load(t, `SFX\Hit.WAV`, map[string][]byte{"sfx/hit.wav": wav})
		if s.Error != "" || !equalInt16Slices(s.PCM, []int16{1, 2}) {
			t.Errorf("expected the samples 1, 2 of sfx/hit.wav, got Error %q and PCM %v", s.Error, s.PCM)
		}
	})
	t.Run("leaving the folder is refused", func(t *testing.T) {
		s := load(t, `../hit.wav`, nil)
		if !strings.Contains(s.Error, "leaves its folder") || len(s.PCM) != 0 {
			t.Errorf("expected a leaves-its-folder error and no PCM, got Error %q and %d bytes", s.Error, len(s.PCM))
		}
	})
}

// lyingSizeFS serves one file whose Stat reports a size of 0 whatever its content.
type lyingSizeFS struct{ data string }

type lyingSizeFile struct {
	fs.File
	name string
}

func (l lyingSizeFS) Open(name string) (fs.File, error) {
	f, err := fstest.MapFS{name: {Data: []byte(l.data)}}.Open(name)
	if err != nil {
		return nil, err
	}
	return lyingSizeFile{File: f, name: name}, nil
}

func (l lyingSizeFS) ReadDir(name string) ([]fs.DirEntry, error) {
	return fstest.MapFS{"f": {Data: []byte(l.data)}}.ReadDir(name)
}

func (l lyingSizeFile) Stat() (fs.FileInfo, error) {
	info, err := l.File.Stat()
	if err != nil {
		return nil, err
	}
	return lyingSizeInfo{info}, nil
}

type lyingSizeInfo struct{ fs.FileInfo }

func (lyingSizeInfo) Size() int64 { return 0 }

func TestCappedFile_ReadingPastTheLimit_ReturnsErrorNamingTheLimit(t *testing.T) {
	atLimit := &cappedFile{File: lyingSizeFile{File: mustOpenMap(t, "0123456789")}, limit: 10}
	data, err := io.ReadAll(atLimit)
	if err != nil || string(data) != "0123456789" {
		t.Fatalf("a file of exactly the limit must read fully, got %q, %v", data, err)
	}

	pastLimit := &cappedFile{File: lyingSizeFile{File: mustOpenMap(t, "0123456789A")}, limit: 10}
	_, err = io.ReadAll(pastLimit)
	if err == nil || !strings.Contains(err.Error(), "too large") {
		t.Errorf("expected a too-large error past the limit, got: %v", err)
	}
}

func mustOpenMap(t *testing.T, content string) fs.File {
	t.Helper()
	f, err := fstest.MapFS{"f": {Data: []byte(content)}}.Open("f")
	if err != nil {
		t.Fatal(err)
	}
	return f
}

func TestSourceOpen_FileWhoseStatUnderstatesItsSize_IsStillCappedWhileReading(t *testing.T) {
	src := source{files: fsFiles{lyingSizeFS{data: "abc"}}, dir: "."}
	f, err := src.open("f")
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	defer f.Close()
	capped, ok := f.(*cappedFile)
	if !ok || capped.limit != maxReferencedFileSize {
		t.Fatalf("expected a cappedFile limited to maxReferencedFileSize, got %T", f)
	}
}

func TestLoad_MissingFileInExistingFolderOfOtherCase_ErrorSpellsRealCaseFolder(t *testing.T) {
	defPath := writeMovelistCharacter(t, "movelist = Data\\movelist.dat\n")
	dir := filepath.Dir(defPath)
	if err := os.Mkdir(filepath.Join(dir, "data"), 0o755); err != nil {
		t.Fatal(err)
	}

	c, err := Load(defPath)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	want := dir + "/data/movelist.dat"
	if len(c.Movelists) != 1 || !strings.Contains(c.Movelists[0].Error, "open "+want+": no such file or directory") {
		t.Errorf("expected an error spelling %s, got %#v", want, c.Movelists)
	}
}

// openRecordingFS records every name asked to Open, like the game's web probe
// that learns which files a character needs from the Opens that miss.
type openRecordingFS struct {
	fstest.MapFS
	opened *[]string
}

func (r openRecordingFS) Open(name string) (fs.File, error) {
	*r.opened = append(*r.opened, name)
	return r.MapFS.Open(name)
}

func TestSourceOpen_MissingReference_AsksTheFSToOpenTheRealCaseMissPath(t *testing.T) {
	cases := map[string]struct{ reference, want string }{
		"missing file in an existing folder of another case": {`Data\Missing.cmd`, "data/Missing.cmd"},
		"missing file behind a missing folder":               {`gone\sub\x.cmd`, "gone/sub/x.cmd"},
		"missing file next to the def":                       {`x.cmd`, "x.cmd"},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			var opened []string
			fsys := openRecordingFS{MapFS: fstest.MapFS{"data/other.cmd": {Data: []byte("x")}}, opened: &opened}
			src := source{files: fsFiles{fsys}, dir: "."}

			_, err := src.open(tc.reference)
			if !errors.Is(err, fs.ErrNotExist) {
				t.Fatalf("expected a not-exist error, got: %v", err)
			}
			found := false
			for _, o := range opened {
				if o == tc.want {
					found = true
				}
			}
			if !found {
				t.Errorf("expected Open(%q) among the calls, got %q", tc.want, opened)
			}
			var pathErr *fs.PathError
			if !errors.As(err, &pathErr) || pathErr.Path != tc.want || pathErr.Op != "open" {
				t.Errorf("expected an open PathError on %q, got: %v", tc.want, err)
			}
		})
	}
}
