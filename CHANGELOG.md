# Changelog

All notable changes to this project will be documented in this file.

The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.0.0/),
and this project adheres to [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

## [Unreleased]

## [0.44.0] - 2026-12-30

### Added
- The 3D character format has an optional `cartoon` property (docs/3d-character-extension.md): flat tones and an outline of a given width. Version 1 readers that do not know it are not affected.

### Fixed
- `air.Interpolate` computes in single precision, as Ikemen GO: a blend cut to a whole number was one step off on some ticks.

## [0.43.0] - 2026-12-25

### Added
- `def.CharacterInfo` and `Character` give `DisplayName`, `LifebarName`, `PalDefaults` (`pal.defaults`, read as Ikemen GO's list) and `PalKeymap` (the keys the first `[Palette Keymap]` writes; `def.PaletteKeys` is their order), and the saves write them. On the wire: `displayName`, `lifebarName`, `palDefaults`, `palKeymap`.
- `cmd.Command` and `cmd.CommandDefaults` tell a time written as 0 from no time: `ZeroTime`, and `ZeroBufferTime` for a command's `buffer.time` (`zeroTime`, `zeroBufferTime`, only sent when true). docs/api.md says how `engine` and `game` drop their second readings of these files with this.
- `loadStates(def, cns, cmd, stateFiles[, { light: true }])` (Go: `LoadStates`, `CharacterStates.JSON`) gives every state of a character's files with its controllers, without reading the animations, the sprites and the sounds: the fields `stateDefs`, `commands`, `scripts` and `states` of `load`, to put on a character loaded with `{ controllers: false }`. `light` gives each trigger line once (`triggers` and `triggerNumbers`) where a controller has it three times. In Node, warm, call and `JSON.parse`, CPU: Kung Fu Man 117 ms and 0.48 MB for a second `load`, 46 ms and 0.22 MB for the light states; Link 332 ms and 1.58 MB, 125 ms and 0.59 MB; Dizzy 477 ms and 3.42 MB, 275 ms and 1.23 MB.
- `openSff(bytes)` keeps a sheet in the module and gives a handle that `load` and `resolveSprites` take in place of the bytes; `closeSff(sheet)` frees it. One sprite of Dizzy (29 MB sheet): 15 ms of CPU with the bytes, 4 ms with the handle.

### Changed
- Clearing the default time of a `.cmd` (`Defaults.Time = 0`) takes its line out instead of writing `command.time = 0`, which Ikemen GO reads as a window in which only a command of one step completes; `Serialize` no longer writes it either.

### Fixed
- The times of a `.cmd` are read as Ikemen GO reads them: `time = 0]` is 0, `12f` is 12, any other text (quotes included) is 0, and the number is clamped. They were ignored, and the command took the default 15 ticks (`cpu7` of `cvs2_honda.cmd`, `cvs2_bison.cmd`, `cvs2_zangief.cmd` and `cvs2_nool.cmd`, `ROBO-KY_MK-II.cmd`, `JOJO.cmd`, `joseph.cmd`, `mario.cmd`).
- A `.def` with a section header that does not close is loaded: the line is skipped with those under it, as in Ikemen GO. It was refused whole (`Parace_L'sia.def`).
- A section of a `.def` or `.cmd` is named by the text up to its first `]` or space, as Ikemen GO names it: `[Info] x]` is `[Info]`, `[Info ]` is not. No file of the two collections has either.
- A `localcoord` in quotes is read with them, as Ikemen GO does (`"640,480"` is 0 by 480).

## [0.42.0] - 2026-12-24

### Added
- `load` takes an options object as its ninth argument (`{ controllers: false, sounds: false }`, Go: `Character.LeaveOut`): the controllers of the states and the bodies of the `.zss` blocks, and the decoded sounds, are left out and a state keeps `controllerCount`; the new call `loadState(bytes, number, format)` (Go: `StatesOfFile`) gives one state's controllers back. The call without options is unchanged. On Dizzy without a `.snd` the JSON goes from 3.39 to 0.79 MB and the call from 360 to 222 ms in Node.
- The `Interpolate Offset|Scale|Angle|Blend` lines of an `.air` are kept: `Animation.InterpolateOffset`, `InterpolateScale`, `InterpolateAngle` and `InterpolateBlend` list the frame each directive points at (the number of frames read before it, as Ikemen GO records it), and a frame holds the `xScale`, `yScale` and `angle` its line writes. They are written by `Serialize` and by `SerializeEdited` (a directive line follows the frame it is above when frames are inserted or deleted, and is added or taken out when the list asks), and `air.Interpolate` (WASM `interpolate`) gives what they add to an element at a tick, for the engine, the lifebar and the game. In the collection, 5 of the 505 `.air` files use them (Akiha, Riesz, Ragna, Akira, Bowser).

## [0.41.0] - 2026-12-24

### Added
- `air.ActionSpans` and the WASM call `actionSpans(bytes)` give the lines of each action of an `.air`, with the line of each frame and of each Clsn declaration; `stateSpans` now gives the line of each controller of a state (`controllers`) and names the blocks of a `.cmd` (`section`, `sectionIndex`: the lines of each `[Command]`).

## [0.40.0] - 2026-12-24

### Added
- `saveSff` starts from nothing: empty bytes are a new version 2 sheet, `EmptySff(1)` (WASM `emptySff(1)`) a new version 1 sheet, and the first sprite added gives it its palette or true colour. Deleting the only sprite of a version 1 sheet no longer panics: the sheet is left with no sprite.

## [0.39.0] - 2026-12-24

### Changed
- A `.cns` or `.cmd` save writes a Statedef header with the fields the model says were written: a field the source left out stays out (Ikemen GO keeps the fighter's value for it; `ctrl = 0` would set it), `velset` is written, and a field that is written as 0 is told by an entry of `StateDef.Written`. A state an editor creates sends the typed fields it sets and a `written` entry for each zero it means to write. Fields with a value other than 0 are written as before.

## [0.38.0] - 2026-12-24

### Added
- `cns.StateSpans` and the WASM call `stateSpans(bytes)` say on which lines each state of a `.cns`, `.st` or `.cmd` file stands (header line, first and last line, 1-based), for an editor that shows a state as the text of its file; checked on 3,222 files of the collection.
- `FuzzDocument` in the `def`, `air`, `cns`, `cmd` and `zss` packages, run for 20 s each on CI; real files (Kung Fu Man, three Ikemen GO `.zss`) in `testdata/` with a byte-exact and single-edit test in the default suite; `CHARACTER_CORPUS_REQUIRED=1` makes the corpus tests fail instead of skip.

### Fixed
- A `.zss` header that never closes no longer takes time in proportion to the square of the file (40,000 lines: 26 s, now 11 ms).
- `trigger65536 = 1` no longer adds 65,535 empty groups to a controller (3,000 such controllers took 67 s and 4.7 GB); a line more than 256 groups past the last group stays in `Triggers` and `TriggerLines`.
- The LCS tables of the edit paths of `.air`, `.cns`, `.cmd` and `.zss` stop at 4,000,000 cells; above it the items are paired by position.
- `Serialize` of `.cns` and `.cmd` writes `triggerall` and the numbered trigger keys as they were read, so a `triggerall` is no longer turned into an OR group.
- A `.def` save writes `intro.storyboard`, `ending.storyboard` and the move lists, and `Serialize` writes the versions.

## [0.37.0] - 2026-12-24

### Added
- `SerializeSff` and the WASM call `saveSff` write a sprite sheet (v1 or v2) with sprites added, replaced and deleted: the original bytes are sent once, the edits are a list whose pixels travel in typed arrays. A sprite no edit names keeps its picture, axis and palette, and the palette files that recolour it, as Ikemen GO reads the sheet (not as the sff library does, which differs for links and for the palette marker), including one that linked to, copied or shared the palette of a replaced or deleted sprite; a sprite key held twice is deleted twice. A sprite a palette file reaches takes only colours of that palette (a replace of it, or an add or replace of (0,0) or (9000,0), with others is refused), a new v2 palette bank is made outside group 1, and a bank of group 1 other than (1,1) is never the target of an image. An image that does not fit the sheet (more than 255 colours in a v1 sheet, true colour in a sheet of version 2.00, a size or a number over what the format holds) is refused with the sprite named.
- `LoadFSLazySounds` and `Character.Sound`: the sounds are listed from the .snd file's index at load and each is decoded the first time it is asked for; a broken sound's `Error` shows then, not at load.

### Changed
- Files of known size (sprite sheet headers of a file with `ReadAt`, sound and state files) are no longer read through `io.ReadAll`'s growing buffer; a sprite sheet is not read whole to read its headers.
- A `.zss` save takes back the Shift-JIS bytes of the lines that were not edited and reads the saved text again, as the other formats do (7 files in the collection). A comment above a block header is part of the block before it when read: removing that block no longer fails the read-back.
- A `.def` save writes `mugenversion` and `ikemenversion` (added, changed or removed in place, unquoted); they were refused by the read-back.
- A value that keeps Shift-JIS bytes of the file and has text typed into it is refused, naming the field: Ikemen GO decodes such a value as Shift-JIS as a whole and the typed text would be garbled. A value typed again whole, or an ASCII change, is saved as before.

### Fixed
- An `.air` action is patched, not written again, when it has several `Loopstart` markers, stacked `Clsn` blocks or a block after its last frame, and when `LoopStart` moves together with frames added or deleted: its comments, Interpolate lines and Clsn defaults stay. Deleting a frame also takes the blocks right above it that Ikemen GO read and replaced (they would have drawn for the next frame).

## [0.36.1] - 2026-12-24

### Fixed
- Sprite sheets of version 1 are read as Ikemen GO reads them (sff v0.12.0): a sprite that links to another shows that one, with its palette, and not the sprite before it. In a real collection 74,029 sprites of 394 characters change, out of 686,156.

## [0.36.0] - 2026-12-23

### Fixed
- Saving a character through the WASM module keeps the Shift-JIS text of the lines that were not edited: a `.cmd`, `.cns`, `.def` or `.air` file whose model went through JSON had every name outside the edit replaced by U+FFFD (Takuma XIII: 44,972 bytes differ, and 124 of the 523 `.cmd` files of the real collection had their other lines rewritten).
- A box edited on an `.air` frame that reads a `Clsn1Default`/`Clsn2Default` gives that frame a `ClsnN:` block of its own and leaves the rest of the animation as written; it used to rewrite the whole animation. A box added or removed changes the count and one box line, not the whole block.

### Changed
- A save of a `.def`, `.air`, `.cns` or `.cmd` file reads the saved text again and fails, naming the field (for example `commands[1].name`), when it does not give the model that was asked for.

## [0.35.0] - 2026-12-23

### Changed
- Opening an SFF v1 sheet over 100 MB takes about 0.2 s in a browser instead of 4 to 6 s (sff v0.11.0). One image that cannot be decoded no longer refuses its whole sheet: the error comes when that sprite is shown.

## [0.34.0] - 2026-12-22

### Added
- The width and height a character is made for (`[Info]` `localcoord`), as Ikemen GO reads them: `LocalCoordWidth` and `LocalCoordHeight`.

### Fixed
- When a controller or a state writes the same setting twice, the first one counts, as in Ikemen GO; the last one did. This changes how 383 characters of the real collection are read: some of their moves will behave differently, as they do in Ikemen GO.
- The name of a line ends where Ikemen GO ends it: `trigger1 time = 0` is `trigger1`, `anim := 9185` is `anim`, `var(19):=var(21)` is `var(19)`. 91 files of the real collection read differently, Koichi Hirose, Natsu and Mario first. A line Ikemen GO skips is skipped.
- A line of any length is read in `.def`, `.cns`, `.cmd` and `.zss` files, as in Ikemen GO: over 64 KiB, the whole file used to fail.

## [0.33.0] - 2026-12-22

### Added
- The number of a `[Statedef]` is read as Ikemen GO reads it: `+1` is its special state -10, text is state 0, and `const(name)` gives the name of the constant to look up (`NumberRaw`, `ConstantName`). Such headers used to make the whole file fail.

### Fixed
- The sprites of an SFF v2 sheet that reuse another sprite's image are drawn (sff v0.10.4): 77 characters of the real collection have some.
- Reading a character with many trigger lines is faster than in v0.32.0.

## [0.32.0] - 2026-12-22

### Added
- A controller lists its trigger lines in the order of the file (`TriggerLines`), with whether Ikemen GO reads each one while a lower-numbered trigger is still missing: it ignores an error there, and refuses the character for the same error elsewhere.

### Fixed
- A line such as `var(42+(var(42)>=1)) = (enemynear,stateno)` is cut at its first `=` outside parentheses, as in Ikemen GO: Tokinomiya Kamui and Zenia Valov lost these variables.

## [0.31.1] - 2026-12-22

### Fixed
- A text file that starts with an invisible UTF-8 mark no longer loses its first section: the mark is dropped as Ikemen GO does, for every text format, and written back on saving.
- In a `.cmd` without a `[Statedef -1]`, whose controllers Ikemen GO ignores, removing the first controller or adding one before it no longer writes that header, which brought the ignored controllers to life.
- A `[Command]`, `[Remap]` or `[Defaults]` line without its closing bracket is skipped with its lines, as in Ikemen GO, instead of refusing the file.

## [0.31.0] - 2026-12-22

### Fixed
- A `[State ...]` or `[Statedef ...]` line is a header only when Ikemen GO takes it for one: it must end with `]` once its comment is cut. Under a line such as `[State -2, Blocking` or `[State 1]x`, the lines are skipped, as Ikemen GO skips them, instead of being read as a controller. Over the 98 real characters concerned, 112 controllers Ikemen GO never runs are no longer read; saving an edited file keeps the skipped lines.

### Added
- `cns.IsStatedefHeader` and `cns.IsStateHeader` tell whether Ikemen GO takes a line for such a header.

## [0.30.1] - 2026-12-13

### Fixed
- A `.cmd` is read as Ikemen GO reads it: a section named `[Command 1]` (any name starting with "command") is a command, only the first `[Remap]` and the first `[Defaults]` are read, and a key written twice in a section keeps its first value. A command reads only `time` and `buffer.time`, not the `[Defaults]` spellings `command.time` and `command.buffer.time`. Over 523 real `.cmd` files, 34 of 52,633 commands change, each now matching Ikemen GO. Saving an edited `.cmd` changes the line that is read and leaves ignored repeats as they were written.

## [0.30.0] - 2026-12-13

### Fixed

- A web build call that hits an internal error now returns its usual result with an error naming the call and the cause, instead of returning nothing and losing the message.

### Added

- `OverlayDefInfo` applies an edited character info JSON onto the original `.def` (keys the JSON leaves out keep their original value), the rule the web build's `saveDef` uses, now available to native callers too.

## [0.29.4] - 2026-12-11

### Fixed

- Character animations are read as Ikemen GO reads them: an animation with no frame plays the next animation of the file, a loop start written after the last frame loops where Ikemen GO loops, a frame field or collision-box count that is not a plain number is read the way Ikemen GO reads it instead of dropping the frame, and when two collision-box declarations precede a frame the last one wins. A huge declared box count no longer exhausts memory, and editing an animation whose loop start follows its last frame keeps its other lines.

## [0.29.3] - 2026-12-11

### Fixed

- A missing file a character references is again looked up through the file system, so the web game, which watches those lookups to fetch what it lacks, finds it again (it no longer saw them in 0.29.2).

## [0.29.2] - 2026-12-11

### Fixed

- A character can no longer make the game read a file outside its own folder: a file it references (sprites, animations, commands, states, sounds, palettes, move list, external sounds) is refused with a clear error when it is a symbolic link or goes through one, when its path is absolute or leaves the folder, when it is not a regular file, or when it is larger than 1 GiB. Mixed-case and backslash references inside the folder still load; a `..` that leaves the folder of the `.def`, which no character of the local corpora uses, is now refused.

## [0.29.1] - 2026-12-08

### Fixed

- Saving an edited animation file now changes only what was edited. Before, a file holding a `Copy Action` that cannot be resolved could not be saved at all, and an edit could corrupt a `Copy Action` line. An edit could also drop the comments and `Interpolate` lines of an action written with `Loopstart:`, or with lines the reader skips. Changing one collision box could rewrite the wrong one when the boxes were not listed in order, and a frame added before the first one could lose a default collision box.

## [0.29.0] - 2026-12-08

### Changed

- Loading a character no longer reads its intro and ending storyboards' images and sounds, which made each load slower and heavier. `Intro` and `Ending` still hold the parsed storyboard, and now `Dir`, the folder it was found in; their `Sprites` and `Sounds` are gone. The new `LoadStoryboardFiles` reads the images and sounds of a storyboard when it is played.

## [0.28.0] - 2026-12-07

### Added

- A character's intro and ending storyboards (the `[Arcade]` `intro.storyboard` and `ending.storyboard` keys of its `.def`) are read and returned by `Load` and `LoadFS` as `Intro` and `Ending`: scenes, fades, layers, sounds, music, the storyboard's own animations, and the sprites and sounds it uses, with the defaults Ikemen GO applies. The storyboard path is looked up in the character's folder, like the other files. A storyboard that cannot be read is reported without stopping the load. Saving a `.def` keeps and writes the `[Arcade]` section.

## [0.27.0] - 2026-12-07

### Added

- A sample 3D character, "Mannequin", for apps to test against: a rigged model with every standard action of the 3D character specification, two palettes, and its own attacks. It is free to use and redistribute (CC0), and its Blender source and export script are included so the model can be regenerated.

## [0.26.0] - 2026-12-06

### Added

- 3D characters: the `.def` `model` key and the `.air` `Pose3D:` frames are read and written, alongside sprite frames in the same action. A `.def` with a `model` no longer needs a `sprite` entry. A malformed `Pose3D:` line is reported as an error.

## [0.25.0] - 2026-12-04

### Added

- Every push and pull request is now checked (formatting, build, vet, tests, the WebAssembly build and its smoke test), so a regression shows on the commit instead of at release time; a release publishes only after the same check passed.

## [0.24.0] - 2026-11-30

### Added
- A loaded character now carries the full table of states it will run, built the way Ikemen GO builds it: its state files in order, then the states of its command file, then its common state file. The first definition of a state wins; negative states add up across files the way Ikemen GO does it. Each state names the file it comes from. A state file that cannot be found or read does not stop the load: it is listed with the reason. Loading can be given extra folders to look in, such as the game's folder holding the shared common states. The web build accepts every state file (`.cns` and `.zss`) through its state files argument and returns the same table.

### Changed
- A character definition read with a key written twice, or with a second `[Info]` or `[Files]` section, now keeps what Ikemen GO keeps: the first value of a key and the first section of each kind. Saving an edited definition changes those same lines, and removing a state file also removes its ignored repeats so it does not come back.

## [0.23.2] - 2026-11-30

### Fixed
- Animation files Ikemen GO loads no longer fail to load on a broken `[Begin ...]` line (found in a real Dragon Ball character): an action header is read exactly as Ikemen GO reads it, any other bracket line ends the action and is skipped, a header without digits is action 0, very long lines are read, and renumbering such an action is saved.

## [0.23.1] - 2026-11-21

### Fixed
- sff v0.10.0: a sprite with truncated PCX data loads as Ikemen GO loads it instead of failing the character (Yamcha).

## [0.23.0] - 2026-11-21

### Added
- `.air` `Copy Action N` (Ikemen GO): the action takes the frames and loop start of action N, through a chain of copies up to 8 links; one whose target is missing or itself is dropped, as Ikemen GO's resolveCopyAction does.

## [0.22.0] - 2026-11-21

### Fixed
- `.air` Clsn box lines are read as Ikemen GO reads them (anim.go readClsn): any line starting with `Clsn` and holding an `=` (Blanka SFA's `Clsn[0]=...` included), its optional `[n]` placing the box, blank lines skipped, numbers read leniently; a malformed box line or fewer boxes than declared no longer fail the whole file, the frame keeps the boxes found.

## [0.21.0] - 2026-11-21

### Fixed
- Files Ikemen GO loads no longer fail to load, found by running 373 corpus characters: a `[Statedef N ...]` or `[Begin Action N ...]` header ignores the text after its number (Ikemen GO's Atoi); `[State]` blocks outside any Statedef are skipped with their lines, as after a section that is not `[State ...]`; an `.air` line that is not a frame Ikemen GO reads is skipped instead of failing the file; `Loopstart:` starts the loop; a Clsn declaration is read as Ikemen GO does, so a misspelled default (`Clsn2Defailt`, `Clsn1deault`) declares the next frame's boxes only.

## [0.20.0] - 2026-11-21

### Added
- `.def` [Info] `mugenversion` and `ikemenversion` are read as written into `CharacterInfo` and `Character` (`MugenVersion`, `IkemenVersion`), empty when absent: an engine chooses MUGEN or Ikemen GO behaviours from them.

## [0.19.0] - 2026-11-20

### Added
- Ikemen GO move lists: the `movelist`, `movelist0`, `movelist1`... entries of a character's `.def` are now read, and each referenced text file is loaded as written (glyph tokens included) next to the character, one entry per declared key; a file that is missing or unreadable is reported on its entry instead of failing the load, and the entries are kept byte-for-byte when a `.def` is saved. The WebAssembly build returns them too, from an optional extra `load` argument. MUGEN characters load as before.

### Changed
- Breaking for Go callers: loading a character from bytes takes one more argument, the move list files by name (pass nothing when there are none).

## [0.18.0] - 2026-11-20

### Added
- `LoadFS(fsys, name)` loads a character from any `io/fs` file system (an in-memory map, an embedded folder, a game folder) exactly as `Load` does from disk: referenced files are found next to the `.def`, with Windows backslashes and mismatched letter case accepted, and a reference that leaves the file system's root is reported as a missing file. `Load` shares the same resolution, so what it loads and its error messages do not change.

## [0.17.0] - 2026-11-19

### Added
- A parsed `.cns` state now records which optional header fields it writes (anim, ctrl, velset, poweradd, juggle, facep2, sprpriority and the persist flags), with each one's text, so an engine can tell an omitted `ctrl` from `ctrl = 0` as Ikemen GO does; the WebAssembly build returns it too.

## [0.16.0] - 2026-11-19

### Added

- A state controller from a combat logic or command file now also lists its `triggerall` conditions and its numbered trigger groups (`trigger1`, `trigger2`, ...) separately, so a game can tell "all of these" from "any of these groups"; trigger numbers after a gap are ignored, as in Ikemen GO. The existing flat trigger list is unchanged.

### Fixed

- A `.zss` state header spread over several lines with a `#` comment at the end of a line no longer swallows the next state: Ikemen GO's Kung Fu Man light punch (state 200) now gets its own header and script.

## [0.15.0] - 2026-11-17

### Added

- The format of OpenKakutou 3D characters is now specified: how a character definition names its 3D model, how an animation file lists 3D poses next to sprite frames, how palettes and facing work, and which standard actions a 3D character must provide.

## [0.14.1] - 2026-11-09

### Fixed

- The browser build's built-in self-check no longer reports a false sound-loading failure, and it now runs automatically before every release.

## [0.14.0] - 2026-11-09

### Added

- Ikemen GO scripts whose state header names its state by a constant (such as the dizzy, guard-break and tag scripts shipped with Ikemen GO) or by a relative offset now open instead of being rejected; the state number is kept exactly as written and saved back unchanged.

## [0.13.0] - 2026-11-08

### Added

- Saving an edited character file (`.def`, `.air`, `.cns`, `.cmd` or `.zss`) now rewrites only what was changed: comments, blank lines, the order of sections and the formatting of everything else stay exactly as in the original, so a one-value edit shows up as a one-line difference. An added animation, state, command or script block goes right after the one before it; a removed one disappears together with the comments just above it; a renumbered one keeps its comments. Ikemen GO extra values on an animation frame (scale, angle) are kept when that frame is edited. Checked against about 4,300 real community character files: saving them unchanged reproduces each one exactly, and a single edit changes only its own lines.

### Fixed

- Opening an animation file with a negative or absurdly large collision-box count no longer hangs or crashes the load.

## [0.12.0] - 2026-11-08

### Added

- Loading a character now also reads the Ikemen GO state scripts (`.zss`) its definition declares, picking them out the way Ikemen GO does: among the state files and the common state file, by their `.zss` extension, falling back to a same-named `.zss` file when the declared one is missing, and alongside any `.cns` files. Each script's states and functions come back with the character, including from the web build, which accepts the scripts as an optional extra input. A missing or malformed script does not stop the character from loading: that script comes back empty with a message naming it. A character without a constants (`cns`) file now loads too. Saving an unmodified script, or an unmodified character definition, still reproduces it exactly.

## [0.11.0] - 2026-11-07

### Added

- Loading a character now also reads its input command (`.cmd`) file and makes the parsed commands available alongside the rest of the character, including from the web build, which accepts the command file as an optional extra input. A command file that is missing, unreadable or malformed does not stop the character from loading: the character comes back without commands and a message saying what went wrong. Saving an unmodified command file still reproduces it exactly.

## [0.10.0] - 2026-10-06

### Added

- A sound file with one or more undecodable sounds now still loads: every sound that works is available as usual, and each broken one stays listed under its own group and number, flagged with a message saying which sound failed and why. A sound file that is entirely invalid still reports an error.

## [0.9.1] - 2026-09-25

### Fixed

- A character's `.snd` v1 sound file now reports the correct sample number for every sound: most sounds sharing a group with more than a couple of samples were previously silently colliding onto the same sample number instead of keeping their own distinct one, via the updated `snd` dependency (v0.3.1).

## [0.9.0] - 2026-09-25

### Added

- A character's sound effects (`.snd`) are now decoded and exposed, the same way sprites already are: loading a character resolves its sound file and makes every decoded sound group/sample available, both from Go and through the WASM contract. A character with no sound file (a common, legitimate case) still loads normally with no sounds; a sound file that's declared but missing or unreadable still reports a clear error, matching how every other referenced file already behaves.

## [0.8.0] - 2026-09-05

### Added

- Existing `.cmd` (input command) files can now be read from a browser, not just saved: a WASM consumer can parse a character's command file into its structured remap/defaults/commands/state data, then edit and save it back — completing the load-edit-save round trip for command files.

## [0.7.1] - 2026-09-02

### Fixed

- Now uses the latest version of the underlying sprite sheet library, which fixes two real-file loading bugs: a character sheet's last sprite could fail to load entirely when it reused an earlier sprite's palette, and legitimate extreme-aspect-ratio sprites were rejected as implausibly large.

## [0.7.0] - 2026-08-11

### Added

- Loading a character now exposes its full metadata (author, and every referenced file: sprite, animation, sound, command, combat logic, extra state files, palettes) to WASM consumers, not just its name — e.g. `character-viewer-web`'s characteristics panel can now show a character's author.
- Edited characters can now be saved back to `.def`/`.air`/`.cns`/`.cmd`/`.zss` from a browser: saving an unedited character reproduces the original file exactly, byte for byte, while an actual edit is written out as valid, re-loadable file content; an invalid save request reports a clear error instead of crashing.

### Fixed

- Fixed loading a character whose `.def` references a sprite/animation/combat-logic file under different letter casing than the actual file on disk (e.g. `Kyoxiii.air` referencing an actual `KyoXIII.air`) — a legacy of MUGEN/Ikemen historically running on case-insensitive Windows filesystems, which caused a spurious "file not found" error on Linux and in the browser; the second-largest cause of character loading failures found in a real-character corpus scan.
- Fixed loading a character whose file references (sprite/animation/combat-logic file) use Windows-style backslash-separated paths (e.g. `states\constants.cns`) — these were treated as one literal filename instead of a path into a subfolder, causing a spurious "file not found" error on Linux and in the browser; this was the single largest cause of character loading failures found in a real-character corpus scan.
- Fixed animation files being rejected when a collision box line has a space before its `[index]` bracket (e.g. `Clsn2 [0] = -17, -97, 18, 2`), a real-world authoring style found in several real characters (e.g. King of Fighters "Mai (98)") that real MUGEN/Ikemen engines tolerate.
- Fixed animation files being rejected when a frame line's numeric field has extra content after a valid number (e.g. `143 0` instead of `143`), or is left blank — a broken value copy-pasted across several unrelated real characters (e.g. Dragon Ball "Goku", Guilty Gear "Axl" and "Baiken") that real MUGEN/Ikemen engines tolerate.
- Fixed loading a `.def` file that has no `[Files]` section — most often an Ikemen GO storyboard/intro/ending screen definition sitting inside a character's own folder alongside the real character `.def` — producing a confusing, low-level "is a directory" error instead of clearly stating the file doesn't look like a character definition.
- Fixed animation files being rejected when a collision box default declaration keyword is misspelled as `Clsn1deault`/`Clsn2deault` (missing the "f" in "Default") — a real-world authoring typo found in a real character (Darkstalkers "Donovan") that is now tolerated as the correctly spelled declaration.
- Fixed combat logic files being rejected because of a decorative section-banner line (e.g. a lone `[` used as a divider, surrounded by comment lines) with no closing bracket anywhere nearby — a real-world authoring style found in a real character (King of Fighters "Shun Ei") that real MUGEN/Ikemen engines tolerate, now skipped the same way an unrelated but properly closed bracket line already was.
- Fixed animation files being rejected when a comment-like line starts with `:` instead of the standard `;` marker (e.g. `: Kagerou No Mai (RBS version)`) — a real-world authoring style found in a real character (King of Fighters "Mai (98)") that is now ignored the same way a standard comment line already was.
- Fixed animation files being rejected when a combat-logic block (`[Statedef N]` and its `[State ...]` sub-blocks) is embedded partway through the file alongside the animation data — a real-world authoring style found in a real character (One Piece "Luffy") that is now skipped, the same way an unrelated but properly recognized section already was; a genuinely malformed animation header still reports the same descriptive error as before.

## [0.6.0] - 2026-08-10

### Added

- Characters' Ikemen GO Lua-like state scripts (`.zss`) can now be read and written: state and function block boundaries, headers, and identifiers are parsed, while each block's own script logic is kept intact as-is (this library does not execute it) — an alternative to `.cns` combat logic, validated against a real Ikemen GO character's script files.

## [0.5.0] - 2026-08-10

### Added

- Characters' input command files (`.cmd`) can now be read and written: motion/button commands, their name and input-recognition timing, button remapping, and their link to the state changes they trigger — supporting both MUGEN and Ikemen GO authoring styles, validated against a corpus of real character files.

## [0.4.6] - 2026-08-10

### Fixed

- Fixed character files being rejected entirely when a combat logic (`.cns`) boolean setting (control, facing the opponent, and three related persistence settings) contains a trigger expression instead of a plain yes/no value — a real-world authoring pattern (e.g. the BlazBlue "Mai" and JoJo's Bizarre Adventure "Avdol" characters) that real MUGEN/Ikemen engines tolerate.

## [0.4.5] - 2026-08-10

### Fixed

- Fixed animation files being rejected entirely when they use Ikemen GO's "Interpolate" directive lines (Offset/Blend/Scale/Angle) to smoothly transition a property across an animation — a real-world authoring pattern (e.g. the BlazBlue "Ragna" character) that real MUGEN/Ikemen engines support.

## [0.4.4] - 2026-08-10

### Fixed

- Fixed character definition files (`.def`) being rejected entirely when a recognized section (`[Info]`/`[Files]`) contains a stray content line that isn't a real `key=value` pair (a decorative separator line or a truncated leftover key) — found in a real-file corpus (e.g. the Disgaea "Etna" and King of Fighters "K" characters) that real MUGEN/Ikemen engines tolerate.

## [0.4.3] - 2026-08-10

### Fixed

- Fixed character files being rejected entirely when their combat logic (`.cns`) contains a stray content line inside a state block that isn't a real `key=value` pair (a leftover truncated key, a decorative separator, or a comment missing its leading `;`) — a common real-world authoring pattern (the largest failure class after the missing-`]` typo, ~7% of a real-file corpus, e.g. the Arcana Heart "Aino 2" character) that real MUGEN/Ikemen engines tolerate.

## [0.4.2] - 2026-08-10

### Fixed

- Fixed character files being rejected entirely when their combat logic (`.cns`) has a state header line missing its closing `]` — a common real-world authoring typo (found in ~15% of a real-file corpus, e.g. the Bardock and Commando characters) that real MUGEN/Ikemen engines tolerate.

## [0.4.1] - 2026-08-10

### Fixed

- Fixed animation files being rejected entirely when they use a real-world MUGEN/Ikemen convention for "show no sprite on this frame" (any negative value, not just exactly `-1`, on the frame's group or image field). Some existing characters distributed in the community (e.g. Bardock) use this pattern and previously failed to load at all.

## [0.4.0] - 2026-08-09

### Added

- `.sff` v2 sprites using the RLE5 pixel compression format can now be resolved instead of reporting an error, via the updated `sff` dependency (v0.2.0). Unlike every other supported format, RLE5 support has not been validated against a real character file — none using it is known to exist yet — so it should be treated as unproven until one turns up.

## [0.3.2] - 2026-08-09

### Changed

- Sprite (`.sff`) file support now comes from the separate, independently published `github.com/openkakutou/sff` library instead of code bundled inside this project — no change in behavior, and nothing consumers of this library need to do differently

## [0.3.1] - 2026-08-09

### Fixed

- Combat logic (`.cns`) files that write a state controller header with no state number (e.g. `[State removeexplod]` instead of `[State 3000]`) — a common real-world authoring style — are no longer rejected as malformed
- Combat logic (`.cns`) files that give a numeric state header field like `anim` or `poweradd` a formula instead of a plain number (e.g. `anim = IfElse(ceil(lifemax/2) < life ,181,182)`) — also common in real character files — no longer fail to load; the formula's original text is now kept alongside the state

## [0.3.0] - 2026-08-09

### Added

- `.sff` v2 sprites with no pixel data of their own (a common "reuse the character's first sprite" shorthand real files use) can now have their image resolved instead of reporting an error

### Fixed

- `.sff` v2 sprites using the 32-bit PNG pixel format (PNG32) now show their true colors again for any pixel that isn't fully opaque: a previous fix (0.2.0) had them alpha-premultiplied, darkening semi-transparent areas, but that "fix" was itself validated against a broken comparison that silently hid the very regression it introduced
- `.sff` v2 sprites using the 8-bit indexed PNG pixel format (PNG8) now always show fully opaque colors outside their transparent index, instead of occasionally showing an unintended partial transparency some real files' own embedded color data carries

## [0.2.0] - 2026-08-08

### Added

- A sprite's actual image can now be resolved directly in a web browser via the WASM module — not just its dimensions and metadata as before — including recoloring it with an external palette file; multiple sprites can be resolved in a single call so a whole sprite sheet doesn't require one round trip per sprite

### Fixed

- `.sff` v2 sprites using the PNG-encoded pixel formats (PNG8/24/32) can now be decoded at all: their pixel data was never actually valid PNG bytes as read, because a 4-byte length header real files store ahead of the PNG data (already correctly skipped for the RLE8/LZ5 formats) was never skipped for the PNG formats
- `.sff` v2 sprites using the 32-bit PNG pixel format (PNG32) now resolve their correct colors when partially transparent: their color data is alpha-premultiplied on disk, like the 24-bit format already was, but was previously read as if it were not, distorting colors wherever a pixel wasn't fully opaque or fully transparent

## [0.1.0] - 2026-08-08

### Added

- Defined the animation and frame data model (`Animation`, `Frame`, `ClsnBox`) that will represent MUGEN/Ikemen GO character animations once `.air` file reading is implemented
- `.air` animation files can now be read into animation data: actions, frame sequences, collision boxes, and loop points are all parsed from the file's text format
- `.air` reading now handles malformed and unusual input gracefully: comment lines are ignored, malformed action headers and frame lines report a clear error naming the offending line, negative sprite group/image indices are rejected, and an empty file returns an empty result instead of an error
- Animations can now be exported back into `.air` text — actions, frame sequences, collision boxes, and loop points are all written out in valid, re-readable MUGEN/Ikemen syntax
- `.air` files can now be round-tripped without losing comments: loading a file and saving it back unchanged reproduces the original text exactly, including comment lines, so re-saving an untouched file no longer produces a noisy diff
- Defined the sprite and sprite group data model (`Sprite`, `SpriteGroup`) that will represent a MUGEN/Ikemen GO character's sprites once `.sff` file reading is implemented
- `.sff` v1 sprite sheet files can now have their header and sprite index table read, resolving each sprite's (group, image) key to where its image data lives in the file; malformed or truncated files report a descriptive error instead of crashing
- `.sff` v1 sprite image data (PCX-encoded pixels) can now be decoded into a plain pixel buffer with its width and height; corrupted or truncated pixel data reports a descriptive error instead of crashing
- Sprites can now be saved back out to a valid `.sff` v1 file, including their PCX-encoded pixel data, sprite-linking (shared pixel data), and palette-sharing settings; saved files load back correctly with no image data lost
- `.sff` v2 sprite sheet files (the Ikemen-compatible format) can now have their header and sprite/palette index tables read, resolving each sprite's (group, image) key and each palette bank's (group, number) key to where their data lives in the file, including shared/linked sprites and palette banks; malformed or truncated files report a descriptive error instead of crashing
- `.sff` v2 sprite image data can now be decoded into a plain pixel buffer, supporting both raw (uncompressed) and PNG-encoded sprites (indexed and true-color); an unrecognized or not-yet-supported encoding reports a descriptive error instead of crashing
- Sprites can now be saved back out to a valid `.sff` v2 file, including raw and PNG-encoded pixel data, sprite-linking (shared pixel data), and palette bank data with palette-linking; saved files load back correctly with no image data lost and all palette bank references preserved
- Animation frames can now be matched to their actual sprite image from a loaded sprite collection (from either `.sff` version), with a clear error reported if a frame points to a sprite that doesn't exist instead of silently showing nothing
- A character's animations and sprites can now be assembled into a single `Character`, matching each animation frame to its actual sprite image directly from that character
- Defined the character definition data model (`CharacterInfo`) that will represent a MUGEN/Ikemen GO character's name, author, and the sprite, animation, sound, command, combat logic, state, and palette files it references, once `.def` file reading is implemented
- `.def` character definition files can now be read: name, author, and every referenced file (sprite, animation, sound, commands, combat logic, extra states, palettes) are parsed from the file's text format, with unrecognized sections skipped rather than aborting the read and malformed lines reporting a clear error naming the offending line
- Character definitions can now be saved back out to `.def` text, and re-saving an untouched file reproduces it exactly — comments, section ordering, and unrecognized sections included — so re-saving without changes no longer produces a noisy diff
- A full character can now be loaded from a single `.def` file: its name, animations, and sprites (either `.sff` version) are all read and assembled automatically from the files it references, ready to use; a missing or unreadable referenced file reports a clear error instead of crashing
- Defined the combat logic data model (`StateDef`, `Controller`) that will represent a MUGEN/Ikemen GO character's states and their behavior once `.cns` file reading is implemented
- `.cns` combat logic files can now be read: every state (`Statedef`) and the behaviors it runs (state controllers) are parsed from the file's text format, with their trigger conditions and parameters kept as raw data rather than evaluated; unrelated sections are skipped rather than aborting the read, and a malformed state or behavior header reports a clear error naming the offending line
- Combat logic can now be saved back out to `.cns` text, and re-saving an untouched file reproduces it exactly — comments, block ordering, and unrelated sections included — so re-saving without changes no longer produces a noisy diff
- A full character can now be loaded from a single `.def` file with its combat logic (`.cns`) included alongside its animations and sprites, completing the full character load; a missing or unreadable combat logic file reports a clear error instead of crashing
- Animation frames using the `-1,-1` "no sprite shown" convention widely found in real MUGEN/Ikemen GO characters are now read successfully instead of being rejected as invalid, and resolve to no sprite instead of a failed lookup
- Decoded sprite pixel data can now be resolved into its actual on-screen colors using the sprite's palette, including reading a `.sff` v1 sprite's own embedded palette and following `.sff` v2 palette bank sharing/linking, with the correct transparency rule applied depending on how the sprite was encoded
- `.sff` v2 sprites using the run-length-compressed "RLE8" pixel format can now be decoded, alongside the previously supported raw and PNG formats; malformed or truncated compressed data reports a descriptive error instead of crashing
- `.sff` v2 sprites using the dictionary-compressed "LZ5" pixel format can now be decoded, alongside the previously supported raw, RLE8, and PNG formats; malformed or truncated compressed data reports a descriptive error instead of crashing
- A character's colors can now be recolored using an external `.act` palette file instead of a sprite's own — resolving a sprite's colors accepts an optional override palette, and a `.act` file's colors are read correctly regardless of its reversed on-disk color order; a wrong-sized `.act` file reports a descriptive error instead of crashing
- `.sff` v1 sprites can now have their actual decoded pixel data resolved through the same public API as their palette, so a caller can get a sprite's real image, not just its dimensions; validated against real, unmodified MUGEN/Ikemen character files rather than only hand-built test data, which surfaced and fixed two long-standing decoding inaccuracies for real files — a sprite whose stored "linked sprite" reference points at itself or a later sprite now correctly falls back to its own image instead of misreading unrelated data, and a sprite's own color palette is now located correctly for every real file layout, not just the common case; a sprite with a corrupted or nonsensical declared size now falls back to a blank placeholder image instead of risking a crash
- A character (name, animations, sprites, combat logic) can now be loaded directly in a web browser, no local Go installation required: tagging a new release automatically publishes a downloadable WebAssembly build of the library alongside the small glue file it needs to run

[Unreleased]: https://github.com/openkakutou/character/compare/v0.44.0...HEAD
[0.44.0]: https://github.com/openkakutou/character/compare/v0.43.0...v0.44.0
[0.43.0]: https://github.com/openkakutou/character/compare/v0.42.0...v0.43.0
[0.42.0]: https://github.com/openkakutou/character/compare/v0.41.0...v0.42.0
[0.41.0]: https://github.com/openkakutou/character/compare/v0.40.0...v0.41.0
[0.40.0]: https://github.com/openkakutou/character/compare/v0.39.0...v0.40.0
[0.39.0]: https://github.com/openkakutou/character/compare/v0.38.0...v0.39.0
[0.38.0]: https://github.com/openkakutou/character/compare/v0.37.0...v0.38.0
[0.37.0]: https://github.com/openkakutou/character/compare/v0.36.1...v0.37.0
[0.36.1]: https://github.com/openkakutou/character/compare/v0.36.0...v0.36.1
[0.36.0]: https://github.com/openkakutou/character/compare/v0.35.0...v0.36.0
[0.35.0]: https://github.com/openkakutou/character/compare/v0.34.0...v0.35.0
[0.34.0]: https://github.com/openkakutou/character/compare/v0.33.0...v0.34.0
[0.33.0]: https://github.com/openkakutou/character/compare/v0.32.0...v0.33.0
[0.32.0]: https://github.com/openkakutou/character/compare/v0.31.1...v0.32.0
[0.31.1]: https://github.com/openkakutou/character/compare/v0.31.0...v0.31.1
[0.31.0]: https://github.com/openkakutou/character/compare/v0.30.1...v0.31.0
[0.30.1]: https://github.com/openkakutou/character/compare/v0.30.0...v0.30.1
[0.30.0]: https://github.com/openkakutou/character/compare/v0.29.4...v0.30.0
[0.29.4]: https://github.com/openkakutou/character/compare/v0.29.3...v0.29.4
[0.29.3]: https://github.com/openkakutou/character/compare/v0.29.2...v0.29.3
[0.29.2]: https://github.com/openkakutou/character/compare/v0.29.1...v0.29.2
[0.29.1]: https://github.com/openkakutou/character/compare/v0.29.0...v0.29.1
[0.29.0]: https://github.com/openkakutou/character/compare/v0.28.0...v0.29.0
[0.28.0]: https://github.com/openkakutou/character/compare/v0.27.0...v0.28.0
[0.27.0]: https://github.com/openkakutou/character/compare/v0.26.0...v0.27.0
[0.26.0]: https://github.com/openkakutou/character/compare/v0.25.0...v0.26.0
[0.25.0]: https://github.com/openkakutou/character/compare/v0.24.0...v0.25.0
[0.24.0]: https://github.com/openkakutou/character/compare/v0.23.2...v0.24.0
[0.23.2]: https://github.com/openkakutou/character/compare/v0.23.1...v0.23.2
[0.23.1]: https://github.com/openkakutou/character/compare/v0.23.0...v0.23.1
[0.23.0]: https://github.com/openkakutou/character/compare/v0.22.0...v0.23.0
[0.22.0]: https://github.com/openkakutou/character/compare/v0.21.0...v0.22.0
[0.21.0]: https://github.com/openkakutou/character/compare/v0.20.0...v0.21.0
[0.20.0]: https://github.com/openkakutou/character/compare/v0.19.0...v0.20.0
[0.19.0]: https://github.com/openkakutou/character/compare/v0.18.0...v0.19.0
[0.18.0]: https://github.com/openkakutou/character/compare/v0.17.0...v0.18.0
[0.17.0]: https://github.com/openkakutou/character/compare/v0.16.0...v0.17.0
[0.16.0]: https://github.com/openkakutou/character/compare/v0.15.0...v0.16.0
[0.15.0]: https://github.com/openkakutou/character/compare/v0.14.1...v0.15.0
[0.14.1]: https://github.com/openkakutou/character/compare/v0.14.0...v0.14.1
[0.14.0]: https://github.com/openkakutou/character/compare/v0.13.0...v0.14.0
[0.13.0]: https://github.com/openkakutou/character/compare/v0.12.0...v0.13.0
[0.12.0]: https://github.com/openkakutou/character/compare/v0.11.0...v0.12.0
[0.11.0]: https://github.com/openkakutou/character/compare/v0.10.0...v0.11.0
[0.10.0]: https://github.com/openkakutou/character/compare/v0.9.1...v0.10.0
[0.9.1]: https://github.com/openkakutou/character/compare/v0.9.0...v0.9.1
[0.9.0]: https://github.com/openkakutou/character/compare/v0.8.0...v0.9.0
[0.8.0]: https://github.com/openkakutou/character/compare/v0.7.1...v0.8.0
[0.7.1]: https://github.com/openkakutou/character/compare/v0.7.0...v0.7.1
[0.7.0]: https://github.com/openkakutou/character/compare/v0.6.0...v0.7.0
[0.6.0]: https://github.com/openkakutou/character/compare/v0.5.0...v0.6.0
[0.5.0]: https://github.com/openkakutou/character/compare/v0.4.6...v0.5.0
[0.4.6]: https://github.com/openkakutou/character/compare/v0.4.5...v0.4.6
[0.4.5]: https://github.com/openkakutou/character/compare/v0.4.4...v0.4.5
[0.4.4]: https://github.com/openkakutou/character/compare/v0.4.3...v0.4.4
[0.4.3]: https://github.com/openkakutou/character/compare/v0.4.2...v0.4.3
[0.4.2]: https://github.com/openkakutou/character/compare/v0.4.1...v0.4.2
[0.4.1]: https://github.com/openkakutou/character/compare/v0.4.0...v0.4.1
[0.4.0]: https://github.com/openkakutou/character/compare/v0.3.2...v0.4.0
[0.3.2]: https://github.com/openkakutou/character/compare/v0.3.1...v0.3.2
[0.3.1]: https://github.com/openkakutou/character/compare/v0.3.0...v0.3.1
[0.3.0]: https://github.com/openkakutou/character/compare/v0.2.0...v0.3.0
[0.2.0]: https://github.com/openkakutou/character/compare/v0.1.0...v0.2.0
[0.1.0]: https://github.com/openkakutou/character/releases/tag/v0.1.0
