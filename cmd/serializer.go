package cmd

import (
	"fmt"
	"io"
	"sort"
	"strings"

	"github.com/openkakutou/character/cns"
)

// Serialize writes file to w as MUGEN/Ikemen GO .cmd text: a "[Remap]"
// section (if file.Remap is non-empty), a "[Defaults]" section (if
// file.Defaults is not the zero value), one "[Command]" block per
// file.Commands entry in order, and finally the linked "always" state
// (file.States) via cns.Serialize — see
// .vibe/decisions/025-cmd-package-reuses-cns-for-state-triggering-block.md.
//
// This is a first-pass write path: it does not attempt a byte-exact
// round-trip of any original file's formatting, comments, or unrecognized
// sections (a separate, format-preserving concern — see Document) — it only
// guarantees valid, readable output that Parse reads back into an
// equivalent CommandFile. Remap is written sorted by key for deterministic
// output, since Go map order carries no meaning Parse relies on. A time of 0 is
// only written when its ZeroTime/ZeroBufferTime says so: without it, it means
// "not set", and a written zero would be a window of its own.
func Serialize(w io.Writer, file CommandFile) error {
	if len(file.Remap) > 0 {
		if err := writeRemapSection(w, file.Remap); err != nil {
			return err
		}
	}
	if file.Defaults != (CommandDefaults{}) {
		if err := writeDefaultsSection(w, file.Defaults); err != nil {
			return err
		}
	}
	for _, c := range file.Commands {
		if err := writeCommandSection(w, c); err != nil {
			return err
		}
	}
	if len(file.States) > 0 {
		if err := cns.Serialize(w, file.States); err != nil {
			return fmt.Errorf("cmd: writing linked state: %w", err)
		}
	}
	return nil
}

func writeRemapSection(w io.Writer, remap map[string]string) error {
	if _, err := fmt.Fprintln(w, "[Remap]"); err != nil {
		return fmt.Errorf("cmd: writing [Remap] header: %w", err)
	}

	keys := make([]string, 0, len(remap))
	for key := range remap {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	for _, key := range keys {
		if _, err := fmt.Fprintf(w, "%s = %s\n", key, remap[key]); err != nil {
			return fmt.Errorf("cmd: writing Remap %s: %w", key, err)
		}
	}

	if _, err := fmt.Fprintln(w); err != nil {
		return fmt.Errorf("cmd: writing Remap section separator: %w", err)
	}
	return nil
}

func writeDefaultsSection(w io.Writer, d CommandDefaults) error {
	if _, err := fmt.Fprintln(w, "[Defaults]"); err != nil {
		return fmt.Errorf("cmd: writing [Defaults] header: %w", err)
	}
	if err := writeNumber(w, "command.time", numberText(d.Time, d.ZeroTime)); err != nil {
		return err
	}
	if err := writeNumber(w, "command.buffer.time", numberText(d.BufferTime, false)); err != nil {
		return err
	}
	if _, err := fmt.Fprintln(w); err != nil {
		return fmt.Errorf("cmd: writing Defaults section separator: %w", err)
	}
	return nil
}

func writeCommandSection(w io.Writer, c Command) error {
	if _, err := fmt.Fprintln(w, "[Command]"); err != nil {
		return fmt.Errorf("cmd: writing [Command] header: %w", err)
	}
	if _, err := fmt.Fprintf(w, "name = %s\n", quoteName(c.Name)); err != nil {
		return fmt.Errorf("cmd: writing Command %q name: %w", c.Name, err)
	}
	if _, err := fmt.Fprintf(w, "command = %s\n", c.Input); err != nil {
		return fmt.Errorf("cmd: writing Command %q input: %w", c.Name, err)
	}
	if err := writeNumber(w, "time", numberText(c.Time, c.ZeroTime)); err != nil {
		return fmt.Errorf("cmd: Command %q: %w", c.Name, err)
	}
	if err := writeNumber(w, "buffer.time", numberText(c.BufferTime, c.ZeroBufferTime)); err != nil {
		return fmt.Errorf("cmd: Command %q: %w", c.Name, err)
	}
	if _, err := fmt.Fprintln(w); err != nil {
		return fmt.Errorf("cmd: writing Command %q separator: %w", c.Name, err)
	}
	return nil
}

// writeNumber writes the line of a number, nothing for a text of "" (see numberText).
func writeNumber(w io.Writer, key, text string) error {
	if text == "" {
		return nil
	}
	if _, err := fmt.Fprintf(w, "%s = %s\n", key, text); err != nil {
		return fmt.Errorf("cmd: writing %s: %w", key, err)
	}
	return nil
}

// quoteName writes a name between quotes. %q would write a character it does not
// print (the bytes of a name that is not valid UTF-8, a combining mark) as an escape,
// and the reader takes the escape as text; a name with no quote or line break
// is written as it is.
func quoteName(name string) string {
	if strings.ContainsAny(name, "\"\r\n") {
		return fmt.Sprintf("%q", name)
	}
	return `"` + name + `"`
}
