package character

import (
	"bytes"
	"encoding/binary"
	"image/color"
	"strings"
	"testing"

	"github.com/openkakutou/sff"
)

// picture is what a sheet shows for one sprite: its size, axis, palette and
// final pixels, read back through the sff decoders only.
type picture struct {
	w, h         int
	axisX, axisY int
	pixels       []color.RGBA
	palette      *sff.Palette
	err          string
	// recoloured: a palette file reaches the palette the sprite is drawn with
	recoloured bool
}

type spriteKey [2]int

// sheetPictures decodes every sprite of a v1 or v2 sheet. The first sprite
// of a key wins, as a lookup by (group, image) does.
func sheetPictures(t *testing.T, data []byte) (map[spriteKey]picture, []spriteKey) {
	t.Helper()
	pictures := map[spriteKey]picture{}
	var order []spriteKey
	visitSheet(t, data, func(key spriteKey, p picture) {
		pictures[key] = p
		order = append(order, key)
	})
	return pictures, order
}

// visitSheet reads the sprites of a sheet one at a time, in table order, each
// key once (the first, as Ikemen GO keeps it), by Ikemen GO's rules
// (ikemen_sff_reader_test.go). A sheet Ikemen GO cannot load fails the test.
func visitSheet(t *testing.T, data []byte, visit func(spriteKey, picture)) {
	t.Helper()
	sheet := readIkemenSheet(data)
	if sheet.err != nil {
		t.Fatalf("Ikemen GO cannot load the sheet: %v", sheet.err)
	}
	seen := map[spriteKey]bool{}
	for _, sp := range sheet.sprites {
		key := spriteKey{sp.group, sp.image}
		if seen[key] {
			continue
		}
		seen[key] = true
		p := picture{w: sp.picture.w, h: sp.picture.h, axisX: sp.picture.axisX, axisY: sp.picture.axisY, pixels: sp.picture.rgba(), recoloured: sp.picture.recoloured}
		if sp.picture.palette != nil {
			var pal sff.Palette
			copy(pal[:], sp.picture.palette)
			p.palette = &pal
		}
		visit(key, p)
	}
}

// samePicture compares two pictures; a fully transparent pixel equals any other.
func samePicture(a, b picture) bool {
	if a.w != b.w || a.h != b.h || a.axisX != b.axisX || a.axisY != b.axisY || a.err != b.err || a.recoloured != b.recoloured {
		return false
	}
	if (a.palette == nil) != (b.palette == nil) {
		return false
	}
	if a.palette != nil && *a.palette != *b.palette {
		return false
	}
	return samePixels(a.pixels, b.pixels)
}

func samePixels(a, b []color.RGBA) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i].A == 0 && b[i].A == 0 {
			continue
		}
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

// assertOthersUnchanged fails when a sprite outside skip differs between two sheets.
func assertOthersUnchanged(t *testing.T, before, after map[spriteKey]picture, skip ...spriteKey) {
	t.Helper()
	skipped := map[spriteKey]bool{}
	for _, k := range skip {
		skipped[k] = true
	}
	for key, want := range before {
		if skipped[key] {
			continue
		}
		got, ok := after[key]
		if !ok {
			t.Errorf("sprite %v is gone", key)
			continue
		}
		if !samePicture(want, got) {
			t.Errorf("sprite %v changed: before %dx%d axis (%d,%d) %v err %q; after %dx%d axis (%d,%d) %v err %q",
				key, want.w, want.h, want.axisX, want.axisY, want.pixels, want.err,
				got.w, got.h, got.axisX, got.axisY, got.pixels, got.err)
		}
	}
	for key := range after {
		if _, ok := before[key]; !ok && !skipped[key] {
			t.Errorf("sprite %v appeared", key)
		}
	}
}

func testPalette768(seed int) []byte {
	p := make([]byte, 768)
	for k := 0; k < 256; k++ {
		p[k*3] = byte(k*20 + seed)
		p[k*3+1] = byte(k*7 + seed*3)
		p[k*3+2] = byte(k * 11)
	}
	return p
}

func testIndices(w, h, seed int) []byte {
	px := make([]byte, w*h)
	for i := range px {
		px[i] = byte((i + seed) % 5)
	}
	return px
}

func testPCX(t *testing.T, w, h, seed int) []byte {
	t.Helper()
	data, err := sff.EncodePCX(&sff.PCXImage{Width: w, Height: h, BytesPerPixel: 1, Pixels: testIndices(w, h, seed)})
	if err != nil {
		t.Fatalf("EncodePCX: %v", err)
	}
	// real sheets end the pixel data with the 0x0C that Ikemen GO looks for before a palette block
	return append(data, 0x0C)
}

// v1TestSheet is a v1 sheet with every link shape the format has:
//
//	0 (0,0) own pixels, own palette 1
//	1 (0,1) own pixels, shares the palette of the sprite before
//	2 (0,2) no pixels, takes those of the sprite before
//	3 (1,0) own pixels and a link to sprite 1 that Ikemen GO ignores, own palette 2
//	4 (1,1) own pixels, shares palette 2
//	5 (1,2) no pixels, takes those of the sprite before
func v1TestSheet(t *testing.T) []byte {
	t.Helper()
	sprites := []sff.V1WriteSprite{
		{Group: 0, Image: 0, AxisX: 3, AxisY: 4, PixelData: testPCX(t, 4, 3, 0), Palette: testPalette768(1)},
		{Group: 0, Image: 1, AxisX: 5, AxisY: 6, SharedPalette: true, PixelData: testPCX(t, 3, 3, 1)},
		{Group: 0, Image: 2, AxisX: 7, AxisY: 8, SharedPalette: true, LinkedIndex: 1},
		{Group: 1, Image: 0, AxisX: 9, AxisY: 10, LinkedIndex: 1, PixelData: testPCX(t, 3, 2, 3), Palette: testPalette768(2)},
		{Group: 1, Image: 1, AxisX: 11, AxisY: 12, SharedPalette: true, PixelData: testPCX(t, 2, 5, 2)},
		{Group: 1, Image: 2, AxisX: 13, AxisY: 14, SharedPalette: true, LinkedIndex: 4},
	}
	var buf bytes.Buffer
	if err := sff.SerializeV1(&buf, [4]byte{0, 0, 0, 1}, false, sprites); err != nil {
		t.Fatalf("SerializeV1: %v", err)
	}
	return buf.Bytes()
}

// v2TestSheet is a v2.01 sheet:
//
//	banks: 0 (1,1) own colours, 1 (1,2) own colours
//	0 (0,0) RLE8 on bank 0, 1 (0,1) link to 0 on bank 1, 2 (0,2) raw on bank 1,
//	3 (1,0) PNG32 true colour, 4 (1,1) link to 0 on bank 0
func v2TestSheet(t *testing.T, minor byte) []byte {
	t.Helper()
	rle, err := sff.EncodeV2Sprite(sff.V2FormatRLE8, &sff.V2Image{Width: 4, Height: 3, BytesPerPixel: 1, Pixels: testIndices(4, 3, 0)})
	if err != nil {
		t.Fatal(err)
	}
	raw, err := sff.EncodeV2Sprite(sff.V2FormatRaw, &sff.V2Image{Width: 3, Height: 2, BytesPerPixel: 1, Pixels: testIndices(3, 2, 1)})
	if err != nil {
		t.Fatal(err)
	}
	rgba := []byte{255, 0, 0, 255, 0, 255, 0, 128, 0, 0, 255, 0, 9, 9, 9, 255}
	png, err := sff.EncodeV2Sprite(sff.V2FormatPNG32, &sff.V2Image{Width: 2, Height: 2, BytesPerPixel: 4, Pixels: rgba})
	if err != nil {
		t.Fatal(err)
	}
	sprites := []sff.V2WriteSprite{
		{Group: 0, Image: 0, Width: 4, Height: 3, AxisX: 1, AxisY: 2, Format: sff.V2FormatRLE8, ColorDepth: 8, PaletteIndex: 0, PixelData: rle},
		{Group: 0, Image: 1, Width: 4, Height: 3, AxisX: 3, AxisY: 4, PaletteIndex: 1, LinkedIndex: 0},
		{Group: 0, Image: 2, Width: 3, Height: 2, AxisX: 5, AxisY: 6, Format: sff.V2FormatRaw, ColorDepth: 8, PaletteIndex: 1, PixelData: raw},
		{Group: 1, Image: 0, Width: 2, Height: 2, AxisX: 7, AxisY: 8, Format: sff.V2FormatPNG32, ColorDepth: 32, PaletteIndex: 0, PixelData: png},
		{Group: 1, Image: 1, Width: 4, Height: 3, AxisX: 9, AxisY: 10, PaletteIndex: 0, LinkedIndex: 0},
	}
	palettes := []sff.V2WritePalette{
		{Group: 1, Number: 1, ColorCount: 256, ColorData: testPalette1024(1)},
		{Group: 1, Number: 2, ColorCount: 256, ColorData: testPalette1024(2)},
	}
	var buf bytes.Buffer
	if err := sff.SerializeV2(&buf, [4]byte{0, minor, 0, 2}, sprites, palettes); err != nil {
		t.Fatalf("SerializeV2: %v", err)
	}
	return buf.Bytes()
}

// testPalette1024 is a v2 bank: opaque colours, index 0 transparent.
func testPalette1024(seed int) []byte {
	rgb := testPalette768(seed)
	p := make([]byte, 1024)
	for k := 0; k < 256; k++ {
		copy(p[k*4:], rgb[k*3:k*3+3])
		p[k*4+3] = 255
	}
	p[3] = 0
	return p
}

