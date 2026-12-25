//go:build js && wasm

// Command wasm is the WASM entrypoint for the character library: thin
// syscall/js glue exposing character.LoadBytes to a browser (or any JS
// host) as a single global function, so a consumer can load a MUGEN/Ikemen
// character without a Go toolchain of its own.
//
// It carries no logic beyond argument conversion, calling LoadBytes, and
// marshaling the result to JSON — all real behavior lives in the root
// character package, which is unit-tested independently of this file (see
// .vibe/decisions/019-wasm-entrypoint-byte-buffer-loading-and-json-contract.md).
// This file's own behavior is instead verified by smoke.mjs, a Node.js
// script that loads the built module the way a real JS consumer would —
// syscall/js code cannot run under the plain `go test` toolchain.
package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"image/color"
	"runtime/debug"
	"syscall/js"

	character "github.com/openkakutou/character"
	"github.com/openkakutou/character/air"
	"github.com/openkakutou/character/cmd"
	guard "github.com/openkakutou/character/cmd/wasm/internal/guard"
	"github.com/openkakutou/character/cmd/wasm/internal/sheets"
	"github.com/openkakutou/character/cns"
	"github.com/openkakutou/character/zss"
	"github.com/openkakutou/sff"
)

// openSheets are the sheets openSff keeps.
var openSheets sheets.Store

func main() {
	globalName := "OpenKakutouCharacter"
	js.Global().Set(globalName, js.ValueOf(map[string]any{
		"load":           js.FuncOf(load),
		"loadCmd":        js.FuncOf(loadCmd),
		"resolveSprites": js.FuncOf(resolveSprites),
		"saveDef":        js.FuncOf(saveDef),
		"saveAir":        js.FuncOf(saveAir),
		"saveCns":        js.FuncOf(saveCns),
		"saveCmd":        js.FuncOf(saveCmd),
		"saveZss":        js.FuncOf(saveZss),
		"saveSff":        js.FuncOf(saveSff),
		"stateSpans":     js.FuncOf(stateSpans),
		"emptySff":       js.FuncOf(emptySff),
		"actionSpans":    js.FuncOf(actionSpans),
		"interpolate":    js.FuncOf(interpolate),
		"loadState":      js.FuncOf(loadState),
		"loadStates":     js.FuncOf(loadStates),
		"openSff":        js.FuncOf(openSff),
		"closeSff":       js.FuncOf(closeSff),
	}))

	// Registering js.FuncOf callbacks does not keep the Go runtime alive on
	// its own; block forever so OpenKakutouCharacter.load keeps working for
	// the lifetime of the page.
	select {}
}

// load is
// OpenKakutouCharacter.load(defBytes, airBytes, sffBytes, cnsBytes[, sndBytes[, cmdBytes[, stateFiles[, movelistFiles]]]])
// as seen from JS: each argument is a Uint8Array (or any JS value
// js.CopyBytesToGo accepts), holding that file's raw bytes; sffBytes can be a
// handle of openSff instead. sndBytes is
// optional — omitting it, or passing null/undefined, means "no sound data",
// exactly like an empty SoundFile (see .vibe/decisions/029) — so existing
// callers built against the previous 4-argument contract keep working
// unchanged. cmdBytes is optional the same way (null/undefined = no .cmd);
// a malformed one does not fail the load: the character JSON carries empty
// "commands" and a non-empty "commandError" (see .vibe/decisions/031).
// stateFiles is optional too (null/undefined = none): a JS object mapping each
// state file entry of the .def ([Files] st, stN, stcommon, as written there,
// .cns or .zss) to its Uint8Array. They are merged into the character JSON's
// "states" the way Ikemen GO compiles them (see .vibe/decisions/035); supply
// stcommon's bytes (usually the engine's common1.cns) under its entry text. A
// declared file left out, or that does not parse, is reported in the character
// JSON's "stateErrors" (and in its "scripts" entry for a .zss), not as a load
// failure (see .vibe/decisions/032). For a non-.zss entry that is not
// supplied, Ikemen GO's fallback loads "<entry>.zss": supply that script under
// the key "<entry>.zss" (e.g. "common1.cns.zss"), matching its on-disk name.
// movelistFiles is optional the same way: a JS object mapping each move list
// file the .def declares ("movelist", "movelistN", as written there) to its
// Uint8Array; a declared file left out is reported in that entry of the
// character JSON's "movelists" ("error"), not as a load failure. It always returns a JS object shaped
// { character: string|null, error: string|null } — exactly one of the two
// fields is non-null — never throws and never lets an internal panic escape
// to the JS caller.
func load(this js.Value, args []js.Value) any {
	return guard.Recover("load", func(err error) any { return result(nil, err) }, func() any {
		if len(args) < 4 {
			return result(nil, fmt.Errorf("OpenKakutouCharacter.load: expected at least 4 arguments (defBytes, airBytes, sffBytes, cnsBytes[, sndBytes[, cmdBytes[, stateFiles[, movelistFiles]]]]), got %d", len(args)))
		}

		defBytes, err := bytesFromJS(args[0])
		if err != nil {
			return result(nil, fmt.Errorf("OpenKakutouCharacter.load: defBytes: %w", err))
		}
		airBytes, err := bytesFromJS(args[1])
		if err != nil {
			return result(nil, fmt.Errorf("OpenKakutouCharacter.load: airBytes: %w", err))
		}
		sffBytes, err := sheetFromJS(args[2])
		if err != nil {
			return result(nil, fmt.Errorf("OpenKakutouCharacter.load: sffBytes: %w", err))
		}
		cnsBytes, err := bytesFromJS(args[3])
		if err != nil {
			return result(nil, fmt.Errorf("OpenKakutouCharacter.load: cnsBytes: %w", err))
		}

		var sndBytes []byte
		if len(args) >= 5 && !args[4].IsNull() && !args[4].IsUndefined() {
			sndBytes, err = bytesFromJS(args[4])
			if err != nil {
				return result(nil, fmt.Errorf("OpenKakutouCharacter.load: sndBytes: %w", err))
			}
		}

		var cmdBytes []byte
		if len(args) >= 6 && !args[5].IsNull() && !args[5].IsUndefined() {
			cmdBytes, err = bytesFromJS(args[5])
			if err != nil {
				return result(nil, fmt.Errorf("OpenKakutouCharacter.load: cmdBytes: %w", err))
			}
		}

		var stateFiles map[string][]byte
		if len(args) >= 7 && !args[6].IsNull() && !args[6].IsUndefined() {
			stateFiles, err = filesFromJS(args[6])
			if err != nil {
				return result(nil, fmt.Errorf("OpenKakutouCharacter.load: stateFiles: %w", err))
			}
		}

		var movelistFiles map[string][]byte
		if len(args) >= 8 && !args[7].IsNull() && !args[7].IsUndefined() {
			movelistFiles, err = filesFromJS(args[7])
			if err != nil {
				return result(nil, fmt.Errorf("OpenKakutouCharacter.load: movelistFiles: %w", err))
			}
		}

		c, err := character.LoadBytes(defBytes, airBytes, sffBytes, cnsBytes, sndBytes, cmdBytes, stateFiles, movelistFiles)
		if err != nil {
			return result(nil, err)
		}
		if len(args) >= 9 && args[8].Type() == js.TypeObject {
			c.LeaveOut(character.LeaveOut{
				Controllers: args[8].Get("controllers").Type() == js.TypeBoolean && !args[8].Get("controllers").Bool(),
				Sounds:      args[8].Get("sounds").Type() == js.TypeBoolean && !args[8].Get("sounds").Bool(),
			})
		}

		data, err := json.Marshal(c)
		if err != nil {
			return result(nil, fmt.Errorf("OpenKakutouCharacter.load: encoding result as JSON: %w", err))
		}

		return result(data, nil)
	})
}

