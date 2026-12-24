---
date: 2026-12-24
status: accepted
---
# A save is measured for added and removed elements, and `.zss` takes the same care

**Amends:** decision 039 — its limits "`.zss` is not covered" and "the characters an editor types are written as UTF-8 in a file that is Shift-JIS elsewhere" are lifted in part; the `.air` regeneration cases it left are patched in place.

**Context:** Backlog item 109. Item 108 measured one edit of a value per file (decision 039). Not measured: a frame, an animation, a command or a controller added or removed; a `.def` key added; `.st` files; `.zss` files (no restore of Shift-JIS bytes, no read-back). Read from the code, an `.air` action was still written again whole (comments, Interpolate lines and Clsn defaults gone) for several `Loopstart` markers, stacked `Clsn` blocks, a block after the last frame, and a `LoopStart` that moves while the number of frames changes.

**Decision:**
1. **The measure** (`save_measure_test.go`, `CHARACTER_MEASURE_EXT=air,zss,...` to pick the kinds) adds: `.def` key added; `.air` frame added and removed, animation added and removed; `.cmd` command and controller added and removed; `.cns` and `.st` controller added and removed; `.zss` block body edited, block added and removed. For an element added or removed the saved text must be the original with one run of lines put in or taken out and nothing else (`changedRun`); what lies outside the run is compared as for any edit (lines, comments, bytes, bytes that are not UTF-8), and the read-back is checked.
2. **`.zss`** (`SerializeZss`): `restoreLostBytes` and `checkReadBack` as for the other formats. A comment above a block header is read as the end of the body of the block before it, so removing that block moves the comment into the body above with the text right; the read-back leaves the blank and `#` lines that end a body or the preamble out of the comparison.
3. **`.def`**: `mugenversion` and `ikemenversion` are written by an edit (added after the last key of `[Info]`, changed in place, removed), unquoted like the file writes them. They were read but never written, so the read-back refused every edit of them. `intro.storyboard`, `ending.storyboard` and the move lists are still not written by an edit (refused by the read-back, named).
4. **`.air`**, `air/edit.go` and `air/parser.go`:
   - the markers of an action are listed (`actionSpan.markers`); a marker reads the number of frames before it and the last one before the last frame wins, so a `LoopStart` that has to change is made by taking out the marker that read the old one and the markers that would read after the new one, then putting a marker above the frame that starts the loop when none does; it holds with several markers and with frames added or deleted at the same time;
   - a block that Ikemen GO read and replaced before any frame (two blocks in a row, or a Default after a block) is kept as `frameSpan.shadowed`; it stays when its frame is edited, and goes with the frame when that is deleted, because it would draw for the next frame otherwise;
   - a block after the last frame stays where it is;
   - an action is still written again whole for a `Copy Action` block, for an action that takes the frames of the next one, and for a frame inserted before the first when a Clsn default sits between.
5. **A name is written as it is.** `.cmd` names were written with `%q`, which writes a character it does not print (Shift-JIS bytes of a model that did not go through JSON, a combining mark) as an escape that the reader takes as text: an added command with such a name was refused by the read-back (85 files direct, 5 through JSON). `quoteName` writes the name between quotes as it is unless it holds a quote or a line break. A string of a model that holds raw bytes is no longer turned into U+FFFD by the restore.
6. **Text typed into a Shift-JIS value.** Ikemen GO reads a file as bytes (`LoadText` takes off a UTF-8 BOM and nothing else) and decodes a value as Shift-JIS, as a whole, when the whole is not valid UTF-8 (`decodeShiftJIS`, `common.go:540`, used for the file names of a `.def`, the move lists, the quotes and the `[Files]` of `.cmd`/`.cns` lists). A value made of the Shift-JIS bytes of the file and typed UTF-8 text would be decoded as Shift-JIS and the typed text garbled; a value of typed text only is valid UTF-8 and is read as it is; the mix between two values of a file is harmless. So `restoreLostBytes` fails, naming the field, for a value that keeps Shift-JIS bytes of the original and has a non-ASCII character typed into it; typing the whole value again, or changing it with ASCII only, is saved as before. No Shift-JIS encoder is added (no new dependency).

**Reason:** The measure found the cases by running them, and each fix is in the place that decides: the `.air` patch already aligned frames and actions, only its marker rule and its stacked-block rule sent the whole action to Serialize; `.zss` had the two guards the other formats got in decision 039; and a mix of encodings in one value cannot be written right without an encoder, so the save says no and names the value.

