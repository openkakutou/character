---
status: in_progress
depends_on: []
---
# The name of a trigger line ends at its first space

## Description
Ikemen GO reads `trigger1 time = 0` as `trigger1 = 0`: the name ends at the first space. The library keeps the line in `Triggers` and gives it no place in `TriggerLines` nor in `TriggerGroups`. 15 `.def` files of the collection have such lines, all played by the real program (run on 2026-12-22, engine#113): Tokinomiya Kamui, Mai, Ragna, Ruby, Bowser, Kuroko, Natsu, Green Lantern, Zero, Bridget, Millia, Doctor Strange.
🔒 MUST: MUGEN 1.0/1.1 and Ikemen GO, verified against Ikemen GO (roadmap decision 038).

## Acceptance Criteria
- [ ] Such a line has its group and its value in `TriggerLines`, `TriggerGroups` and `TriggerAll`; saving the file leaves it as written
- [ ] What Ikemen GO does with a parameter name holding a space (`value x = 1`) is known and followed