// filesFromJS (for the state files and the move list files) converts a JS object mapping .def entry text to a
// Uint8Array into a Go map, returning a descriptive error if v is not an
// object or one of its values is not a byte array.
func filesFromJS(v js.Value) (files map[string][]byte, err error) {
	if v.Type() != js.TypeObject {
		return nil, fmt.Errorf("expected an object mapping .def entries to byte arrays, got %v", v)
	}
	keys := js.Global().Get("Object").Call("keys", v)
	files = make(map[string][]byte, keys.Length())
	for i := 0; i < keys.Length(); i++ {
		name := keys.Index(i).String()
		data, err := bytesFromJS(v.Get(name))
		if err != nil {
			return nil, fmt.Errorf("%q: %w", name, err)
		}
		files[name] = data
	}
	return files, nil
}

// bytesFromJS copies a JS Uint8Array-like value into a Go []byte via
// js.CopyBytesToGo, the standard syscall/js conversion. It returns a
// descriptive error instead of panicking if v is not a byte-array-like
// value (e.g. undefined, or missing a numeric "length").
func bytesFromJS(v js.Value) (b []byte, err error) {
	defer func() {
		if r := recover(); r != nil {
			b, err = nil, fmt.Errorf("expected a byte array, got %v (%v)", v, r)
		}
	}()

	length := v.Get("length").Int()
	buf := make([]byte, length)
	js.CopyBytesToGo(buf, v)
	return buf, nil
}

// result builds this module's { character, error } JS return shape.
// Exactly one field is ever non-null.
func result(characterJSON []byte, err error) map[string]any {
	if err != nil {
		return map[string]any{"character": nil, "error": err.Error()}
	}
	return map[string]any{"character": string(characterJSON), "error": nil}
}

// loadCmd is OpenKakutouCharacter.loadCmd(cmdBytes) as seen from JS:
// cmdBytes is a Uint8Array holding a .cmd file's raw bytes. It always
// returns a JS object shaped { commandFile: string|null, error: string|null
// } — exactly one of the two fields is non-null — never throws. Unlike
// load (which embeds the parsed .cmd in the character and reports problems
// non-fatally), this wraps character.ParseCmd directly and fails hard on a
// malformed file; commandFile
// is a JSON-encoded string of cmd.CommandFile (remap, defaults, commands,
// states), matching load's own string-payload convention. This is the
// read-path counterpart to saveCmd, letting a caller round-trip: parse ->
// edit -> saveCmd.
func loadCmd(this js.Value, args []js.Value) any {
	return guard.Recover("loadCmd", func(err error) any { return loadCmdResult(nil, err) }, func() any {
		if len(args) != 1 {
			return loadCmdResult(nil, fmt.Errorf("OpenKakutouCharacter.loadCmd: expected 1 argument (cmdBytes), got %d", len(args)))
		}

		cmdBytes, err := bytesFromJS(args[0])
		if err != nil {
			return loadCmdResult(nil, fmt.Errorf("OpenKakutouCharacter.loadCmd: cmdBytes: %w", err))
		}

		file, err := character.ParseCmd(cmdBytes)
		if err != nil {
			return loadCmdResult(nil, err)
		}

		data, err := json.Marshal(file)
		if err != nil {
			return loadCmdResult(nil, fmt.Errorf("OpenKakutouCharacter.loadCmd: encoding result as JSON: %w", err))
		}

		return loadCmdResult(data, nil)
	})
}

