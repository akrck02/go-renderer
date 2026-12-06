package overlay

import (
	"encoding/binary"
	"strings"
	"testing"

	"golang.org/x/image/font/gofont/gomono"
	"golang.org/x/image/font/gofont/goregular"
	"golang.org/x/image/font/sfnt"
)

// collectionOf joins single fonts into one collection file (.ttc), as a desktop's CJK fonts come:
// a header with where each font's table directory is, the directories, then every table, each
// on a four-byte boundary, their offsets counted from the start of the file.
func collectionOf(fonts ...[]byte) []byte {
	const headerSize, recordSize, offsetSize = 12, 16, 4
	directoriesStart := headerSize + offsetSize*len(fonts)
	collection := make([]byte, directoriesStart)
	copy(collection, collectionTag)
	binary.BigEndian.PutUint32(collection[4:], 0x00010000) // version 1
	binary.BigEndian.PutUint32(collection[8:], uint32(len(fonts)))
	for _, font := range fonts {
		collection = append(collection, font[:headerSize+recordSize*int(binary.BigEndian.Uint16(font[4:6]))]...)
	}
	directory := directoriesStart
	for index, font := range fonts {
		binary.BigEndian.PutUint32(collection[headerSize+offsetSize*index:], uint32(directory))
		tables := int(binary.BigEndian.Uint16(font[4:6]))
		for table := range tables {
			record := headerSize + recordSize*table
			offset, length := binary.BigEndian.Uint32(font[record+8:]), binary.BigEndian.Uint32(font[record+12:])
			for len(collection)%4 != 0 {
				collection = append(collection, 0)
			}
			binary.BigEndian.PutUint32(collection[directory+record+8:], uint32(len(collection)))
			collection = append(collection, font[offset:offset+length]...)
		}
		directory += headerSize + recordSize*tables
	}
	return collection
}

// fullName is the full name a face's font gives itself ("Go Mono").
func fullName(test *testing.T, loaded *fonts, name faceName) string {
	full, err := loaded.parsed[name].Name(nil, sfnt.NameIDFull)
	if err != nil {
		test.Fatal(err)
	}
	return full
}

// A collection (.ttc) is read, and each face drawn with the font of it that was meant: its first,
// unless fontconfig named another by its place.
func TestAFontOfACollectionIsDrawnWith(test *testing.T) {
	collection := collectionOf(goregular.TTF, gomono.TTF)
	loaded, err := loadFonts(Fonts{Regular: collection, Mono: collection, monoIndex: 1, Folders: []string{}})
	if err != nil {
		test.Fatal(err)
	}
	if regular, mono := fullName(test, loaded, regularFace), fullName(test, loaded, monoFace); regular != "Go Regular" || mono != "Go Mono" {
		test.Fatalf("the regular face is %q and the mono face %q", regular, mono)
	}
}

// A bold that is another font of the regular's own collection is that font, not a made-up bold.
func TestABoldInTheRegularsCollectionIsNotMadeUp(test *testing.T) {
	collection := collectionOf(goregular.TTF, gomono.TTF)
	loaded, err := loadFonts(Fonts{Regular: collection, Bold: collection, boldIndex: 1, Folders: []string{}})
	if err != nil {
		test.Fatal(err)
	}
	if loaded.boldMadeUp || !strings.Contains(fullName(test, loaded, strongFace), "Mono") {
		test.Fatal("the bold was made up from the regular, not read from its own place")
	}
}
