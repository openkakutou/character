package character

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"image/color"
	"io"

	"github.com/openkakutou/sff"
)

// A v1 sheet is read and written here, not through the sff write slices:
// Ikemen GO reads a zero-length sprite through the link the file stores, a sprite
// with bytes of its own from those bytes whatever its link says, and the
// palette block of a sprite from a 0x0C marker it looks for backwards from the
// end of the sprite (image.go: loadSff, Sprite.read). The sff library's
// serializers apply other rules and would rewrite what they do not follow.
// See decision 040.

// v1Entry is one sprite as the file holds it.
type v1Entry struct {
	group, image, axisX, axisY int
	// link is the stored link: a zero-length sprite draws the sprite at that index
	link int
	// shared is the palette flag of the subheader
	shared bool
	// data is the declared span: the PCX, then for a sprite that owns its palette a 0x0C and 768 bytes
	data []byte
}

type v1Sheet struct {
	version       [4]byte
	sharedPalette bool
	sprites       []v1Entry
}

// v1View is what Ikemen GO has for a sprite: the PCX stream it decodes (cut at
// the palette marker) and the 768-byte palette it draws with.
type v1View struct {
	stream, pal []byte
	ok          bool
}

// sameAs tells whether two views draw the same picture with the same palette
// bytes: the same size, the same pixels as Ikemen GO decodes them (a stream cut
// before or after the marker byte draws the same).
func (v v1View) sameAs(other v1View) bool {
	if !v.ok || !other.ok || !sameBytes(v.pal, other.pal) {
		return false
	}
	if sameBytes(v.stream, other.stream) {
		return true
	}
	w, h, pixels := v1Decode(v.stream)
	otherW, otherH, otherPixels := v1Decode(other.stream)
	return w == otherW && h == otherH && bytes.Equal(pixels, otherPixels)
}

// v1Decode reads a PCX stream the way Ikemen GO's readPcxHeader and
// RlePcxDecode do: the size from the header, rows of the stored line length.
func v1Decode(stream []byte) (width, height int, pixels []byte) {
	if len(stream) <= v1PCXHeader {
		return 0, 0, nil
	}
	width = (int(binary.LittleEndian.Uint16(stream[8:])) - int(binary.LittleEndian.Uint16(stream[4:])) + 1) & 0xffff
	height = (int(binary.LittleEndian.Uint16(stream[10:])) - int(binary.LittleEndian.Uint16(stream[6:])) + 1) & 0xffff
	line := int(binary.LittleEndian.Uint16(stream[66:]))
	rle := stream[v1PCXHeader:]
	if stream[2] != 1 || line <= 0 {
		return width, height, rle
	}
	pixels = make([]byte, width*height)
	i, j, k := 0, 0, 0
	for j < len(pixels) {
		n, value := 1, rle[i]
		if i < len(rle)-1 {
			i++
		}
		if value >= 0xc0 {
			n = int(value & 0x3f)
			value = rle[i]
			if i < len(rle)-1 {
				i++
			}
		}
		if n == 0 && i >= len(rle)-1 {
			break
		}
		for ; n > 0; n-- {
			if k < width && j < len(pixels) {
				pixels[j] = value
				j++
			}
			k++
			if k == line {
				k = 0
				n = 1
			}
		}
	}
	return width, height, pixels
}

const (
	v1HeaderSize    = 512
	v1SubheaderSize = 32
	v1PCXHeader     = 128
	v1PaletteMarker = 0x0C
)

func serializeV1Sheet(original []byte, edits []SpriteEdit) ([]byte, error) {
	sheet, err := readV1Sheet(original)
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
	return writeSheet(sheet.write)
}

func readV1Sheet(original []byte) (*v1Sheet, error) {
	table, err := sff.ParseV1(bytes.NewReader(original))
	if err != nil {
		return nil, err
	}
	sheet := &v1Sheet{version: table.Header.Version, sharedPalette: table.Header.SharedPalette}
	sheet.sprites = make([]v1Entry, len(table.Sprites))
	for i, e := range table.Sprites {
		entry := v1Entry{group: e.Group, image: e.Image, axisX: e.AxisX, axisY: e.AxisY, link: e.LinkedIndex, shared: e.SharedPalette}
		if e.Length > 0 {
			span, err := v1Span(original, e)
			if err != nil {
				return nil, err
			}
			entry.data = span
		}
		sheet.sprites[i] = entry
	}
	return sheet, nil
}

