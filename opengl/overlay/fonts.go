package overlay

import (
	"bytes"
	"encoding/binary"
	"image"
	"image/draw"
	"math"
	"strconv"
	"unicode"

	"github.com/akrck02/go-renderer/failure"
	"github.com/akrck02/go-renderer/opengl/overlay/lucide"
	"golang.org/x/image/font"
	"golang.org/x/image/font/opentype"
	"golang.org/x/image/math/fixed"
)

// faceName says which font a text is written in.
type faceName int

const (
	textFace    faceName = iota // Go Medium: labels, badges, notices
	strongFace                  // Go Bold: the first line of the header
	iconFace                    // Lucide: icons
	regularFace                 // Go Regular: body text of drawings (interfaces)
	monoFace                    // Go Mono Bold: codes and keys (draw2d.Mono)
	displayFace                 // the display font, else the labels': a theme's titles (scene.Label.Display)
)

// Fonts are what a Painter or a Measurer draws text with: the TrueType or OpenType fonts, one per
// weight, and where the system's fonts are, for the characters they lack. The zero value is the
// default: the Go fonts and the system's usual folders. Built with the ownfonts tag, which embeds
// no text font, Regular must be given, and each other weight left empty is drawn with it.
type Fonts struct {
	// Regular, Medium, Bold and Mono are a font file's bytes each; an empty one keeps the Go font
	// of that weight. A Bold that is the Regular's own file (a variable font, which holds every
	// weight) is drawn as a made-up bold, its strokes widened. Display is a decorative font for the labels that ask for it
	// (scene.Label.Display); an empty one writes them in the labels' own font (Medium).
	Regular, Medium, Bold, Mono, Display []byte
	// Icons is an icon font with Lucide's characters (lucide.ttf, or a part of it); an empty one
	// keeps the built-in Lucide, or, built with the ownicons tag, draws no icons.
	Icons []byte
	// Folders are where the system's fonts and colour emoji are looked for, for characters the
	// fonts lack. nil is DefaultFontFolders(); an empty, non-nil list looks nowhere, and such
	// characters are drawn as a question mark, unless UseSystemEmoji has a drawer for them. In
	// a browser the emoji come from the browser itself, and Folders is not looked in for them.
	Folders []string
	// regularIndex, mediumIndex, boldIndex and monoIndex say which font of a collection file
	// (.ttc, several fonts in one) the desktop's fonts are, as fontconfig names them; a program's
	// own collection is drawn with its first font.
	regularIndex, mediumIndex, boldIndex, monoIndex int
}

// folders returns the folders to look for system fonts in.
func (chosen Fonts) folders() []string {
	if chosen.Folders == nil {
		return DefaultFontFolders()
	}
	return chosen.Folders
}

// fontFiles are the files of the fonts a Fonts left empty draws with (defaultFonts): the whole Go
// fonts; built with the smallfonts tag, their Latin-1 part (see smallfonts/cut.go); built with the
// ownfonts tag, none, for a program that brings its own and should not carry these.
type fontFiles struct{ regular, medium, bold, mono []byte }

// fontSource is a font file's bytes and which of its fonts to draw with: its place in a
// collection (.ttc), 0 for a file that holds one font.
type fontSource struct {
	data  []byte
	index int
}

// firstGiven is the first font of the list whose file is not empty: the one a program chose, else
// the built-in one, else, built with the ownfonts tag, the program's Regular.
func firstGiven(sources ...fontSource) fontSource {
	for _, source := range sources {
		if len(source.data) > 0 {
			return source
		}
	}
	return fontSource{}
}

// parseFont reads the font a source names: the file's only font, or the one at its index in a
// collection.
func parseFont(source fontSource) (*opentype.Font, error) {
	collection, err := opentype.ParseCollection(source.data)
	if err != nil {
		return nil, err
	}
	return collection.Font(source.index)
}

