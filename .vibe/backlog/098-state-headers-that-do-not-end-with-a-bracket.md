---
status: in_progress
depends_on: []
---
# State headers that do not end with a bracket

## Description
Ikemen GO takes a line for a `[Statedef n]` or `[State n, label]` header only when, once its comment and outer spaces are cut, it starts with `[` and **ends** with `]` (src/compiler.go:7235 and 7283 @ 54d4148a). A line such as `[State -2, Blocking-12` or `[State 2446, 1]yy` starts nothing: it ends the block before it (src/compiler.go, `parseSection`), and every line up to the next real header is skipped, controller and triggers included. The library accepts such a header, so the game runs controllers Ikemen GO ignores.
Checked on 2026-12-22 by running the Ikemen GO nightly: a Kung Fu Man with a broken trigger under `[State 0, zz` or `[State 0, zz]` followed by Shift-JIS spaces loads and plays; with the header closed, the same trigger refuses the character.
In the `ikemen-quick-versus` collection, 121 such headers in 105 folders (`.cns`, `.cmd`, `.st`, `.txt`): the "Blocking" states of the CVS characters, Popeye, `Trunks SSJ1`, `ROBO-KY_MK-II`... The last two do not play at all because of it (engine item 105).
🔒 MUST: MUGEN 1.0/1.1 and Ikemen GO, verified against Ikemen GO (roadmap decision 038).

## Acceptance Criteria
- [ ] A state or controller header is recognized exactly when Ikemen GO recognizes it, in `.cns`, `.st` and the state part of `.cmd`; what follows a line that is not one is skipped as Ikemen GO skips it
- [ ] Nothing is lost on saving: an unedited file stays identical byte for byte, and an edited one keeps the skipped lines
- [ ] The two characters above load without the skipped controllers