// v1Span returns the bytes of a sprite as Ikemen GO takes them: they end where
// the next subheader starts when that is past the sprite's own start, and at its
// declared length otherwise (the last sprite). The span of a sprite that
// shares its palette can overstate what is left of the file by one palette
// block (the last sprite of real sheets): it is cut there.
func v1Span(original []byte, e sff.V1SpriteEntry) ([]byte, error) {
	start := e.Offset
	end := start + int64(e.Length)
	if e.Next > start {
		end = e.Next
	}
	if end > int64(len(original)) && e.SharedPalette && e.Length > sff.V1PaletteBlockSize {
		end -= sff.V1PaletteBlockSize
	}
	if start < 0 || end > int64(len(original)) {
		return nil, fmt.Errorf("%s: its data runs past the end of the file", spriteName(e.Group, e.Image))
	}
	return original[start:end:end], nil
}

func (s *v1Sheet) find(group, image int) int {
	for i, sprite := range s.sprites {
		if sprite.group == group && sprite.image == image {
			return i
		}
	}
	return -1
}

func (s *v1Sheet) apply(e SpriteEdit) error {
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
		return s.remove(e.Group, e.Image)
	}
}

func axisOr(axis *int, fallback int) int {
	if axis == nil {
		return fallback
	}
	return *axis
}

// v1Resolver resolves sprites the way Ikemen GO's loadSff does. What a sprite
// draws depends on the sprites before it only, so one pass in table order
// reuses what the earlier ones resolved to; after a sprite is changed, resolve
// is called for it again before it is for a later one.
type v1Resolver struct {
	sprites []v1Entry
	views   []v1View
	// before[k] is the last sprite with bytes before k, -1 when there is none
	before []int
	// owner[k] is the sprite whose palette block sprite k draws with (the
	// rule of sff's PaletteOwner, kept here as one pass: asking sff for each sprite
	// walks the chain of the sprites that share, quadratic on a sheet whose sprites
	// all share one palette), -1 when none
	owner []int
}

func newV1Resolver(sprites []v1Entry) *v1Resolver {
	return &v1Resolver{sprites: sprites, views: make([]v1View, len(sprites)), before: make([]int, len(sprites)), owner: make([]int, len(sprites))}
}

// recolouredSet is the palettes a palette file (.act) replaces: the one of the
// first sprite with bytes and those of the first sprites (0,0) and (9000,0), as
// sff's RecolouredByPaletteFile and Ikemen GO's RemapPal have it. Palette number 0
// is reached only when the .def has no pal1 (system.go resets the remaps to
// 1,1 -> 1,palno, and PalTable[1,1] is the first .act once pal1 is loaded, never 0), which
// a sheet cannot tell: it is taken as reached, so that a save never gives a sprite on
// it colours that a player's choice would change. Measured with the real program in
// decision 040.
func (r *v1Resolver) recolouredSet() map[int]bool {
	set := map[int]bool{}
	first := -1
	keys := map[[2]int]bool{{0, 0}: true, {9000, 0}: true}
	for i, e := range r.sprites {
		if first < 0 && len(e.data) > 0 {
			first = i
			set[r.owner[i]] = true
		}
		if key := [2]int{e.group, e.image}; keys[key] {
			delete(keys, key)
			set[r.owner[i]] = true
		}
	}
	delete(set, -1)
	return set
}

// firstWithBytes is the first sprite that has bytes, -1 when none.
func (r *v1Resolver) firstWithBytes() int {
	for i, e := range r.sprites {
		if len(e.data) > 0 {
			return i
		}
	}
	return -1
}

