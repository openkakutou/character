#!/usr/bin/env node
// smoke.mjs is a Node.js verification harness for the WASM entrypoint built
// from this directory (see main.go) — it exercises the module the same way
// a browser consumer would (fetch/instantiate the .wasm, call the exposed
// global function, read back the result), without requiring an actual
// browser. It is not part of `go test` — syscall/js glue cannot run under
// the plain Go toolchain — and doubles as a minimal usage example for a JS
// consumer.
//
// Usage: node cmd/wasm/smoke.mjs [path/to/character.wasm]
// (defaults to ./character.wasm, relative to the repo root)

import { execSync } from "node:child_process";
import { readFileSync } from "node:fs";
import path from "node:path";
import { isDeepStrictEqual } from "node:util";
import { fileURLToPath } from "node:url";

const repoRoot = path.resolve(path.dirname(fileURLToPath(import.meta.url)), "..", "..");
const wasmPath = path.resolve(process.argv[2] || path.join(repoRoot, "character.wasm"));

const goroot = execSync("go env GOROOT").toString().trim();
const wasmExecPath = path.join(goroot, "lib", "wasm", "wasm_exec.js");

// wasm_exec.js defines a global `Go` constructor; importing it for its
// side effect is the same pattern used to load it in a browser <script> tag.
await import(`file://${wasmExecPath}`);

const go = new globalThis.Go();
const { instance } = await WebAssembly.instantiate(readFileSync(wasmPath), go.importObject);
go.run(instance); // does not return: keeps the Go runtime (and its registered functions) alive

function toUint8Array(relativePath) {
	return new Uint8Array(readFileSync(path.join(repoRoot, relativePath)));
}

function assert(condition, message) {
	if (!condition) {
		console.error(`FAIL: ${message}`);
		process.exitCode = 1;
	} else {
		console.log(`ok - ${message}`);
	}
}

const defBytes = new TextEncoder().encode("[Info]\nname = Smoke Test\nauthor = Someone\n");
const airBytes = toUint8Array("air/testdata/sample.air");
const sffBytes = toUint8Array("cmd/wasm/testdata/v1-basic.sff");
const cnsBytes = toUint8Array("cns/testdata/sample.cns");

// --- nominal path ---
const okResult = globalThis.OpenKakutouCharacter.load(defBytes, airBytes, sffBytes, cnsBytes);
assert(okResult.error === null, `nominal load reports no error (got: ${okResult.error})`);
assert(typeof okResult.character === "string", "nominal load returns a character JSON string");

const character = JSON.parse(okResult.character ?? "null");
assert(character?.name === "Smoke Test", `character name is "Smoke Test" (got: ${character?.name})`);
assert(character?.localCoordWidth === 320 && character?.localCoordHeight === 240, `character localcoord defaults to 320x240 (got: ${character?.localCoordWidth}x${character?.localCoordHeight})`);
assert(character?.author === "Someone", `character author is "Someone" (got: ${character?.author})`);
assert(Array.isArray(character?.animations) && character.animations.length === 2, "character has 2 animations");
assert(Array.isArray(character?.sprites) && character.sprites.length === 1, "character has 1 sprite group");
assert(Array.isArray(character?.stateDefs) && character.stateDefs.length === 3, "character has 3 state defs");
assert(Array.isArray(character?.animations?.[0]?.frames?.[0]?.clsn1), "a frame's empty clsn1 is an array, not null/undefined");

// --- backlog item 038: the rest of CharacterInfo's fields (unset in this
// fixture's .def, which has no [Files] section) must still be present in
// the JSON contract, empty/zero rather than missing or null ---
assert(character?.spriteFile === "", `unset spriteFile is an empty string (got: ${JSON.stringify(character?.spriteFile)})`);
assert(character?.animationFile === "", `unset animationFile is an empty string (got: ${JSON.stringify(character?.animationFile)})`);
assert(character?.soundFile === "", `unset soundFile is an empty string (got: ${JSON.stringify(character?.soundFile)})`);
assert(character?.commandFile === "", `unset commandFile is an empty string (got: ${JSON.stringify(character?.commandFile)})`);
assert(character?.constantsFile === "", `unset constantsFile is an empty string (got: ${JSON.stringify(character?.constantsFile)})`);
assert(Array.isArray(character?.stateFiles) && character.stateFiles.length === 0, "unset stateFiles is an empty array, not null");
assert(Array.isArray(character?.palettes) && character.palettes.length === 0, "unset palettes is an empty array, not null");

// --- backlog item 057: omitting sndBytes (the pre-existing 4-argument
// call shape) still works and reports no sounds, empty array not null ---
assert(Array.isArray(character?.sounds) && character.sounds.length === 0, "load without sndBytes: sounds is an empty array, not null");

// --- backlog item 059: .cmd wired into Character. Omitted cmdBytes gives an
// empty (non-null) commands object and no commandError ---
assert(character?.commands && Array.isArray(character.commands.commands) && character.commands.commands.length === 0, "load without cmdBytes: commands.commands is an empty array, not null");
assert(character?.commands && typeof character.commands.remap === "object" && character.commands.remap !== null, "load without cmdBytes: commands.remap is an object, not null");
assert(character?.commandError === undefined, "load without cmdBytes: no commandError");

const cmdBytes = toUint8Array("cmd/testdata/sample.cmd");
const cmdResult = globalThis.OpenKakutouCharacter.load(defBytes, airBytes, sffBytes, cnsBytes, null, cmdBytes);
assert(cmdResult.error === null, `load with cmdBytes reports no error (got: ${cmdResult.error})`);
const cmdCharacter = JSON.parse(cmdResult.character ?? "null");
assert(cmdCharacter?.commands?.commands?.length > 0, "load with cmdBytes: commands are populated");
assert(cmdCharacter?.commandError === undefined, "load with cmdBytes: no commandError");

// JSON/WASM boundary round trip: load's `commands` JSON fed back into saveCmd
// with the original bytes reproduces them byte-for-byte.
const cmdRoundTrip = globalThis.OpenKakutouCharacter.saveCmd(cmdBytes, JSON.stringify(cmdCharacter.commands));
assert(cmdRoundTrip.error === null, `load commands -> saveCmd reports no error (got: ${cmdRoundTrip.error})`);
assert(Buffer.from(cmdRoundTrip.bytes).equals(Buffer.from(cmdBytes)), "load commands -> saveCmd reproduces cmdBytes byte-for-byte");

// --- error path: malformed sff bytes ---
const errResult = globalThis.OpenKakutouCharacter.load(defBytes, airBytes, new TextEncoder().encode("garbage"), cnsBytes);
assert(errResult.character === null, "malformed sff bytes: character is null");
assert(typeof errResult.error === "string" && errResult.error.length > 0, `malformed sff bytes: error is a non-empty string (got: ${errResult.error})`);
assert(errResult.error.includes("sprite"), `malformed sff bytes: error identifies the sprite stage (got: ${errResult.error})`);

// --- error path: wrong argument count, must not crash the module ---
const argCountResult = globalThis.OpenKakutouCharacter.load(defBytes, airBytes);
assert(argCountResult.character === null, "missing arguments: character is null");
assert(typeof argCountResult.error === "string" && argCountResult.error.length > 0, "missing arguments: error is a non-empty string");

