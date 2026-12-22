---
date: 2026-12-22
status: accepted
supersedes: 012, 022
---
# State headers are recognized exactly as Ikemen GO recognizes them

**Context:** The library repaired a `[Statedef n` or `[State n, label` header that lacked its `]` (item 042), on the belief that the engines tolerate the typo. Ikemen GO tolerates it by skipping the block: a header must start with `[`, end with `]` once its comment is cut, and read `statedef ` or `state ` right after the bracket (src/compiler.go:7235, 7283 @ 54d4148a). Running the Ikemen GO nightly on 2026-12-22 with variants of Kung Fu Man confirmed it for seven shapes: a trigger that cannot compile refuses the character under a real header, and is never read under the others.

**Decision:** `cns.IsStatedefHeader` and `cns.IsStateHeader` hold that rule, for `.cns`, `.st` and the state part of `.cmd`. A line that starts with `[` and does not end with `]` ends the block being read, not the Statedef; a closed bracket line that is no header ends the Statedef. The skipped lines are kept on saving.

**Reason:** The repaired blocks were controllers Ikemen GO never runs: 112 of them in 98 characters of the `ikemen-quick-versus` collection. In two of these characters the skipped block also holds an expression that does not compile, which stopped them in a match.

**Rejected alternatives:** Keeping the repair and reporting it as a warning: the character would still behave differently from Ikemen GO.
