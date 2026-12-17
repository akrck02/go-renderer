// Package colourfont reads colour emoji fonts whose emoji are PNG pictures (CBDT and CBLC tables,
// as Android's NotoColorEmoji): which characters a font has a picture of, the picture, and where
// it sits. golang.org/x/image reads outlines only.
package colourfont

import (
	"bytes"
	"encoding/binary"
	"image"
	"image/png"

	"github.com/akrck02/go-renderer/failure"
)

// A colour emoji font has no outlines: each emoji is a PNG picture, kept in the font's CBDT table
// and found through its CBLC table, at a few sizes (strikes). Only what a colour font needs is
// read: the table directory, the character map (cmap) and the two bitmap tables.

// A font's offsets, lengths and counts are 32-bit numbers. Where int has 32 bits (the 3DS, older
// phones) one past 2³¹ turns negative and a sum of two wraps around, so a check against the
// table's length passes and the slice panics. They are kept as numbers of 64 bits, where a sum of
// a few of them never wraps, until fits says they lie inside the table; only then are they
// indices.

// fits tells whether length bytes from offset lie inside data.
func fits(data []byte, offset, length uint64) bool {
	return offset+length <= uint64(len(data))
}

// Font is a parsed colour emoji font.
type Font struct {
	characters   characterMap
	strike       bitmapStrike // the largest, scaled down to the size drawn
	bitmapData   []byte       // the CBDT table
	bitmapLookup []byte       // the CBLC table
}

// bitmapStrike is one size of a colour font's pictures: which glyphs it has and where their
// pictures are listed, and its pixels per em.
type bitmapStrike struct {
	indexArray      []byte // the strike's index subtable array, within CBLC
	indexCount      int
	pixelsPerEm     float32
	first, last     uint16
	indexArrayStart int
}

// Picture is an emoji's PNG and where it sits, in ems: Left from the pen, Top above the baseline,
// its Width and Height, and how far the pen moves after it (Advance).
type Picture struct {
	png                               []byte
	Left, Top, Width, Height, Advance float32
}

// Parse reads the tables of a colour emoji font; a font it cannot read gives invalid.
func Parse(data []byte) (*Font, error) {
	tables, err := tableDirectory(data)
	if err != nil {
		return nil, err
	}
	bitmapData, bitmapLookup, characterTable := tables["CBDT"], tables["CBLC"], tables["cmap"]
	if bitmapData == nil || bitmapLookup == nil {
		return nil, failure.Wrap(invalid, "no colour bitmap tables (CBDT and CBLC)", nil)
	}
	characters, err := parseCharacterMap(characterTable)
	if err != nil {
		return nil, err
	}
	strike, err := largestStrike(bitmapLookup)
	if err != nil {
		return nil, err
	}
	return &Font{characters: characters, strike: strike, bitmapData: bitmapData, bitmapLookup: bitmapLookup}, nil
}

// tableDirectory finds a font's tables by their tags.
func tableDirectory(data []byte) (map[string][]byte, error) {
	if len(data) < 12 {
		return nil, failure.Wrap(invalid, "too short for a font", nil)
	}
	count := int(binary.BigEndian.Uint16(data[4:]))
	tables := map[string][]byte{}
	for index := range count {
		record := 12 + 16*index
		if record+16 > len(data) {
			return nil, failure.Wrap(invalid, "the table directory runs past the end", nil)
		}
		offset, length := uint64(binary.BigEndian.Uint32(data[record+8:])), uint64(binary.BigEndian.Uint32(data[record+12:]))
		if !fits(data, offset, length) {
			continue
		}
		tables[string(data[record:record+4])] = data[offset : offset+length]
	}
	return tables, nil
}

