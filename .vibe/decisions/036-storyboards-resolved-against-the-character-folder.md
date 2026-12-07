---
date: 2026-12-07
status: accepted
---
# Storyboards are opened relative to the character folder and read with go-ini

**Context:** Backlog item 095. Ikemen GO passes a `.def` `[Arcade]` `intro.storyboard` / `ending.storyboard` value unchanged to `loadStoryboard`, which opens it with no search, so relative to the game's working folder (`external/script/default.lua:7-8, 22-25`, `src/start.lua:2456`, `src/script.go:4990-5008`, `src/storyboard.go:364`, `src/common.go:530`, commit `54d4148a`). Real characters write the path relative to their own folder (`intro.storyboard = intro.def`, over a hundred of them in the ikemen-quick-versus corpus).

**Decision:** `Load` and `LoadFS` resolve the storyboard like every other referenced file: against the character's folder (backslashes accepted, case-insensitive fallback, then the caller's `searchDirs`). The storyboard's own sprite and sound files are looked up in the storyboard's folder, then in `searchDirs`; a storyboard, sprite or sound that is missing or broken is reported in `StoryboardFile.Error` and never fails the load, as Ikemen GO only prints a warning (`src/script.go:4999-5003`). The storyboard text is read with `gopkg.in/ini.v1` v1.67.0 and the options Ikemen GO uses (`src/storyboard.go:367-389`), and the model is filled by hand from its keys. The `en.` language sections are applied over the base ones, Ikemen GO's default language (`resources/defaultConfig.ini:106`). `LoadBytes` has no file access and leaves `Intro` and `Ending` nil.

**Reason:** Opening the path as Ikemen GO does fails on every character-relative path, and MUGEN authors write character-relative paths: we follow the authors' intent. go-ini is what Ikemen GO tokenizes with, so inline comments, continuation lines, quotes and duplicate keys behave the same.

**Rejected alternatives:** opening the path relative to the working folder (fails on real characters); a hand-written INI reader (tokenization drift from go-ini); copying Ikemen GO's reflection-based key assignment (heavy, and unfit for WebAssembly size); parsing the storyboard's background elements here (they are stage-format sections, left to the stage library).
