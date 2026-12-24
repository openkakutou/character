---
date: 2026-12-24
status: accepted
---
# A load that leaves the heavy parts out, and one state's controllers on demand

**Context:** The viewer's `loadCharacter` on Dizzy returns 5.7 MB of JSON. What weighs was measured with `TestCorpus_WeightOfTheLoadJSON` (`CHARACTER_WEIGHT_DEFS`, native) and with `bench` in Node on the WASM module.

**Measured** (JSON bytes of `Character`, native `Load`):

| character | total | sounds | states (merged table) | stateDefs | animations | sprites | controllers | Clsn of the frames |
|---|---|---|---|---|---|---|---|---|
| Kung Fu Man | 0.80 MB | 0.38 (47%) | 0.13 | 0.11 | 0.13 | 0.02 | 0.20 (674) | 0.08 |
| Link | 22.6 MB | 21.0 (93%) | 0.61 | 0.41 | 0.40 | 0.06 | 0.88 (2,589) | 0.16 |
| Dizzy | 12.8 MB | 9.4 (74%) | 2.56 (20%) | none | 0.48 | 0.21 | 2.45 (4,947) | 0.17 |

What weighs: the decoded sounds when the `.snd` is given (a PCM array as JSON numbers), then the controllers, which the merged `states` table holds in addition to `stateDefs` (the same controllers twice for a character whose states are in its `cns`). Clsn boxes (0.1 to 0.2 MB) and sprites (0.02 to 0.2 MB) are small.

**Decision:** `Character.LeaveOut{Controllers, Sounds}` and, in WASM, an options object as the ninth argument of `load` (`{ controllers: false, sounds: false }`): the controllers are emptied (and counted in `StateDef.ControllerCount`), the `.zss` bodies are emptied, the sounds are dropped. `StatesOfFile(format, bytes, number)` and `loadState(bytes, number, format)` give back one state's controllers (or a `.zss` block with its body) from the file the part names. The call without options is unchanged and so is every JSON shape; `controllerCount` is added and omitted when 0.

**Before and after** (WASM in Node 22 on this machine, best of 3, `load` + `JSON.parse`; load average 17 at the time, so the times are relative):

| character | call | JSON | time |
|---|---|---|---|
| Kung Fu Man | as before (no `.snd`) | 0.42 MB | 85 ms |
| | `controllers:false` | 0.20 MB | 64 ms |
| | as before with `.snd` | 0.80 MB | 138 ms |
| | `controllers:false, sounds:false` | 0.20 MB | 62 ms |
| Link | as before (no `.snd`) | 1.58 MB | 193 ms |
| | `controllers:false` | 0.60 MB | 158 ms |
| | as before with `.snd` | 22.58 MB | 1,617 ms |
| | `controllers:false, sounds:false` | 0.60 MB | 207 ms |
| Dizzy (28.7 MB `.sff`) | as before (no `.snd`) | 3.39 MB | 360 ms |
| | `controllers:false` | 0.79 MB | 222 ms |
| | as before with `.snd` | 12.82 MB | 941 ms |
| | `controllers:false, sounds:false` | 0.79 MB | 229 ms |

**Not measured / left:** the browser (no browser run was made; the Node numbers include the copy of the files into WASM memory, which grows with the `.sff`: Dizzy keeps about 220 ms with 0.8 MB of JSON, so what remains is reading the 28.7 MB `.sff` table and the copy, not the JSON). The sprite table of a large sheet and the animations (0.5 MB for Dizzy) are the next weight; not changed.
