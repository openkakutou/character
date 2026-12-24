package character

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"testing/fstest"
)

// statedefs returns .cns text defining one empty Statedef per number.
func statedefs(numbers ...int) string {
	var b strings.Builder
	for _, n := range numbers {
		fmt.Fprintf(&b, "[Statedef %d]\ntype = S\nanim = %d\n\n", n, n)
	}
	return b.String()
}

// writeStatesCharacter writes a character whose .def holds infoExtra after
// its [Info] name and filesSection in [Files], plus files next to it, and
// returns the .def path. It has no cns entry unless filesSection adds one.
func writeStatesCharacter(t *testing.T, infoExtra, filesSection string, files map[string]string) string {
	t.Helper()
	defPath := writeZssCharacter(t, filesSection, files)
	text := "[Info]\nname = Z\n" + infoExtra + "\n[Files]\nsprite = char.sff\nanim = char.air\n" + filesSection
	if err := os.WriteFile(defPath, []byte(text), 0o644); err != nil {
		t.Fatalf("test setup: %v", err)
	}
	return defPath
}

const cmdWithState = "[Command]\nname = \"x\"\ncommand = a\ntime = 1\n\n[Statedef -1]\n\n[State -1, go]\ntype = Null\ntrigger1 = 1\n"

func TestLoad_StateFiles_MergedInStThenCmdThenStcommonOrder(t *testing.T) {
	path := writeStatesCharacter(t, "", "cmd = c.cmd\nst1 = b.cns\nst = a.cns\nstcommon = common1.cns\n", map[string]string{
		"a.cns":       statedefs(200, 300),
		"b.cns":       statedefs(300, 400),
		"c.cmd":       cmdWithState,
		"common1.cns": statedefs(200, 5000),
	})
	c, err := Load(path)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	want := "200:a.cns 300:a.cns 400:b.cns -1:c.cmd 5000:common1.cns"
	if got := describe(c.States); got != want {
		t.Errorf("States = %q, want %q", got, want)
	}
	if c.StateErrors != nil {
		t.Errorf("StateErrors = %+v", c.StateErrors)
	}
	if first := c.States[0].Parts[0]; first.CNS == nil || first.CNS.Anim != 200 || first.ZSS != nil {
		t.Errorf("state 200 part = %+v, want the CNS definition of a.cns", first)
	}
}

func TestLoad_StateFilesInShuffledAndDuplicatedKeys_FollowIkemenOrderAndFirstValue(t *testing.T) {
	path := writeStatesCharacter(t, "", "st10 = ten.cns\nst2 = two.cns\nst1 = one.cns\nst1 = other.cns\n", map[string]string{
		"ten.cns": statedefs(10), "two.cns": statedefs(2), "one.cns": statedefs(1), "other.cns": statedefs(99),
	})
	c, err := Load(path)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if want := "1:one.cns 2:two.cns 10:ten.cns"; describe(c.States) != want {
		t.Errorf("States = %q, want %q", describe(c.States), want)
	}
}

func TestLoad_NegativeStateInTwoFiles_OnlyIkemenCharacterAccumulates(t *testing.T) {
	files := map[string]string{"a.cns": "[Statedef -2]\n", "b.cns": "[Statedef -2]\n"}
	section := "st = a.cns\nst1 = b.cns\n"

	mugen, err := Load(writeStatesCharacter(t, "mugenversion = 1.1\n", section, files))
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if want := "-2:a.cns"; describe(mugen.States) != want {
		t.Errorf("MUGEN character: States = %q, want %q", describe(mugen.States), want)
	}

	ikemen, err := Load(writeStatesCharacter(t, "ikemenversion = 0.99\n", section, files))
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if want := "-2:a.cns+b.cns"; describe(ikemen.States) != want {
		t.Errorf("Ikemen character: States = %q, want %q", describe(ikemen.States), want)
	}
}

