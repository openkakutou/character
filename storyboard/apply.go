package storyboard

import (
	"regexp"
	"sort"
	"strings"
)

var (
	layerKeyPattern = regexp.MustCompile(`^layer_?([0-9]+)$`)
	soundKeyPattern = regexp.MustCompile(`^sound_?([0-9]+)$`)
	fontKeyPattern  = regexp.MustCompile(`^font([0-9]+)(\.height)?$`)
)

// parseState is what the sections read so far have set, starting from the
// defaults (struct "default" tags, src/storyboard.go:18-90 and
// src/motif.go:39-108, overlaid by src/resources/defaultStoryboard.ini).
type parseState struct {
	info     Info
	sceneDef SceneDef
	fontByID map[string]*Font
	scenes   map[string]*sceneBuilder
}

func newParseState() *parseState {
	return &parseState{
		info: Info{Localcoord: [2]int{320, 240}},
		sceneDef: SceneDef{
			SkipKeys:   []string{"s"},
			CancelKeys: []string{"a", "b", "c", "x", "y", "z", "m"},
			StopMusic:  true,
		},
		fontByID: map[string]*Font{},
		scenes:   map[string]*sceneBuilder{},
	}
}

// apply sets the keys of one group of sections, in order. The carry-over of
// scene keys restarts with each group (src/storyboard.go:451-453 and 505-512).
func (s *parseState) apply(sections []section) {
	carried := map[string]string{}
	for _, sec := range sections {
		keys := sectionKeys(sec.keys)
		lower := strings.ToLower(sec.logical)
		switch {
		case lower == "info":
			for _, kv := range keys {
				s.assignInfo(normalizeKey(kv.name), kv.value)
			}
		case lower == "scenedef":
			for _, kv := range keys {
				s.assignSceneDef(normalizeKey(kv.name), kv.value)
			}
		default:
			s.applyScene(sceneKey(sec.logical), withCarriedKeys(keys, carried))
		}
	}
}

// normalizeKey is the key as Ikemen GO matches it: lowercase, spaces as
// underscores (src/storyboard.go:494).
func normalizeKey(name string) string {
	return strings.ToLower(strings.ReplaceAll(name, " ", "_"))
}

// withCarriedKeys records the carried keys the section sets and adds the
// ones it lacks, from the previous scenes (src/storyboard.go:459-486). A
// carried value that is empty is not added.
func withCarriedKeys(keys []keyValue, carried map[string]string) []keyValue {
	present := map[string]bool{}
	for _, kv := range keys {
		lower := strings.ToLower(kv.name)
		if isCarriedKey(lower) {
			carried[lower] = kv.value
			present[lower] = true
		}
	}
	for _, name := range carriedKeys {
		if !present[name] && carried[name] != "" {
			keys = append(keys, keyValue{name: name, value: carried[name]})
		}
	}
	return keys
}

func isCarriedKey(lower string) bool {
	for _, name := range carriedKeys {
		if name == lower {
			return true
		}
	}
	return false
}

func (s *parseState) assignInfo(key, raw string) {
	switch key {
	case "name":
		setString(&s.info.Name, raw)
	case "author":
		setString(&s.info.Author, raw)
	case "versiondate":
		setString(&s.info.VersionDate, raw)
	case "mugenversion":
		setString(&s.info.MugenVersion, raw)
	case "ikemenversion":
		setString(&s.info.IkemenVersion, raw)
	case "localcoord":
		setIntArray(s.info.Localcoord[:], raw, []int{320, 240})
	}
}

