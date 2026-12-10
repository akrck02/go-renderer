package overlay

import (
	"math"

	"github.com/akrck02/go-renderer/internal/grapheme"
	"golang.org/x/image/font"
	"golang.org/x/image/math/fixed"
)

// asciiCharacters is how many characters a lineFace keeps: the ASCII ones, in which most of an
// interface's text is written.
const asciiCharacters = 128

// lineFace is what a face at a size keeps for the lines written in it, looked up once a line
// rather than once a character: the face itself, and for each ASCII character asked about its
// own glyph's advance (and whether the face has one) and its atlas entry, so the characters most
// text is written in cost no map lookup or font search each.
type lineFace struct {
	name faceName
	size int
	face font.Face // nil for the icon font, when there is none

	measured [asciiCharacters]bool // whether own and advance were asked of the font
	own      [asciiCharacters]bool
	advance  [asciiCharacters]float32 // pixels

	// placed are the atlas entries, made when the face is first drawn in: a Measurer, which
	// never draws, keeps none
	placed *placedGlyphs
}

// placedGlyphs are a face's ASCII glyphs' atlas entries, for the characters drawn.
type placedGlyphs struct {
	// emptied is the atlas's count of times it was emptied when the entries were kept: they
	// are stale once it changes. A painter's fonts draw into its one atlas.
	emptied int
	known   [asciiCharacters]bool
	entries [asciiCharacters]atlasEntry
}

// lineFace returns what a face at a size keeps, for a line of text written in it.
func (loaded *fonts) lineFace(name faceName, size int) *lineFace {
	key := faceKey{name, size}
	if line, found := loaded.lines[key]; found {
		return line
	}
	line := &lineFace{name: name, size: size, face: loaded.face(name, size)}
	loaded.lines[key] = line
	return line
}

// ownAdvance is ownAdvance in the line's face, kept for an ASCII character.
func (line *lineFace) ownAdvance(character rune) (float32, bool) {
	if character < 0 || character >= asciiCharacters {
		return ownAdvance(line.face, character)
	}
	if !line.measured[character] {
		line.advance[character], line.own[character] = ownAdvance(line.face, character)
		line.measured[character] = true
	}
	return line.advance[character], line.own[character]
}

// glyph is the atlas entry of a character in the line's face, drawing it into the atlas the
// first time, as Atlas.glyph does. What was kept is let go when the atlas has been emptied since;
// a character outside ASCII is looked up in the atlas itself.
func (line *lineFace) glyph(atlas *Atlas, loaded *fonts, character rune) atlasEntry {
	if character < 0 || character >= asciiCharacters {
		return atlas.glyph(loaded, line.name, line.size, character)
	}
	if line.placed == nil {
		line.placed = &placedGlyphs{emptied: atlas.emptied}
	}
	placed := line.placed
	if placed.emptied != atlas.emptied {
		placed.known, placed.emptied = [asciiCharacters]bool{}, atlas.emptied
	}
	if !placed.known[character] {
		placed.entries[character] = atlas.glyph(loaded, line.name, line.size, character)
		placed.known[character] = true
	}
	return placed.entries[character]
}

// noLetter stands for no letter before the first, or before one after an emoji or a character
// from another font: nothing to kern against.
const noLetter rune = -1

// lineCharacter is what a line of text draws for one of its characters: an emoji's picture, or a
// glyph (a question mark when no font has the character) moved by its kerning.
type lineCharacter struct {
	emoji     *emojiGlyph // nil for a glyph
	character rune
	kerning   float32
	own       bool    // drawn by the face itself, not a system font
	advance   float32 // the face's advance for the glyph, in pixels, when own: asked with own, once
	visible   bool    // false for a character that draws nothing, as a variation selector
	mark      bool    // a combining mark (an accent written apart): no width, drawn over the letter before
}

