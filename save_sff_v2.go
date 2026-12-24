package character

import (
	"bytes"
	"fmt"
	"image/color"
	"io"
	"math"

	"github.com/openkakutou/sff"
)

// v2Sheet is a v2 sheet as sff writes it.
type v2Sheet struct {
	version  [4]byte
	sprites  []sff.V2WriteSprite
	palettes []sff.V2WritePalette
}

// v2Picture is an edit's image turned into what a v2 sprite stores.
type v2Picture struct {
	pixels       sff.V2SpritePixels
	paletteIndex int
}

// v2NewBankGroup is the group of the banks made for an image: a bank of group 1
// is one the player chooses and a palette file replaces.
const v2NewBankGroup = 2

// v2NewBankColors is the size a bank made for an image is padded to.
const v2NewBankColors = 256

func serializeV2Sheet(original []byte, edits []SpriteEdit) ([]byte, error) {
	sheet, err := readV2Sheet(original)
	if err != nil {
		return nil, err
	}
	for _, e := range edits {
		err = sheet.apply(e)
		if err != nil {
			return nil, err
		}
	}
	err = sheet.check()
	if err != nil {
		return nil, err
	}
	sheet.linkBanksToEarlierBanks()
	return writeSheet(func(w io.Writer) error {
		return sff.SerializeV2(w, sheet.version, sheet.sprites, sheet.palettes)
	})
}

func readV2Sheet(original []byte) (*v2Sheet, error) {
	table, err := sff.ParseV2(bytes.NewReader(original))
	if err != nil {
		return nil, err
	}
	sheet := &v2Sheet{version: table.Header.Version}
	sheet.palettes = make([]sff.V2WritePalette, len(table.Palettes))
	for i, e := range table.Palettes {
		p := sff.V2WritePalette{Group: e.Group, Number: e.Number, ColorCount: e.ColorCount, LinkedIndex: e.LinkedIndex}
		if e.Length > 0 {
			data, err := v2Span(original, e.Offset, e.Length)
			if err != nil {
				return nil, fmt.Errorf("palette (group %d, number %d): %w", e.Group, e.Number, err)
			}
			p.ColorData = data
		}
		sheet.palettes[i] = p
	}
	sheet.sprites = make([]sff.V2WriteSprite, len(table.Sprites))
	for i, e := range table.Sprites {
		s := sff.V2WriteSprite{
			Group: e.Group, Image: e.Image, Width: e.Width, Height: e.Height, AxisX: e.AxisX, AxisY: e.AxisY,
			Format: e.Format, ColorDepth: e.ColorDepth, PaletteIndex: e.PaletteIndex, LinkedIndex: e.LinkedIndex,
		}
		if e.Length > 0 {
			data, err := v2Span(original, e.Offset, e.Length)
			if err != nil {
				return nil, fmt.Errorf("%s: %w", spriteName(e.Group, e.Image), err)
			}
			s.PixelData = data
		}
		sheet.sprites[i] = s
	}
	return sheet, nil
}

func v2Span(original []byte, offset int64, length int) ([]byte, error) {
	end := offset + int64(length)
	if offset < 0 || end > int64(len(original)) {
		return nil, fmt.Errorf("its data runs past the end of the file")
	}
	return original[offset:end:end], nil
}

func (s *v2Sheet) find(group, image int) int {
	for i, sprite := range s.sprites {
		if sprite.Group == group && sprite.Image == image {
			return i
		}
	}
	return -1
}

func (s *v2Sheet) apply(e SpriteEdit) error {
	index := s.find(e.Group, e.Image)
	switch e.Kind {
	case SpriteEditAdd:
		if index >= 0 {
			return fmt.Errorf("%s: it is already in the sheet, use replace", e.name())
		}
		return s.add(e)
	case SpriteEditReplace:
		if index < 0 {
			return fmt.Errorf("%s: it is not in the sheet, use add", e.name())
		}
		return s.replace(index, e)
	default:
		if index < 0 {
			return fmt.Errorf("%s: it is not in the sheet", e.name())
		}
		// Ikemen GO draws the first sprite of a key held twice: the second would show once it is gone
		for s.find(e.Group, e.Image) >= 0 {
			sprites, err := sff.RemoveV2Sprite(s.sprites, e.Group, e.Image)
			if err != nil {
				return err
			}
			s.sprites = sprites
		}
		return nil
	}
}

