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
// platform when no font file has them (see UseSystemEmoji), or drawn by the browser in a page. Each is made once at each size it is drawn at, so it stays sharp and does not shimmer.

// emojiFont keeps the emoji drawn so far, each at each size it was drawn at, and asks its source
// for the ones it has not made yet (see systemFontsIn).
type emojiFont struct {
	mutex  sync.Mutex
	source emojiSource              // where the pictures come from; nil when nowhere
	glyphs map[emojiKey]*emojiGlyph // nil for a character the source has no picture of
}

// emojiSource makes an emoji's picture at a size in pixels: from the system's colour font files,
// or drawn by a browser. It returns false when it has no picture of the character. It is only
// called with the emojiFont's mutex held, so it needs no lock of its own.
type emojiSource interface {
	emoji(character rune, size int) (*emojiGlyph, bool)
}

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
	glyph, found := emoji.source.emoji(character, size)
	if !found {
		glyph = nil
	}
	emoji.glyphs[key] = glyph
	return glyph, found
}

// SystemEmojiDrawer draws a character as a colour emoji at a size in pixels, with the platform's
// own emoji. It returns the picture and where it sits, in pixels: left of the pen, top above the
// baseline, and the pen's move after it; found is false when the platform has no colour emoji of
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

func (systemEmoji) emoji(character rune, size int) (*emojiGlyph, bool) {
	drawer := systemDrawer.Load()
	if drawer == nil {
		return nil, false
	}
	picture, left, top, advance, found := (*drawer)(character, size)
	if !found || picture == nil || picture.Bounds().Empty() {
		return nil, false
	}
	bounds := picture.Bounds()
	return &emojiGlyph{picture: draw2d.NewImage(picture), left: left, top: top, advance: advance,
		pixelWidth: bounds.Dx(), pixelHeight: bounds.Dy()}, true
}

// emojiSources asks each source in turn, and takes the first picture.
type emojiSources []emojiSource

func (sources emojiSources) emoji(character rune, size int) (*emojiGlyph, bool) {
	for _, source := range sources {
		if glyph, found := source.emoji(character, size); found {
			return glyph, true
		}
	}
	return nil, false
}

// emojiFirst tells whether a character is shown as a colour emoji before any font's outline of
// it: the pictographs, faces, transport and the newer symbols, which are emoji by default.
func emojiFirst(character rune) bool {
	switch {
	case character >= 0x1f300 && character <= 0x1f6ff, // pictographs, faces, transport
		character >= 0x1f900 && character <= 0x1faff, // supplemental and newer
		character >= 0x1f1e6 && character <= 0x1f1ff: // regional indicators
		return true
	}
	return false
}

// emojiPresentation is the variation selector asking for the character before it as an emoji.
const emojiPresentation = 0xfe0f

// askedAsEmoji tells whether the character at an index is followed by the selector asking for it
// as an emoji (❤️).
func askedAsEmoji(text []rune, index int) bool {
	return index+1 < len(text) && text[index+1] == emojiPresentation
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
