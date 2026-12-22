package character

import (
	"fmt"
	"strings"
	"testing"

	"github.com/openkakutou/character/cns"
	"github.com/openkakutou/character/zss"
)

func cnsFile(file string, numbers ...int) parsedStateFile {
	f := parsedStateFile{file: file}
	for _, n := range numbers {
		f.cns = append(f.cns, cns.StateDef{Number: n})
	}
	return f
}

func zssFile(file string, numbers ...int) parsedStateFile {
	f := parsedStateFile{file: file}
	for _, n := range numbers {
		f.zss = append(f.zss, zss.Block{Kind: zss.BlockKindStatedef, Number: n})
	}
	return f
}

// describe renders States as "number:file+file ..." so a test pins the
// whole table, order included.
func describe(states []State) string {
	var out []string
	for _, s := range states {
		files := make([]string, len(s.Parts))
		for i, p := range s.Parts {
			files[i] = p.File
		}
		out = append(out, fmt.Sprintf("%d:%s", s.Number, strings.Join(files, "+")))
	}
	return strings.Join(out, " ")
}

func TestMergeStates_StatesInFirstDefinitionOrder_EachWithItsFile(t *testing.T) {
	got, errs := mergeStates([]parsedStateFile{
		cnsFile("a.cns", 200, 100),
		cnsFile("b.cns", 300),
		cnsFile("cmd", 400),
		cnsFile("common1.cns", 5000),
	}, false)
	if want := "200:a.cns 100:a.cns 300:b.cns 400:cmd 5000:common1.cns"; describe(got) != want || errs != nil {
		t.Errorf("got %q errs %v, want %q", describe(got), errs, want)
	}
}

func TestMergeStates_PositiveStateInTwoFiles_FirstFileWins(t *testing.T) {
	got, _ := mergeStates([]parsedStateFile{cnsFile("a.cns", 200), cnsFile("common1.cns", 200, 5000)}, true)
	if want := "200:a.cns 5000:common1.cns"; describe(got) != want {
		t.Errorf("got %q, want %q", describe(got), want)
	}
}

func TestMergeStates_PositiveStateInZssThenCns_ZssWins(t *testing.T) {
	got, _ := mergeStates([]parsedStateFile{zssFile("a.zss", 200), cnsFile("b.cns", 200)}, true)
	if want := "200:a.zss"; describe(got) != want || got[0].Parts[0].ZSS == nil || got[0].Parts[0].CNS != nil {
		t.Errorf("got %q, want only the zss part %q", describe(got), want)
	}
}

func TestMergeStates_DuplicateInsideOneCnsFile_FirstKept(t *testing.T) {
	file := cnsFile("a.cns", 200, 200)
	file.cns[0].Anim = 1
	file.cns[1].Anim = 2
	got, _ := mergeStates([]parsedStateFile{file}, true)
	if len(got) != 1 || len(got[0].Parts) != 1 || got[0].Parts[0].CNS.Anim != 1 {
		t.Errorf("got %+v, want the first definition only", got)
	}
}

func TestMergeStates_NegativeCnsStateInTwoFiles_MugenCharacterKeepsFirst(t *testing.T) {
	got, _ := mergeStates([]parsedStateFile{cnsFile("a.cns", -2), cnsFile("b.cns", -2)}, false)
	if want := "-2:a.cns"; describe(got) != want {
		t.Errorf("got %q, want %q", describe(got), want)
	}
}

func TestMergeStates_NegativeCnsStateInTwoFiles_IkemenCharacterAccumulatesEarlierFirst(t *testing.T) {
	got, _ := mergeStates([]parsedStateFile{cnsFile("a.cns", -2), cnsFile("b.cns", 200), cnsFile("c.cns", -2)}, true)
	if want := "-2:a.cns+c.cns 200:b.cns"; describe(got) != want {
		t.Errorf("got %q, want %q", describe(got), want)
	}
}

func TestMergeStates_NegativeCnsDuplicateInOneFile_IkemenCharacterKeepsOnePart(t *testing.T) {
	got, _ := mergeStates([]parsedStateFile{cnsFile("a.cns", -1, -1)}, true)
	if want := "-1:a.cns"; describe(got) != want {
		t.Errorf("got %q, want %q", describe(got), want)
	}
}

