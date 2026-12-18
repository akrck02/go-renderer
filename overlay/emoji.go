package overlay

import (
	"image"
	"sync"
	"sync/atomic"
	"unicode"

	"github.com/akrck02/go-renderer/draw2d"
)

// Emoji are drawn in their own colours, as pictures in the picture atlas, in the same draw call as
// the text: from the system's colour emoji font (Android's NotoColorEmojiLegacy), drawn by the
// platform when no font file has them (see UseSystemEmoji), or drawn by the browser in a page.
// Each is made once at each size it is drawn at, so it stays sharp and does not shimmer.

// emojiFont keeps the emoji drawn so far, each at each size it was drawn at, and asks its source
// for the ones it has not made yet (see systemFontsIn).
type emojiFont struct {
	mutex  sync.Mutex
	source emojiSource              // where the pictures come from; nil when nowhere
	glyphs map[emojiKey]*emojiGlyph // nil for a character the source has no picture of
}

// emojiSource makes an emoji's picture at a size in pixels: from the system's colour font files,
// or drawn by a browser. Its answer tells whether it has a picture of the character. It is only
// called with the emojiFont's mutex held, so it needs no lock of its own.
type emojiSource interface {
	emoji(character rune, size int) (*emojiGlyph, emojiAnswer)
}

// emojiAnswer is what an emojiSource says of a character at a size.
type emojiAnswer uint8

const (
	// emojiMissing is no picture of the character: kept, and not asked for again.
	emojiMissing emojiAnswer = iota
	// emojiFound is a picture, given with it.
	emojiFound
	// emojiUnread is no picture for now: its font file was being written over while it was read
	// (see fontfiles.ReadMapped), so the answer is not kept, and the character is asked for again.
	emojiUnread
)

type emojiKey struct {
	character rune
	size      int
}

// emojiGlyph is an emoji at one size: its picture, and where it sits in pixels: left of the pen,
// top above the baseline, and the pen's move after it.
type emojiGlyph struct {
	picture                 *draw2d.Image
	left, top, advance      float32
	pixelWidth, pixelHeight int
}

// newEmojiFont keeps the emoji a source makes.
func newEmojiFont(source emojiSource) *emojiFont {
	return &emojiFont{source: source, glyphs: map[emojiKey]*emojiGlyph{}}
}

// glyph returns an emoji's picture at a size in pixels, if the source has it. Each is made once:
// a frame that shows emoji already made allocates nothing.
func (emoji *emojiFont) glyph(character rune, size int) (*emojiGlyph, bool) {
	emoji.mutex.Lock()
	defer emoji.mutex.Unlock()
	if emoji.source == nil {
		return nil, false
	}
	key := emojiKey{character, size}
	if glyph, made := emoji.glyphs[key]; made {
		return glyph, glyph != nil
	}
	glyph, answer := emoji.source.emoji(character, size)
	if answer == emojiUnread {
		return nil, false
	}
	if answer != emojiFound {
		glyph = nil
	}
	emoji.glyphs[key] = glyph
	return glyph, answer == emojiFound
}

// SystemEmojiDrawer draws a character as a colour emoji at a size in pixels, with the platform's
// own emoji. It returns the picture and where it sits, in pixels: left of the pen, top above the
// baseline, and the pen's move after it. It returns found as false when the platform has no colour emoji of
// the character (a letter drawn in one colour is not one).
type SystemEmojiDrawer func(character rune, pixels int) (picture image.Image, left, top, advance float32, found bool)

// systemDrawer is the platform's drawer, nil until one is set.
var systemDrawer atomic.Pointer[SystemEmojiDrawer]

// UseSystemEmoji makes the overlay ask the platform to draw the emoji that no colour font file
// has, such as on an Android whose emoji font is drawn from outlines. Set it once, before the
// first frame: an emoji already looked for at a size is not looked for again. Nil stops asking.
func UseSystemEmoji(drawer SystemEmojiDrawer) {
	if drawer == nil {
		systemDrawer.Store(nil)
		return
	}
	systemDrawer.Store(&drawer)
}