func (s *v2Sheet) add(e SpriteEdit) error {
	picture, err := s.picture(e, -1)
	if err != nil {
		return err
	}
	sprite := sff.V2WriteSprite{
		Group: e.Group, Image: e.Image, Width: picture.pixels.Width, Height: picture.pixels.Height,
		AxisX: axisOr(e.AxisX, 0), AxisY: axisOr(e.AxisY, 0),
		Format: picture.pixels.Format, ColorDepth: picture.pixels.ColorDepth,
		PaletteIndex: picture.paletteIndex, PixelData: picture.pixels.PixelData,
	}
	sprites, err := sff.AddV2Sprite(s.sprites, s.palettes, sprite)
	if err != nil {
		return err
	}
	s.sprites = sprites
	return nil
}

func (s *v2Sheet) replace(index int, e SpriteEdit) error {
	old := s.sprites[index]
	picture, err := s.picture(e, old.PaletteIndex)
	if err != nil {
		return err
	}
	// A sprite drawn with a bank of group 1 follows the palette the player chooses: its new image must
	// keep to a bank of that group, or it would keep its colours when the others change.
	if old.ColorDepth <= 8 && old.Format != sff.V2FormatPNG24 && old.Format != sff.V2FormatPNG32 && old.PaletteIndex >= 0 && old.PaletteIndex < len(s.palettes) && s.palettes[old.PaletteIndex].Group == 1 &&
		picture.pixels.ColorDepth == 8 && s.palettes[picture.paletteIndex].Group != 1 {
		return fmt.Errorf("%s: it is drawn with a palette the player chooses, so its colours must be colours of that palette", e.name())
	}
	s.detachDependents(index)
	sprites, err := sff.ReplaceV2Sprite(s.sprites, e.Group, e.Image, picture.pixels)
	if err != nil {
		return err
	}
	sprites[index].PaletteIndex = picture.paletteIndex
	sprites[index].AxisX = axisOr(e.AxisX, sprites[index].AxisX)
	sprites[index].AxisY = axisOr(e.AxisY, sprites[index].AxisY)
	s.sprites = sprites
	return nil
}

// detachDependents gives the sprites that link to sprite i what they draw
// now, so that new pixels in i do not change them: the first of them takes
// the pixels i holds and the others link to it; when i is itself a link they
// link to what i links to.
func (s *v2Sheet) detachDependents(i int) {
	sprites := make([]sff.V2WriteSprite, len(s.sprites))
	copy(sprites, s.sprites)
	old := sprites[i]
	isDependent := func(k int) bool {
		return k != i && len(sprites[k].PixelData) == 0 && sprites[k].LinkedIndex == i
	}
	first := -1
	for k := range sprites {
		if isDependent(k) {
			first = k
			break
		}
	}
	if first < 0 {
		return
	}
	target := old.LinkedIndex
	if len(old.PixelData) > 0 {
		heir := sprites[first]
		heir.PixelData, heir.Format, heir.ColorDepth = old.PixelData, old.Format, old.ColorDepth
		heir.Width, heir.Height, heir.LinkedIndex = old.Width, old.Height, 0
		sprites[first] = heir
		target = first
	}
	for k := range sprites {
		if k != first && isDependent(k) {
			sprites[k].LinkedIndex = target
		}
	}
	if len(old.PixelData) == 0 {
		sprites[first].LinkedIndex = target
	}
	s.sprites = sprites
}

// usableBank tells whether Ikemen GO draws a sprite that names bank index with
// that bank's own colours: a bank whose key (group, number) an earlier bank
// has is given the colours of that one (loadPalettes), and a link to a bank
// that is not an earlier one has none.
func (s *v2Sheet) usableBank(index int) bool {
	if index < 0 || index >= len(s.palettes) {
		return false
	}
	bank := s.palettes[index]
	for i := 0; i < index; i++ {
		if s.palettes[i].Group == bank.Group && s.palettes[i].Number == bank.Number {
			return false
		}
	}
	_, ok := s.sourceBank(index)
	return ok
}

// sourceBank is the bank whose colours bank index has, as loadPalettes gives them: its own,
// those of the bank it links to when that is an earlier one, those of the first bank when it
// is not; a bank whose key (group, number) an earlier bank has takes what that bank
// has (the bank it links to when it is a link), whatever it holds itself.
func (s *v2Sheet) sourceBank(index int) (int, bool) {
	if index < 0 || index >= len(s.palettes) {
		return 0, false
	}
	bank := s.palettes[index]
	for k := 0; k < index; k++ {
		first := s.palettes[k]
		if first.Group != bank.Group || first.Number != bank.Number {
			continue
		}
		old := k
		if len(first.ColorData) == 0 {
			old = first.LinkedIndex
		}
		if old >= 0 && old < index {
			return s.sourceBank(old)
		}
		return s.sourceBank(0)
	}
	if len(bank.ColorData) > 0 {
		return index, true
	}
	if bank.LinkedIndex >= 0 && bank.LinkedIndex < index {
		return s.sourceBank(bank.LinkedIndex)
	}
	if index > 0 {
		return s.sourceBank(0)
	}
	return 0, false
}