func (s *parseState) assignSceneDef(key, raw string) {
	def := &s.sceneDef
	switch key {
	case "spr":
		setString(&def.SpriteFile, raw)
	case "snd":
		setString(&def.SoundFile, raw)
	case "model":
		setString(&def.Model, raw)
	case "startscene":
		setInt(&def.StartScene, raw)
	case "key.skip":
		setList(&def.SkipKeys, raw)
	case "key.cancel":
		setList(&def.CancelKeys, raw)
	case "stopmusic":
		setBool(&def.StopMusic, raw)
	case "disablecancel":
		setBool(&def.DisableCancel, raw)
	case "waitforloading":
		setBool(&def.WaitForLoading, raw)
	default:
		s.assignFont(key, raw)
	}
}

func (s *parseState) assignFont(key, raw string) {
	match := fontKeyPattern.FindStringSubmatch(key)
	if match == nil {
		return
	}
	id := "font" + match[1]
	font, ok := s.fontByID[id]
	if !ok {
		font = &Font{Number: lenientInt(match[1]), Height: -1}
		s.fontByID[id] = font
	}
	if match[2] == "" {
		setString(&font.File, raw)
		return
	}
	setIntOr(&font.Height, raw, -1)
}

// fonts lists the declared fonts by number.
func (s *parseState) fonts() []Font {
	ids := make([]string, 0, len(s.fontByID))
	for id := range s.fontByID {
		ids = append(ids, id)
	}
	sort.Slice(ids, func(i, j int) bool {
		a, b := s.fontByID[ids[i]], s.fontByID[ids[j]]
		if a.Number != b.Number {
			return a.Number < b.Number
		}
		return ids[i] < ids[j]
	})
	fonts := make([]Font, 0, len(ids))
	for _, id := range ids {
		fonts = append(fonts, *s.fontByID[id])
	}
	return fonts
}

// sceneBuilder is a scene being read: its layers and sounds by key.
type sceneBuilder struct {
	scene  Scene
	layers map[string]*Layer
	sounds map[string]*Sound
}

func newSceneBuilder(name string) *sceneBuilder {
	return &sceneBuilder{
		scene: Scene{
			Name:       name,
			FadeIn:     newFade(),
			FadeOut:    newFade(),
			ClearColor: [3]int{-1, 0, 0},
			ClearTrans: "default",
			ClearAlpha: [2]int{255, 0},
		},
		layers: map[string]*Layer{},
		sounds: map[string]*Sound{},
	}
}

func newFade() Fade {
	return Fade{Anim: -1, Sound: [2]int{-1, 0}}
}

func newLayer(key string, number int) *Layer {
	return &Layer{
		Key: key, Number: number,
		Anim: -1, Spr: [2]int{-1, 0}, Facing: 1, Scale: [2]float32{1, 1},
		FocalLength: 2048, LayerNo: 2, Friction: [2]float32{1, 1},
		Font:      defaultFont,
		PalFx:     PalFx{Time: -1, Color: 256, Mul: [3]int{256, 256, 256}},
		TextDelay: 2, TextWrap: "w",
	}
}

func newSound(key string, number int) *Sound {
	return &Sound{Key: key, Number: number, Value: [2]int{-1, 0}, VolumeScale: 100}
}

var defaultFont = [8]int{-1, 0, 0, 255, 255, 255, 255, -1}

// finish returns the scene with its layers and sounds ordered by number,
// then by key.
func (b *sceneBuilder) finish() Scene {
	scene := b.scene
	scene.Layers = make([]Layer, 0, len(b.layers))
	for _, layer := range b.layers {
		scene.Layers = append(scene.Layers, *layer)
	}
	sort.Slice(scene.Layers, func(i, j int) bool {
		a, c := scene.Layers[i], scene.Layers[j]
		if a.Number != c.Number {
			return a.Number < c.Number
		}
		return a.Key < c.Key
	})
	scene.Sounds = make([]Sound, 0, len(b.sounds))
	for _, sound := range b.sounds {
		scene.Sounds = append(scene.Sounds, *sound)
	}
	sort.Slice(scene.Sounds, func(i, j int) bool {
		a, c := scene.Sounds[i], scene.Sounds[j]
		if a.Number != c.Number {
			return a.Number < c.Number
		}
		return a.Key < c.Key
	})
	return scene
}