// fonts parses the embedded fonts once and keeps a face for every size asked for.
type fonts struct {
	parsed map[faceName]*opentype.Font
	faces  map[faceKey]font.Face
	// measures are each face's vertical measures, worked out once
	measures map[faceKey]faceMetrics
	// lines are, for each face and size a line was written in, what it keeps of its face
	lines map[faceKey]*lineFace
	// fallbackFaces are faces of the system's fonts, for characters the program's fonts lack
	fallbackFaces map[fallbackKey]font.Face
	// system and emoji are the system's fonts and colour emoji in the chosen folders, shared with
	// every painter and measurer that looks in the same folders
	system *fallbackFonts
	emoji  *emojiFont
	// boldMadeUp tells that the bold is the regular font's own file, a variable font's: x/image
	// draws only its default weight, so the strong face is emboldened by hand
	boldMadeUp bool
	// iconsDrawn tells, for each icon character asked about, whether the icon font has it: the
	// cut Lucide of the smallfonts tag, or a part of it a program gave, lacks the others
	iconsDrawn map[rune]bool
	// kerningFaces are the faces whose font has kerning pairs; the Go fonts have none, so a line
	// in them never asks the font about a pair of letters
	kerningFaces faceSet
}

// faceSet is a set of faces, one bit for each.
type faceSet uint

// with is the set with a face added.
func (set faceSet) with(name faceName) faceSet { return set | 1<<name }

// has tells whether a face is in the set.
func (set faceSet) has(name faceName) bool { return set&(1<<name) != 0 }

// hasKerning tells whether a font has a table of kerning pairs (kern) or of glyph positions
// (GPOS, where newer fonts keep them), from its table directory: a list of four-letter tags after
// a twelve-byte header. A font whose directory cannot be read is taken to have one.
func hasKerning(source fontSource) bool {
	const headerSize, recordSize, tagSize = 12, 16, 4
	directory, found := directoryOf(source)
	if !found || len(source.data) < directory+headerSize {
		return true
	}
	tables := int(binary.BigEndian.Uint16(source.data[directory+4 : directory+6]))
	if len(source.data) < directory+headerSize+tables*recordSize {
		return true
	}
	data := source.data[directory:]
	for index := range tables {
		start := headerSize + index*recordSize
		if tag := string(data[start : start+tagSize]); tag == "kern" || tag == "GPOS" {
			return true
		}
	}
	return false
}

// collectionTag starts a collection file, whose header lists where each font's table directory
// is: four bytes each, after a twelve-byte header.
const collectionTag = "ttcf"

// directoryOf is where a font's table directory starts in its file: at the start of a file of one
// font, else where the collection's header says. found is false for a header too short to say.
func directoryOf(source fontSource) (offset int, found bool) {
	const headerSize, offsetSize = 12, 4
	if len(source.data) < headerSize || string(source.data[:len(collectionTag)]) != collectionTag {
		return 0, true
	}
	at := headerSize + source.index*offsetSize
	if source.index < 0 || len(source.data) < at+offsetSize {
		return 0, false
	}
	return int(binary.BigEndian.Uint32(source.data[at:])), true
}

type fallbackKey struct {
	font *opentype.Font
	size int
}

type faceKey struct {
	name faceName
	size int
}