func TestLoad_ZssAndCnsDefineSameState_FirstFileWins(t *testing.T) {
	path := writeStatesCharacter(t, "", "st = a.zss\nst1 = b.cns\n", map[string]string{
		"a.zss": zssFixtureText, "b.cns": statedefs(200),
	})
	c, err := Load(path)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if describe(c.States) != "200:a.zss" || c.States[0].Parts[0].ZSS == nil || c.States[0].Parts[0].CNS != nil {
		t.Errorf("States = %q, want the zss definition only", describe(c.States))
	}
}

func TestLoad_CnsEntry_StaysInStateDefsOnly(t *testing.T) {
	path := writeStatesCharacter(t, "", "cns = k.cns\nst = a.cns\n", map[string]string{
		"k.cns": statedefs(700, 701), "a.cns": statedefs(200),
	})
	c, err := Load(path)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if want := "200:a.cns"; describe(c.States) != want {
		t.Errorf("States = %q, want %q", describe(c.States), want)
	}
	if len(c.StateDefs) != 2 || c.StateDefs[0].Number != 700 {
		t.Errorf("StateDefs = %+v, want the two states of k.cns", c.StateDefs)
	}
}

func TestLoad_StcommonOnlyInSearchDir_FoundThereAndFirstDirWins(t *testing.T) {
	path := writeStatesCharacter(t, "", "stcommon = common1.cns\n", nil)
	first, second := t.TempDir(), t.TempDir()
	if err := os.WriteFile(filepath.Join(first, "COMMON1.CNS"), []byte(statedefs(5000)), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(second, "common1.cns"), []byte(statedefs(5000, 5001)), 0o644); err != nil {
		t.Fatal(err)
	}
	c, err := Load(path, first, second)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if want := "5000:common1.cns"; describe(c.States) != want {
		t.Errorf("States = %q, want %q (first folder only, case-insensitive)", describe(c.States), want)
	}
}

func TestLoad_StcommonInCharacterFolderAndSearchDir_CharacterFolderWins(t *testing.T) {
	path := writeStatesCharacter(t, "", "stcommon = common1.cns\n", map[string]string{"common1.cns": statedefs(1)})
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "common1.cns"), []byte(statedefs(2)), 0o644); err != nil {
		t.Fatal(err)
	}
	c, err := Load(path, dir)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if want := "1:common1.cns"; describe(c.States) != want {
		t.Errorf("States = %q, want %q", describe(c.States), want)
	}
}

func TestLoadFS_StcommonOnlyInSearchDir_FoundThere(t *testing.T) {
	def := "[Info]\nname = Z\n[Files]\nsprite = char.sff\nanim = char.air\nstcommon = common1.cns\n"
	fsys := fstest.MapFS{
		"chars/z/char.def":     {Data: []byte(def)},
		"chars/z/char.air":     {Data: []byte("[Begin Action 0]\n0,0, 0,0, 5\n")},
		"data/one/common1.cns": {Data: []byte(statedefs(5000))},
		"data/two/common1.cns": {Data: []byte(statedefs(5001))},
	}
	sffData, err := os.ReadFile(filepath.Join(filepath.Dir(writeFixtureCharacter(t)), "char.sff"))
	if err != nil {
		t.Fatal(err)
	}
	fsys["chars/z/char.sff"] = &fstest.MapFile{Data: sffData}
	c, err := LoadFS(fsys, "chars/z/char.def", "data/one", "data/two")
	if err != nil {
		t.Fatalf("LoadFS: %v", err)
	}
	if want := "5000:common1.cns"; describe(c.States) != want {
		t.Errorf("States = %q, want %q", describe(c.States), want)
	}
}

func TestLoad_StateFileFoundNowhere_ReportedAndOthersMerged(t *testing.T) {
	path := writeStatesCharacter(t, "", "st = a.cns\nst1 = gone.cns\nstcommon = common1.cns\n", map[string]string{"a.cns": statedefs(200)})
	c, err := Load(path)
	if err != nil {
		t.Fatalf("Load must succeed, got %v", err)
	}
	if want := "200:a.cns"; describe(c.States) != want {
		t.Errorf("States = %q, want %q", describe(c.States), want)
	}
	if len(c.StateErrors) != 2 || c.StateErrors[0].File != "gone.cns" || c.StateErrors[1].File != "common1.cns" ||
		!strings.Contains(c.StateErrors[0].Error, "not found") {
		t.Errorf("StateErrors = %+v, want gone.cns then common1.cns, not found", c.StateErrors)
	}
}