// The module must still respond correctly after an error — proves the
// earlier failures didn't leave the Go runtime in a broken state.
const afterErrorResult = globalThis.OpenKakutouCharacter.load(defBytes, airBytes, sffBytes, cnsBytes);
assert(afterErrorResult.error === null, "module still works after a prior error");

// --- backlog item 057: sound decoding via the optional 5th (sndBytes)
// argument. snd has no write path of its own, so a minimal, well-formed
// .snd v1 file is hand-built here the same way the Go test suite does
// (character/sound_test.go's buildV1SndFile/buildWAVFixture). ---

function buildWAV(channels, sampleRate, bitsPerSample, data) {
	const fmtChunk = new Uint8Array(16);
	const fmtView = new DataView(fmtChunk.buffer);
	fmtView.setUint16(0, 1, true); // PCM format tag
	fmtView.setUint16(2, channels, true);
	fmtView.setUint32(4, sampleRate, true);
	const blockAlign = (channels * bitsPerSample) / 8;
	fmtView.setUint32(8, sampleRate * blockAlign, true);
	fmtView.setUint16(12, blockAlign, true);
	fmtView.setUint16(14, bitsPerSample, true);

	const dataPadded = data.length % 2 === 1 ? new Uint8Array([...data, 0]) : data;
	const chunks = [
		new TextEncoder().encode("RIFF"),
		new Uint8Array(4), // filled in below
		new TextEncoder().encode("WAVE"),
		new TextEncoder().encode("fmt "),
		uint32LE(fmtChunk.length),
		fmtChunk,
		new TextEncoder().encode("data"),
		uint32LE(data.length),
		dataPadded,
	];
	const buf = concatUint8Arrays(chunks);
	new DataView(buf.buffer).setUint32(4, buf.length - 8, true);
	return buf;
}

function uint32LE(v) {
	const b = new Uint8Array(4);
	new DataView(b.buffer).setUint32(0, v, true);
	return b;
}

function concatUint8Arrays(arrays) {
	const total = arrays.reduce((sum, a) => sum + a.length, 0);
	const out = new Uint8Array(total);
	let offset = 0;
	for (const a of arrays) {
		out.set(a, offset);
		offset += a.length;
	}
	return out;
}

// buildV1Snd assembles a minimal, well-formed .snd v1 file from a list of
// { group, sample, payload } entries, chaining each subheader's
// NextSubHeaderOffset the way a real file does.
function buildV1Snd(entries) {
	const headerSize = 24;
	const header = new Uint8Array(headerSize);
	header.set(new TextEncoder().encode("ElecbyteSnd\x00"), 0);
	header.set([1, 0, 1, 0], 12);
	const headerView = new DataView(header.buffer);
	headerView.setUint32(16, entries.length, true);
	headerView.setUint32(20, headerSize, true);

	const offsets = [];
	let pos = headerSize;
	for (const e of entries) {
		offsets.push(pos);
		pos += 16 + e.payload.length;
	}

	const chunks = [header];
	entries.forEach((e, i) => {
		const sub = new Uint8Array(16);
		const subView = new DataView(sub.buffer);
		if (i + 1 < entries.length) {
			subView.setUint32(0, offsets[i + 1], true);
		}
		subView.setUint32(4, e.payload.length, true);
		subView.setUint32(8, e.group, true);
		subView.setUint32(12, e.sample, true);
		chunks.push(sub, e.payload);
	});

	return concatUint8Arrays(chunks);
}

const sndSamples = new Int16Array([50, -50, 4000, -4000]);
const sndRaw = new Uint8Array(sndSamples.buffer);
const sndBytes = buildV1Snd([{ group: 2, sample: 9, payload: buildWAV(1, 44100, 16, sndRaw) }]);

const soundLoadResult = globalThis.OpenKakutouCharacter.load(defBytes, airBytes, sffBytes, cnsBytes, sndBytes);
assert(soundLoadResult.error === null, `load with sndBytes reports no error (got: ${soundLoadResult.error})`);
const soundCharacter = JSON.parse(soundLoadResult.character ?? "null");
assert(Array.isArray(soundCharacter?.sounds) && soundCharacter.sounds.length === 1, `load with sndBytes has 1 sound group (got: ${JSON.stringify(soundCharacter?.sounds)})`);
assert(soundCharacter.sounds[0].index === 2, `sound group index is 2 (got: ${soundCharacter.sounds[0].index})`);
assert(soundCharacter.sounds[0].sounds.length === 1 && soundCharacter.sounds[0].sounds[0].sample === 9, "sound group has 1 sound with sample 9");
assert(
	JSON.stringify(soundCharacter.sounds[0].sounds[0].pcm) === JSON.stringify(Array.from(sndSamples)),
	`decoded PCM matches the original samples (got: ${JSON.stringify(soundCharacter.sounds[0].sounds[0].pcm)})`,
);

// null/undefined sndBytes are equivalent to omitting it entirely.
const soundNullResult = globalThis.OpenKakutouCharacter.load(defBytes, airBytes, sffBytes, cnsBytes, null);
assert(soundNullResult.error === null, `load with null sndBytes reports no error (got: ${soundNullResult.error})`);
const soundNullCharacter = JSON.parse(soundNullResult.character ?? "null");
assert(Array.isArray(soundNullCharacter?.sounds) && soundNullCharacter.sounds.length === 0, "load with null sndBytes has no sounds");

// malformed sndBytes is a hard error, naming the sound stage.
const soundErrorResult = globalThis.OpenKakutouCharacter.load(defBytes, airBytes, sffBytes, cnsBytes, new TextEncoder().encode("not a sound file"));
assert(soundErrorResult.character === null, "malformed sndBytes: character is null");
assert(typeof soundErrorResult.error === "string" && soundErrorResult.error.includes("sound"), `malformed sndBytes: error identifies the sound stage (got: ${soundErrorResult.error})`);

// The module must still respond correctly after a sound decoding error too.
const afterSoundErrorResult = globalThis.OpenKakutouCharacter.load(defBytes, airBytes, sffBytes, cnsBytes);
assert(afterSoundErrorResult.error === null, "module still works after a prior sndBytes error");

// --- resolveSprites: batched sprite pixel resolution (item 034) ---
// v1-basic.sff carries exactly one real sprite, at (group 0, image 0).

// --- nominal batch: one real sprite, one nonexistent (group, image) ---
const spritesResult = globalThis.OpenKakutouCharacter.resolveSprites(sffBytes, [[0, 0], [999, 999]], null);
assert(Array.isArray(spritesResult) && spritesResult.length === 2, "resolveSprites returns one result per request");

const [found, notFound] = spritesResult;
assert(found.error === null, `resolveSprites: real sprite reports no error (got: ${found.error})`);
assert(found.pixels instanceof Uint8Array, "resolveSprites: real sprite returns a pixel buffer");
assert(found.pixels.length === found.width * found.height * 4, "resolveSprites: pixel buffer length is width*height*4 (RGBA)");
assert(found.width > 0 && found.height > 0, `resolveSprites: real sprite has positive dimensions (got: ${found.width}x${found.height})`);