**Measured** (`~/workspace/ikemen-quick-versus/chars`, direct and through JSON, one edit per file and kind):

| file | edit | files | noisy files (lines) | comments lost | bytes not UTF-8 lost | read-back differs | refused |
|---|---|---|---|---|---|---|---|
| .def | definition key added | 640 | 22 (22) | 0 | 0 | 0 | 0 |
| .def | definition field | 640 | 0 (0) | 0 | 0 | 0 | 0 |
| .air | frame duration | 493 | 0 (0) | 0 | 0 | 0 | 0 |
| .air | frame sprite | 493 | 0 (0) | 0 | 0 | 0 | 0 |
| .air | frame offset | 493 | 0 (0) | 0 | 0 | 0 | 0 |
| .air | box changed | 493 | 143 (1856) | 0 | 0 | 0 | 0 |
| .air | frame added | 493 | 0 (0) | 0 | 0 | 0 | 0 |
| .air | frame removed | 493 | 0 (0) | 0 | 0 | 0 | 0 |
| .air | animation removed | 493 | 1 (45) | 0 | 0 | 0 | 0 |
| .air | animation added | 493 | 28 (28) | 0 | 0 | 0 | 0 |
| .air | box added | 493 | 143 (212) | 0 | 0 | 0 | 0 |
| .cmd | command time | 523 | 0 (0) | 0 | 0 | 0 | 0 |
| .cmd | command input | 523 | 0 (0) | 0 | 0 | 0 | 0 |
| .cmd | command name | 523 | 0 (0) | 0 | 0 | 0 | 0 |
| .cmd | command removed | 523 | 0 (0) | 0 | 0 | 0 | 0 |
| .cmd | command added | 523 | 1 (1) | 0 | 0 | 0 | 0 |
| .cmd | controller removed | 522 | 73 (73) | 0 | 0 | 0 | 0 |
| .cmd | controller added | 522 | 73 (73) | 13 | 0 | 0 | 0 |
| .cmd | controller parameter | 522 | 0 (0) | 0 | 0 | 0 | 0 |
| .cmd | controller trigger | 522 | 0 (0) | 0 | 0 | 0 | 0 |
| .zss | block body | 7 | 0 (0) | 0 | 0 | 0 | 0 |
| .zss | block removed | 7 | 0 (0) | 0 | 0 | 0 | 0 |
| .zss | block added | 7 | 6 (6) | 0 | 0 | 0 | 0 |
| .cns | controller removed | 2192 | 36 (36) | 0 | 0 | 0 | 0 |
| .cns | controller added | 2197 | 37 (37) | 5 | 0 | 0 | 0 |
| .cns | controller parameter | 2195 | 0 (0) | 0 | 0 | 0 | 0 |
| .cns | controller trigger | 2197 | 0 (0) | 0 | 0 | 0 | 0 |
| .st | controller removed | 372 | 9 (9) | 0 | 0 | 0 | 0 |
| .st | controller added | 372 | 9 (9) | 0 | 0 | 0 | 0 |
| .st | controller parameter | 372 | 0 (0) | 0 | 0 | 0 | 0 |
| .st | controller trigger | 372 | 0 (0) | 0 | 0 | 0 | 0 |

"no edit" gives the original bytes for every file of every kind (717 `.def`, 493 `.air`, 523 `.cmd`, 2,326 `.cns`, 373 `.st`, 7 `.zss`). Through JSON the figures are the same, except `.cmd` command added ([('cmd', 'command added', '5', '0')]).
The `.cmd` command added row is from a second run of the `.cmd` kind after the name writer fix (direct: 0 refused); through JSON the 5 files were run again by hand, 0 refused.


**Limits kept, not hidden:**
- A file whose last line has no line ending gets one when something is added after that line: the line is counted as changed by the measure (it is the same text).
- A box edit on a frame that reads a `Clsn1Default`/`Clsn2Default` adds a block of its own above the frame (decision 039); the measure counts those lines as added.
- Removing an animation that follows an empty one (an empty action reads the frames of the next) makes the empty one explicit: the model the editor holds shows the frames, and the saved text gives that model (Raditz).
- A `.def` that already has `mugenversion =` with no value gets the value on that line.
- Storyboards and move lists of a `.def` are not written by an edit.
