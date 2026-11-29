---
status: todo
---
# Read an `.air` saved with a UTF-8 BOM as Ikemen GO does

## Description
Ikemen GO strips a leading UTF-8 BOM before compiling an `.air` (`LoadText`, `src/common.go:515-517`, used by `src/char.go:4674`, @54d4148a). `air.Parse` keeps it: `stripComment`'s `TrimSpace` leaves U+FEFF, so a first line `﻿[Begin Action 0]` is not seen as a header and the first action and its frames are lost. Strip it in `Parse` and keep `indexSource`'s line indexes aligned, so a round trip still writes the BOM back byte-exact. Check whether `cns`, `def`, `cmd` and `zss` need the same (Ikemen GO reads them through `LoadText` too).

🔒 MUST: MUGEN 1.0/1.1 and Ikemen GO compatibility, verified against Ikemen GO (roadmap decision `038`).

## Acceptance Criteria
- [ ] An `.air` whose first line is a BOM-prefixed action header loads that action
- [ ] Round trip byte-exact, BOM included
- [ ] The other text formats checked, fixed or noted

## Notes
Found by the review of item 075 (2026-11-30).
