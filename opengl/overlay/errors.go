package overlay

import "github.com/akrck02/go-renderer/failure"

// FontNotRead is returned by NewPainter and NewMeasurer when one of the fonts (the default ones or
// those given in Fonts) is not a TrueType or OpenType font.
var FontNotRead = failure.Define("overlay.font-not-read", "a font could not be read")

// FontMissing is returned by NewPainter and NewMeasurer built with the ownfonts tag, which builds
// in no text font, when Fonts gives no Regular to draw text with.
var FontMissing = failure.Define("overlay.font-missing", "built with the ownfonts tag, the overlay needs Fonts.Regular")

// colourFontInvalid is a system's colour emoji font that cannot be read; the painter then draws
// emoji in black and white, so it never reaches a program.
var colourFontInvalid = failure.Define("overlay.colour-font-invalid", "the colour emoji font cannot be read")

// atlasFull is reported once, through Painter.Report, when a glyph or a picture finds no room in
// the atlas or the pictures image at the largest side the device takes; it is then not drawn.
var atlasFull = failure.Define("overlay.atlas-full", "the overlay's images are full at the device's largest texture: some text or pictures are not drawn")

// SystemFontNotFound is returned by SystemFonts when none of the system's interface fonts it knows
// is on this device; the Go fonts are still there to draw with.
var SystemFontNotFound = failure.Define("overlay.system-font-not-found", "the system's interface font is not on this device")

// fileChanged is what reading a mapped font file gives once its file was cut shorter on disk (see
// readMapped); x/image then reads no glyph, so it never reaches a program.
var fileChanged = failure.Define("overlay.font-file-changed", "the font file changed on disk while it was read")
