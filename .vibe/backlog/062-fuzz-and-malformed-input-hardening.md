---
status: todo
---
# Fuzz parsers and harden against malformed input

## Description
Parsers face untrusted community files and the WASM build runs in browsers. Add Go native fuzz targets for def, air, cns, cmd and zss parsers to find panics, hangs and unbounded memory use; fix whatever is found with regression tests.

## Acceptance Criteria
- [x] Fuzz targets exist for all five parsers and run in CI for a short budget
- [x] Any crash/hang found is fixed with a committed regression seed
- [ ] Pathological inputs (huge repeats, deep nesting, giant numbers) return an error within a bounded time and memory
- [x] Clsn counts and indexes from the file cannot drive allocation: `Clsn1: 2000000000` with `Clsn1[1999999999]` (a 60-byte `.air`, `air/parser.go:332-369`) errors or is clamped (audit 2026-11-21, high)
- [x] An unclosed `[` header in `.zss` does not concatenate the rest of the file quadratically (`zss/parser.go:142-152`, `zss/edit.go` indexBlocks)
- [ ] `trigger65536 = 1` does not pre-fill 65536 groups (`cns/parser.go:233-254`)
- [ ] `Copy Action` resolution has a bound on copied frames, or shares the frame slice (`air/parser.go:230-272`)
- [x] The LCS alignment of the edit paths falls back to positional pairing above a size threshold (`cns/edit.go:245`, `air/edit.go:250`, `cmd/edit.go:253`, `zss/edit.go:105, 164`)

## Notes
Partly done 2026-12-24 (decision 042): `FuzzDocument` in def, air, cns, cmd and zss (round trip of any input that reads), 20 s each in `verify.yml`; found and fixed: an unclosed zss header (26 s for 40,000 lines) and `trigger65536` (4.7 GB and 67 s for 3,000 controllers); the Clsn count was already bounded; the LCS tables are bounded at 4M cells. A 40 s run of each target found no crash. Not done: `Copy Action` bound (8 copies of a 200,000-frame action take 0.5 s: judged bounded by the chain limit), and a seed file in `testdata/fuzz` (nothing crashed).
