package def

import (
	"errors"
	"reflect"
	"strings"
	"testing"
)

func TestParse_MultiSectionSample_ProducesExpectedCharacterInfo(t *testing.T) {
	src := `[Info]
name = "Kung Fu Man"
author = "Elecbyte"

[Files]
cmd = kfm.cmd
cns = kfm.cns
sprite = kfm.sff
anim = kfm.air
sound = kfm.snd
st = kfm.st
st1 = kfm_extra1.st
st2 = kfm_extra2.st
pal2 = kfm2.act
pal1 = kfm1.act
pal3 = kfm3.act
`

	info, err := Parse(strings.NewReader(src))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if info.Name != "Kung Fu Man" {
		t.Errorf("expected Name %q, got %q", "Kung Fu Man", info.Name)
	}
	if info.Author != "Elecbyte" {
		t.Errorf("expected Author %q, got %q", "Elecbyte", info.Author)
	}
	if info.SpriteFile != "kfm.sff" {
		t.Errorf("expected SpriteFile %q, got %q", "kfm.sff", info.SpriteFile)
	}
	if info.AnimationFile != "kfm.air" {
		t.Errorf("expected AnimationFile %q, got %q", "kfm.air", info.AnimationFile)
	}
	if info.SoundFile != "kfm.snd" {
		t.Errorf("expected SoundFile %q, got %q", "kfm.snd", info.SoundFile)
	}
	if info.CommandFile != "kfm.cmd" {
		t.Errorf("expected CommandFile %q, got %q", "kfm.cmd", info.CommandFile)
	}
	if info.ConstantsFile != "kfm.cns" {
		t.Errorf("expected ConstantsFile %q, got %q", "kfm.cns", info.ConstantsFile)
	}

	wantStateFiles := []string{"kfm.st", "kfm_extra1.st", "kfm_extra2.st"}
	if len(info.StateFiles) != len(wantStateFiles) {
		t.Fatalf("expected %d StateFiles, got %d: %v", len(wantStateFiles), len(info.StateFiles), info.StateFiles)
	}
	for i, want := range wantStateFiles {
		if info.StateFiles[i] != want {
			t.Errorf("StateFiles[%d]: expected %q, got %q (file-appearance order expected)", i, want, info.StateFiles[i])
		}
	}

	// pal1/pal2/pal3 appear out of order in the source ("pal2, pal1, pal3");
	// CharacterInfo.Palettes is documented as being in palette number order.
	wantPalettes := []string{"kfm1.act", "kfm2.act", "kfm3.act"}
	if len(info.Palettes) != len(wantPalettes) {
		t.Fatalf("expected %d Palettes, got %d: %v", len(wantPalettes), len(info.Palettes), info.Palettes)
	}
	for i, want := range wantPalettes {
		if info.Palettes[i] != want {
			t.Errorf("Palettes[%d]: expected %q, got %q (palette number order expected)", i, want, info.Palettes[i])
		}
	}
}

func TestParse_UnrecognizedSection_IsSkippedWithoutAbortingKnownSections(t *testing.T) {
	src := `[Info]
name = "Kung Fu Man"

[Arcade]
1.storyboard = intro.def
easy.difficulty = 1,2

[Files]
sprite = kfm.sff
`

	info, err := Parse(strings.NewReader(src))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if info.Name != "Kung Fu Man" {
		t.Errorf("expected Name %q, got %q", "Kung Fu Man", info.Name)
	}
	if info.SpriteFile != "kfm.sff" {
		t.Errorf("expected SpriteFile %q parsed from the section after the unrecognized one, got %q", "kfm.sff", info.SpriteFile)
	}
}

