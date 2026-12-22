---
status: todo
depends_on: []
---
# The corpus check of single edits fails on 3089 files

## Description
`CHARACTER_CORPUS_DIR=... go test -run TestCorpus_SaveRoundTripAndSingleEdit .` reports 3089 failures "reparse differs" (cmd 522, cns 2195, st 372), for example `[0].Written[anim]: 271 vs 270`; the same count on v0.30.1 and after item 098. The cause is not known: the check may not expect the `Written` field, or edits may lose something. This check does not run in CI.
🔒 MUST: MUGEN 1.0/1.1 and Ikemen GO, verified against Ikemen GO (roadmap decision 038).

## Acceptance Criteria
- [ ] The cause is known, and either the check or the code is fixed
- [ ] The check passes on the collection
