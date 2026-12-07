package storyboard

import (
	"reflect"
	"strings"
	"testing"
)

func mustParse(t *testing.T, text string) Storyboard {
	t.Helper()
	sb, err := Parse([]byte(text))
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	return sb
}

func sceneNames(sb Storyboard) []string {
	names := []string{}
	for _, scene := range sb.Scenes {
		names = append(names, scene.Name)
	}
	return names
}

const fullStoryboard = `[Info]
name = "Intro"
author = Someone
versiondate = 2026,01,01
mugenversion = 1.1
ikemenversion = 0.99
localcoord = 640,480

[SceneDef]
spr = intro.sff
snd = "intro.snd"
model = intro.glb
font1 = f1.fnt
font1.height = 12
font2 = f2.fnt
startscene = 1
key.skip = s, d
key.cancel = a
stopmusic = 0
disablecancel = 1
waitforloading = 1

[Scene 1]
end.time = 120
fadein.time = 10
fadein.col = 255,128,0
fadein.anim = 5
fadein.localcoord = 640,480
fadein.snd = 3,4
fadeout.time = 20
clearcolor = 1,2,3
cleartrans = add
clearalpha = 100,50
clearlayerno = 2
layerall.pos = 10.5,20
layer1.anim = 7
layer1.spr = 9000,1
layer1.offset = 1.5,-2
layer1.facing = -1
layer1.starttime = 5
layer1.endtime = 50
layer1.text = "Hello"
layer1.palfx.time = 30
layer1.palfx.add = 1,2,3
sound1.value = 5,1
sound1.starttime = 10
sound1.volumescale = 80
sound1.pan = -30.5
bg.name = BG1
bgm = a.mp3, b.mp3
bgm.loop = 0
bgm.volume = 50, 60
jump = 3

[Begin Action 7]
0,0, 0,0, 4
`

func TestParse_FullStoryboard_ReadsEveryKey(t *testing.T) {
	sb := mustParse(t, fullStoryboard)

	wantInfo := Info{Name: "Intro", Author: "Someone", VersionDate: "2026,01,01", MugenVersion: "1.1", IkemenVersion: "0.99", Localcoord: [2]int{640, 480}}
	if sb.Info != wantInfo {
		t.Errorf("Info = %#v, want %#v", sb.Info, wantInfo)
	}

	def := sb.SceneDef
	if def.SpriteFile != "intro.sff" || def.SoundFile != "intro.snd" || def.Model != "intro.glb" {
		t.Errorf("SceneDef files = %q %q %q", def.SpriteFile, def.SoundFile, def.Model)
	}
	wantFonts := []Font{{Number: 1, File: "f1.fnt", Height: 12}, {Number: 2, File: "f2.fnt", Height: -1}}
	if !reflect.DeepEqual(def.Fonts, wantFonts) {
		t.Errorf("Fonts = %#v, want %#v", def.Fonts, wantFonts)
	}
	if def.StartScene != 1 || def.StopMusic || !def.DisableCancel || !def.WaitForLoading {
		t.Errorf("SceneDef flags = %#v", def)
	}
	if !reflect.DeepEqual(def.SkipKeys, []string{"s", "d"}) || !reflect.DeepEqual(def.CancelKeys, []string{"a"}) {
		t.Errorf("keys = %v %v", def.SkipKeys, def.CancelKeys)
	}

	if len(sb.Scenes) != 1 {
		t.Fatalf("Scenes = %d, want 1", len(sb.Scenes))
	}
	scene := sb.Scenes[0]
	if scene.Name != "scene_1" || scene.EndTime != 120 {
		t.Errorf("scene name/end = %q %d", scene.Name, scene.EndTime)
	}
	wantFadeIn := Fade{Time: 10, Color: [3]int{255, 128, 0}, Anim: 5, Localcoord: [2]int{640, 480}, Sound: [2]int{3, 4}}
	if scene.FadeIn != wantFadeIn {
		t.Errorf("FadeIn = %#v, want %#v", scene.FadeIn, wantFadeIn)
	}
	if scene.FadeOut.Time != 20 {
		t.Errorf("FadeOut.Time = %d", scene.FadeOut.Time)
	}
	if scene.ClearColor != [3]int{1, 2, 3} || scene.ClearTrans != "add" || scene.ClearAlpha != [2]int{100, 50} || scene.ClearLayerNo != 2 {
		t.Errorf("clear = %v %q %v %d", scene.ClearColor, scene.ClearTrans, scene.ClearAlpha, scene.ClearLayerNo)
	}
	if scene.LayerAllPos != [2]float32{10.5, 20} {
		t.Errorf("LayerAllPos = %v", scene.LayerAllPos)
	}

	if len(scene.Layers) != 1 {
		t.Fatalf("Layers = %d, want 1", len(scene.Layers))
	}
	layer := scene.Layers[0]
	if layer.Anim != 7 || layer.Spr != [2]int{9000, 1} || layer.Offset != [2]float32{1.5, -2} || layer.Facing != -1 {
		t.Errorf("layer = %#v", layer)
	}
	if layer.StartTime != 5 || layer.EndTime != 50 || layer.Text != "Hello" {
		t.Errorf("layer timing/text = %d %d %q", layer.StartTime, layer.EndTime, layer.Text)
	}
	if layer.PalFx.Time != 30 || layer.PalFx.Add != [3]int{1, 2, 3} || layer.PalFx.Color != 256 || layer.PalFx.Mul != [3]int{256, 256, 256} {
		t.Errorf("PalFx = %#v", layer.PalFx)
	}

	if len(scene.Sounds) != 1 {
		t.Fatalf("Sounds = %d, want 1", len(scene.Sounds))
	}
	wantSound := Sound{Key: "sound1", Number: 1, Value: [2]int{5, 1}, StartTime: 10, VolumeScale: 80, Pan: -30.5}
	if scene.Sounds[0] != wantSound {
		t.Errorf("Sound = %#v, want %#v", scene.Sounds[0], wantSound)
	}

	if scene.BackgroundName != "BG1" {
		t.Errorf("BackgroundName = %q", scene.BackgroundName)
	}
	if scene.Jump == nil || *scene.Jump != 3 {
		t.Errorf("Jump = %v, want 3", scene.Jump)
	}
	wantMusic := []Track{
		{File: "a.mp3", Loop: 0, Volume: 50, FreqMul: 1, LoopCount: -1},
		{File: "b.mp3", Loop: 1, Volume: 60, FreqMul: 1, LoopCount: -1},
	}
	if !reflect.DeepEqual(scene.Music, wantMusic) {
		t.Errorf("Music = %#v, want %#v", scene.Music, wantMusic)
	}

	if len(sb.Animations) != 1 || sb.Animations[0].Number != 7 {
		t.Errorf("Animations = %#v", sb.Animations)
	}
}

