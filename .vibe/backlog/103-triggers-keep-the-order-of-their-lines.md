---
status: in_progress
depends_on: []
---
# The triggers of a controller keep the order of their lines

## Description
Ikemen GO ignores an error in a trigger read while a lower-numbered one is still missing (`trigger2` written before `trigger1`), and refuses the character for the same error once the lower ones are there (src/compiler.go:7350-7383 @ 54d4148a; both checked by running it on 2026-12-22, engine#105). `Controller.TriggerGroups` groups the lines by number and loses that order, so the engine drops a faulty `trigger2` instead of refusing: Etna (`etna_common.cns` line 527) plays here and not in Ikemen GO.
🔒 MUST: MUGEN 1.0/1.1 and Ikemen GO, verified against Ikemen GO (roadmap decision 038).

## Acceptance Criteria
- [ ] A consumer can tell, for each trigger line, whether Ikemen GO reads it while a lower-numbered group is missing
- [ ] The exported API is not broken, and saving is unchanged
