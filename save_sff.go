package character

import (
	"bytes"
	"errors"
	"fmt"
	"image/color"
	"io"
	"math"

	"github.com/openkakutou/sff"
)

// SpriteEdit kinds, as character-editor names them.
const (
	SpriteEditAdd     = "add"
	SpriteEditReplace = "replace"
	SpriteEditDelete  = "delete"
)

// Pixel layouts an add or replace edit can carry.
const (
	// SpriteColorsRGBA is Width*Height*4 bytes of straight (not premultiplied)
	// alpha RGBA, row by row, as a browser canvas gives them.
	SpriteColorsRGBA = "rgba"
	// SpriteColorsIndexed is Width*Height palette indices and a Palette of
	// 4-byte RGBA entries (1 to 256 of them) they point into, as a PNG-8 gives.
	SpriteColorsIndexed = "indexed"
)

// SpriteEdit is one pending change to a sprite sheet, named by the sprite's
// (Group, Image) key. See SerializeSff.
type SpriteEdit struct {
	// Kind is SpriteEditAdd, SpriteEditReplace or SpriteEditDelete.
	Kind  string
	Group int
	Image int
	// Width and Height are the image size in pixels (add and replace).
	Width  int
	Height int
	// AxisX and AxisY place the sprite's axis. Nil keeps the axis of the
	// sprite a replace edits, and is 0 for an added sprite.
	AxisX *int
	AxisY *int
	// Colors is SpriteColorsRGBA or SpriteColorsIndexed (add and replace).
	Colors string
	// Pixels holds the image, laid out as Colors says.
	Pixels []byte
	// Palette is the image's palette, for SpriteColorsIndexed only.
	Palette []byte
}

// sffSizeLimit is the largest sheet the format can hold: every offset in a
// v1 or v2 file is 32 bits wide. A variable so a test can lower it.
var sffSizeLimit = math.MaxUint32

// sffMaxEntries is the sprite count a v1 sheet can link: a link is 16 bits wide.
const sffMaxEntries = 1<<16 - 1

// SerializeSff applies edits, in order, to the .sff sheet original (v1 or v2,
// found from its header) and returns the new sheet. With no edit it returns
// original itself.
//
// An add appends a sprite at the end of the sheet and fails when the key is
// already there; a replace gives the sprite at the key a new picture, keeps its
// place and, when the edit has no axis, its axis; a delete removes the
// sprite. Replace and delete fail when no sprite has the key. A delete then an
// add of the same key, or an add then a replace, is valid: edits are applied
// one after the other.
//
// A sprite no edit names shows the same picture, axis and palette in the new
// sheet: one that linked to, copied or shared the palette of a replaced or deleted
// sprite is given what it showed (see decision 040). The new sheet is not the old one
// with a patch: it is written again by the sff library, so the bytes of a
// sprite an edit left alone are the same, the layout around them is not.
//
// A sheet the format cannot hold, or an image it cannot take, is refused with
// an error that names the sprite as "sprite (group g, image i)".
func SerializeSff(original []byte, edits []SpriteEdit) ([]byte, error) {
	if len(edits) == 0 {
		return original, nil
	}
	for _, e := range edits {
		err := checkSpriteEdit(e)
		if err != nil {
			return nil, err
		}
	}
	if len(original) == 0 {
		original = EmptySff(2)
	}
	if len(original) < 16 {
		return nil, errors.New("sff: the sheet is shorter than its header")
	}
	if original[15] == 2 {
		return serializeV2Sheet(original, edits)
	}
	return serializeV1Sheet(original, edits)
}

// EmptySff is a sheet of no sprite: version 1 (version 1) or version 2.01 (version 2), nil for another
// version. It is what a creator that starts a sheet gives SerializeSff for a version 1 sheet; empty bytes
// start a version 2 sheet. The first sprite added gives the sheet its palette or its true colour.
func EmptySff(version int) []byte {
	var buf bytes.Buffer
	switch version {
	case 1:
		if err := sff.SerializeV1(&buf, [4]byte{0, 0, 0, 1}, false, nil); err != nil {
			return nil
		}
	case 2:
		if err := sff.SerializeV2(&buf, [4]byte{0, 1, 0, 2}, nil, nil); err != nil {
			return nil
		}
	default:
		return nil
	}
	return buf.Bytes()
}

func spriteName(group, image int) string {
	return fmt.Sprintf("sprite (group %d, image %d)", group, image)
}

func (e SpriteEdit) name() string {
	return spriteName(e.Group, e.Image)
}

// checkSpriteEdit refuses what no sheet of either version can take.
func checkSpriteEdit(e SpriteEdit) error {
	if e.Group < 0 || e.Group > math.MaxUint16 || e.Image < 0 || e.Image > math.MaxUint16 {
		return fmt.Errorf("%s: group and image must be between 0 and %d", e.name(), math.MaxUint16)
	}
	switch e.Kind {
	case SpriteEditDelete:
		return nil
	case SpriteEditAdd, SpriteEditReplace:
	default:
		return fmt.Errorf("%s: unknown edit kind %q (want add, replace or delete)", e.name(), e.Kind)
	}
	if e.Width < 1 || e.Height < 1 || e.Width > math.MaxUint16 || e.Height > math.MaxUint16 {
		return fmt.Errorf("%s: size %dx%d is outside 1 to %d on each side", e.name(), e.Width, e.Height, math.MaxUint16)
	}
	limit := sff.SpritePixelDimensionLimit
	if e.Width*e.Height > limit*limit {
		return fmt.Errorf("%s: size %dx%d is more than the %d pixels the sff library reads", e.name(), e.Width, e.Height, limit*limit)
	}
	err := checkAxis(e.name(), e.AxisX)
	if err != nil {
		return err
	}
	err = checkAxis(e.name(), e.AxisY)
	if err != nil {
		return err
	}
	pixels := e.Width * e.Height
	switch e.Colors {
	case SpriteColorsRGBA:
		if len(e.Pixels) != pixels*4 {
			return fmt.Errorf("%s: %dx%d rgba needs %d bytes of pixels, got %d", e.name(), e.Width, e.Height, pixels*4, len(e.Pixels))
		}
	case SpriteColorsIndexed:
		return checkIndexedEdit(e)
	default:
		return fmt.Errorf("%s: unknown colors %q (want rgba or indexed)", e.name(), e.Colors)
	}
	return nil
}