// systemEmoji is the emoji the platform draws, through the drawer set with UseSystemEmoji.
type systemEmoji struct{}

func (systemEmoji) emoji(character rune, size int) (*emojiGlyph, emojiAnswer) {
	drawer := systemDrawer.Load()
	if drawer == nil {
		return nil, emojiMissing
	}
	picture, left, top, advance, found := (*drawer)(character, size)
	if !found || picture == nil || picture.Bounds().Empty() {
		return nil, emojiMissing
	}
	bounds := picture.Bounds()
	return &emojiGlyph{picture: draw2d.NewImage(picture), left: left, top: top, advance: advance,
		pixelWidth: bounds.Dx(), pixelHeight: bounds.Dy()}, emojiFound
}

// emojiSources asks each source in turn, and takes the first picture. Without one, a source that
// could not read its font makes the answer emojiUnread: the next ask may find the picture there.
type emojiSources []emojiSource

func (sources emojiSources) emoji(character rune, size int) (*emojiGlyph, emojiAnswer) {
	answer := emojiMissing
	for _, source := range sources {
		glyph, given := source.emoji(character, size)
		if given == emojiFound {
			return glyph, emojiFound
		}
		if given == emojiUnread {
			answer = emojiUnread
		}
	}
	return nil, answer
}

// emojiFirst tells whether a character is shown as a colour emoji before any font's outline of
// it: the characters Unicode makes emoji by default (Emoji_Presentation), as a browser draws them.
// ✅, ⭐ and ❌ are among them, the faces, pictographs and flags' letters too; ☺ or ✔ are not,
// and keep a font's outline unless followed by U+FE0F.
func emojiFirst(character rune) bool {
	return character >= firstEmojiByDefault && unicode.Is(emojiByDefault, character)
}

// firstEmojiByDefault is the lowest character that is an emoji by default (U+231A, ⌚): every
// character before it, which is most of what an interface writes, is told without the table.
const firstEmojiByDefault = 0x231A

