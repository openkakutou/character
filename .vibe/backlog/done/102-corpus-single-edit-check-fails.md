---
status: done
depends_on: []
---
# The corpus check of single edits fails on 3089 files

## Description
`CHARACTER_CORPUS_DIR=... go test -run TestCorpus_SaveRoundTripAndSingleEdit .` reports 3089 failures "reparse differs" (cmd 522, cns 2195, st 372), for example `[0].Written[anim]: 271 vs 270`; the same count on v0.30.1 and after item 098. The cause is not known: the check may not expect the `Written` field, or edits may lose something. This check does not run in CI.
🔒 MUST: MUGEN 1.0/1.1 and Ikemen GO, verified against Ikemen GO (roadmap decision 038).

## Acceptance Criteria
- [x] The cause is known, and either the check or the code is fixed
- [x] The check passes on the collection

## Result
The check was wrong, not the editor: it changed `anim` in the model and forgot that `Written`, the record of what the file says, changes with it. An edit loses nothing in the 4,439 files, and the check passes on all of them.
