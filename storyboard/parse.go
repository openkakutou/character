package storyboard

import (
	"fmt"
	"regexp"
	"strings"

	"github.com/openkakutou/character/air"
	"github.com/openkakutou/character/internal/textbom"
	"gopkg.in/ini.v1"
)

// language is the language whose "xx." prefixed sections are applied over
// the base ones: Ikemen GO's default (resources/defaultConfig.ini:106).
const language = "en"

// langPrefix matches a section name starting with a two-letter language
// prefix (src/iniutils.go:149 splitLangPrefix).
var langPrefix = regexp.MustCompile(`(?i)^([a-z]{2})\.(.+)$`)

// iniOptions are the go-ini options Ikemen GO reads a storyboard with, the
// user file with shadow keys so that the first value of a duplicate wins
// (src/storyboard.go:367-389, src/iniutils.go:163 iniFirstValue).
var iniOptions = ini.LoadOptions{
	InsensitiveSections:     true,
	SkipUnrecognizableLines: true,
	AllowShadows:            true,
}

// carriedKeys are the scene keys a scene without them inherits from the
// previous scene (src/storyboard.go:459-486).
var carriedKeys = []string{"clearcolor", "clearalpha", "clearlayerno", "layerall.pos"}

// Parse reads storyboard text. It follows Ikemen GO's reading: a UTF-8 byte
// order mark is dropped and line ends normalized (src/common.go:495-519), the
// text goes through gopkg.in/ini.v1 with the options above, and keys are then
// applied over the defaults, the "en." prefixed sections after the base
// ones. A value that does not parse leaves its field at the default, as
// Ikemen GO does. Scenes follow the order of their first [Scene ...] section;
// a language section for a scene the base file does not have adds none.
//
// It returns an error only when the text cannot be read as INI at all. A
// duplicated key keeps its first value; a scene whose logical name repeats
// (such as "Scene 1" and "Scene_1") is listed once.
func Parse(data []byte) (Storyboard, error) {
	text := normalizeText(data)
	file, err := ini.LoadSources(iniOptions, []byte(text))
	if err != nil {
		return Storyboard{}, fmt.Errorf("storyboard: reading INI text: %w", err)
	}
	animations, err := air.Parse(strings.NewReader(text))
	if err != nil {
		return Storyboard{}, fmt.Errorf("storyboard: reading animations: %w", err)
	}

	state := newParseState()
	base, localized := splitSections(file)
	state.apply(base)
	state.apply(localized)

	sb := Storyboard{Info: state.info, SceneDef: state.sceneDef, Scenes: []Scene{}, Animations: animations}
	sb.SceneDef.Fonts = state.fonts()
	for _, section := range base {
		if !isSceneSection(strings.ToLower(section.logical)) {
			continue
		}
		sceneName := sceneKey(section.logical)
		builder, ok := state.scenes[sceneName]
		if !ok || containsScene(sb.Scenes, sceneName) {
			continue
		}
		builder.scene.Music = parseMusic(mergedKeys(file, section.logical))
		sb.Scenes = append(sb.Scenes, builder.finish())
	}
	return sb, nil
}

func normalizeText(data []byte) string {
	_, data = textbom.Split(data)
	text := strings.ReplaceAll(string(data), "\r\n", "\n")
	return strings.ReplaceAll(text, "\r", "\n")
}

func containsScene(scenes []Scene, name string) bool {
	for _, scene := range scenes {
		if scene.Name == name {
			return true
		}
	}
	return false
}

// section is a section of interest: logical is its name without the language
// prefix.
type section struct {
	keys    *ini.Section
	logical string
}

// splitSections lists the [Info], [SceneDef] and [Scene ...] sections of
// file in order, the unprefixed ones first and the ones prefixed with the
// selected language second (src/storyboard.go:419-448).
func splitSections(file *ini.File) (base, localized []section) {
	for _, keys := range file.Sections() {
		if keys.Name() == ini.DefaultSection {
			continue
		}
		logical := keys.Name()
		lang, stripped, prefixed := splitLangPrefix(logical)
		if prefixed {
			logical = stripped
		}
		if !isInteresting(logical) {
			continue
		}
		switch {
		case !prefixed:
			base = append(base, section{keys, logical})
		case lang == language:
			localized = append(localized, section{keys, logical})
		}
	}
	return base, localized
}

func splitLangPrefix(name string) (lang, base string, prefixed bool) {
	match := langPrefix.FindStringSubmatch(name)
	if match == nil {
		return "", name, false
	}
	return strings.ToLower(match[1]), match[2], true
}

func isInteresting(logical string) bool {
	lower := strings.ToLower(logical)
	return lower == "info" || lower == "scenedef" || isSceneSection(lower)
}

func isSceneSection(lower string) bool {
	return lower == "scene" || strings.HasPrefix(lower, "scene ")
}

// sceneKey is a scene's logical name: lowercased, spaces as underscores.
func sceneKey(logical string) string {
	return strings.ToLower(strings.ReplaceAll(logical, " ", "_"))
}

// keyValue is a key of a section with its first value.
type keyValue struct {
	name  string
	value string
}

func sectionKeys(keys *ini.Section) []keyValue {
	list := make([]keyValue, 0, len(keys.Keys()))
	for _, key := range keys.Keys() {
		list = append(list, keyValue{name: key.Name(), value: key.Value()})
	}
	return list
}

// mergedKeys returns the keys of the section named logical with the keys of
// its "en." counterpart laid over them (src/iniutils.go:94-132
// pickLangSectionMerged): a key of the same name takes the language value.
func mergedKeys(file *ini.File, logical string) []keyValue {
	var merged []keyValue
	if base, err := file.GetSection(logical); err == nil {
		merged = sectionKeys(base)
	}
	localized, err := file.GetSection(language + "." + logical)
	if err != nil {
		return merged
	}
	for _, override := range sectionKeys(localized) {
		merged = overlayKey(merged, override)
	}
	return merged
}

func overlayKey(keys []keyValue, override keyValue) []keyValue {
	for i := range keys {
		if keys[i].name == override.name {
			keys[i].value = override.value
			return keys
		}
	}
	return append(keys, override)
}