// loadCmdResult builds loadCmd's { commandFile, error } JS return shape.
// Exactly one field is ever non-null.
func loadCmdResult(commandFileJSON []byte, err error) map[string]any {
	if err != nil {
		return map[string]any{"commandFile": nil, "error": err.Error()}
	}
	return map[string]any{"commandFile": string(commandFileJSON), "error": nil}
}

// emptySff is OpenKakutouCharacter.emptySff(version): a sheet of no sprite, version 1 or 2, as a Uint8Array to
// start a sheet from with saveSff (empty bytes start a version 2 sheet). It returns { sheet, error }.
func emptySff(this js.Value, args []js.Value) any {
	return guard.Recover("emptySff", func(err error) any { return map[string]any{"sheet": nil, "error": err.Error()} }, func() any {
		if len(args) != 1 || args[0].Type() != js.TypeNumber {
			return map[string]any{"sheet": nil, "error": "OpenKakutouCharacter.emptySff: expected 1 argument (version, 1 or 2)"}
		}
		blank := character.EmptySff(args[0].Int())
		if blank == nil {
			return map[string]any{"sheet": nil, "error": fmt.Sprintf("OpenKakutouCharacter.emptySff: version %d is not 1 or 2", args[0].Int())}
		}
		out := js.Global().Get("Uint8Array").New(len(blank))
		js.CopyBytesToJS(out, blank)
		return map[string]any{"sheet": out, "error": nil}
	})
}

// stateSpans is OpenKakutouCharacter.stateSpans(bytes) as seen from JS: bytes is a Uint8Array holding a
// .cns or .cmd file (the bytes of the file, or those saveCns/saveCmd returned). It returns { spans, error }:
// spans is an array of cns.Span (kind, number, index, headerLine, startLine, endLine, 1-based and inclusive),
// null on error.
func stateSpans(this js.Value, args []js.Value) any {
	return guard.Recover("stateSpans", func(err error) any { return stateSpansResult(nil, err) }, func() any {
		if len(args) != 1 {
			return stateSpansResult(nil, fmt.Errorf("OpenKakutouCharacter.stateSpans: expected 1 argument (bytes), got %d", len(args)))
		}
		data, err := bytesFromJS(args[0])
		if err != nil {
			return stateSpansResult(nil, fmt.Errorf("OpenKakutouCharacter.stateSpans: bytes: %w", err))
		}
		spans, err := cns.StateSpans(data)
		if err != nil {
			return stateSpansResult(nil, err)
		}
		if spans == nil {
			spans = []cns.Span{}
		}
		raw, err := json.Marshal(spans)
		if err != nil {
			return stateSpansResult(nil, fmt.Errorf("OpenKakutouCharacter.stateSpans: encoding result as JSON: %w", err))
		}
		var plain any
		if err := json.Unmarshal(raw, &plain); err != nil {
			return stateSpansResult(nil, fmt.Errorf("OpenKakutouCharacter.stateSpans: %w", err))
		}
		return stateSpansResult(plain, nil)
	})
}

// actionSpans is OpenKakutouCharacter.actionSpans(bytes) as seen from JS: bytes is a Uint8Array holding an .air file.
// It returns { spans, error }: spans is an array of air.ActionSpan (number, index, headerLine, startLine, endLine,
// defaults and frames with the line of each frame and Clsn declaration, 1-based and inclusive), null on error.
func actionSpans(this js.Value, args []js.Value) any {
	return guard.Recover("actionSpans", func(err error) any { return stateSpansResult(nil, err) }, func() any {
		if len(args) != 1 {
			return stateSpansResult(nil, fmt.Errorf("OpenKakutouCharacter.actionSpans: expected 1 argument (bytes), got %d", len(args)))
		}
		data, err := bytesFromJS(args[0])
		if err != nil {
			return stateSpansResult(nil, fmt.Errorf("OpenKakutouCharacter.actionSpans: bytes: %w", err))
		}
		spans, err := air.ActionSpans(data)
		if err != nil {
			return stateSpansResult(nil, err)
		}
		raw, err := json.Marshal(spans)
		if err != nil {
			return stateSpansResult(nil, fmt.Errorf("OpenKakutouCharacter.actionSpans: encoding result as JSON: %w", err))
		}
		var plain any
		if err := json.Unmarshal(raw, &plain); err != nil {
			return stateSpansResult(nil, fmt.Errorf("OpenKakutouCharacter.actionSpans: %w", err))
		}
		return stateSpansResult(plain, nil)
	})
}