func TestLoad_MalformedZssStateFile_ReportedAndOthersMerged(t *testing.T) {
	path := writeStatesCharacter(t, "", "st = bad.zss\nst1 = a.cns\n", map[string]string{"bad.zss": "[Statedef 1; type: S\n", "a.cns": statedefs(200)})
	c, err := Load(path)
	if err != nil {
		t.Fatalf("Load must succeed, got %v", err)
	}
	if want := "200:a.cns"; describe(c.States) != want {
		t.Errorf("States = %q, want %q", describe(c.States), want)
	}
	if len(c.StateErrors) != 1 || c.StateErrors[0].File != "bad.zss" || !strings.Contains(c.StateErrors[0].Error, "parsing") {
		t.Errorf("StateErrors = %+v, want one parsing error naming bad.zss", c.StateErrors)
	}
}

func TestLoad_ZssStateFileMissing_ReportedInStateErrorsToo(t *testing.T) {
	path := writeStatesCharacter(t, "", "st = gone.zss\n", nil)
	c, err := Load(path)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if len(c.StateErrors) != 1 || c.StateErrors[0].File != "gone.zss" || len(c.Scripts) != 1 || c.Scripts[0].Error == "" {
		t.Errorf("StateErrors = %+v Scripts = %+v", c.StateErrors, c.Scripts)
	}
}

func TestLoad_ZssFallbackFromCnsEntry_StatesFromZssSibling(t *testing.T) {
	path := writeStatesCharacter(t, "", "stcommon = common1.cns\n", map[string]string{"common1.cns.zss": zssFixtureText})
	c, err := Load(path)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if want := "200:common1.cns.zss"; describe(c.States) != want {
		t.Errorf("States = %q, want %q", describe(c.States), want)
	}
}

func TestLoadBytes_SameStateFilesAsLoad_GivesSameStates(t *testing.T) {
	files := map[string]string{
		"a.cns": statedefs(200, -2) + "[Statedef -1]\n", "b.zss": zssFixtureText + "\n[Statedef -2; type: S;]\n",
		"c.cmd": cmdWithState, "common1.cns": statedefs(200, 5000) + "[Statedef -2]\n",
	}
	section := "cmd = c.cmd\nst = a.cns\nst1 = b.zss\nstcommon = common1.cns\n"
	info := "ikemenversion = 1.0\n"
	path := writeStatesCharacter(t, info, section, files)
	loaded, err := Load(path)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}

	_, airBytes, sffBytes, cnsBytes := fixtureCharacterBytes(t)
	defBytes, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	stateFiles := map[string][]byte{}
	for name, content := range files {
		stateFiles[name] = []byte(content)
	}
	fromBytes, err := LoadBytes(defBytes, airBytes, sffBytes, cnsBytes, nil, []byte(cmdWithState), stateFiles, nil)
	if err != nil {
		t.Fatalf("LoadBytes: %v", err)
	}

	if want := "200:a.cns -2:a.cns+b.zss+common1.cns -1:a.cns+c.cmd 5000:common1.cns"; describe(loaded.States) != want {
		t.Errorf("Load States = %q, want %q", describe(loaded.States), want)
	}
	if !reflect.DeepEqual(fromBytes.States, loaded.States) {
		t.Errorf("LoadBytes States = %q, differ from Load's %q", describe(fromBytes.States), describe(loaded.States))
	}
	if !reflect.DeepEqual(fromBytes.StateErrors, loaded.StateErrors) {
		t.Errorf("StateErrors: LoadBytes %+v, Load %+v", fromBytes.StateErrors, loaded.StateErrors)
	}
}

