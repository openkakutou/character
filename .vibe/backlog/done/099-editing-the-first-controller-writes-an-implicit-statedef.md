---
status: done
depends_on: []
---
# Editing the first controller of a .cmd without a Statedef brings ignored controllers to life

## Description
In a `.cmd` with `[State -1, x]` blocks and no `[Statedef -1]`, Ikemen GO skips every block. Removing the first controller, or adding one before it, makes `SerializeEdited` write a real `[Statedef -1]` (cmd/edit.go, `editStates`: it compares the line that follows the added header with the source's first one), so Ikemen GO then runs the other controllers. Found by the review of item 098; the code dates from before it.
🔒 MUST: MUGEN 1.0/1.1 and Ikemen GO, verified against Ikemen GO (roadmap decision 038).

## Acceptance Criteria
- [x] Removing the first controller, or inserting one before it, leaves the file without a `[Statedef -1]`
- [x] A renumbered header, or one that received keys, is still written

## Result
The added header is written only when the edit renumbered it or gave it keys.