// loadState is OpenKakutouCharacter.loadState(bytes, number, format): the states of one state file that have the
// number, with their controllers, for an app that loaded the character with { controllers: false }. format is "cns"
// (a .cns or .st), "cmd" or "zss". It returns { states, blocks, error }: states is an array of cns.StateDef, blocks an
// array of zss.Block with their bodies, null on error.
func loadState(this js.Value, args []js.Value) any {
	failed := func(err error) any { return map[string]any{"states": nil, "blocks": nil, "error": err.Error()} }
	return guard.Recover("loadState", failed, func() any {
		if len(args) != 3 || args[1].Type() != js.TypeNumber || args[2].Type() != js.TypeString {
			return failed(fmt.Errorf("OpenKakutouCharacter.loadState: expected 3 arguments (bytes, number, format)"))
		}
		data, err := bytesFromJS(args[0])
		if err != nil {
			return failed(fmt.Errorf("OpenKakutouCharacter.loadState: bytes: %w", err))
		}
		states, blocks, err := character.StatesOfFile(args[2].String(), data, args[1].Int())
		if err != nil {
			return failed(err)
		}
		raw, err := json.Marshal(map[string]any{"states": states, "blocks": blocks})
		if err != nil {
			return failed(err)
		}
		var plain map[string]any
		if err := json.Unmarshal(raw, &plain); err != nil {
			return failed(err)
		}
		if plain["states"] == nil {
			plain["states"] = []any{}
		}
		if plain["blocks"] == nil {
			plain["blocks"] = []any{}
		}
		plain["error"] = nil
		return plain
	})
}

// loadStates is OpenKakutouCharacter.loadStates(defBytes, cnsBytes, cmdBytes, stateFiles[, options]): the states of a
// character's files with their controllers, without its animations, sprites and sounds. The arguments are those of load
// (cmdBytes and stateFiles can be null). It returns { states, error }: states is a JSON string of an object holding the
// fields stateDefs, commands, commandError, scripts, states and stateErrors of load's character, to put on it. With
// options { light: true } a controller holds triggers and triggerNumbers in place of triggers, triggerAll,
// triggerGroups and triggerLines (see character.CharacterStates.JSON).
func loadStates(this js.Value, args []js.Value) any {
	failed := func(err error) any { return map[string]any{"states": nil, "error": err.Error()} }
	return guard.Recover("loadStates", failed, func() any {
		if len(args) < 4 {
			return failed(fmt.Errorf("OpenKakutouCharacter.loadStates: expected at least 4 arguments (defBytes, cnsBytes, cmdBytes, stateFiles[, options]), got %d", len(args)))
		}
		defBytes, err := bytesFromJS(args[0])
		if err != nil {
			return failed(fmt.Errorf("OpenKakutouCharacter.loadStates: defBytes: %w", err))
		}
		cnsBytes, err := bytesFromJS(args[1])
		if err != nil {
			return failed(fmt.Errorf("OpenKakutouCharacter.loadStates: cnsBytes: %w", err))
		}
		var cmdBytes []byte
		if !args[2].IsNull() && !args[2].IsUndefined() {
			cmdBytes, err = bytesFromJS(args[2])
			if err != nil {
				return failed(fmt.Errorf("OpenKakutouCharacter.loadStates: cmdBytes: %w", err))
			}
		}
		var stateFiles map[string][]byte
		if !args[3].IsNull() && !args[3].IsUndefined() {
			stateFiles, err = filesFromJS(args[3])
			if err != nil {
				return failed(fmt.Errorf("OpenKakutouCharacter.loadStates: stateFiles: %w", err))
			}
		}
		// The call makes many small objects that all live to its end: with the
		// usual rhythm a third of its time is garbage collection that frees
		// nothing (.vibe/decisions/048).
		defer debug.SetGCPercent(debug.SetGCPercent(400))
		states, err := character.LoadStates(defBytes, cnsBytes, cmdBytes, stateFiles)
		if err != nil {
			return failed(err)
		}
		light := len(args) >= 5 && args[4].Type() == js.TypeObject && args[4].Get("light").Truthy()
		data, err := states.JSON(light)
		if err != nil {
			return failed(fmt.Errorf("OpenKakutouCharacter.loadStates: encoding result as JSON: %w", err))
		}
		return map[string]any{"states": string(data), "error": nil}
	})
}

// openSff is OpenKakutouCharacter.openSff(sffBytes): it copies a sheet into the module once and returns
// { sheet, error }, sheet being a number that load and resolveSprites take in place of the bytes until closeSff(sheet).
func openSff(this js.Value, args []js.Value) any {
	failed := func(err error) any { return map[string]any{"sheet": nil, "error": err.Error()} }
	return guard.Recover("openSff", failed, func() any {
		if len(args) != 1 {
			return failed(fmt.Errorf("OpenKakutouCharacter.openSff: expected 1 argument (sffBytes), got %d", len(args)))
		}
		data, err := bytesFromJS(args[0])
		if err != nil {
			return failed(fmt.Errorf("OpenKakutouCharacter.openSff: sffBytes: %w", err))
		}
		return map[string]any{"sheet": openSheets.Open(data), "error": nil}
	})
}

