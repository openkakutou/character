package character

import (
	"bytes"
	"encoding/json"
	"fmt"

	"github.com/openkakutou/character/def"
)

// OverlayDefInfo applies editedJSON, a JSON object in def.CharacterInfo's
// own shape, onto the CharacterInfo parsed from original (the .def file's
// previously loaded bytes). A key absent from editedJSON keeps its original
// value, so a caller that does not know a field (e.g. stateCommonFile) does
// not erase it; an explicitly sent "", [] or {} clears it. With an empty
// original the base is the zero value. The result is meant for
// SerializeDef(original, info).
func OverlayDefInfo(original, editedJSON []byte) (def.CharacterInfo, error) {
	var info def.CharacterInfo
	if len(original) > 0 {
		parsed, err := def.Parse(bytes.NewReader(original))
		if err != nil {
			return def.CharacterInfo{}, fmt.Errorf("character: parsing original character definition: %w", err)
		}
		info = parsed
	}
	// Decoding adds to a map that has entries; a sent keymap replaces the original's.
	originalKeymap := info.PalKeymap
	info.PalKeymap = nil
	if err := json.Unmarshal(editedJSON, &info); err != nil {
		return def.CharacterInfo{}, fmt.Errorf("character: decoding edited character info JSON: %w", err)
	}
	if info.PalKeymap == nil {
		info.PalKeymap = originalKeymap
	}
	return info, nil
}
