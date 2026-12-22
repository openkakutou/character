---
status: in_progress
depends_on: []
---
# A character's localcoord is read

## Description
`[Info] localcoord` of a character's .def says in which space its sprites, positions and speeds are written (Ikemen GO src/char.go:4261-4263 @ 54d4148a: 320 divided by the width). The library does not read it, so the engine and the game draw Ash XIII (854x480) about 2.7 times too large (seen next to the real program on 2026-12-22). 16 of the collection's 490 characters declare a width other than 320, ten of them King of Fighters XIII ones.
🔒 MUST: MUGEN 1.0/1.1 and Ikemen GO, verified against Ikemen GO (roadmap decision 038).

## Acceptance Criteria
- [ ] The width and height are given as Ikemen GO reads them (default 320x240, one value alone, a comment after the values, decimals, zero or less)
- [ ] Saving a .def keeps them as written
