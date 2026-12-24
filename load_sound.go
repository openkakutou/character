package character

import (
	"bytes"
	"fmt"
	"io"
	"sort"
	"sync"

	"github.com/openkakutou/snd"
)

// sndSignature is the fixed 12-byte signature every MUGEN/Ikemen GO .snd
// file (v1 or v2) starts with, and sndVersionByteOffset is where the byte
// distinguishing the two versions lives — mirrors
// github.com/openkakutou/snd's own (unexported) detection logic. This
// package needs its own version peek, distinct from snd's, because snd only
// exposes a way to decode one already-known (group, sample) entry at a time
// (ParseV1/ParseV2 plus DecodeV1Sound/DecodeV2Sound) — there is no exported
// "decode every entry" function yet, but Load/LoadBytes need every entry a
// character's .snd file declares, not just one picked in advance. This is
// the same "duplicate a small, well-documented file-format detail rather
// than depend on an unexported helper" precedent the sibling sff module
// already established for .sff's own version detection (see sff's
// load.go:detectVersion).
const (
	sndSignature         = "ElecbyteSnd\x00"
	sndVersionByteOffset = 12
	sndVersion2Marker    = 2
	sndHeaderPeekSize    = sndVersionByteOffset + 1
)

// decodeSoundGroups decodes every sound entry declared in a MUGEN/Ikemen GO
// .snd file's data (v1 or v2, auto-detected the same way snd's own decode
// entry point does), grouping the results by Group the same way loadSprites
// groups sff.Sprite values via groupSprites. context names the .snd file (a
// path, or a fixed label for LoadBytes) for descriptive errors.
//
// openExternal resolves a v2 entry's Ikemen GO external-file-reference
// extension (see snd.ExternalAudioOpener); pass nil when there is no way to
// resolve one (e.g. from LoadBytes, which has no filesystem access) — an
// entry that actually needs it then reports a descriptive error rather than
// silently losing data.
func decodeSoundGroups(data []byte, context string, openExternal snd.ExternalAudioOpener) ([]SoundGroup, error) {
	if len(data) < sndHeaderPeekSize {
		return nil, fmt.Errorf("character: sound file %q: too short to be a valid .snd file", context)
	}
	if sig := string(data[0:sndVersionByteOffset]); sig != sndSignature {
		return nil, fmt.Errorf("character: sound file %q: not a .snd file (unexpected signature %q)", context, sig)
	}

	r := bytes.NewReader(data)
	if data[sndVersionByteOffset] == sndVersion2Marker {
		return decodeV2SoundGroups(r, context, openExternal)
	}
	return decodeV1SoundGroups(r, context)
}

// decodeV1SoundGroups parses and decodes every entry in a .snd v1 file.
func decodeV1SoundGroups(r io.ReaderAt, context string) ([]SoundGroup, error) {
	table, err := snd.ParseV1(r)
	if err != nil {
		return nil, fmt.Errorf("character: parsing sound file %q: %w", context, err)
	}

	sounds := make([]Sound, len(table.Sounds))
	for i, e := range table.Sounds {
		decoded, err := snd.DecodeV1Sound(r, table, e.Group, e.Sample)
		if err != nil {
			sounds[i] = undecodableSound(e.Group, e.Sample, context, err)
			continue
		}
		sounds[i] = toSound(e.Group, e.Sample, decoded)
	}
	return groupSounds(sounds), nil
}

// decodeV2SoundGroups parses and decodes every entry in a .snd v2 file,
// resolving an Ikemen GO external-file-reference entry via openExternal
// when one is present.
func decodeV2SoundGroups(r io.ReaderAt, context string, openExternal snd.ExternalAudioOpener) ([]SoundGroup, error) {
	table, err := snd.ParseV2(r)
	if err != nil {
		return nil, fmt.Errorf("character: parsing sound file %q: %w", context, err)
	}

	sounds := make([]Sound, len(table.Sounds))
	for i, e := range table.Sounds {
		decoded, err := snd.DecodeV2Sound(r, table, e.Group, e.Sample, openExternal)
		if err != nil {
			sounds[i] = undecodableSound(e.Group, e.Sample, context, err)
			continue
		}
		sounds[i] = toSound(e.Group, e.Sample, decoded)
	}
	return groupSounds(sounds), nil
}

// undecodableSound represents one entry that failed to decode: it keeps its
// (Group, Sample) key, carries no PCM, and names the failure in Error, so one
// corrupt entry never hides the rest of the file.
func undecodableSound(group, sample int, context string, err error) Sound {
	return Sound{
		Group:  group,
		Sample: sample,
		Error:  fmt.Sprintf("character: decoding sound file %q: group %d, sample %d: %v", context, group, sample, err),
	}
}

