// Package deadkeys writes what a keyboard's dead keys type: a dead key types nothing, and its
// accent goes on the next character, as Unicode composes them (´ then e is é, grapheme.Composed). It is plain Go,
// with no device behind it, so the rules are tested on any computer; Android's key reading
// (keyreading) reads the keys and tells the Composer which are dead and which type.
package deadkeys

import (
	"unicode/utf8"

	"github.com/akrck02/go-renderer/internal/grapheme"
)

// spacingAccents are the characters that stand for a dead key's accent on nothing, by its
// combining accent, where Unicode has one. An accent with none (a hook above, a dot below) is
// written as its combining accent after a space.
var spacingAccents = map[rune]rune{
	0x300: '`', 0x301: '´', 0x302: '^', 0x303: '~', 0x304: '¯', 0x306: '˘', 0x307: '˙', 0x308: '¨',
	0x30a: '˚', 0x30b: '˝', 0x30c: 'ˇ', 0x327: '¸', 0x328: '˛',
}

// Composer turns key presses into text, keeping a dead key's accent until the next character,
// which it goes on. Its zero value waits for no accent.
type Composer struct {
	pending rune // the combining accent of the last dead key, or 0
	// named is the accent the platform named the waiting dead key by, which is what it writes for
	// the accent alone, as Android's own fields do (getDeadChar): English (US), International's
	// apostrophe then a space is an apostrophe. 0 when the key was named by its combining accent.
	named rune
}

// Type appends to text what a key that types a character adds, and gives text back, as append
// does: a caller that hands the same buffer back each time (text[:0]) types without allocating.
// For the character after a dead key, that is what Unicode composes from both, or else the accent
// the key was named by then the character (US International's n ' t is "n't"). A dead key named by its combining accent gives the spacing
// accent then the character, or else the character then the combining accent, never before it,
// where it would go on the character typed before. Control characters type nothing, but end a
// waiting accent (control).
func (composer *Composer) Type(text []rune, character rune) []rune {
	if character < ' ' || character == 0x7f {
		return composer.control(text, character)
	}
	pending := composer.pending
	if pending == 0 {
		return append(text, character)
	}
	if character == ' ' {
		return composer.writeAlone(text)
	}
	named := composer.named
	composer.pending, composer.named = 0, 0
	if accented, found := grapheme.Composed(character, pending); found {
		return append(text, accented)
	}
	if named != 0 {
		return append(text, named, character)
	}
	if spacing, found := spacingAccents[pending]; found {
		return append(text, spacing, character)
	}
	return append(text, character, validAccent(pending))
}

// The control characters that end a waiting accent, as Android's own text fields end it.
const (
	backspaceCharacter = 0x08
	deleteCharacter    = 0x7f
	escapeCharacter    = 0x1b
)

// control appends what a control character does to a waiting accent. Enter and Tab write it first, so
// it stays before the line break or the tab rather than going on the next line's first letter;
// Backspace, Delete and Escape take it back. Any other (a key that types nothing, as Shift, which
// a capital after the accent needs) leaves it waiting.
func (composer *Composer) control(text []rune, character rune) []rune {
	switch character {
	case '\n', '\r', '\t':
		if composer.pending == 0 {
			return text
		}
		return composer.writeAlone(text)
	case backspaceCharacter, deleteCharacter, escapeCharacter:
		composer.TakeBack()
	}
	return text
}

// TakeBack forgets a waiting accent, and tells whether there was one: a Backspace that takes an
// accent back deletes nothing else.
func (composer *Composer) TakeBack() bool {
	waiting := composer.pending != 0
	composer.pending, composer.named = 0, 0
	return waiting
}

// DeadKey keeps a dead key's combining accent for the next character, and appends nothing to
// text, unless one was already waiting: that one is appended alone, and the same accent twice
// types it once, as a keyboard's way to write the accent itself. named is the accent the platform named the key by,
// written for the accent alone, or 0 to write its spacing form.
func (composer *Composer) DeadKey(text []rune, accent, named rune) []rune {
	if composer.pending == 0 {
		composer.pending, composer.named = accent, named
		return text
	}
	same := composer.pending == accent
	written := composer.writeAlone(text)
	if !same {
		composer.pending, composer.named = accent, named
	}
	return written
}

// writeAlone appends the waiting accent on nothing, and forgets it: the accent the dead key was
// named by, or else what alone gives.
func (composer *Composer) writeAlone(text []rune) []rune {
	pending, named := composer.pending, composer.named
	composer.pending, composer.named = 0, 0
	if named != 0 {
		return append(text, named)
	}
	return appendAlone(text, pending)
}

// appendAlone appends what stands for an accent on nothing: its spacing form, or else the
// combining accent on a space, as Unicode writes an accent alone.
func appendAlone(text []rune, accentMark rune) []rune {
	if spacing, found := spacingAccents[accentMark]; found {
		return append(text, spacing)
	}
	return append(text, ' ', validAccent(accentMark))
}

// validAccent is an accent, or the replacement character for a value that is not one Unicode can
// hold.
func validAccent(accentMark rune) rune {
	if !utf8.ValidRune(accentMark) {
		return utf8.RuneError
	}
	return accentMark
}
