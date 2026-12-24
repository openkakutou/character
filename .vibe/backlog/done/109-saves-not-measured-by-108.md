---
status: done
---
# The saves item 108 did not measure

## Description
Left by item 108 (decision 039): `.zss` files get neither their Shift-JIS bytes back nor the read-back check (7 files of the collection); not measured: a frame, an animation, a command or a controller added or removed, a `.def` key added, `.st` files. An action is still written again whole with several Loopstart markers, stacked boxes, or a Loopstart moved together with a change of the number of frames. Text typed in a Shift-JIS file is written in UTF-8.
🔒 MUST: MUGEN 1.0/1.1 and Ikemen GO, verified against Ikemen GO (roadmap decision 038).

## Acceptance Criteria
- [x] The measure of save_measure_test.go covers these edits, and none loses a line, a comment or a byte beyond the edit
- [x] How Ikemen GO reads a file that mixes Shift-JIS and UTF-8 is known, and the save follows it

## Result (2026-12-24)
v0.37.0 (decision 041): frames, animations, commands, controllers, .zss blocks and .def keys added or removed on the whole collection: no Shift-JIS byte lost, no difference read back, no edit gives the original bytes. Ikemen GO decodes a value as a whole: one that would mix Shift-JIS bytes and typed text is refused, naming the field. Left: `intro.storyboard`, `ending.storyboard` and the movelists of a .def are still refused.
