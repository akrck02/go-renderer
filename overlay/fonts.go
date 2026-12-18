package overlay

import (
	"bytes"
	"encoding/binary"
	"math"

	"github.com/akrck02/go-renderer/failure"
	"github.com/akrck02/go-renderer/overlay/internal/fontfiles"
	"github.com/akrck02/go-renderer/overlay/lucide"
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

// faceFields are the Fonts fields each face is read from, in the faces' order, so an error names
// the font the program gave (Fonts.Regular), not a number of the painter's own.
var faceFields = [...]string{textFace: "Fonts.Medium", strongFace: "Fonts.Bold", iconFace: "Fonts.Icons",
	regularFace: "Fonts.Regular", monoFace: "Fonts.Mono", displayFace: "Fonts.Display"}

// field is the Fonts field a face is read from.
func (name faceName) field() string { return faceFields[name] }

// Fonts are what a Painter or a Measurer draws text with. They are the TrueType or OpenType fonts,
// one per weight, and where the system's fonts are, for the characters they lack. The zero value
// is the default: the Go fonts and the system's usual folders. The ownfonts tag embeds no text
// font. Built with it, Regular must be given, and each other weight left empty is drawn with it.
type Fonts struct {
	// Regular, Medium, Bold and Mono are a font file's bytes each; an empty one keeps the Go font
	// of that weight. A Bold that is the Regular's own file (a variable font, which holds every
	// weight) is drawn as a made-up bold, its strokes widened. Display is a decorative font for
	// the labels that ask for it (scene.Label.Display); an empty one writes them in the labels'
	// own font (Medium).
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
	return fontfiles.Parse(source.data, source.index) // the check SystemFonts's files pass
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
	system *fontfiles.Fallbacks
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
	if !found || uint64(len(source.data)) < directory+headerSize {
		return true
	}
	tables := binary.BigEndian.Uint16(source.data[directory+4 : directory+6])
	if uint64(len(source.data)) < directory+headerSize+uint64(tables)*recordSize {
		return true
	}
	data := source.data[directory:]
	for index := range int(tables) {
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
// The offset stays a number of 64 bits: as an int of 32 bits (the 3DS) it could be negative.
func directoryOf(source fontSource) (offset uint64, found bool) {
	const headerSize, offsetSize = 12, 4
	if len(source.data) < headerSize || string(source.data[:len(collectionTag)]) != collectionTag {
		return 0, true
	}
	at := headerSize + source.index*offsetSize
	if source.index < 0 || len(source.data) < at+offsetSize {
		return 0, false
	}
	return uint64(binary.BigEndian.Uint32(source.data[at:])), true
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
			return nil, failure.Wrap(FontNotRead, name.field(), err)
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
	system := loaded.system.FontFor(character)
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
// outline of it; another character, or one asked for as text (followed by U+FE0E), only when no
// font has an outline of it. Icons never are.
func (loaded *fonts) colourFor(name faceName, size int, character rune, asked presentation) (*emojiGlyph, bool) {
	if name == iconFace || (character < 0x2000 && asked != presentedAsEmoji) {
		return nil, false // the common case, at no cost
	}
	if asked == presentedAsText || asked == presentedByDefault && !emojiFirst(character) {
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

// largestGlyphInEms bounds a glyph's width and height, in ems of the size it is drawn at. A font
// says how large its glyphs are, and a broken or hostile one may say thousands of ems: a 636-byte
// font declares a glyph 30,000 pixels a side at 16 pixels, gigabytes to rasterise. Real glyphs
// stay within about 3 ems (a tall Tibetan stack, a calligraphic swash, a math font's largest
// brace); 8 leaves them room, and makes what one glyph costs follow the size the program asks
// for, never what a font file says. (A glyph that passes the atlas's side is not drawn either.)
const largestGlyphInEms = 8

// isTooLarge tells whether a glyph's outline bounds are wider or taller than largestGlyphInEms at
// size pixels; bounds cost no rasterising. The sides are taken in 64 bits: a hostile font's bounds
// may lie far apart.
func isTooLarge(bounds fixed.Rectangle26_6, size int) bool {
	largest := int64(largestGlyphInEms) * int64(size) * int64(fixed.I(1))
	width, height := int64(bounds.Max.X)-int64(bounds.Min.X), int64(bounds.Max.Y)-int64(bounds.Min.Y)
	return width > largest || height > largest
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
