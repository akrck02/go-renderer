// Package colourfonttest makes small colour emoji fonts for tests, built byte by byte so each
// table can be read beside the OpenType specification.
package colourfonttest

import (
	"bytes"
	"encoding/binary"
	"image"
	"image/color"
	"image/png"
)

// Font makes a small colour emoji font, as Android's is made, with one character's picture: a cmap
// of format 12 with that character, a CBLC strike of 8 pixels per em listing one glyph (index
// format 1), and its picture in CBDT (image format 17): a 4 × 4 red PNG with small metrics, an em
// square from 7/8 above the baseline that moves the pen 9/8 of an em.
func Font(character rune) []byte {
	record := pictureRecord(redPicture())
	return FileOf(map[string][]byte{
		"CBDT": append([]byte{0, 3, 0, 0}, record...), // its version, then the picture
		"CBLC": bitmapLookup(len(record)),
		"cmap": characterMapOf(character),
	})
}

// redPicture is a 4 × 4 red PNG.
func redPicture() []byte {
	picture := image.NewNRGBA(image.Rect(0, 0, 4, 4))
	for y := range 4 {
		for x := range 4 {
			picture.Set(x, y, color.NRGBA{255, 0, 0, 255})
		}
	}
	var encoded bytes.Buffer
	if err := png.Encode(&encoded, picture); err != nil {
		panic(err) // encoding a picture in memory into a buffer cannot fail
	}
	return encoded.Bytes()
}

// characterMapOf is a cmap with one record for Unicode's full repertoire, of format 12, with one
// group: the character, as glyph 1.
func characterMapOf(character rune) []byte {
	big := binary.BigEndian
	characterMap := []byte{0, 0, 0, 1, 0, 3, 0, 10, 0, 0, 0, 12}
	group := make([]byte, 28)
	big.PutUint16(group, 12)
	big.PutUint32(group[4:], 28)
	big.PutUint32(group[12:], 1)
	big.PutUint32(group[16:], uint32(character))
	big.PutUint32(group[20:], uint32(character))
	big.PutUint32(group[24:], 1)
	return append(characterMap, group...)
}

// pictureRecord is a CBDT picture of image format 17: its small metrics (height, width, bearing x,
// bearing y, advance), its PNG's length, and the PNG.
func pictureRecord(encoded []byte) []byte {
	record := []byte{8, 8, 0, 7, 9, 0, 0, 0, 0}
	binary.BigEndian.PutUint32(record[5:], uint32(len(encoded)))
	return append(record, encoded...)
}

// bitmapLookup is a CBLC table: its version and one strike of 8 pixels per em, then the strike's
// index array and its one subtable (index format 1), pointing at one record of recordLength bytes.
func bitmapLookup(recordLength int) []byte {
	big := binary.BigEndian
	lookup := make([]byte, 8+48+8+16)
	big.PutUint16(lookup, 3)
	big.PutUint32(lookup[4:], 1)
	strike := lookup[8:]
	big.PutUint32(strike, 56)
	big.PutUint32(strike[4:], 24)
	big.PutUint32(strike[8:], 1)
	big.PutUint16(strike[40:], 1)
	big.PutUint16(strike[42:], 1)
	strike[44], strike[45], strike[46] = 8, 8, 32
	array := lookup[56:]
	big.PutUint16(array, 1)
	big.PutUint16(array[2:], 1)
	big.PutUint32(array[4:], 8)
	subtable := lookup[64:]
	big.PutUint16(subtable, 1)
	big.PutUint16(subtable[2:], 17)
	big.PutUint32(subtable[4:], 4)
	big.PutUint32(subtable[8:], 0)
	big.PutUint32(subtable[12:], uint32(recordLength))
	return lookup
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