// characterAt is what text[index] draws after the letter previous (noLetter for none), in a line's
// face. Measuring and drawing both walk a line with it, so a line is as wide as it is drawn.
func (loaded *fonts) characterAt(text []rune, index int, line *lineFace, previous rune) lineCharacter {
	name, size := line.name, line.size
	character := asSpace(text[index])
	if invisible(character) {
		return lineCharacter{}
	}
	if grapheme.IsMark(character) {
		if !loaded.hasGlyph(name, size, character) {
			return lineCharacter{} // a question mark over a letter would hide it
		}
		return lineCharacter{character: character, visible: true, mark: true}
	}
	if emoji, coloured := loaded.colourFor(name, size, character, presentationAt(text, index)); coloured {
		return lineCharacter{emoji: emoji, visible: true}
	}
	advance, own := line.ownAdvance(character)
	if !own && !loaded.hasGlyph(name, size, character) {
		character = '?'
		advance, own = line.ownAdvance(character)
	}
	return lineCharacter{character: character, kerning: loaded.kerningIn(line.face, name, previous, character, own),
		own: own, advance: advance, visible: true}
}

// letter is what the next character kerns against: nothing after an emoji or a character from
// another font.
func (drawn lineCharacter) letter() rune {
	if !drawn.own { // an emoji is not a glyph of the face either
		return noLetter
	}
	return drawn.character
}

// lineWidth is a line's width in pixels, as paintLine draws it.
func (loaded *fonts) lineWidth(text []rune, name faceName, size int) float32 {
	width, previous, line := float32(0), noLetter, loaded.lineFace(name, size)
	for index := range text {
		drawn := loaded.characterAt(text, index, line, previous)
		width += loaded.widthOf(drawn, name, size)
		previous = drawn.letterAfter(previous)
	}
	return width
}

// widthOf is how far a character drawn in a line moves the pen: nothing for a mark or a character
// that draws nothing.
func (loaded *fonts) widthOf(drawn lineCharacter, name faceName, size int) float32 {
	switch {
	case !drawn.visible || drawn.mark:
		return 0
	case drawn.emoji != nil:
		return drawn.emoji.advance
	case drawn.own:
		return drawn.kerning + drawn.advance
	}
	return drawn.kerning + loaded.advance(name, size, drawn.character)
}

// letterAfter is what the next character kerns against, previous being what this one did: a mark
// or a character that draws nothing leaves the letter before it.
func (drawn lineCharacter) letterAfter(previous rune) rune {
	if !drawn.visible || drawn.mark {
		return previous
	}
	return drawn.letter()
}

// advance is how far a character moves the pen, in pixels, in the face that draws it: nothing
// when no face has it, as ownAdvance says.
func (loaded *fonts) advance(name faceName, size int, character rune) float32 {
	advance, _ := ownAdvance(loaded.faceFor(name, size, character), character)
	return advance
}

// ownAdvance is how far a face's own glyph for character moves the pen, in pixels, and whether
// the face has one (false for a nil face). A glyph the face lacks moves it nothing, as the atlas
// draws it (rasteriseGlyph): the font gives its .notdef's advance, but the .notdef is not drawn.
// Every width measured asks its advance here, so measuring and drawing agree.
func ownAdvance(face font.Face, character rune) (float32, bool) {
	if face == nil {
		return 0, false
	}
	advance, own := face.GlyphAdvance(character)
	if !own {
		return 0, false
	}
	return toPixels(advance), true
}

// roundPixel is a length rounded to the nearest whole pixel.
func roundPixel(value fixed.Int26_6) float32 { return float32(math.Round(float64(toPixels(value)))) }

// ellipsis ends a text cut to fit.
const ellipsis = '…'

// fitText cuts a text so it fits a width, ending it with an ellipsis, and appends it to into,
// which it returns with the fitted text's width in pixels: the fitted text is what follows into's
// old length. Text is laid out every
// frame, so the caller passes the same slice back and fitting allocates nothing once it is large
// enough. Most texts fit whole, so it measures the line first and returns it as it is when it
// fits; only a text too long is walked again, keeping a running width and the last place a cut
// with an ellipsis still fits. Its characters are read as painted text's are (appendRunes, which
// joins a letter and its accent), and it cuts only between grapheme clusters, so a flag, a letter
// and its accents or an emoji sequence stay whole.
func (loaded *fonts) fitText(into []rune, text string, name faceName, size, maximumWidth int) ([]rune, float32) {
	start := len(into)
	into = appendRunes(into, text)
	width := loaded.lineWidth(into[start:], name, size)
	if maximumWidth <= 0 || fits(width, maximumWidth) {
		return into, width
	}
	into = loaded.cutToFit(into, start, name, size, maximumWidth)
	return into, loaded.lineWidth(into[start:], name, size)
}