// closeSff is OpenKakutouCharacter.closeSff(sheet): it lets the sheet of openSff go. It returns { closed, error }:
// closed is false when no open sheet has that handle.
func closeSff(this js.Value, args []js.Value) any {
	failed := func(err error) any { return map[string]any{"closed": false, "error": err.Error()} }
	return guard.Recover("closeSff", failed, func() any {
		if len(args) != 1 || args[0].Type() != js.TypeNumber {
			return failed(fmt.Errorf("OpenKakutouCharacter.closeSff: expected 1 argument (sheet, a number openSff gave)"))
		}
		return map[string]any{"closed": openSheets.Close(args[0].Int()), "error": nil}
	})
}

// sheetFromJS is the bytes of a sheet given as a handle of openSff or as a byte array.
func sheetFromJS(v js.Value) ([]byte, error) {
	if v.Type() == js.TypeNumber {
		return openSheets.Get(v.Int())
	}
	return bytesFromJS(v)
}

// interpolate is OpenKakutouCharacter.interpolate(animationJSON, element, ticks): animationJSON is the JSON string of
// one air.Animation (as load gives it), element the index of the drawn frame, ticks the ticks spent in it. It returns
// { interpolation, error }: interpolation is { offsetX, offsetY, scaleX, scaleY, angle, blended, srcAlpha, dstAlpha },
// what the action's Interpolate directives add to that element (see air.Interpolate).
func interpolate(this js.Value, args []js.Value) any {
	failed := func(err error) any { return map[string]any{"interpolation": nil, "error": err.Error()} }
	return guard.Recover("interpolate", failed, func() any {
		if len(args) != 3 || args[0].Type() != js.TypeString || args[1].Type() != js.TypeNumber || args[2].Type() != js.TypeNumber {
			return failed(fmt.Errorf("OpenKakutouCharacter.interpolate: expected 3 arguments (animationJSON, element, ticks)"))
		}
		var animation air.Animation
		if err := json.Unmarshal([]byte(args[0].String()), &animation); err != nil {
			return failed(fmt.Errorf("OpenKakutouCharacter.interpolate: animationJSON: %w", err))
		}
		got := air.Interpolate(animation, args[1].Int(), args[2].Int())
		return map[string]any{"interpolation": map[string]any{
			"offsetX": got.OffsetX, "offsetY": got.OffsetY, "scaleX": got.ScaleX, "scaleY": got.ScaleY, "angle": got.Angle,
			"blended": got.Blended, "srcAlpha": got.SrcAlpha, "dstAlpha": got.DstAlpha,
		}, "error": nil}
	})
}

func stateSpansResult(spans any, err error) map[string]any {
	if err != nil {
		return map[string]any{"spans": nil, "error": err.Error()}
	}
	return map[string]any{"spans": spans, "error": nil}
}

// resolveSprites is
// OpenKakutouCharacter.resolveSprites(sffBytes, requests, overrideBytes) as
// seen from JS: sffBytes is a Uint8Array holding a .sff file's raw bytes
// (transferred once for the whole call, not once per sprite) or a handle of
// openSff, which transfers nothing; requests is
// an array of [group, image] number pairs; overrideBytes is an optional
// Uint8Array holding an external .act palette file — undefined or null
// means "use each sprite's own palette", any other value (including an
// empty Uint8Array) is decoded, and if invalid, reported as an error for
// every request in the batch rather than silently falling back. Returns
// one { pixels, width, height, error } object per request, in the same
// order — pixels is a flat, row-major RGBA byte buffer
// (width*height*4 bytes); on error, pixels/width/height are
// nil/0/0. Like load, this never throws and never leaves the module in a
// broken state after an error. See
// .vibe/decisions/020-wasm-sprite-pixel-resolution-batched-stateless-contract.md.
func resolveSprites(this js.Value, args []js.Value) any {
	return guard.Recover("resolveSprites", func(err error) any { return []any{spriteResult(nil, 0, 0, err)} }, func() any {
		if len(args) != 3 {
			return []any{spriteResult(nil, 0, 0, fmt.Errorf("OpenKakutouCharacter.resolveSprites: expected 3 arguments (sffBytes, requests, overrideBytes), got %d", len(args)))}
		}

		sffBytes, err := sheetFromJS(args[0])
		if err != nil {
			return []any{spriteResult(nil, 0, 0, fmt.Errorf("OpenKakutouCharacter.resolveSprites: sffBytes: %w", err))}
		}

		override, overrideErr := overridePaletteFromJS(args[2])

		n := args[1].Get("length").Int()
		r := bytes.NewReader(sffBytes)
		results := make([]any, n)
		for i := 0; i < n; i++ {
			if overrideErr != nil {
				results[i] = spriteResult(nil, 0, 0, fmt.Errorf("OpenKakutouCharacter.resolveSprites: overrideBytes: %w", overrideErr))
				continue
			}
			group, image, err := spriteRequestFromJS(args[1].Index(i))
			if err != nil {
				results[i] = spriteResult(nil, 0, 0, fmt.Errorf("OpenKakutouCharacter.resolveSprites: requests[%d]: %w", i, err))
				continue
			}
			pixels, width, height, err := sff.ResolveSpritePixels(r, group, image, override)
			results[i] = spriteResult(pixels, width, height, err)
		}
		return results
	})
}

