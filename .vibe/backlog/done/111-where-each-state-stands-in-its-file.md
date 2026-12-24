---
status: done
---
# Say on which lines each state stands in its file

## Description
character-editor (its item 034) wants to show a `.cns` state as the text the file has, comments included, beside the forms that edit it, as it already does for a `.zss` block (whose `Block.Body` is the text). For a `.cns` state the model keeps no text: `cns.StateDef` has its header fields and controllers, and the lines each state occupies are only known inside `cns/edit.go` (`stateSpan`, `ctrlSpan`, used by `SerializeEdited`). An editor that finds the lines itself would be a second `.cns` parser. The module must say where each state stands.

What the editor needs, and nothing more: for one file's original bytes, the list of its states in file order with the place of each, as a WASM call in the style of the others (`OpenKakutouCharacter.stateSpans(cnsBytes)` returning `{spans, error}`; bytes in, JSON out), also usable on the bytes `saveCns` returns, so that the text of an edited state is read from the saved file and not rebuilt:
- `number` (the Statedef number, as `StateDef.Number`) and `index` (its place among the file's states, since a number may be repeated);
- `headerLine`: the 1-based line of `[Statedef N]`;
- `startLine`: the first line that belongs to the state, `endLine`: the last (1-based, inclusive). A state ends where the next header begins; the comment and blank lines just above a header belong to the state they head (the rule `cns/edit.go` already uses for a state's leading trivia: say which, and keep the same);
- lines are counted as the file has them: a BOM does not count as a line, CRLF, LF and CR all end a line, a last line without an end of line still counts;
- the same call for the `[Statedef -1]` states of a `.cmd` (they are `cns.StateDef` in `cmd.CommandFile.States`), and for each part of a state that a character holds in several files (`State` has one part per defining file: give each part its file name with it).

Not asked: the text itself (the editor has the bytes), a way to write a state from text (a state edited as text is a later item), anything about `.zss` (its `Block.Body` already is the text).
🔒 MUST: MUGEN 1.0/1.1 and Ikemen GO, verified against Ikemen GO (roadmap decision 038): the lines are those of the file, not an interpretation of it.

## Acceptance Criteria
- [x] `stateSpans` gives each state's header line, first and last line, for a `.cns` and a `.cmd`, as described above
- [x] On real files of the collection (KFM, Takuma XIII, a Shift-JIS one, a CRLF one, one with a BOM), joining the spans' lines gives the file back, with no line in two states and no line lost between the first header and the end of the file
- [x] Called on the bytes of `saveCns` after an edit of one state, the spans of every other state keep their text as in the original
- [x] A file with no state, or text before the first header, gives an empty list or the lines of that text as a preamble span, said in the doc

## Notes
Done 2026-12-24 (decision 042): `cns.StateSpans` and the WASM call `stateSpans`; checked on the 3,222 `.cns`/`.st`/`.cmd` files of the collection.