// recolouredAsBefore tells whether sprite k is reached by a palette file as it
// was before the edit. A sprite whose palette becomes the first one only because
// the sprite that had that place was deleted is reached now whatever is done.
func (r *v1Resolver) recolouredAsBefore(k int, set map[int]bool, was bool) bool {
	now := set[r.owner[k]]
	if now == was {
		return true
	}
	return now && !was && r.owner[k] == r.firstWithBytes()
}

// v1Snapshot is what Ikemen GO has for each sprite: its picture, and whether a
// palette file reaches its palette.
type v1Snapshot struct {
	views      []v1View
	recoloured []bool
}

func newV1Snapshot(sprites []v1Entry) v1Snapshot {
	resolver := newV1Resolver(sprites)
	for i := range sprites {
		resolver.resolve(i)
	}
	set := resolver.recolouredSet()
	recoloured := make([]bool, len(sprites))
	for i := range recoloured {
		recoloured[i] = set[resolver.owner[i]]
	}
	return v1Snapshot{views: resolver.views, recoloured: recoloured}
}

// resolve returns what sprite k draws, every sprite before it being resolved.
func (r *v1Resolver) resolve(k int) v1View {
	r.before[k] = -1
	if k > 0 {
		r.before[k] = r.before[k-1]
		if len(r.sprites[k-1].data) > 0 {
			r.before[k] = k - 1
		}
	}
	r.views[k] = r.view(k)
	r.owner[k] = r.paletteOwner(k)
	return r.views[k]
}

// paletteOwner is the sprite whose palette block sprite k draws with.
func (r *v1Resolver) paletteOwner(k int) int {
	e := r.sprites[k]
	if len(e.data) == 0 {
		if e.link >= 0 && e.link < k {
			return r.owner[e.link]
		}
		return -1
	}
	if e.shared && r.before[k] >= 0 {
		return r.owner[r.before[k]]
	}
	return k
}

func (r *v1Resolver) view(k int) v1View {
	e := r.sprites[k]
	d := e.data
	if len(d) == 0 {
		// shareCopy of the sprite the link names, when it is an earlier one
		if e.link >= 0 && e.link < k {
			return r.views[e.link]
		}
		return v1View{}
	}
	if len(d) < v1PCXHeader {
		return v1View{}
	}
	prev := r.before[k]
	first := prev < 0 || e.group == 0 && e.image == 0
	paletteSame := e.shared && prev >= 0
	switch {
	case paletteSame:
		return v1View{stream: d, pal: r.views[prev].pal, ok: r.views[prev].ok}
	case first:
		// the palette is the last 768 bytes of the span, no marker
		if len(d) < v1PCXHeader+sff.V1PaletteBlockSize {
			return v1View{}
		}
		cut := len(d) - sff.V1PaletteBlockSize
		return v1View{stream: d[:cut], pal: d[cut:], ok: true}
	}
	pos := -1
	for at := len(d) - sff.V1PaletteBlockSize - 1; at >= v1PCXHeader; at-- {
		if d[at] == v1PaletteMarker {
			pos = at
			break
		}
	}
	if pos < 0 {
		pos = len(d) - sff.V1PaletteBlockSize - 1
	}
	if pos < 0 {
		return v1View{}
	}
	return v1View{stream: d[:pos], pal: d[pos+1 : pos+1+sff.V1PaletteBlockSize], ok: true}
}

func v1Views(sprites []v1Entry) []v1View {
	resolver := newV1Resolver(sprites)
	for i := range sprites {
		resolver.resolve(i)
	}
	return resolver.views
}

// ownBlock is the span of a sprite that owns its palette.
func ownBlock(stream, palette []byte) []byte {
	data := make([]byte, 0, len(stream)+1+len(palette))
	data = append(data, stream...)
	data = append(data, v1PaletteMarker)
	return append(data, palette...)
}

// v1ActKey tells whether a key is one whose palette a palette file replaces
// whatever the sheet says (Ikemen GO's RemapPal: the palettes of sprites (0,0)
// and (9000,0)).
func v1ActKey(group, image int) bool {
	return image == 0 && (group == 0 || group == 9000)
}