// v2TargetBank tells whether an image may be put on bank index. A bank of group 1
// other than (1,1) is a palette the player can choose and a palette file replaces:
// the sprites made here stay off it.
func (s *v2Sheet) v2TargetBank(index int) bool {
	bank := s.palettes[index]
	return s.usableBank(index) && (bank.Group != 1 || bank.Number == 1)
}

// bank returns the colours a palette bank gives, as a reader resolves them,
// and how many of them the bank holds.
func (s *v2Sheet) bank(index int) (palette [256]color.RGBA, count int, ok bool) {
	if !s.usableBank(index) {
		return palette, 0, false
	}
	index, _ = s.sourceBank(index)
	data := s.palettes[index].ColorData
	count = min(len(data)/4, 256)
	for i := 0; i < count; i++ {
		palette[i] = rgbaAt(data, i)
	}
	if s.version[1] == 0 {
		for i := range palette {
			palette[i].A = 255
		}
		palette[0].A = 0
	}
	return palette, count, true
}

// picture turns an edit into what a v2 sprite stores. preferred is the bank
// tried first (the one of the sprite a replace edits), -1 for none.
//
// An image with at most 255 colours, and no partial transparency, is stored
// as RLE8 indices in a bank of the sheet that holds all its colours, or in a
// bank added for it. Any other image is stored as 32-bit true colour.
func (s *v2Sheet) picture(e SpriteEdit, preferred int) (v2Picture, error) {
	rgba := e.Pixels
	if e.Colors == SpriteColorsIndexed {
		rgba = expandIndexed(e)
	}
	indices, colours, distinct := firstUseIndices(rgba, e.Width*e.Height)
	if hasPartialAlpha(rgba) || distinct > 255 {
		return s.trueColourPicture(e, rgba, preferred)
	}
	bank, indices := s.bankHolding(colours, indices, preferred)
	if bank < 0 {
		var err error
		bank, err = s.addBank(e, colours)
		if err != nil {
			return v2Picture{}, err
		}
	}
	data, err := sff.EncodeV2Sprite(sff.V2FormatRLE8, &sff.V2Image{Width: e.Width, Height: e.Height, BytesPerPixel: 1, Pixels: indices})
	if err != nil {
		return v2Picture{}, fmt.Errorf("%s: %w", e.name(), err)
	}
	return v2Packed(e, sff.V2FormatRLE8, 8, data, bank)
}

func (s *v2Sheet) trueColourPicture(e SpriteEdit, rgba []byte, preferred int) (v2Picture, error) {
	if s.version[1] == 0 {
		return v2Picture{}, fmt.Errorf("%s: the image needs true colour (partial transparency or more than 255 colours) and a sheet of version 2.00 has none; MUGEN 1.0 reads no PNG sprite", e.name())
	}
	data, err := sff.EncodeV2Sprite(sff.V2FormatPNG32, &sff.V2Image{Width: e.Width, Height: e.Height, BytesPerPixel: 4, Pixels: rgba})
	if err != nil {
		return v2Picture{}, fmt.Errorf("%s: %w", e.name(), err)
	}
	bank := max(preferred, 0)
	return v2Packed(e, sff.V2FormatPNG32, 32, data, bank)
}

func v2Packed(e SpriteEdit, format, depth int, data []byte, bank int) (v2Picture, error) {
	if len(data) > sff.MaxDataLength {
		return v2Picture{}, fmt.Errorf("%s: its pixel data is %d bytes, more than the %d the sff library reads", e.name(), len(data), sff.MaxDataLength)
	}
	pixels := sff.V2SpritePixels{Width: e.Width, Height: e.Height, Format: format, ColorDepth: depth, PixelData: data}
	return v2Picture{pixels: pixels, paletteIndex: bank}, nil
}

// bankHolding looks for a bank of the sheet that has every colour the image
// uses (a transparent pixel needs an entry with alpha 0), preferred first, and
// returns the image's indices in that bank; -1 when no bank does.
func (s *v2Sheet) bankHolding(colours []color.RGBA, indices []byte, preferred int) (int, []byte) {
	var used [256]bool
	for _, index := range indices {
		used[index] = true
	}
	order := make([]int, 0, len(s.palettes)+1)
	if preferred >= 0 && preferred < len(s.palettes) {
		order = append(order, preferred)
	}
	for i := range s.palettes {
		if i != preferred {
			order = append(order, i)
		}
	}
	for _, bankIndex := range order {
		palette, count, ok := s.bank(bankIndex)
		if !ok || !s.v2TargetBank(bankIndex) {
			continue
		}
		var remap [256]byte
		found := true
		for k, c := range colours {
			if !used[k] {
				continue
			}
			at := bankEntry(palette[:count], c)
			if at < 0 {
				found = false
				break
			}
			remap[k] = byte(at)
		}
		if !found {
			continue
		}
		mapped := make([]byte, len(indices))
		for i, index := range indices {
			mapped[i] = remap[index]
		}
		return bankIndex, mapped
	}
	return -1, indices
}