func TestParse_CaseInsensitiveSectionsAndKeys_UnquotedAndQuotedValues(t *testing.T) {
	src := `[INFO]
NAME = Unquoted Name
Author = "Quoted Author"

[FILES]
Sprite = kfm.sff
`

	info, err := Parse(strings.NewReader(src))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if info.Name != "Unquoted Name" {
		t.Errorf("expected Name %q, got %q", "Unquoted Name", info.Name)
	}
	if info.Author != "Quoted Author" {
		t.Errorf("expected Author %q, got %q", "Quoted Author", info.Author)
	}
	if info.SpriteFile != "kfm.sff" {
		t.Errorf("expected SpriteFile %q, got %q", "kfm.sff", info.SpriteFile)
	}
}

func TestParse_CommentsAndBlankLines_AreIgnored(t *testing.T) {
	src := `; this is a full character definition
[Info] ; identifying information
name = "Kung Fu Man" ; display name

[Files]

sprite = kfm.sff ; sprite sheet
`

	info, err := Parse(strings.NewReader(src))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if info.Name != "Kung Fu Man" {
		t.Errorf("expected Name %q, got %q", "Kung Fu Man", info.Name)
	}
	if info.SpriteFile != "kfm.sff" {
		t.Errorf("expected SpriteFile %q, got %q", "kfm.sff", info.SpriteFile)
	}
}

func TestParse_EmptyInput_ReturnsZeroValueCharacterInfoWithoutError(t *testing.T) {
	info, err := Parse(strings.NewReader(""))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if info.Name != "" || info.Author != "" || info.SpriteFile != "" || info.AnimationFile != "" ||
		info.SoundFile != "" || info.CommandFile != "" || info.ConstantsFile != "" {
		t.Errorf("expected all string fields empty, got %+v", info)
	}
	if len(info.StateFiles) != 0 || len(info.Palettes) != 0 {
		t.Errorf("expected no StateFiles/Palettes, got %+v", info)
	}
}

// A non-header content line inside a recognized section that has no "="
// (and thus isn't a valid key=value pair) used to be a hard error. A corpus
// scan (item 044) found this in 4 of 717 real characters: a decorative
// separator line or a truncated leftover key, both of which real MUGEN/
// Ikemen engines tolerate the same way Parse already tolerates an
// unrecognized key. Parse now ignores it instead, and keeps reading the
// rest of the section normally — mirroring cns.Parse's identical item 043
// fix.
func TestParse_NonKeyValueLineInsideSection_IsIgnoredAndParsingContinues(t *testing.T) {
	src := `[Info]
name = "Kung Fu Man"
author World
displayname = "Kung Fu Man"
`

	info, err := Parse(strings.NewReader(src))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if info.Name != "Kung Fu Man" {
		t.Errorf("expected Name %q, got %q", "Kung Fu Man", info.Name)
	}
}

// The real-world case backlog item 044 was filed from: a real character file
// (Disgaea's "Etna", surfaced via a 717-file corpus scan) has a bare
// "------------------------------------------------" separator line (no "=")
// right under [Files], and the whole file failed to load because of it.
func TestParse_BareSeparatorLineInsideFilesSection_IsIgnored(t *testing.T) {
	src := `[Files]
Cmd = etna.cmd
Cns = etna.cns
------------------------------------------------
St0 = assist.cns
`

	info, err := Parse(strings.NewReader(src))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if info.CommandFile != "etna.cmd" {
		t.Errorf("expected CommandFile %q, got %q", "etna.cmd", info.CommandFile)
	}
	if info.ConstantsFile != "etna.cns" {
		t.Errorf("expected ConstantsFile %q, got %q", "etna.cns", info.ConstantsFile)
	}
	if len(info.StateFiles) != 1 || info.StateFiles[0] != "assist.cns" {
		t.Errorf("expected StateFiles [%q], got %v — the line after the ignored one was not parsed", "assist.cns", info.StateFiles)
	}
}

