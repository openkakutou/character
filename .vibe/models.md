# Data models

## CharacterInfo
| Field | Type | Notes |
|---|---|---|
| Name | string | Character's display name (.def `[Info]` "name") |
| DisplayName, LifebarName | string | .def `[Info]` "displayname" and "lifebarname", "" when absent |
| Author | string | Character's author/creator (.def `[Info]` "author") |
| PalDefaults | []int | .def `[Info]` "pal.defaults", as Ikemen GO's list |
| PalKeymap | map[string]int | the keys the first `[Palette Keymap]` writes, in the order of `PaletteKeys` |
| SpriteFile | string | Path to the .sff sprite sheet (.def `[Files]` "sprite") |
| Model | string | Path to the 3D model `.glb` (.def `[Files]` "model", OpenKakutou 3D extension, item 070); recorded only, never opened. When set, `sprite` is optional |
| AnimationFile | string | Path to the .air animation file (.def `[Files]` "anim") |
| SoundFile | string | Path to the .snd sound file (.def `[Files]` "sound") |
| CommandFile | string | Path to the .cmd command input file (.def `[Files]` "cmd") |
| ConstantsFile | string | Path to the main .cns combat logic file (.def `[Files]` "cns") |
| StateFiles | []string | Additional state files beyond ConstantsFile, ordered by numeric suffix with `st` counting as 0 (ties keep file order); a duplicated `st`/`stN` key keeps only its first value, like every `[Info]`/`[Files]` key, and a repeated `[Info]`/`[Files]` section is ignored (Ikemen GO behaviour) |
| StateCommonFile | string | Path to the common state file (.def `[Files]` "stcommon"), json `stateCommonFile` |
| Palettes | []string | .act palette files, in palette number order (.def `[Files]` "pal1", "pal2", ...) |

Paths are stored exactly as written in the .def file; resolving them against a filesystem is left to the package that eventually loads a .def file. Populated by `Parse(r io.Reader) (CharacterInfo, error)`, which reads `[Info]`/`[Files]` `.def` text into this shape, skipping unrecognized sections/keys. Written back out by `Serialize(w io.Writer, info CharacterInfo) error`.

Defined in: `def/character_info.go`, `def/parser.go`, `def/serializer.go`

## Document (def)
| Field | Type | Notes |
|---|---|---|
| Info | CharacterInfo | Decoded the same way `Parse`'s return value is |
| source | []byte | Unexported; the exact bytes `ParseDocument` read, replayed verbatim by `Serialize` |

Write-path type: `ParseDocument`/`Document.Serialize` round-trip an unmodified `.def` file byte-for-byte, including comments, section ordering, and unrecognized sections. Mutating `Info` does not change what `Serialize` writes; `SerializeEdited` is the edit-aware path (ADR 033). Mirrors `air`'s own `Document` (see below).

Defined in: `def/document.go`

