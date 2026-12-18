package fontfiles

import "github.com/akrck02/go-renderer/failure"

// fileNotRead is a font file that could not be opened or read, with the system's error under it.
var fileNotRead = failure.Define("fontfiles.file-not-read", "the font file could not be read")

// notAFont is bytes x/image does not read as a font, with its error under it.
var notAFont = failure.Define("fontfiles.not-a-font", "the file holds no font that can be read")

// fileChanged is what reading a mapped font file gives once its file was cut shorter on disk (see
// ReadMapped); x/image then reads no glyph, so it never reaches a program.
var fileChanged = failure.Define("fontfiles.file-changed", "the font file changed on disk while it was read")