func (s *v1Sheet) add(e SpriteEdit) error {
	if len(s.sprites) >= sffMaxEntries {
		return fmt.Errorf("%s: a v1 sheet holds at most %d sprites", e.name(), sffMaxEntries)
	}
	snapshot := newV1Snapshot(s.sprites)
	// a sprite shares the palette of the sprite with bytes before it; sprites (0,0) and
	// (9000,0) are drawn with the palette a palette file gives whatever they hold, so
	// they must take the palette of the character, which is the first one
	last, first := -1, -1
	for i := range s.sprites {
		if len(s.sprites[i].data) > 0 {
			if first < 0 {
				first = i
			}
			last = i
		}
	}
	var target []byte
	wantRecoloured := false
	// where the sprite goes: at the end, or after the last sprite a palette file reaches when the
	// sprite at the end is not one and the image is drawn with that palette: a sprite shares the
	// palette of the sprite with bytes before it, so that is the only way it can follow the
	// colour a player chooses
	position := len(s.sprites)
	switch {
	case v1ActKey(e.Group, e.Image):
		if first >= 0 {
			target = snapshot.views[first].pal
		}
		wantRecoloured = true
	case last >= 0:
		target = snapshot.views[last].pal
		wantRecoloured = snapshot.recoloured[last]
		if !wantRecoloured {
			tried := map[*byte]bool{}
			for i := last - 1; i >= 0; i-- {
				if len(s.sprites[i].data) > 0 && snapshot.recoloured[i] {
					if v1Fits(e, snapshot.views[i].pal, tried) {
						target, wantRecoloured, position = snapshot.views[i].pal, true, i+1
						break
					}
				}
			}
		}
	}
	pcx, own, err := v1Image(e, target)
	if err != nil {
		return err
	}
	if own != nil && target != nil && v1ActKey(e.Group, e.Image) {
		return fmt.Errorf("%s: a palette file replaces the palette of this sprite, so its colours must be colours of the character's palette", e.name())
	}
	entry := v1Entry{group: e.Group, image: e.Image, axisX: axisOr(e.AxisX, 0), axisY: axisOr(e.AxisY, 0)}
	sprites := make([]v1Entry, 0, len(s.sprites)+1)
	sprites = append(sprites, s.sprites[:position]...)
	sprites = append(sprites, entry)
	sprites = append(sprites, s.sprites[position:]...)
	for i := range sprites {
		if i != position && sprites[i].link >= position {
			sprites[i].link++
		}
	}
	oldOf := make([]int, len(sprites))
	for i := range oldOf {
		oldOf[i] = i
		if i > position {
			oldOf[i] = i - 1
		}
	}
	oldOf[position] = -1
	if own != nil {
		sprites[position].data = ownBlock(pcx, own)
	} else if !fitV1Sprite(sprites, position, pcx, target, wantRecoloured) {
		return fmt.Errorf("%s: it cannot be drawn with the palette of the character", e.name())
	}
	err = keepV1Pictures(sprites, snapshot, oldOf)
	if err != nil {
		return err
	}
	s.sprites = sprites
	return nil
}

// v1Fits tells whether an image is drawn with the colours of a palette block; a block
// already tried (tried, by its first byte) is not looked at again.
func v1Fits(e SpriteEdit, palette []byte, tried map[*byte]bool) bool {
	if len(palette) != sff.V1PaletteBlockSize || tried[&palette[0]] {
		return false
	}
	tried[&palette[0]] = true
	rgba := e.Pixels
	if e.Colors == SpriteColorsIndexed {
		rgba = expandIndexed(e)
	}
	_, ok := v1IndicesOn(rgba, palette)
	return ok
}