// The second real-world case backlog item 044 was filed from: a real
// character file ("King of Fighters"/K (XIII)) has a bare, truncated
// "MugenVersion" key (no "=") under [Info], the same pattern also seen in
// Samurai Shodown's "Suija".
func TestParse_BareTruncatedKeyLineInsideInfoSection_IsIgnored(t *testing.T) {
	src := `[Info]
Name = "K"
MugenVersion
Author = "TightRiam"
`

	info, err := Parse(strings.NewReader(src))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if info.Name != "K" {
		t.Errorf("expected Name %q, got %q", "K", info.Name)
	}
	if info.Author != "TightRiam" {
		t.Errorf("expected Author %q, got %q — the line after the ignored one was not parsed", "TightRiam", info.Author)
	}
}

func TestParse_MalformedSectionHeader_ReturnsErrorNamingTheLine(t *testing.T) {
	src := `[Info
name = "Kung Fu Man"
`

	_, err := Parse(strings.NewReader(src))
	if err == nil {
		t.Fatal("expected an error for the malformed section header, got nil")
	}
	if !strings.Contains(err.Error(), "line 1") {
		t.Errorf("expected error to identify line 1, got: %v", err)
	}
}

func TestParse_UnrecognizedKeyInKnownSection_IsIgnoredWithoutError(t *testing.T) {
	src := `[Info]
name = "Kung Fu Man"
displayname = "Kung Fu Man"

[Files]
sprite = kfm.sff
stcommon = common1.cns
`

	info, err := Parse(strings.NewReader(src))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if info.Name != "Kung Fu Man" {
		t.Errorf("expected Name %q, got %q", "Kung Fu Man", info.Name)
	}
	if info.SpriteFile != "kfm.sff" {
		t.Errorf("expected SpriteFile %q, got %q", "kfm.sff", info.SpriteFile)
	}
	if len(info.StateFiles) != 0 {
		t.Errorf("expected stcommon to be ignored (not an 'st'/'stN' key), got StateFiles %v", info.StateFiles)
	}
}

func TestParse_ReaderError_ReturnsWrappedError(t *testing.T) {
	_, err := Parse(&failingReader{})
	if err == nil {
		t.Fatal("expected an error from a failing reader, got nil")
	}
	var target *failingReaderError
	if !errors.As(err, &target) {
		t.Errorf("expected wrapped failingReaderError, got: %v", err)
	}
}

// failingReaderError is a sentinel error type used to verify Parse wraps
// (rather than discards) the underlying reader's error.
type failingReaderError struct{}

func (e *failingReaderError) Error() string { return "simulated read failure" }

// failingReader always fails on Read.
type failingReader struct{}

func (r *failingReader) Read(p []byte) (int, error) {
	return 0, &failingReaderError{}
}

func TestParse_StcommonKey_PopulatesStateCommonFileCaseInsensitively(t *testing.T) {
	info, err := Parse(strings.NewReader("[Files]\nStCommon = common1.cns\nst = a.zss\n"))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if info.StateCommonFile != "common1.cns" {
		t.Errorf("StateCommonFile = %q, want %q", info.StateCommonFile, "common1.cns")
	}
	if len(info.StateFiles) != 1 || info.StateFiles[0] != "a.zss" {
		t.Errorf("StateFiles = %v, want [a.zss] (stcommon must not leak into StateFiles)", info.StateFiles)
	}
}

func TestParse_StateFilesInShuffledOrder_SortedStFirstThenByNumber(t *testing.T) {
	src := "[Files]\nst10 = ten\nst2 = two\nst = zero\nst1 = one\n"
	info, err := Parse(strings.NewReader(src))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	want := []string{"zero", "one", "two", "ten"}
	if strings.Join(info.StateFiles, ",") != strings.Join(want, ",") {
		t.Errorf("StateFiles = %v, want %v", info.StateFiles, want)
	}
}

// Ikemen GO keeps the first value of a duplicated [Files] key
// (src/common.go:1085-1088 at commit 54d4148a), so the second "st1" is
// ignored.
func TestParse_DuplicateStateKey_OnlyFirstValueCounts(t *testing.T) {
	info, err := Parse(strings.NewReader("[Files]\nst1 = first\nst = zero\nST1 = second\nst2 = two\n"))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	want := "zero,first,two"
	if got := strings.Join(info.StateFiles, ","); got != want {
		t.Errorf("StateFiles = %q, want %q", got, want)
	}
}

