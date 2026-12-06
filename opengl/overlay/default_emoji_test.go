package overlay

import (
	"encoding/binary"
	"testing"

	"golang.org/x/image/font/gofont/goregular"
)

// Unicode marks some characters as emoji by default (Emoji_Presentation): ✅, ⭐, ⚡, ⚽, ❌.
// A browser draws them in colour even when the text's font has an outline of them, as it does the
// faces and pictographs; a font with a plain check mark must not turn a green ✅ into a black one.
func TestACharacterThatIsAnEmojiByDefaultIsDrawnInColour(test *testing.T) {
	test.Skip("hunter: emojiFirst knows only U+1F300–1F6FF, U+1F900–1FAFF and the regional indicators, so ✅, ⭐, ⚡, ⚽ or ❌ drawn by the text's font lose their colour (severity 2, pre-existing)")
	for _, character := range []rune{'✅', '⭐', '⚡', '⚽', '❌'} {
		loaded, err := loadFonts(Fonts{Regular: goRegularDrawing(test, character), Folders: []string{}})
		if err != nil {
			test.Fatal(err)
		}
		if _, drawn := loaded.face(regularFace, 16).GlyphAdvance(character); !drawn {
			test.Fatalf("the text's font was not given an outline of %c", character)
		}
		loaded.emoji = newEmojiFont(everyEmoji{})
		if _, coloured := loaded.colourFor(regularFace, 16, character, false); !coloured {
			test.Errorf("%c (U+%04X) is drawn from the text's outline, not as a colour emoji", character, character)
		}
	}
}

// everyEmoji is a source with a picture of every character, so only colourFor decides.
type everyEmoji struct{}

func (everyEmoji) emoji(character rune, size int) (*emojiGlyph, bool) {
	return (&countingEmoji{}).emoji(0x1f600, size)
}

// goRegularDrawing is the Go Regular font with one more character in it: its private-use U+F800,
// the last single-character range of its character map before the ligatures, moved to the
// character asked for, which must lie between Go's last symbols (U+266B) and U+F800 to keep the
// map in order. No font on the machine is needed, and the outline drawn is Go's own.
func goRegularDrawing(test *testing.T, character rune) []byte {
	test.Helper()
	const movedCharacter = 0xf800
	font := append([]byte(nil), goregular.TTF...)
	cmap := tableOffset(test, font, "cmap")
	moved := 0
	for index := range int(binary.BigEndian.Uint16(font[cmap+2:])) {
		subtable := cmap + int(binary.BigEndian.Uint32(font[cmap+4+index*8+4:]))
		if binary.BigEndian.Uint16(font[subtable:]) != 4 {
			continue
		}
		segments := int(binary.BigEndian.Uint16(font[subtable+6:])) / 2
		ends, starts := subtable+14, subtable+16+segments*2
		deltas := starts + segments*2
		for segment := range segments {
			end, start := ends+segment*2, starts+segment*2
			if binary.BigEndian.Uint16(font[start:]) != movedCharacter || binary.BigEndian.Uint16(font[end:]) != movedCharacter {
				continue
			}
			binary.BigEndian.PutUint16(font[start:], uint16(character))
			binary.BigEndian.PutUint16(font[end:], uint16(character))
			delta := deltas + segment*2
			binary.BigEndian.PutUint16(font[delta:], binary.BigEndian.Uint16(font[delta:])+uint16(movedCharacter-character))
			moved++
		}
	}
	if moved == 0 {
		test.Fatal("Go Regular has no range of U+F800 alone to move")
	}
	return font
}

// tableOffset is where a table of a TrueType font starts.
func tableOffset(test *testing.T, font []byte, tag string) int {
	test.Helper()
	for index := range int(binary.BigEndian.Uint16(font[4:])) {
		record := font[12+index*16:]
		if string(record[:4]) == tag {
			return int(binary.BigEndian.Uint32(record[8:]))
		}
	}
	test.Fatalf("the font has no %s table", tag)
	return 0
}
