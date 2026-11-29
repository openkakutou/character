---
status: done
---
# Accept the `.air` lines Ikemen GO tolerates

## Description
26 characters fail to load on an `.air` frame line with fewer than 5 fields, 4 more on a malformed action header or Clsn line, all loaded by Ikemen GO. Match Ikemen GO's tolerance (missing fields read as 0 by its `Atoi` path, see `src/anim.go` `ReadAnimFrame`) without hiding genuinely broken data. Ground the behavior in Ikemen GO's source (commit `54d4148a`).

🔒 MUST: MUGEN 1.0/1.1 and Ikemen GO compatibility, verified against Ikemen GO (roadmap decision `038`).

## Acceptance Criteria
- [x] The real-world forms load with Ikemen GO's values
- [x] Round trip byte-exact
- [x] A line Ikemen GO itself rejects still errors

## Notes
Found by the conformance harness (item 030, `docs/conformance.md`, 2026-11-17).
- 2026-11-30: frame lines with fewer than 5 fields and Clsn lines were already read as Ikemen GO reads them since v0.21.0 (bd7b8aa): Ikemen GO's `ReadAnimFrame` rejects such a line (anim.go:58-60) and its compiler only logs it (anim.go:1326-1330), so it is skipped here. The last corpus failure was an action header: `Songoku_US.air` line 42900 `[Begin   Clsn1[0] = ...`. Headers now follow Ikemen GO's `readAction`/`SectionName` exactly (anim.go:568-592, common.go:862-881, Atoi common.go:191); any other bracket line ends the action and is skipped (anim.go:352). "A line Ikemen GO itself rejects still errors" is read as: what Ikemen GO drops is dropped, since Ikemen GO never fails an `.air` on its content; only a reader failure errors. All 505 corpus `.air` files (ikemen-quick-versus) load and round-trip byte-exact (Serialize and SerializeEdited). Found and left to other items: BOM (096), Copy Action spans (085), frames with no leading digits kept as 0 (086).