// "st" is state file number 0 (src/compiler.go:8595-8601): on a tie with
// "st0" the .def order decides.
func TestParse_StAndSt0Tie_KeepFileOrder(t *testing.T) {
	info, err := Parse(strings.NewReader("[Files]\nst0 = a\nst = b\nst1 = c\n"))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	want := "a,b,c"
	if got := strings.Join(info.StateFiles, ","); got != want {
		t.Errorf("StateFiles = %q, want %q", got, want)
	}
}

// Key names, index meaning and ordering follow Ikemen GO's loadMovelists
// (src/char.go:3425-3452 at commit 54d4148a): "movelist" and "movelist0" are
// index 0, "movelistN" is index N, a negative index or an empty value is
// ignored.
func TestParse_MovelistKeys_ExposeEachDeclaredKeyWithItsIndex(t *testing.T) {
	src := `[Files]
movelist = cmd.txt
MoveList1 = fr.txt
movelist12 = "it.txt"  ; trailing comment
`
	info, err := Parse(strings.NewReader(src))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	want := []MovelistRef{
		{Key: "movelist", Index: 0, File: "cmd.txt"},
		{Key: "MoveList1", Index: 1, File: "fr.txt"},
		{Key: "movelist12", Index: 12, File: "it.txt"},
	}
	if !reflect.DeepEqual(info.Movelists, want) {
		t.Fatalf("Movelists:\n got %#v\nwant %#v", info.Movelists, want)
	}
}

func TestParse_MovelistAndMovelist0_BothKept_MovelistFirst(t *testing.T) {
	src := "[Files]\nmovelist0 = b.txt\nmovelist = a.txt\n"
	info, err := Parse(strings.NewReader(src))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	want := []MovelistRef{
		{Key: "movelist", Index: 0, File: "a.txt"},
		{Key: "movelist0", Index: 0, File: "b.txt"},
	}
	if !reflect.DeepEqual(info.Movelists, want) {
		t.Fatalf("Movelists:\n got %#v\nwant %#v", info.Movelists, want)
	}
}

func TestParse_MovelistKeys_IgnoredWhenEmptyNegativeOrNotAnIndex(t *testing.T) {
	src := "[Files]\nmovelist =\nmovelist-1 = neg.txt\nmovelistfr = fr.txt\nmovelist2 = ok.txt\n"
	info, err := Parse(strings.NewReader(src))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	want := []MovelistRef{{Key: "movelist2", Index: 2, File: "ok.txt"}}
	if !reflect.DeepEqual(info.Movelists, want) {
		t.Fatalf("Movelists:\n got %#v\nwant %#v", info.Movelists, want)
	}
}

func TestParse_MovelistKey_OutsideFilesSection_Ignored(t *testing.T) {
	info, err := Parse(strings.NewReader("[Info]\nmovelist = a.txt\n"))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(info.Movelists) != 0 {
		t.Fatalf("expected no Movelists, got %#v", info.Movelists)
	}
}

// Ikemen GO's IniSection keeps the first value of any duplicated key
// (src/common.go:1079-1088, commit 54d4148a), for [Info] and [Files] alike.
func TestParse_DuplicatedScalarKeys_FirstValueWins(t *testing.T) {
	src := "[Info]\nname = \"A\"\nName = \"B\"\nauthor = x\nauthor = y\nmugenversion = 1\nmugenversion = 2\nikemenversion = 0.1\nikemenversion = 0.2\n" +
		"[Files]\nstcommon = c1\nstcommon = c2\ncmd = m1\ncmd = m2\ncns = n1\ncns = n2\nsprite = s1\nsprite = s2\nanim = a1\nanim = a2\nsound = d1\nsound = d2\npal1 = p1\npal1 = p2\n"
	info, err := Parse(strings.NewReader(src))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	got := strings.Join([]string{info.Name, info.Author, info.MugenVersion, info.IkemenVersion, info.StateCommonFile, info.CommandFile, info.ConstantsFile, info.SpriteFile, info.AnimationFile, info.SoundFile, strings.Join(info.Palettes, "+")}, ",")
	if got != "A,x,1,0.1,c1,m1,n1,s1,a1,d1,p1" {
		t.Errorf("got %q", got)
	}
}