// fitV1Sprite gives sprite j the stream, and the palette bytes and the
// recolouring it must have: shared with the sprite before it when that draws
// the same, a block of its own otherwise. It reports whether one of the two does.
func fitV1Sprite(sprites []v1Entry, j int, stream, pal []byte, wantRecoloured bool) bool {
	resolver := newV1Resolver(sprites)
	for i := range sprites {
		resolver.resolve(i)
	}
	original := sprites[j]
	shared := original
	shared.link, shared.shared, shared.data = 0, true, stream
	own := original
	own.link, own.shared, own.data = 0, false, ownBlock(stream, pal)
	candidates := []v1Entry{shared, own}
	if v1ActKey(original.group, original.image) {
		// a palette file repoints the palette of these two sprites: sharing it would
		// repoint the palette of the sprites that share it as well
		candidates = []v1Entry{own}
	}
	for _, c := range candidates {
		sprites[j] = c
		view := resolver.resolve(j)
		for i := j + 1; i < len(sprites); i++ {
			resolver.resolve(i)
		}
		if view.ok && sameBytes(view.pal, pal) && resolver.recolouredSet()[resolver.owner[j]] == wantRecoloured {
			return true
		}
	}
	sprites[j] = original
	return false
}

func (s *v1Sheet) replace(index int, e SpriteEdit) error {
	before := newV1Snapshot(s.sprites)
	pcx, own, err := v1Image(e, before.views[index].pal)
	if err != nil {
		return err
	}
	if own != nil {
		if v1ActKey(e.Group, e.Image) || before.recoloured[index] {
			return fmt.Errorf("%s: a palette file replaces the palette this sprite is drawn with, so its colours must be colours of that palette", e.name())
		}
		// A new palette would be the one the sprites after it share: they would lose what they
		// had. The sprite takes the end of the table, where no sprite follows it.
		return s.moveToEnd(e, s.sprites[index])
	}
	sprites := make([]v1Entry, len(s.sprites))
	copy(sprites, s.sprites)
	entry := sprites[index]
	entry.link = 0
	entry.axisX = axisOr(e.AxisX, entry.axisX)
	entry.axisY = axisOr(e.AxisY, entry.axisY)
	sprites[index] = entry
	if !fitV1Sprite(sprites, index, pcx, before.views[index].pal, before.recoloured[index]) {
		return fmt.Errorf("%s: it cannot keep the palette it is drawn with", e.name())
	}
	oldOf := make([]int, len(sprites))
	for i := range oldOf {
		oldOf[i] = i
	}
	oldOf[index] = -1
	err = keepV1Pictures(sprites, before, oldOf)
	if err != nil {
		return err
	}
	s.sprites = sprites
	return nil
}

// moveToEnd replaces a sprite by a new one at the end of the table, with the
// axis the old one had unless the edit has one.
func (s *v1Sheet) moveToEnd(e SpriteEdit, old v1Entry) error {
	err := s.remove(old.group, old.image)
	if err != nil {
		return err
	}
	moved := e
	moved.AxisX = intPointer(axisOr(e.AxisX, old.axisX))
	moved.AxisY = intPointer(axisOr(e.AxisY, old.axisY))
	return s.add(moved)
}

func intPointer(n int) *int { return &n }

// remove deletes every sprite with the key (Ikemen GO keeps the first of a
// key held twice, so a second one would show once the first is gone).
func (s *v1Sheet) remove(group, image int) error {
	before := newV1Snapshot(s.sprites)
	newIndex := make([]int, len(s.sprites))
	var sprites []v1Entry
	var oldOf []int
	for i, e := range s.sprites {
		if e.group == group && e.image == image {
			newIndex[i] = -1
			continue
		}
		newIndex[i] = len(sprites)
		sprites = append(sprites, e)
		oldOf = append(oldOf, i)
	}
	for i := range sprites {
		link := sprites[i].link
		if link >= 0 && link < len(newIndex) {
			if newIndex[link] >= 0 {
				sprites[i].link = newIndex[link]
			} else {
				sprites[i].link = len(s.sprites)
			}
		}
	}
	err := keepV1Pictures(sprites, before, oldOf)
	if err != nil {
		return err
	}
	s.sprites = sprites
	return nil
}