func TestMergeStates_NegativeZssStates_AccumulateEvenForMugenCharacter(t *testing.T) {
	got, _ := mergeStates([]parsedStateFile{cnsFile("a.cns", -1), zssFile("b.zss", -1), zssFile("d.zss", -1), cnsFile("c.cns", -1)}, false)
	if want := "-1:a.cns+b.zss+d.zss"; describe(got) != want {
		t.Errorf("got %q, want %q", describe(got), want)
	}
}

func TestMergeStates_ZssStatedefWithSymbolicNumber_ReportedNotKeyed(t *testing.T) {
	file := zssFile("a.zss", 200)
	file.zss = append(file.zss,
		zss.Block{Kind: zss.BlockKindStatedef, NumberRaw: "const(StateDizzy)"},
		zss.Block{Kind: zss.BlockKindFunction, Name: "F"})
	got, errs := mergeStates([]parsedStateFile{file}, true)
	if want := "200:a.zss"; describe(got) != want {
		t.Errorf("got %q, want %q (symbolic statedef and function skipped)", describe(got), want)
	}
	if len(errs) != 1 || errs[0].File != "a.zss" || !strings.Contains(errs[0].Error, "const(StateDizzy)") {
		t.Errorf("errs = %+v, want one naming a.zss and the token", errs)
	}
}

func TestMergeStates_CnsStatedefWithConst_ReportedNotKeyedAsStateZero(t *testing.T) {
	file := cnsFile("a.cns", 0, 200)
	file.cns = append(file.cns, cns.StateDef{NumberRaw: "const(StateDizzy)"}, cns.StateDef{Number: -10, NumberRaw: "+1"})
	got, errs := mergeStates([]parsedStateFile{file}, false)
	if want := "0:a.cns 200:a.cns -10:a.cns"; describe(got) != want {
		t.Errorf("got %q, want %q (the const state is not state 0; +1 is state -10)", describe(got), want)
	}
	if len(errs) != 1 || errs[0].File != "a.cns" || !strings.Contains(errs[0].Error, "const(StateDizzy)") {
		t.Errorf("errs = %+v, want one naming a.cns and the const(...) number", errs)
	}
}

func TestMergeStates_NoFiles_ReturnsNonNilEmpty(t *testing.T) {
	got, errs := mergeStates(nil, true)
	if got == nil || len(got) != 0 || errs != nil {
		t.Errorf("got %#v, %v", got, errs)
	}
}

func TestIsIkemenVersion(t *testing.T) {
	cases := map[string]bool{
		"": false, "0": false, "0.0": false, "0.0.5": false, "x": false,
		"0.98": true, "1": true, "1.0": true, " 0 . 1 ": true, "0.x": false,
	}
	for in, want := range cases {
		if got := isIkemenVersion(in); got != want {
			t.Errorf("isIkemenVersion(%q) = %v, want %v", in, got, want)
		}
	}
}

// Ikemen GO rejects a .zss defining a state twice ("State %v already defined
// in the same file", compiler.go:8441-8448): the first definition stays, the
// repeat is reported with the file and the number.
func TestMergeStates_ZssStateTwiceInOneFile_FirstKeptRepeatReported(t *testing.T) {
	for _, number := range []int{-1, 200} {
		got, errs := mergeStates([]parsedStateFile{zssFile("a.zss", number, number)}, true)
		if want := fmt.Sprintf("%d:a.zss", number); describe(got) != want {
			t.Errorf("state %d: got %q, want %q", number, describe(got), want)
		}
		if len(errs) != 1 || errs[0].File != "a.zss" || !strings.Contains(errs[0].Error, fmt.Sprint(number)) || !strings.Contains(errs[0].Error, "already defined") {
			t.Errorf("state %d: errs = %+v, want one naming a.zss and the number", number, errs)
		}
	}
}

func TestMergeStates_ZssStateInTwoFiles_NotReportedAsSameFileDuplicate(t *testing.T) {
	_, errs := mergeStates([]parsedStateFile{zssFile("a.zss", -1), zssFile("b.zss", -1)}, true)
	if len(errs) != 0 {
		t.Errorf("errs = %+v, want none", errs)
	}
}