// overridePaletteFromJS decodes v as an external .act palette override, or
// returns (nil, nil) when v is JS undefined/null — the two values a
// caller uses to mean "no override, use the sprite's own palette". Any
// other value, including an empty Uint8Array, is decoded via
// sff.DecodeExternalPalette and its own validation (wrong size, etc.)
// surfaces as err, never a silent fallback to no override.
func overridePaletteFromJS(v js.Value) (*sff.Palette, error) {
	if v.IsUndefined() || v.IsNull() {
		return nil, nil
	}
	b, err := bytesFromJS(v)
	if err != nil {
		return nil, err
	}
	p, err := sff.DecodeExternalPalette(b)
	if err != nil {
		return nil, err
	}
	return &p, nil
}

// spriteRequestFromJS reads one [group, image] pair from requests[i] as
// seen from JS. Returns a descriptive error instead of panicking if v is
// not a length-2 array-like value.
func spriteRequestFromJS(v js.Value) (group, image int, err error) {
	defer func() {
		if r := recover(); r != nil {
			group, image, err = 0, 0, fmt.Errorf("expected a [group, image] pair, got %v (%v)", v, r)
		}
	}()

	if length := v.Get("length").Int(); length != 2 {
		return 0, 0, fmt.Errorf("expected a [group, image] pair (length 2), got length %d", length)
	}
	return v.Index(0).Int(), v.Index(1).Int(), nil
}

// spriteResult builds this module's { pixels, width, height, error } JS
// return shape for one resolved sprite. On error, pixels/width/height are
// explicitly nil/0/0 rather than left undefined.
func spriteResult(pixels []color.RGBA, width, height int, err error) map[string]any {
	if err != nil {
		return map[string]any{"pixels": nil, "width": 0, "height": 0, "error": err.Error()}
	}
	return map[string]any{"pixels": rgbaToJS(pixels), "width": width, "height": height, "error": nil}
}

// saveDef is OpenKakutouCharacter.saveDef(originalDefBytes, editedInfoJSON)
// as seen from JS: originalDefBytes is a Uint8Array holding the .def
// file's previously loaded bytes (an empty array for a brand new
// character with no original file yet), editedInfoJSON is a JSON string
// matching character.LoadBytes's own CharacterInfo shape (name, author,
// spriteFile, animationFile, soundFile, commandFile, constantsFile,
// stateFiles, palettes, stateCommonFile) — the caller's current in-memory
// representation, edited or not. The JSON is applied onto the info parsed
// from originalDefBytes: a field absent from the JSON keeps its original
// value (so a caller that does not know a field, e.g. stateCommonFile, does
// not erase it), while an explicitly sent "" or [] clears it (see
// character.OverlayDefInfo). With an empty original the base is the zero value. Returns { bytes, error }: on success bytes is a
// Uint8Array of the serialized .def file — byte-exact to
// originalDefBytes when editedInfoJSON describes no real change, freshly
// generated text otherwise (see character.SerializeDef and
// .vibe/decisions/028-wasm-save-path-per-format-diff-or-serialize.md) —
// and error is null; on failure bytes is null and error is a descriptive
// string. Never throws.
func saveDef(this js.Value, args []js.Value) any {
	return guard.Recover("saveDef", func(err error) any { return saveResult(nil, err) }, func() any {
		if len(args) != 2 {
			return saveResult(nil, fmt.Errorf("OpenKakutouCharacter.saveDef: expected 2 arguments (originalDefBytes, editedInfoJSON), got %d", len(args)))
		}

		original, err := bytesFromJS(args[0])
		if err != nil {
			return saveResult(nil, fmt.Errorf("OpenKakutouCharacter.saveDef: originalDefBytes: %w", err))
		}

		info, err := character.OverlayDefInfo(original, []byte(args[1].String()))
		if err != nil {
			return saveResult(nil, fmt.Errorf("OpenKakutouCharacter.saveDef: %w", err))
		}

		out, err := character.SerializeDef(original, info)
		if err != nil {
			return saveResult(nil, err)
		}
		return saveResult(out, nil)
	})
}

// saveAir is OpenKakutouCharacter.saveAir(originalAirBytes,
// editedAnimationsJSON) as seen from JS: originalAirBytes is a Uint8Array
// holding the .air file's previously loaded bytes (empty for a brand new
// file), editedAnimationsJSON is a JSON string matching the array
// character.LoadBytes's own "animations" field already exposes. Same
// { bytes, error } contract, byte-exact-when-unmodified strategy, and
// never-throws guarantee as saveDef — see character.SerializeAir.
func saveAir(this js.Value, args []js.Value) any {
	return guard.Recover("saveAir", func(err error) any { return saveResult(nil, err) }, func() any {
		if len(args) != 2 {
			return saveResult(nil, fmt.Errorf("OpenKakutouCharacter.saveAir: expected 2 arguments (originalAirBytes, editedAnimationsJSON), got %d", len(args)))
		}

		original, err := bytesFromJS(args[0])
		if err != nil {
			return saveResult(nil, fmt.Errorf("OpenKakutouCharacter.saveAir: originalAirBytes: %w", err))
		}

		var animations []air.Animation
		if err := json.Unmarshal([]byte(args[1].String()), &animations); err != nil {
			return saveResult(nil, fmt.Errorf("OpenKakutouCharacter.saveAir: editedAnimationsJSON: %w", err))
		}

		out, err := character.SerializeAir(original, animations)
		if err != nil {
			return saveResult(nil, err)
		}
		return saveResult(out, nil)
	})
}