## Character
| Field | Type | Notes |
|---|---|---|
| Name | string | Populated from `CharacterInfo.Name` |
| Author | string | Populated from `CharacterInfo.Author`; empty when the `.def` doesn't set it |
| SpriteFile | string | Populated from `CharacterInfo.SpriteFile`; metadata only — not used to locate `Sprites` |
| Model | string | Populated from `CharacterInfo.Model`; a `.def` with a model and no sprite loads with no sprites |
| AnimationFile | string | Populated from `CharacterInfo.AnimationFile`; metadata only — not used to locate `Animations` |
| SoundFile | string | Populated from `CharacterInfo.SoundFile` |
| CommandFile | string | Populated from `CharacterInfo.CommandFile` |
| ConstantsFile | string | Populated from `CharacterInfo.ConstantsFile`; metadata only — not used to locate `StateDefs` |
| StateFiles | []string | Populated from `CharacterInfo.StateFiles` |
| StateCommonFile | string | Populated from `CharacterInfo.StateCommonFile` (json `stateCommonFile`) |
| Palettes | []string | Populated from `CharacterInfo.Palettes` |
| Animations | []air.Animation | Exposed through `air`'s read-path type only |
| Sprites | []sff.SpriteGroup | Exposed through `sff`'s read-path type only |
| StateDefs | []cns.StateDef | Exposed through `cns`'s read-path type only |
| Sounds | []SoundGroup | Decoded from `SoundFile` via the external `snd` module; empty (not an error) when `SoundFile` is empty — item 057 |
| Commands | cmd.CommandFile | Parsed `.cmd` (from `CommandFile` via `Load`, or `cmdBytes` via `LoadBytes`); always normalized (no nil slice/map), empty when none declared/supplied or on failure — item 059, `.vibe/decisions/031` |
| CommandError | string | Non-empty when a declared/supplied `.cmd` could not be opened or parsed; non-fatal, omitted from JSON when empty |
| Scripts | []ScriptFile | `.zss` scripts from `StateFiles` then `StateCommonFile`, Ikemen GO load order; never nil, json `scripts` (item 060, `.vibe/decisions/032`) |
| States | []State | Merged state table: every state of the `st`/`stN` files, then `Commands.RealStates`, then `stcommon`, `.cns` and `.zss` alike, merged the Ikemen GO way by `mergeStates`; the `.def` `cns` entry stays in `StateDefs` only; never nil, json `states` (`.vibe/decisions/035`) |
| StateErrors | []StateError | State files that could not be found (character folder, then `searchDirs`), read or parsed, plus ZSS Statedefs that cannot be keyed; non-fatal, omitted from JSON when empty |

Every field carries a `json:"..."` tag (`name`, `author`, `spriteFile`, `animationFile`, `soundFile`, `commandFile`, `constantsFile`, `stateFiles`, `stateCommonFile`, `palettes`, `animations`, `sprites`, `stateDefs`, `sounds`, `commands`, `commandError`, `scripts`, `states`, `stateErrors`). Both `Load` and `LoadBytes` populate every `CharacterInfo`-derived field, not just `Name` (backlog item 038).

Method: `(*Character) ResolveSprite(frame air.Frame) (sff.Sprite, error)` — resolves `frame`'s `(Group, Image)` reference against `Sprites`, by delegating to `air.NewSpriteResolver(c.Sprites)`; returns the same descriptive error `SpriteResolver.Resolve` does when no match exists, including when `Sprites` is empty (e.g. a zero-value `Character`).

Package function: `Load(path string, searchDirs ...string) (*Character, error)` (and `LoadFS(fsys fs.FS, name string, searchDirs ...string)`, the same over an `fs.FS`) — the top-level entry point: opens the `.def` file at `path`, parses it with `def.Parse`, resolves its `.air`/`.sff`/`.cns`/`.snd` references against `path`'s own directory, reads them with `air.Parse`/`sff.Load`/`cns.Parse`/`snd`-based decoding, and returns the assembled `Character`. A missing or unreadable `.def`/`.air`/`.sff`/`.cns` file returns a descriptive error rather than panicking; `SoundFile` is the one exception — empty is not an error, but declared-and-broken still is (item 057, `.vibe/decisions/029`). State files (`st`, `stN`, the `.zss` fallback, `stcommon`) not in the character folder are looked up in each of `searchDirs` in turn (where the engine's `common1.cns` lives); one found nowhere or unparseable is reported in `StateErrors`, never fails the load.

Package function: `LoadBytes(defBytes, airBytes, sffBytes, cnsBytes, sndBytes, cmdBytes []byte, stateFiles, movelistFiles map[string][]byte) (*Character, error)` — filesystem-independent counterpart of `Load`, for a caller (chiefly `cmd/wasm`) that already holds each file's bytes in memory: parses each buffer directly, never resolving referenced paths itself. `sndBytes` may be `nil`/empty, meaning "no sound data" (item 057). `stateFiles` maps each `.def` state file entry (`st`, `stN`, `stcommon`, `.cns` or `.zss`, keys compared with separators and case folded) to its bytes and feeds `Scripts`/`States`/`StateErrors` like `Load` does; there is no folder to search, so the caller supplies `stcommon`'s bytes under its entry text. Every slice/map reachable from the returned `Character` is normalized to non-`nil` before returning, so its JSON marshaling never surprises a caller with `null` where an empty, iterable collection was expected. See `.vibe/decisions/019-wasm-entrypoint-byte-buffer-loading-and-json-contract.md`.

