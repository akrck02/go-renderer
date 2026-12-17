package overlay

import "github.com/akrck02/go-renderer/failure"

// FontNotRead is returned by NewPainter and NewMeasurer when one of the fonts is not a TrueType
// or OpenType font. It may be a default one or one given in Fonts.
var FontNotRead = failure.Define("overlay.font-not-read", "a font could not be read")

// FontMissing is returned by NewPainter and NewMeasurer when Fonts gives no Regular to draw text
// with, in a program built with the ownfonts tag. That tag builds in no text font.
var FontMissing = failure.Define("overlay.font-missing", "built with the ownfonts tag, the overlay needs Fonts.Regular")

// AtlasFull is reported once, through Painter.Report, when a glyph or a picture finds no room in
// the atlas or the pictures image at the largest side the device takes; it is then not drawn.
var AtlasFull = failure.Define("overlay.atlas-full", "the overlay's images are full at the device's largest texture: some text or pictures are not drawn")

// SystemFontNotFound is returned by SystemFonts when none of the system's interface fonts it knows
// is on this device. The Go fonts are still there to draw with.
var SystemFontNotFound = failure.Define("overlay.system-font-not-found", "the system's interface font is not on this device")

// GlyphTooLarge is reported once, through Painter.Report, when a font's glyph is far larger than
// the size it is drawn at (largestGlyphInEms), as only a broken or hostile font's is; it is not
// drawn, and the text around it keeps its place.
var GlyphTooLarge = failure.Define("overlay.glyph-too-large", "a font's glyph is far larger than the size it is drawn at: it is not drawn")

// Codes of the icons a frame asks for in vain, each reported once through Painter.Report with the
// icon's name in its details; the icon is not drawn.
var (
	// IconUnknown is a name that is no Lucide icon.
	IconUnknown = failure.Define("overlay.icon-unknown", "no icon has this name")
	// IconFontMissing is any icon in a program built with the ownicons tag that gives no
	// Fonts.Icons: there is no icon font to draw with. It is reported once for all icons.
	IconFontMissing = failure.Define("overlay.icon-font-missing", "no icon font: built with the ownicons tag, icons come only from Fonts.Icons")
	// IconNotInFont is a Lucide icon the icon font lacks: it holds a part of Lucide (the
	// smallfonts tag keeps lucide.SmallIcons).
	IconNotInFont = failure.Define("overlay.icon-not-in-font", "the icon font has no icon of this name: it holds a part of Lucide")
)