assert(notFound.pixels === null, "resolveSprites: nonexistent sprite returns null pixels");
assert(notFound.width === 0 && notFound.height === 0, "resolveSprites: nonexistent sprite reports 0x0 dimensions");
assert(typeof notFound.error === "string" && notFound.error.startsWith("sprite not found: "), `resolveSprites: nonexistent sprite error is distinguishable (got: ${notFound.error})`);

// --- external palette override recolors the sprite ---
const actBytes = toUint8Array("cmd/wasm/testdata/cyclops-v1-palette1.act");
const overriddenResult = globalThis.OpenKakutouCharacter.resolveSprites(sffBytes, [[0, 0]], actBytes);
assert(overriddenResult[0].error === null, `resolveSprites: override reports no error (got: ${overriddenResult[0].error})`);
const differs = overriddenResult[0].pixels.some((b, i) => b !== found.pixels[i]);
assert(differs, "resolveSprites: external palette override changes the resolved colors");

// --- undefined and null overrideBytes are equivalent to "no override" ---
const undefinedOverrideResult = globalThis.OpenKakutouCharacter.resolveSprites(sffBytes, [[0, 0]], undefined);
const nullOverrideResult = globalThis.OpenKakutouCharacter.resolveSprites(sffBytes, [[0, 0]], null);
assert(
	undefinedOverrideResult[0].pixels.every((b, i) => b === nullOverrideResult[0].pixels[i]),
	"resolveSprites: undefined and null overrideBytes produce identical output",
);
assert(
	nullOverrideResult[0].pixels.every((b, i) => b === found.pixels[i]),
	"resolveSprites: no override matches the sprite's own palette",
);

// --- an explicitly empty overrideBytes is an error, not a silent fallback ---
const emptyOverrideResult = globalThis.OpenKakutouCharacter.resolveSprites(sffBytes, [[0, 0]], new Uint8Array(0));
assert(emptyOverrideResult[0].pixels === null, "resolveSprites: empty overrideBytes returns null pixels");
assert(typeof emptyOverrideResult[0].error === "string" && emptyOverrideResult[0].error.length > 0, "resolveSprites: empty overrideBytes reports an error");

// --- malformed sffBytes: no throw, every request in the batch reports an error ---
const malformedBatchResult = globalThis.OpenKakutouCharacter.resolveSprites(new TextEncoder().encode("garbage"), [[0, 0]], null);
assert(malformedBatchResult[0].pixels === null, "resolveSprites: malformed sffBytes returns null pixels");
assert(typeof malformedBatchResult[0].error === "string" && malformedBatchResult[0].error.length > 0, "resolveSprites: malformed sffBytes reports an error");

// The module must still respond correctly after resolveSprites errors too.
const afterResolveErrorResult = globalThis.OpenKakutouCharacter.load(defBytes, airBytes, sffBytes, cnsBytes);
assert(afterResolveErrorResult.error === null, "module still works after a prior resolveSprites error");

// --- save*: write/serialize path (item 039) ---

// saveDef: no-edits round trip is byte-exact.
const editedInfo = { ...character, palettes: [], stateFiles: [] };
const saveDefNoEditsResult = globalThis.OpenKakutouCharacter.saveDef(defBytes, JSON.stringify(editedInfo));
assert(saveDefNoEditsResult.error === null, `saveDef (no edits) reports no error (got: ${saveDefNoEditsResult.error})`);
assert(saveDefNoEditsResult.bytes instanceof Uint8Array, "saveDef (no edits) returns a Uint8Array");
assert(
	new TextDecoder().decode(saveDefNoEditsResult.bytes) === new TextDecoder().decode(defBytes),
	"saveDef (no edits) is byte-identical to the original .def",
);

// saveDef: an unmodified .def with stcommon, edited info JSON WITHOUT stateCommonFile
// (what an editor that predates the field sends) stays byte-identical.
const stcommonDefBytes = new TextEncoder().encode("; my comment\n[Info]\nname = \"X\"\n\n[Files]\ncns = a.cns\nstcommon = common1.cns\nst = main.zss\n");
const legacyInfo = { name: "X", author: "", spriteFile: "", animationFile: "", soundFile: "", commandFile: "", constantsFile: "a.cns", stateFiles: ["main.zss"], palettes: [] };
const saveDefLegacyResult = globalThis.OpenKakutouCharacter.saveDef(stcommonDefBytes, JSON.stringify(legacyInfo));
assert(saveDefLegacyResult.error === null, `saveDef (stcommon, field absent) reports no error (got: ${saveDefLegacyResult.error})`);
assert(
	new TextDecoder().decode(saveDefLegacyResult.bytes ?? new Uint8Array(0)) === new TextDecoder().decode(stcommonDefBytes),
	"saveDef (stcommon, stateCommonFile absent from the edited JSON) is byte-identical to the original .def",
);

// The names and palettes the select screen and the lifebar use: load gives them, saveDef takes them back.
const selectDefText = '[Info]\nname = "A"\ndisplayname = "B"\nlifebarname = "C"\npal.defaults = 2, 1x ; p\n[State -1\n[Palette Keymap]\na = 3\nb = 0]\n';
const selectDefBytes = new TextEncoder().encode(selectDefText);
const selectLoad = globalThis.OpenKakutouCharacter.load(selectDefBytes, airBytes, sffBytes, cnsBytes);
assert(selectLoad.error === null, `load (.def with a broken section header) reports no error (got: ${selectLoad.error})`);
const selectInfo = JSON.parse(selectLoad.character ?? "{}");
assert(selectInfo.displayName === "B" && selectInfo.lifebarName === "C", "load gives displayName and lifebarName");
assert(JSON.stringify(selectInfo.palDefaults) === "[2,1]" && JSON.stringify(selectInfo.palKeymap) === '{"a":3,"b":0}', `load gives palDefaults and palKeymap (got: ${JSON.stringify([selectInfo.palDefaults, selectInfo.palKeymap])})`);
const selectSame = globalThis.OpenKakutouCharacter.saveDef(selectDefBytes, JSON.stringify(selectInfo));
assert(selectSame.error === null && new TextDecoder().decode(selectSame.bytes) === selectDefText, `saveDef (names and palettes, no edits) is byte-identical (got: ${selectSame.error})`);
const selectEdited = globalThis.OpenKakutouCharacter.saveDef(selectDefBytes, JSON.stringify({ palDefaults: [4], palKeymap: { a: 5 } }));
assert(
	selectEdited.error === null && new TextDecoder().decode(selectEdited.bytes) === selectDefText.replace("2, 1x", "4").replace("a = 3", "a = 5").replace("b = 0]\n", ""),
	`saveDef changes only the palettes sent (got: ${selectEdited.error})`,
);

// saveDef: an edit is reflected in the output.
const renamedInfo = { ...editedInfo, name: "Renamed via WASM" };
const saveDefEditedResult = globalThis.OpenKakutouCharacter.saveDef(defBytes, JSON.stringify(renamedInfo));
assert(saveDefEditedResult.error === null, `saveDef (edited) reports no error (got: ${saveDefEditedResult.error})`);
const savedDefText = new TextDecoder().decode(saveDefEditedResult.bytes);
assert(savedDefText.includes("Renamed via WASM"), "saveDef (edited) output contains the edited name");

