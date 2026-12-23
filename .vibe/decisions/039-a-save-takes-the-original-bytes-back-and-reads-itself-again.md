---
date: 2026-12-23
status: accepted
---
# A save takes the original bytes back for what was not edited, and reads itself again

**Amends:** decision 033 — its per-format alignment stays; two of its limits are lifted (a frame that reads a Clsn default, a box count change). Decision 028's JSON normalization stays.

**Context:** Backlog item 108. Measured on the real collection (717 `.def`, 493 `.air`, 523 `.cmd`, 2,326 `.cns` files; one edit per file and kind, `save_measure_test.go`):
- A model that goes through JSON, as the WASM host sends it, holds U+FFFD for every byte that is not UTF-8. Saving it after one edit rewrote the other Shift-JIS names too: 124 of 523 `.cmd` files (16,058 lines, 76,606 non-UTF-8 bytes gone), 327 of 2,195 `.cns` files, 10 `.air` files, 6 `.def` files.
- Editing a box of a frame that reads a `Clsn1Default`/`Clsn2Default` regenerated the whole animation (up to 460 lines), dropping its Interpolate lines and Clsn defaults; adding a box to a frame that has its own block rewrote the block with the comments and spacing of its lines.
- Nothing checked that the saved text gave the model asked for.

**Decision:**
1. `restoreLostBytes` (`save_wire.go`) runs in each `SerializeX` that has an original, before the model is compared with it: a string of the edited model that reads as the lossy form (one U+FFFD per invalid byte) of the string the original holds at the same place is replaced by the original. Elements are paired as the edit code pairs them: equal-once-lossy elements in order, the others by position. Inside a string the editor changed, the characters shared at its start and its end get their bytes back; the typed part is written as typed. The model passed in is changed in place (its strings), as the normalization already changes its nil slices.
2. `checkReadBack` (`save_check.go`): the text a save produced (not the verbatim original) is read again with the format's own `ParseDocument` and compared field by field with the model asked for; the first difference is an error naming the field by its JSON path (`commands[1].name reads ..., ... asked`). Fields the write path does not write are skipped (`readOnlyFields`: `TriggerAll`, `TriggerGroups`, `TriggerLines`, `Written`, `LocalCoordWidth`, `LocalCoordHeight`, and the fields tagged `json:"-"`). It applies to a fresh serialization too.
3. `.air` (`air/edit.go`): a frame that reads a Clsn default and whose boxes change gets a `ClsnN:` block of its own above its line; a box count change edits the count on the declaration line and adds or deletes box lines at the end of the block, the other lines of the block keeping their text. The block is rewritten whole only when it is not one line per box right under its declaration, or ends up empty.

**Reason:** The three fixes are the smallest that make the measured table clean, and each sits where the fault is: the bytes are lost at the JSON boundary, so the original is the only place to get them back, and it is already parsed in each `SerializeX`; the read-back reuses `ParseDocument`, the parser every consumer trusts, so "reads back" means what a load would give; the `.air` regeneration was a shortcut marked as such in the code.

**Rejected alternatives:**
- **Stage's method (serialize the baseline and the asked model, compare the two texts key by key, apply the difference to the original's lines):** it needs one text per format that says every value, and the formats here already have a per-package alignment (decision 033) that the measure shows is correct for everything but the three faults above. Rewriting five formats on a second mechanism, to keep them side by side with the first or to replace it, is a larger change than the faults; and the text comparison would still need the lossy-string rule, because the JSON model holds U+FFFD whatever the method.
- **Change the JSON contract so no byte is lost (escape or base64 the bytes, or add a raw-bytes field):** the shapes of the exported functions must not change, and every consumer would have to carry the new field. Restoring from the original needs nothing from the caller.
- **Restore by one list of every lossy string (LCS over all of them):** two different names can read alike after JSON (`82 A0` and `82 A2` both read as two U+FFFD), and renaming one of three such commands would then give the bytes of the wrong one. Pairing by element, as the edit code does, keeps each name with its own command.
- **Repair on the host side (the editor keeps the bytes):** the model is the editor's only copy of the text and it is UTF-8; every consumer would repeat it.
- **Compare the read-back with every field, derived ones included:** an editor that changes `Triggers` leaves `TriggerGroups` and `TriggerLines` stale, and every such save would fail for a field nobody writes.

**Limits kept, not hidden:**
- Two names of the file that read alike after JSON are told apart by their place only; deleting one of two such neighbours, or inserting a command with the same lossy name between them, can give a name the bytes of the other. Both read alike to the editor.
- The characters an editor types are written as UTF-8 in a file that is Shift-JIS elsewhere (the engines read bytes, the mix is the user's); the same holds for a string changed in two separate places.
- A map key that is not UTF-8 is not restored (no real file of the collection has one in a `Parameters` map as far as the measure goes; not verified for every file).
- `.zss` is not covered: no restore and no read-back check (7 files in the collection, no measure).
