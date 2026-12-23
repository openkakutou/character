---
status: todo
---
# The saves item 108 did not measure

## Description
Left by item 108 (decision 039): `.zss` files get neither their Shift-JIS bytes back nor the read-back check (7 files of the collection); not measured: a frame, an animation, a command or a controller added or removed, a `.def` key added, `.st` files. An action is still written again whole with several Loopstart markers, stacked boxes, or a Loopstart moved together with a change of the number of frames. Text typed in a Shift-JIS file is written in UTF-8.
🔒 MUST: MUGEN 1.0/1.1 and Ikemen GO, verified against Ikemen GO (roadmap decision 038).

## Acceptance Criteria
- [ ] The measure of save_measure_test.go covers these edits, and none loses a line, a comment or a byte beyond the edit
- [ ] How Ikemen GO reads a file that mixes Shift-JIS and UTF-8 is known, and the save follows it
