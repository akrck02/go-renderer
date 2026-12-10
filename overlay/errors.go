package overlay

import "github.com/akrck02/go-renderer/failure"

// FontNotRead is returned by NewPainter and NewMeasurer when one of the fonts (the default ones or
// those given in Fonts) is not a TrueType or OpenType font.
var FontNotRead = failure.Define("overlay.font-not-read", "a font could not be read")

// FontMissing is returned by NewPainter and NewMeasurer, in a program built with the ownfonts tag
// (which builds in no text font), when Fonts gives no Regular to draw text with.
var FontMissing = failure.Define("overlay.font-missing", "built with the ownfonts tag, the overlay needs Fonts.Regular")

// atlasFull is reported once, through Painter.Report, when a glyph or a picture finds no room in
// the atlas or the pictures image at the largest side the device takes; it is then not drawn.
var atlasFull = failure.Define("overlay.atlas-full", "the overlay's images are full at the device's largest texture: some text or pictures are not drawn")

// SystemFontNotFound is returned by SystemFonts when none of the system's interface fonts it knows
// is on this device; the Go fonts are still there to draw with.
var SystemFontNotFound = failure.Define("overlay.system-font-not-found", "the system's interface font is not on this device")

// glyphTooLarge is reported once, through Painter.Report, when a font's glyph is far larger than
// the size it is drawn at (largestGlyphInEms), as only a broken or hostile font's is; it is not
// drawn, and the text around it keeps its place.
var glyphTooLarge = failure.Define("overlay.glyph-too-large", "a font's glyph is far larger than the size it is drawn at: it is not drawn")
