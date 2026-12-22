---
status: done
depends_on: []
---
# The triggers of a controller keep the order of their lines

## Description
Ikemen GO ignores an error in a trigger read while a lower-numbered one is still missing (`trigger2` written before `trigger1`), and refuses the character for the same error once the lower ones are there (src/compiler.go:7350-7383 @ 54d4148a; both checked by running it on 2026-12-22, engine#105). `Controller.TriggerGroups` groups the lines by number and loses that order, so the engine drops a faulty `trigger2` instead of refusing: Etna (`etna_common.cns` line 527) plays here and not in Ikemen GO.
🔒 MUST: MUGEN 1.0/1.1 and Ikemen GO, verified against Ikemen GO (roadmap decision 038).

## Acceptance Criteria
- [x] A consumer can tell, for each trigger line, whether Ikemen GO reads it while a lower-numbered group is missing
- [x] The exported API is not broken, and saving is unchanged

## Result
`Controller.TriggerLines` lists every trigger line in file order, the ones `TriggerGroups` leaves out included, with `LowerGroupMissing`. The flag is exact as long as no earlier line was ignored for an error; otherwise the lines are replayed in order (documented on the type). 1262 lines of 231 files of the collection are read while a lower group is missing.