func TestLoadBytes_StateFileNotSupplied_ReportedAndStatesJSONNeverNull(t *testing.T) {
	_, airBytes, sffBytes, cnsBytes := fixtureCharacterBytes(t)
	c, err := LoadBytes([]byte("[Files]\nst = a.cns\n"), airBytes, sffBytes, cnsBytes, nil, nil, nil, nil)
	if err != nil {
		t.Fatalf("LoadBytes: %v", err)
	}
	if len(c.StateErrors) != 1 || c.StateErrors[0].File != "a.cns" {
		t.Errorf("StateErrors = %+v", c.StateErrors)
	}
	data, err := json.Marshal(c)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), `"states":[]`) || !strings.Contains(string(data), `"stateErrors":[{"file":"a.cns"`) {
		t.Errorf("JSON lacks states:[] or stateErrors: %s", data)
	}
}

func TestLoadBytes_CnsStatePartsJSON_HaveNoNullCollections(t *testing.T) {
	_, airBytes, sffBytes, cnsBytes := fixtureCharacterBytes(t)
	c, err := LoadBytes([]byte("[Files]\nst = a.cns\n"), airBytes, sffBytes, cnsBytes, nil, nil,
		map[string][]byte{"a.cns": []byte("[Statedef 200]\n")}, nil)
	if err != nil {
		t.Fatalf("LoadBytes: %v", err)
	}
	data, err := json.Marshal(c.States)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(data), "null") {
		t.Errorf("States JSON has null: %s", data)
	}
}

// Real character: Kung Fu Man of the Ikemen GO quick-versus corpus. The
// expected numbers were derived from the files with grep, not from Load:
// 61 distinct Statedef numbers in Coding/System.cns, 174 distinct across
// System/Normal/Specials/Helpers/Supers.cns, tinybuffering.txt, the .cmd and
// common1.cns; -1 comes from the .cmd and -2 from System.cns (a MUGEN
// character: first definition only); 5000 only from common1.cns.
func TestLoad_RealKungFuManWithCommonFromAnotherCharacter_MatchesFileContents(t *testing.T) {
	root := filepath.Join(os.Getenv("HOME"), "workspace", "ikemen-quick-versus", "chars", "Misc")
	defPath := filepath.Join(root, "Kung Fu Man", "Kung Fu Man.def")
	if _, err := os.Stat(defPath); err != nil {
		skipOrFailWithoutCorpus(t, "ikemen-quick-versus corpus not found")
	}
	c, err := Load(defPath, filepath.Join(root, "Izuna"))
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if len(c.States) != 174 {
		t.Errorf("len(States) = %d, want 174", len(c.States))
	}
	fromSystem := 0
	byNumber := map[int]State{}
	for _, s := range c.States {
		byNumber[s.Number] = s
		if s.Parts[0].File == "Coding/System.cns" {
			fromSystem++
		}
	}
	// -2 and -3 are System.cns states too: 61 headers, all first definitions.
	if fromSystem != 61 {
		t.Errorf("states first defined in Coding/System.cns = %d, want 61", fromSystem)
	}
	if got := byNumber[5000].Parts; len(got) != 1 || got[0].File != "common1.cns" {
		t.Errorf("state 5000 parts = %+v, want one from common1.cns", got)
	}
	if got := byNumber[-1].Parts; len(got) != 1 || got[0].File != "DivineKFM.cmd" {
		t.Errorf("state -1 parts = %+v, want one from DivineKFM.cmd", got)
	}
	if got := byNumber[-2].Parts; len(got) != 1 || got[0].File != "Coding/System.cns" {
		t.Errorf("state -2 parts = %+v, want one from Coding/System.cns", got)
	}
	if len(c.StateErrors) != 0 {
		t.Errorf("StateErrors = %+v", c.StateErrors)
	}
}

