package deadkeys

import (
	"encoding/binary"
	"slices"
	"testing"
	"unicode/utf8"

	"github.com/akrck02/go-renderer/internal/grapheme"
)

// press is a key press: a dead key's, with an accent (and the accent the platform named it by),
// or a typing key's, with a character.
type press struct{ accent, named, character rune }

// typedAll is the text a list of presses types.
func typedAll(presses ...press) string {
	var composer Composer
	var text []rune
	for _, each := range presses {
		if each.accent != 0 {
			text = composer.DeadKey(text, each.accent, each.named)
			continue
		}
		text = composer.Type(text, each.character)
	}
	return string(text)
}

func dead(accent rune) press      { return press{accent: accent} }
func letter(character rune) press { return press{character: character} }

// A dead key's accent goes on the next letter as Unicode composes them, or stands alone before a
// letter it does not compose with, and a space writes it alone, whatever device read the keys.
func TestADeadKeysAccentGoesOnTheNextLetter(test *testing.T) {
	for _, each := range []struct {
		name    string
		presses []press
		want    string
	}{
		{"an acute on an e", []press{dead(0x301), letter('e')}, "é"},
		{"a tilde on an n", []press{dead(0x303), letter('n')}, "ñ"},
		{"an acute on an x, which has none", []press{dead(0x301), letter('x')}, "´x"},
		{"an acute then a space", []press{dead(0x301), letter(' ')}, "´"},
		{"the same accent twice", []press{dead(0x308), dead(0x308)}, "¨"},
		{"an accent named by the platform, alone", []press{{accent: 0x301, named: '\''}, letter(' ')}, "'"},
		{"Backspace takes the accent back", []press{dead(0x301), letter(0x08), letter('e')}, "e"},
		{"Enter writes the accent before it", []press{dead(0x301), letter('\n'), letter('e')}, "´e"},
	} {
		if got := typedAll(each.presses...); got != each.want {
			test.Errorf("%s: typed %q, want %q", each.name, got, each.want)
		}
	}
}

// A platform types every key through the Composer, so typing into a buffer handed back each time
// allocates nothing, whatever the key writes: a letter, an accented one, an accent alone.
func TestTypingIntoAReusedBufferAllocatesNothing(test *testing.T) {
	var composer Composer
	buffer := make([]rune, 0, 2)
	allocations := testing.AllocsPerRun(100, func() {
		buffer = composer.Type(buffer[:0], 'a')
		buffer = composer.DeadKey(buffer[:0], 0x301, 0)
		buffer = composer.Type(buffer[:0], 'e')
		buffer = composer.DeadKey(buffer[:0], 0x323, 0) // a dot below, written on a space
		buffer = composer.Type(buffer[:0], ' ')
	})
	if allocations != 0 {
		test.Errorf("typing allocated %v times", allocations)
	}
}

// fuzzedPressBytes is one fuzzed key press: what it is (a dead key, a typing key, a take back),
// its character or accent, and the accent the platform named a dead key by.
const fuzzedPressBytes = 1 + 4 + 4

// mostRunesAPressWrites is the most a press appends: an accent and a character.
const mostRunesAPressWrites = 2

// pressKind is what a fuzzed press is, from its first byte.
const (
	deadKeyPress = iota
	typingPress
	takeBackPress
	pressKinds
)

// FuzzTypingAnyKeys presses any keys, dead or not, with any accents: what a platform reads from a
// keyboard's map, which a stranger's keyboard may fill with anything. Each press only appends to
// the text, at most an accent and a character; a character typed is never lost; and every
// character written is one Unicode can hold, whatever accent a dead key carries.
func FuzzTypingAnyKeys(f *testing.F) {
	f.Add(fuzzedPresses(press{accent: 0x301}, press{character: 'e'}, press{accent: 0x308}, press{accent: 0x308}))
	f.Add(fuzzedPresses(press{accent: 0x110000}, press{character: ' '}, press{accent: -1, named: '\''}, press{character: 'x'}))
	f.Add(fuzzedPresses(press{accent: 0x323}, press{character: '\n'}, press{accent: 0x301}, press{character: 0x08}))
	f.Fuzz(func(test *testing.T, presses []byte) {
		var composer Composer
		var text []rune
		for start := 0; start+fuzzedPressBytes <= len(presses); start += fuzzedPressBytes {
			kind, key := readPress(presses[start:])
			before, waiting := slices.Clone(text), composer.pending
			text = pressOnce(&composer, text, kind, key)
			checkAPress(test, before, text, kind, key, waiting)
		}
		if composer.TakeBack(); string(composer.Type(nil, 'a')) != "a" {
			test.Fatal("after its accent is taken back, a letter types itself alone")
		}
	})
}

// fuzzedPresses writes presses as FuzzTypingAnyKeys reads them.
func fuzzedPresses(presses ...press) []byte {
	var written []byte
	for _, each := range presses {
		kind, value := byte(typingPress), each.character
		if each.accent != 0 {
			kind, value = deadKeyPress, each.accent
		}
		written = append(written, kind)
		written = binary.LittleEndian.AppendUint32(written, uint32(value))
		written = binary.LittleEndian.AppendUint32(written, uint32(each.named))
	}
	return written
}

// readPress reads a fuzzed press. A typing key and a named accent are characters Unicode can
// hold, as a platform gives them; a dead key's accent may be anything.
func readPress(written []byte) (kind byte, key press) {
	value := rune(binary.LittleEndian.Uint32(written[1:]))
	named := validOrNothing(rune(binary.LittleEndian.Uint32(written[5:])))
	kind = written[0] % pressKinds
	if kind == deadKeyPress && value != 0 {
		return kind, press{accent: value, named: named}
	}
	return typingPress, press{character: validOrNothing(value)}
}

// validOrNothing is a character, or 0 for a value that is none.
func validOrNothing(character rune) rune {
	if !utf8.ValidRune(character) {
		return 0
	}
	return character
}

// pressOnce presses one key on a composer.
func pressOnce(composer *Composer, text []rune, kind byte, key press) []rune {
	switch kind {
	case deadKeyPress:
		return composer.DeadKey(text, key.accent, key.named)
	case takeBackPress:
		composer.TakeBack()
		return text
	}
	return composer.Type(text, key.character)
}

// checkAPress checks what a press did to the text: it kept what was there, appended at most an
// accent and a character, each a valid one, and a typed character that is not a control or a
// space is written, alone or with the accent waiting before it composed into it.
func checkAPress(test *testing.T, before, after []rune, kind byte, key press, waiting rune) {
	test.Helper()
	if len(after) < len(before) || !slices.Equal(after[:len(before)], before) || len(after)-len(before) > mostRunesAPressWrites {
		test.Fatalf("a press turned %q into %q", string(before), string(after))
	}
	added := after[len(before):]
	for _, character := range added {
		if !utf8.ValidRune(character) {
			test.Fatalf("a press wrote %X, which is no character", character)
		}
	}
	if kind != typingPress || key.character <= ' ' || key.character == deleteCharacter {
		return
	}
	composed, isComposed := grapheme.Composed(key.character, waiting)
	if !slices.Contains(added, key.character) && (!isComposed || !slices.Equal(added, []rune{composed})) {
		test.Fatalf("typing %q after %U wrote %q", key.character, waiting, string(added))
	}
}