// saveCns is OpenKakutouCharacter.saveCns(originalCnsBytes,
// editedStateDefsJSON) as seen from JS: originalCnsBytes is a Uint8Array
// holding the .cns file's previously loaded bytes (empty for a brand new
// file), editedStateDefsJSON is a JSON string matching the array
// character.LoadBytes's own "stateDefs" field already exposes. Same
// { bytes, error } contract, byte-exact-when-unmodified strategy, and
// never-throws guarantee as saveDef — see character.SerializeCns.
func saveCns(this js.Value, args []js.Value) any {
	return guard.Recover("saveCns", func(err error) any { return saveResult(nil, err) }, func() any {
		if len(args) != 2 {
			return saveResult(nil, fmt.Errorf("OpenKakutouCharacter.saveCns: expected 2 arguments (originalCnsBytes, editedStateDefsJSON), got %d", len(args)))
		}

		original, err := bytesFromJS(args[0])
		if err != nil {
			return saveResult(nil, fmt.Errorf("OpenKakutouCharacter.saveCns: originalCnsBytes: %w", err))
		}

		var states []cns.StateDef
		if err := json.Unmarshal([]byte(args[1].String()), &states); err != nil {
			return saveResult(nil, fmt.Errorf("OpenKakutouCharacter.saveCns: editedStateDefsJSON: %w", err))
		}

		out, err := character.SerializeCns(original, states)
		if err != nil {
			return saveResult(nil, err)
		}
		return saveResult(out, nil)
	})
}

// saveCmd is OpenKakutouCharacter.saveCmd(originalCmdBytes,
// editedCommandFileJSON) as seen from JS: originalCmdBytes is a
// Uint8Array holding the .cmd file's previously loaded bytes (empty for a
// brand new file), editedCommandFileJSON is a JSON string matching
// cmd.CommandFile's own JSON shape (remap, defaults, commands, states —
// the "commands" field of load's character JSON, or loadCmd's result; a
// brand new file starts from a zero value). Same { bytes, error } contract, byte-exact-when-unmodified
// strategy, and never-throws guarantee as saveDef — see
// character.SerializeCmd.
func saveCmd(this js.Value, args []js.Value) any {
	return guard.Recover("saveCmd", func(err error) any { return saveResult(nil, err) }, func() any {
		if len(args) != 2 {
			return saveResult(nil, fmt.Errorf("OpenKakutouCharacter.saveCmd: expected 2 arguments (originalCmdBytes, editedCommandFileJSON), got %d", len(args)))
		}

		original, err := bytesFromJS(args[0])
		if err != nil {
			return saveResult(nil, fmt.Errorf("OpenKakutouCharacter.saveCmd: originalCmdBytes: %w", err))
		}

		var file cmd.CommandFile
		if err := json.Unmarshal([]byte(args[1].String()), &file); err != nil {
			return saveResult(nil, fmt.Errorf("OpenKakutouCharacter.saveCmd: editedCommandFileJSON: %w", err))
		}

		out, err := character.SerializeCmd(original, file)
		if err != nil {
			return saveResult(nil, err)
		}
		return saveResult(out, nil)
	})
}

// saveZss is OpenKakutouCharacter.saveZss(originalZssBytes,
// editedScriptJSON) as seen from JS: originalZssBytes is a Uint8Array
// holding the .zss file's previously loaded bytes (empty for a brand new
// file), editedScriptJSON is a JSON string matching zss.Script's own JSON
// shape (preamble, blocks — the baseline is "scripts[i].script" from
// load's character JSON, or a zero value for a brand new file). Same { bytes, error } contract,
// byte-exact-when-unmodified strategy, and never-throws guarantee as
// saveDef — see character.SerializeZss.
func saveZss(this js.Value, args []js.Value) any {
	return guard.Recover("saveZss", func(err error) any { return saveResult(nil, err) }, func() any {
		if len(args) != 2 {
			return saveResult(nil, fmt.Errorf("OpenKakutouCharacter.saveZss: expected 2 arguments (originalZssBytes, editedScriptJSON), got %d", len(args)))
		}

		original, err := bytesFromJS(args[0])
		if err != nil {
			return saveResult(nil, fmt.Errorf("OpenKakutouCharacter.saveZss: originalZssBytes: %w", err))
		}

		var script zss.Script
		if err := json.Unmarshal([]byte(args[1].String()), &script); err != nil {
			return saveResult(nil, fmt.Errorf("OpenKakutouCharacter.saveZss: editedScriptJSON: %w", err))
		}

		out, err := character.SerializeZss(original, script)
		if err != nil {
			return saveResult(nil, err)
		}
		return saveResult(out, nil)
	})
}

// spriteEditJSON is one entry of saveSff's edits array. pixels and palette
// are positions in the buffers array; the pixels themselves never go through JSON.
type spriteEditJSON struct {
	Kind    string `json:"kind"`
	Group   int    `json:"group"`
	Image   int    `json:"image"`
	Width   int    `json:"width"`
	Height  int    `json:"height"`
	AxisX   *int   `json:"axisX"`
	AxisY   *int   `json:"axisY"`
	Colors  string `json:"colors"`
	Pixels  *int   `json:"pixels"`
	Palette *int   `json:"palette"`
}

