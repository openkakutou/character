---
date: 2026-12-24
status: accepted
---
# A Statedef header writes what the model says was written

**Amends:** decision 042 — item 088 (checked there, left open) is done; item 092 is finished.

**Context:** `Serialize` wrote all 12 header fields of every Statedef, so a field the source left out (Ikemen GO then keeps the fighter's value) came back as `ctrl = 0` and the like, which sets it; and it never wrote `velset`, which only `StateDef.Written` holds.

**Decision:**
1. `writtenHeaderFields` (`cns/serializer.go`): `type`, `movetype` and `physics` are always written; an optional field is written when `Written` has its key (the typed way to say "written 0"), or `HeaderExprs` has it, or its typed value is not 0 (a value an editor set); `velset` is written from `Written`. The value written is the typed value (`HeaderExprs` first), so an editor that changes `Ctrl` is followed even when `Written["ctrl"]` is stale. `SerializeEdited` of a state that exists in the source keeps comparing and patching the typed values, as before, and an inserted state goes through the same rule.
2. What an editor sends for a new state: the typed fields it sets, and, for a field it means to write as 0 (`ctrl = 0`, `anim = 0`, ...), an entry in `written` with the text to write (`"0"`); nothing for a field it leaves out. A state read from a file and sent back keeps its `written` as it came, so it is written as it was. An editor that never sends `written` gets the fields with a value other than 0 and none of the zeros.
3. `internal/lineedit` now holds `Plan` (the lines, the removals, replacements and insertions, `Apply`), `PatchLine`, `Align` and `Render`; `cns` and `cmd` use them. `cmd` patched a value at the first `=` of the whole line, even one in a comment; it now takes the one before the comment, as `cns` does (`equalIndex`), and a replacement that is the empty text is written as a replacement (cns skipped it).

**Measured:** see the CHANGELOG line; the `.cns`, `.st`, `.cmd` figures of decision 041's measure are unchanged by item 3 of the decision.
