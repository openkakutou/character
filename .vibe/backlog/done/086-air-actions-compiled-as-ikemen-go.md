---
status: done
---
# `.air` actions compiled as Ikemen GO compiles them

## Description
Found by the audit of 2026-11-21 (medium). The frame-line leniency is half done, and two action rules differ from Ikemen GO:
- `parseFrameLine` drops a frame whose field has no leading digits (`air/parser.go:196-202`); Ikemen GO's `Atoi` reads 0 and keeps it (common.go:191-221, anim.go:58-70), so later frame indexes shift. A Clsn count like `Clsn2: 2 boxes` is not seen as a declaration (`parser.go:312`; Ikemen GO reads 2, anim.go:411). Five error messages are built and discarded; the `Parse` doc (56-61) and decision 024 still promise an error.
- A `Loopstart` after the last frame leaves `LoopStart == len(Frames)` (`parser.go:162`); Ikemen GO restores the loop start in effect at the last frame (anim.go:383, 440-442).
- An action with no valid frame and no copy comes back empty (`parser.go:134`); Ikemen GO's `compileAction` gives it the next action's frames (anim.go:1341-1354).

🔒 MUST: Ikemen GO behaviour (roadmap decision `038`).

## Acceptance Criteria
- [x] Numeric fields and Clsn counts read as Ikemen GO's `Atoi`; only a line Ikemen GO skips is skipped
- [x] `LoopStart` is never past the last frame, and loops where Ikemen GO loops
- [x] An empty action takes the next action's frames
- [x] The `Parse` doc and a decision superseding 024 describe the rules; the serializer's "LoopStart past the last frame" case is revisited

## Done
2026-12-11: Atoi-read frame fields and Clsn counts, LoopStart fallback to the loop in effect at the last frame, empty actions take the next action's frames (file order), last-read Clsn declaration wins, bounded Clsn padding, edit marker rule; decision 037 supersedes 024. Corpus (ikemen-quick-versus, 183097 actions): 47 empty actions filled, 1 loop start changed, nothing else. Editor warning: character-editor#030.
