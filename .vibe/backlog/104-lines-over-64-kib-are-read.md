---
status: todo
depends_on: []
---
# A line over 64 KiB is read in .cns, .cmd and .def

## Description
`cns`, `cmd` and `def` read lines with a scanner limited to 64 KiB, so a longer line makes the whole file fail; `air` reads any line and Ikemen GO has no such limit (it splits the text, not run on such a file). No file of the collection has one: the 4,439 files parse (2026-12-22).

## Acceptance Criteria
- [ ] A longer line is read in the three formats
- [ ] The tests that use such a line as unreadable text use a failing reader instead
