---
status: done
---
# Tolerate a `[State]` block before any `[Statedef]`

## Description
4 characters fail to load because a `.cns`/`.st` file has a `[State ...]` block before the first `[Statedef]`. Do what Ikemen GO does with it (skip or attach), cited. Ground the behavior in Ikemen GO's source (commit `54d4148a`).

🔒 MUST: MUGEN 1.0/1.1 and Ikemen GO compatibility, verified against Ikemen GO (roadmap decision `038`).

## Acceptance Criteria
- [x] The real-world form loads as in Ikemen GO
- [x] Round trip byte-exact

## Notes
Found by the conformance harness (item 030, `docs/conformance.md`, 2026-11-17).

Closed 2026-11-30: already shipped in v0.21.0 (bd7b8aa) — a `[State]` block outside any Statedef is skipped with its lines, as Ikemen GO does (compiler.go:7228-7238, 7280-7290, commit 54d4148a); covered by `TestParse_StateBlocksOutsideAnyStatedefAreSkipped` (cns/parser_test.go:367). Checked on the ikemen-quick-versus corpus: all 2701 `.cns`/`.st` files parse, and round-trip byte-exact through `Document.Serialize` and an unedited `SerializeEdited`, including the two with a `[State]` before the first `[Statedef]` (Pilaf Machine `FusedRobotPilaf.cns`, Marine `Marine.st`).
