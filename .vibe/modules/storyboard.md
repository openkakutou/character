# Module: storyboard

**Role:** Intro and ending storyboards of a character (`.def` `[Arcade]` `intro.storyboard` / `ending.storyboard`), read as Ikemen GO reads them (`src/storyboard.go` `loadStoryboard`, commit `54d4148a`). Pure data plus `Parse`, no file access (backlog item 095, `.vibe/decisions/036`).

**Files:** `storyboard/storyboard.go` (model), `parse.go` (go-ini load, sections, languages), `apply.go` (keys to fields, defaults, carry-over), `values.go` (Ikemen GO value conversion), `music.go`.

**Exports:** `Storyboard` (`Info`, `SceneDef`, `Scenes`, `Animations []air.Animation`), `Parse(data []byte) (Storyboard, error)` (error only when go-ini refuses the text), `Info`, `SceneDef`, `Font`, `Scene`, `Fade`, `Layer`, `PalFx`, `Sound`, `Track`.

**Behavior:** go-ini v1.67.0 with Ikemen GO's options (first value of a duplicated key wins); keys applied over the defaults, `en.` sections after the base ones; a scene without `clearcolor`/`clearalpha`/`clearlayerno`/`layerall.pos` inherits the previous scene's; a value that does not parse keeps the field's previous value; an array shorter than expected or with a blank element is rebased to its default first. Background elements named by `bg.name` are stage-format sections, not parsed here.

**Depends on:** `air` (the storyboard's `[Begin Action N]` blocks), `gopkg.in/ini.v1`. The root package's `Load` wraps it in `StoryboardFile`; `LoadStoryboardFiles` reads the storyboard's sprites and sounds on demand.
