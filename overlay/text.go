package overlay

import (
	"math"

	"github.com/akrck02/go-renderer/draw2d"
	"github.com/akrck02/go-renderer/internal/grapheme"
	"github.com/akrck02/go-renderer/overlay/lucide"
)

func (painter *listPainter) paintText(command *draw2d.Command, scale float32) {
	size, stretch := textSize(command.Size, scale)
	if size == 0 {
		return
	}
	face := faceForWeight(command.Weight)
	first, pen, baseline := len(painter.quads), command.Area.X*scale, pixels(command.Baseline, scale)
	reach := float32(size) * stretch * glyphReachInSizes
	if float32(baseline)+reach < float32(painter.frame.top) || float32(baseline)-reach > float32(painter.frame.bottom) || pen > float32(painter.frame.right) {
		return // a line above, below or right of the frame shows nothing
	}
	painter.paintLine(painter.runesOf(command.Text), face, size, stretch, pen, baseline, colourOf(command.Fill))
	painter.stretchQuads(first, pen, float32(baseline), stretch)
}

// largestGlyphSize is the largest size, in pixels, glyphs are drawn at into the atlas: larger
// text is drawn at it and stretched, a little softer at its edges, as a corner rounder than
// largestDiscRadius is. A glyph of a size no one sets otherwise fills gigabytes (a million pixels
// tall) or a device's whole atlas; one this size fits even the 3DS's, 1024 pixels a side.
const largestGlyphSize = 256

// textSize is the size in whole pixels a text of size, at a scale, is drawn at, and how much it is
// stretched from there (1 up to largestGlyphSize). A size of 0 or less, or not a number, is 0:
// such a text draws and measures nothing. Any size above 0 draws at least a pixel.
func textSize(size, scale float32) (int, float32) {
	wanted := float64(size) * float64(scale)
	if !(wanted > 0) || math.IsInf(wanted, 0) {
		return 0, 0
	}
	if wanted <= largestGlyphSize {
		return max(int(math.Round(wanted)), 1), 1
	}
	return largestGlyphSize, float32(wanted / largestGlyphSize)
}

// glyphReachInSizes is how far, in text sizes, a glyph may reach from its pen on the baseline: no
// letter of the faces drawn rises, falls or leans out further. Text further than this outside the
// frame shows nothing.
const glyphReachInSizes = 2

// paintLine draws a line of text from pen on the baseline, to be stretched from there by stretch
// (1 for none): its glyphs in colour, its emoji in their own colours, faded as the text is, and
// gives back the pen after it. Only the letters within reach of the frame make quads: the ones
// left of it only move the pen, and the line stops where it leaves the frame on the right, giving
// back the pen there. A line far longer than the frame (a pasted file, scrolled) would otherwise
// make a quad for every letter.
func (painter *atlasPainter) paintLine(text []rune, face faceName, size int, stretch, pen float32, baseline int, colour [4]float32) float32 {
	emojiColour := [4]float32{1, 1, 1, colour[3]}
	previous := noLetter
	var letterPen, letterAdvance float32 // where the last letter or emoji was drawn, for the marks over it
	reach := float32(size) * glyphReachInSizes
	firstPen := pen + (float32(painter.frame.left)-pen)/stretch - reach // the frame's left edge, before stretching
	lastPen := float32(painter.frame.right) + reach                     // stretched text only moves further right
	line := painter.fonts.lineFace(face, size)
	for index := range text {
		if pen > lastPen {
			return pen
		}
		drawn := painter.fonts.characterAt(text, index, line, previous)
		if !drawn.visible {
			continue
		}
		if drawn.mark { // over the letter before, which the next one still kerns against
			if letterPen >= firstPen {
				painter.paintMark(face, size, drawn.character, letterPen, letterAdvance, baseline, colour)
			}
			continue
		}
		previous = drawn.letter()
		if drawn.emoji != nil {
			if pen >= firstPen {
				painter.paintEmoji(drawn.emoji, int(math.Round(float64(pen))), baseline, emojiColour)
			}
			letterPen, letterAdvance = pen, drawn.emoji.advance
			pen += drawn.emoji.advance
			continue
		}
		pen += drawn.kerning
		letterPen, letterAdvance = pen, painter.paintLetter(line, drawn.character, pen >= firstPen, pen, baseline, colour)
		pen += letterAdvance
	}
	return pen
}

