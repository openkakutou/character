---
status: in_progress
depends_on: []
---
# CNS Key Split at Top-Level Equals

## Description
A `.cns` controller line is split into key and value at its first `=` (`cns/parser.go` `parseKeyValueLine`). Ikemen GO splits at the first `=` outside parentheses (`parseSection`'s `findTopLevelEqual`, src/compiler.go:6204-6222, commit 54d4148a), so a line such as `var(42+(var(42)>=1)+(var(43)>=1)) = (enemynear,stateno)` is a var assignment whose index is an expression. Today the key comes out as `var(42+(var(42)>` and the engine never sets that variable, while Ikemen GO sets it. Seen in the community corpus (ikemen-quick-versus).

🔒 MUST: MUGEN 1.0/1.1 and Ikemen GO, validated against the real files.

## Acceptance Criteria
- [ ] A controller line is split at its first `=` outside parentheses, as Ikemen GO; a line with no such `=` keeps today's behaviour
- [ ] Test on the real corpus line above, plus a plain `value = a >= b` line
- [ ] Release propagated to `engine` (its VarSet handler and its parameter audit then see the full key)

## Notes
Found by the review of engine#035 (2026-11-30).