func loadFonts(chosen Fonts) (*fonts, error) {
	regular := firstGiven(fontSource{chosen.Regular, chosen.regularIndex}, fontSource{data: defaultFonts.regular})
	if regular.data == nil {
		return nil, FontMissing
	}
	medium := firstGiven(fontSource{chosen.Medium, chosen.mediumIndex}, fontSource{data: defaultFonts.medium}, regular)
	bold := firstGiven(fontSource{chosen.Bold, chosen.boldIndex}, fontSource{data: defaultFonts.bold}, regular)
	sources := map[faceName]fontSource{textFace: medium, strongFace: bold,
		iconFace: firstGiven(fontSource{data: chosen.Icons}, fontSource{data: lucide.Font()}), regularFace: regular,
		monoFace:    firstGiven(fontSource{chosen.Mono, chosen.monoIndex}, fontSource{data: defaultFonts.mono}, regular),
		displayFace: firstGiven(fontSource{data: chosen.Display}, medium)}
	system, emoji := systemFontsIn(chosen.folders())
	loaded := &fonts{parsed: map[faceName]*opentype.Font{}, faces: map[faceKey]font.Face{}, measures: map[faceKey]faceMetrics{}, lines: map[faceKey]*lineFace{}, fallbackFaces: map[fallbackKey]font.Face{},
		system: system, emoji: emoji, boldMadeUp: bytes.Equal(bold.data, regular.data) && bold.index == regular.index, iconsDrawn: map[rune]bool{}}
	for name, source := range sources {
		if source.data == nil {
			continue // no icon font: built with the ownicons tag, and none given
		}
		parsed, err := parseFont(source)
		if err != nil {
			return nil, failure.Wrap(FontNotRead, "face "+strconv.Itoa(int(name)), err)
		}
		loaded.parsed[name] = parsed
		if hasKerning(source) {
			loaded.kerningFaces = loaded.kerningFaces.with(name)
		}
	}
	return loaded, nil
}

// face returns a font at a size in pixels. Text is hinted to the pixel grid up and down, so its
// lines stay crisp at small sizes, but not across: letters keep their own widths, as a browser's
// do, so a word is as wide here as on a web page. Icons are not hinted, so their strokes keep
// their drawn proportions.
func (loaded *fonts) face(name faceName, size int) font.Face {
	key := faceKey{name, size}
	if face, found := loaded.faces[key]; found {
		return face
	}
	if loaded.parsed[name] == nil { // the icon font, when there is none
		return nil
	}
	hinting := font.HintingVertical
	if name == iconFace {
		hinting = font.HintingNone
	}
	face, err := opentype.NewFace(loaded.parsed[name], &opentype.FaceOptions{Size: float64(size), DPI: 72, Hinting: hinting})
	if err != nil {
		// a parsed font accepts any positive size, so this only happens for a size of zero
		return nil
	}
	if name == strongFace && loaded.boldMadeUp {
		face = newEmboldened(face, size)
	}
	loaded.faces[key] = face
	return face
}

// faceFor returns the face that draws a character: the font's own, or, for a character it lacks,
// one of the system's fonts at the same size (not for icons). It is nil when none has it.
func (loaded *fonts) faceFor(name faceName, size int, character rune) font.Face {
	face := loaded.face(name, size)
	if face == nil {
		return nil
	}
	if _, found := face.GlyphAdvance(character); found || name == iconFace {
		return face
	}
	system := loaded.system.fontFor(character)
	if system == nil {
		return face
	}
	key := fallbackKey{system, size}
	if fallback, made := loaded.fallbackFaces[key]; made {
		return fallback
	}
	fallback, err := opentype.NewFace(system, &opentype.FaceOptions{Size: float64(size), DPI: 72, Hinting: font.HintingFull})
	if err != nil {
		return face
	}
	loaded.fallbackFaces[key] = fallback
	return fallback
}

// colourFor returns the system's colour picture of an emoji, when it is drawn as one: an emoji by
// default (a face, a pictograph), or one asked for as an emoji (followed by U+FE0F), before any
// outline of it; another character only when no font has an outline of it. Icons never are.
func (loaded *fonts) colourFor(name faceName, size int, character rune, asked bool) (*emojiGlyph, bool) {
	if name == iconFace || (character < 0x2000 && !asked) {
		return nil, false // the common case, at no cost
	}
	if !asked && !emojiFirst(character) {
		face := loaded.faceFor(name, size, character)
		if face == nil {
			return nil, false
		}
		if _, drawn := face.GlyphAdvance(character); drawn {
			return nil, false
		}
	}
	return loaded.emoji.glyph(character, size)
}

// faceMetrics are the vertical measures of a face, in pixels.
type faceMetrics struct {
	ascent, descent, capHeight float32
}