func intPtr(n int) *int { return &n }

// rgbaImage builds a w x h straight-alpha image from a list of colours, repeated.
func rgbaImage(w, h int, colours ...color.RGBA) []byte {
	px := make([]byte, 0, w*h*4)
	for i := 0; i < w*h; i++ {
		c := colours[i%len(colours)]
		px = append(px, c.R, c.G, c.B, c.A)
	}
	return px
}

var (
	red     = color.RGBA{255, 0, 0, 255}
	green   = color.RGBA{0, 255, 0, 255}
	blue    = color.RGBA{0, 0, 255, 255}
	nothing = color.RGBA{}
)

func mustSerialize(t *testing.T, original []byte, edits ...SpriteEdit) []byte {
	t.Helper()
	out, err := SerializeSff(original, edits)
	if err != nil {
		t.Fatalf("SerializeSff: %v", err)
	}
	return out
}

func mustFail(t *testing.T, original []byte, wants string, edits ...SpriteEdit) {
	t.Helper()
	_, err := SerializeSff(original, edits)
	if err == nil {
		t.Fatalf("SerializeSff succeeded, want an error containing %q", wants)
	}
	if !strings.Contains(err.Error(), wants) {
		t.Fatalf("SerializeSff error %q does not contain %q", err, wants)
	}
}

func TestSerializeSff_ReturnsTheOriginalBytes_WhenThereIsNoEdit(t *testing.T) {
	for name, sheet := range map[string][]byte{"v1": v1TestSheet(t), "v2": v2TestSheet(t, 1)} {
		for _, edits := range [][]SpriteEdit{nil, {}} {
			out := mustSerialize(t, sheet, edits...)
			if !bytes.Equal(out, sheet) {
				t.Errorf("%s: %d edits changed the bytes", name, len(edits))
			}
		}
	}
}

func TestSerializeSff_RefusesBytesThatAreNotASheet(t *testing.T) {
	mustFail(t, []byte("not a sheet at all, not a sheet at all"), "sff", SpriteEdit{Kind: SpriteEditDelete, Group: 0, Image: 0})
}

func TestSerializeSff_V1_ReplacedOwnerKeepsThePictureOfSpritesLinkedToIt(t *testing.T) {
	sheet := v1TestSheet(t)
	before, _ := sheetPictures(t, sheet)
	// sprite (0,1) is drawn with the palette a palette file replaces: its image takes colours of that palette
	palette := before[spriteKey{0, 1}].palette
	red, green := palette[3], palette[4]
	img := rgbaImage(3, 2, red, green, nothing)
	out := mustSerialize(t, sheet, SpriteEdit{Kind: SpriteEditReplace, Group: 0, Image: 1, Width: 3, Height: 2, Colors: SpriteColorsRGBA, Pixels: img})
	after, _ := sheetPictures(t, out)

	// sprite (0,2) copies it, sprite (1,0) links to it: both keep the old picture.
	assertOthersUnchanged(t, before, after, spriteKey{0, 1})
	got := after[spriteKey{0, 1}]
	if got.w != 3 || got.h != 2 {
		t.Fatalf("replaced sprite is %dx%d, want 3x2", got.w, got.h)
	}
	if got.axisX != 5 || got.axisY != 6 {
		t.Errorf("replaced sprite axis (%d,%d), want its own (5,6)", got.axisX, got.axisY)
	}
	want := []color.RGBA{red, green, nothing, red, green, nothing}
	if !samePixels(got.pixels, want) {
		t.Errorf("replaced sprite shows %v, want %v", got.pixels, want)
	}
}

func TestSerializeSff_V1_ReplacedPaletteOwnerKeepsTheColoursOfSpritesSharingIt(t *testing.T) {
	sheet := v1TestSheet(t)
	before, _ := sheetPictures(t, sheet)
	palette := before[spriteKey{0, 0}].palette
	blue, red := palette[5], palette[6]
	img := rgbaImage(2, 2, blue, red)
	out := mustSerialize(t, sheet, SpriteEdit{Kind: SpriteEditReplace, Group: 0, Image: 0, Width: 2, Height: 2, Colors: SpriteColorsRGBA, Pixels: img, AxisX: intPtr(-4), AxisY: intPtr(70)})
	after, _ := sheetPictures(t, out)

	assertOthersUnchanged(t, before, after, spriteKey{0, 0})
	got := after[spriteKey{0, 0}]
	if !samePixels(got.pixels, []color.RGBA{blue, red, blue, red}) {
		t.Errorf("replaced sprite shows %v", got.pixels)
	}
	if got.axisX != -4 || got.axisY != 70 {
		t.Errorf("replaced sprite axis (%d,%d), want (-4,70)", got.axisX, got.axisY)
	}
}

func TestSerializeSff_V1_ReplacedSpriteBeforeACopyLeavesTheCopyAsItWas(t *testing.T) {
	sheet := v1TestSheet(t)
	before, _ := sheetPictures(t, sheet)
	out := mustSerialize(t, sheet, SpriteEdit{Kind: SpriteEditReplace, Group: 1, Image: 1, Width: 1, Height: 1, Colors: SpriteColorsRGBA, Pixels: rgbaImage(1, 1, green)})
	after, _ := sheetPictures(t, out)
	assertOthersUnchanged(t, before, after, spriteKey{1, 1})
}

func TestSerializeSff_V1_RemovedOwnerLeavesTheOtherSpritesAsTheyWere(t *testing.T) {
	sheet := v1TestSheet(t)
	before, _ := sheetPictures(t, sheet)
	for _, key := range []spriteKey{{0, 0}, {0, 1}, {1, 0}, {1, 1}, {1, 2}} {
		out := mustSerialize(t, sheet, SpriteEdit{Kind: SpriteEditDelete, Group: key[0], Image: key[1]})
		after, _ := sheetPictures(t, out)
		if _, ok := after[key]; ok {
			t.Errorf("sprite %v is still there", key)
		}
		assertOthersUnchanged(t, before, after, key)
	}
}

func TestSerializeSff_V1_AddedSpriteComesLastWithItsOwnAxisAndColours(t *testing.T) {
	sheet := v1TestSheet(t)
	before, _ := sheetPictures(t, sheet)
	img := rgbaImage(2, 2, red, green, blue, nothing)
	out := mustSerialize(t, sheet, SpriteEdit{Kind: SpriteEditAdd, Group: 7, Image: 3, Width: 2, Height: 2, AxisX: intPtr(1), AxisY: intPtr(2), Colors: SpriteColorsRGBA, Pixels: img})
	after, order := sheetPictures(t, out)
	assertOthersUnchanged(t, before, after, spriteKey{7, 3})
	if order[len(order)-1] != (spriteKey{7, 3}) {
		t.Fatalf("added sprite is not last: %v", order)
	}
	got := after[spriteKey{7, 3}]
	if !samePixels(got.pixels, []color.RGBA{red, green, blue, nothing}) || got.axisX != 1 || got.axisY != 2 {
		t.Errorf("added sprite shows %v axis (%d,%d)", got.pixels, got.axisX, got.axisY)
	}
}

func TestSerializeSff_V1_PngAlphaBecomesTransparentBelow128AndOpaqueFrom128(t *testing.T) {
	sheet := v1TestSheet(t)
	img := rgbaImage(4, 1, color.RGBA{10, 20, 30, 127}, color.RGBA{10, 20, 30, 128}, color.RGBA{40, 50, 60, 0}, color.RGBA{70, 80, 90, 255})
	out := mustSerialize(t, sheet, SpriteEdit{Kind: SpriteEditAdd, Group: 8, Image: 0, Width: 4, Height: 1, Colors: SpriteColorsRGBA, Pixels: img})
	after, _ := sheetPictures(t, out)
	want := []color.RGBA{nothing, {10, 20, 30, 255}, nothing, {70, 80, 90, 255}}
	if got := after[spriteKey{8, 0}].pixels; !samePixels(got, want) {
		t.Errorf("shows %v, want %v", got, want)
	}
}

func TestSerializeSff_V1_IndexedImageBringsItsOwnPalette(t *testing.T) {
	sheet := v1TestSheet(t)
	before, _ := sheetPictures(t, sheet)
	palette := make([]byte, 4*3)
	copy(palette, []byte{0, 0, 0, 255, 200, 100, 50, 255, 1, 2, 3, 255})
	out := mustSerialize(t, sheet, SpriteEdit{Kind: SpriteEditAdd, Group: 8, Image: 1, Width: 3, Height: 1, Colors: SpriteColorsIndexed, Pixels: []byte{2, 1, 0}, Palette: palette})
	after, _ := sheetPictures(t, out)
	assertOthersUnchanged(t, before, after, spriteKey{8, 1})
	want := []color.RGBA{{1, 2, 3, 255}, {200, 100, 50, 255}, {0, 0, 0, 255}} // index 0 of this palette is opaque black
	if got := after[spriteKey{8, 1}].pixels; !samePixels(got, want) {
		t.Errorf("shows %v, want %v", got, want)
	}
}