// saveDef: malformed JSON returns a descriptive error instead of throwing.
const saveDefBadJSONResult = globalThis.OpenKakutouCharacter.saveDef(defBytes, "not json");
assert(saveDefBadJSONResult.bytes === null, "saveDef (malformed JSON) returns null bytes");
assert(typeof saveDefBadJSONResult.error === "string" && saveDefBadJSONResult.error.length > 0, "saveDef (malformed JSON) reports an error");

// saveAir: no-edits round trip is byte-exact, an edit is reflected.
const saveAirNoEditsResult = globalThis.OpenKakutouCharacter.saveAir(airBytes, JSON.stringify(character.animations));
assert(saveAirNoEditsResult.error === null, `saveAir (no edits) reports no error (got: ${saveAirNoEditsResult.error})`);
assert(
	new TextDecoder().decode(saveAirNoEditsResult.bytes) === new TextDecoder().decode(airBytes),
	"saveAir (no edits) is byte-identical to the original .air",
);

const editedAnimations = JSON.parse(JSON.stringify(character.animations));
assert(editedAnimations[0].loopStart !== 0, `test fixture sanity: original loopStart isn't already 0 (got: ${editedAnimations[0].loopStart})`);
editedAnimations[0].loopStart = 0;
const saveAirEditedResult = globalThis.OpenKakutouCharacter.saveAir(airBytes, JSON.stringify(editedAnimations));
assert(saveAirEditedResult.error === null, `saveAir (edited) reports no error (got: ${saveAirEditedResult.error})`);
assert(
	new TextDecoder().decode(saveAirEditedResult.bytes) !== new TextDecoder().decode(airBytes),
	"saveAir (edited) output differs from the original",
);

// saveCns: no-edits round trip is byte-exact, an edit is reflected.
const saveCnsNoEditsResult = globalThis.OpenKakutouCharacter.saveCns(cnsBytes, JSON.stringify(character.stateDefs));
assert(saveCnsNoEditsResult.error === null, `saveCns (no edits) reports no error (got: ${saveCnsNoEditsResult.error})`);
assert(
	new TextDecoder().decode(saveCnsNoEditsResult.bytes) === new TextDecoder().decode(cnsBytes),
	"saveCns (no edits) is byte-identical to the original .cns",
);

const editedStateDefs = JSON.parse(JSON.stringify(character.stateDefs));
editedStateDefs[0].ctrl = !editedStateDefs[0].ctrl;
const saveCnsEditedResult = globalThis.OpenKakutouCharacter.saveCns(cnsBytes, JSON.stringify(editedStateDefs));
assert(saveCnsEditedResult.error === null, `saveCns (edited) reports no error (got: ${saveCnsEditedResult.error})`);
assert(
	new TextDecoder().decode(saveCnsEditedResult.bytes) !== new TextDecoder().decode(cnsBytes),
	"saveCns (edited) output differs from the original",
);

// --- loadCmd: read/parse path (item 056) ---
// loadCmd is a standalone per-format entry point alongside `load`'s
// `commands` field; this exercises cmd bytes directly rather than through
// `character`.

// loadStates: what load gives of the state files, for a character loaded without its controllers.
const statesDefBytes = new TextEncoder().encode("[Info]\nname = S\n[Files]\ncns = a.cns\ncmd = a.cmd\nst = a.cns\nst1 = b.zss\nst2 = gone.cns\n");
const statesCmdBytes = new TextEncoder().encode('[Command]\nname = "a"\ncommand = a\n[Statedef -1]\n[State -1, x]\ntype = ChangeState\nvalue = 200\ntriggerall = 1\ntrigger1 = command = "a"\n');
const statesFiles = { "a.cns": cnsBytes, "b.zss": new TextEncoder().encode("[Statedef 900]\nx\n") };
const wholeLoad = globalThis.OpenKakutouCharacter.load(statesDefBytes, airBytes, sffBytes, cnsBytes, null, statesCmdBytes, statesFiles);
const bareLoad = globalThis.OpenKakutouCharacter.load(statesDefBytes, airBytes, sffBytes, cnsBytes, null, statesCmdBytes, statesFiles, null, { controllers: false });
const statesOnly = globalThis.OpenKakutouCharacter.loadStates(statesDefBytes, cnsBytes, statesCmdBytes, statesFiles);
assert(statesOnly.error === null, `loadStates reports no error (got: ${statesOnly.error})`);
const completed = Object.assign(JSON.parse(bareLoad.character), JSON.parse(statesOnly.states));
assert(isDeepStrictEqual(completed, JSON.parse(wholeLoad.character)), "load without the controllers + loadStates is load");
const lightStates = JSON.parse(globalThis.OpenKakutouCharacter.loadStates(statesDefBytes, cnsBytes, statesCmdBytes, statesFiles, { light: true }).states);
const lightController = lightStates.commands.states[0].controllers[0];
assert(JSON.stringify(lightController.triggerNumbers) === "[0,1]" && lightController.triggers.length === 2 && lightController.triggerLines === undefined, `loadStates (light) gives each trigger once (got: ${JSON.stringify(lightController)})`);
assert(globalThis.OpenKakutouCharacter.loadStates(statesDefBytes, cnsBytes, null, null).error === null, "loadStates takes null for no .cmd and no state file");
assert(typeof globalThis.OpenKakutouCharacter.loadStates(statesDefBytes).error === "string", "loadStates (missing arguments) reports an error");

// openSff / closeSff: a handle stands for the bytes of a sheet until it is closed.
const opened = globalThis.OpenKakutouCharacter.openSff(sffBytes);
assert(opened.error === null && typeof opened.sheet === "number", `openSff gives a handle (got: ${JSON.stringify(opened)})`);
const byHandle = globalThis.OpenKakutouCharacter.resolveSprites(opened.sheet, [[0, 0]], null);
const byBytes = globalThis.OpenKakutouCharacter.resolveSprites(sffBytes, [[0, 0]], null);
assert(byHandle[0].error === null && isDeepStrictEqual(byHandle, byBytes), "resolveSprites by handle gives what the bytes give");
assert(globalThis.OpenKakutouCharacter.load(statesDefBytes, airBytes, opened.sheet, cnsBytes, null, statesCmdBytes, statesFiles).character === wholeLoad.character, "load by handle gives what the bytes give");
assert(globalThis.OpenKakutouCharacter.closeSff(opened.sheet).closed === true && globalThis.OpenKakutouCharacter.closeSff(opened.sheet).closed === false, "closeSff closes a sheet once");
assert(/no open sheet/.test(globalThis.OpenKakutouCharacter.resolveSprites(opened.sheet, [[0, 0]], null)[0].error), "resolveSprites with a closed handle reports an error");

