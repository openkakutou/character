// Package def defines the pure-data model for MUGEN/Ikemen GO character
// definition (.def) files: CharacterInfo.
//
// This is the read-path surface — the stable vocabulary a library consumer
// (editor, engine) works with. It carries no INI parsing, file I/O, or
// write-only (format-preservation) logic; per CLAUDE.md's read/write
// separation constraint, that lives elsewhere so importing this data model
// alone never pulls in write-only dependencies.
//
// A .def file is the entry point of a MUGEN/Ikemen character: an INI-style
// text file whose [Info] section carries identifying information and whose
// [Files] section points to the other files (sprite, animation, sound,
// commands, combat logic, extra state files, palettes) that make up the
// character. CharacterInfo mirrors that shape as plain data; no parser
// populates it yet (see backlog item 016).
package def

// CharacterInfo is a MUGEN/Ikemen character definition: the identifying
// information from a .def file's [Info] section, and the file paths it
// references from its [Files] section. Paths are stored exactly as written
// in the .def file (typically relative to the character's own directory);
// resolving them against a filesystem is a concern for the package that
// eventually loads a .def file (see backlog item 018), not this model.
type CharacterInfo struct {
	// Name is the character's display name (.def [Info] "name").
	Name string `json:"name"`
	// DisplayName and LifebarName are .def [Info] "displayname" and
	// "lifebarname", "" when absent or empty. Ikemen GO shows DisplayName on the
	// select screen, else Name, and LifebarName on the lifebar, else the name of
	// the select screen (src/system.go:5582-5587).
	DisplayName string `json:"displayName,omitempty"`
	LifebarName string `json:"lifebarName,omitempty"`
	// Author is the character's author/creator (.def [Info] "author"). As in
	// Ikemen GO a ";" ends the value even between quotes, and the opening quote
	// then stays: author = "A ; B" is "A with its quote.
	Author string `json:"author"`
	// PalDefaults is .def [Info] "pal.defaults", the palettes the character
	// takes first when the player chose none, in the order written and as Ikemen
	// GO reads them (readI32CsvForStage, src/common.go:1211-1223): text is 0, an
	// empty part is left out and the list stops after a part that holds a space.
	// The numbers are not checked: 0 or a palette the character does not have is
	// possible.
	PalDefaults []int `json:"palDefaults"`
	// PalKeymap is the first .def [Palette Keymap]: the palette each button
	// gives, by key (see PaletteKeys). A key the section leaves out, or leaves
	// empty, has no entry: Ikemen GO then gives the button its own number. The
	// numbers are as read (text is 0); a match plays one that is no palette as
	// palette 1 (src/char.go:4302-4306).
	PalKeymap map[string]int `json:"palKeymap"`
	// MugenVersion and IkemenVersion are the .def [Info] "mugenversion" and
	// "ikemenversion" as written ("" when absent); an engine reads them to
	// choose MUGEN or Ikemen GO behaviours.
	MugenVersion  string `json:"mugenVersion,omitempty"`
	IkemenVersion string `json:"ikemenVersion,omitempty"`
	// LocalCoordWidth and LocalCoordHeight are the space the character's
	// sprites, positions and speeds are written in (.def [Info] "localcoord"),
	// read as Ikemen GO reads it (src/char.go:4261, ReadI32 common.go:1102):
	// 320 and 240 when the key is absent or empty, a value left out keeps its
	// default, each value is read by Atoi (decimals are cut, text is 0), a
	// third value is ignored and only the first "localcoord" line of the first
	// [Info] counts. They are given as read, so 0 or less is possible: Ikemen
	// GO scales the character by 320 / width, and a consumer must not divide by
	// a width of 0. Read-only: Serialize and the edit path never write them,
	// the line stays as written.
	LocalCoordWidth  int `json:"localCoordWidth"`
	LocalCoordHeight int `json:"localCoordHeight"`
	// SpriteFile is the path to this character's sprite sheet (.sff) file
	// (.def [Files] "sprite").
	SpriteFile string `json:"spriteFile"`
	// Model is the path to this character's 3D model (.glb) (.def [Files]
	// "model", OpenKakutou 3D extension, see docs/3d-character-extension.md),
	// "" for a sprite character. It is only recorded, never opened here. When
	// it is set, SpriteFile may be empty.
	Model string `json:"model"`
	// AnimationFile is the path to this character's animation (.air) file
	// (.def [Files] "anim").
	AnimationFile string `json:"animationFile"`
	// SoundFile is the path to this character's sound (.snd) file
	// (.def [Files] "sound").
	SoundFile string `json:"soundFile"`
	// CommandFile is the path to this character's command input (.cmd)
	// file (.def [Files] "cmd").
	CommandFile string `json:"commandFile"`
	// ConstantsFile is the path to this character's main combat logic
	// (.cns) file (.def [Files] "cns").
	ConstantsFile string `json:"constantsFile"`
	// StateCommonFile is the path to this character's common state file
	// (.def [Files] "stcommon"), usually the engine's own common1.cns, which
	// is typically not inside the character folder. Ikemen GO also accepts
	// a .zss file here.
	StateCommonFile string `json:"stateCommonFile"`
	// StateFiles lists additional state definition files this character
	// includes beyond ConstantsFile (.def [Files] "st", "st1", "st2", ...),
	// in Ikemen GO's load order: "st" (no number) first, then by numeric
	// suffix ascending, ties in file order. An entry may be a .zss script.
	StateFiles []string `json:"stateFiles"`
	// Palettes lists this character's palette (.act) files, in palette
	// number order (.def [Files] "pal1", "pal2", ...).
	Palettes []string `json:"palettes"`
	// Movelists lists this character's Ikemen GO move list declarations
	// (.def [Files] "movelist", "movelist0", "movelist1", ...), one per
	// declared key with a non-empty value, ordered by Index and, within one
	// Index, with "movelist" before "movelist0", then in file order. MUGEN
	// has no move list: it is empty for a MUGEN character.
	Movelists []MovelistRef `json:"movelists"`
	// IntroStoryboard and EndingStoryboard are the paths of the storyboard
	// files the character plays before and after its arcade run (.def
	// [Arcade] "intro.storyboard" and "ending.storyboard"), as written with
	// the surrounding double quotes removed, "" when not declared. Only the
	// first [Arcade] section is read (src/system.go:5642-5652, getText
	// src/common.go:1305-1316, commit 54d4148a728153c2097a0fb899a06812b2d3e193).
	IntroStoryboard  string `json:"introStoryboard,omitempty"`
	EndingStoryboard string `json:"endingStoryboard,omitempty"`
}

// PaletteKeys are the keys of [Palette Keymap] in the order of the buttons they
// stand for: a, b, c, x, y and z, then the same with start held
// (src/system.go:5631-5632 @ 54d4148a).
var PaletteKeys = [12]string{"a", "b", "c", "x", "y", "z", "a2", "b2", "c2", "x2", "y2", "z2"}

// MovelistRef is one move list declaration of a .def [Files] section: the
// key as written, the index it stands for and the file path as written.
//
// Ikemen GO treats "movelist" and "movelist0" as index 0 and "movelistN" as
// index N, N being what a ChangeMovelist state controller selects, with
// index 0 as the fallback when the selected index has no move list
// (src/char.go:3425-3452 loadMovelists, src/script.go:3996-4014
// getMovelist, commit 54d4148a728153c2097a0fb899a06812b2d3e193). For index
// 0, "movelist" is tried first and "movelist0" only when it did not load.
type MovelistRef struct {
	// Key is the key as written in the .def, letter case included.
	Key string `json:"key"`
	// Index is the move list number the key stands for.
	Index int `json:"index"`
	// File is the path of the move list text file, as written.
	File string `json:"file"`
}