Defined in: `character.go`, `load.go`, `load_bytes.go`, `load_zss.go`, `merge_states.go`, `load_sound.go`, `sound.go`

## ScriptFile
| Field | Type | Notes |
|---|---|---|
| File | string | Name the script was loaded under: the `.def` entry, or `<entry>.zss` when the Ikemen GO fallback applied |
| Script | zss.Script | Parsed script; normalized empty value when Error is set |
| Error | string | Non-empty when the `.zss` could not be read or parsed; non-fatal, omitted from JSON when empty |

`json:"..."`-tagged (`file`, `script`, `error`). Defined in: `load_zss.go`

## State (merged state table entry)
| Field | Type | Notes |
|---|---|---|
| Number | int | State number |
| Parts | []StatePart | One part per defining file, in merge order: a single part for a state >= 0 (its first definition wins); a negative state accumulates a part per file in ZSS always, in CNS only for an Ikemen GO character (`ikemenversion` with a non-zero major or minor) |

`json:"..."`-tagged (`number`, `parts`). Built by `mergeStates(files, ikemen)`: states appear in the order their number is first defined; a repeat inside one CNS file keeps the first definition, inside one ZSS file it is skipped and reported. Defined in: `merge_states.go`, see `.vibe/decisions/035-merged-state-table-in-load.md`

## StatePart
| Field | Type | Notes |
|---|---|---|
| File | string | File the part came from: the `.def` entry as written for a `.cns`, `ScriptFile.File` for a `.zss`, the `.def` `cmd` entry for the `.cmd` |
| CNS | *cns.StateDef | Set for a `.cns` or `.cmd` definition (normalized for JSON); json `cns`, omitted when nil |
| ZSS | *zss.Block | Set for a `.zss` Statedef block; json `zss`, omitted when nil |

Exactly one of `CNS`/`ZSS` is set. Defined in: `merge_states.go`

## StateError
| Field | Type | Notes |
|---|---|---|
| File | string | State file concerned |
| Error | string | Not found anywhere, unreadable, unparseable, a ZSS Statedef without a plain integer number, or a state repeated inside one ZSS file |

`json:"..."`-tagged (`file`, `error`). Non-fatal, same shape as `ScriptFile.Error`. Defined in: `merge_states.go`

## Sound
| Field | Type | Notes |
|---|---|---|
| Group | int | Sound group index |
| Sample | int | Sample index within Group — together, `(Group, Sample)` is the same key a `.cns` `PlaySnd` controller addresses a sound by |
| SampleRate | int | Decoded audio's sample rate, in Hz |
| Channels | int | Number of interleaved audio channels |
| BitsPerSample | int | Original source bit depth (8 or 16), before normalization |
| PCM | []int16 | Decoded audio, interleaved by channel, always normalized to signed 16-bit regardless of source depth |

Decoded from a character's `SoundFile` via the external `github.com/openkakutou/snd` module — mirrors `sff.Sprite`'s role for the sound domain.

Defined in: `sound.go`

## SoundGroup
| Field | Type | Notes |
|---|---|---|
| Index | int | Sound group index shared by every Sound in Sounds |
| Sounds | []Sound | Ordered collection of sounds belonging to this group |

Mirrors `sff.SpriteGroup`'s shape for the sound domain; built by `groupSounds` (`load_sound.go`), sorted by ascending `Index`.

Defined in: `sound.go`

## Animation
| Field | Type | Notes |
|---|---|---|
| Number | int | Corresponds to the `.air` file's `[Begin Action N]` action number |
| Frames | []Frame | Ordered sequence of displayed frames |
| LoopStart | int | Index into Frames the animation loops back to; zero value (0) matches `.air`'s own default of looping to the first frame when no `Loopstart` marker is present |

`json:"..."`-tagged (`number`, `frames`, `loopStart`).

Defined in: `air/animation.go`