func TestSerializeSff_V1_RefusesAnImageWithMoreColoursThanThePaletteHolds(t *testing.T) {
	sheet := v1TestSheet(t)
	px := make([]byte, 0, 300*4)
	for i := 0; i < 300; i++ {
		px = append(px, byte(i), byte(i>>8), 7, 255)
	}
	mustFail(t, sheet, "(group 4, image 5)", SpriteEdit{Kind: SpriteEditAdd, Group: 4, Image: 5, Width: 300, Height: 1, Colors: SpriteColorsRGBA, Pixels: px})
	mustFail(t, sheet, "300 colours", SpriteEdit{Kind: SpriteEditAdd, Group: 4, Image: 5, Width: 300, Height: 1, Colors: SpriteColorsRGBA, Pixels: px})
}

func TestSerializeSff_AppliesTheEditsInOrder(t *testing.T) {
	for name, sheet := range map[string][]byte{"v1": v1TestSheet(t), "v2": v2TestSheet(t, 1)} {
		first := rgbaImage(1, 1, red)
		second := rgbaImage(2, 1, green, blue)
		out := mustSerialize(t, sheet,
			SpriteEdit{Kind: SpriteEditAdd, Group: 5, Image: 5, Width: 1, Height: 1, Colors: SpriteColorsRGBA, Pixels: first},
			SpriteEdit{Kind: SpriteEditReplace, Group: 5, Image: 5, Width: 2, Height: 1, Colors: SpriteColorsRGBA, Pixels: second})
		after, _ := sheetPictures(t, out)
		got := after[spriteKey{5, 5}]
		if got.w != 2 || !samePixels(got.pixels, []color.RGBA{green, blue}) {
			t.Errorf("%s: add then replace shows %dx%d %v", name, got.w, got.h, got.pixels)
		}

		// sprite (0,0) of a v1 sheet takes colours of the character's palette
		again := first
		pictures, _ := sheetPictures(t, sheet)
		if pictures[spriteKey{0, 0}].palette != nil && name == "v1" {
			again = rgbaImage(1, 1, pictures[spriteKey{0, 0}].palette[3])
		}
		out = mustSerialize(t, sheet,
			SpriteEdit{Kind: SpriteEditDelete, Group: 0, Image: 0},
			SpriteEdit{Kind: SpriteEditAdd, Group: 0, Image: 0, Width: 1, Height: 1, Colors: SpriteColorsRGBA, Pixels: again})
		after, order := sheetPictures(t, out)
		wantAgain := color.RGBA{again[0], again[1], again[2], again[3]}
		if order[len(order)-1] != (spriteKey{0, 0}) || !samePixels(after[spriteKey{0, 0}].pixels, []color.RGBA{wantAgain}) {
			t.Errorf("%s: delete then add of one key: order %v", name, order)
		}

		out = mustSerialize(t, sheet,
			SpriteEdit{Kind: SpriteEditAdd, Group: 5, Image: 6, Width: 1, Height: 1, Colors: SpriteColorsRGBA, Pixels: first},
			SpriteEdit{Kind: SpriteEditDelete, Group: 5, Image: 6})
		before, _ := sheetPictures(t, sheet)
		after, _ = sheetPictures(t, out)
		assertOthersUnchanged(t, before, after)
	}
}

func TestSerializeSff_RefusesEditsThatNameNoSpriteOrAnExistingOne(t *testing.T) {
	for _, sheet := range [][]byte{v1TestSheet(t), v2TestSheet(t, 1)} {
		img := rgbaImage(1, 1, red)
		mustFail(t, sheet, "(group 0, image 0)", SpriteEdit{Kind: SpriteEditAdd, Group: 0, Image: 0, Width: 1, Height: 1, Colors: SpriteColorsRGBA, Pixels: img})
		mustFail(t, sheet, "(group 9, image 9)", SpriteEdit{Kind: SpriteEditReplace, Group: 9, Image: 9, Width: 1, Height: 1, Colors: SpriteColorsRGBA, Pixels: img})
		mustFail(t, sheet, "(group 9, image 9)", SpriteEdit{Kind: SpriteEditDelete, Group: 9, Image: 9})
		mustFail(t, sheet, "kind", SpriteEdit{Kind: "move", Group: 0, Image: 0})
	}
}

func TestSerializeSff_RefusesWhatTheFormatCannotHold(t *testing.T) {
	img := rgbaImage(1, 1, red)
	for _, sheet := range [][]byte{v1TestSheet(t), v2TestSheet(t, 1)} {
		add := func(e SpriteEdit) SpriteEdit {
			e.Kind, e.Colors, e.Pixels = SpriteEditAdd, SpriteColorsRGBA, img
			if e.Width == 0 {
				e.Width, e.Height = 1, 1
			}
			return e
		}
		mustFail(t, sheet, "(group 70000, image 1)", add(SpriteEdit{Group: 70000, Image: 1}))
		mustFail(t, sheet, "(group 3, image -1)", add(SpriteEdit{Group: 3, Image: -1}))
		mustFail(t, sheet, "(group 3, image 1)", add(SpriteEdit{Group: 3, Image: 1, AxisX: intPtr(40000)}))
		mustFail(t, sheet, "(group 3, image 1)", add(SpriteEdit{Group: 3, Image: 1, Width: 5, Height: 5}))
		mustFail(t, sheet, "(group 3, image 1)", add(SpriteEdit{Group: 3, Image: 1, Width: -2, Height: 3}))
		big := add(SpriteEdit{Group: 3, Image: 1, Width: 5000, Height: 5000})
		big.Pixels = make([]byte, 5000*5000*4)
		mustFail(t, sheet, "(group 3, image 1)", big)
	}
}

func TestSerializeSff_RefusesASheetLargerThanTheFormatOffsets(t *testing.T) {
	restore := sffSizeLimit
	defer func() { sffSizeLimit = restore }()
	sffSizeLimit = 600
	for _, sheet := range [][]byte{v1TestSheet(t), v2TestSheet(t, 1)} {
		mustFail(t, sheet, "too large", SpriteEdit{Kind: SpriteEditAdd, Group: 6, Image: 6, Width: 1, Height: 1, Colors: SpriteColorsRGBA, Pixels: rgbaImage(1, 1, red)})
	}
}

func TestSerializeSff_V1_NamesTheSpriteAThatCannotBeKept(t *testing.T) {
	// sprite 0 has no pixels and nothing before it to take them from
	sprites := []sff.V1WriteSprite{
		{Group: 2, Image: 7, SharedPalette: true, PixelData: testPCX(t, 2, 2, 0)},
	}
	var buf bytes.Buffer
	if err := sff.SerializeV1(&buf, [4]byte{0, 0, 0, 1}, false, sprites); err != nil {
		t.Fatal(err)
	}
	sheet := buf.Bytes()
	// cut the sheet short: the declared span of the only sprite runs past the end
	mustFail(t, sheet[:len(sheet)-10], "(group 2, image 7)", SpriteEdit{Kind: SpriteEditAdd, Group: 3, Image: 3, Width: 1, Height: 1, Colors: SpriteColorsRGBA, Pixels: rgbaImage(1, 1, red)})
}

func TestSerializeSff_V2_ReplacedOwnerKeepsThePictureOfSpritesLinkedToIt(t *testing.T) {
	sheet := v2TestSheet(t, 1)
	before, _ := sheetPictures(t, sheet)
	palette := before[spriteKey{0, 0}].palette // bank (1,1), the palette a player chooses
	red, green := palette[3], palette[4]
	img := rgbaImage(2, 2, red, green)
	out := mustSerialize(t, sheet, SpriteEdit{Kind: SpriteEditReplace, Group: 0, Image: 0, Width: 2, Height: 2, Colors: SpriteColorsRGBA, Pixels: img})
	after, _ := sheetPictures(t, out)
	assertOthersUnchanged(t, before, after, spriteKey{0, 0})
	got := after[spriteKey{0, 0}]
	if got.w != 2 || got.h != 2 || got.axisX != 1 || got.axisY != 2 || !samePixels(got.pixels, []color.RGBA{red, green, red, green}) {
		t.Errorf("replaced sprite shows %dx%d axis (%d,%d) %v", got.w, got.h, got.axisX, got.axisY, got.pixels)
	}
}

func TestSerializeSff_V2_RemovedOwnerKeepsThePictureOfSpritesLinkedToIt(t *testing.T) {
	sheet := v2TestSheet(t, 1)
	before, _ := sheetPictures(t, sheet)
	for _, key := range []spriteKey{{0, 0}, {0, 1}, {0, 2}, {1, 0}, {1, 1}} {
		out := mustSerialize(t, sheet, SpriteEdit{Kind: SpriteEditDelete, Group: key[0], Image: key[1]})
		after, _ := sheetPictures(t, out)
		if _, ok := after[key]; ok {
			t.Errorf("sprite %v is still there", key)
		}
		assertOthersUnchanged(t, before, after, key)
	}
}

func paletteCount(t *testing.T, sheet []byte) int {
	t.Helper()
	table, err := sff.ParseV2(bytes.NewReader(sheet))
	if err != nil {
		t.Fatal(err)
	}
	return len(table.Palettes)
}

func TestSerializeSff_V2_ImageWhoseColoursAreInABankUsesThatBank(t *testing.T) {
	sheet := v2TestSheet(t, 1)
	before, _ := sheetPictures(t, sheet)
	bank := before[spriteKey{0, 0}].palette // bank 0, (1,1): a bank (1,2) is a palette a player chooses, images are not put on it
	// colours of bank 0 at indices 3 and 4, and a transparent pixel
	img := rgbaImage(3, 1, bank[3], bank[4], nothing)
	out := mustSerialize(t, sheet, SpriteEdit{Kind: SpriteEditAdd, Group: 6, Image: 0, Width: 3, Height: 1, Colors: SpriteColorsRGBA, Pixels: img})
	if got := paletteCount(t, out); got != 2 {
		t.Errorf("%d banks, want the 2 it had", got)
	}
	after, _ := sheetPictures(t, out)
	assertOthersUnchanged(t, before, after, spriteKey{6, 0})
	if got := after[spriteKey{6, 0}].pixels; !samePixels(got, []color.RGBA{bank[3], bank[4], nothing}) {
		t.Errorf("shows %v", got)
	}
}