// keepV1Pictures walks the sprites, in table order, and gives each one an edit
// did not name that no longer resolves to what it did, or whose palette a
// palette file no longer reaches as it did, its picture again: shared with the
// sprite before it, a link to it, a block of its own, or a copy (v1RepairCandidates).
// oldOf maps each sprite to its place in before, -1 for the one the edit made.
// A sprite that cannot be kept is an error that names it.
func keepV1Pictures(sprites []v1Entry, before v1Snapshot, oldOf []int) error {
	resolver := newV1Resolver(sprites)
	for j := range sprites {
		resolver.resolve(j)
	}
	set := resolver.recolouredSet()
	for j := range sprites {
		got := resolver.resolve(j)
		if oldOf[j] < 0 {
			continue
		}
		want := before.views[oldOf[j]]
		if !want.ok || got.sameAs(want) && resolver.recolouredAsBefore(j, set, before.recoloured[oldOf[j]]) {
			continue
		}
		err := repairV1Sprite(sprites, resolver, j, want, before.recoloured[oldOf[j]])
		if err != nil {
			return err
		}
		set = resolver.recolouredSet()
	}
	// a repair can move the palette of a sprite visited before it
	finalResolver := newV1Resolver(sprites)
	for j := range sprites {
		finalResolver.resolve(j)
	}
	finalSet := finalResolver.recolouredSet()
	for j := range sprites {
		if oldOf[j] < 0 {
			continue
		}
		want := before.views[oldOf[j]]
		if !want.ok {
			continue
		}
		if !finalResolver.views[j].sameAs(want) || !finalResolver.recolouredAsBefore(j, finalSet, before.recoloured[oldOf[j]]) {
			return fmt.Errorf("%s: it cannot keep its picture after the edit", spriteName(sprites[j].group, sprites[j].image))
		}
	}
	return nil
}

func repairV1Sprite(sprites []v1Entry, resolver *v1Resolver, j int, want v1View, wantRecoloured bool) error {
	original := sprites[j]
	var candidates []v1Entry
	if len(original.data) == 0 && j > 0 {
		linked := original
		linked.link = j - 1
		candidates = append(candidates, linked)
	}
	// shared first: the same palette as the sprite before it keeps what a palette file does to it
	shared := original
	shared.link, shared.shared, shared.data = 0, true, want.stream
	own := original
	own.link, own.shared, own.data = 0, false, ownBlock(want.stream, want.pal)
	candidates = append(candidates, shared, own)
	for _, c := range candidates {
		sprites[j] = c
		// the sprites after j are resolved again when the walk reaches them; the check at its end
		// catches a palette that a later sprite took from this one
		view := resolver.resolve(j)
		if view.sameAs(want) && resolver.recolouredAsBefore(j, resolver.recolouredSet(), wantRecoloured) {
			return nil
		}
	}
	sprites[j] = original
	resolver.resolve(j)
	return fmt.Errorf("%s: it cannot keep its picture after the edit", spriteName(original.group, original.image))
}

// check refuses a sheet that cannot be written, naming the sprite.
func (s *v1Sheet) check() error {
	size := v1HeaderSize
	for _, e := range s.sprites {
		if e.link < 0 || e.link > 0xFFFF {
			if len(e.data) == 0 {
				return fmt.Errorf("%s: its link %d does not fit 16 bits", spriteName(e.group, e.image), e.link)
			}
		}
		size += v1SubheaderSize + len(e.data)
	}
	return checkSheetSize(size)
}

func (s *v1Sheet) write(w io.Writer) error {
	groups := map[int]struct{}{}
	for _, e := range s.sprites {
		groups[e.group] = struct{}{}
	}
	header := make([]byte, v1HeaderSize)
	copy(header, "ElecbyteSpr\x00")
	copy(header[12:16], s.version[:])
	binary.LittleEndian.PutUint32(header[16:], uint32(len(groups)))
	binary.LittleEndian.PutUint32(header[20:], uint32(len(s.sprites)))
	if len(s.sprites) > 0 {
		binary.LittleEndian.PutUint32(header[24:], v1HeaderSize)
	}
	if s.sharedPalette {
		header[32] = 1
	}
	_, err := w.Write(header)
	if err != nil {
		return err
	}
	at := v1HeaderSize
	for i, e := range s.sprites {
		next := at + v1SubheaderSize + len(e.data)
		if i == len(s.sprites)-1 {
			next = 0
		}
		sub := make([]byte, v1SubheaderSize)
		binary.LittleEndian.PutUint32(sub[0:], uint32(next))
		binary.LittleEndian.PutUint32(sub[4:], uint32(len(e.data)))
		binary.LittleEndian.PutUint16(sub[8:], uint16(int16(e.axisX)))
		binary.LittleEndian.PutUint16(sub[10:], uint16(int16(e.axisY)))
		binary.LittleEndian.PutUint16(sub[12:], uint16(e.group))
		binary.LittleEndian.PutUint16(sub[14:], uint16(e.image))
		binary.LittleEndian.PutUint16(sub[16:], uint16(e.link))
		if e.shared {
			sub[18] = 1
		}
		_, err = w.Write(sub)
		if err != nil {
			return err
		}
		_, err = w.Write(e.data)
		if err != nil {
			return err
		}
		at += v1SubheaderSize + len(e.data)
	}
	return nil
}