// metrics are a face's vertical measures as a browser takes them: the font's own ascent and
// descent at this size, each rounded to the nearest pixel, so a line of text is as tall here as
// on a web page in the same font. (Hinting would round both up, a pixel taller.)
func (loaded *fonts) metrics(name faceName, size int) faceMetrics {
	key := faceKey{name, size}
	if measures, found := loaded.measures[key]; found {
		return measures
	}
	parsed := loaded.parsed[name]
	if parsed == nil || size <= 0 {
		return faceMetrics{}
	}
	measures, err := parsed.Metrics(nil, fixed.I(size), font.HintingNone)
	if err != nil {
		// a parsed font measures any positive size; keep the zero measures if it does not
		return faceMetrics{}
	}
	capHeight := toPixels(measures.CapHeight)
	if capHeight <= 0 {
		capHeight = toPixels(measures.Ascent) * 0.7
	}
	rounded := faceMetrics{ascent: roundPixel(measures.Ascent), descent: roundPixel(measures.Descent), capHeight: capHeight}
	loaded.measures[key] = rounded
	return rounded
}

// noLetter stands for no letter before the first, or before one after an emoji or a character
// from another font: nothing to kern against.
const noLetter rune = -1

// kerning is how much closer, or further, character sits to the letter before it in a face, as
// the font asks and browsers do («AV», «To»). Letters from different fonts are not kerned:
// previous is a letter the face draws itself, or noLetter, as lineCharacter.letter gives.
func (loaded *fonts) kerning(name faceName, size int, previous, character rune) float32 {
	face := loaded.face(name, size)
	return loaded.kerningIn(face, name, previous, character, face != nil && loaded.hasOwnGlyph(face, character))
}