func TestSerializeSff_V2_ImageWithNewColoursGetsABankAndTheOthersKeepTheirs(t *testing.T) {
	sheet := v2TestSheet(t, 1)
	before, _ := sheetPictures(t, sheet)
	img := rgbaImage(3, 1, color.RGBA{1, 2, 3, 255}, color.RGBA{4, 5, 6, 255}, nothing)
	e1 := SpriteEdit{Kind: SpriteEditAdd, Group: 6, Image: 0, Width: 3, Height: 1, Colors: SpriteColorsRGBA, Pixels: img}
	e2 := e1
	e2.Image = 1
	out := mustSerialize(t, sheet, e1, e2)
	if got := paletteCount(t, out); got != 3 {
		t.Errorf("%d banks, want 3: one new bank for both sprites", got)
	}
	after, _ := sheetPictures(t, out)
	assertOthersUnchanged(t, before, after, spriteKey{6, 0}, spriteKey{6, 1})
	for _, key := range []spriteKey{{6, 0}, {6, 1}} {
		if got := after[key].pixels; !samePixels(got, []color.RGBA{{1, 2, 3, 255}, {4, 5, 6, 255}, nothing}) {
			t.Errorf("%v shows %v", key, got)
		}
	}
}

func TestSerializeSff_V2_IndexedImageUsesTheBankWithItsColoursOrGetsOne(t *testing.T) {
	sheet := v2TestSheet(t, 1)
	before, _ := sheetPictures(t, sheet)
	bank1 := before[spriteKey{0, 0}].palette // bank (1,1)
	same := make([]byte, 0, 5*4)
	for _, c := range bank1[:5] {
		same = append(same, c.R, c.G, c.B, c.A)
	}
	out := mustSerialize(t, sheet, SpriteEdit{Kind: SpriteEditAdd, Group: 6, Image: 0, Width: 2, Height: 1, Colors: SpriteColorsIndexed, Pixels: []byte{4, 0}, Palette: same})
	if got := paletteCount(t, out); got != 2 {
		t.Errorf("%d banks, want the 2 it had", got)
	}
	after, _ := sheetPictures(t, out)
	if got := after[spriteKey{6, 0}].pixels; !samePixels(got, []color.RGBA{bank1[4], nothing}) {
		t.Errorf("shows %v", got)
	}

	other := []byte{0, 0, 0, 0, 9, 8, 7, 255}
	out = mustSerialize(t, sheet, SpriteEdit{Kind: SpriteEditAdd, Group: 6, Image: 0, Width: 2, Height: 1, Colors: SpriteColorsIndexed, Pixels: []byte{1, 0}, Palette: other})
	if got := paletteCount(t, out); got != 3 {
		t.Errorf("%d banks, want 3", got)
	}
	after, _ = sheetPictures(t, out)
	assertOthersUnchanged(t, before, after, spriteKey{6, 0})
	if got := after[spriteKey{6, 0}].pixels; !samePixels(got, []color.RGBA{{9, 8, 7, 255}, nothing}) {
		t.Errorf("shows %v", got)
	}
}

func TestSerializeSff_V2_PartialAlphaIsKeptAsTrueColour(t *testing.T) {
	sheet := v2TestSheet(t, 1)
	img := rgbaImage(2, 1, color.RGBA{10, 20, 30, 100}, color.RGBA{50, 60, 70, 255})
	out := mustSerialize(t, sheet, SpriteEdit{Kind: SpriteEditAdd, Group: 6, Image: 0, Width: 2, Height: 1, Colors: SpriteColorsRGBA, Pixels: img})
	after, _ := sheetPictures(t, out)
	got := after[spriteKey{6, 0}]
	if got.palette != nil || !samePixels(got.pixels, []color.RGBA{{10, 20, 30, 100}, {50, 60, 70, 255}}) {
		t.Errorf("shows %v", got.pixels)
	}
}

func TestSerializeSff_V2_PartialAlphaIsRefusedInASheetOfVersion2_00(t *testing.T) {
	sheet := v2TestSheet(t, 0)
	img := rgbaImage(2, 1, color.RGBA{10, 20, 30, 100}, color.RGBA{50, 60, 70, 255})
	mustFail(t, sheet, "(group 6, image 0)", SpriteEdit{Kind: SpriteEditAdd, Group: 6, Image: 0, Width: 2, Height: 1, Colors: SpriteColorsRGBA, Pixels: img})
}

func TestSerializeSff_V2_ReplaceKeepsTheAxisAndTheBankOfTheSprite(t *testing.T) {
	sheet := v2TestSheet(t, 1)
	before, _ := sheetPictures(t, sheet)
	bank1 := before[spriteKey{0, 0}].palette
	out := mustSerialize(t, sheet, SpriteEdit{Kind: SpriteEditReplace, Group: 0, Image: 0, Width: 2, Height: 1, Colors: SpriteColorsRGBA, Pixels: rgbaImage(2, 1, bank1[2], bank1[7])})
	after, _ := sheetPictures(t, out)
	assertOthersUnchanged(t, before, after, spriteKey{0, 0})
	got := after[spriteKey{0, 0}]
	if got.axisX != 1 || got.axisY != 2 || *got.palette != *bank1 {
		t.Errorf("axis (%d,%d), bank changed %v", got.axisX, got.axisY, *got.palette != *bank1)
	}
}

func TestSerializeSff_RefusesPixelsThatDoNotFitTheSize(t *testing.T) {
	for _, sheet := range [][]byte{v1TestSheet(t), v2TestSheet(t, 1)} {
		mustFail(t, sheet, "(group 3, image 3)", SpriteEdit{Kind: SpriteEditAdd, Group: 3, Image: 3, Width: 2, Height: 2, Colors: SpriteColorsRGBA, Pixels: make([]byte, 15)})
		mustFail(t, sheet, "(group 3, image 3)", SpriteEdit{Kind: SpriteEditAdd, Group: 3, Image: 3, Width: 2, Height: 2, Colors: SpriteColorsIndexed, Pixels: []byte{0, 1, 2, 9}, Palette: make([]byte, 12)})
		mustFail(t, sheet, "(group 3, image 3)", SpriteEdit{Kind: SpriteEditAdd, Group: 3, Image: 3, Width: 1, Height: 1, Colors: "cmyk", Pixels: make([]byte, 4)})
	}
}

// v1Entries reads the table of a v1 sheet.
func v1Entries(t *testing.T, sheet []byte) []sff.V1SpriteEntry {
	t.Helper()
	table, err := sff.ParseV1(bytes.NewReader(sheet))
	if err != nil {
		t.Fatal(err)
	}
	return table.Sprites
}

func TestSerializeSff_V1_ReplacedImageWithTheColoursOfItsPaletteKeepsThePaletteAndWhatSharesIt(t *testing.T) {
	sheet := v1TestSheet(t)
	before, _ := sheetPictures(t, sheet)
	palette := before[spriteKey{0, 0}].palette // owned by sprite 0, shared by sprite 1
	img := rgbaImage(3, 1, palette[3], palette[9], nothing)
	out := mustSerialize(t, sheet, SpriteEdit{Kind: SpriteEditReplace, Group: 0, Image: 0, Width: 3, Height: 1, Colors: SpriteColorsRGBA, Pixels: img})
	after, _ := sheetPictures(t, out)
	assertOthersUnchanged(t, before, after, spriteKey{0, 0})
	if got := after[spriteKey{0, 0}]; !samePixels(got.pixels, []color.RGBA{palette[3], palette[9], {}}) || *got.palette != *palette {
		t.Errorf("replaced sprite shows %v", got.pixels)
	}
	// nothing was copied: sprite 1 still shares the palette of the sprite before it
	entries := v1Entries(t, out)
	if !entries[1].SharedPalette || entries[0].SharedPalette {
		t.Errorf("palette sharing changed: sprite 0 shared %v, sprite 1 shared %v", entries[0].SharedPalette, entries[1].SharedPalette)
	}
	if len(out) > len(sheet)+400 {
		t.Errorf("the sheet grew from %d to %d bytes", len(sheet), len(out))
	}
}

func TestSerializeSff_V1_AddedImageWithTheColoursOfTheLastPaletteSharesIt(t *testing.T) {
	sheet := v1TestSheet(t)
	before, _ := sheetPictures(t, sheet)
	palette := before[spriteKey{1, 2}].palette // the last sprite, palette 2
	img := rgbaImage(2, 1, palette[4], palette[7])
	out := mustSerialize(t, sheet, SpriteEdit{Kind: SpriteEditAdd, Group: 9, Image: 0, Width: 2, Height: 1, Colors: SpriteColorsRGBA, Pixels: img})
	after, _ := sheetPictures(t, out)
	assertOthersUnchanged(t, before, after, spriteKey{9, 0})
	if got := after[spriteKey{9, 0}]; !samePixels(got.pixels, []color.RGBA{palette[4], palette[7]}) || *got.palette != *palette {
		t.Errorf("added sprite shows %v", got.pixels)
	}
	entries := v1Entries(t, out)
	if !entries[len(entries)-1].SharedPalette {
		t.Error("the added sprite carries a palette of its own")
	}
}

