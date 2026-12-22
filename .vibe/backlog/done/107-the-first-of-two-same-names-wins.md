---
status: done
depends_on: []
---
# The first of two lines with the same name wins

## Description
In a controller or a `[Statedef]`, Ikemen GO keeps the first line of a name and skips the later ones, `type` and `persistent` included (src/compiler.go:6339-6350 @ 54d4148a). The library keeps the last. Names now end at their first space (item 105), so `value x` after `value` counts as the same name too.
🔒 MUST: MUGEN 1.0/1.1 and Ikemen GO, verified against Ikemen GO (roadmap decision 038).

## Acceptance Criteria
- [x] The first one is kept, run in the real program for a parameter, `type`, `persistent` and a `[Statedef]` key; `var(n)` lines too
- [x] The number of files and characters of the collection it changes is given
- [x] An edit rewrites the line that counts; the other stays as written

## Result
The first line of a name counts, run in the real program for a parameter, `type`, `persistent`, `var(n)` and a `[Statedef]` key; trigger lines add up as before. 833 files in 383 character folders read differently (2,621 parameters, 267 types, 115 `[Statedef]` keys, 59 `persistent`, 10 variables), Goku All Transformation, Popeye and Raiden XIII first. An edit patches the line that counts; removing a parameter removes its skipped lines too. Weiss and Yoriko, whose `trigger1  NumExplod(162) = 1` lines are skipped (item 105), play in the real program.