// v1Image turns an edit into the PCX bytes of a v1 sprite and, when the image
// is not drawn with the palette in target (768 bytes, nil when none), the
// 768-byte palette block that goes with it. An image whose colours are all in
// target is drawn with it, so a sprite that shares a palette keeps sharing it,
// what shares the palette of a replaced sprite is left alone and the recolouring
// by .act files keeps working. Every image goes through the same path, RGBA
// or indexed: an indexed image is read through its palette (index 0 may be
// opaque, another index transparent) and given indices of its own.
func v1Image(e SpriteEdit, target []byte) (pcx, own []byte, err error) {
	rgba := e.Pixels
	if e.Colors == SpriteColorsIndexed {
		rgba = expandIndexed(e)
	}
	var indices []byte
	if len(target) == sff.V1PaletteBlockSize {
		var onTarget bool
		indices, onTarget = v1IndicesOn(rgba, target)
		if !onTarget {
			indices = nil
		}
	}
	if indices == nil {
		var colours []color.RGBA
		var distinct int
		indices, colours, distinct = firstUseIndices(rgba, e.Width*e.Height)
		if distinct > 255 {
			return nil, nil, fmt.Errorf("%s: the image has %d colours, a v1 sheet holds 255 and a transparent one (Ikemen GO does not read true colour in a v1 sheet): reduce its colours first", e.name(), distinct)
		}
		own = make([]byte, sff.V1PaletteBlockSize)
		for i, c := range colours {
			own[i*3], own[i*3+1], own[i*3+2] = c.R, c.G, c.B
		}
	}
	if e.Width > 65534 {
		return nil, nil, fmt.Errorf("%s: a PCX image is at most 65534 pixels wide", e.name())
	}
	pcx, err = sff.EncodePCX(&sff.PCXImage{Width: e.Width, Height: e.Height, BytesPerPixel: 1, Pixels: indices})
	if err != nil {
		return nil, nil, fmt.Errorf("%s: %w", e.name(), err)
	}
	if len(pcx) > sff.MaxDataLength {
		return nil, nil, fmt.Errorf("%s: its pixel data is %d bytes, more than the %d the sff library reads", e.name(), len(pcx), sff.MaxDataLength)
	}
	return pcx, own, nil
}

// v1IndicesOn draws RGBA pixels with a palette block: a pixel of alpha under
// 128 is index 0 (transparent in a v1 sheet), any other pixel is the first
// entry after index 0 with its colour. ok is false when a colour is not there.
func v1IndicesOn(rgba []byte, palette []byte) (indices []byte, ok bool) {
	entries := make(map[uint32]byte, 255)
	for i := sff.V1PaletteBlockSize/3 - 1; i >= 1; i-- {
		entries[rgbKey(color.RGBA{R: palette[i*3], G: palette[i*3+1], B: palette[i*3+2]})] = byte(i)
	}
	count := len(rgba) / 4
	indices = make([]byte, count)
	for i := 0; i < count; i++ {
		c := rgbaAt(rgba, i)
		if c.A < 128 {
			continue
		}
		index, found := entries[rgbKey(c)]
		if !found {
			return nil, false
		}
		indices[i] = index
	}
	return indices, true
}
