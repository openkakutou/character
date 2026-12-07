// Package storyboard reads the storyboard files a character's .def names
// for its arcade intro and ending ([Arcade] "intro.storyboard" and
// "ending.storyboard"), as Ikemen GO reads them (src/storyboard.go
// loadStoryboard, commit 54d4148a728153c2097a0fb899a06812b2d3e193).
//
// A storyboard is an INI-style .def made of [Info], [SceneDef] and one
// [Scene ...] section per scene, plus the [Begin Action N] animations the
// scenes' layers play. This package is the pure-data read path: Parse turns
// the text into a Storyboard and opens no file. Every key Ikemen GO reads is
// modelled, with the defaults it sets.
package storyboard

import "github.com/openkakutou/character/air"

// Storyboard is a parsed storyboard file.
type Storyboard struct {
	Info     Info     `json:"info"`
	SceneDef SceneDef `json:"sceneDef"`
	// Scenes lists the scenes in the order their [Scene ...] sections first
	// appear in the file (src/storyboard.go:544-556).
	Scenes []Scene `json:"scenes"`
	// Animations are the storyboard's own [Begin Action N] blocks, read with
	// air.Parse (src/storyboard.go:531 ReadAnimationTable).
	Animations []air.Animation `json:"animations"`
}

// Info is the [Info] section (InfoProperties, src/motif.go:54-61).
type Info struct {
	Name          string `json:"name"`
	Author        string `json:"author"`
	VersionDate   string `json:"versionDate"`
	MugenVersion  string `json:"mugenVersion"`
	IkemenVersion string `json:"ikemenVersion"`
	// Localcoord is the coordinate space the storyboard is authored for,
	// 320x240 when absent.
	Localcoord [2]int `json:"localcoord"`
}

// SceneDef is the [SceneDef] section (src/storyboard.go:100-115). File names
// are kept as written: the storyboard's sprite and sound files are opened by
// the root package's Load, the font and model files are only named.
type SceneDef struct {
	// SpriteFile, SoundFile and Model are the "spr", "snd" and "model" keys.
	SpriteFile string `json:"spriteFile"`
	SoundFile  string `json:"soundFile"`
	Model      string `json:"model"`
	// Fonts lists the "fontN" declarations, by number.
	Fonts      []Font `json:"fonts"`
	StartScene int    `json:"startScene"`
	// SkipKeys and CancelKeys are "key.skip" and "key.cancel", defaulting to
	// "s" and "a, b, c, x, y, z, m" (src/resources/defaultStoryboard.ini).
	SkipKeys   []string `json:"skipKeys"`
	CancelKeys []string `json:"cancelKeys"`
	// StopMusic defaults to true, DisableCancel and WaitForLoading to false.
	StopMusic      bool `json:"stopMusic"`
	DisableCancel  bool `json:"disableCancel"`
	WaitForLoading bool `json:"waitForLoading"`
}

// Font is a "fontN" declaration of [SceneDef]: the font file as written and
// its "fontN.height" (-1 when absent).
type Font struct {
	Number int    `json:"number"`
	File   string `json:"file"`
	Height int    `json:"height"`
}

// Scene is one [Scene ...] section (SceneProperties, src/storyboard.go:63-90).
//
// The background elements a scene names with "bg.name" are stage-format
// sections of the storyboard file, not parsed here: a consumer reads them
// with the stage library.
type Scene struct {
	// Name is the logical key of the scene: the section name lowercased with
	// spaces replaced by underscores ("scene_1", "scene").
	Name    string `json:"name"`
	EndTime int    `json:"endTime"`
	FadeIn  Fade   `json:"fadeIn"`
	FadeOut Fade   `json:"fadeOut"`
	// ClearColor defaults to -1,0,0, ClearTrans to "default", ClearAlpha to
	// 255,0 and ClearLayerNo to 0. A scene missing "clearcolor",
	// "clearalpha", "clearlayerno" or "layerall.pos" takes the previous
	// scene's value (src/storyboard.go:459-486).
	ClearColor     [3]int     `json:"clearColor"`
	ClearTrans     string     `json:"clearTrans"`
	ClearAlpha     [2]int     `json:"clearAlpha"`
	ClearLayerNo   int        `json:"clearLayerNo"`
	LayerAllPos    [2]float32 `json:"layerAllPos"`
	Layers         []Layer    `json:"layers"`
	Sounds         []Sound    `json:"sounds"`
	BackgroundName string     `json:"backgroundName"`
	// Music lists the scene's music candidates: its unprefixed "bgm" and
	// "bgmusic" keys with their "bgm.loop"-style properties
	// (src/iniutils.go:2947-3110 parseMusicSection).
	Music []Track `json:"music"`
	// Jump is the scene to go to when this one ends, nil when "jump" is
	// absent.
	Jump *int `json:"jump,omitempty"`
}

