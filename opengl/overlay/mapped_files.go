package overlay

import (
	"errors"
	"io"
	"os"
)

// Font files are mapped where the system shares them (mapFile), and read through readMapped, which
// turns a fault on a page gone from a file cut shorter into an error. This file holds what every
// system shares; mapped_files_unix.go maps, mapped_files_other.go reads whole.

// fileChanged is what reading a mapped font file gives once its file was cut shorter on disk.
var fileChanged = errors.New("overlay: the font file changed on disk while it was read")

// mappedReader reads a mapped font file's bytes for x/image (opentype.ParseCollectionReaderAt),
// copying each piece through readMapped: a font of the system's, which any program may write over,
// then draws nothing for a glyph whose page is gone, rather than ending the program.
type mappedReader []byte

// ReadAt copies the file's bytes from offset into into, as io.ReaderAt does.
func (data mappedReader) ReadAt(into []byte, offset int64) (count int, err error) {
	if offset < 0 || offset >= int64(len(data)) {
		return 0, io.EOF
	}
	if !readMapped(func() { count = copy(into, data[offset:]) }) {
		return 0, fileChanged
	}
	if count < len(into) {
		return count, io.EOF
	}
	return count, nil
}

// readWhole reads a file into the program's memory; there is nothing to release.
func readWhole(path string) (data []byte, release func(), err error) {
	data, err = os.ReadFile(path)
	return data, func() {}, err
}