// saveSff is OpenKakutouCharacter.saveSff(originalSffBytes, editsJSON,
// buffers) as seen from JS: originalSffBytes is a Uint8Array holding the
// sprite sheet (v1 or v2) as it was loaded, editsJSON is a JSON string holding
// an array of edits applied in order, buffers is an array of Uint8Array that
// the edits point into (it may be omitted when no edit carries pixels).
// An edit is { kind: "add"|"replace"|"delete", group, image, width, height,
// axisX?, axisY?, colors: "rgba"|"indexed", pixels: n, palette?: n } where
// pixels and palette are positions in buffers: "rgba" is width*height*4
// straight-alpha bytes, "indexed" is width*height palette indices with a palette
// of 4-byte RGBA entries. A delete needs only kind, group and image. Same
// { bytes, error } contract and never-throws guarantee as saveDef; with an empty
// edits array bytes holds the original sheet — see character.SerializeSff and
// .vibe/decisions/040-a-sheet-is-written-again-from-its-edits.md.
func saveSff(this js.Value, args []js.Value) any {
	return guard.Recover("saveSff", func(err error) any { return saveResult(nil, err) }, func() any {
		if len(args) < 2 || len(args) > 3 {
			return saveResult(nil, fmt.Errorf("OpenKakutouCharacter.saveSff: expected 2 or 3 arguments (originalSffBytes, editsJSON[, buffers]), got %d", len(args)))
		}

		var entries []spriteEditJSON
		if err := json.Unmarshal([]byte(args[1].String()), &entries); err != nil {
			return saveResult(nil, fmt.Errorf("OpenKakutouCharacter.saveSff: editsJSON: %w", err))
		}

		var buffers js.Value
		if len(args) == 3 && !args[2].IsNull() && !args[2].IsUndefined() {
			buffers = args[2]
		}
		edits := make([]character.SpriteEdit, len(entries))
		for i, entry := range entries {
			edit, err := spriteEditFromJS(entry, buffers)
			if err != nil {
				return saveResult(nil, fmt.Errorf("OpenKakutouCharacter.saveSff: edit %d: %w", i, err))
			}
			edits[i] = edit
		}

		original, err := bytesFromJS(args[0])
		if err != nil {
			return saveResult(nil, fmt.Errorf("OpenKakutouCharacter.saveSff: originalSffBytes: %w", err))
		}

		out, err := character.SerializeSff(original, edits)
		if err != nil {
			return saveResult(nil, err)
		}
		return saveResult(out, nil)
	})
}

// spriteEditFromJS builds one edit, reading its pixel and palette buffers.
func spriteEditFromJS(entry spriteEditJSON, buffers js.Value) (character.SpriteEdit, error) {
	edit := character.SpriteEdit{
		Kind: entry.Kind, Group: entry.Group, Image: entry.Image, Width: entry.Width, Height: entry.Height,
		AxisX: entry.AxisX, AxisY: entry.AxisY, Colors: entry.Colors,
	}
	if entry.Pixels != nil {
		pixels, err := bufferFromJS(buffers, *entry.Pixels)
		if err != nil {
			return edit, fmt.Errorf("pixels: %w", err)
		}
		edit.Pixels = pixels
	}
	if entry.Palette != nil {
		palette, err := bufferFromJS(buffers, *entry.Palette)
		if err != nil {
			return edit, fmt.Errorf("palette: %w", err)
		}
		edit.Palette = palette
	}
	return edit, nil
}

// bufferFromJS copies buffers[index] to Go.
func bufferFromJS(buffers js.Value, index int) ([]byte, error) {
	if buffers.IsUndefined() || buffers.IsNull() {
		return nil, fmt.Errorf("buffer %d is named but no buffers array was given", index)
	}
	if index < 0 || index >= buffers.Length() {
		return nil, fmt.Errorf("buffer %d is outside the %d buffers given", index, buffers.Length())
	}
	return bytesFromJS(buffers.Index(index))
}

// saveResult builds every save* function's shared { bytes, error } JS
// return shape. Exactly one field is ever non-null. bytes is transferred
// as a Uint8Array, the same convention resolveSprites's pixel buffers
// already use, since the caller's next step is typically offering it as a
// browser download.
func saveResult(fileBytes []byte, err error) map[string]any {
	if err != nil {
		return map[string]any{"bytes": nil, "error": err.Error()}
	}
	arr := js.Global().Get("Uint8Array").New(len(fileBytes))
	js.CopyBytesToJS(arr, fileBytes)
	return map[string]any{"bytes": arr, "error": nil}
}

// rgbaToJS flattens a row-major []color.RGBA buffer into a flat, straight-
// alpha JS Uint8Array (width*height*4 bytes: R, G, B, A per pixel) —
// directly usable as new ImageData(pixels, width, height) by a caller.
func rgbaToJS(pixels []color.RGBA) js.Value {
	buf := make([]byte, len(pixels)*4)
	for i, p := range pixels {
		buf[i*4], buf[i*4+1], buf[i*4+2], buf[i*4+3] = p.R, p.G, p.B, p.A
	}
	arr := js.Global().Get("Uint8Array").New(len(buf))
	js.CopyBytesToJS(arr, buf)
	return arr
}
