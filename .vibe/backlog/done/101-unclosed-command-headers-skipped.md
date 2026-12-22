---
status: done
depends_on: []
---
# A command header that does not end with a bracket is skipped

## Description
`cmd.Parse` returns an error for a `[Command`, `[Remap` or `[Defaults` line without its `]`; Ikemen GO's `ReadIniSection` skips it (src/common.go:862-881, 1054 @ 54d4148a).
🔒 MUST: MUGEN 1.0/1.1 and Ikemen GO, verified against Ikemen GO (roadmap decision 038).

## Acceptance Criteria
- [x] Such a line loads, and its lines are skipped as Ikemen GO skips them

## Result
No file of the collection has an unclosed command header.
