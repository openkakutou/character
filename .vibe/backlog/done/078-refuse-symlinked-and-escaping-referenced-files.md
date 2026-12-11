---
status: done
---
# Refuse symlinked and escaping files referenced from a `.def`

## Description
`Load` opens the files a character's `.def` references (`sprite`, `anim`, `cns`, `st*`, `sound`) through `openReferencedFile` (`load.go`). It already accepts `\` and falls back to a case-insensitive match, but it follows symbolic links and accepts a path that leaves the character's folder (`..\..\x.sff`) or an absolute one. Roadmap decision `033` §4 says every reader refuses symbolic links and keeps paths relative to the game folder. `game` enforces this for the paths it builds itself (`game` ADR 017, `native/internal/game/paths.go` `ResolvePath`), but a character's own files are opened here, so a community pack can still make the game read a file outside its folder.

Apply the same rules as `game`: resolve `..` textually before touching the disk, refuse a result that leaves the folder, refuse absolute paths, and refuse any symbolic-link component. Return a descriptive error, never a panic. Keep the existing case-insensitive and `\` handling.

🔒 MUST: MUGEN 1.0/1.1 and Ikemen GO content still loads as is: a `..` that stays inside the character's folder keeps working.

## Acceptance Criteria
- [x] A `.def` referencing a symbolic-link sprite, anim, cns or sound file fails to load with a descriptive error
- [x] A `.def` referencing a file outside its folder (`..` escape, including one behind a missing folder, or an absolute path) fails to load with a descriptive error
- [x] Mixed-case and `\` references inside the folder still load

## Notes
Raised by `game#037` (2026-11-18). Once released, `game` bumps its `character` dependency.
- [x] Every referenced file is a regular file read with a size cap (`load.go:233-261, 418-425`, `load_movelist.go:41-54`): `cns = ../../../dev/zero` errors, and a move list cannot return a file from outside the character folder (audit 2026-11-21)
- [x] v2 `.snd` external audio references use the same case-insensitive open as every other reference (`load.go:416-425`, `readExact`), with a test

## Done
2026-12-11: one contained resolve for every referenced file (textual `..`, no absolute path or drive letter, no symlink component, regular files only, 1 GiB cap enforced while reading, OS open checked against the resolved entry); move list and v2 .snd external audio use it; a miss is spelled with the real-case folders resolved (game web probe contract). Local corpus (ikemen-quick-versus chars, 717 .def): same 611 loads before and after.