// applyScene sets the keys of a [Scene ...] section. A scene exists as soon
// as one key is assigned to it, a key Ikemen GO does not know included.
func (s *parseState) applyScene(name string, keys []keyValue) {
	if len(keys) == 0 {
		return
	}
	builder, ok := s.scenes[name]
	if !ok {
		builder = newSceneBuilder(name)
		s.scenes[name] = builder
	}
	for _, kv := range keys {
		builder.assign(normalizeKey(kv.name), kv.value)
	}
}

func (b *sceneBuilder) assign(key, raw string) {
	scene := &b.scene
	switch key {
	case "end.time":
		setInt(&scene.EndTime, raw)
	case "clearcolor":
		setIntArray(scene.ClearColor[:], raw, []int{-1, 0, 0})
	case "cleartrans":
		setString(&scene.ClearTrans, raw)
	case "clearalpha":
		setIntArray(scene.ClearAlpha[:], raw, []int{255, 0})
	case "clearlayerno":
		setIntOr(&scene.ClearLayerNo, raw, 0)
	case "layerall.pos":
		setFloatArray(scene.LayerAllPos[:], raw, nil)
	case "bg.name":
		setString(&scene.BackgroundName, raw)
	case "jump":
		b.assignJump(raw)
	default:
		b.assignGroup(key, raw)
	}
}

// assignJump allocates Jump even when the value does not parse, as the
// pointer field of Ikemen GO is allocated before its value is read.
func (b *sceneBuilder) assignJump(raw string) {
	if b.scene.Jump == nil {
		b.scene.Jump = new(int)
	}
	setInt(b.scene.Jump, raw)
}

// assignGroup sets a key of the form "group.property": fadein, fadeout,
// layerN or soundN.
func (b *sceneBuilder) assignGroup(key, raw string) {
	group, property, found := strings.Cut(key, ".")
	if !found {
		return
	}
	switch group {
	case "fadein":
		assignFade(&b.scene.FadeIn, property, raw)
		return
	case "fadeout":
		assignFade(&b.scene.FadeOut, property, raw)
		return
	}
	if match := layerKeyPattern.FindStringSubmatch(group); match != nil {
		assignLayer(b.layer(group, match[1]), property, raw)
		return
	}
	if match := soundKeyPattern.FindStringSubmatch(group); match != nil {
		assignSound(b.sound(group, match[1]), property, raw)
	}
}

func (b *sceneBuilder) layer(key, digits string) *Layer {
	layer, ok := b.layers[key]
	if !ok {
		layer = newLayer(key, lenientInt(digits))
		b.layers[key] = layer
	}
	return layer
}

func (b *sceneBuilder) sound(key, digits string) *Sound {
	sound, ok := b.sounds[key]
	if !ok {
		sound = newSound(key, lenientInt(digits))
		b.sounds[key] = sound
	}
	return sound
}

func assignFade(fade *Fade, property, raw string) {
	switch property {
	case "time":
		setInt(&fade.Time, raw)
	case "col":
		setIntArray(fade.Color[:], raw, nil)
	case "anim":
		setIntOr(&fade.Anim, raw, -1)
	case "localcoord":
		setIntArray(fade.Localcoord[:], raw, nil)
	case "snd":
		setIntArray(fade.Sound[:], raw, []int{-1, 0})
	}
}

func assignSound(sound *Sound, property, raw string) {
	switch property {
	case "value":
		setIntArray(sound.Value[:], raw, []int{-1, 0})
	case "starttime":
		setInt(&sound.StartTime, raw)
	case "volumescale":
		setIntOr(&sound.VolumeScale, raw, 100)
	case "pan":
		setFloat(&sound.Pan, raw)
	case "loopstart":
		setInt(&sound.LoopStart, raw)
	case "loopend":
		setInt(&sound.LoopEnd, raw)
	case "startposition":
		setInt(&sound.StartPosition, raw)
	}
}