func TestParse_KeysAbsent_UseIkemenDefaults(t *testing.T) {
	sb := mustParse(t, "[Scene 1]\nend.time = 10\nlayer1.anim = 1\nsound1.starttime = 2\n")

	if sb.Info.Localcoord != [2]int{320, 240} {
		t.Errorf("Info.Localcoord = %v", sb.Info.Localcoord)
	}
	def := sb.SceneDef
	if !reflect.DeepEqual(def.SkipKeys, []string{"s"}) || !reflect.DeepEqual(def.CancelKeys, []string{"a", "b", "c", "x", "y", "z", "m"}) {
		t.Errorf("keys = %v %v", def.SkipKeys, def.CancelKeys)
	}
	if !def.StopMusic || def.DisableCancel || def.WaitForLoading || def.StartScene != 0 {
		t.Errorf("SceneDef flags = %#v", def)
	}
	scene := sb.Scenes[0]
	if scene.ClearColor != [3]int{-1, 0, 0} || scene.ClearTrans != "default" || scene.ClearAlpha != [2]int{255, 0} || scene.ClearLayerNo != 0 {
		t.Errorf("clear defaults = %v %q %v %d", scene.ClearColor, scene.ClearTrans, scene.ClearAlpha, scene.ClearLayerNo)
	}
	if scene.FadeIn.Anim != -1 || scene.FadeIn.Sound != [2]int{-1, 0} {
		t.Errorf("FadeIn defaults = %#v", scene.FadeIn)
	}
	layer := scene.Layers[0]
	if layer.Spr != [2]int{-1, 0} || layer.Facing != 1 || layer.Scale != [2]float32{1, 1} || layer.LayerNo != 2 ||
		layer.FocalLength != 2048 || layer.Friction != [2]float32{1, 1} || layer.TextDelay != 2 || layer.TextWrap != "w" ||
		layer.Font != [8]int{-1, 0, 0, 255, 255, 255, 255, -1} || layer.PalFx.Time != -1 {
		t.Errorf("layer defaults = %#v", layer)
	}
	sound := scene.Sounds[0]
	if sound.Value != [2]int{-1, 0} || sound.VolumeScale != 100 {
		t.Errorf("sound defaults = %#v", sound)
	}
	if scene.Jump != nil || len(scene.Music) != 0 {
		t.Errorf("Jump/Music = %v %v", scene.Jump, scene.Music)
	}
}