// paintLetter draws a letter of a line's face at pen when it is shown, and gives back how far it
// moves the pen either way: the font measures a letter that is not shown, which costs no room in
// the atlas.
func (painter *atlasPainter) paintLetter(line *lineFace, character rune, shown bool, pen float32, baseline int, colour [4]float32) float32 {
	if !shown {
		return painter.fonts.advance(line.name, line.size, character)
	}
	entry := line.glyph(painter.atlas, painter.fonts, character)
	return painter.placeGlyph(entry, int(math.Round(float64(pen))), baseline, colour).Advance
}

// paintMark draws a combining mark over the letter drawn at letterPen, letterAdvance wide. A mark
// with an advance of its own (the Go fonts' accents are spacing glyphs) is centred over the letter;
// one without is drawn at the letter's end, where its font places it itself, as fonts expect.
func (painter *atlasPainter) paintMark(face faceName, size int, mark rune, letterPen, letterAdvance float32, baseline int, colour [4]float32) {
	markAdvance := painter.fonts.advance(face, size, mark)
	pen := letterPen + letterAdvance
	if markAdvance > 0 {
		pen = letterPen + (letterAdvance-markAdvance)/2
	}
	painter.paintGlyph(face, size, mark, int(math.Round(float64(pen))), baseline, colour)
}

// paintEmoji draws an emoji's picture with its left edge and top placed from the pen on the
// baseline, as a glyph's would be.
func (painter *atlasPainter) paintEmoji(emoji *emojiGlyph, pen, baseline int, colour [4]float32) {
	bounds, found := painter.pictures.bounds(emoji.picture)
	if !found {
		return
	}
	left := pen + int(math.Round(float64(emoji.left)))
	top := baseline - int(math.Round(float64(emoji.top)))
	area := rectangle{left, top, left + emoji.pixelWidth, top + emoji.pixelHeight}
	first := len(painter.quads)
	painter.paintFill(area, 0, colour)
	painter.pictureQuads(first, area, [4]float32{float32(bounds.Min.X), float32(bounds.Min.Y), float32(bounds.Max.X), float32(bounds.Max.Y)})
}

func faceForWeight(weight draw2d.Weight) faceName {
	switch weight {
	case draw2d.Medium:
		return textFace
	case draw2d.Bold:
		return strongFace
	case draw2d.Mono:
		return monoFace
	default:
		return regularFace
	}
}

// Measurer measures text the way the painter draws it, without an atlas or a graphics context. So
// an interface library can lay out its controls before the frame is drawn. It implements
// draw2d.Measurer.
type Measurer struct {
	fonts *fonts
	runes []rune // the characters of the text measured last, kept to be filled again
}

// NewMeasurer reads the fonts (Fonts{} for the default ones). Give it the fonts the painter draws
// with, so what is measured is what is drawn.
func NewMeasurer(chosen Fonts) (*Measurer, error) {
	loaded, err := loadFonts(chosen)
	if err != nil {
		return nil, err
	}
	return &Measurer{fonts: loaded}, nil
}

// MeasureText measures a line at a size in layout pixels on a screen of a density (see
// draw2d.Measurer). A character the font lacks is measured in the system's font that has it
// (Fonts.Folders), or as a question mark, as it is drawn.
func (measurer *Measurer) MeasureText(text string, size float32, weight draw2d.Weight, scale float32) draw2d.TextMetrics {
	if scale <= 0 {
		scale = 1
	}
	pixelSize, stretch := textSize(size, scale)
	face := faceForWeight(weight)
	if pixelSize == 0 || measurer.fonts.face(face, pixelSize) == nil {
		return draw2d.TextMetrics{}
	}
	measurer.runes = appendRunes(measurer.runes[:0], text)
	width := measurer.fonts.lineWidth(measurer.runes, face, pixelSize)
	metrics := measurer.fonts.metrics(face, pixelSize)
	stretch /= scale // measured at the size drawn, given in layout pixels at the size asked
	return draw2d.TextMetrics{Width: width * stretch, Ascent: metrics.ascent * stretch, Descent: metrics.descent * stretch}
}