func TestSerializeSff_V1_IndexedImageWithThePaletteOfTheSheetKeepsSharing(t *testing.T) {
	sheet := v1TestSheet(t)
	before, _ := sheetPictures(t, sheet)
	palette := before[spriteKey{1, 2}].palette
	rgba := make([]byte, 0, 4*4)
	for _, c := range palette[:4] {
		rgba = append(rgba, c.R, c.G, c.B, 255)
	}
	out := mustSerialize(t, sheet, SpriteEdit{Kind: SpriteEditAdd, Group: 9, Image: 0, Width: 2, Height: 1, Colors: SpriteColorsIndexed, Pixels: []byte{3, 1}, Palette: rgba})
	after, _ := sheetPictures(t, out)
	if got := after[spriteKey{9, 0}]; !samePixels(got.pixels, []color.RGBA{palette[3], palette[1]}) {
		t.Errorf("added sprite shows %v", got.pixels)
	}
	if entries := v1Entries(t, out); !entries[len(entries)-1].SharedPalette {
		t.Error("the added sprite carries a palette of its own")
	}
}

// rawV1 is one subheader and its bytes as a file holds them, written without
// any rule of the sff library, so a sheet can have a shape that library
// does not write (a zero-length sprite that links to a sprite that is not the
// one before it, a key twice).
type rawV1 struct {
	group, image, axisX, axisY int
	link                       int
	ps                         byte
	data                       []byte
	// declared is the length the subheader says when it is not len(data)
	declared int
}

func rawV1Sheet(entries []rawV1) []byte {
	out := make([]byte, 512)
	copy(out, "ElecbyteSpr\x00")
	out[15] = 1
	binary.LittleEndian.PutUint32(out[20:], uint32(len(entries)))
	binary.LittleEndian.PutUint32(out[24:], 512)
	at := 512
	for i, e := range entries {
		next := at + 32 + len(e.data)
		if i == len(entries)-1 {
			next = 0
		}
		sub := make([]byte, 32)
		binary.LittleEndian.PutUint32(sub[0:], uint32(next))
		length := len(e.data)
		if e.declared != 0 {
			length = e.declared
		}
		binary.LittleEndian.PutUint32(sub[4:], uint32(length))
		binary.LittleEndian.PutUint16(sub[8:], uint16(int16(e.axisX)))
		binary.LittleEndian.PutUint16(sub[10:], uint16(int16(e.axisY)))
		binary.LittleEndian.PutUint16(sub[12:], uint16(e.group))
		binary.LittleEndian.PutUint16(sub[14:], uint16(e.image))
		binary.LittleEndian.PutUint16(sub[16:], uint16(e.link))
		sub[18] = e.ps
		out = append(out, sub...)
		out = append(out, e.data...)
		at = next
	}
	return out
}

// ownV1 is the bytes of a sprite that owns its palette: the PCX, 0x0C, the palette.
func ownV1(t *testing.T, w, h, seed, paletteSeed int) []byte {
	t.Helper()
	data := append(testPCX(t, w, h, seed), testPalette768(paletteSeed)...)
	return data
}

// manyColours is a w x 1 image of n distinct opaque colours then a transparent pixel.
func manyColours(n int) (int, []byte, []color.RGBA) {
	var colours []color.RGBA
	for i := 0; i < n; i++ {
		colours = append(colours, color.RGBA{byte(10 + i*7), byte(200 - i*5), byte(i * 3), 255})
	}
	colours = append(colours, color.RGBA{})
	return len(colours), rgbaImage(len(colours), 1, colours...), colours
}

func TestSerializeSff_V1_ImageOfManyColoursIsReadByIkemenGO(t *testing.T) {
	// 13 colours or more put a pixel of index 12, the byte Ikemen GO takes for the palette marker
	for _, n := range []int{13, 40, 200} {
		sheet := v1TestSheet(t)
		before, _ := sheetPictures(t, sheet)
		width, img, want := manyColours(n)
		out := mustSerialize(t, sheet,
			SpriteEdit{Kind: SpriteEditReplace, Group: 1, Image: 1, Width: width, Height: 1, Colors: SpriteColorsRGBA, Pixels: img},
			SpriteEdit{Kind: SpriteEditAdd, Group: 8, Image: 8, Width: width, Height: 1, Colors: SpriteColorsRGBA, Pixels: img})
		after, _ := sheetPictures(t, out)
		assertOthersUnchanged(t, before, after, spriteKey{1, 1}, spriteKey{8, 8})
		for _, key := range []spriteKey{{1, 1}, {8, 8}} {
			if got := after[key]; got.w != width || !samePixels(got.pixels, want) {
				t.Errorf("%d colours: %v shows %dx%d %v, want %v", n, key, got.w, got.h, got.pixels, want)
			}
		}
	}
}

func TestSerializeSff_V1_ZeroLengthSpriteKeepsTheLinkOfTheFile(t *testing.T) {
	sheet := rawV1Sheet([]rawV1{
		{group: 0, image: 0, data: ownV1(t, 4, 3, 0, 1)},
		{group: 0, image: 1, data: ownV1(t, 3, 3, 1, 2)},
		{group: 0, image: 2, link: 0},
		{group: 0, image: 3, ps: 1, data: testPCX(t, 2, 2, 2)},
	})
	before, _ := sheetPictures(t, sheet)
	if got := before[spriteKey{0, 2}]; got.w != 4 || got.h != 3 {
		t.Fatalf("fixture: the copy of sprite 0 is %dx%d", got.w, got.h)
	}
	for name, edits := range map[string][]SpriteEdit{
		"add":     {{Kind: SpriteEditAdd, Group: 9, Image: 9, Width: 1, Height: 1, Colors: SpriteColorsRGBA, Pixels: rgbaImage(1, 1, red)}},
		"replace": {{Kind: SpriteEditReplace, Group: 0, Image: 1, Width: 1, Height: 1, Colors: SpriteColorsRGBA, Pixels: rgbaImage(1, 1, red)}},
		"delete1": {{Kind: SpriteEditDelete, Group: 0, Image: 1}},
	} {
		out := mustSerialize(t, sheet, edits...)
		after, _ := sheetPictures(t, out)
		skip := []spriteKey{{9, 9}}
		if name == "replace" || name == "delete1" {
			skip = []spriteKey{{0, 1}}
		}
		assertOthersUnchanged(t, before, after, skip...)
	}
	// sprite (0,2) draws the picture and the palette of sprite (0,0), which gives palette 0 to sprite (0,1) when it goes:
	// the copy cannot be reached by a palette file any more, it is refused
	mustFail(t, sheet, "(group 0, image 2)", SpriteEdit{Kind: SpriteEditDelete, Group: 0, Image: 0})
}

func TestSerializeSff_V1_ReplacedFirstSpriteThatSharesItsPaletteGetsAPaletteOfItsOwn(t *testing.T) {
	// the first sprite of a table is read apart from the flag, and so is (0,0)
	for _, group := range []int{0, 5} {
		sheet := rawV1Sheet([]rawV1{
			{group: group, image: 0, ps: 1, data: ownV1(t, 4, 3, 0, 1)},
			{group: 0, image: 1, ps: 1, data: testPCX(t, 3, 3, 1)},
		})
		key := spriteKey{group, 0}
		before, _ := sheetPictures(t, sheet)
		// colours of its own palette: the sprite then keeps its palette, which must stay at the end of its bytes
		palette := before[key].palette
		want := []color.RGBA{palette[3], palette[4], {}}
		out := mustSerialize(t, sheet, SpriteEdit{Kind: SpriteEditReplace, Group: group, Image: 0, Width: 3, Height: 1, Colors: SpriteColorsRGBA, Pixels: rgbaImage(3, 1, palette[3], palette[4], nothing)})
		after, _ := sheetPictures(t, out)
		assertOthersUnchanged(t, before, after, key)
		if got := after[key]; !samePixels(got.pixels, want) {
			t.Errorf("group %d: replaced first sprite shows %v, want %v", group, got.pixels, want)
		}
		// colours it does not have: a palette file would replace its palette, the sprite is refused
		_, img, _ := manyColours(5)
		mustFail(t, sheet, spriteName(group, 0), SpriteEdit{Kind: SpriteEditReplace, Group: group, Image: 0, Width: 6, Height: 1, Colors: SpriteColorsRGBA, Pixels: img})
	}
}

func TestSerializeSff_V1_IndexedImageShowsItsOpaqueIndexZeroAndItsTransparentEntry(t *testing.T) {
	sheet := v1TestSheet(t)
	palette := make([]byte, 6*4)
	copy(palette[0:], []byte{10, 20, 30, 255}) // index 0, opaque
	copy(palette[5*4:], []byte{0, 0, 0, 0})    // index 5, transparent
	out := mustSerialize(t, sheet, SpriteEdit{Kind: SpriteEditAdd, Group: 8, Image: 1, Width: 4, Height: 1, Colors: SpriteColorsIndexed, Pixels: []byte{0, 5, 0, 5}, Palette: palette})
	after, _ := sheetPictures(t, out)
	want := []color.RGBA{{10, 20, 30, 255}, {}, {10, 20, 30, 255}, {}}
	if got := after[spriteKey{8, 1}].pixels; !samePixels(got, want) {
		t.Errorf("shows %v, want %v", got, want)
	}
}

