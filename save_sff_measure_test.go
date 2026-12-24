package character

import (
	"bytes"
	"fmt"
	"hash/maphash"
	"image/color"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"testing"

	"github.com/openkakutou/sff"
	"time"
)

// This file measures what edits to a sheet do to the other sprites on a real
// collection (backlog item 110). It is opt-in: set CHARACTER_CORPUS_DIR to a
// directory of real characters; CHARACTER_CORPUS_SAMPLE=n takes every nth .sff
// file (default: all), CHARACTER_SFF_MAX_MB=n skips sheets over n MB and
// CHARACTER_SFF_ONLY=text keeps the sheets whose path holds text.
//
// For each sheet, with the original decoded once through the sff readers:
//   - no edit gives the original bytes;
//   - "rewrite": a sprite added then deleted writes the whole sheet again
//     and every sprite must show the same picture, axis and palette;
//   - "edits": one replaced sprite (the owner with most sprites linked to it),
//     one deleted sprite (the next one) and one added sprite; every other sprite
//     must show the same picture, axis and palette, the replaced and the added one
//     the image sent and the deleted one gone.
// A sprite the sff readers cannot decode in the original is counted apart.

var digestSeed = maphash.MakeSeed()

type pictureDigest struct {
	w, h, axisX, axisY int
	indices, palette   uint64
	pixels             uint64
	hasPalette         bool
	outside            bool
	// recoloured: a palette file reaches the palette of the sprite; base: it is palette number 0
	recoloured, base bool
}

// digestOf summarizes what Ikemen GO has for a sprite. A palette read from
// before the sprite's own bytes depends on the neighbours in the file, so only the
// indices of such a sprite are summarized.
func digestOf(p ikemenPicture) pictureDigest {
	d := pictureDigest{w: p.w, h: p.h, axisX: p.axisX, axisY: p.axisY, outside: p.paletteOutside, recoloured: p.recoloured, base: p.indices != nil && p.paletteID == 0}
	d.indices = maphash.Bytes(digestSeed, p.indices)
	if p.indices == nil {
		buf := make([]byte, 0, len(p.pixels)*4)
		for _, c := range p.pixels {
			buf = append(buf, c.R, c.G, c.B, c.A)
		}
		d.pixels = maphash.Bytes(digestSeed, buf)
	}
	if p.palette != nil && !p.paletteOutside {
		pal := make([]byte, 0, 1024)
		for _, c := range p.palette {
			pal = append(pal, c.R, c.G, c.B, c.A)
		}
		d.palette = maphash.Bytes(digestSeed, pal)
		d.hasPalette = true
	}
	return d
}

func sheetDigests(sheet ikemenSheet) map[spriteKey]pictureDigest {
	digests := map[spriteKey]pictureDigest{}
	for key, p := range sheet.byKey() {
		digests[key] = digestOf(p)
	}
	return digests
}

// readDifferences counts, in a v1 sheet, the sprites Ikemen GO and the sff
// library draw differently by their rules: a zero-length sprite whose link is
// not the sprite before it (Ikemen GO draws the link, sff the sprite before), and a sprite
// with bytes of its own and a backward link (Ikemen GO draws its bytes, sff
// the link).
func readDifferences(data []byte) (zeroLinks, ownLinks int) {
	if data[15] == 2 {
		return 0, 0
	}
	table, err := sff.ParseV1(bytes.NewReader(data))
	if err != nil {
		return 0, 0
	}
	// owner is the sprite with bytes a sprite draws: itself, or what its link reaches
	owner := make([]int, len(table.Sprites))
	for i, e := range table.Sprites {
		owner[i] = i
		if e.Length == 0 {
			owner[i] = -1
			if e.LinkedIndex < i {
				owner[i] = owner[e.LinkedIndex]
			}
		}
		if e.Length == 0 && i > 0 && e.LinkedIndex != i-1 && owner[i] != owner[i-1] {
			zeroLinks++
		}
		if e.Length > 0 && e.LinkedIndex > 0 && e.LinkedIndex < i && owner[e.LinkedIndex] != i {
			ownLinks++
		}
	}
	return zeroLinks, ownLinks
}

// busiestOwners returns the keys of the sprites that the most other sprites
// draw from, most first, one entry per key held once in the sheet.
func busiestOwners(data []byte) []spriteKey {
	type counted struct {
		key   spriteKey
		count int
	}
	sheet := readIkemenSheet(data)
	if sheet.err != nil {
		return nil
	}
	count := map[int]int{}
	for i := range sheet.sprites {
		target := i
		for sheet.sprites[target].picture.linkedFrom >= 0 {
			target = sheet.sprites[target].picture.linkedFrom
		}
		if target != i {
			count[target]++
		}
	}
	occurrences := map[spriteKey]int{}
	for _, sp := range sheet.sprites {
		occurrences[spriteKey{sp.group, sp.image}]++
	}
	var owners []counted
	for i, sp := range sheet.sprites {
		key := spriteKey{sp.group, sp.image}
		if occurrences[key] == 1 {
			owners = append(owners, counted{key, count[i]})
		}
	}
	sort.SliceStable(owners, func(a, b int) bool { return owners[a].count > owners[b].count })
	out := make([]spriteKey, len(owners))
	for i, o := range owners {
		out[i] = o.key
	}
	return out
}

