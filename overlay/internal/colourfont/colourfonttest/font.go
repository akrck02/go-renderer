// Package colourfonttest makes small colour emoji fonts for tests, built byte by byte so each
// table can be read beside the OpenType specification.
package colourfonttest

import (
	"bytes"
	"encoding/binary"
	"image"
	"image/color"
	"image/png"
	"slices"
)

// pictureColours are the colours of a font's pictures, in the order of its characters.
var pictureColours = []color.NRGBA{{255, 0, 0, 255}, {0, 255, 0, 255}, {0, 0, 255, 255}}

// Font makes a small colour emoji font, as Android's is made, with one character's picture: a cmap
// of format 12 with that character, a CBLC strike of 8 pixels per em listing one glyph (index
// format 1), and its picture in CBDT (image format 17): a 4 × 4 red PNG with small metrics, an em
// square from 7/8 above the baseline that moves the pen 9/8 of an em.
func Font(character rune) []byte {
	return FontIndexedBy(1, character)
}

// FontIndexedBy makes a font like Font's with a picture for each of characters, given in
// increasing order: the first red, the second green, the third blue, then red again. Their glyphs
// are 1, 2, 3… and one index subtable of indexFormat (1 to 5) lists them. Formats 2 and 5 give
// every picture one size and the subtable's metrics (image format 19, the records padded to the
// longest); the others give each picture its own (image format 17).
func FontIndexedBy(indexFormat uint16, characters ...rune) []byte {
	imageFormat := uint16(17)
	if indexFormat == 2 || indexFormat == 5 {
		imageFormat = 19
	}
	records := make([][]byte, len(characters))
	for index := range characters {
		records[index] = pictureRecord(imageFormat, solidPicture(pictureColours[index%len(pictureColours)]))
	}
	if imageFormat == 19 {
		records = padded(records)
	}
	subtable := indexSubtable(indexFormat, imageFormat, records)
	return FileOf(map[string][]byte{
		"CBDT": append([]byte{0, 3, 0, 0}, slices.Concat(records...)...), // its version, then the pictures
		"CBLC": bitmapLookup(subtable, len(characters)),
		"cmap": characterMapOf(characters),
	})
}

// solidPicture is a 4 × 4 PNG of one colour.
func solidPicture(colour color.NRGBA) []byte {
	picture := image.NewNRGBA(image.Rect(0, 0, 4, 4))
	for y := range 4 {
		for x := range 4 {
			picture.Set(x, y, colour)
		}
	}
	var encoded bytes.Buffer
	if err := png.Encode(&encoded, picture); err != nil {
		panic(err) // encoding a picture in memory into a buffer cannot fail
	}
	return encoded.Bytes()
}

// characterMapOf is a cmap with one record for Unicode's full repertoire, of format 12, with a
// group for each character: the first as glyph 1, the second as glyph 2, and so on.
func characterMapOf(characters []rune) []byte {
	big := binary.BigEndian
	characterMap := []byte{0, 0, 0, 1, 0, 3, 0, 10, 0, 0, 0, 12}
	subtable := make([]byte, 16+12*len(characters))
	big.PutUint16(subtable, 12)
	big.PutUint32(subtable[4:], uint32(len(subtable)))
	big.PutUint32(subtable[12:], uint32(len(characters)))
	for index, character := range characters {
		group := subtable[16+12*index:]
		big.PutUint32(group, uint32(character))
		big.PutUint32(group[4:], uint32(character))
		big.PutUint32(group[8:], uint32(index+1))
	}
	return append(characterMap, subtable...)
}

// sharedMetrics are the big metrics of every picture (height, width, bearing x, bearing y,
// advance, then the vertical ones): an em square from 7/8 above the baseline that moves the pen
// 9/8 of an em.
var sharedMetrics = []byte{8, 8, 0, 7, 9, 0, 0, 0}

// pictureRecord is a CBDT picture: for image format 17 its small metrics, then (for 17 and 19)
// its PNG's length and the PNG.
func pictureRecord(imageFormat uint16, encoded []byte) []byte {
	record := binary.BigEndian.AppendUint32(nil, uint32(len(encoded)))
	if imageFormat == 17 {
		record = append(slices.Clone(sharedMetrics[:5]), record...)
	}
	return append(record, encoded...)
}

// padded are records of one size, the longest's, as index formats 2 and 5 need.
func padded(records [][]byte) [][]byte {
	longest := 0
	for _, record := range records {
		longest = max(longest, len(record))
	}
	for index, record := range records {
		records[index] = append(record, make([]byte, longest-len(record))...)
	}
	return records
}

// FileOf puts tables (CBDT, CBLC and cmap, those given) in a font file, after its directory.
func FileOf(tables map[string][]byte) []byte {
	tags := []string{"CBDT", "CBLC", "cmap"}
	data := make([]byte, 12+16*len(tags))
	binary.BigEndian.PutUint32(data, 0x00010000)
	binary.BigEndian.PutUint16(data[4:], uint16(len(tags)))
	for index, tag := range tags {
		record := data[12+16*index:]
		copy(record, tag)
		binary.BigEndian.PutUint32(record[8:], uint32(len(data)))
		binary.BigEndian.PutUint32(record[12:], uint32(len(tables[tag])))
		data = append(data, tables[tag]...)
	}
	return data
}
