---
status: done
---
# Parse the additional .cns state files of a character

## Description
`StateFiles` (`st`, `stN` entries of the .def) are listed but a `.cns`-format one is never read: only `cns` reaches `StateDefs`. Item 060 loads the `.zss` ones; load the `.cns` ones too, in Ikemen GO's order (st, stN, then stcommon when in the character folder), non-fatal per file like ADR 032.

## Acceptance Criteria
- [x] Every `.cns` state file referenced by `st`/`stN` is parsed and exposed
- [x] A missing or malformed one is reported per file without failing the load
- [x] WASM exposes them; unmodified save byte-exact

## Notes
Checked 2026-12-24: already true. `resolveStateFiles` (`load_zss.go`) reads every `st`/`stN` entry, `.cns` or `.zss`, in Ikemen GO's order, then the `.cmd` states and `stcommon`; a missing or malformed file is a `StateError` per file; `load` takes `stateFiles` in WASM; an unmodified save is byte-exact. Closed as done by items 060 and 077.