func TestSerializeSff_V1_DeletingAKeyHeldTwiceDeletesBoth(t *testing.T) {
	sheet := rawV1Sheet([]rawV1{
		{group: 0, image: 0, data: ownV1(t, 4, 3, 0, 1)},
		{group: 1, image: 0, data: ownV1(t, 3, 3, 1, 2)},
		{group: 2, image: 0, data: ownV1(t, 2, 2, 2, 3)},
		{group: 1, image: 0, data: ownV1(t, 5, 2, 3, 4)},
	})
	before, _ := sheetPictures(t, sheet)
	out := mustSerialize(t, sheet, SpriteEdit{Kind: SpriteEditDelete, Group: 1, Image: 0})
	after, _ := sheetPictures(t, out)
	if _, ok := after[spriteKey{1, 0}]; ok {
		t.Error("a sprite of the deleted key is still there")
	}
	assertOthersUnchanged(t, before, after, spriteKey{1, 0})
}

func TestSerializeSff_V2_NeverChoosesABankWhoseKeyIsHeldBeforeIt(t *testing.T) {
	rle, err := sff.EncodeV2Sprite(sff.V2FormatRLE8, &sff.V2Image{Width: 2, Height: 1, BytesPerPixel: 1, Pixels: []byte{1, 2}})
	if err != nil {
		t.Fatal(err)
	}
	sprites := []sff.V2WriteSprite{
		{Group: 0, Image: 0, Width: 2, Height: 1, Format: sff.V2FormatRLE8, ColorDepth: 8, PaletteIndex: 0, PixelData: rle},
		{Group: 0, Image: 1, Width: 2, Height: 1, Format: sff.V2FormatRLE8, ColorDepth: 8, PaletteIndex: 2, PixelData: rle},
	}
	palettes := []sff.V2WritePalette{
		{Group: 1, Number: 1, ColorCount: 256, ColorData: testPalette1024(1)},
		{Group: 1, Number: 2, ColorCount: 256, ColorData: testPalette1024(2)},
		{Group: 1, Number: 2, ColorCount: 256, ColorData: testPalette1024(3)}, // same key as the bank before it
	}
	var buf bytes.Buffer
	if err := sff.SerializeV2(&buf, [4]byte{0, 1, 0, 2}, sprites, palettes); err != nil {
		t.Fatal(err)
	}
	sheet := buf.Bytes()
	before, _ := sheetPictures(t, sheet)
	onlyInThird := testPalette1024(3)
	img := []byte{onlyInThird[4*7], onlyInThird[4*7+1], onlyInThird[4*7+2], 255}
	out := mustSerialize(t, sheet, SpriteEdit{Kind: SpriteEditAdd, Group: 6, Image: 0, Width: 1, Height: 1, Colors: SpriteColorsRGBA, Pixels: img})
	after, _ := sheetPictures(t, out)
	assertOthersUnchanged(t, before, after, spriteKey{6, 0})
	want := []color.RGBA{{img[0], img[1], img[2], 255}}
	if got := after[spriteKey{6, 0}].pixels; !samePixels(got, want) {
		t.Errorf("shows %v, want %v", got, want)
	}
}

func TestSerializeSff_V1_ReplacedImageWithNewColoursLeavesTheSpritesThatShareThePaletteSharingIt(t *testing.T) {
	// a palette of its own (Q) that two sprites share, and that no palette file replaces
	sheet := rawV1Sheet([]rawV1{
		{group: 0, image: 0, data: ownV1(t, 4, 3, 0, 1)},
		{group: 5, image: 0, data: ownV1(t, 3, 3, 1, 2)},
		{group: 5, image: 1, ps: 1, data: testPCX(t, 3, 3, 1)},
		{group: 5, image: 2, ps: 1, data: testPCX(t, 2, 2, 2)},
	})
	before, _ := sheetPictures(t, sheet)
	width, img, want := manyColours(30)
	out := mustSerialize(t, sheet, SpriteEdit{Kind: SpriteEditReplace, Group: 5, Image: 0, Width: width, Height: 1, Colors: SpriteColorsRGBA, Pixels: img, AxisX: intPtr(2), AxisY: intPtr(3)})
	after, _ := sheetPictures(t, out)
	assertOthersUnchanged(t, before, after, spriteKey{5, 0})
	if got := after[spriteKey{5, 0}]; !samePixels(got.pixels, want) || got.axisX != 2 || got.axisY != 3 {
		t.Errorf("replaced sprite shows %v axis (%d,%d)", got.pixels, got.axisX, got.axisY)
	}
	// the sprites after it share one palette block, the first of them holds it
	shared := 0
	for _, e := range v1Entries(t, out) {
		if e.Group == 5 && e.Image == 2 && e.SharedPalette {
			shared++
		}
	}
	if shared != 1 {
		t.Error("sprite (5,2) has a palette of its own now")
	}
}

// A zero-length sprite that links to a sprite sharing the palette of (0,0): when the sprite it links to is
// replaced or deleted it must still be drawn with a palette a palette file recolours.
func TestSerializeSff_V1_RepairedSpriteIsStillRecolouredByAPaletteFile(t *testing.T) {
	sheet := rawV1Sheet([]rawV1{
		{group: 0, image: 0, data: ownV1(t, 4, 3, 0, 1)},
		{group: 10, image: 0, ps: 1, data: testPCX(t, 3, 3, 1)},
		{group: 10, image: 1, link: 1},
		{group: 10, image: 2, ps: 1, data: testPCX(t, 2, 2, 2)},
	})
	before, _ := sheetPictures(t, sheet)
	if !before[spriteKey{10, 1}].recoloured {
		t.Fatal("fixture: the linked sprite is not recoloured")
	}
	for name, e := range map[string]SpriteEdit{
		"delete":  {Kind: SpriteEditDelete, Group: 10, Image: 0},
		"replace": {Kind: SpriteEditReplace, Group: 10, Image: 0, Width: 2, Height: 1, Colors: SpriteColorsRGBA, Pixels: rgbaImage(2, 1, before[spriteKey{0, 0}].palette[3], nothing)},
	} {
		out := mustSerialize(t, sheet, e)
		after, _ := sheetPictures(t, out)
		skip := []spriteKey{{10, 0}}
		assertOthersUnchanged(t, before, after, skip...)
		if !after[spriteKey{10, 1}].recoloured {
			t.Errorf("%s: the repaired sprite is not recoloured by a palette file any more", name)
		}
	}
}

// (0,0) and (9000,0) are repointed to the chosen palette whatever their palette is: an image with colours that
// are not in it would be drawn with the wrong colours, so it is refused; one that fits is kept.
func TestSerializeSff_V1_ActKeysTakeOnlyColoursOfTheirPalette(t *testing.T) {
	sheet := rawV1Sheet([]rawV1{
		{group: 9000, image: 0, data: ownV1(t, 4, 3, 0, 1)},
		{group: 0, image: 0, ps: 1, data: testPCX(t, 3, 3, 1)},
		{group: 5, image: 0, ps: 1, data: testPCX(t, 2, 2, 2)},
	})
	before, _ := sheetPictures(t, sheet)
	for _, key := range []spriteKey{{9000, 0}, {0, 0}} {
		palette := before[key].palette
		fit := rgbaImage(2, 1, palette[3], palette[5])
		out := mustSerialize(t, sheet, SpriteEdit{Kind: SpriteEditReplace, Group: key[0], Image: key[1], Width: 2, Height: 1, Colors: SpriteColorsRGBA, Pixels: fit})
		after, _ := sheetPictures(t, out)
		assertOthersUnchanged(t, before, after, key)
		got := after[key]
		if !got.recoloured || !samePixels(got.pixels, []color.RGBA{palette[3], palette[5]}) || *got.palette != *palette {
			t.Errorf("%v: replaced with colours of its palette it shows %v recoloured %v", key, got.pixels, got.recoloured)
		}
		_, img, _ := manyColours(6)
		mustFail(t, sheet, spriteName(key[0], key[1]), SpriteEdit{Kind: SpriteEditReplace, Group: key[0], Image: key[1], Width: 7, Height: 1, Colors: SpriteColorsRGBA, Pixels: img})
	}
	// an added (9000,0) or (0,0) follows the same rule
	for _, key := range []spriteKey{{9000, 0}, {0, 0}} {
		bare := rawV1Sheet([]rawV1{
			{group: 1, image: 0, data: ownV1(t, 4, 3, 0, 1)},
			{group: 1, image: 1, ps: 1, data: testPCX(t, 3, 3, 1)},
		})
		pictures, _ := sheetPictures(t, bare)
		palette := pictures[spriteKey{1, 0}].palette
		out := mustSerialize(t, bare, SpriteEdit{Kind: SpriteEditAdd, Group: key[0], Image: key[1], Width: 2, Height: 1, Colors: SpriteColorsRGBA, Pixels: rgbaImage(2, 1, palette[2], palette[4])})
		after, _ := sheetPictures(t, out)
		if got := after[key]; !got.recoloured || !samePixels(got.pixels, []color.RGBA{palette[2], palette[4]}) {
			t.Errorf("added %v shows %v recoloured %v", key, got.pixels, got.recoloured)
		}
		_, img, _ := manyColours(6)
		mustFail(t, bare, spriteName(key[0], key[1]), SpriteEdit{Kind: SpriteEditAdd, Group: key[0], Image: key[1], Width: 7, Height: 1, Colors: SpriteColorsRGBA, Pixels: img})
	}
}