// kerningIn is kerning with the face already looked up and whether it draws character itself
// (own) already known, as a line drawing each character has them.
func (loaded *fonts) kerningIn(face font.Face, name faceName, previous, character rune, own bool) float32 {
	if previous == noLetter || name == iconFace || !own || !loaded.kerningFaces.has(name) {
		return 0
	}
	return toPixels(face.Kern(previous, character))
}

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
	if isMark(character) {
		if !loaded.hasGlyph(name, size, character) {
			return lineCharacter{} // a question mark over a letter would hide it
		}
		return lineCharacter{character: character, visible: true, mark: true}
	}
	if emoji, coloured := loaded.colourFor(name, size, character, askedAsEmoji(text, index)); coloured {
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

// lineWidth is a line's width in pixels, as Painter.paintLine draws it.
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

// advance is how far a character moves the pen, in pixels, in the face that draws it.
func (loaded *fonts) advance(name faceName, size int, character rune) float32 {
	face := loaded.faceFor(name, size, character)
	if face == nil {
		return 0
	}
	advance, _ := face.GlyphAdvance(character) // a character no face has was made a question mark
	return toPixels(advance)
}

// drawsIcon tells whether the icon font has an icon's character, asking the font once for each.
func (loaded *fonts) drawsIcon(character rune) bool {
	if drawn, asked := loaded.iconsDrawn[character]; asked {
		return drawn
	}
	drawn := false
	if icons := loaded.parsed[iconFace]; icons != nil {
		index, err := icons.GlyphIndex(nil, character)
		drawn = err == nil && index != 0 // glyph 0 is the font's sign for a missing one
	}
	loaded.iconsDrawn[character] = drawn
	return drawn
}

// ownAdvance is how far a face's own glyph for character moves the pen, in pixels, and whether
// the face has one (false for a nil face).
func ownAdvance(face font.Face, character rune) (float32, bool) {
	if face == nil {
		return 0, false
	}
	advance, own := face.GlyphAdvance(character)
	return toPixels(advance), own
}

// hasOwnGlyph tells whether a face itself draws character, rather than a fallback font.
func (loaded *fonts) hasOwnGlyph(face font.Face, character rune) bool {
	_, found := face.GlyphAdvance(character)
	return found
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
// with an ellipsis still fits. It cuts only between grapheme clusters, so a flag, a letter and
// its accents or an emoji sequence stay whole.
func (loaded *fonts) fitText(into []rune, text string, name faceName, size, maximumWidth int) ([]rune, float32) {
	start := len(into)
	for _, character := range text {
		into = append(into, character)
	}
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
		regionalRun = regionalRunAfter(characters[index], regionalRun)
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
const zeroWidthJoiner = 0x200d

// The skin tones, which change the emoji before them.
const (
	firstSkinTone = 0x1F3FB
	lastSkinTone  = 0x1F3FF
)

// startsCluster tells whether a text may be cut before text[index]: not inside a grapheme
// cluster, as far as accents, vowel signs, conjuncts, joiners, skin tones, variation selectors,
// flags, Hangul's loose letters and prepended marks go. regionalRun is how many regional indicators come right before it: a flag is two, so an odd run
// is half a flag.
func startsCluster(text []rune, index, regionalRun int) bool {
	if index == 0 {
		return true
	}
	character := asSpace(text[index]) // a tab or a line break is drawn as a space, and cut before as one
	previous := text[index-1]
	if previous == zeroWidthJoiner || joinsPrevious(character) || endsConjunct(text, index) ||
		joinsNext(previous, text[index]) || hangulJoins(previous, character) {
		return false
	}
	return !isRegionalIndicator(character) || regionalRun%2 == 0
}

// joinsNext tells whether previous belongs to the cluster of the character after it: a prepended
// mark, as the Arabic number sign ؀ (U+0600) written under the digits after it, joins whatever
// follows but a line break or a control (UAX #29, GB9b).
func joinsNext(previous, character rune) bool {
	return previous >= firstPrependedMark && unicode.Is(prependedMarks, previous) &&
		!isControl(character) && asSpace(character) == character
}

// firstPrependedMark is the lowest prepended mark (U+0600): every character before it, which is
// most of what an interface writes, is told without searching the table.
const firstPrependedMark = 0x0600

// prependedMarks are Unicode's Grapheme_Cluster_Break=Prepend (GraphemeBreakProperty.txt 15.1):
// signs written before or around the letters or digits they mark, in Arabic, Syriac, Malayalam
// and a few historic scripts.
var prependedMarks = &unicode.RangeTable{
	R16: []unicode.Range16{
		{Lo: 0x0600, Hi: 0x0605, Stride: 1}, {Lo: 0x06DD, Hi: 0x06DD, Stride: 1},
		{Lo: 0x070F, Hi: 0x070F, Stride: 1}, {Lo: 0x0890, Hi: 0x0891, Stride: 1},
		{Lo: 0x08E2, Hi: 0x08E2, Stride: 1}, {Lo: 0x0D4E, Hi: 0x0D4E, Stride: 1},
	},
	R32: []unicode.Range32{
		{Lo: 0x110BD, Hi: 0x110BD, Stride: 1}, {Lo: 0x110CD, Hi: 0x110CD, Stride: 1},
		{Lo: 0x111C2, Hi: 0x111C3, Stride: 1}, {Lo: 0x1193F, Hi: 0x1193F, Stride: 1},
		{Lo: 0x11941, Hi: 0x11941, Stride: 1}, {Lo: 0x11A3A, Hi: 0x11A3A, Stride: 1},
		{Lo: 0x11A84, Hi: 0x11A89, Stride: 1}, {Lo: 0x11D46, Hi: 0x11D46, Stride: 1},
		{Lo: 0x11F02, Hi: 0x11F02, Stride: 1},
	},
}

// hangulPart is what a Hangul character is to a syllable: a loose leading consonant, vowel or
// trailing consonant (jamo, as an old text or an input method writes them apart), or a whole
// syllable, open (ending in its vowel, as 가) or closed (ending in a consonant, as 각).
type hangulPart int

const (
	notHangul hangulPart = iota
	hangulLeading
	hangulVowel
	hangulTrailing
	hangulOpenSyllable
	hangulClosedSyllable
)

// The Hangul syllables (가 to 힣) come in blocks of 28 that share a leading consonant and a vowel:
// the first of each is open, and the other 27 add a trailing consonant.
const (
	firstHangulSyllable  = 0xAC00
	lastHangulSyllable   = 0xD7A3
	hangulSyllablesBlock = 28
)

// hangulPartOf tells what a character is to a Hangul syllable (GraphemeBreakProperty.txt 15.1's L,
// V, T, LV and LVT).
func hangulPartOf(character rune) hangulPart {
	switch {
	case character < 0x1100:
		return notHangul
	case character <= 0x115F, 0xA960 <= character && character <= 0xA97C:
		return hangulLeading
	case character <= 0x11A7, 0xD7B0 <= character && character <= 0xD7C6:
		return hangulVowel
	case character <= 0x11FF, 0xD7CB <= character && character <= 0xD7FB:
		return hangulTrailing
	case firstHangulSyllable <= character && character <= lastHangulSyllable:
		if (character-firstHangulSyllable)%hangulSyllablesBlock == 0 {
			return hangulOpenSyllable
		}
		return hangulClosedSyllable
	}
	return notHangul
}

// hangulJoins tells whether two Hangul characters are one syllable (UAX #29, GB6 to GB8): a
// leading consonant joins a leading consonant, a vowel or a syllable after it, a vowel or an open
// syllable joins a vowel or a trailing consonant, and a trailing consonant or a closed syllable
// joins another trailing consonant.
func hangulJoins(previous, character rune) bool {
	after := hangulPartOf(character)
	switch hangulPartOf(previous) {
	case hangulLeading:
		return after != notHangul && after != hangulTrailing
	case hangulVowel, hangulOpenSyllable:
		return after == hangulVowel || after == hangulTrailing
	case hangulTrailing, hangulClosedSyllable:
		return after == hangulTrailing
	}
	return false
}

// joinsPrevious tells a character that belongs to the cluster of the one before it, whatever that
// is: a mark over it or beside it, an invisible selector or joiner, or a skin tone for an emoji.
func joinsPrevious(character rune) bool {
	return isMark(character) || isSpacingMark(character) || invisible(character) ||
		character >= firstSkinTone && character <= lastSkinTone
}

// endsConjunct tells whether text[index] is a consonant joined to the one before it by a virama,
// as ra in «प्र»: Unicode 15.1 keeps such a conjunct in one cluster (UAX #29, rule GB9c). Between
// the two consonants come one or more viramas (conjunctLinkers) and any marks or joiners, which
// stand here for Unicode's InCB=Extend: the few marks they differ by are not written in a
// conjunct.
func endsConjunct(text []rune, index int) bool {
	if !unicode.Is(conjunctConsonants, text[index]) {
		return false
	}
	linked := false
	for before := index - 1; before >= 0; before-- {
		switch character := text[before]; {
		case isConjunctLinker(character):
			linked = true
		case isMark(character) || character == zeroWidthJoiner:
		default:
			return linked && unicode.Is(conjunctConsonants, character)
		}
	}
	return false
}

// isConjunctLinker tells a virama that joins two consonants into a conjunct (Unicode's
// InCB=Linker): Devanagari's, Bengali's, Gujarati's, Oriya's, Telugu's and Malayalam's.
func isConjunctLinker(character rune) bool {
	switch character {
	case 0x094D, 0x09CD, 0x0ACD, 0x0B4D, 0x0C4D, 0x0D4D:
		return true
	}
	return false
}

// conjunctConsonants are the consonants a virama joins (Unicode's InCB=Consonant, from
// DerivedCoreProperties.txt 15.1), in the scripts of isConjunctLinker.
var conjunctConsonants = &unicode.RangeTable{
	R16: []unicode.Range16{
		{Lo: 0x0915, Hi: 0x0939, Stride: 1}, {Lo: 0x0958, Hi: 0x095F, Stride: 1},
		{Lo: 0x0978, Hi: 0x097F, Stride: 1}, {Lo: 0x0995, Hi: 0x09A8, Stride: 1},
		{Lo: 0x09AA, Hi: 0x09B0, Stride: 1}, {Lo: 0x09B2, Hi: 0x09B2, Stride: 1},
		{Lo: 0x09B6, Hi: 0x09B9, Stride: 1}, {Lo: 0x09DC, Hi: 0x09DD, Stride: 1},
		{Lo: 0x09DF, Hi: 0x09DF, Stride: 1}, {Lo: 0x09F0, Hi: 0x09F1, Stride: 1},
		{Lo: 0x0A95, Hi: 0x0AA8, Stride: 1}, {Lo: 0x0AAA, Hi: 0x0AB0, Stride: 1},
		{Lo: 0x0AB2, Hi: 0x0AB3, Stride: 1}, {Lo: 0x0AB5, Hi: 0x0AB9, Stride: 1},
		{Lo: 0x0AF9, Hi: 0x0AF9, Stride: 1}, {Lo: 0x0B15, Hi: 0x0B28, Stride: 1},
		{Lo: 0x0B2A, Hi: 0x0B30, Stride: 1}, {Lo: 0x0B32, Hi: 0x0B33, Stride: 1},
		{Lo: 0x0B35, Hi: 0x0B39, Stride: 1}, {Lo: 0x0B5C, Hi: 0x0B5D, Stride: 1},
		{Lo: 0x0B5F, Hi: 0x0B5F, Stride: 1}, {Lo: 0x0B71, Hi: 0x0B71, Stride: 1},
		{Lo: 0x0C15, Hi: 0x0C28, Stride: 1}, {Lo: 0x0C2A, Hi: 0x0C39, Stride: 1},
		{Lo: 0x0C58, Hi: 0x0C5A, Stride: 1}, {Lo: 0x0D15, Hi: 0x0D3A, Stride: 1},
	},
}

// regionalRunAfter is how many regional indicators in a row end with character.
func regionalRunAfter(character rune, regionalRun int) int {
	if isRegionalIndicator(character) {
		return regionalRun + 1
	}
	return 0
}

// isRegionalIndicator tells a letter of a flag: two of them name a country.
func isRegionalIndicator(character rune) bool { return character >= 0x1F1E6 && character <= 0x1F1FF }

// firstCombiningMark is the lowest code point of a combining mark (U+0300, the combining grave
// accent): every character before it, which is most of what an interface writes, is told without
// searching Unicode's tables.
const firstCombiningMark = 0x0300

// isMark tells a combining mark, which joins the letter before it (an accent written apart).
func isMark(character rune) bool {
	return character >= firstCombiningMark && unicode.In(character, unicode.Mn, unicode.Me)
}

// isSpacingMark tells a mark that takes room of its own beside its letter, as Devanagari's vowel
// sign ा after क in «का»: it is drawn as a letter, but cutting before it changes the word. It is
// Unicode's Grapheme_Cluster_Break=SpacingMark (UAX #29): the spacing marks (Mc) but
// cuttableSpacingMarks, and Thai's and Lao's am, which are letters (Lo).
func isSpacingMark(character rune) bool {
	if character < firstCombiningMark {
		return false
	}
	if character == thaiAm || character == laoAm {
		return true
	}
	return unicode.Is(unicode.Mc, character) && !unicode.Is(cuttableSpacingMarks, character)
}

// Thai's sara am (ำ) and Lao's am (ຳ), vowels written after their consonant.
const (
	thaiAm = 0x0E33
	laoAm  = 0x0EB3
)

// cuttableSpacingMarks are the spacing marks Unicode lets a text be cut before (UAX #29, checked
// against GraphemeBreakProperty.txt 15.0): Myanmar's and a few other scripts' vowels and tone
// marks that it does not count in the letter's cluster.
var cuttableSpacingMarks = &unicode.RangeTable{
	R16: []unicode.Range16{
		{Lo: 0x102B, Hi: 0x102C, Stride: 1}, {Lo: 0x1038, Hi: 0x1038, Stride: 1},
		{Lo: 0x1062, Hi: 0x1064, Stride: 1}, {Lo: 0x1067, Hi: 0x106D, Stride: 1},
		{Lo: 0x1083, Hi: 0x1083, Stride: 1}, {Lo: 0x1087, Hi: 0x108C, Stride: 1},
		{Lo: 0x108F, Hi: 0x108F, Stride: 1}, {Lo: 0x109A, Hi: 0x109C, Stride: 1},
		{Lo: 0x1A61, Hi: 0x1A61, Stride: 1}, {Lo: 0x1A63, Hi: 0x1A64, Stride: 1},
		{Lo: 0xAA7B, Hi: 0xAA7B, Stride: 1}, {Lo: 0xAA7D, Hi: 0xAA7D, Stride: 1},
	},
	R32: []unicode.Range32{{Lo: 0x11720, Hi: 0x11721, Stride: 1}},
}

// fits tells whether a width, rounded up to whole pixels as a pill is sized, fits a maximum.
func fits(width float32, maximumWidth int) bool {
	return int(math.Ceil(float64(width))) <= maximumWidth
}

// ellipsisWidth is how much an ellipsis after the letter previous widens a line.
func (loaded *fonts) ellipsisWidth(name faceName, size int, previous rune) float32 {
	return loaded.kerning(name, size, previous, ellipsis) + loaded.advance(name, size, ellipsis)
}

// glyph returns the picture of a character in a face of the fonts, drawing it into the atlas the
// first time. The entry's offset places the picture relative to the dot on the baseline.
func (atlas *Atlas) glyph(loaded *fonts, name faceName, size int, character rune) Entry {
	key := entryKey{kind: glyphEntry, face: name, size: size, character: character}
	if entry, found := atlas.entries[key]; found {
		return entry
	}
	mask, entry := rasteriseGlyph(loaded.faceFor(name, size, character), character)
	return atlas.store(key, mask, entry)
}

func rasteriseGlyph(face font.Face, character rune) (*image.Alpha, Entry) {
	if face == nil {
		return nil, Entry{}
	}
	bounds, mask, maskPoint, advance, found := face.Glyph(fixed.Point26_6{}, character)
	if !found {
		return nil, Entry{}
	}
	entry := Entry{Offset: bounds.Min, Advance: toPixels(advance)}
	if bounds.Empty() {
		return nil, entry
	}
	copied := image.NewAlpha(image.Rect(0, 0, bounds.Dx(), bounds.Dy()))
	if alpha, isAlpha := mask.(*image.Alpha); isAlpha { // what the fonts give: copied a row at a time
		copyAlpha(copied, copied.Bounds(), alpha, maskPoint)
		return copied, entry
	}
	draw.Draw(copied, copied.Bounds(), mask, maskPoint, draw.Src)
	return copied, entry
}

// hasGlyph tells whether a face, or the system's fonts for it, can draw a character. The face's
// own glyphs, nearly every character drawn, are looked up once; only a character it lacks goes on
// to the system's fonts.
func (loaded *fonts) hasGlyph(name faceName, size int, character rune) bool {
	face := loaded.face(name, size)
	if face == nil {
		return false
	}
	if _, found := face.GlyphAdvance(character); found {
		return true
	}
	if name == iconFace {
		return false
	}
	fallback := loaded.faceFor(name, size, character)
	if fallback == nil || fallback == face {
		return false
	}
	_, found := fallback.GlyphAdvance(character)
	return found
}

func toPixels(value fixed.Int26_6) float32 { return float32(value) / 64 }

// pixels converts a length in layout pixels to whole screen pixels at a scale.
func pixels(length float32, scale float32) int {
	return int(math.Round(float64(length * scale)))
}
