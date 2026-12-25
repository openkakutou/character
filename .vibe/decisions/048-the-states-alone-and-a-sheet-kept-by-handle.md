---
date: 2026-12-25
status: accepted
---
# The states of a character alone, their light JSON, and a sheet kept by a handle

**Amends:** 020 (`resolveSprites` can take a handle; the bytes still work and are kept nowhere) and 046 (the controllers left out are read with `loadStates`). Asked by `character-viewer-web` item 042 and its decision 036.

**Context:** a viewer that loads a character without its controllers had to call `load` whole again to get them, and copied the sheet into the module at each `resolveSprites` call.

**What the JSON of the states weighs** (Dizzy, 5,030 controllers, 2.6 MB in v0.42.0; bytes): `triggerLines` 1,052,000, `parameters` 445,000, `triggers` 396,000, `triggerGroups` 383,000, `triggerAll` 131,000, headers of the states 90,000, `type` 90,000. The same trigger lines are there three times. For a character whose `cns` file is also an `st` file (Kung Fu Man, Link) its states are in `stateDefs` and again in `states`: left as it is, both are read by name.

**Decision:**
1. **`LoadStates` / `loadStates`** gives the fields of `Character` that come from the state files, equal to those of `LoadBytes` (they share `readStates`), so that a host puts them on the character it holds.
2. **`light`**: `triggers` as they are and `triggerNumbers`, in place of `triggerAll`, `triggerGroups` and `triggerLines`, which a host can build again. An option, since the edits and the hosts of today read the whole shape.
3. **The controllers are written by hand** (`CharacterStates.JSON`), and `<`, `>` and `&` are not escaped there. `encoding/json` spent 19 of the 25 % of the call that the JSON took on the `parameters` maps. A test fills every field of a `Controller` and compares with `encoding/json`, so a field added there and forgotten here fails.
4. **The lines of a text share it** (`textbom.LineReader`, in place of a `bufio.Scanner` that allocates each line), for the `.def`, `.cns`, `.cmd` and `.zss`.
5. **The garbage collector runs less often during `loadStates`** (`SetGCPercent(400)`, put back at the end): what the call makes lives to its end. For the whole module it was measured and refused: 190 MB in place of 119 MB after 7 loads of Dizzy.
6. **`openSff` / `closeSff`**: a number, never given twice, kept until the host closes it. 020 refused a handle because of its life; the viewer measured the cost (15 ms a call, 60 ms at a CPU four times slower). The bytes stay possible, so a host that does not want to free anything has nothing to do.

**Measured** (Node 22, `call + JSON.parse`, CPU time of the process, median of 9 warm calls; the machine was shared, load average 45 to 72 on 8 cores, so wall times are not given; the medians of two runs differ by up to 10 %):

| CPU ms / JSON MB | Kung Fu Man | Link | Dizzy |
|---|---|---|---|
| `load` again, v0.42.0 | 117 / 0.48 | 332 / 1.58 | 477 / 3.42 |
| `loadStates` | 53 / 0.33 | 154 / 1.09 | 326 / 2.67 |
| `loadStates`, light | 46 / 0.22 | 125 / 0.59 | 275 / 1.23 |
| the controllers for the first time in a new process: `load` again, v0.42.0 | 254 | 622 | 938 |
| the same with `loadStates`, light | 186 | 326 | 716 |
| `resolveSprites`, 1 sprite, bytes | 1.3 | 5.9 | 15.1 |
| `resolveSprites`, 1 sprite, handle | 1.0 | 1.2 | 3.6 |

The first-time rows (median of 7 processes) count the compilation of the module's code by Node on other threads.

**What is left, plainly:** most of the time of `loadStates` on Dizzy is the reading of the text (`cns.Parse`), not its JSON; halving the JSON gives 15 % there. What a sprite still costs with a handle is mostly the sheet's table, which the `sff` library reads again for each sprite.

**Rejected alternatives:**
- *Keep the parsed states in the module after `load`* and answer from them: a second thing for the host to free, and memory held for the pages that never ask.
- *Free the sheet by `FinalizationRegistry`:* a browser may never call it; a host can still build it on `closeSff`.