// largestStrike is the CBLC table's strike with the most pixels per em: scaled down, it looks
// best at every size.
func largestStrike(table []byte) (bitmapStrike, error) {
	if len(table) < 8 {
		return bitmapStrike{}, failure.Wrap(invalid, "CBLC too short", nil)
	}
	const headerSize, recordSize, indexEntrySize = 8, 48, 8
	count := min(uint64(binary.BigEndian.Uint32(table[4:])), uint64(len(table)-headerSize)/recordSize)
	var best bitmapStrike
	for index := range int(count) {
		record := headerSize + recordSize*index
		start, indexCount := uint64(binary.BigEndian.Uint32(table[record:])), uint64(binary.BigEndian.Uint32(table[record+8:]))
		if !fits(table, start, indexEntrySize*indexCount) {
			continue
		}
		strike := bitmapStrike{
			indexArray:      table[start : start+indexEntrySize*indexCount],
			indexArrayStart: int(start),
			indexCount:      int(indexCount),
			first:           binary.BigEndian.Uint16(table[record+40:]),
			last:            binary.BigEndian.Uint16(table[record+42:]),
			pixelsPerEm:     float32(table[record+45]), // ppemY
		}
		if strike.pixelsPerEm > best.pixelsPerEm {
			best = strike
		}
	}
	if best.pixelsPerEm == 0 {
		return bitmapStrike{}, failure.Wrap(invalid, "CBLC has no strike", nil)
	}
	return best, nil
}

// Picture finds a character's PNG and metrics, if the font has a picture for it.
func (font *Font) Picture(character rune) (Picture, bool) {
	glyph := font.characters.glyph(character)
	if glyph == 0 || glyph < font.strike.first || glyph > font.strike.last {
		return Picture{}, false
	}
	for index := range font.strike.indexCount {
		entry := font.strike.indexArray[8*index:]
		first, last := binary.BigEndian.Uint16(entry), binary.BigEndian.Uint16(entry[2:])
		if glyph < first || glyph > last {
			continue
		}
		subtable := uint64(font.strike.indexArrayStart) + uint64(binary.BigEndian.Uint32(entry[4:]))
		return font.pictureIn(subtable, first, glyph)
	}
	return Picture{}, false
}

// pictureIn reads a glyph's picture through an index subtable, in one of its five formats.
func (font *Font) pictureIn(subtable uint64, first, glyph uint16) (Picture, bool) {
	lookup := font.bitmapLookup
	if !fits(lookup, subtable, 8) {
		return Picture{}, false
	}
	indexFormat := binary.BigEndian.Uint16(lookup[subtable:])
	imageFormat := binary.BigEndian.Uint16(lookup[subtable+2:])
	imageData := uint64(binary.BigEndian.Uint32(lookup[subtable+4:]))
	offset, metrics, found := glyphOffset(indexFormat, lookup[subtable+8:], first, glyph)
	if !found {
		return Picture{}, false
	}
	return font.readPicture(imageData+offset, imageFormat, metrics)
}

// glyphOffset finds where a glyph's picture starts in its subtable's image data, from the body of
// an index subtable of a format (1 to 5) whose first glyph is first; metrics are the big metrics
// every glyph of the subtable shares (formats 2 and 5), nil where each picture has its own.
func glyphOffset(indexFormat uint16, body []byte, first, glyph uint16) (offset uint64, metrics []byte, found bool) {
	position := int(glyph - first)
	switch indexFormat {
	case 1:
		if 4*position+8 > len(body) {
			return 0, nil, false
		}
		start, end := binary.BigEndian.Uint32(body[4*position:]), binary.BigEndian.Uint32(body[4*position+4:])
		return uint64(start), nil, start != end // equal offsets: a glyph with no picture
	case 3:
		if 2*position+4 > len(body) {
			return 0, nil, false
		}
		start, end := binary.BigEndian.Uint16(body[2*position:]), binary.BigEndian.Uint16(body[2*position+2:])
		return uint64(start), nil, start != end
	case 2:
		if len(body) < 12 {
			return 0, nil, false
		}
		return uint64(binary.BigEndian.Uint32(body)) * uint64(position), body[4:12], true
	case 4:
		offset, found = sparseOffset(body, glyph)
		return offset, nil, found
	case 5:
		return sparseConstantOffset(body, glyph)
	}
	return 0, nil, false
}

