---
status: done
depends_on: []
---
# The name of a trigger line ends at its first space

## Description
Ikemen GO reads `trigger1 time = 0` as `trigger1 = 0`: the name ends at the first space. The library keeps the line in `Triggers` and gives it no place in `TriggerLines` nor in `TriggerGroups`. 15 `.def` files of the collection have such lines, all played by the real program (run on 2026-12-22, engine#113): Tokinomiya Kamui, Mai, Ragna, Ruby, Bowser, Kuroko, Natsu, Green Lantern, Zero, Bridget, Millia, Doctor Strange.
🔒 MUST: MUGEN 1.0/1.1 and Ikemen GO, verified against Ikemen GO (roadmap decision 038).

## Acceptance Criteria
- [x] Such a line has its group and its value in `TriggerLines`, `TriggerGroups` and `TriggerAll`; saving the file leaves it as written
- [x] What Ikemen GO does with a parameter name holding a space (`value x = 1`) is known and followed

## Result
A name ends at its first space or tab, in .def, .cmd, .cns and .st; `var(n)` and its like end at the closing parenthesis; any other name holding a `(` makes the line skipped, as does a line with no `=` outside parentheses. 91 files of the collection read differently: 94 trigger lines in 28 characters (Koichi Hirose 26, Natsu 14, Mario 11), 88 parameters in 29 (`anim := 9185` for one), 22 variables in 8. For the engine: `unreadTriggerLines` in loader.go can go. Weiss and Yoriko have controllers left with no trigger1: the real program must be asked about them before the engine refuses them.
