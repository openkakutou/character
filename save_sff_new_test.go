package character

import (
	"image/color"
	"testing"
)

// A creator that starts a sheet has no bytes: nothing is a new version 2 sheet, EmptySff(1) a new version 1 sheet.
func TestSerializeSff_FromNothing_FirstSpriteMakesAVersion2SheetWithItsColours(t *testing.T) {
	for name, original := range map[string][]byte{"nil": nil, "empty": {}} {
		red, green := color.RGBA{200, 10, 10, 255}, color.RGBA{10, 200, 10, 255}
		out := mustSerialize(t, original,
			SpriteEdit{Kind: SpriteEditAdd, Group: 0, Image: 0, Width: 2, Height: 1, Colors: SpriteColorsRGBA, Pixels: rgbaImage(2, 1, red, green)},
			SpriteEdit{Kind: SpriteEditAdd, Group: 0, Image: 1, Width: 1, Height: 1, Colors: SpriteColorsRGBA, Pixels: rgbaImage(1, 1, green)})
		if out[15] != 2 {
			t.Errorf("%s: version byte %d, want 2", name, out[15])
		}
		pictures, order := sheetPictures(t, out)
		if len(order) != 2 || !samePixels(pictures[spriteKey{0, 0}].pixels, []color.RGBA{red, green}) || !samePixels(pictures[spriteKey{0, 1}].pixels, []color.RGBA{green}) {
			t.Errorf("%s: pictures %v", name, pictures)
		}
	}
}

func TestSerializeSff_FromAnEmptyVersion1Sheet_FirstSpriteGivesItsPalette(t *testing.T) {
	blank := EmptySff(1)
	if len(blank) < 16 || blank[15] != 1 {
		t.Fatalf("EmptySff(1) = %d bytes, version byte %v", len(blank), blank)
	}
	red, green := color.RGBA{200, 10, 10, 255}, color.RGBA{10, 200, 10, 255}
	out := mustSerialize(t, blank,
		SpriteEdit{Kind: SpriteEditAdd, Group: 0, Image: 0, Width: 2, Height: 1, Colors: SpriteColorsRGBA, Pixels: rgbaImage(2, 1, red, green)},
		SpriteEdit{Kind: SpriteEditAdd, Group: 1, Image: 0, Width: 1, Height: 1, Colors: SpriteColorsRGBA, Pixels: rgbaImage(1, 1, red)},
		SpriteEdit{Kind: SpriteEditAdd, Group: 1, Image: 1, Width: 1, Height: 1, Colors: SpriteColorsRGBA, Pixels: rgbaImage(1, 1, green)})
	if out[15] != 1 {
		t.Errorf("version byte %d, want 1", out[15])
	}
	pictures, order := sheetPictures(t, out)
	if len(order) != 3 || !samePixels(pictures[spriteKey{0, 0}].pixels, []color.RGBA{red, green}) || !samePixels(pictures[spriteKey{1, 1}].pixels, []color.RGBA{green}) {
		t.Errorf("pictures %v", pictures)
	}
}

func TestEmptySff_IsASheetOfNoSprite_ForBothVersions(t *testing.T) {
	for _, version := range []int{1, 2} {
		blank := EmptySff(version)
		_, order := sheetPictures(t, blank)
		if len(order) != 0 || blank[15] != byte(version) {
			t.Errorf("version %d: %d sprites, version byte %d", version, len(order), blank[15])
		}
		if got := mustSerialize(t, blank); string(got) != string(blank) {
			t.Errorf("version %d: no edit changed the bytes", version)
		}
	}
	if EmptySff(3) != nil {
		t.Error("EmptySff(3) is not a sheet")
	}
}

// Deleting the only sprite leaves a sheet of no sprite, as a creator that removes what it added expects.
func TestSerializeSff_DeletingTheOnlySprite_GivesAnEmptySheet(t *testing.T) {
	px := rgbaImage(1, 1, color.RGBA{9, 9, 9, 255})
	for _, original := range [][]byte{nil, EmptySff(1)} {
		added := mustSerialize(t, original, SpriteEdit{Kind: SpriteEditAdd, Group: 5, Image: 5, Width: 1, Height: 1, Colors: SpriteColorsRGBA, Pixels: px})
		out := mustSerialize(t, added, SpriteEdit{Kind: SpriteEditDelete, Group: 5, Image: 5})
		_, order := sheetPictures(t, out)
		if len(order) != 0 {
			t.Errorf("%d sprites left", len(order))
		}
		again := mustSerialize(t, out, SpriteEdit{Kind: SpriteEditAdd, Group: 6, Image: 0, Width: 1, Height: 1, Colors: SpriteColorsRGBA, Pixels: px})
		if _, order := sheetPictures(t, again); len(order) != 1 {
			t.Errorf("a sprite added to the emptied sheet: %d sprites", len(order))
		}
	}
}