// loadCmd: a time written 0 is told from no time, and saveCmd leaves its line as it is.
const zeroCmdBytes = new TextEncoder().encode('[Command]\nname = "cpu7"\ncommand = y, x\ntime = 0]\n[Command]\nname = "b"\ncommand = b\n');
const zeroCommandFile = JSON.parse(globalThis.OpenKakutouCharacter.loadCmd(zeroCmdBytes).commandFile ?? "{}");
assert(zeroCommandFile.commands?.[0]?.time === 0 && zeroCommandFile.commands[0].zeroTime === true && zeroCommandFile.commands[1].zeroTime === undefined, "loadCmd says which command writes a time of 0");
const zeroCmdSaved = globalThis.OpenKakutouCharacter.saveCmd(zeroCmdBytes, JSON.stringify(zeroCommandFile));
assert(zeroCmdSaved.error === null && Buffer.from(zeroCmdSaved.bytes).equals(Buffer.from(zeroCmdBytes)), `saveCmd keeps a written zero byte-for-byte (got: ${zeroCmdSaved.error})`);

// loadCmd: nominal, MUGEN-style .cmd (explicit [Statedef -1], [Remap]).
const mugenCmdBytes = new TextEncoder().encode(
	`[Remap]\na = a\nb = b\n\n[Defaults]\ncommand.time = 15\ncommand.buffer.time = 1\n\n[Command]\nname = "QCF_a"\ncommand = ~D, DF, F, a\n\n[Statedef -1]\n\n[State -1, QCF Special]\ntype = ChangeState\nvalue = 1000\ntrigger1 = command = "QCF_a"\n`,
);
const loadMugenCmdResult = globalThis.OpenKakutouCharacter.loadCmd(mugenCmdBytes);
assert(loadMugenCmdResult.error === null, `loadCmd (MUGEN-style) reports no error (got: ${loadMugenCmdResult.error})`);
assert(typeof loadMugenCmdResult.commandFile === "string", "loadCmd (MUGEN-style) returns a commandFile JSON string");
const mugenCommandFile = JSON.parse(loadMugenCmdResult.commandFile ?? "null");
assert(mugenCommandFile?.remap?.a === "a" && mugenCommandFile?.remap?.b === "b", `loadCmd (MUGEN-style) parses [Remap] (got: ${JSON.stringify(mugenCommandFile?.remap)})`);
assert(mugenCommandFile?.defaults?.time === 15 && mugenCommandFile?.defaults?.bufferTime === 1, `loadCmd (MUGEN-style) parses [Defaults] (got: ${JSON.stringify(mugenCommandFile?.defaults)})`);
assert(Array.isArray(mugenCommandFile?.commands) && mugenCommandFile.commands.length === 1 && mugenCommandFile.commands[0].name === "QCF_a", `loadCmd (MUGEN-style) parses the [Command] section (got: ${JSON.stringify(mugenCommandFile?.commands)})`);
assert(Array.isArray(mugenCommandFile?.states) && mugenCommandFile.states.length === 1 && mugenCommandFile.states[0].number === -1, `loadCmd (MUGEN-style) links the Statedef -1 state (got: ${JSON.stringify(mugenCommandFile?.states)})`);

// loadCmd: Ikemen GO-style .cmd — omits the "[Statedef -1]" header entirely
// (cmd.Parse synthesizes it) and uses charge-input notation.
const ikemenCmdBytes = new TextEncoder().encode(
	`[Command]\nname = "charge_hs"\ncommand = ~$D, /$U, a+b~\ntime = 15\n\n[State -1, Charge Special]\ntype = ChangeState\nvalue = 2000\ntrigger1 = command = "charge_hs"\n`,
);
const loadIkemenCmdResult = globalThis.OpenKakutouCharacter.loadCmd(ikemenCmdBytes);
assert(loadIkemenCmdResult.error === null, `loadCmd (Ikemen-style) reports no error (got: ${loadIkemenCmdResult.error})`);
const ikemenCommandFile = JSON.parse(loadIkemenCmdResult.commandFile ?? "null");
assert(ikemenCommandFile?.commands?.[0]?.input === "~$D, /$U, a+b~", `loadCmd (Ikemen-style) preserves the charge input verbatim (got: ${ikemenCommandFile?.commands?.[0]?.input})`);
assert(Array.isArray(ikemenCommandFile?.states) && ikemenCommandFile.states.length === 1 && ikemenCommandFile.states[0].number === -1, `loadCmd (Ikemen-style) still synthesizes and links the implicit Statedef -1 (got: ${JSON.stringify(ikemenCommandFile?.states)})`);

// loadCmd: wrong argument count, must not crash the module.
const loadCmdArgCountResult = globalThis.OpenKakutouCharacter.loadCmd();
assert(loadCmdArgCountResult.commandFile === null, "loadCmd (missing argument) returns null commandFile");
assert(typeof loadCmdArgCountResult.error === "string" && loadCmdArgCountResult.error.length > 0, "loadCmd (missing argument) reports an error");

// loadCmd -> edit -> saveCmd round trip: the edited field persists, the
// rest is unchanged.
const roundTripEdited = JSON.parse(JSON.stringify(mugenCommandFile));
roundTripEdited.commands[0].name = "QCF_a_renamed";
const roundTripSaveResult = globalThis.OpenKakutouCharacter.saveCmd(mugenCmdBytes, JSON.stringify(roundTripEdited));
assert(roundTripSaveResult.error === null, `loadCmd -> saveCmd round trip reports no error (got: ${roundTripSaveResult.error})`);
const roundTripReloadResult = globalThis.OpenKakutouCharacter.loadCmd(roundTripSaveResult.bytes);
assert(roundTripReloadResult.error === null, `loadCmd -> saveCmd -> loadCmd round trip reports no error (got: ${roundTripReloadResult.error})`);
const roundTrippedCommandFile = JSON.parse(roundTripReloadResult.commandFile ?? "null");
assert(roundTrippedCommandFile?.commands?.[0]?.name === "QCF_a_renamed", `round trip: edited command name persists (got: ${roundTrippedCommandFile?.commands?.[0]?.name})`);
assert(roundTrippedCommandFile?.remap?.a === "a", "round trip: unedited fields (remap) are unchanged");

// A Shift-JIS name goes through JSON as U+FFFD: editing another command's time
// must still write the name back as the original bytes, and no other byte changes.
const sjisPrefix = Buffer.from('[Command]\nname = "');
const sjisName = Buffer.from([0x82, 0xa0]);
const sjisCmdBytes = new Uint8Array(
	Buffer.concat([sjisPrefix, sjisName, Buffer.from('"\ncommand = a\ntime = 1\n\n[Command]\nname = "b"\ncommand = b\ntime = 1\n')]),
);
const sjisLoaded = globalThis.OpenKakutouCharacter.loadCmd(sjisCmdBytes);
assert(sjisLoaded.error === null, `loadCmd (Shift-JIS name) reports no error (got: ${sjisLoaded.error})`);
const sjisEdited = JSON.parse(sjisLoaded.commandFile);
sjisEdited.commands[1].time = 2;
const sjisSaved = globalThis.OpenKakutouCharacter.saveCmd(sjisCmdBytes, JSON.stringify(sjisEdited));
assert(sjisSaved.error === null, `saveCmd (Shift-JIS name) reports no error (got: ${sjisSaved.error})`);
const sjisWant = Buffer.from(Buffer.from(sjisCmdBytes).toString("latin1").replace("command = b\ntime = 1", "command = b\ntime = 2"), "latin1");
assert(Buffer.from(sjisSaved.bytes).equals(sjisWant), "saveCmd (Shift-JIS name) changes the edited line only and keeps the name's bytes");