// Fade is a "fadein" or "fadeout" group of a scene (FadeProperties,
// src/motif.go:100-108).
type Fade struct {
	Time       int    `json:"time"`
	Color      [3]int `json:"color"`
	Anim       int    `json:"anim"`
	Localcoord [2]int `json:"localcoord"`
	// Sound is the (group, sound) pair played, -1,0 when none.
	Sound [2]int `json:"sound"`
}

// Layer is a "layerN" group of a scene (LayerProperties,
// src/storyboard.go:18-51).
type Layer struct {
	// Key is the key as Ikemen GO stores it, lowercase ("layer1",
	// "layer_3"); Number is its digits.
	Key         string     `json:"key"`
	Number      int        `json:"number"`
	Anim        int        `json:"anim"`
	Spr         [2]int     `json:"spr"`
	Offset      [2]float32 `json:"offset"`
	Facing      int        `json:"facing"`
	Scale       [2]float32 `json:"scale"`
	XShear      float32    `json:"xShear"`
	Angle       float32    `json:"angle"`
	XAngle      float32    `json:"xAngle"`
	YAngle      float32    `json:"yAngle"`
	Projection  string     `json:"projection"`
	FocalLength float32    `json:"focalLength"`
	LayerNo     int        `json:"layerNo"`
	Window      [4]int     `json:"window"`
	Localcoord  [2]int     `json:"localcoord"`
	Accel       [2]float32 `json:"accel"`
	Velocity    [2]float32 `json:"velocity"`
	Friction    [2]float32 `json:"friction"`
	// Font is the "font" key: font number, bank, alignment, red, green,
	// blue, alpha and height. A first element that is not a number is an
	// inline font file: Font[0] is then -1 and FontFile holds the path as
	// written (src/iniutils.go:3181-3221 resolveInlineFonts).
	Font        [8]int     `json:"font"`
	FontFile    string     `json:"fontFile,omitempty"`
	Text        string     `json:"text"`
	PalFx       PalFx      `json:"palFx"`
	TextSpacing [2]float32 `json:"textSpacing"`
	TextDelay   float32    `json:"textDelay"`
	TextWrap    string     `json:"textWrap"`
	TextWindow  [4]int     `json:"textWindow"`
	StartTime   int        `json:"startTime"`
	EndTime     int        `json:"endTime"`
}

// PalFx is the "palfx" group of a layer (PalFxProperties,
// src/motif.go:39-52), raw.
type PalFx struct {
	Time        int     `json:"time"`
	Color       float32 `json:"color"`
	Hue         float32 `json:"hue"`
	Add         [3]int  `json:"add"`
	Mul         [3]int  `json:"mul"`
	SinAdd      [4]int  `json:"sinAdd"`
	SinMul      [4]int  `json:"sinMul"`
	SinColor    [2]int  `json:"sinColor"`
	SinHue      [2]int  `json:"sinHue"`
	InvertAll   bool    `json:"invertAll"`
	InvertBlend int     `json:"invertBlend"`
}

// Sound is a "soundN" group of a scene (SoundProperties,
// src/storyboard.go:53-61). Key and Number work as for Layer.
type Sound struct {
	Key           string  `json:"key"`
	Number        int     `json:"number"`
	Value         [2]int  `json:"value"`
	StartTime     int     `json:"startTime"`
	VolumeScale   int     `json:"volumeScale"`
	Pan           float32 `json:"pan"`
	LoopStart     int     `json:"loopStart"`
	LoopEnd       int     `json:"loopEnd"`
	StartPosition int     `json:"startPosition"`
}

// Track is one music candidate (bgMusic, src/music.go:130-143): Loop
// defaults to 1, Volume to 100, FreqMul to 1 and LoopCount to -1.
type Track struct {
	File          string  `json:"file"`
	Loop          int     `json:"loop"`
	Volume        int     `json:"volume"`
	LoopStart     int     `json:"loopStart"`
	LoopEnd       int     `json:"loopEnd"`
	StartPosition int     `json:"startPosition"`
	FreqMul       float32 `json:"freqMul"`
	LoopCount     int     `json:"loopCount"`
}