func assignLayer(layer *Layer, property, raw string) {
	if strings.HasPrefix(property, "palfx.") {
		assignPalFx(&layer.PalFx, strings.TrimPrefix(property, "palfx."), raw)
		return
	}
	switch property {
	case "anim":
		setIntOr(&layer.Anim, raw, -1)
	case "spr":
		setIntArray(layer.Spr[:], raw, []int{-1, 0})
	case "offset":
		setFloatArray(layer.Offset[:], raw, nil)
	case "facing":
		setIntOr(&layer.Facing, raw, 1)
	case "scale":
		setFloatArray(layer.Scale[:], raw, []float32{1, 1})
	case "xshear":
		setFloat(&layer.XShear, raw)
	case "angle":
		setFloat(&layer.Angle, raw)
	case "xangle":
		setFloat(&layer.XAngle, raw)
	case "yangle":
		setFloat(&layer.YAngle, raw)
	case "projection":
		setString(&layer.Projection, raw)
	case "focallength":
		setFloatOr(&layer.FocalLength, raw, 2048)
	case "layerno":
		setIntOr(&layer.LayerNo, raw, 2)
	case "window":
		setIntArray(layer.Window[:], raw, nil)
	case "localcoord":
		setIntArray(layer.Localcoord[:], raw, nil)
	case "accel":
		setFloatArray(layer.Accel[:], raw, nil)
	case "velocity":
		setFloatArray(layer.Velocity[:], raw, nil)
	case "friction":
		setFloatArray(layer.Friction[:], raw, []float32{1, 1})
	case "font":
		assignLayerFont(layer, raw)
	case "text":
		setString(&layer.Text, raw)
	case "textspacing":
		setFloatArray(layer.TextSpacing[:], raw, nil)
	case "textdelay":
		setFloatOr(&layer.TextDelay, raw, 2)
	case "textwrap":
		setString(&layer.TextWrap, raw)
	case "textwindow":
		setIntArray(layer.TextWindow[:], raw, nil)
	case "starttime":
		setInt(&layer.StartTime, raw)
	case "endtime":
		setInt(&layer.EndTime, raw)
	}
}

// assignLayerFont sets the "font" array. A first element that is not a
// number is a font file: the index becomes -1 and the path is kept in
// FontFile (src/iniutils.go:3181-3221, 740-752).
func assignLayerFont(layer *Layer, raw string) {
	layer.FontFile = ""
	raw = strings.TrimSpace(raw)
	if raw == "" {
		layer.Font = [8]int{}
		return
	}
	parts := strings.Split(raw, ",")
	first := strings.TrimSpace(parts[0])
	if first != "" && !isInteger(first) {
		layer.FontFile = first
		parts[0] = "-1"
	}
	setArrayParts(layer.Font[:], parts, defaultFont[:], parseInt)
}

func assignPalFx(palFx *PalFx, property, raw string) {
	switch property {
	case "time":
		setIntOr(&palFx.Time, raw, -1)
	case "color":
		setFloatOr(&palFx.Color, raw, 256)
	case "hue":
		setFloat(&palFx.Hue, raw)
	case "add":
		setIntArray(palFx.Add[:], raw, nil)
	case "mul":
		setIntArray(palFx.Mul[:], raw, []int{256, 256, 256})
	case "sinadd":
		setIntArray(palFx.SinAdd[:], raw, nil)
	case "sinmul":
		setIntArray(palFx.SinMul[:], raw, nil)
	case "sincolor":
		setIntArray(palFx.SinColor[:], raw, nil)
	case "sinhue":
		setIntArray(palFx.SinHue[:], raw, nil)
	case "invertall":
		setBool(&palFx.InvertAll, raw)
	case "invertblend":
		setInt(&palFx.InvertBlend, raw)
	}
}