// Ikemen GO reads only the first [Info] and the first [Files] section
// (compiler.go:8580-8593, char.go:4273-4277).
func TestParse_SecondFilesSection_IsIgnored(t *testing.T) {
	info, err := Parse(strings.NewReader("[Files]\nst = a.cns\nsprite = a.sff\n[Files]\nst1 = b.cns\nsprite = b.sff\npal1 = p.act\n"))
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(info.StateFiles, []string{"a.cns"}) {
		t.Errorf("StateFiles = %v, want [a.cns]", info.StateFiles)
	}
	if info.SpriteFile != "a.sff" || len(info.Palettes) != 0 {
		t.Errorf("SpriteFile = %q, Palettes = %v, want a.sff and none", info.SpriteFile, info.Palettes)
	}
}

func TestParse_SecondInfoSection_IsIgnored(t *testing.T) {
	info, err := Parse(strings.NewReader("[Info]\nname = A\n[Files]\nst = a.cns\n[Info]\nname = B\nikemenversion = 1.0\n"))
	if err != nil {
		t.Fatal(err)
	}
	if info.IkemenVersion != "" || info.Name != "A" {
		t.Errorf("Name = %q, IkemenVersion = %q, want A and empty", info.Name, info.IkemenVersion)
	}
}

// The [Arcade] storyboard keys are read like Ikemen GO's getText
// (src/system.go:5642-5652, src/common.go:1305-1316 at commit 54d4148a): the
// first [Arcade] section only, surrounding double quotes removed, a ';'
// comment cut, the key matched case-insensitively.
func TestParse_ArcadeSection_ExposesStoryboardsWithoutQuotes(t *testing.T) {
	src := `[Arcade]
Intro.Storyboard = "intro.def" ; played first
ending.storyboard = end/ending.def
`
	info, err := Parse(strings.NewReader(src))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if info.IntroStoryboard != "intro.def" {
		t.Errorf("IntroStoryboard = %q, want %q", info.IntroStoryboard, "intro.def")
	}
	if info.EndingStoryboard != "end/ending.def" {
		t.Errorf("EndingStoryboard = %q, want %q", info.EndingStoryboard, "end/ending.def")
	}
}

func TestParse_SecondArcadeSection_IsIgnored(t *testing.T) {
	src := "[Arcade]\nintro.storyboard = first.def\n[Arcade]\nintro.storyboard = second.def\nending.storyboard = second_end.def\n"
	info, err := Parse(strings.NewReader(src))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if info.IntroStoryboard != "first.def" || info.EndingStoryboard != "" {
		t.Errorf("got intro %q ending %q, want first.def and empty", info.IntroStoryboard, info.EndingStoryboard)
	}
}

func TestParse_DuplicateArcadeKey_FirstWins(t *testing.T) {
	src := "[Arcade]\nintro.storyboard = a.def\nintro.storyboard = b.def\n"
	info, err := Parse(strings.NewReader(src))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if info.IntroStoryboard != "a.def" {
		t.Errorf("IntroStoryboard = %q, want a.def", info.IntroStoryboard)
	}
}

func TestParse_EmptyArcadeStoryboard_DeclaresNone(t *testing.T) {
	info, err := Parse(strings.NewReader("[Arcade]\nintro.storyboard =\nending.storyboard = \"\"\n"))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if info.IntroStoryboard != "" || info.EndingStoryboard != "" {
		t.Errorf("got intro %q ending %q, want both empty", info.IntroStoryboard, info.EndingStoryboard)
	}
}
