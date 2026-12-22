---
status: done
depends_on: []
---
# Statedef numbers written +1, const(...) or as text

## Description
Ikemen GO reads `[Statedef +1]` as its special state -10, `[Statedef const(name)]` as the character's constant, and any other text as 0 (src/compiler.go:7759-7792 @ 54d4148a). The library returns an error, and the file's states are lost. No `.cns`, `.cmd` or `.st` of the `ikemen-quick-versus` collection uses any of the three (counted on 2026-12-22).
🔒 MUST: MUGEN 1.0/1.1 and Ikemen GO, verified against Ikemen GO (roadmap decision 038).

## Acceptance Criteria
- [x] The three forms give Ikemen GO's state number, and saving an edited file keeps how the number was written

## Result
`+1` is -10, `+N` is N, text is 0, as scanStateDef and Atoi read them (54d4148a). `const(name)` is given by `StateDef.ConstantName()`: the library does not read the constants, so the engine resolves it (engine#115); such a state is reported instead of being taken for state 0.
