---
date: 2026-12-25
status: accepted
---
# The .def and the .cmd give what their second readers took

**Amends:** 009 (a broken header no longer refuses the file, `[Palette Keymap]` is read). Step `character` of `roadmap` decision 055.

**Context:** `engine/loader_zerotime.go` reads the `.cmd` again to know which times are written 0, and `game`'s `select.go` reads the `.def` again for the names, the default palettes and the palette keymap. Each had its own faults.

**Decision:**
1. **A written 0** is told by a separate flag that is true only for it: `ZeroTime` on `Command` and `CommandDefaults`, `ZeroBufferTime` on `Command`. The default `command.buffer.time` has none: Ikemen GO makes 0 and no value both 1.
2. **The writer** writes a time that is not 0 whatever the flag says, a 0 only with the flag, and takes the line out otherwise, in `[Defaults]` as in a command.
3. **`PalKeymap` is a map of the keys written**, so that a key written 0 (palette 1 in a match) and an absent one (the button's own number) differ. A keymap sent to `saveDef` replaces the whole one.
4. **The numbers and texts are Ikemen GO's**, not cleaned: `PalDefaults` can hold 0, and an author cut at a `;` between quotes keeps its opening quote.
5. **One `SectionName`** (`internal/ikemen`) names the sections of both files, for the readers and for the edits.

**Reason:** the flag is off for every file and every editor that knows nothing of it, and an editor that types a time over a written 0 without touching the flag gets its time.

**Rejected alternatives:**
- *`TimeWritten`, true for any written time:* an editor that sets a time back to 0 to mean "none", as `character-editor` can today, would start to write `time = 0`.
- *A negative time for a written 0*, as `engine` marks it: a file can write a negative time, and an editor would show -1.
- *A pointer for the time:* it changes the type of a public field in every consumer, and commands are compared with `==`.
- *`[12]int` for the keymap*, as `game` has it: 0 written and absent are the same.

**Not done:** the other differences listed in section 2 of 055 (`[en.Info]`, a key without `=`), which no real file shows.
