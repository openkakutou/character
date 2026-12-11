---
date: 2026-12-11
status: accepted
---
# `.air` numbers, loop start and empty actions are read as Ikemen GO reads them

**Context:** Backlog item 086. Decision `024` made any negative `Group`/`Image` a blank frame but kept "a non-numeric or missing field is still a parse error", and `Parse` documented that error. Ikemen GO (commit `54d4148a`) does not fail on such a line: its `Atoi` (`src/common.go:191-221`) reads the leading digits and gives 0 when there are none, and `ReadAnimFrame` (`src/anim.go:35-70`) skips only a line that does not start with a digit or `-`, or that has fewer than 5 comma-separated fields. The parser dropped the frame, so every later frame index shifted. The same gaps existed for a Clsn count (`Clsn2: 2 boxes`, `anim.go:411`), for a `Loopstart` after the last frame (`anim.go:383, 440-442`) and for an action with no frame (`anim.go:1341-1354`). The error messages were built and discarded.

**Decision:**
- Every numeric field of a frame line and every Clsn count is read by `atoi`, a port of Ikemen GO's `Atoi`: blanks trimmed, optional sign, leading digits, 0 without digit, clamped to int32. A frame line is dropped only when Ikemen GO drops it (not starting with a digit or `-`, fewer than 5 fields). A negative Clsn count is not a declaration (`anim.go:412-414`). The `-1`/negative blank-frame rule of `024` still holds.
- A loop start not before the last frame is replaced by the loop start in effect when the last frame was read (0 when none), so `Animation.LoopStart` is always before the last frame, or 0.
- An action with no frame and no valid `Copy Action` takes the loop start and frames of the next action in the file, which was itself filled first; if that one is a `Copy Action` the action copies the same target. The last action stays empty.
- `Serialize` and `SerializeEdited` write no `Loopstart` for a `LoopStart` at or past the last frame: such a marker would not read back as written. In an edit, a marker after the last frame reads as the old `LoopStart` and stays while that value is unchanged.
- The Clsn declaration read last before a frame sets that frame's boxes, Default or bare (`anim.go:384-391, 419-435`): a `ClsnNDefault` read after a bare `ClsnN` block replaces it; a bare block read after the Default wins for one frame only.
- A Clsn count is untrusted (clamped Atoi gives up to 2^31-1): it is capped at the number of lines of the file when boxes are allocated.
- An empty action that is not the last cannot be written back: it reads as the next action's frames, as in Ikemen GO. `Serialize` and `SerializeEdited` say so; editors should not save such an action.

**Reason:** Ikemen GO is the compatibility reference (roadmap decision `038`); a file that plays there must read the same here, with the same frame indexes. On the ikemen-quick-versus corpus (504 `.air` files, 183097 actions) the change fills 47 empty actions in 11 files, moves one loop start (Songoku_US.air, action 31722: 7 of 7 frames becomes 0), and changes no other frame.

**Rejected alternatives:**
- *Keep an error for an unreadable field*: rejected, Ikemen GO keeps the frame and the file then plays there.
- *Take the first action of a duplicated number as the next action, as Ikemen GO does*: not done, the next action is taken by position; no real file needs it so far.