// bankEntry is the first entry of a bank that shows colour c: any entry with
// alpha 0 for a transparent colour, the same opaque RGB otherwise.
func bankEntry(palette []color.RGBA, c color.RGBA) int {
	for i, entry := range palette {
		if c.A == 0 && entry.A == 0 {
			return i
		}
		if c.A != 0 && entry.A == 255 && rgbKey(entry) == rgbKey(c) {
			return i
		}
	}
	return -1
}

// addBank appends a bank holding colours (index 0 transparent) and returns its index.
func (s *v2Sheet) addBank(e SpriteEdit, colours []color.RGBA) (int, error) {
	group := v2NewBankGroup
	number := 0
	for _, p := range s.palettes {
		if p.Group == group {
			number = max(number, p.Number+1)
		}
	}
	if number > math.MaxUint16 {
		return 0, fmt.Errorf("%s: no number left for a new palette bank in group %d", e.name(), group)
	}
	data := make([]byte, v2NewBankColors*4)
	for i := 0; i < v2NewBankColors; i++ {
		c := color.RGBA{A: 255}
		if i < len(colours) {
			c = colours[i]
		}
		data[i*4], data[i*4+1], data[i*4+2], data[i*4+3] = c.R, c.G, c.B, c.A
	}
	bank := sff.V2WritePalette{Group: group, Number: number, ColorCount: v2NewBankColors, ColorData: data}
	palettes, err := sff.AddV2Palette(s.palettes, bank)
	if err != nil {
		return 0, err
	}
	s.palettes = palettes
	return len(palettes) - 1, nil
}

// linkBanksToEarlierBanks gives a bank that links to a bank that is not an earlier
// one the link Ikemen GO draws it with, the first bank (loadPalettes): SerializeV2
// would write it as a copy of the later bank's colours, and every sprite drawn
// with it would change.
func (s *v2Sheet) linkBanksToEarlierBanks() {
	banks := make([]sff.V2WritePalette, len(s.palettes))
	copy(banks, s.palettes)
	for i := 1; i < len(banks); i++ {
		if len(banks[i].ColorData) == 0 && (banks[i].LinkedIndex < 0 || banks[i].LinkedIndex >= i) {
			banks[i].LinkedIndex = 0
		}
	}
	s.palettes = banks
}

// hasBank tells whether a sprite can name bank index: a sheet without banks
// takes index 0, as a sheet of true colour sprites only does.
func (s *v2Sheet) hasBank(index int) bool {
	if len(s.palettes) == 0 {
		return index == 0
	}
	return index >= 0 && index < len(s.palettes)
}

// check refuses a sheet sff would refuse, naming the sprite or the bank.
func (s *v2Sheet) check() error {
	size := 64 + 28*len(s.sprites) + 16*len(s.palettes)
	for i, sprite := range s.sprites {
		size += len(sprite.PixelData)
		k := i
		for steps := 0; len(s.sprites[k].PixelData) == 0; steps++ {
			link := s.sprites[k].LinkedIndex
			if steps > len(s.sprites) || link < 0 || link >= len(s.sprites) || link == k {
				return fmt.Errorf("%s: it has no pixels of its own and its link reaches none", spriteName(sprite.Group, sprite.Image))
			}
			k = link
		}
		if !s.hasBank(sprite.PaletteIndex) {
			return fmt.Errorf("%s: it uses palette bank %d and the sheet has %d", spriteName(sprite.Group, sprite.Image), sprite.PaletteIndex, len(s.palettes))
		}
	}
	for i, bank := range s.palettes {
		size += len(bank.ColorData)
		if i == 0 && len(bank.ColorData) == 0 {
			// Ikemen GO gives it no colours, and a file that links it forward is written with the colours of that bank
			return fmt.Errorf("palette (group %d, number %d): the first bank has no colours of its own, which this save cannot keep", bank.Group, bank.Number)
		}
		if len(bank.ColorData) == 0 && (bank.LinkedIndex < 0 || bank.LinkedIndex >= len(s.palettes) || bank.LinkedIndex == i) {
			return fmt.Errorf("palette (group %d, number %d): it has no colours of its own and its link reaches none", bank.Group, bank.Number)
		}
	}
	return checkSheetSize(size)
}
