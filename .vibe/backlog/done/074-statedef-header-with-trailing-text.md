---
status: done
---
# Accept `[Statedef N ...]` headers followed by extra text

## Description
Real characters write `[StateDef 620 - Air Akimbo Blaze]`; `cns.Parse` rejects the header, so 25 characters fail to load in the engine's conformance run while Ikemen GO loads them. Read the number and ignore the rest as Ikemen GO does, keeping the text byte-exact on save. Ground the behavior in Ikemen GO's source (commit `54d4148a`).

🔒 MUST: MUGEN 1.0/1.1 and Ikemen GO compatibility, verified against Ikemen GO (roadmap decision `038`).

## Acceptance Criteria
- [x] The header form parses with its number
- [x] Round trip keeps the original header text
- [x] A header with no number still errors

## Notes
Found by the conformance harness (item 030, `docs/conformance.md`, 2026-11-17).
- 2026-11-29: already shipped by v0.21.0 (bd7b8aa, "load what Ikemen GO loads"): `statedefHeaderPattern` reads the number and ignores the rest (Ikemen GO Atoi, compiler.go:7759-7792 at 54d4148a), pinned by `TestParse_TextAfterTheStatedefNumberIsIgnored`; a header with no number still errors (`TestParse_MalformedStatedefHeader_ReturnsErrorNamingTheLine`). Closing added the missing save pin, `TestSerializeEdited_HeaderTextAfterTheNumber_IsKeptUnchangedAndOnRenumber`, and checked 140 corpus `.cns`/`.st` files with `[StateDef N - text]` headers (ikemen-quick-versus): all parse and save byte-exact.
