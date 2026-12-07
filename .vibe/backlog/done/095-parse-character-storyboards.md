---
status: done
depends_on: [074, 075, 076, 077]
---
# Parse the intro and ending storyboards of a character

## Description
Roadmap decision `050`: a character's `.def` may name an intro and an ending storyboard (`[Arcade]` section), played by arcade. Parse the storyboard `.def` format (scene definitions, layers, their sprite and sound files, timing, fades, music) as Ikemen GO reads it at the reference commit (`~/.cache/ikemen-go-ref`, storyboard code in `src/`, cited by file:line), and expose the parsed storyboard from `Load` alongside the character. Tolerate what Ikemen GO tolerates (decision `041`).

🔒 MUST: MUGEN 1.0/1.1 and Ikemen GO compatibility, verified through Ikemen GO as the reference (roadmap decision `038`).

## Acceptance Criteria
- [x] `Load` returns the intro and ending storyboards a `.def` names, or none when it names none
- [x] Every storyboard key Ikemen GO reads is parsed, with defaults as Ikemen GO sets them
- [x] The real-character corpus's storyboards all parse; a malformed one gives the error or tolerance Ikemen GO gives
- [x] A tagged release carries it (consumer: `game` item 092)