func checkAxis(name string, axis *int) error {
	if axis == nil {
		return nil
	}
	if *axis < math.MinInt16 || *axis > math.MaxInt16 {
		return fmt.Errorf("%s: axis %d does not fit 16 bits", name, *axis)
	}
	return nil
}

func checkIndexedEdit(e SpriteEdit) error {
	pixels := e.Width * e.Height
	if len(e.Pixels) != pixels {
		return fmt.Errorf("%s: %dx%d indexed needs %d bytes of indices, got %d", e.name(), e.Width, e.Height, pixels, len(e.Pixels))
	}
	if len(e.Palette) == 0 || len(e.Palette)%4 != 0 || len(e.Palette) > 1024 {
		return fmt.Errorf("%s: the palette must be 1 to 256 colours of 4 bytes, got %d bytes", e.name(), len(e.Palette))
	}
	colours := len(e.Palette) / 4
	for _, index := range e.Pixels {
		if int(index) >= colours {
			return fmt.Errorf("%s: a pixel uses index %d but the palette has %d colours", e.name(), index, colours)
		}
	}
	return nil
}

// sameBytes tells whether two slices hold the same bytes, without reading them
// when they are the same slice.
func sameBytes(a, b []byte) bool {
	if len(a) != len(b) {
		return false
	}
	if len(a) == 0 {
		return true
	}
	if &a[0] == &b[0] {
		return true
	}
	return bytes.Equal(a, b)
}

// countWriter counts what a serializer writes, to size the output first.
type countWriter struct{ n int }

func (c *countWriter) Write(p []byte) (int, error) {
	c.n += len(p)
	return len(p), nil
}

// sliceWriter writes into a buffer allocated at its final size.
type sliceWriter struct{ buf []byte }

func (s *sliceWriter) Write(p []byte) (int, error) {
	s.buf = append(s.buf, p...)
	return len(p), nil
}

// writeSheet runs a serializer twice: once into a counter, then into a buffer
// of exactly the size counted, so a large sheet is never copied by a growing
// buffer. A sheet over the limit is refused after the first pass.
func writeSheet(serialize func(w io.Writer) error) ([]byte, error) {
	var counter countWriter
	err := serialize(&counter)
	if err != nil {
		return nil, err
	}
	err = checkSheetSize(counter.n)
	if err != nil {
		return nil, err
	}
	out := sliceWriter{buf: make([]byte, 0, counter.n)}
	err = serialize(&out)
	if err != nil {
		return nil, err
	}
	return out.buf, nil
}

func checkSheetSize(size int) error {
	if size > sffSizeLimit {
		return fmt.Errorf("sff: the sheet would be %d bytes, too large for the %d bytes a .sff file can address", size, sffSizeLimit)
	}
	return nil
}

// rgbKey packs a colour's three channels, alpha left out.
func rgbKey(c color.RGBA) uint32 {
	return uint32(c.R)<<16 | uint32(c.G)<<8 | uint32(c.B)
}

// rgbaAt reads pixel i of straight-alpha RGBA bytes.
func rgbaAt(pixels []byte, i int) color.RGBA {
	return color.RGBA{R: pixels[i*4], G: pixels[i*4+1], B: pixels[i*4+2], A: pixels[i*4+3]}
}

// indexedColours reads an indexed edit's palette as colours.
func indexedColours(palette []byte) []color.RGBA {
	colours := make([]color.RGBA, len(palette)/4)
	for i := range colours {
		colours[i] = rgbaAt(palette, i)
	}
	return colours
}

// firstUseIndices gives RGBA pixels a palette: index 0 is transparent (alpha
// under 128) and the opaque colours follow in order of first use, alpha
// dropped. distinct counts the opaque colours; past 255 the indices and the
// colours are cut short and only distinct is of use.
func firstUseIndices(pixels []byte, count int) (indices []byte, colours []color.RGBA, distinct int) {
	indices = make([]byte, count)
	colours = []color.RGBA{{}}
	seen := map[uint32]int{}
	for i := 0; i < count; i++ {
		c := rgbaAt(pixels, i)
		if c.A < 128 {
			continue
		}
		key := rgbKey(c)
		index, known := seen[key]
		if !known {
			distinct++
			index = distinct
			seen[key] = index
			if index < 256 {
				colours = append(colours, color.RGBA{R: c.R, G: c.G, B: c.B, A: 255})
			}
		}
		if index < 256 {
			indices[i] = byte(index)
		}
	}
	return indices, colours, distinct
}

// hasPartialAlpha tells whether a pixel is neither opaque nor fully transparent.
func hasPartialAlpha(pixels []byte) bool {
	for i := 3; i < len(pixels); i += 4 {
		if pixels[i] != 0 && pixels[i] != 255 {
			return true
		}
	}
	return false
}

// expandIndexed turns an indexed edit into RGBA bytes.
func expandIndexed(e SpriteEdit) []byte {
	rgba := make([]byte, 0, len(e.Pixels)*4)
	for _, index := range e.Pixels {
		rgba = append(rgba, e.Palette[int(index)*4:int(index)*4+4]...)
	}
	return rgba
}
