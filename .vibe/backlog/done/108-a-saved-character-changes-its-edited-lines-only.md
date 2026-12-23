---
status: done
---
# A saved character changes its edited lines only

## Description
Found by the UX pass of character-editor (its items 021 and 032) on real characters:
- **Loss:** once one command of a `.cmd` is edited, the Shift-JIS names of the other commands are replaced by U+FFFD (Takuma XIII: 44,972 bytes differ). The text goes through JSON, which is UTF-8 only.
- **Noise:** one edited frame rewrites its whole animation (39 lines for a duration and one box on Kung Fu Man), and `Clsn2Default` becomes one list per frame.
Not checked: what one edit does to a `.cns` and a `.def`, and to their comments, on the whole collection.
The stage library had the same fault and fixed it in v0.34.0 (its decision 019).
🔒 MUST: MUGEN 1.0/1.1 and Ikemen GO, verified against Ikemen GO (roadmap decision 038).

## Acceptance Criteria
- [x] For each character of the real collection and each kind of edit an editor can make (command, state controller, animation frame, box, definition field), the saved file differs from the original by the edited lines only: comments, encoding, line ends, unknown keys and key order are kept
- [x] The saved file, read again, gives the model that was asked for, or the save fails with an error that names the field
- [x] The same holds through the WASM module, where the model goes through JSON

## Result (2026-12-23)
v0.36.0, decision 039. One edit of each kind on every file of the collection, through JSON as the WASM host does: a command edit damaged 124 .cmd files (76,606 bytes of Shift-JIS lost) and a controller edit 327 .cns files, now none; an added box touched 488 .air files beyond its lines, now 143, which gain the block their frame needs and lose nothing. A save reads its result again and refuses, naming the field, when it is not what was asked. Left: item 109.