// HasIcon tells whether an icon of this name is drawn: a name of Lucide's that the icon font has
// (the whole Lucide, the smallfonts tag's SmallIcons, or the part given in Fonts.Icons).
func (measurer *Measurer) HasIcon(name string) bool {
	character, found := lucide.Codepoint(name)
	return found && measurer.fonts.drawsIcon(character)
}

// runesOf is a text's characters in a slice the painter keeps: valid until the next call.
func (painter *listPainter) runesOf(text string) []rune {
	painter.runes = appendRunes(painter.runes[:0], text)
	return painter.runes
}

// appendRunes appends a text's characters to a slice, which, kept and filled again, makes a text
// cost no allocation once a longer one has been seen. A letter and an accent written apart are
// appended as one character when Unicode has it (grapheme.Composed): the fonts hold «é» whole
// more often than a combining acute, and measuring, painting and cutting to fit all read the
// text through here. The marks after a letter, its own among them, are put in Unicode's canonical
// order first. Each composes unless a mark of the same class stays between, as NFC does. An
// accent joins only a letter of the same text, not what into held before.
func appendRunes(into []rune, text string) []rune {
	letter := -1 // where the letter the marks after it may join is; none before the text's first
	for _, character := range text {
		if grapheme.CombiningClass(character) != 0 {
			into = append(into, character)
			continue
		}
		into = composeMarks(into, letter)
		if letter >= 0 && letter == len(into)-1 { // the letter took every mark: a spacing mark may join it too
			if composed, found := grapheme.Composed(into[letter], character); found {
				into[letter] = composed
				continue
			}
		}
		letter = len(into)
		into = append(into, character)
	}
	return composeMarks(into, letter)
}

// composeMarks puts the marks after into[letter] in canonical order and joins each to the letter
// that Unicode composes with it, keeping the rest in order. A mark is blocked from the letter by
// a kept mark of the same class, as NFC blocks it. No letter (-1) leaves into as it is.
func composeMarks(into []rune, letter int) []rune {
	if letter < 0 {
		return into
	}
	if len(into) > letter+1 { // marks follow: they may go among the letter's own
		into = decomposeLetter(into, letter)
	}
	marks := into[letter+1:]
	orderCanonically(marks)
	kept := letter + 1
	var keptClass uint8 // the class of the last mark kept, 0 while none is
	for _, mark := range marks {
		class := grapheme.CombiningClass(mark)
		if keptClass < class {
			if composed, found := grapheme.Composed(into[letter], mark); found {
				into[letter] = composed
				continue
			}
		}
		into[kept] = mark // kept never passes the mark being read
		kept++
		keptClass = class
	}
	return into[:kept]
}

// decomposeLetter writes into[letter] as its letter followed by its marks (ệ as e, U+0323 and
// U+0302), as NFC does first, so the marks typed after it are ordered among them. A spacing mark
// (class 0) stays composed: NFC would compose it back at once. It allocates only when into is full.
func decomposeLetter(into []rune, letter int) []rune {
	for {
		base, mark, found := grapheme.Decomposed(into[letter])
		if !found || grapheme.CombiningClass(mark) == 0 {
			return into
		}
		into = append(into, 0) // room for the mark, in a slice kept from text to text
		copy(into[letter+2:], into[letter+1:])
		into[letter], into[letter+1] = base, mark
	}
}

// orderCanonically sorts marks by their combining class, keeping marks of one class in the order
// they were written: Unicode's canonical ordering. Marks are few, so an insertion sort does.
func orderCanonically(marks []rune) {
	for index := 1; index < len(marks); index++ {
		for at := index; at > 0 && grapheme.CombiningClass(marks[at-1]) > grapheme.CombiningClass(marks[at]); at-- {
			marks[at-1], marks[at] = marks[at], marks[at-1]
		}
	}
}

// isASCII tells whether a text is plain ASCII, without looking at it character by character.
func isASCII(text string) bool {
	for index := 0; index < len(text); index++ {
		if text[index] >= 0x80 {
			return false
		}
	}
	return true
}
