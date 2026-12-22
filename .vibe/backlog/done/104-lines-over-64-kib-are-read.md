---
status: done
depends_on: []
---
# A line over 64 KiB is read in .cns, .cmd and .def

## Description
`cns`, `cmd` and `def` read lines with a scanner limited to 64 KiB, so a longer line makes the whole file fail; `air` reads any line and Ikemen GO has no such limit (it splits the text, not run on such a file). No file of the collection has one: the 4,439 files parse (2026-12-22).

## Acceptance Criteria
- [x] A longer line is read in the three formats
- [x] The tests that use such a line as unreadable text use a failing reader instead

## Result
`textbom.Lines` reads the lines of cns, cmd, def and zss with no limit; same allocations as before. The text of a .cns or a .cmd can no longer fail to parse, so the tests that fed unreadable text are gone. For the consumers: character-editor's four tests that use a line over 64 KiB (src/wasm/bridge.test.ts, `UNREADABLE_TEXT`) go, or feed a wrong argument, when it takes the next version.