// A name the file cannot hold is an error naming the field, not a silent change.
const unreadable = JSON.parse(sjisLoaded.commandFile);
unreadable.commands[1].name = "two\nlines";
const unreadableResult = globalThis.OpenKakutouCharacter.saveCmd(sjisCmdBytes, JSON.stringify(unreadable));
assert(
	unreadableResult.bytes === null && typeof unreadableResult.error === "string" && unreadableResult.error.includes("commands[1].name"),
	`saveCmd (name with a line break) names the field in its error (got: ${unreadableResult.error})`,
);

// The module must still respond correctly after loadCmd errors too.
const afterLoadCmdErrorResult = globalThis.OpenKakutouCharacter.load(defBytes, airBytes, sffBytes, cnsBytes);
assert(afterLoadCmdErrorResult.error === null, "module still works after a prior loadCmd error");

// saveCmd is a standalone per-format entry point alongside `load`'s
// `commands` field; here the baseline is a fresh, empty original (a new
// command file).
const newCommandFile = { remap: {}, defaults: { time: 0, bufferTime: 0 }, commands: [{ name: "QCF_a", input: "~D, DF, F, a", time: 0, bufferTime: 0 }], states: [] };
const saveCmdNewResult = globalThis.OpenKakutouCharacter.saveCmd(new Uint8Array(0), JSON.stringify(newCommandFile));
assert(saveCmdNewResult.error === null, `saveCmd (new file) reports no error (got: ${saveCmdNewResult.error})`);
assert(new TextDecoder().decode(saveCmdNewResult.bytes).includes("QCF_a"), "saveCmd (new file) output contains the new command's name");

// saveZss: .zss is not on Character, so it has no load-side JSON to round-trip.
const zssBytes = new TextEncoder().encode("[Statedef 200; type: S; ctrl: 0;]\nif AnimElem = 1 {\n\tcallSuper{}\n}\n");
const parsedZssResult = { preamble: "", blocks: [{ kind: "Statedef", number: 200, headerParams: { type: "S", ctrl: "0" }, body: "if AnimElem = 1 {\n\tcallSuper{}\n}\n" }] };
const saveZssNoEditsResult = globalThis.OpenKakutouCharacter.saveZss(zssBytes, JSON.stringify(parsedZssResult));
assert(saveZssNoEditsResult.error === null, `saveZss (no edits) reports no error (got: ${saveZssNoEditsResult.error})`);
assert(
	new TextDecoder().decode(saveZssNoEditsResult.bytes) === new TextDecoder().decode(zssBytes),
	"saveZss (no edits) is byte-identical to the original .zss",
);

const editedZss = JSON.parse(JSON.stringify(parsedZssResult));
editedZss.blocks[0].headerParams.ctrl = "1";
const saveZssEditedResult = globalThis.OpenKakutouCharacter.saveZss(zssBytes, JSON.stringify(editedZss));
assert(saveZssEditedResult.error === null, `saveZss (edited) reports no error (got: ${saveZssEditedResult.error})`);
assert(
	new TextDecoder().decode(saveZssEditedResult.bytes) !== new TextDecoder().decode(zssBytes),
	"saveZss (edited) output differs from the original",
);

// saveCns: wrong argument count, must not crash the module.
const saveArgCountResult = globalThis.OpenKakutouCharacter.saveCns(cnsBytes);
assert(saveArgCountResult.bytes === null, "saveCns (missing argument) returns null bytes");
assert(typeof saveArgCountResult.error === "string" && saveArgCountResult.error.length > 0, "saveCns (missing argument) reports an error");

// --- backlog item 060: .zss scripts via the optional 7th (zssFiles)
// argument, an object mapping the .def entry text to its bytes ---
const zssDefBytes = new TextEncoder().encode("[Files]\nst = Test.zss\n");
const zssFixtureBytes = toUint8Array("cmd/wasm/testdata/test.zss");
const zssResult = globalThis.OpenKakutouCharacter.load(zssDefBytes, airBytes, sffBytes, cnsBytes, null, null, { "Test.zss": zssFixtureBytes });
assert(zssResult.error === null, `load with zssFiles reports no error (got: ${zssResult.error})`);
const zssCharacter = JSON.parse(zssResult.character ?? "null");
assert(zssCharacter?.scripts?.[0]?.script?.blocks?.length > 0, "load with zssFiles: scripts[0] has blocks");
assert(zssCharacter?.scripts?.[0]?.error === undefined, "load with zssFiles: scripts[0] has no error");
assert(zssCharacter?.scripts?.[0]?.file === "Test.zss", `load with zssFiles: scripts[0].file is Test.zss (got: ${zssCharacter?.scripts?.[0]?.file})`);
assert(Array.isArray(character?.scripts) && character.scripts.length === 0, "load without zssFiles on a .zss-less .def: scripts is an empty array");

const zssMissingResult = globalThis.OpenKakutouCharacter.load(zssDefBytes, airBytes, sffBytes, cnsBytes);
assert(zssMissingResult.error === null, "declared .zss not supplied does not fail the load");
const zssMissingCharacter = JSON.parse(zssMissingResult.character ?? "null");
assert(typeof zssMissingCharacter?.scripts?.[0]?.error === "string" && zssMissingCharacter.scripts[0].error.length > 0, "declared .zss not supplied: scripts[0].error is a non-empty string");

const zssBadArgResult = globalThis.OpenKakutouCharacter.load(zssDefBytes, airBytes, sffBytes, cnsBytes, null, null, 42);
assert(zssBadArgResult.character === null && typeof zssBadArgResult.error === "string", "malformed zssFiles argument returns an error");

// --- backlog item 073: Ikemen GO move lists via the optional 8th
// (movelistFiles) argument, an object mapping the .def value to its bytes ---
const movelistDefBytes = new TextEncoder().encode("[Files]\nmovelist = help/en.txt\nmovelist1 = fr.txt\n");
const movelistTextBytes = toUint8Array("testdata/movelist/movelist.txt");
const movelistResult = globalThis.OpenKakutouCharacter.load(movelistDefBytes, airBytes, sffBytes, cnsBytes, null, null, null, { "help/en.txt": movelistTextBytes });
assert(movelistResult.error === null, `load with movelistFiles reports no error (got: ${movelistResult.error})`);
const movelistCharacter = JSON.parse(movelistResult.character ?? "null");
assert(movelistCharacter?.movelists?.length === 2, "load with movelistFiles: two movelists entries");
assert(movelistCharacter?.movelists?.[0]?.key === "movelist" && movelistCharacter.movelists[0].index === 0, "load with movelistFiles: movelists[0] is key movelist, index 0");
assert(movelistCharacter?.movelists?.[0]?.text?.startsWith("Special Moves\r\n"), "load with movelistFiles: movelists[0].text kept as written, byte order mark removed");
assert(movelistCharacter?.movelists?.[0]?.error === undefined, "load with movelistFiles: movelists[0] has no error");
assert(movelistCharacter?.movelists?.[1]?.index === 1 && typeof movelistCharacter.movelists[1].error === "string" && movelistCharacter.movelists[1].error.length > 0, "declared move list not supplied: movelists[1].error is set without failing the load");
assert(Array.isArray(character?.movelists) && character.movelists.length === 0, "load on a .def without movelist keys: movelists is an empty array");