## Frame
| Field | Type | Notes |
|---|---|---|
| Group | int | Sprite group index |
| Image | int | Sprite image index within the group |
| X | int | Horizontal offset |
| Y | int | Vertical offset |
| Time | int | Display duration in game ticks |
| Flip | Flip | Mirroring axis (none, horizontal, vertical, both) |
| Blend | BlendMode | Blending mode token (e.g. additive, subtractive); zero value means normal blending |
| Clsn1 | []ClsnBox | Attack collision boxes active on this frame, already resolved from any `Clsn1Default` |
| Clsn2 | []ClsnBox | Vulnerability collision boxes active on this frame, already resolved from any `Clsn2Default` |
| Pose | *Pose3D | Set on a 3D pose frame (`.air` `Pose3D: <clip>, <tick>, <duration>` line, item 070): `Clip` (glTF animation name) and `Tick`; `Time` holds the duration, Group/Image are -1 so sprite consumers see a blank frame, Clsn resolved as for sprite frames. Nil on a sprite frame |

`json:"..."`-tagged (`group`, `image`, `x`, `y`, `time`, `flip`, `blend`, `clsn1`, `clsn2`).

Defined in: `air/animation.go`

## Document (air)
| Field | Type | Notes |
|---|---|---|
| Animations | []Animation | Decoded the same way `Parse`'s return value is |
| source | []byte | Unexported; the exact bytes `ParseDocument` read, replayed verbatim by `Serialize` |

Write-path type: `ParseDocument`/`Document.Serialize` round-trip an unmodified `.air` file byte-for-byte, including comments. Mutating `Animations` does not change what `Serialize` writes; `SerializeEdited` is the edit-aware path (ADR 033).

Defined in: `air/document.go`

## SpriteResolver
| Field | Type | Notes |
|---|---|---|
| sprites | map[spriteKey]sff.Sprite | Unexported; indexes the sprite groups passed to `NewSpriteResolver` by (Group, Image) |

Built by `NewSpriteResolver(groups []sff.SpriteGroup) *SpriteResolver`; queried via `(*SpriteResolver) Resolve(frame Frame) (sff.Sprite, error)`, which returns a descriptive error rather than a zero `Sprite` for a frame referencing a (Group, Image) pair not present in the indexed groups.

Defined in: `air/resolve.go`

## ClsnBox
| Field | Type | Notes |
|---|---|---|
| Left | int | |
| Top | int | |
| Right | int | |
| Bottom | int | |

`json:"..."`-tagged (`left`, `top`, `right`, `bottom`).

Defined in: `air/animation.go`

## Sprite
| Field | Type | Notes |
|---|---|---|
| Group | int | Sprite group index |
| Image | int | Image index within Group |
| Width | int | Pixel width |
| Height | int | Pixel height |
| AxisX | int | Horizontal offset from top-left corner to the sprite's axis (pivot) point |
| AxisY | int | Vertical offset from top-left corner to the sprite's axis (pivot) point |
| Palette | int | Palette reference; exact meaning defined by the `.sff` version that populates it |

`json:"..."`-tagged (`group`, `image`, `width`, `height`, `axisX`, `axisY`, `palette`).

Defined by the external `github.com/openkakutou/sff` module (item 035); consumed in: `character.go`, `load.go`, `load_bytes.go`, `air/resolve.go`

## SpriteGroup
| Field | Type | Notes |
|---|---|---|
| Index | int | Group index shared by every Sprite in Sprites |
| Sprites | []Sprite | Ordered collection of sprites belonging to this group; not itself validated against each Sprite's own Group field |

`json:"..."`-tagged (`index`, `sprites`).

Defined by the external `github.com/openkakutou/sff` module (item 035); consumed in: `character.go`, `load.go`, `load_bytes.go`, `air/resolve.go`

`.sff`-specific low-level types (`V1Header`/`V1SpriteEntry`/`V1SpriteTable`/`V1WriteSprite`/`PCXImage`,
`V2Header`/`V2SpriteEntry`/`V2PaletteEntry`/`V2SpriteTable`/`V2Image`/`V2WriteSprite`/`V2WritePalette`,
`AlphaRule`) moved out of this repo along with the `sff` package itself (item 035) — they now live in
`github.com/openkakutou/sff`'s own model docs; this repo no longer references them by name.