// emojiByDefault are Unicode's Emoji_Presentation characters, from emoji-data.txt 15.1, with
// neighbouring ranges joined: 1205 characters.
var emojiByDefault = &unicode.RangeTable{
	R16: []unicode.Range16{
		{Lo: 0x231A, Hi: 0x231B, Stride: 1}, {Lo: 0x23E9, Hi: 0x23EC, Stride: 1},
		{Lo: 0x23F0, Hi: 0x23F0, Stride: 1}, {Lo: 0x23F3, Hi: 0x23F3, Stride: 1},
		{Lo: 0x25FD, Hi: 0x25FE, Stride: 1}, {Lo: 0x2614, Hi: 0x2615, Stride: 1},
		{Lo: 0x2648, Hi: 0x2653, Stride: 1}, {Lo: 0x267F, Hi: 0x267F, Stride: 1},
		{Lo: 0x2693, Hi: 0x2693, Stride: 1}, {Lo: 0x26A1, Hi: 0x26A1, Stride: 1},
		{Lo: 0x26AA, Hi: 0x26AB, Stride: 1}, {Lo: 0x26BD, Hi: 0x26BE, Stride: 1},
		{Lo: 0x26C4, Hi: 0x26C5, Stride: 1}, {Lo: 0x26CE, Hi: 0x26CE, Stride: 1},
		{Lo: 0x26D4, Hi: 0x26D4, Stride: 1}, {Lo: 0x26EA, Hi: 0x26EA, Stride: 1},
		{Lo: 0x26F2, Hi: 0x26F3, Stride: 1}, {Lo: 0x26F5, Hi: 0x26F5, Stride: 1},
		{Lo: 0x26FA, Hi: 0x26FA, Stride: 1}, {Lo: 0x26FD, Hi: 0x26FD, Stride: 1},
		{Lo: 0x2705, Hi: 0x2705, Stride: 1}, {Lo: 0x270A, Hi: 0x270B, Stride: 1},
		{Lo: 0x2728, Hi: 0x2728, Stride: 1}, {Lo: 0x274C, Hi: 0x274C, Stride: 1},
		{Lo: 0x274E, Hi: 0x274E, Stride: 1}, {Lo: 0x2753, Hi: 0x2755, Stride: 1},
		{Lo: 0x2757, Hi: 0x2757, Stride: 1}, {Lo: 0x2795, Hi: 0x2797, Stride: 1},
		{Lo: 0x27B0, Hi: 0x27B0, Stride: 1}, {Lo: 0x27BF, Hi: 0x27BF, Stride: 1},
		{Lo: 0x2B1B, Hi: 0x2B1C, Stride: 1}, {Lo: 0x2B50, Hi: 0x2B50, Stride: 1},
		{Lo: 0x2B55, Hi: 0x2B55, Stride: 1},
	},
	R32: []unicode.Range32{
		{Lo: 0x1F004, Hi: 0x1F004, Stride: 1}, {Lo: 0x1F0CF, Hi: 0x1F0CF, Stride: 1},
		{Lo: 0x1F18E, Hi: 0x1F18E, Stride: 1}, {Lo: 0x1F191, Hi: 0x1F19A, Stride: 1},
		{Lo: 0x1F1E6, Hi: 0x1F1FF, Stride: 1}, {Lo: 0x1F201, Hi: 0x1F201, Stride: 1},
		{Lo: 0x1F21A, Hi: 0x1F21A, Stride: 1}, {Lo: 0x1F22F, Hi: 0x1F22F, Stride: 1},
		{Lo: 0x1F232, Hi: 0x1F236, Stride: 1}, {Lo: 0x1F238, Hi: 0x1F23A, Stride: 1},
		{Lo: 0x1F250, Hi: 0x1F251, Stride: 1}, {Lo: 0x1F300, Hi: 0x1F320, Stride: 1},
		{Lo: 0x1F32D, Hi: 0x1F335, Stride: 1}, {Lo: 0x1F337, Hi: 0x1F37C, Stride: 1},
		{Lo: 0x1F37E, Hi: 0x1F393, Stride: 1}, {Lo: 0x1F3A0, Hi: 0x1F3CA, Stride: 1},
		{Lo: 0x1F3CF, Hi: 0x1F3D3, Stride: 1}, {Lo: 0x1F3E0, Hi: 0x1F3F0, Stride: 1},
		{Lo: 0x1F3F4, Hi: 0x1F3F4, Stride: 1}, {Lo: 0x1F3F8, Hi: 0x1F43E, Stride: 1},
		{Lo: 0x1F440, Hi: 0x1F440, Stride: 1}, {Lo: 0x1F442, Hi: 0x1F4FC, Stride: 1},
		{Lo: 0x1F4FF, Hi: 0x1F53D, Stride: 1}, {Lo: 0x1F54B, Hi: 0x1F54E, Stride: 1},
		{Lo: 0x1F550, Hi: 0x1F567, Stride: 1}, {Lo: 0x1F57A, Hi: 0x1F57A, Stride: 1},
		{Lo: 0x1F595, Hi: 0x1F596, Stride: 1}, {Lo: 0x1F5A4, Hi: 0x1F5A4, Stride: 1},
		{Lo: 0x1F5FB, Hi: 0x1F64F, Stride: 1}, {Lo: 0x1F680, Hi: 0x1F6C5, Stride: 1},
		{Lo: 0x1F6CC, Hi: 0x1F6CC, Stride: 1}, {Lo: 0x1F6D0, Hi: 0x1F6D2, Stride: 1},
		{Lo: 0x1F6D5, Hi: 0x1F6D7, Stride: 1}, {Lo: 0x1F6DC, Hi: 0x1F6DF, Stride: 1},
		{Lo: 0x1F6EB, Hi: 0x1F6EC, Stride: 1}, {Lo: 0x1F6F4, Hi: 0x1F6FC, Stride: 1},
		{Lo: 0x1F7E0, Hi: 0x1F7EB, Stride: 1}, {Lo: 0x1F7F0, Hi: 0x1F7F0, Stride: 1},
		{Lo: 0x1F90C, Hi: 0x1F93A, Stride: 1}, {Lo: 0x1F93C, Hi: 0x1F945, Stride: 1},
		{Lo: 0x1F947, Hi: 0x1F9FF, Stride: 1}, {Lo: 0x1FA70, Hi: 0x1FA7C, Stride: 1},
		{Lo: 0x1FA80, Hi: 0x1FA88, Stride: 1}, {Lo: 0x1FA90, Hi: 0x1FABD, Stride: 1},
		{Lo: 0x1FABF, Hi: 0x1FAC5, Stride: 1}, {Lo: 0x1FACE, Hi: 0x1FADB, Stride: 1},
		{Lo: 0x1FAE0, Hi: 0x1FAE8, Stride: 1}, {Lo: 0x1FAF0, Hi: 0x1FAF8, Stride: 1},
	},
}