const movelistBadArgResult = globalThis.OpenKakutouCharacter.load(movelistDefBytes, airBytes, sffBytes, cnsBytes, null, null, null, 42);
assert(movelistBadArgResult.character === null && typeof movelistBadArgResult.error === "string", "malformed movelistFiles argument returns an error");

// 3D character: a .def with model and no sprite, an .air mixing Pose3D and sprite frames, no .sff.
const model3dDef = toUint8Array("testdata/char3d/hero.def");
const model3dAir = toUint8Array("testdata/char3d/hero.air");
const model3dResult = globalThis.OpenKakutouCharacter.load(model3dDef, model3dAir, new Uint8Array(0), new Uint8Array(0));
assert(model3dResult.error === null, `load of a 3D character (no sff) reports no error (got: ${model3dResult.error})`);
const character3d = JSON.parse(model3dResult.character ?? "null");
assert(character3d?.model === "hero.glb", `3D character model is "hero.glb" (got: ${character3d?.model})`);
const frames3d = character3d?.animations?.[0]?.frames ?? [];
assert(frames3d[0]?.pose?.clip === "kick_light" && frames3d[0]?.pose?.tick === 0 && frames3d[0]?.time === 2, "a Pose3D frame exposes pose {clip, tick} and time");
assert(frames3d[3]?.pose === undefined && frames3d[3]?.group === 0, "a sprite frame of the same action has no pose");
const save3dNoEdits = globalThis.OpenKakutouCharacter.saveAir(model3dAir, JSON.stringify(character3d.animations));
assert(
	save3dNoEdits.error === null && new TextDecoder().decode(save3dNoEdits.bytes) === new TextDecoder().decode(model3dAir),
	"saveAir (3D, no edits) is byte-identical to the original .air",
);
const edited3d = JSON.parse(JSON.stringify(character3d.animations));
edited3d[0].frames[1].pose.tick = 6;
const save3dEdited = globalThis.OpenKakutouCharacter.saveAir(model3dAir, JSON.stringify(edited3d));
assert(
	save3dEdited.error === null && new TextDecoder().decode(save3dEdited.bytes).includes("Pose3D: kick_light, 6, 3\n"),
	"saveAir (3D, edited pose) writes the edited Pose3D line",
);
edited3d[0].frames[1].pose.clip = "a;b";
const save3dInvalid = globalThis.OpenKakutouCharacter.saveAir(model3dAir, JSON.stringify(edited3d));
assert(save3dInvalid.bytes === null && typeof save3dInvalid.error === "string", "saveAir (3D, invalid clip) returns an error");

// --- saveSff: sprite edits written into a sheet (item 110) ---
const saveSff = (sheet, edits, buffers) => globalThis.OpenKakutouCharacter.saveSff(sheet, JSON.stringify(edits), buffers);
const sheetV2 = toUint8Array("cmd/wasm/testdata/v2-basic.sff");
const sameBytes = (a, b) => a.length === b.length && a.every((v, i) => v === b[i]);
const rgbaOf = (sheet, group, image) => {
	const r = globalThis.OpenKakutouCharacter.resolveSprites(sheet, [[group, image]], null)[0];
	return r.error === null ? { w: r.width, h: r.height, px: Array.from(r.pixels) } : { error: r.error };
};

for (const [label, sheet] of [["v1", sffBytes], ["v2", sheetV2]]) {
	const unchanged = saveSff(sheet, []);
	assert(unchanged.error === null && sameBytes(unchanged.bytes, sheet), `saveSff (${label}) with no edit returns the original bytes`);

	const red = [255, 0, 0, 255];
	const blue = [0, 0, 255, 255];
	const clear = [0, 0, 0, 0];
	const added = saveSff(
		sheet,
		[{ kind: "add", group: 7, image: 1, width: 3, height: 1, axisX: 5, axisY: 6, colors: "rgba", pixels: 0 }],
		[new Uint8Array([...red, ...clear, ...blue])],
	);
	assert(added.error === null && added.bytes instanceof Uint8Array, `saveSff (${label}) adds a sprite (got: ${added.error})`);
	const shown = rgbaOf(added.bytes, 7, 1);
	assert(shown.w === 3 && shown.px.join() === [...red, ...clear, ...blue].join(), `saveSff (${label}): the added sprite shows the pixels sent (got: ${JSON.stringify(shown)})`);
	assert(JSON.stringify(rgbaOf(added.bytes, 0, 0)) === JSON.stringify(rgbaOf(sheet, 0, 0)), `saveSff (${label}): the other sprite shows what it did`);
	const withAxis = JSON.parse(globalThis.OpenKakutouCharacter.load(defBytes, airBytes, added.bytes, cnsBytes).character);
	const addedMeta = withAxis.sprites.flatMap((g) => g.sprites).find((sp) => sp.group === 7 && sp.image === 1);
	assert(addedMeta?.axisX === 5 && addedMeta?.axisY === 6, `saveSff (${label}): the added sprite keeps the axis sent (got: ${JSON.stringify(addedMeta)})`);

	// sprite (0,0) is drawn with a palette a palette file replaces: it takes a colour of that palette
	const own = rgbaOf(sheet, 0, 0).px;
	let first = 0;
	while (first < own.length && own[first + 3] === 0) first += 4;
	const ownColour = own.slice(first, first + 4);
	const replaced = saveSff(sheet, [{ kind: "replace", group: 0, image: 0, width: 1, height: 1, colors: "rgba", pixels: 0 }], [new Uint8Array(ownColour)]);
	assert(replaced.error === null && rgbaOf(replaced.bytes, 0, 0).px.join() === ownColour.join(), `saveSff (${label}) replaces a sprite (got: ${replaced.error})`);
	const refused = saveSff(sheet, [{ kind: "replace", group: 0, image: 0, width: 1, height: 1, colors: "rgba", pixels: 0 }], [new Uint8Array([1, 2, 3, 255])]);
	assert(refused.bytes === null && refused.error.includes("(group 0, image 0)"), `saveSff (${label}) refuses colours that are not the palette's for a sprite a palette file reaches (got: ${refused.error})`);

	const deleted = saveSff(sheet, [{ kind: "delete", group: 0, image: 0 }]);
	assert(deleted.error === null && rgbaOf(deleted.bytes, 0, 0).error?.includes("sprite not found"), `saveSff (${label}) deletes a sprite (got: ${deleted.error})`);

	const unknown = saveSff(sheet, [{ kind: "delete", group: 9, image: 9 }]);
	assert(unknown.bytes === null && unknown.error.includes("(group 9, image 9)"), `saveSff (${label}) names the sprite it cannot find (got: ${unknown.error})`);
	const noBuffer = saveSff(sheet, [{ kind: "add", group: 7, image: 2, width: 1, height: 1, colors: "rgba", pixels: 3 }], []);
	assert(noBuffer.bytes === null && noBuffer.error.includes("buffer 3"), `saveSff (${label}) refuses a buffer that is not there (got: ${noBuffer.error})`);
}
const badSheetArgs = globalThis.OpenKakutouCharacter.saveSff(sffBytes);
assert(badSheetArgs.bytes === null && typeof badSheetArgs.error === "string", "saveSff with one argument returns an error");

