---
date: 2026-12-24
status: accepted
---
# Where a state stands in its file, the `.def` save completed, and readers bounded by fuzzing

**Amends:** decision 041 — its limit "storyboards and move lists of a `.def` are not written by an edit" is lifted.

**Context:** Backlog items 089, 111, 062, 082, 090, 092, 094 (items 067 and 088 checked, see below).

**Decision:**
1. **`.def` save** (089): `Serialize` writes `mugenversion` and `ikemenversion`; `SerializeEdited` patches the versions, `intro.storyboard`/`ending.storyboard` (the `[Arcade]` section is indexed, and appended when the file has none) and the move lists (paired with the file's `movelist` lines in `CharacterInfo` order: a changed file is patched in place, a changed key writes the line again, extra ones are removed, new ones go after the last key of `[Files]`). `localcoord` stays read-only: a sent back value leaves the written line.
2. **State spans** (111): `cns.StateSpans(src)` and the WASM call `stateSpans(bytes)` return `{kind, number, index, headerLine, startLine, endLine}` for each block of a `.cns`, `.st` or `.cmd` file in file order, 1-based and inclusive: `preamble` (lines before the first header), `state` (a `[Statedef N]` with its `[State ...]` blocks) and `other` (any other closed bracket block, e.g. `[Command]`), so that the spans cover each line once. A block starts at the blank and comment-only lines just above its header (the trivia rule of `SerializeEdited`) and ends before the next block starts. A BOM is not a line; CRLF, LF and a lone CR end a line; a last line with no ending counts. The same call serves a `.cmd` (its `[Statedef -1]` states are `.cns` states; a `.cmd` with no such header has no span for its implicit state) and the bytes `saveCns` returns. The file name of each part of a state held in several files is the caller's: the call reads one file.
3. **Fuzz** (062): `FuzzDocument` in def, air, cns, cmd and zss reads arbitrary bytes and, when they read, requires `Serialize` and `SerializeEdited` of the unchanged model to give the bytes back. `verify.yml` runs each for 20 s. Found by hand-made pathological inputs: a `.zss` header that never closes copied the text again per line (40,000 lines: 26 s; now linear, 11 ms), and `trigger65536 = 1` filled 65,535 empty groups (3,000 controllers: 4.7 GB, 67 s; now a line more than 256 groups past the last group stays in `TriggerLines` and `Triggers` and not in `TriggerGroups`, since Ikemen GO never evaluates a group after a gap). The LCS tables of the edit paths stop at 4,000,000 cells and pair by position above (`air`, `cns`, `cmd`, `zss`, `internal/lineedit`).
4. **Trigger keys** (082): `Serialize` writes `triggerall` and the numbered keys the lines were read with when `TriggerLines` still match `Triggers`, text for text; when an editor changed `Triggers` it numbers them `trigger1..N`.
5. **One mapping** (090): `characterOf` builds the `.def` part of `Character` for the three loaders. **Shared edit helpers** (092): `internal/lineedit` holds `Align` and `Render`.
6. **Real files on CI** (094): Kung Fu Man's four text files and three Ikemen GO `.zss` files (licences in their README) are under `testdata/`; `CHARACTER_CORPUS_REQUIRED=1` turns the skips of the corpus tests into failures.

**Checked and not changed:**
- 067: already true (decisions 032, items 060 and 077).
- 088: still true; writing only the fields of `Written` would drop `ctrl = 0` and the others from a state an editor made (its `Written` is nil). It needs a decision on how an editor says "written".

**Measured:** `TestCorpus_StateSpansCoverTheFileAndSurviveAnEdit` (`CHARACTER_CORPUS_DIR`): 3,222 `.cns`, `.st` and `.cmd` files of the collection, spans cover every line once on all, 0 problems; 2,695 `.cns`/`.st` files had one controller of the middle state edited and saved with `SerializeCns`, and the text of every other state is the same in the saved file. A 40 s run of each fuzz target found no crash (the machine was loaded). The def measure with the new edits: see the CHANGELOG line and `save_measure_test.go` (move list changed, move list added, storyboard added: 0 refused, 0 read-back differences, bytes not UTF-8 lost 0).

**Limits kept, not hidden:**
- A new section appended to a file ends its last line with a line ending, which the measure counts as a changed line.
- The fuzz targets check the round trip, not memory: the bounds above came from timing pathological inputs.