// cutToFit cuts the text that follows into[:start] at the last cluster where it still fits
// maximumWidth with an ellipsis after it, and puts the ellipsis there.
func (loaded *fonts) cutToFit(into []rune, start int, name faceName, size, maximumWidth int) []rune {
	characters := into[start:]
	width, previous, line := float32(0), noLetter, loaded.lineFace(name, size)
	cut, regionalRun := 0, 0
	for index := range characters {
		if startsCluster(characters, index, regionalRun) && fits(width+loaded.ellipsisWidth(name, size, previous), maximumWidth) {
			cut = index
		}
		regionalRun = grapheme.RegionalRunAfter(characters[index], regionalRun)
		drawn := loaded.characterAt(characters, index, line, previous)
		width += loaded.widthOf(drawn, name, size)
		previous = drawn.letterAfter(previous)
		if !fits(width, maximumWidth) {
			characters[cut] = ellipsis // no later cut can fit: the width only grows
			return into[:start+cut+1]
		}
	}
	return into
}

// zeroWidthJoiner joins the emoji on either side of it into one (a family, a profession).
const zeroWidthJoiner = grapheme.ZeroWidthJoiner

// startsCluster tells whether a text may be cut before text[index]: not inside a grapheme
// cluster, as package grapheme tells them, with the overlay's own choices: a tab or a line break
// is cut before as a space, and what is not drawn (invisible) joins the character before it.
// regionalRun is how many regional indicators come right before it: a flag is two, so an odd run
// is half a flag.
func startsCluster(text []rune, index, regionalRun int) bool {
	if index == 0 {
		return true
	}
	character := asSpace(text[index]) // a tab or a line break is drawn as a space, and cut before as one
	previous := text[index-1]
	if previous == zeroWidthJoiner || joinsPrevious(character) || grapheme.EndsConjunct(text, index) ||
		grapheme.PrependsTo(previous, text[index]) || grapheme.HangulJoins(previous, character) {
		return false
	}
	return !grapheme.IsRegionalIndicator(character) || regionalRun%2 == 0
}

// joinsPrevious tells a character that belongs to the cluster of the one before it, whatever that
// is: a mark over it or beside it, an invisible selector or joiner, or a skin tone for an emoji.
func joinsPrevious(character rune) bool {
	return grapheme.IsMark(character) || grapheme.IsSpacingMark(character) || invisible(character) ||
		grapheme.IsSkinTone(character)
}

// fits tells whether a width, rounded up to whole pixels as a pill is sized, fits a maximum.
func fits(width float32, maximumWidth int) bool {
	return int(math.Ceil(float64(width))) <= maximumWidth
}

// ellipsisText is the ellipsis alone, as a line to measure.
var ellipsisText = []rune{ellipsis}

// ellipsisWidth is how much an ellipsis after the letter previous widens a line: as much as it
// is drawn, a question mark or nothing in a font without one.
func (loaded *fonts) ellipsisWidth(name faceName, size int, previous rune) float32 {
	line := loaded.lineFace(name, size)
	return loaded.widthOf(loaded.characterAt(ellipsisText, 0, line, previous), name, size)
}

// kerningIn is how much closer, or further, character sits to the letter before it in a face, as
// the font asks and browsers do («AV», «To»). Letters from different fonts are not kerned: previous
// is a letter the face draws itself, or noLetter, as lineCharacter.letter gives, and own tells
// whether the face draws character itself.
func (loaded *fonts) kerningIn(face font.Face, name faceName, previous, character rune, own bool) float32 {
	if previous == noLetter || name == iconFace || !own || !loaded.kerningFaces.has(name) {
		return 0
	}
	return toPixels(face.Kern(previous, character))
}