// A panic inside a call comes back as that call's documented result shape,
// not `undefined`: a `requests` argument without `length` makes resolveSprites
// panic.
const panicked = globalThis.OpenKakutouCharacter.resolveSprites(sffBytes, undefined, null);
assert(
	Array.isArray(panicked) && panicked.length === 1 && panicked[0].pixels === null && panicked[0].width === 0 && panicked[0].height === 0,
	"a panicking resolveSprites still returns a per-request result array",
);
assert(
	typeof panicked?.[0]?.error === "string" && panicked[0].error.includes("OpenKakutouCharacter.resolveSprites") && panicked[0].error.includes("panic"),
	`a panicking resolveSprites names the call and the panic in its error (got: ${panicked?.[0]?.error})`,
);

// The module must still respond correctly after the save* calls above too.
const afterSaveResult = globalThis.OpenKakutouCharacter.load(defBytes, airBytes, sffBytes, cnsBytes);
assert(afterSaveResult.error === null, "module still works after the save* calls");

// stateSpans: the states of a .cns file with their lines; bad input is reported, not thrown.
const spansResult = globalThis.OpenKakutouCharacter.stateSpans(cnsBytes);
assert(spansResult.error === null && Array.isArray(spansResult.spans) && spansResult.spans.filter((s) => s.kind === "state").length === character.stateDefs.length,
	`stateSpans gives one span per state (got ${JSON.stringify(spansResult).slice(0, 120)})`);
const lineCount = new TextDecoder().decode(cnsBytes).replace(/\n$/, "").split("\n").length;
assert(spansResult.spans[spansResult.spans.length - 1].endLine === lineCount, "the last span ends on the last line of the file");
assert(globalThis.OpenKakutouCharacter.stateSpans().error !== null, "stateSpans without an argument reports an error");

// saveSff from nothing: empty bytes start a version 2 sheet, emptySff(1) a version 1 sheet; the only sprite can go.
{
	const px = new Uint8Array([200, 10, 10, 255, 10, 200, 10, 255]);
	const edits = [{ kind: "add", group: 0, image: 0, width: 2, height: 1, colors: "rgba", pixels: 0 }];
	const fromNothing = saveSff(new Uint8Array(0), edits, [px]);
	assert(fromNothing.error === null && fromNothing.bytes[15] === 2, `saveSff from empty bytes gives a version 2 sheet (got: ${fromNothing.error})`);
	const blank1 = globalThis.OpenKakutouCharacter.emptySff(1);
	assert(blank1.error === null && blank1.sheet[15] === 1, "emptySff(1) is a version 1 sheet");
	const v1 = saveSff(blank1.sheet, edits, [px]);
	assert(v1.error === null && v1.bytes[15] === 1, `saveSff from emptySff(1) gives a version 1 sheet (got: ${v1.error})`);
	const emptied = saveSff(v1.bytes, [{ kind: "delete", group: 0, image: 0 }], []);
	assert(emptied.error === null, `saveSff deleting the only sprite gives an empty sheet (got: ${emptied.error})`);
	assert(globalThis.OpenKakutouCharacter.emptySff(3).error !== null, "emptySff(3) reports an error");
}

// actionSpans: the lines of each action of an .air file, with those of its frames.
const airSpans = globalThis.OpenKakutouCharacter.actionSpans(airBytes);
assert(airSpans.error === null && Array.isArray(airSpans.spans) && airSpans.spans.length > 0 && airSpans.spans[0].frames.length > 0 && airSpans.spans[0].frames[0].line > airSpans.spans[0].headerLine,
	`actionSpans gives the frames of each action (got ${JSON.stringify(airSpans).slice(0, 120)})`);
assert(globalThis.OpenKakutouCharacter.actionSpans().error !== null, "actionSpans without an argument reports an error");
// stateSpans names the controllers of a state
const withControllers = globalThis.OpenKakutouCharacter.stateSpans(cnsBytes).spans.find((s) => s.kind === "state" && s.controllers);
assert(withControllers !== undefined && withControllers.controllers[0].headerLine > withControllers.headerLine, "stateSpans gives the line of each controller of a state");

// interpolate: what the Interpolate directives of an action add to an element, and that load keeps the lists.
const fly = { number: 1, loopStart: 0, interpolateOffset: [1], frames: [
	{ group: 0, image: 0, x: -640, y: -640, time: 10, flip: "", blend: "", clsn1: [], clsn2: [] },
	{ group: 0, image: 0, x: 0, y: 0, time: 32, flip: "", blend: "", clsn1: [], clsn2: [] }] };
const halfway = globalThis.OpenKakutouCharacter.interpolate(JSON.stringify(fly), 0, 5);
assert(halfway.error === null && halfway.interpolation.offsetX === 320 && halfway.interpolation.offsetY === 320, `interpolate moves the offset halfway at tick 5 of 10 (got ${JSON.stringify(halfway)})`);
assert(globalThis.OpenKakutouCharacter.interpolate("{}", "x", 0).error !== null, "interpolate reports bad arguments");
const airWithDirective = new TextEncoder().encode("[Begin Action 5]\nInterpolate Offset\n0,0, -640,-640, 10\n0,1, 0,0, 32\n");
const savedAir = globalThis.OpenKakutouCharacter.saveAir(airWithDirective, JSON.stringify([fly]));
assert(savedAir.error === null && new TextDecoder().decode(savedAir.bytes).includes("Interpolate Offset"), `saveAir writes the Interpolate lines (got: ${savedAir.error})`);

// load with { controllers: false, sounds: false } leaves the controllers out, loadState gives one state's back.
const light = globalThis.OpenKakutouCharacter.load(defBytes, airBytes, sffBytes, cnsBytes, null, null, null, null, { controllers: false, sounds: false });
assert(light.error === null, `load with options works (got: ${light.error})`);
const lightCharacter = JSON.parse(light.character);
const fullCharacter = JSON.parse(okResult.character);
assert(light.character.length < okResult.character.length, "load with controllers:false is smaller than the full load");
const withCount = lightCharacter.stateDefs.find((s) => s.controllerCount > 0);
const fullState = fullCharacter.stateDefs.find((s) => s.number === withCount?.number);
assert(withCount !== undefined && withCount.controllers.length === 0 && fullState.controllers.length === withCount.controllerCount, "a state keeps controllerCount when its controllers are left out");
const oneState = globalThis.OpenKakutouCharacter.loadState(cnsBytes, withCount.number, "cns");
assert(oneState.error === null && oneState.states.length >= 1 && oneState.states[0].controllers.length === withCount.controllerCount, `loadState gives the controllers of one state (got: ${oneState.error})`);
assert(globalThis.OpenKakutouCharacter.loadState(cnsBytes, 0, "png").error !== null, "loadState refuses an unknown format");

if (process.exitCode) {
	console.error("\nsmoke test FAILED");
} else {
	console.log("\nsmoke test passed");
}
process.exit(process.exitCode ?? 0);
