package character

import (
	"encoding/binary"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func lazyFixtureSounds(t *testing.T) (fsysDef string, sndBytes []byte) {
	t.Helper()
	pcm := func(samples ...int16) []byte {
		raw := make([]byte, len(samples)*2)
		for i, s := range samples {
			binary.LittleEndian.PutUint16(raw[i*2:], uint16(s))
		}
		return raw
	}
	sndBytes = buildV1SndFile(t, []sndFixtureEntry{
		{group: 0, sample: 0, payload: buildWAVFixture(t, 1, 44100, 16, pcm(100, -100, 200))},
		{group: 0, sample: 1, payload: buildWAVFixture(t, 1, 22050, 16, pcm(1, 2, 3, 4))},
		{group: 1, sample: 5, payload: []byte("not a wav at all, a broken sound")},
	})
	return writeFixtureCharacterWithSoundFile(t, sndBytes), sndBytes
}

func TestLoadFSLazySounds_ListsTheSoundsWithoutDecodingThem(t *testing.T) {
	defPath, _ := lazyFixtureSounds(t)

	c, err := LoadFSLazySounds(os.DirFS(filepath.Dir(defPath)), filepath.Base(defPath))
	if err != nil {
		t.Fatal(err)
	}

	var listed [][2]int
	for _, g := range c.Sounds {
		for _, s := range g.Sounds {
			listed = append(listed, [2]int{s.Group, s.Sample})
			if len(s.PCM) != 0 || s.Error != "" || s.SampleRate != 0 {
				t.Errorf("sound %d,%d is decoded at load: %+v", s.Group, s.Sample, s)
			}
		}
	}
	if want := [][2]int{{0, 0}, {0, 1}, {1, 5}}; !reflect.DeepEqual(listed, want) {
		t.Errorf("listed %v, want %v", listed, want)
	}
}

func TestSound_DecodesOnFirstUseTheSameAsALoadThatDecodesAtOnce(t *testing.T) {
	defPath, _ := lazyFixtureSounds(t)
	fsys := os.DirFS(filepath.Dir(defPath))
	eager, err := LoadFS(fsys, filepath.Base(defPath))
	if err != nil {
		t.Fatal(err)
	}
	lazy, err := LoadFSLazySounds(fsys, filepath.Base(defPath))
	if err != nil {
		t.Fatal(err)
	}

	for _, g := range eager.Sounds {
		for _, want := range g.Sounds {
			got, found := lazy.Sound(want.Group, want.Sample)
			if !found || !reflect.DeepEqual(got, want) {
				t.Errorf("sound %d,%d: lazy %+v (found %v), eager %+v", want.Group, want.Sample, got, found, want)
			}
			again, _ := lazy.Sound(want.Group, want.Sample)
			if !reflect.DeepEqual(again, got) {
				t.Errorf("sound %d,%d decodes differently the second time", want.Group, want.Sample)
			}
		}
	}
	if _, found := lazy.Sound(9, 9); found {
		t.Error("found a sound the character does not have")
	}
	if got, _ := lazy.Sound(0, 0); !equalInt16Slices(got.PCM, []int16{100, -100, 200}) || got.SampleRate != 44100 {
		t.Errorf("sound 0,0 = %+v", got)
	}
}

// A creator's broken sound is reported where the sound is first asked for,
// not at load: the load only needs the index.
func TestSound_ABrokenSoundShowsItsErrorWhenAskedFor(t *testing.T) {
	defPath, _ := lazyFixtureSounds(t)
	c, err := LoadFSLazySounds(os.DirFS(filepath.Dir(defPath)), filepath.Base(defPath))
	if err != nil {
		t.Fatalf("a broken sound failed the load: %v", err)
	}

	broken, _ := c.Sound(1, 5)

	if !strings.Contains(broken.Error, "group 1, sample 5") || len(broken.PCM) != 0 {
		t.Errorf("sound 1,5 = %+v, want its decoding error", broken)
	}
	if ok, _ := c.Sound(0, 0); ok.Error != "" {
		t.Errorf("a good sound reports %q", ok.Error)
	}
}

func TestLoadFSLazySounds_AFileThatIsNotASoundFileStillFailsTheLoad(t *testing.T) {
	defPath := writeFixtureCharacterWithSoundFile(t, []byte("this is not a snd file, just text of enough length"))

	_, err := LoadFSLazySounds(os.DirFS(filepath.Dir(defPath)), filepath.Base(defPath))

	if err == nil || !strings.Contains(err.Error(), "not a .snd file") {
		t.Errorf("error = %v, want the signature error at load", err)
	}
}

func TestSound_OnACharacterLoadedWithoutLazinessReturnsTheLoadedSound(t *testing.T) {
	defPath, _ := lazyFixtureSounds(t)
	c, err := Load(defPath)
	if err != nil {
		t.Fatal(err)
	}

	got, found := c.Sound(0, 1)

	if !found || !equalInt16Slices(got.PCM, []int16{1, 2, 3, 4}) {
		t.Errorf("Sound(0,1) = %+v, %v", got, found)
	}
}
