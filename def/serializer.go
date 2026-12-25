package def

import (
	"fmt"
	"io"
)

// Serialize writes info to w as MUGEN/Ikemen GO .def text, emitting an
// "[Info]" section, a "[Palette Keymap]" section when PalKeymap has entries,
// then a "[Files]" section.
//
// This is a first-pass write path: it does not attempt a byte-exact
// round-trip of any original file's formatting, comments, or unrecognized
// sections (a separate, format-preserving concern — see Document) — it only
// guarantees valid, readable output that Parse reads back into an
// equivalent CharacterInfo. The names and Author are always quoted, matching
// common .def convention; file references are written unquoted, matching
// how Parse's own test fixtures write them. A field left at its zero value
// (an empty string, or a nil/empty StateFiles/Palettes) is omitted from the
// output entirely rather than written as an empty key, keeping the output
// clean for a minimal CharacterInfo. StateCommonFile is written as "stcommon"
// between the cns and st entries. StateFiles are written as "st", "st1",
// "st2", ... in slice order; Palettes are written as "pal1", "pal2", ... in
// slice order; Movelists are written last of [Files], each under its own Key; an "[Arcade]" section follows with the storyboards, only when one is declared. Parse reconstructs both lists from the numeric suffix, so
// this numbering always round-trips regardless of the exact key chosen.
func Serialize(w io.Writer, info CharacterInfo) error {
	if err := writeInfoSection(w, info); err != nil {
		return err
	}
	if err := writeKeymapSection(w, info); err != nil {
		return err
	}
	if err := writeFilesSection(w, info); err != nil {
		return err
	}
	return writeArcadeSection(w, info)
}

// writeArcadeSection writes the "[Arcade]" section holding the storyboards,
// only when the character declares one.
func writeArcadeSection(w io.Writer, info CharacterInfo) error {
	if info.IntroStoryboard == "" && info.EndingStoryboard == "" {
		return nil
	}
	if _, err := fmt.Fprintf(w, "\n[Arcade]\n"); err != nil {
		return fmt.Errorf("def: writing [Arcade] header: %w", err)
	}
	fields := []struct {
		key   string
		value string
	}{
		{"intro.storyboard", info.IntroStoryboard},
		{"ending.storyboard", info.EndingStoryboard},
	}
	for _, f := range fields {
		if f.value == "" {
			continue
		}
		if _, err := fmt.Fprintf(w, "%s = %s\n", f.key, f.value); err != nil {
			return fmt.Errorf("def: writing %s: %w", f.key, err)
		}
	}
	return nil
}

// writeKeymapSection writes the "[Palette Keymap]" section, only when the
// character gives a button a palette.
func writeKeymapSection(w io.Writer, info CharacterInfo) error {
	if len(info.PalKeymap) == 0 {
		return nil
	}
	if _, err := fmt.Fprintln(w, "[Palette Keymap]"); err != nil {
		return fmt.Errorf("def: writing [Palette Keymap] header: %w", err)
	}
	for _, key := range PaletteKeys {
		palette, written := info.PalKeymap[key]
		if !written {
			continue
		}
		if _, err := fmt.Fprintf(w, "%s = %d\n", key, palette); err != nil {
			return fmt.Errorf("def: writing %s: %w", key, err)
		}
	}
	if _, err := fmt.Fprintln(w); err != nil {
		return fmt.Errorf("def: writing section separator: %w", err)
	}
	return nil
}

func writeInfoSection(w io.Writer, info CharacterInfo) error {
	if _, err := fmt.Fprintln(w, "[Info]"); err != nil {
		return fmt.Errorf("def: writing [Info] header: %w", err)
	}
	if info.Name != "" {
		if _, err := fmt.Fprintf(w, "name = %q\n", info.Name); err != nil {
			return fmt.Errorf("def: writing name: %w", err)
		}
	}
	for _, f := range []struct{ key, value string }{{"displayname", info.DisplayName}, {"lifebarname", info.LifebarName}, {"author", info.Author}} {
		if f.value == "" {
			continue
		}
		if _, err := fmt.Fprintf(w, "%s = %q\n", f.key, f.value); err != nil {
			return fmt.Errorf("def: writing %s: %w", f.key, err)
		}
	}
	for _, f := range []struct{ key, value string }{{"mugenversion", info.MugenVersion}, {"ikemenversion", info.IkemenVersion}, {"pal.defaults", palDefaultsText(info)}} {
		if f.value == "" {
			continue
		}
		if _, err := fmt.Fprintf(w, "%s = %s\n", f.key, f.value); err != nil {
			return fmt.Errorf("def: writing %s: %w", f.key, err)
		}
	}
	if _, err := fmt.Fprintln(w); err != nil {
		return fmt.Errorf("def: writing section separator: %w", err)
	}
	return nil
}

func writeFilesSection(w io.Writer, info CharacterInfo) error {
	if _, err := fmt.Fprintln(w, "[Files]"); err != nil {
		return fmt.Errorf("def: writing [Files] header: %w", err)
	}

	fields := []struct {
		key   string
		value string
	}{
		{"sprite", info.SpriteFile},
		{"model", info.Model},
		{"anim", info.AnimationFile},
		{"sound", info.SoundFile},
		{"cmd", info.CommandFile},
		{"cns", info.ConstantsFile},
		{"stcommon", info.StateCommonFile},
	}
	for _, f := range fields {
		if f.value == "" {
			continue
		}
		if _, err := fmt.Fprintf(w, "%s = %s\n", f.key, f.value); err != nil {
			return fmt.Errorf("def: writing %s: %w", f.key, err)
		}
	}

	for i, path := range info.StateFiles {
		key := "st"
		if i > 0 {
			key = fmt.Sprintf("st%d", i)
		}
		if _, err := fmt.Fprintf(w, "%s = %s\n", key, path); err != nil {
			return fmt.Errorf("def: writing %s: %w", key, err)
		}
	}

	for i, path := range info.Palettes {
		key := fmt.Sprintf("pal%d", i+1)
		if _, err := fmt.Fprintf(w, "%s = %s\n", key, path); err != nil {
			return fmt.Errorf("def: writing %s: %w", key, err)
		}
	}

	for _, ref := range info.Movelists {
		if _, err := fmt.Fprintf(w, "%s = %s\n", ref.Key, ref.File); err != nil {
			return fmt.Errorf("def: writing %s: %w", ref.Key, err)
		}
	}

	return nil
}
