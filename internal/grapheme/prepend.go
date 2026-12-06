package grapheme

import "unicode"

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

// PrependsTo tells whether previous belongs to the cluster of the character after it: a
// prepended mark, as the Arabic number sign ؀ (U+0600) written under the digits after it, joins
// whatever follows but a line break or a control (UAX #29, GB9b).
func PrependsTo(previous, character rune) bool {
	return previous >= firstPrependedMark && unicode.Is(prependedMarks, previous) && !breaksAlways(character)
}

// breaksAlways tells a line break or a control, which a cluster never takes in (UAX #29, GB4 and
// GB5): the control characters (Cc) and the line and paragraph separators.
func breaksAlways(character rune) bool {
	return unicode.Is(unicode.Cc, character) || character == lineSeparator || character == paragraphSeparator
}

// The separators Unicode gives lines and paragraphs of their own (U+2028, U+2029).
const (
	lineSeparator      = 0x2028
	paragraphSeparator = 0x2029
)
