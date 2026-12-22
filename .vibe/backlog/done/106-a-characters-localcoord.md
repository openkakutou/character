---
status: done
depends_on: []
---
# A character's localcoord is read

## Description
`[Info] localcoord` of a character's .def says in which space its sprites, positions and speeds are written (Ikemen GO src/char.go:4261-4263 @ 54d4148a: 320 divided by the width). The library does not read it, so the engine and the game draw Ash XIII (854x480) about 2.7 times too large (seen next to the real program on 2026-12-22). 16 of the collection's 490 characters declare a width other than 320, ten of them King of Fighters XIII ones.
🔒 MUST: MUGEN 1.0/1.1 and Ikemen GO, verified against Ikemen GO (roadmap decision 038).

## Acceptance Criteria
- [x] The width and height are given as Ikemen GO reads them (default 320x240, one value alone, a comment after the values, decimals, zero or less)
- [x] Saving a .def keeps them as written

## Result
`LocalCoordWidth` and `LocalCoordHeight`, on the character and in the web build, as `ReadI32` reads them; read only. 21 .def files in 19 characters have another width than 320 (the 16 of the first count missed the three that write a single number): Ash, Athena, Duo Lon, Hwa, Joe, Kim, Kula, Mai, Mr Karate, Saiki, Takuma (all XIII), Akiha_TL, Riesz MAAB, Blanka by varo_hades, Chun-Li by Jmorphman, Chun-Li (SFA), Akira (VF, 420), Fujiwara no Mokou HD (310), Saitama by BoyBoyz (180).
