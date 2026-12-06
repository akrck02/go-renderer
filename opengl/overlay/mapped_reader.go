package overlay

import (
	"errors"
	"io"
)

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
