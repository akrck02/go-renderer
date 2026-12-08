package fontfiles

import "github.com/akrck02/go-renderer/failure"

// fileChanged is what reading a mapped font file gives once its file was cut shorter on disk (see
// ReadMapped); x/image then reads no glyph, so it never reaches a program.
var fileChanged = failure.Define("fontfiles.file-changed", "the font file changed on disk while it was read")