type sffMeasure struct {
	sheets, refused, failed       int
	sprites, compared, unreadable int
	different, outside            int
	zeroLinks, ownLinks           int
	refusedByDesign               int
	differing                     []string
	notLoaded                     []string
	bytesIn, bytesOut             int64
	elapsed                       time.Duration
	reasons                       map[string]int
	examples                      []string
}

func (m *sffMeasure) fail(format string, args ...any) {
	m.failed++
	if len(m.examples) < 12 {
		m.examples = append(m.examples, fmt.Sprintf(format, args...))
	}
}

func refusalReason(err error) string {
	msg := err.Error()
	if i := strings.Index(msg, ": "); i >= 0 && strings.HasPrefix(msg, "sprite (") {
		msg = msg[i+2:]
	}
	for _, n := range "0123456789" {
		msg = strings.ReplaceAll(msg, string(n), "#")
	}
	return msg
}

func TestCorpus_MeasureSheetEdits(t *testing.T) {
	dir := os.Getenv("CHARACTER_CORPUS_DIR")
	if dir == "" {
		t.Skip("CHARACTER_CORPUS_DIR not set")
	}
	sample := 1
	if s := os.Getenv("CHARACTER_CORPUS_SAMPLE"); s != "" {
		n, err := strconv.Atoi(s)
		if err != nil || n < 1 {
			t.Fatalf("CHARACTER_CORPUS_SAMPLE %q is not a positive integer", s)
		}
		sample = n
	}
	maxBytes := int64(-1)
	if s := os.Getenv("CHARACTER_SFF_MAX_MB"); s != "" {
		n, err := strconv.Atoi(s)
		if err != nil || n < 1 {
			t.Fatalf("CHARACTER_SFF_MAX_MB %q is not a positive integer", s)
		}
		maxBytes = int64(n) << 20
	}

	var paths []string
	err := filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err == nil && !d.IsDir() && strings.EqualFold(filepath.Ext(path), ".sff") {
			paths = append(paths, path)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	sort.Strings(paths)
	if only := os.Getenv("CHARACTER_SFF_ONLY"); only != "" {
		var kept []string
		for _, path := range paths {
			if strings.Contains(path, only) {
				kept = append(kept, path)
			}
		}
		paths = kept
	}

	totals := map[string]*sffMeasure{}
	total := func(name string) *sffMeasure {
		if totals[name] == nil {
			totals[name] = &sffMeasure{reasons: map[string]int{}}
		}
		return totals[name]
	}

	for p := 0; p < len(paths); p += sample {
		info, err := os.Stat(paths[p])
		if err != nil || maxBytes >= 0 && info.Size() > maxBytes {
			continue
		}
		data, err := os.ReadFile(paths[p])
		if err != nil || len(data) < 16 || string(data[:11]) != "ElecbyteSpr" {
			continue
		}
		version := "v1"
		if data[15] == 2 {
			version = "v2"
		}
		measureSheet(paths[p], data, total(version))
	}

	names := make([]string, 0, len(totals))
	for name := range totals {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		m := totals[name]
		t.Logf("%-3s sheets %4d  refused %3d  failed %3d  sprites %7d  compared %7d  unreadable-in-original %5d  palette-outside-sprite %5d  different %4d  bytes in %11d out %11d  time %s",
			name, m.sheets, m.refused, m.failed, m.sprites, m.compared, m.unreadable, m.outside, m.different, m.bytesIn, m.bytesOut, m.elapsed.Round(time.Millisecond))
		t.Logf("%-3s new colours on a sprite a palette file reaches, refused as designed: %d", name, m.refusedByDesign)
		t.Logf("%-3s Ikemen GO cannot load %d sheets: %s", name, len(m.notLoaded), strings.Join(m.notLoaded, "; "))
		t.Logf("%-3s read differently by sff and Ikemen GO: %d sheets, %d zero-length sprites whose link reaches other bytes than the sprite before, %d sprites with bytes of their own and a backward link: %s",
			name, len(m.differing), m.zeroLinks, m.ownLinks, strings.Join(m.differing, "; "))
		for reason, n := range m.reasons {
			t.Logf("%-3s   refused x%d: %s", name, n, reason)
		}
		for _, e := range m.examples {
			t.Logf("%-3s   FAILED %s", name, e)
		}
	}
	for _, name := range names {
		if totals[name].failed > 0 {
			t.Fail()
		}
	}
}

// colourfulImage is a 16 x 16 image of 200 distinct opaque colours, then transparent pixels.
func colourfulImage() ([]byte, []color.RGBA) {
	var pixels []byte
	var want []color.RGBA
	for i := 0; i < 256; i++ {
		c := color.RGBA{}
		if i < 200 {
			c = color.RGBA{R: byte(i), G: byte(255 - i), B: byte(i * 7), A: 255}
		}
		want = append(want, c)
		pixels = append(pixels, c.R, c.G, c.B, c.A)
	}
	return pixels, want
}

func measureSheet(path string, data []byte, m *sffMeasure) {
	name := filepath.Base(filepath.Dir(path)) + "/" + filepath.Base(path)
	m.sheets++
	m.bytesIn += int64(len(data))

	out, err := SerializeSff(data, nil)
	if err != nil || !bytes.Equal(out, data) {
		m.fail("%s: no edit did not give the original bytes: %v", name, err)
		return
	}
	zero, own := readDifferences(data)
	if zero+own > 0 {
		m.zeroLinks += zero
		m.ownLinks += own
		m.differing = append(m.differing, fmt.Sprintf("%s (%d, %d)", name, zero, own))
	}
	originalSheet := readIkemenSheet(data)
	if originalSheet.err != nil {
		m.notLoaded = append(m.notLoaded, name+": "+originalSheet.err.Error())
		return
	}
	original := sheetDigests(originalSheet)
	owners := busiestOwners(data)
	var replacedPicture ikemenPicture
	if len(owners) >= 2 {
		picture := originalSheet.byKey()[owners[0]]
		replacedPicture = ikemenPicture{palette: picture.palette, recoloured: picture.recoloured, paletteOutside: picture.paletteOutside}
	}
	originalSheet = ikemenSheet{} // only the digests are kept, a large sheet decoded is large
	m.sprites += len(original)
	for _, d := range original {
		if d.outside {
			m.outside++
		}
	}

	pixels, want := colourfulImage()
	added := SpriteEdit{Kind: SpriteEditAdd, Group: 65000, Image: 1, Width: 16, Height: 16, AxisX: intPtr(3), AxisY: intPtr(4), Colors: SpriteColorsRGBA, Pixels: pixels}
	if _, clash := original[spriteKey{65000, 1}]; clash {
		return
	}

	// rewrite: add then delete writes the whole sheet again, nothing else changes
	start := time.Now()
	rewritten, err := SerializeSff(data, []SpriteEdit{added, {Kind: SpriteEditDelete, Group: 65000, Image: 1}})
	elapsed := time.Since(start)
	if err != nil {
		m.refused++
		m.reasons[refusalReason(err)]++
		return
	}
	m.elapsed += elapsed
	rewrittenSheet := readIkemenSheet(rewritten)
	if rewrittenSheet.err != nil {
		m.fail("%s: Ikemen GO cannot load the rewritten sheet: %v", name, rewrittenSheet.err)
		return
	}
	m.compareDigests(name+" rewrite", original, sheetDigests(rewrittenSheet), nil)

	if len(owners) < 2 {
		return
	}
	replaced, deleted := owners[0], owners[1]
	// the replacement draws 200 colours of the palette the sprite has, so it keeps that palette; the added
	// sprite brings 200 colours that no sheet has
	fitPixels, fitWant := paletteImage(replacedPicture.palette)
	replacement := SpriteEdit{Kind: SpriteEditReplace, Group: replaced[0], Image: replaced[1], Width: 16, Height: 16, Colors: SpriteColorsRGBA, Pixels: fitPixels}
	start = time.Now()
	edited, err := SerializeSff(data, []SpriteEdit{replacement, {Kind: SpriteEditDelete, Group: deleted[0], Image: deleted[1]}, added})
	elapsed = time.Since(start)
	if err != nil {
		// deleting the sprite that holds the palette of others, when another sprite then holds palette 0, is refused
		if strings.Contains(err.Error(), "cannot keep its picture") {
			m.refused++
			m.reasons[refusalReason(err)]++
			return
		}
		// a sprite whose palette is made of bytes outside its own (a first sprite shorter than a block) has no
		// palette the image could be drawn with
		if replacedPicture.paletteOutside && strings.Contains(err.Error(), "palette file replaces") {
			m.refused++
			m.reasons[refusalReason(err)]++
			return
		}
		m.fail("%s: edits refused: %v", name, err)
		return
	}
	m.elapsed += elapsed
	m.bytesOut += int64(len(edited))
	editedSheet := readIkemenSheet(edited)
	if editedSheet.err != nil {
		m.fail("%s: Ikemen GO cannot load the edited sheet: %v", name, editedSheet.err)
		return
	}
	got := editedSheet.byKey()
	if p, ok := got[replaced]; !ok || p.w != 16 || p.h != 16 || !samePixels(p.rgba(), fitWant) || p.recoloured != replacedPicture.recoloured {
		m.fail("%s: the replaced sprite %v does not show the image sent as the palette of the character, or is not recoloured as before", name, replaced)
	}
	if p, ok := got[spriteKey{65000, 1}]; !ok || p.w != 16 || p.h != 16 || !samePixels(p.rgba(), want) {
		m.fail("%s: the added sprite does not show the image sent", name)
	}
	if p := got[replaced]; p.axisX != original[replaced].axisX || p.axisY != original[replaced].axisY {
		m.fail("%s: the replaced sprite %v moved its axis", name, replaced)
	}
	if p := got[spriteKey{65000, 1}]; p.axisX != 3 || p.axisY != 4 {
		m.fail("%s: the added sprite has axis (%d,%d)", name, p.axisX, p.axisY)
	}
	if _, still := got[deleted]; still {
		m.fail("%s: the deleted sprite %v is still there", name, deleted)
	}
	m.compareDigests(name+" edits", original, sheetDigests(editedSheet), map[spriteKey]bool{replaced: true, deleted: true, {65000, 1}: true})

	// the same sprite with 200 colours no palette has: refused when a palette file reaches its palette,
	// otherwise written with its own colours at the end of the table
	fresh := SpriteEdit{Kind: SpriteEditReplace, Group: replaced[0], Image: replaced[1], Width: 16, Height: 16, Colors: SpriteColorsRGBA, Pixels: pixels}
	other, err := SerializeSff(data, []SpriteEdit{fresh})
	switch {
	case replacedPicture.recoloured:
		// v1: a palette file reaches the palette; v2: the bank is one the player chooses
		if err == nil || !strings.Contains(err.Error(), "palette file replaces") && !strings.Contains(err.Error(), "palette the player chooses") {
			m.fail("%s: new colours on a recoloured sprite %v were not refused: %v", name, replaced, err)
		}
		m.refusedByDesign++
	case err != nil:
		m.fail("%s: new colours on %v refused: %v", name, replaced, err)
	default:
		otherSheet := readIkemenSheet(other)
		if otherSheet.err != nil {
			m.fail("%s: Ikemen GO cannot load the sheet with new colours: %v", name, otherSheet.err)
			return
		}
		if p, ok := otherSheet.byKey()[replaced]; !ok || !samePixels(p.rgba(), want) {
			m.fail("%s: %v does not show its new colours", name, replaced)
		}
		m.compareDigests(name+" new colours", original, sheetDigests(otherSheet), map[spriteKey]bool{replaced: true})
	}
}

// paletteImage is a 16 x 16 image of 200 colours of a palette (entry 1 on), then transparent pixels.
func paletteImage(palette []color.RGBA) ([]byte, []color.RGBA) {
	var pixels []byte
	var want []color.RGBA
	for i := 0; i < 256; i++ {
		c := color.RGBA{}
		if i < 200 && len(palette) > 1 {
			e := palette[1+i%(len(palette)-1)]
			c = color.RGBA{R: e.R, G: e.G, B: e.B, A: 255}
		}
		want = append(want, c)
		pixels = append(pixels, c.R, c.G, c.B, c.A)
	}
	return pixels, want
}

// compareDigests counts the sprites of the original that Ikemen GO has differently
// in the written sheet, leaving out the sprites an edit named.
func (m *sffMeasure) compareDigests(label string, original, written map[spriteKey]pictureDigest, edited map[spriteKey]bool) {
	for key, want := range original {
		if edited[key] {
			continue
		}
		m.compared++
		got, ok := written[key]
		if want.outside {
			// its palette is made of bytes that are not its own: only the indices and the place are kept
			got.palette, got.hasPalette, got.outside, want.outside = 0, false, false, false
		}
		if want.outside {
			got.base, want.base = false, false
		}
		// a sprite that gets the palette number 0 because the sprite that had it is gone is reached now whatever is done
		if ok && got.recoloured && !want.recoloured && got.base {
			got.recoloured, got.base, want.base = false, false, false
		}
		got.base, want.base = false, false
		if !ok || got != want {
			m.different++
			m.fail("%s: sprite %v differs (present %v): before %+v after %+v", label, key, ok, want, got)
		}
	}
	for key := range written {
		if _, ok := original[key]; !ok && !edited[key] {
			m.fail("%s: sprite %v appeared", label, key)
		}
	}
}