// A sprite a palette file recolours keeps to the character's palette when it is replaced.
func TestSerializeSff_V1_ReplacedRecolouredSpriteWithNewColoursIsRefused(t *testing.T) {
	sheet := rawV1Sheet([]rawV1{
		{group: 0, image: 0, data: ownV1(t, 4, 3, 0, 1)},
		{group: 5, image: 0, ps: 1, data: testPCX(t, 3, 3, 1)},
	})
	_, img, _ := manyColours(6)
	mustFail(t, sheet, "(group 5, image 0)", SpriteEdit{Kind: SpriteEditReplace, Group: 5, Image: 0, Width: 7, Height: 1, Colors: SpriteColorsRGBA, Pixels: img})
}

func TestV1View_SameAsComparesTheSizeOfTheImageToo(t *testing.T) {
	pal := make([]byte, 768)
	wide := mustPCX(t, 4, 1, 3)
	tall := mustPCX(t, 1, 4, 3)
	a := v1View{stream: wide, pal: pal, ok: true}
	b := v1View{stream: tall, pal: pal, ok: true}
	if a.sameAs(b) {
		t.Error("a 4x1 and a 1x4 image with the same pixels are the same picture")
	}
}

func mustPCX(t *testing.T, w, h, value int) []byte {
	t.Helper()
	data, err := sff.EncodePCX(&sff.PCXImage{Width: w, Height: h, BytesPerPixel: 1, Pixels: bytes.Repeat([]byte{byte(value)}, w*h)})
	if err != nil {
		t.Fatal(err)
	}
	return data
}

// A sprite ends where the next subheader starts, not at its declared length.
func TestSerializeSff_V1_SpriteEndsAtTheNextSubheader(t *testing.T) {
	good := ownV1(t, 4, 3, 0, 1)
	sheet := rawV1Sheet([]rawV1{
		{group: 0, image: 0, data: good, declared: len(good) - 40},
		{group: 0, image: 1, data: ownV1(t, 3, 3, 1, 2)},
	})
	before, _ := sheetPictures(t, sheet)
	out := mustSerialize(t, sheet, SpriteEdit{Kind: SpriteEditAdd, Group: 7, Image: 7, Width: 1, Height: 1, Colors: SpriteColorsRGBA, Pixels: rgbaImage(1, 1, red)})
	after, _ := sheetPictures(t, out)
	assertOthersUnchanged(t, before, after, spriteKey{7, 7})
}

func TestSerializeSff_V2_DeletingAKeyHeldTwiceDeletesBoth(t *testing.T) {
	rle, err := sff.EncodeV2Sprite(sff.V2FormatRLE8, &sff.V2Image{Width: 2, Height: 1, BytesPerPixel: 1, Pixels: []byte{1, 2}})
	if err != nil {
		t.Fatal(err)
	}
	sprites := []sff.V2WriteSprite{
		{Group: 0, Image: 0, Width: 2, Height: 1, Format: sff.V2FormatRLE8, ColorDepth: 8, PixelData: rle},
		{Group: 3, Image: 0, Width: 2, Height: 1, Format: sff.V2FormatRLE8, ColorDepth: 8, PixelData: rle},
		{Group: 4, Image: 0, Width: 2, Height: 1, Format: sff.V2FormatRLE8, ColorDepth: 8, PixelData: rle},
		{Group: 3, Image: 0, Width: 2, Height: 1, Format: sff.V2FormatRLE8, ColorDepth: 8, PixelData: rle},
	}
	palettes := []sff.V2WritePalette{{Group: 1, Number: 1, ColorCount: 256, ColorData: testPalette1024(1)}}
	var buf bytes.Buffer
	if err := sff.SerializeV2(&buf, [4]byte{0, 1, 0, 2}, sprites, palettes); err != nil {
		t.Fatal(err)
	}
	sheet := buf.Bytes()
	before, _ := sheetPictures(t, sheet)
	out := mustSerialize(t, sheet, SpriteEdit{Kind: SpriteEditDelete, Group: 3, Image: 0})
	after, _ := sheetPictures(t, out)
	if _, ok := after[spriteKey{3, 0}]; ok {
		t.Error("the second sprite of the key shows once the first is gone")
	}
	assertOthersUnchanged(t, before, after, spriteKey{3, 0})
}

// A bank of group 1 is one the player chooses between and a palette file replaces: a new bank is made in
// another group and a bank (1,k>=2) is never the target of an image.
func TestSerializeSff_V2_NewBanksAreOutsideGroup1AndBanksOneToTwoAreNotTargets(t *testing.T) {
	sheet := v2TestSheet(t, 1) // banks (1,1) and (1,2)
	before, _ := sheetPictures(t, sheet)
	bank2 := before[spriteKey{0, 2}].palette // sprite on bank (1,2)
	onlyIn2 := rgbaImage(2, 1, bank2[3], bank2[4])
	out := mustSerialize(t, sheet, SpriteEdit{Kind: SpriteEditAdd, Group: 6, Image: 0, Width: 2, Height: 1, Colors: SpriteColorsRGBA, Pixels: onlyIn2})
	if got := paletteCount(t, out); got != 3 {
		t.Fatalf("%d banks, want 3: an image is not put on bank (1,2)", got)
	}
	table, err := sff.ParseV2(bytes.NewReader(out))
	if err != nil {
		t.Fatal(err)
	}
	if last := table.Palettes[len(table.Palettes)-1]; last.Group == 1 {
		t.Errorf("the new bank is (%d,%d): a bank of group 1 is one the player can choose", last.Group, last.Number)
	}
	after, _ := sheetPictures(t, out)
	if got := after[spriteKey{6, 0}]; !samePixels(got.pixels, []color.RGBA{bank2[3], bank2[4]}) {
		t.Errorf("shows %v", got.pixels)
	}
}

func TestSerializeSff_V2_ABankLinkedToALaterBankDrawsLikeTheFirstBank(t *testing.T) {
	px := []byte{1, 2, 3, 4}
	sheet := rawV2Sheet(1, []rawV2Palette{
		{group: 1, number: 1, colours: v2Colours(1)},
		{group: 5, number: 2, link: 2},
		{group: 5, number: 3, colours: v2Colours(3)},
	}, []rawV2Sprite{
		{group: 0, image: 0, w: 2, h: 2, palette: 1, data: px},
		{group: 0, image: 1, w: 2, h: 2, palette: 0, data: px},
	})
	before, _ := sheetPictures(t, sheet)
	img := before[spriteKey{0, 1}].palette
	// colours that only the bank it links to (3) has: bank 1 is drawn with the first bank, not with bank 2
	onlyIn3 := v2Colours(3)
	want := color.RGBA{onlyIn3[4*7], onlyIn3[4*7+1], onlyIn3[4*7+2], 255}
	out := mustSerialize(t, sheet, SpriteEdit{Kind: SpriteEditAdd, Group: 6, Image: 0, Width: 1, Height: 1, Colors: SpriteColorsRGBA, Pixels: []byte{want.R, want.G, want.B, 255}})
	after, _ := sheetPictures(t, out)
	assertOthersUnchanged(t, before, after, spriteKey{6, 0})
	if got := after[spriteKey{6, 0}].pixels; !samePixels(got, []color.RGBA{want}) {
		t.Errorf("shows %v, want %v", got, want)
	}
	_ = img
}

func v2Colours(seed int) []byte {
	p := make([]byte, 16*4)
	for k := 0; k < 16; k++ {
		p[k*4], p[k*4+1], p[k*4+2], p[k*4+3] = byte(k*10+seed), byte(seed), byte(k), 255
	}
	return p
}

type rawV2Palette struct {
	group, number, link int
	colours             []byte
}

type rawV2Sprite struct {
	group, image, w, h, link, palette int
	data                              []byte
}

func rawV2Sheet(minor byte, palettes []rawV2Palette, sprites []rawV2Sprite) []byte {
	const header = 64
	spriteTable := header
	paletteTable := spriteTable + 28*len(sprites)
	literal := paletteTable + 16*len(palettes)
	var data []byte
	out := make([]byte, header)
	copy(out, "ElecbyteSpr\x00")
	out[13] = minor
	out[15] = 2
	var pal, spr []byte
	for _, p := range palettes {
		e := make([]byte, 16)
		binary.LittleEndian.PutUint16(e[0:], uint16(p.group))
		binary.LittleEndian.PutUint16(e[2:], uint16(p.number))
		binary.LittleEndian.PutUint16(e[4:], uint16(len(p.colours)/4))
		binary.LittleEndian.PutUint16(e[6:], uint16(p.link))
		binary.LittleEndian.PutUint32(e[8:], uint32(len(data)))
		binary.LittleEndian.PutUint32(e[12:], uint32(len(p.colours)))
		data = append(data, p.colours...)
		pal = append(pal, e...)
	}
	for _, s := range sprites {
		e := make([]byte, 28)
		binary.LittleEndian.PutUint16(e[0:], uint16(s.group))
		binary.LittleEndian.PutUint16(e[2:], uint16(s.image))
		binary.LittleEndian.PutUint16(e[4:], uint16(s.w))
		binary.LittleEndian.PutUint16(e[6:], uint16(s.h))
		binary.LittleEndian.PutUint16(e[12:], uint16(s.link))
		e[14] = sff.V2FormatRaw
		e[15] = 8
		binary.LittleEndian.PutUint32(e[16:], uint32(len(data)))
		binary.LittleEndian.PutUint32(e[20:], uint32(len(s.data)))
		binary.LittleEndian.PutUint16(e[24:], uint16(s.palette))
		data = append(data, s.data...)
		spr = append(spr, e...)
	}
	binary.LittleEndian.PutUint32(out[36:], uint32(spriteTable))
	binary.LittleEndian.PutUint32(out[40:], uint32(len(sprites)))
	binary.LittleEndian.PutUint32(out[44:], uint32(paletteTable))
	binary.LittleEndian.PutUint32(out[48:], uint32(len(palettes)))
	binary.LittleEndian.PutUint32(out[52:], uint32(literal))
	binary.LittleEndian.PutUint32(out[60:], uint32(literal+len(data)))
	out = append(out, spr...)
	out = append(out, pal...)
	return append(out, data...)
}