// toSound converts one decoded snd entry to this package's own read-path
// Sound type.
func toSound(group, sample int, decoded *snd.DecodedSound) Sound {
	return Sound{
		Group:         group,
		Sample:        sample,
		SampleRate:    decoded.SampleRate,
		Channels:      decoded.Channels,
		BitsPerSample: decoded.BitsPerSample,
		PCM:           decoded.PCM,
	}
}

// groupSounds buckets sounds by Group into SoundGroup values, preserving
// each sound's relative order within its group, and returns the groups
// sorted by ascending group index — mirrors sff's own groupSprites.
func groupSounds(sounds []Sound) []SoundGroup {
	var order []int
	byGroup := make(map[int][]Sound)
	for _, s := range sounds {
		if _, ok := byGroup[s.Group]; !ok {
			order = append(order, s.Group)
		}
		byGroup[s.Group] = append(byGroup[s.Group], s)
	}

	sort.Ints(order)
	groups := make([]SoundGroup, len(order))
	for i, g := range order {
		groups[i] = SoundGroup{Index: g, Sounds: byGroup[g]}
	}
	return groups
}

// lazySounds holds a .snd file's bytes and index, to decode one sound when it
// is first asked for (Character.Sound).
type lazySounds struct {
	data         []byte
	context      string
	v2           bool
	v1Table      *snd.V1SoundTable
	v2Table      *snd.V2SoundTable
	openExternal snd.ExternalAudioOpener

	mu      sync.Mutex
	decoded map[[2]int]Sound
}

// indexSoundGroups reads only the index of a .snd file (v1 or v2): the groups
// it returns list every (Group, Sample) with no PCM, and the lazySounds
// decodes a sound when asked. The failures decodeSoundGroups reports for the
// whole file (too short, not a .snd, an index that does not parse) are
// reported here, at load; a sound's own decoding failure is reported by Sound.
func indexSoundGroups(data []byte, context string, openExternal snd.ExternalAudioOpener) ([]SoundGroup, *lazySounds, error) {
	if len(data) < sndHeaderPeekSize {
		return nil, nil, fmt.Errorf("character: sound file %q: too short to be a valid .snd file", context)
	}
	if sig := string(data[0:sndVersionByteOffset]); sig != sndSignature {
		return nil, nil, fmt.Errorf("character: sound file %q: not a .snd file (unexpected signature %q)", context, sig)
	}
	lazy := &lazySounds{data: data, context: context, openExternal: openExternal, decoded: map[[2]int]Sound{}}
	r := bytes.NewReader(data)
	var sounds []Sound
	if data[sndVersionByteOffset] == sndVersion2Marker {
		table, err := snd.ParseV2(r)
		if err != nil {
			return nil, nil, fmt.Errorf("character: parsing sound file %q: %w", context, err)
		}
		lazy.v2, lazy.v2Table = true, table
		for _, e := range table.Sounds {
			sounds = append(sounds, Sound{Group: e.Group, Sample: e.Sample})
		}
	} else {
		table, err := snd.ParseV1(r)
		if err != nil {
			return nil, nil, fmt.Errorf("character: parsing sound file %q: %w", context, err)
		}
		lazy.v1Table = table
		for _, e := range table.Sounds {
			sounds = append(sounds, Sound{Group: e.Group, Sample: e.Sample})
		}
	}
	return groupSounds(sounds), lazy, nil
}

// decode decodes the sound (group, sample), once; a failure is the Sound's
// Error, as a whole-file decode would have set it.
func (l *lazySounds) decode(group, sample int) Sound {
	l.mu.Lock()
	defer l.mu.Unlock()
	key := [2]int{group, sample}
	if s, ok := l.decoded[key]; ok {
		return s
	}
	r := bytes.NewReader(l.data)
	var decoded *snd.DecodedSound
	var err error
	if l.v2 {
		decoded, err = snd.DecodeV2Sound(r, l.v2Table, group, sample, l.openExternal)
	} else {
		decoded, err = snd.DecodeV1Sound(r, l.v1Table, group, sample)
	}
	var s Sound
	if err != nil {
		s = undecodableSound(group, sample, l.context, err)
	} else {
		s = toSound(group, sample, decoded)
	}
	l.decoded[key] = s
	return s
}

// Sound returns the sound (group, sample) of the character with its PCM
// decoded, and false when the character has no such sound. For a character
// loaded with LoadFSLazySounds the sound is decoded now, the first time, and
// a failure to decode it is the returned Sound's Error; for any other the
// sound is the one in Sounds.
func (c *Character) Sound(group, sample int) (Sound, bool) {
	for _, g := range c.Sounds {
		if g.Index != group {
			continue
		}
		for _, s := range g.Sounds {
			if s.Sample != sample {
				continue
			}
			if c.lazySounds != nil {
				return c.lazySounds.decode(group, sample), true
			}
			return s, true
		}
	}
	return Sound{}, false
}
