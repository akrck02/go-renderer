package fontfiles

import (
	"io"
	"os"

	"github.com/akrck02/go-renderer/failure"
	"golang.org/x/image/font/opentype"
)

// Font files are mapped where the system shares them (MapFile), and read through ReadMapped, which
// turns a fault on a page gone from a file cut shorter into an error. This file holds what every
// system shares; mapped_unix.go maps, mapped_other.go reads whole.

// mappedReader reads a mapped font file's bytes for x/image (opentype.ParseCollectionReaderAt),
// copying each piece through ReadMapped: a font of the system's, which any program may write over,
// then draws nothing for a glyph whose page is gone, rather than ending the program.
type mappedReader []byte

// ReadAt copies the file's bytes from offset into into, as io.ReaderAt does.
func (data mappedReader) ReadAt(into []byte, offset int64) (count int, err error) {
	if offset < 0 || offset >= int64(len(data)) {
		return 0, io.EOF
	}
	if !ReadMapped(func() { count = copy(into, data[offset:]) }) {
		return 0, fileChanged
	}
	if count < len(into) {
		return count, io.EOF
	}
	return count, nil
}

// mappedFont is the font at index of a collection read through mappedReader from data, the mapped
// file's bytes, or nil when Parse refuses it from the same bytes, so a fallback font is taken as a
// program's font is. x/image checks that every table lies inside the file only when it reads
// bytes, as through an io.ReaderAt it cannot know the file's length: a font cut shorter (a file
// being written over on disk) was refused by Parse and taken here. Parsing the same bytes again,
// through ReadMapped, touches the same few pages and copies nothing.
func mappedFont(collection *opentype.Collection, data []byte, index int) *opentype.Font {
	font, err := collection.Font(index)
	if err != nil {
		return nil
	}
	if !ReadMapped(func() { _, err = Parse(data, index) }) || err != nil {
		return nil
	}
	return font
}

// readWhole reads a file into the program's memory; there is nothing to release.
func readWhole(path string) (data []byte, release func(), err error) {
	data, err = os.ReadFile(path)
	if err != nil {
		return nil, func() {}, failure.Wrap(fileNotRead, path, err)
	}
	return data, func() {}, nil
}