func TestParse_SceneMissingClearKeys_InheritsPreviousScene(t *testing.T) {
	sb := mustParse(t, `[Scene 1]
clearcolor = 9,8,7
clearalpha = 10,20
clearlayerno = 3
layerall.pos = 4,5
[Scene 2]
end.time = 1
[Scene 3]
clearcolor = 1,1,1
`)
	second := sb.Scenes[1]
	if second.ClearColor != [3]int{9, 8, 7} || second.ClearAlpha != [2]int{10, 20} || second.ClearLayerNo != 3 || second.LayerAllPos != [2]float32{4, 5} {
		t.Errorf("scene 2 did not inherit: %#v", second)
	}
	third := sb.Scenes[2]
	if third.ClearColor != [3]int{1, 1, 1} || third.ClearAlpha != [2]int{10, 20} {
		t.Errorf("scene 3 = %#v", third)
	}
}

func TestParse_DuplicateKey_FirstValueWins(t *testing.T) {
	sb := mustParse(t, "[Scene 1]\nend.time = 5\nend.time = 9\n")
	if sb.Scenes[0].EndTime != 5 {
		t.Errorf("EndTime = %d, want 5", sb.Scenes[0].EndTime)
	}
}

func TestParse_UnparsableNumber_KeepsPreviousValue(t *testing.T) {
	sb := mustParse(t, "[SceneDef]\nstartscene = abc\n[Scene 1]\nlayer1.layerno = 1.5\nlayer1.anim = x\nend.time = 2.5\n")
	if sb.SceneDef.StartScene != 0 {
		t.Errorf("StartScene = %d, want 0", sb.SceneDef.StartScene)
	}
	scene := sb.Scenes[0]
	if scene.Layers[0].LayerNo != 2 || scene.Layers[0].Anim != -1 || scene.EndTime != 0 {
		t.Errorf("soft-fail values: layerno %d anim %d end %d", scene.Layers[0].LayerNo, scene.Layers[0].Anim, scene.EndTime)
	}
}

func TestParse_ShortOrBlankArray_RebasesToDefaultThenAppliesGivenElements(t *testing.T) {
	sb := mustParse(t, "[Scene 1]\nlayer1.scale = 3\nlayer2.scale = ,2\nclearalpha = 100\nlayer3.friction =\nlayer3.layerno =\n")
	layers := sb.Scenes[0].Layers
	if layers[0].Scale != [2]float32{3, 1} {
		t.Errorf("short array = %v, want [3 1]", layers[0].Scale)
	}
	if layers[1].Scale != [2]float32{1, 2} {
		t.Errorf("blank element = %v, want [1 2]", layers[1].Scale)
	}
	if sb.Scenes[0].ClearAlpha != [2]int{100, 0} {
		t.Errorf("ClearAlpha = %v, want [100 0]", sb.Scenes[0].ClearAlpha)
	}
	if layers[2].Friction != [2]float32{0, 0} || layers[2].LayerNo != 2 {
		t.Errorf("empty values: friction %v layerno %d", layers[2].Friction, layers[2].LayerNo)
	}
}

func TestParse_InlineComments_CutAtSemicolonAndHash(t *testing.T) {
	sb := mustParse(t, "[Scene 1]\nend.time = 5 # five\nfadein.time = 7 ; seven\n")
	if sb.Scenes[0].EndTime != 5 || sb.Scenes[0].FadeIn.Time != 7 {
		t.Errorf("EndTime %d FadeIn.Time %d", sb.Scenes[0].EndTime, sb.Scenes[0].FadeIn.Time)
	}
}

func TestParse_EnglishSection_OverridesBaseScene(t *testing.T) {
	sb := mustParse(t, "[Scene 1]\nend.time = 1\nfadein.time = 4\n[en.Scene 1]\nend.time = 2\n[fr.Scene 1]\nfadein.time = 99\n")
	scene := sb.Scenes[0]
	if scene.EndTime != 2 || scene.FadeIn.Time != 4 {
		t.Errorf("EndTime %d FadeIn.Time %d, want 2 and 4", scene.EndTime, scene.FadeIn.Time)
	}
	if len(sb.Scenes) != 1 {
		t.Errorf("scenes = %v", sceneNames(sb))
	}
}

func TestParse_Scenes_KeepFirstAppearanceOrder(t *testing.T) {
	sb := mustParse(t, "[Scene 2]\nend.time=1\n[SCENE]\nend.time=1\n[Scene 1]\nend.time=1\n[scene 2]\nfadein.time=1\n")
	want := []string{"scene_2", "scene", "scene_1"}
	if got := sceneNames(sb); !reflect.DeepEqual(got, want) {
		t.Errorf("scene order = %v, want %v", got, want)
	}
	if sb.Scenes[0].FadeIn.Time != 1 {
		t.Errorf("duplicate section was not merged: %#v", sb.Scenes[0].FadeIn)
	}
}