// The variation selectors asking for the character before them as text (U+FE0E) or as an emoji
// (U+FE0F).
const (
	textPresentation  = 0xfe0e
	emojiPresentation = 0xfe0f
)

// presentation is how a character is asked to be drawn by the variation selector after it.
type presentation int

const (
	presentedByDefault presentation = iota // no selector: as emojiFirst says
	presentedAsEmoji                       // ❤️: the colour picture
	presentedAsText                        // ⚡︎: a font's outline, when a font has one
)

// presentationAt tells how the character at an index is asked to be drawn.
func presentationAt(text []rune, index int) presentation {
	if index+1 >= len(text) {
		return presentedByDefault
	}
	switch text[index+1] {
	case emojiPresentation:
		return presentedAsEmoji
	case textPresentation:
		return presentedAsText
	}
	return presentedByDefault
}

// invisible characters steer how emoji and scripts join (a variation selector asking for the
// emoji picture, a zero width joiner, the tags that name a region after a black flag), where a
// line may break (a soft hyphen, a zero width space) or which way text runs (the marks and
// embeddings of right-to-left text), or are control characters and a byte order mark left in a
// text: none is drawn, as in a browser. The line breaks and tabs among the controls are drawn as
// a space instead (asSpace).
func invisible(character rune) bool {
	if character < firstVariationSelector {
		// a line of the overlay never breaks, so a soft hyphen never shows
		return character == softHyphen || isControl(character)
	}
	return character == zeroWidthJoiner || isTag(character) || unicode.Is(unicode.Variation_Selector, character) ||
		isLayoutFormat(character)
}

// isControl tells whether a character is one of Unicode's control characters (C0, DEL and C1),
// which a font draws as a box or not at all.
func isControl(character rune) bool {
	return character < ' ' || '\x7f' <= character && character < '\u00a0'
}

// isLayoutFormat tells whether a character is one of the invisible marks that steer breaking and
// direction: the zero width space, non-joiner and joiner, the left-to-right and right-to-left marks
// and embeddings, the word joiner and isolates, and the byte order mark.
func isLayoutFormat(character rune) bool {
	return '\u200b' <= character && character <= '\u200f' || '\u202a' <= character && character <= '\u202e' ||
		'\u2060' <= character && character <= '\u206f' || character == '\ufeff'
}

// asSpace is a character drawn as a space: a tab, a line break or a page break, which a line of
// the overlay does not act on, is a space between the words on either side, as a canvas's
// fillText draws it.
func asSpace(character rune) rune {
	switch character {
	case '\t', '\n', '\v', '\f', '\r', '\u0085', '\u2028', '\u2029':
		return ' '
	}
	return character
}

// firstVariationSelector is the lowest code point of a variation selector (U+180B, Mongolian's
// first); the zero width joiner comes after it. Every character before it but the soft hyphen and
// the control characters is visible, and is told without searching Unicode's tables.
const firstVariationSelector = 0x180B

// softHyphen marks where a word may be broken with a hyphen; it shows only at such a break.
const softHyphen = 0x00AD

// The tag characters, which follow a black flag to name a region (England's flag is the black
// flag, then g, b, e, n, g as tags, then the cancel tag). They never show on their own.
const (
	firstTag = 0xE0020
	lastTag  = 0xE007F
)

// isTag tells a tag character.
func isTag(character rune) bool { return character >= firstTag && character <= lastTag }