## StateDef
| Field | Type | Notes |
|---|---|---|
| Number | int | State number this block defines (the N in `[Statedef N]`) |
| Type | StateType | State classification (`.cns` "type" parameter) |
| MoveType | MoveType | Move classification (`.cns` "movetype" parameter) |
| Physics | PhysicsType | Built-in physics applied while active (`.cns` "physics" parameter) |
| Anim | int | Animation number played on entering this state; 0 means "not set" (defaults to Number) |
| Ctrl | bool | Whether the player has control while this state is active |
| PowerAdd | int | Power meter gain applied on entering this state |
| Juggle | int | Juggle points this state costs against an airborne opponent |
| FaceP2 | bool | Whether the character turns to face the opponent on entering this state |
| HitDefPersist | bool | Whether an active hit definition survives into this state |
| MoveHitPersist | bool | Whether "MoveHit"-triggered conditions survive into this state |
| HitCountPersist | bool | Whether the hit counter survives into this state |
| SprPriority | int | Sprite drawing (layering) priority for this state |
| HeaderExprs | map[string]string | Raw, unevaluated source text (keyed by lowercase field name) of `anim`/`poweradd`/`juggle`/`sprpriority` whenever the source held a MUGEN trigger expression rather than a literal integer, and of `ctrl`/`facep2`/`hitdefpersist`/`movehitpersist`/`hitcountpersist` whenever the source held one rather than a literal bool; the corresponding typed field stays at its zero value in either case |
| Controllers | []Controller | State controllers that run while this state is active, in file order |

`json:"..."`-tagged (`number`, `type`, `moveType`, `physics`, `anim`, `ctrl`, `powerAdd`, `juggle`, `faceP2`, `hitDefPersist`, `moveHitPersist`, `hitCountPersist`, `sprPriority`, `headerExprs`, `controllers`).

Populated by `Parse(r io.Reader) ([]StateDef, error)`, which reads `[Statedef N]`/`[State ...]` `.cns` text into this shape, skipping unrecognized sections. A `[State ...]` header's own content (numbered or a bare label) is unconstrained and discarded. Written back out by `Serialize(w io.Writer, states []StateDef) error` (a semantic round trip through `Parse`, not byte-exact preservation of an original file's formatting/comments — see `Document (cns)` below for that case); a field with a `HeaderExprs` entry is written using that raw text instead of its typed value. Wired into the root `Character` struct via `character.Load`/`character.LoadBytes`. See `.vibe/decisions/011-cns-controller-parameters-are-untyped-key-value-data.md`, `.vibe/decisions/012-cns-parse-header-detection-strategy.md`, `.vibe/decisions/022-cns-parse-state-header-accepts-any-label.md`, and `.vibe/decisions/023-statedef-numeric-header-fields-unevaluated-expression-escape-hatch.md` (numeric fields; boolean fields extend the same pattern per backlog item 046).

Defined in: `cns/statedef.go`, `cns/parser.go`

## Controller
| Field | Type | Notes |
|---|---|---|
| Type | string | Controller type (`.cns [State N]` "type" parameter, e.g. "ChangeState", "VelSet") |
| Triggers | []string | Trigger condition expressions, verbatim and unevaluated, in file order; nil/empty means the controller runs unconditionally |
| Parameters | map[string]string | Remaining key/value parameters, verbatim and unevaluated, keyed by lowercase parameter name |

A controller's effect (e.g. which state a "ChangeState" controller transitions to) is just another `Parameters` entry, not a dedicated field.

`json:"..."`-tagged (`type`, `triggers`, `parameters`).

Defined in: `cns/statedef.go`, `cns/parser.go`

## Document (cns)
| Field | Type | Notes |
|---|---|---|
| StateDefs | []StateDef | Decoded the same way `Parse`'s return value is, for convenient structured access |
| source | []byte | Unexported; the exact bytes `ParseDocument` read, replayed verbatim by `Serialize` |

