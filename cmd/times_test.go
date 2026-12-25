package cmd

import (
	"strings"
	"testing"
)

// The expected values are Ikemen GO's (compiler.go:8693-8747, Atoi and ReadI32
// common.go:191-225, 1102-1116 @ 54d4148a).
func TestParse_CommandTimesAreReadAsIkemenGO(t *testing.T) {
	for _, c := range []struct {
		name, lines string
		time        int
		zeroTime    bool
		buffer      int
		zeroBuffer  bool
	}{
		{"none written", "", 0, false, 0, false},
		{"text after the zero", "time = 0]\nbuffer.time = 0]\n", 0, true, 0, true},
		{"text after the number", "time = 12f\nbuffer.time = 3command.time = 4\n", 12, false, 3, false},
		{"junk is 0", "time = abc\nbuffer.time = abc\n", 0, true, 0, true},
		{"quotes are junk", "time = \"15\"\nbuffer.time = \"2\"\n", 0, true, 0, true},
		{"clamped", "time = 99999999999\nbuffer.time = -99999999999\n", 2147483647, false, -2147483648, false},
		{"signs", "time = +7\nbuffer.time = -2\n", 7, false, -2, false},
		{"decimals are cut", "time = 1.9\nbuffer.time = 0.5\n", 1, false, 0, true},
		{"empty value", "time =\nbuffer.time = ; none\n", 0, false, 0, false},
		{"empty first part", "time = ,5\nbuffer.time = ,5\n", 0, false, 0, true},
		{"only the first part", "time = 8,5\nbuffer.time = 2,5\n", 8, false, 2, false},
		{"first line wins", "time = 0\ntime = 9\nbuffer.time =\nbuffer.time = 4\n", 0, true, 0, false},
		{"full-width space after the zero", "time = 0　\n", 0, true, 0, false},
	} {
		t.Run(c.name, func(t *testing.T) {
			file, err := Parse(strings.NewReader("[Command]\nname = \"a\"\ncommand = y, x\n" + c.lines))
			if err != nil {
				t.Fatal(err)
			}
			want := Command{Name: "a", Input: "y, x", Time: c.time, ZeroTime: c.zeroTime, BufferTime: c.buffer, ZeroBufferTime: c.zeroBuffer}
			if len(file.Commands) != 1 || file.Commands[0] != want {
				t.Errorf("commands = %+v; want %+v", file.Commands, want)
			}
		})
	}
}

func TestParse_DefaultTimesAreReadAsIkemenGO(t *testing.T) {
	for _, c := range []struct {
		name, lines string
		want        CommandDefaults
	}{
		{"none written", "x = 1\n", CommandDefaults{}},
		{"two lines run together", "command.time = 30command.buffer.time = 1\n", CommandDefaults{Time: 30}},
		{"zero", "command.time = 0]\ncommand.buffer.time = 0\n", CommandDefaults{ZeroTime: true}},
		{"empty", "command.time =\ncommand.buffer.time = 2x\n", CommandDefaults{BufferTime: 2}},
	} {
		t.Run(c.name, func(t *testing.T) {
			file, err := Parse(strings.NewReader("[Defaults]\n" + c.lines))
			if err != nil {
				t.Fatal(err)
			}
			if file.Defaults != c.want {
				t.Errorf("defaults = %+v; want %+v", file.Defaults, c.want)
			}
		})
	}
}

func TestParse_SectionNameEndsAtItsFirstBracket(t *testing.T) {
	file, err := Parse(strings.NewReader("[Defaults] x]\ncommand.time = 9\n[Command] y]\nname = \"a\"\n"))
	if err != nil {
		t.Fatal(err)
	}
	if file.Defaults.Time != 9 || len(file.Commands) != 1 {
		t.Errorf("defaults = %+v, commands = %+v; want time 9 and one command", file.Defaults, file.Commands)
	}
}

const zeroTimes = "[Defaults]\ncommand.time = 0] ; d\n\n[Command]\nname = \"cpu7\"\ncommand = y, x\ntime = 0]\nbuffer.time = 0\nsteptime = 3\n"

func TestSerializeEdited_WrittenZeros_StayAsWritten(t *testing.T) {
	expectEdit(t, zeroTimes, zeroTimes, func(*CommandFile) {})
	expectEdit(t, zeroTimes, strings.Replace(zeroTimes, "y, x", "x, y", 1), func(f *CommandFile) { f.Commands[0].Input = "x, y" })
}

func TestSerializeEdited_ATimeOverAWrittenZero_ReplacesIt(t *testing.T) {
	want := "[Defaults]\ncommand.time = 20 ; d\n\n[Command]\nname = \"cpu7\"\ncommand = y, x\ntime = 5\nbuffer.time = 2\nsteptime = 3\n"
	// An editor that only knows the numbers leaves the Zero fields as they came.
	expectEdit(t, zeroTimes, want, func(f *CommandFile) {
		f.Defaults.Time = 20
		f.Commands[0].Time = 5
		f.Commands[0].BufferTime = 2
	})
}

func TestSerializeEdited_AWrittenZeroTakenBack_DeletesTheLine(t *testing.T) {
	want := "[Defaults]\n\n[Command]\nname = \"cpu7\"\ncommand = y, x\nsteptime = 3\n"
	expectEdit(t, zeroTimes, want, func(f *CommandFile) {
		f.Defaults.ZeroTime = false
		f.Commands[0].ZeroTime = false
		f.Commands[0].ZeroBufferTime = false
	})
}

func TestSerializeEdited_AZeroAskedFor_IsWritten(t *testing.T) {
	src := "[Defaults]\ncommand.time = 15\n\n[Command]\nname = \"a\"\ncommand = a\ntime = 12\n"
	want := "[Defaults]\ncommand.time = 0\n\n[Command]\nname = \"a\"\ncommand = a\ntime = 0\nbuffer.time = 0\n"
	expectEdit(t, src, want, func(f *CommandFile) {
		f.Defaults = CommandDefaults{ZeroTime: true}
		f.Commands[0].Time = 0
		f.Commands[0].ZeroTime = true
		f.Commands[0].ZeroBufferTime = true
	})
}

// "command.time = 0" is a window of its own, not "no default": clearing the
// default takes the line out.
func TestSerializeEdited_DefaultsCleared_DeletesTheLines(t *testing.T) {
	src := "[Defaults]\ncommand.time = 20\ncommand.buffer.time = 3\n\n[Command]\nname = \"a\"\ncommand = a\n"
	want := "[Defaults]\n\n[Command]\nname = \"a\"\ncommand = a\n"
	expectEdit(t, src, want, func(f *CommandFile) { f.Defaults = CommandDefaults{} })
}

func TestSerialize_TimesReadBackAsAsked(t *testing.T) {
	for _, file := range []CommandFile{
		{Defaults: CommandDefaults{BufferTime: 2}, Commands: []Command{{Name: "a", Input: "a"}}},
		{Defaults: CommandDefaults{ZeroTime: true}, Commands: []Command{{Name: "a", Input: "a", ZeroTime: true, ZeroBufferTime: true}}},
		{Defaults: CommandDefaults{Time: 15}, Commands: []Command{{Name: "a", Input: "a", Time: 3, BufferTime: -1}}},
	} {
		var out strings.Builder
		if err := Serialize(&out, file); err != nil {
			t.Fatal(err)
		}
		got, err := Parse(strings.NewReader(out.String()))
		if err != nil {
			t.Fatal(err)
		}
		if got.Defaults != file.Defaults || got.Commands[0] != file.Commands[0] {
			t.Errorf("%q reads %+v; want %+v", out.String(), got, file)
		}
	}
}