// Ikemen GO skips a .cmd's lines until a real "[Statedef " header
// (compiler.go:7235-7238): a synthesized -1 stays in Commands.States
// (decision 026) but not in States.
func TestLoad_CmdWithoutStatedefHeader_StatesLeaveItOutCommandsKeepIt(t *testing.T) {
	headerless := "[Command]\nname = \"x\"\ncommand = a\ntime = 1\n\n[State -1, go]\ntype = Null\ntrigger1 = 1\n"
	c, err := Load(writeStatesCharacter(t, "", "cmd = c.cmd\nst = a.cns\n", map[string]string{"c.cmd": headerless, "a.cns": statedefs(200)}))
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if len(c.Commands.States) != 1 || c.Commands.States[0].Number != -1 {
		t.Errorf("Commands.States = %+v, want the synthesized -1", c.Commands.States)
	}
	if want := "200:a.cns"; describe(c.States) != want {
		t.Errorf("States = %q, want %q", describe(c.States), want)
	}
}

func TestLoad_CmdWithRealStatedefHeader_StatesHaveItsPart(t *testing.T) {
	c, err := Load(writeStatesCharacter(t, "", "cmd = c.cmd\n", map[string]string{"c.cmd": cmdWithState}))
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if want := "-1:c.cmd"; describe(c.States) != want {
		t.Errorf("States = %q, want %q", describe(c.States), want)
	}
}

// failingFS fails Open of one name with a non-not-found error.
type failingFS struct {
	fs.FS
	name string
}

func (f failingFS) Open(name string) (fs.File, error) {
	if name == f.name {
		return nil, errors.New("disk exploded")
	}
	return f.FS.Open(name)
}

func TestLoadFS_StateFileFailsToReadInCharacterFolder_ReportedAndLaterFolderNotUsed(t *testing.T) {
	def := "[Info]\nname = Z\n[Files]\nsprite = char.sff\nanim = char.air\nst = a.cns\n"
	base := fstest.MapFS{
		"chars/z/char.def": {Data: []byte(def)},
		"chars/z/char.air": {Data: []byte("[Begin Action 0]\n0,0, 0,0, 5\n")},
		"chars/z/a.cns":    {Data: []byte(statedefs(1))},
		"data/a.cns":       {Data: []byte(statedefs(2))},
	}
	sffData, err := os.ReadFile(filepath.Join(filepath.Dir(writeFixtureCharacter(t)), "char.sff"))
	if err != nil {
		t.Fatal(err)
	}
	base["chars/z/char.sff"] = &fstest.MapFile{Data: sffData}
	c, err := LoadFS(failingFS{FS: base, name: "chars/z/a.cns"}, "chars/z/char.def", "data")
	if err != nil {
		t.Fatalf("LoadFS: %v", err)
	}
	if len(c.StateErrors) != 1 || c.StateErrors[0].File != "a.cns" || !strings.Contains(c.StateErrors[0].Error, "disk exploded") {
		t.Errorf("StateErrors = %+v, want one for a.cns naming the read failure", c.StateErrors)
	}
	if len(c.States) != 0 {
		t.Errorf("States = %q, want none: the later folder's a.cns must not be used", describe(c.States))
	}
}

// A stray "[State ...]" before the first real "[Statedef " is skipped by
// Ikemen GO (compiler.go:7235-7238) but the real -1 after it is compiled: the
// synthesized state is left out of States, the real one is merged.
func TestLoad_CmdWithStrayStateBeforeRealStatedef_StatesHaveOnlyTheRealState(t *testing.T) {
	src := "[Command]\nname = \"x\"\ncommand = a\ntime = 1\n\n" +
		"[State -1, a]\ntype = StrayA\ntrigger1 = 1\n\n" +
		"[Statedef -1]\n\n[State -1, b]\ntype = RealB\ntrigger1 = 1\n"
	c, err := Load(writeStatesCharacter(t, "", "cmd = c.cmd\n", map[string]string{"c.cmd": src}))
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if want := "-1:c.cmd"; describe(c.States) != want {
		t.Fatalf("States = %q, want %q", describe(c.States), want)
	}
	var types []string
	for _, s := range c.States[0].Parts[0].CNS.Controllers {
		types = append(types, s.Type)
	}
	if len(types) != 1 || types[0] != "RealB" {
		t.Errorf("controllers in the merged -1 = %v, want [RealB]", types)
	}
	if len(c.Commands.States) == 0 {
		t.Errorf("Commands.States must stay unchanged (decision 026), got none")
	}
}