Write-path type: `ParseDocument`/`Document.Serialize` round-trip an unmodified `.cns` file byte-for-byte, including comments, block ordering, and unrecognized sections. Mutating `StateDefs` does not change what `Serialize` writes; `SerializeEdited` is the edit-aware path (ADR 033). Mirrors `air`'s and `def`'s own `Document` (see above).

Defined in: `cns/document.go`

## StateType / MoveType / PhysicsType
String-based enums matching `.cns [Statedef N]` header tokens.
| Type | Values | Notes |
|---|---|---|
| StateType | `StateTypeStanding` ("S"), `StateTypeCrouching` ("C"), `StateTypeAir` ("A"), `StateTypeLiedown` ("L"), `StateTypeUnchanged` ("U") | "type" parameter |
| MoveType | `MoveTypeAttack` ("A"), `MoveTypeIdle` ("I"), `MoveTypeHit` ("H"), `MoveTypeUnchanged` ("U") | "movetype" parameter |
| PhysicsType | `PhysicsStanding` ("S"), `PhysicsCrouching` ("C"), `PhysicsAir` ("A"), `PhysicsNone` ("N"), `PhysicsUnchanged` ("U") | "physics" parameter |

Defined in: `cns/statedef.go`

## Palette
`[256]color.RGBA` — a resolved color table, indexed by a decoded sprite's palette index bytes. Produced by `DecodeV1Palette`/`ResolveV1Palette`, `DecodeV2Palette`/`ResolveV2Palette`, or `DecodeExternalPalette` (an external `.act` file, used as an optional `override` argument in place of a sprite's own).

Defined by the external `github.com/openkakutou/sff` module (item 035); consumed in: `cmd/wasm/main.go` (palette-override support)

## CommandFile
| Field | Type | Notes |
|---|---|---|
| Remap | map[string]string | Physical button -> remapped button (`.cmd [Remap]`); nil/empty means no remapping is defined (an Ikemen GO extension not present in every MUGEN 1.0/1.1 `.cmd` file) |
| Defaults | CommandDefaults | File-level command-recognition defaults a Command falls back to |
| Commands | []Command | Input command definitions (`.cmd [Command]` sections), in file order |
| States | []cns.StateDef | The linked "always" state (`[Statedef -1]`/`[State ...]`), parsed via `cns.Parse` against the same source text rather than reimplemented |
| RealStates | []cns.StateDef | `States` without the synthesized `[Statedef -1]`: only the states from the first real `[Statedef ` header on, the ones Ikemen GO compiles (it skips every line before it); equal to `States` when nothing was synthesized, nil when the file has no real header; not part of the JSON contract (`json:"-"`), feeds `Character.States` |

`json:"..."`-tagged (`remap`, `defaults`, `commands`, `states`).

Populated by `Parse(r io.Reader) (CommandFile, error)`, which reads `[Remap]`/`[Defaults]`/`[Command]` `.cmd` text into this shape while delegating the shared state-controller block to `cns.Parse` (synthesizing an implicit `[Statedef -1]` header first when the source omits one entirely, per real-world files). Written back out by `Serialize(w io.Writer, file CommandFile) error`. Wired into the root `Character` as `Character.Commands` (item 059), its `RealStates` merged into `Character.States` (`.vibe/decisions/035`). See `.vibe/decisions/025-cmd-package-reuses-cns-for-state-triggering-block.md` and `.vibe/decisions/026-cmd-parse-synthesizes-implicit-statedef-minus-1-header.md`.

Defined in: `cmd/command.go`, `cmd/parser.go`, `cmd/serializer.go`

## CommandDefaults
| Field | Type | Notes |
|---|---|---|
| Time | int | Default input-recognition buffer window, in ticks (`.cmd` "command.time") |
| ZeroTime | bool | the file writes a "command.time" that reads 0 (ADR 047) |
| BufferTime | int | Default recognized-command duration, in ticks (`.cmd` "command.buffer.time") |

`json:"..."`-tagged (`time`, `bufferTime`).

Defined in: `cmd/command.go`

