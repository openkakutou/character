---
status: done
---
# A sheet with edited sprites is written

## Description
character-editor lets its user import, replace and delete sprites, and refuses at save: "pending sprite edits can't be saved to a .sff file yet" (its item 032). sff can write: `AddV1Sprite`, `ReplaceV1Sprite`, `RemoveV1Sprite`, `AddV2Sprite`, `ReplaceV2Sprite`, `RemoveV2Sprite`, palettes and both serializers. What is missing is the export of this module that takes the original sheet and the edits and gives the new file.
🔒 MUST: MUGEN 1.0/1.1 and Ikemen GO, verified against Ikemen GO (roadmap decision 038).

## Acceptance Criteria
- [x] An export takes the original bytes and an ordered list of edits (added, replaced, removed sprite: pixels, axis, palette or true colour) and returns the new .sff, for v1 and v2 sheets
- [x] Every sprite that was not edited has the same pixels, axis, palette and links as before, on real sheets of the collection; no edit gives the original bytes
- [x] A linked sprite whose owner is replaced or removed keeps its picture; a sheet the format cannot hold is refused with a message that names the sprite
- [x] The real Ikemen GO opens a written sheet and shows the edited sprite
- [x] A sheet over 100 MB is written in a browser without running out of memory; time and memory are measured

## Second review (2026-12-24), to correct before the release
The test reader works out each v1 sprite's palette number and never compares it, so no measure can see a sprite stop following the character's .act palettes. In Ikemen GO (src/ @ 54d4148a):
1. HIGH, save_sff_v1.go:449-451: a repaired sprite gets a palette block of its own, so a new palette number (NewPal, image.go:1192) that the chosen .act never repoints (system.go:2572, char.go:9673-9689). Case: (0,0) owns P, (10,0) shares it, (10,1) is a zero-length link to (10,0); replace or delete (10,0). Try "shared, same palette number" before a copy; compare the palette's number (repointed by the .act or not) in the test reader.
2. HIGH, save_sff_v1.go:342-346 and 304-316: (0,0) and (9000,0) replaced or added with new colours: their palette numbers are repointed to the .act whatever they are, and moving (0,0) leaves palette 0 repointed by nobody. Require the image to fit the character's palette for these two keys, or refuse.
3. HIGH, save_sff_v2.go:115-124: a delete removes only the first sprite of a repeated key.
4. HIGH, save_sff_v2.go:364-373 and 318: a bank added in group 1 is a palette the player can select (char.go:4828-4853); a group 1 bank other than (1,1) is replaced by the .act. Another group for new banks, none of (1,k>=2) as a target.
5. HIGH, rare, save_sff_v1.go:48-56: sameAs ignores the picture's width and height.
6. MEDIUM, save_sff_v2.go:45: a bank linked to a later bank draws with bank 0 (image.go:574-577, 2262-2265), in the test reader too.
7. MEDIUM, save_sff_v1.go:155-165: a sprite ends at the next subheader when that is past its offset (image.go:1122-1146), not at its declared length.

## Result (2026-12-24)
v0.37.0: `SerializeSff` and the WASM call `saveSff` (decision 040). Read again as Ikemen GO reads them: 468 v1 sheets and 94 v2 sheets of the collection, 1,408,595 sprites compared, none different; 7 v1 edits refused, one sheet Ikemen GO cannot load. The real program opened written sheets and showed the edited sprites with their palettes, also with a second .act. A palette number 0 is taken as reached by a palette file, which is exact only when the .def has no pal1: for the 28 sheets concerned some replacements are refused that could be accepted.
