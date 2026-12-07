package deadkeys

import "testing"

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