## Command
| Field | Type | Notes |
|---|---|---|
| Name | string | Identifies this command (`.cmd` "name"); referenced by a linked state controller's trigger, e.g. `command = "holdback"` |
| Input | string | Raw, unevaluated MUGEN/Ikemen input-sequence expression (`.cmd` "command", e.g. `"~D, DF, F, a"`), stored verbatim rather than decomposed — mirrors `cns.Controller`'s own unevaluated Triggers/Parameters |
| Time | int | Per-command override of CommandDefaults.Time; 0 means "not set" |
| BufferTime | int | Per-command override of CommandDefaults.BufferTime; 0 means "not set" unless ZeroBufferTime |
| ZeroTime, ZeroBufferTime | bool | the file writes a "time", a "buffer.time" that reads 0 (ADR 047) |

`json:"..."`-tagged (`name`, `input`, `time`, `bufferTime`).

Defined in: `cmd/command.go`

## Document (cmd)
| Field | Type | Notes |
|---|---|---|
| File | CommandFile | Decoded the same way `Parse`'s return value is |
| source | []byte | Unexported; the exact bytes `ParseDocument` read, replayed verbatim by `Serialize` |

Write-path type: `ParseDocument`/`Document.Serialize` round-trip an unmodified `.cmd` file byte-for-byte, including comments and section ordering. Mutating `File` does not change what `Serialize` writes; `SerializeEdited` is the edit-aware path (ADR 033). Mirrors `air`'s/`def`'s/`cns`'s own `Document`.

Defined in: `cmd/document.go`

## Script (zss)
| Field | Type | Notes |
|---|---|---|
| Preamble | string | Raw content preceding the first block header (typically a file banner/comment block), preserved verbatim |
| Blocks | []Block | This script's Statedef/Function blocks, in file order |

`json:"..."`-tagged (`preamble`, omitted when empty; `blocks`). `Serialize` appends a missing trailing newline.

Populated by `Parse(r io.Reader) (Script, error)`, which splits `.zss` text into blocks at each `[Statedef ...]`/`[Function ...]` header line. Written back out by `Serialize(w io.Writer, script Script) error`. Not yet wired into the root `Character` struct. See `.vibe/decisions/027-zss-block-structure-header-parsed-body-raw.md`.

Defined in: `zss/script.go`

## Block (zss)
| Field | Type | Notes |
|---|---|---|
| Kind | BlockKind | `"Statedef"` or `"Function"` |
| Number | int | Statedef's state number; unused (zero) for Function |
| HeaderParams | map[string]string | Statedef's semicolon-separated `key: value` header fields, lowercase-keyed, unevaluated; unused (nil) for Function — mirrors `cns.Controller.Parameters` one format up |
| Name | string | Function's name; empty for Statedef |
| Params | []string | Function's parenthesized parameter names, in order; empty for Statedef or a parameterless Function |
| Ret | []string | Function's declared return variable name(s), in order; empty for Statedef or a Function declaring no return value |
| Body | string | The block's full script text — everything between this block's header and the next (or EOF) — kept verbatim as raw, unevaluated Lua-like source; this repo parses `.zss` structure only, it does not execute the scripting language (see `.vibe/decisions/027-zss-block-structure-header-parsed-body-raw.md`) |

`json:"..."`-tagged (`kind`, `number`, `headerParams`, `name` omitted when empty, `params`, `ret`, `body`); `number`/`headerParams`/`params`/`ret` are always present (no `omitempty`).

Defined in: `zss/script.go`

## Document (zss)
| Field | Type | Notes |
|---|---|---|
| Script | Script | Decoded the same way `Parse`'s return value is |
| source | []byte | Unexported; the exact bytes `ParseDocument` read, replayed verbatim by `Serialize` |

Write-path type: `ParseDocument`/`Document.Serialize` round-trip an unmodified `.zss` file byte-for-byte. Mutating `Script` does not change what `Serialize` writes; `SerializeEdited` is the edit-aware path (ADR 033). Mirrors `air`'s/`def`'s/`cns`'s/`cmd`'s own `Document`.

Defined in: `zss/document.go`
