---
status: done
---
# `.def` versions and move lists are written

## Description
Found by the audit of 2026-11-21 (high). `MugenVersion` / `IkemenVersion` are parsed (`def/parser.go:93-96`) but `writeInfoSection` writes only name and author (`def/serializer.go:35-53`), and `scalarFields` / `indexSource` omit them (`def/edit.go:130-139, 83`): a new character saved by the editor has no `ikemenversion`, and an edited version is dropped. Ikemen GO reads `ikemenversion` and forces `mugenversion` 1.1 when it is set (compiler.go:8583-8588), so the character silently runs with legacy behaviours. `cloneInfo` (`def/edit.go:116-120`) does not copy `Movelists`, and `SerializeEdited` treats move lists as read-only while `Serialize` writes them.

🔒 MUST: Ikemen GO behaviour (roadmap decision `038`).

## Acceptance Criteria
- [x] Both versions are written by `Serialize` and patched by `SerializeEdited`, with round-trip tests
- [x] Move lists are cloned and written the same way on both paths

## Notes
Done 2026-12-24 (decision 041): `Serialize` writes both versions; `SerializeEdited` patches versions, `intro.storyboard`/`ending.storyboard` (the `[Arcade]` section is indexed and created when missing) and the move lists (changed in place, added after the last key of `[Files]`, removed); `cloneInfo` copies them. `localcoord` is still read-only on purpose (a sent back value leaves the line as written).
