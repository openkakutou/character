---
date: 2026-12-24
status: accepted
---
# The lines of actions, frames, commands and controllers; two clauses the parsers no longer follow

**Amends:** decision 042 (state spans). **Supersedes:** the clause of decision 012 and of ADR 026's context that rejects a `[State]` before any Statedef: `cns.Parse` skips it as Ikemen GO does (compiler.go:7228-7238). **Amends** decision 023: the boolean header fields (`ctrl`, `facep2`, `hitdefpersist`, `movehitpersist`, `hitcountpersist`) are no longer strictly typed, a value that is no literal goes to `HeaderExprs` (item 046).

**Context:** The viewer shows "see the source" for an action, a command and a controller, and points at the frame that names a missing sprite or the `ChangeState` behind a missing state.

**Decision:**
1. `air.ActionSpans(src)` and the WASM call `actionSpans(bytes)`: for each action `{number, index, headerLine, startLine, endLine, defaults, frames}`; each frame `{index, line, startLine, clsn}`; each Clsn declaration `{kind, line}` (`Clsn1`, `Clsn2` of a frame, `Clsn1Default`, `Clsn2Default` of the action). Lines are 1-based, a BOM is not a line, CRLF, LF and a lone CR end a line. `startLine` includes the comment and blank lines above the header (the rule `SerializeEdited` uses); `endLine` is the last line of the action's own text, and the trailing comments and blank lines belong to the next action. An action that copies another has no frame span; text that is no action (a banner, an embedded `[Statedef]`) has none.
2. `cns.Span` (`stateSpans`) gains `controllers` (`{index, headerLine, startLine, endLine}` of each `[State ...]` block of a state, same rule: the comment lines above a `[State]` belong to it, the last one runs to the end of the state), and, for an "other" block, `section` (lower case name between the brackets) and `sectionIndex` (its place among the blocks of that name). In a `.cmd`, the n-th `command` block is the n-th `StateDef`-free `[Command]`, so the lines of each `[Command]`, `[Defaults]` and `[Remap]` come from `stateSpans` on the same bytes.
3. `docs/api.md` gets the fields it lacked (`MugenVersion`, `IkemenVersion`, `LocalCoord*`, `Movelists`, `NumberRaw`, `Written`, `TriggerAll`, `TriggerGroups`, `TriggerLines`) and drops a "known gap" that no longer exists (all 10 `data/*.zss` of Ikemen GO parse).

**Measured:** `TestCorpus_ActionSpansStandOnTheLinesTheyName` and `TestCorpus_StateSpansCoverTheFileAndSurviveAnEdit` (`CHARACTER_CORPUS_DIR`): results in the CHANGELOG entry of the release.

**Limits kept, not hidden:** backlog item 093 is not finished: `docs/models.md`, `.vibe/models.md` and ADR text still need the same pass; item 064 (stale "planned" wording) is not done.
