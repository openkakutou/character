---
status: in_progress
depends_on: []
---
# The first of two lines with the same name wins

## Description
In a controller or a `[Statedef]`, Ikemen GO keeps the first line of a name and skips the later ones, `type` and `persistent` included (src/compiler.go:6339-6350 @ 54d4148a). The library keeps the last. Names now end at their first space (item 105), so `value x` after `value` counts as the same name too.
🔒 MUST: MUGEN 1.0/1.1 and Ikemen GO, verified against Ikemen GO (roadmap decision 038).

## Acceptance Criteria
- [ ] The first one is kept, run in the real program for a parameter, `type`, `persistent` and a `[Statedef]` key; `var(n)` lines too
- [ ] The number of files and characters of the collection it changes is given
- [ ] An edit rewrites the line that counts; the other stays as written
