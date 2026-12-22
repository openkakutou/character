---
status: done
---
# Read an `.air` saved with a UTF-8 BOM as Ikemen GO does

## Description
Ikemen GO strips a leading UTF-8 BOM before compiling an `.air` (`LoadText`, `src/common.go:515-517`, used by `src/char.go:4674`, @54d4148a). `air.Parse` keeps it: `stripComment`'s `TrimSpace` leaves U+FEFF, so a first line `﻿[Begin Action 0]` is not seen as a header and the first action and its frames are lost. Strip it in `Parse` and keep `indexSource`'s line indexes aligned, so a round trip still writes the BOM back byte-exact. Check whether `cns`, `def`, `cmd` and `zss` need the same (Ikemen GO reads them through `LoadText` too).

🔒 MUST: MUGEN 1.0/1.1 and Ikemen GO compatibility, verified against Ikemen GO (roadmap decision `038`).

## Acceptance Criteria
- [x] An `.air` whose first line is a BOM-prefixed action header loads that action
- [x] Round trip byte-exact, BOM included
- [x] The other text formats checked, fixed or noted

## Notes
Found by the review of item 075 (2026-11-30).

The `.cns`, `.cmd` and `.st` readers do not strip the mark either (review of item 098): Ikemen GO does (src/common.go:515-517), so a file whose first line is a header loses its first state. 63 such files of the `ikemen-quick-versus` collection start with the mark, and in 5 of them a header is on that first line: `[Data]` in bomberman.cns, `[Remap]` in bomberman.cmd, JOJO.cmd, alessi.cmd and joseph.cmd (counted on 2026-12-22).

## Result
One package, `internal/textbom`, handles the mark for `.air`, `.cns`, `.st`, `.cmd`, `.def`, `.zss`, storyboards and move lists. Of the 63 files with a mark, four parse differently (their `[Remap]`, which maps each button to itself: nothing visible). bomberman.cns loses nothing: its `[Data]` is read by the engine, which already dropped the mark.