// The resolver here works in one pass over memory spans; sff answers the same questions one sprite at a time from
// a file. They must agree on which palette a sprite draws with and which sprites a palette file reaches.
func TestV1Resolver_AgreesWithSffOnPaletteOwnersAndTheSpritesAPaletteFileReaches(t *testing.T) {
	sheets := map[string][]byte{
		"test sheet": v1TestSheet(t),
		"portrait then body": rawV1Sheet([]rawV1{
			{group: 9000, image: 0, data: ownV1(t, 4, 3, 0, 1)},
			{group: 9000, image: 1, data: ownV1(t, 3, 3, 1, 2)},
			{group: 0, image: 0, ps: 1, data: testPCX(t, 2, 2, 2)},
			{group: 0, image: 1, ps: 1, data: testPCX(t, 2, 3, 2)},
			{group: 0, image: 2, link: 3},
			{group: 5, image: 0, data: ownV1(t, 3, 3, 3, 4)},
			{group: 5, image: 1, ps: 1, data: testPCX(t, 2, 2, 1)},
			{group: 5, image: 2, link: 0},
		}),
	}
	for name, data := range sheets {
		sheet, err := readV1Sheet(data)
		if err != nil {
			t.Fatal(err)
		}
		table, err := sff.ParseV1(bytes.NewReader(data))
		if err != nil {
			t.Fatal(err)
		}
		resolver := newV1Resolver(sheet.sprites)
		for i := range sheet.sprites {
			resolver.resolve(i)
		}
		set := resolver.recolouredSet()
		for i := range sheet.sprites {
			if resolver.owner[i] != table.PaletteOwner(i) {
				t.Errorf("%s: sprite %d: owner %d, sff says %d", name, i, resolver.owner[i], table.PaletteOwner(i))
			}
			if set[resolver.owner[i]] != table.RecolouredByPaletteFile(i) {
				t.Errorf("%s: sprite %d: recoloured %v, sff says %v", name, i, set[resolver.owner[i]], table.RecolouredByPaletteFile(i))
			}
		}
	}
}

func TestSerializeSff_V2_ReplacedSpriteOnAChosenPaletteWithNewColoursIsRefused(t *testing.T) {
	sheet := v2TestSheet(t, 1)
	_, img, _ := manyColours(6)
	// sprite (0,0) is on bank (1,1): a palette the player chooses
	mustFail(t, sheet, "(group 0, image 0)", SpriteEdit{Kind: SpriteEditReplace, Group: 0, Image: 0, Width: 7, Height: 1, Colors: SpriteColorsRGBA, Pixels: img})
	// true colour is not drawn with a palette
	trueColour := rgbaImage(2, 1, color.RGBA{10, 20, 30, 100}, red)
	mustSerialize(t, sheet, SpriteEdit{Kind: SpriteEditReplace, Group: 0, Image: 0, Width: 2, Height: 1, Colors: SpriteColorsRGBA, Pixels: trueColour})
}

// An added sprite that draws only with the character's palette must follow the colour a player chooses, even when the
// sprite that ends the table has a palette of its own: it goes after the last sprite a palette file reaches.
func TestSerializeSff_V1_AddedImageOfTheCharactersPaletteIsReachedByAPaletteFile(t *testing.T) {
	sheet := rawV1Sheet([]rawV1{
		{group: 0, image: 0, data: ownV1(t, 4, 3, 0, 1)},
		{group: 5, image: 0, ps: 1, data: testPCX(t, 3, 3, 1)},
		{group: 5, image: 1, ps: 1, data: testPCX(t, 3, 3, 2)},
		{group: 6, image: 0, data: ownV1(t, 3, 3, 4, 4)}, // another palette a palette file reaches: (9000,0) is
		{group: 9000, image: 0, data: ownV1(t, 3, 3, 3, 5)},
		{group: 7, image: 0, data: ownV1(t, 3, 3, 3, 2)},
		{group: 7, image: 1, link: 1},
	})
	before, _ := sheetPictures(t, sheet)
	palette := before[spriteKey{0, 0}].palette
	out := mustSerialize(t, sheet, SpriteEdit{Kind: SpriteEditAdd, Group: 9, Image: 9, Width: 2, Height: 1, Colors: SpriteColorsRGBA, Pixels: rgbaImage(2, 1, palette[3], palette[4])})
	after, _ := sheetPictures(t, out)
	assertOthersUnchanged(t, before, after, spriteKey{9, 9})
	got := after[spriteKey{9, 9}]
	if !got.recoloured || !samePixels(got.pixels, []color.RGBA{palette[3], palette[4]}) {
		t.Errorf("the added sprite shows %v and is recoloured %v", got.pixels, got.recoloured)
	}
	// colours the character does not have: a palette of its own, at the end, not recoloured
	_, img, want := manyColours(6)
	out = mustSerialize(t, sheet, SpriteEdit{Kind: SpriteEditAdd, Group: 9, Image: 9, Width: 7, Height: 1, Colors: SpriteColorsRGBA, Pixels: img})
	after, _ = sheetPictures(t, out)
	if got := after[spriteKey{9, 9}]; got.recoloured || !samePixels(got.pixels, want) {
		t.Errorf("new colours: shows %v recoloured %v", got.pixels, got.recoloured)
	}
}

// An added (9000,0) or (0,0) at the end must not share the palette of the last sprite: a palette file
// repoints the palette of those two sprites, and every sprite that uses that palette would follow.
func TestSerializeSff_V1_AddedActKeyAtTheEndLeavesTheLastPaletteAlone(t *testing.T) {
	for _, key := range []spriteKey{{9000, 0}, {0, 0}} {
		sheet := rawV1Sheet([]rawV1{
			{group: 1, image: 0, data: ownV1(t, 4, 3, 0, 1)},
			{group: 5, image: 0, data: ownV1(t, 3, 3, 1, 1)}, // a block of its own with the same colours
			{group: 5, image: 1, ps: 1, data: testPCX(t, 3, 3, 2)},
		})
		before, _ := sheetPictures(t, sheet)
		palette := before[spriteKey{5, 1}].palette
		out := mustSerialize(t, sheet, SpriteEdit{Kind: SpriteEditAdd, Group: key[0], Image: key[1], Width: 2, Height: 1, Colors: SpriteColorsRGBA, Pixels: rgbaImage(2, 1, palette[2], palette[3])})
		after, _ := sheetPictures(t, out)
		assertOthersUnchanged(t, before, after, key)
		if after[spriteKey{5, 1}].recoloured != before[spriteKey{5, 1}].recoloured {
			t.Errorf("%v: adding it changed whether a palette file recolours the last sprite", key)
		}
	}
}

// A bank linked to a bank that repeats the key of an earlier bank has the colours of that earlier bank.
func TestSerializeSff_V2_ABankLinkedToARepeatedKeyHasTheColoursOfTheFirstKey(t *testing.T) {
	px := []byte{1, 2, 3, 4}
	sheet := rawV2Sheet(1, []rawV2Palette{
		{group: 1, number: 1, colours: v2Colours(1)},
		{group: 1, number: 1, colours: v2Colours(3)}, // same key: Ikemen GO gives it the colours of bank 0
		{group: 5, number: 2, link: 1},
	}, []rawV2Sprite{
		{group: 0, image: 0, w: 2, h: 2, palette: 2, data: px},
	})
	before, _ := sheetPictures(t, sheet)
	onlyInBank1 := v2Colours(3)
	want := color.RGBA{onlyInBank1[4*7], onlyInBank1[4*7+1], onlyInBank1[4*7+2], 255}
	out := mustSerialize(t, sheet, SpriteEdit{Kind: SpriteEditAdd, Group: 6, Image: 0, Width: 1, Height: 1, Colors: SpriteColorsRGBA, Pixels: []byte{want.R, want.G, want.B, 255}})
	after, _ := sheetPictures(t, out)
	assertOthersUnchanged(t, before, after, spriteKey{6, 0})
	if got := after[spriteKey{6, 0}].pixels; !samePixels(got, []color.RGBA{want}) {
		t.Errorf("shows %v, want %v", got, want)
	}
}

// Ikemen GO gives bank 0 no colours when it links to another bank; a file written with a copy of them would draw differently.
func TestSerializeSff_V2_RefusesAFirstBankThatLinksForward(t *testing.T) {
	sheet := rawV2Sheet(1, []rawV2Palette{
		{group: 1, number: 1, link: 1},
		{group: 1, number: 2, colours: v2Colours(2)},
	}, []rawV2Sprite{
		{group: 0, image: 0, w: 2, h: 2, palette: 1, data: []byte{1, 2, 3, 4}},
	})
	mustFail(t, sheet, "first bank", SpriteEdit{Kind: SpriteEditAdd, Group: 6, Image: 0, Width: 1, Height: 1, Colors: SpriteColorsRGBA, Pixels: []byte{1, 2, 3, 255}})
}