// sparseOffset finds a glyph in an index subtable of format 4: pairs of a glyph and its offset.
func sparseOffset(body []byte, glyph uint16) (uint64, bool) {
	const countSize, pairSize = 4, 4
	if len(body) < countSize {
		return 0, false
	}
	count := min(uint64(binary.BigEndian.Uint32(body)), uint64(len(body)-countSize)/pairSize)
	for index := range int(count) {
		pair := countSize + pairSize*index
		if binary.BigEndian.Uint16(body[pair:]) == glyph {
			return uint64(binary.BigEndian.Uint16(body[pair+2:])), true
		}
	}
	return 0, false
}

// sparseConstantOffset finds a glyph in an index subtable of format 5: pictures of one size, for
// a list of glyphs.
func sparseConstantOffset(body []byte, glyph uint16) (uint64, []byte, bool) {
	const headerSize, glyphSize = 16, 2
	if len(body) < headerSize {
		return 0, nil, false
	}
	size, metrics := uint64(binary.BigEndian.Uint32(body)), body[4:12]
	count := min(uint64(binary.BigEndian.Uint32(body[12:])), uint64(len(body)-headerSize)/glyphSize)
	for index := range int(count) {
		if binary.BigEndian.Uint16(body[headerSize+glyphSize*index:]) == glyph {
			return size * uint64(index), metrics, true
		}
	}
	return 0, nil, false
}

// readPicture reads a picture in CBDT: small or big metrics, then the PNG's length and the PNG.
func (font *Font) readPicture(offset uint64, format uint16, shared []byte) (Picture, bool) {
	data := font.bitmapData
	if offset >= uint64(len(data)) {
		return Picture{}, false
	}
	record := data[offset:]
	var picture Picture
	var rest []byte
	switch format {
	case 17: // small metrics: height, width, bearing x, bearing y, advance
		if len(record) < 9 {
			return Picture{}, false
		}
		picture = font.inEms(record[1], record[0], int8(record[2]), int8(record[3]), record[4])
		rest = record[5:]
	case 18: // big metrics: height, width, then the horizontal bearings and advance
		if len(record) < 12 {
			return Picture{}, false
		}
		picture = font.inEms(record[1], record[0], int8(record[2]), int8(record[3]), record[4])
		rest = record[8:]
	case 19: // the subtable's metrics
		if len(shared) < 8 {
			return Picture{}, false
		}
		picture = font.inEms(shared[1], shared[0], int8(shared[2]), int8(shared[3]), shared[4])
		rest = record
	default:
		return Picture{}, false
	}
	encoded, found := lengthPrefixed(rest)
	if !found {
		return Picture{}, false
	}
	picture.png = encoded
	return picture, true
}

// lengthPrefixed is what follows a 32-bit length in data, as many bytes as it says; false for a
// length of none or of more than data holds.
func lengthPrefixed(data []byte) ([]byte, bool) {
	const lengthSize = 4
	if len(data) < lengthSize {
		return nil, false
	}
	length := uint64(binary.BigEndian.Uint32(data))
	if length == 0 || !fits(data, lengthSize, length) {
		return nil, false
	}
	return data[lengthSize : lengthSize+length], true
}

// inEms turns a picture's metrics, in the strike's pixels, into ems.
func (font *Font) inEms(width, height uint8, left, top int8, advance uint8) Picture {
	perEm := font.strike.pixelsPerEm
	return Picture{Left: float32(left) / perEm, Top: float32(top) / perEm, Width: float32(width) / perEm,
		Height: float32(height) / perEm, Advance: float32(advance) / perEm}
}

// largestPictureSide is the widest and tallest a picture may be, in pixels: its metrics give its
// width and height in a byte each. A PNG's own header may say far more, and decoding allocates
// what it says before reading a pixel.
const largestPictureSide = 255

// Decode reads a picture's PNG; one larger than its metrics can say gives invalid.
func (picture Picture) Decode() (image.Image, error) {
	header, err := png.DecodeConfig(bytes.NewReader(picture.png))
	if err != nil {
		return nil, failure.Wrap(invalid, "a picture that is no PNG", err)
	}
	if header.Width > largestPictureSide || header.Height > largestPictureSide {
		return nil, failure.Wrap(invalid, "a picture larger than its metrics can say", nil)
	}
	decoded, err := png.Decode(bytes.NewReader(picture.png))
	if err != nil {
		return nil, failure.Wrap(invalid, "a picture that is no PNG", err)
	}
	return decoded, nil
}