func TestParse_LayerAndSoundKeys_OrderedByNumber(t *testing.T) {
	sb := mustParse(t, "[Scene 1]\nlayer_3.anim = 3\nLayer10.anim = 10\nlayer1.anim = 1\nsound_2.value = 2,0\nSound1.value = 1,0\n")
	scene := sb.Scenes[0]
	var layers []int
	for _, layer := range scene.Layers {
		layers = append(layers, layer.Number)
	}
	if !reflect.DeepEqual(layers, []int{1, 3, 10}) {
		t.Errorf("layer numbers = %v", layers)
	}
	if scene.Layers[1].Key != "layer_3" || scene.Layers[1].Anim != 3 {
		t.Errorf("layer_3 = %#v", scene.Layers[1])
	}
	if len(scene.Sounds) != 2 || scene.Sounds[0].Number != 1 || scene.Sounds[1].Key != "sound_2" {
		t.Errorf("Sounds = %#v", scene.Sounds)
	}
}

func TestParse_InlineFontPath_KeepsPathAndMinusOneIndex(t *testing.T) {
	sb := mustParse(t, "[Scene 1]\nlayer1.font = font/big.def, 0, 1, 255,0,0,255, 16\nlayer2.font = 3,0,0\n")
	first := sb.Scenes[0].Layers[0]
	if first.FontFile != "font/big.def" || first.Font != [8]int{-1, 0, 1, 255, 0, 0, 255, 16} {
		t.Errorf("inline font = %q %v", first.FontFile, first.Font)
	}
	second := sb.Scenes[0].Layers[1]
	if second.FontFile != "" || second.Font != [8]int{3, 0, 0, 255, 255, 255, 255, -1} {
		t.Errorf("numeric font = %q %v", second.FontFile, second.Font)
	}
}

func TestParse_MusicKeys_BuildCandidatesWithDefaults(t *testing.T) {
	sb := mustParse(t, `[Scene 1]
bgmusic = x.ogg, y.ogg, z.ogg
bgm.loopstart = 100,,200abc
bgmfreqmul = 0.5
bgm.loopcount = 2
title.bgm = other.ogg
music.volume = 10
`)
	want := []Track{
		{File: "x.ogg", Loop: 1, Volume: 100, LoopStart: 100, FreqMul: 0.5, LoopCount: 2},
		{File: "y.ogg", Loop: 1, Volume: 100, FreqMul: 1, LoopCount: -1},
		{File: "z.ogg", Loop: 1, Volume: 100, LoopStart: 200, FreqMul: 1, LoopCount: -1},
	}
	if got := sb.Scenes[0].Music; !reflect.DeepEqual(got, want) {
		t.Errorf("Music = %#v, want %#v", got, want)
	}
}

func TestParse_GarbageBytes_DoNotPanic(t *testing.T) {
	inputs := []string{
		"",
		"\xef\xbb\xbf[Scene 1\nend.time",
		"[[[[]]]\n=\n===\n\x00\x01\xff\xfe",
		"[Scene 1]\nlayer1.font = ,,,,,,,,,\nbgm = \\\n\\\n",
		strings.Repeat("[Scene 1]\n", 100),
		"[Scene 1]\r\nend.time = 3\rfadein.time = 4\r",
	}
	for _, input := range inputs {
		if _, err := Parse([]byte(input)); err != nil {
			t.Logf("Parse(%q) refused: %v", input, err)
		}
	}
}

func TestParse_BOMAndOldMacLineEndings_AreNormalized(t *testing.T) {
	sb := mustParse(t, "\xef\xbb\xbf[Scene 1]\rend.time = 3\r\nfadein.time = 4\n")
	if len(sb.Scenes) != 1 || sb.Scenes[0].EndTime != 3 || sb.Scenes[0].FadeIn.Time != 4 {
		t.Errorf("Scenes = %#v", sb.Scenes)
	}
}

// Atof (src/common.go:227-271) reads an exponent; one that is 0 is ignored.
func TestParse_MusicFreqMulWithExponent_ReadsExponent(t *testing.T) {
	sb := mustParse(t, "[Scene 1]\nbgm = a,b,c,d\nbgm.freqmul = 5e-1, 1.5e2, 2e0, -4.\n")
	var got []float32
	for _, track := range sb.Scenes[0].Music {
		got = append(got, track.FreqMul)
	}
	want := []float32{0.5, 150, 2, -4}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("FreqMul = %v, want %v", got, want)
	}
}
