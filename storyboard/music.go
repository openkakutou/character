package storyboard

import "strings"

// parseMusic reads the music candidates of a scene from its keys, as
// Ikemen GO's parseMusicSection does for the prefix "" the storyboard plays
// (src/iniutils.go:2947-3110, splitMusicKey 2913, src/storyboard.go:973).
// Candidate i takes the i-th element of every list; an element missing or
// blank keeps the default of newBgMusic (src/music.go:142). Numbers are
// read leniently, their leading digits only.
func parseMusic(keys []keyValue) []Track {
	var files []string
	loops, volumes := newMusicList(), newMusicList()
	loopStarts, loopEnds, startPositions := newMusicList(), newMusicList(), newMusicList()
	loopCounts := newMusicList()
	var freqMuls musicFloats

	for _, kv := range keys {
		property := unprefixedMusicProperty(strings.TrimSpace(kv.name))
		values := splitTrimmed(stripComment(kv.value))
		switch property {
		case "bgm", "bgmusic":
			files = append(files, values...)
		case "bgm.loop", "bgmloop":
			loops.add(values)
		case "bgm.volume", "bgmvolume":
			volumes.add(values)
		case "bgm.loopstart", "bgmloopstart":
			loopStarts.add(values)
		case "bgm.loopend", "bgmloopend":
			loopEnds.add(values)
		case "bgm.startposition", "bgmstartposition":
			startPositions.add(values)
		case "bgm.freqmul", "bgmfreqmul":
			freqMuls.add(values)
		case "bgm.loopcount", "bgmloopcount":
			loopCounts.add(values)
		}
	}

	count := max(len(files), len(loops.items), len(volumes.items), len(loopStarts.items),
		len(loopEnds.items), len(startPositions.items), len(freqMuls.items), len(loopCounts.items))
	tracks := make([]Track, 0, count)
	for i := 0; i < count; i++ {
		track := Track{Loop: 1, Volume: 100, FreqMul: 1, LoopCount: -1}
		if i < len(files) {
			track.File = files[i]
		}
		loops.set(&track.Loop, i)
		volumes.set(&track.Volume, i)
		loopStarts.set(&track.LoopStart, i)
		loopEnds.set(&track.LoopEnd, i)
		startPositions.set(&track.StartPosition, i)
		freqMuls.set(&track.FreqMul, i)
		loopCounts.set(&track.LoopCount, i)
		tracks = append(tracks, track)
	}
	return tracks
}

// unprefixedMusicProperty returns the property of a key that has no prefix
// ("bgm", "bgm.loop", "bgmloop", ...), lowercase, and "" for a key with a
// prefix such as "title.bgm" (splitMusicKey).
func unprefixedMusicProperty(key string) string {
	lower := strings.ToLower(key)
	switch {
	case lower == "":
		return ""
	case strings.HasPrefix(lower, "bgm."), strings.HasPrefix(lower, "bgmusic."), strings.HasPrefix(lower, "music."):
		return lower
	case strings.Contains(lower, "."):
		return ""
	}
	return lower
}

func stripComment(s string) string {
	before, _, _ := strings.Cut(s, ";")
	return strings.TrimSpace(before)
}

func splitTrimmed(s string) []string {
	values := strings.Split(s, ",")
	for i := range values {
		values[i] = strings.TrimSpace(values[i])
	}
	return values
}

// musicInts is a list of optional integers: a blank element is unset.
type musicInts struct {
	items []*int
}

func newMusicList() *musicInts { return &musicInts{} }

func (l *musicInts) add(values []string) {
	for _, value := range values {
		l.items = append(l.items, optionalInt(value))
	}
}

func optionalInt(value string) *int {
	if value == "" {
		return nil
	}
	n := lenientInt(value)
	return &n
}

func (l *musicInts) set(dst *int, i int) {
	if i < len(l.items) && l.items[i] != nil {
		*dst = *l.items[i]
	}
}

// musicFloats is musicInts for decimal numbers.
type musicFloats struct {
	items []*float32
}

func (l *musicFloats) add(values []string) {
	for _, value := range values {
		if value == "" {
			l.items = append(l.items, nil)
			continue
		}
		n := lenientFloat(value)
		l.items = append(l.items, &n)
	}
}

func (l *musicFloats) set(dst *float32, i int) {
	if i < len(l.items) && l.items[i] != nil {
		*dst = *l.items[i]
	}
}
