//go:build js && wasm

package browser

import (
	"syscall/js"

	"github.com/akrck02/go-renderer/input"
)

// keyboard is what the canvas knows of the keyboard's places (KeyboardEvent.code): the keys held,
// as each was read when pressed, and what each place writes without Shift, learnt from presses
// and from the layout. It reads a press as an input key; the canvas tells the input. Its zero
// value knows nothing yet.
type keyboard struct {
	// held are the keys held, by place: what each was read as when pressed, so its release lets go
	// of the same key whatever it prints by then.
	held map[string]heldKey
	// readByCharacter are the places known to write a character of keysByCharacter without
	// Shift, by a press without it or by the layout (readLayout), as the desktop reads them
	// whether Shift is held or not.
	readByCharacter map[string]input.Key
	// writesOther are the places of placesKnownByCharacter known, by the layout or by a press
	// without Shift, to write neither + nor -: no key at all, as on the desktop.
	writesOther map[string]bool
}

// heldKey is a key held: the input key it was read as, and whether Command was held as it was pressed.
type heldKey struct {
	key           input.Key
	duringCommand bool
}

// read is the input key a press stands for (keyOf), Shift held either by the event's word or
// by a Shift key held. A place read by its character without Shift is read so with Shift too, as
// on the desktop: the Spanish + key stays KeyPlus when Shift makes it write "*". A US = or - place
// seen writing something else with no modifier is no key (placesKnownByCharacter). Only a press
// with no modifier at all (modified: Alt or Option, Control or Command held) teaches what a place
// writes: on a Mac, Option with = writes "≠".
func (keyboard *keyboard) read(code, key string, shiftKey, modified bool) (input.Key, bool) {
	if shiftKey || keyboard.holds(input.KeyShift) {
		return keyboard.readPlace(code, key)
	}
	mapped, known := keyOf(code, key, false)
	if _, byCharacter := keysByCharacter[key]; known && byCharacter {
		if !modified {
			keyboard.rememberReading(code, mapped)
			delete(keyboard.writesOther, code)
		}
		return mapped, true
	}
	if modified {
		return keyboard.readPlace(code, key)
	}
	if placesKnownByCharacter[code] {
		keyboard.rememberWritingOther(code)
		return input.KeyUnknown, false
	}
	return mapped, known
}

// readPlace is the input key a press stands for when what it writes is not what its place writes
// alone (Shift or another modifier is held): what the place was read as with no modifier, by a
// press or by the layout, or else what keyOf makes of it.
func (keyboard *keyboard) readPlace(code, key string) (input.Key, bool) {
	if keyboard.writesOther[code] {
		return input.KeyUnknown, false
	}
	if remembered, found := keyboard.readByCharacter[code]; found {
		return remembered, true
	}
	return keyOf(code, key, true)
}

// learnPlace takes what the layout says a place writes without Shift: a place that writes + or -
// is read by that character, and what an earlier layout said of a place that now writes something
// else is forgotten. The US = and - places that write something else are no key.
func (keyboard *keyboard) learnPlace(code, character string) {
	if key, found := keysByCharacter[character]; found {
		keyboard.rememberReading(code, key)
		delete(keyboard.writesOther, code)
		return
	}
	delete(keyboard.readByCharacter, code)
	if placesKnownByCharacter[code] {
		keyboard.rememberWritingOther(code)
	}
}

// rememberReading remembers that a place writes, without Shift, the character of this key.
func (keyboard *keyboard) rememberReading(code string, key input.Key) {
	if keyboard.readByCharacter == nil {
		keyboard.readByCharacter = map[string]input.Key{}
	}
	keyboard.readByCharacter[code] = key
}

// rememberWritingOther remembers that a place of placesKnownByCharacter writes neither + nor -.
func (keyboard *keyboard) rememberWritingOther(code string) {
	if keyboard.writesOther == nil {
		keyboard.writesOther = map[string]bool{}
	}
	keyboard.writesOther[code] = true
}

// holds tells whether some key held was read as this input key.
func (keyboard *keyboard) holds(key input.Key) bool {
	for _, held := range keyboard.held {
		if held.key == key {
			return true
		}
	}
	return false
}

// hold remembers a key pressed at a place, for its release.
func (keyboard *keyboard) hold(code string, held heldKey) {
	if keyboard.held == nil {
		keyboard.held = map[string]heldKey{}
	}
	keyboard.held[code] = held
}

// release forgets the key held at a place, and gives the input key to let go of: none when the
// place held nothing, or when another place stands for the same key (the other Shift) and is
// still down.
func (keyboard *keyboard) release(code string) (input.Key, bool) {
	held, found := keyboard.held[code]
	if !found {
		return input.KeyUnknown, false
	}
	delete(keyboard.held, code)
	if keyboard.holds(held.key) {
		return input.KeyUnknown, false
	}
	return held.key, true
}

// releaseHeldDuringCommand releases the keys pressed while Command was held, calling letGo with
// each input key to let go of.
func (keyboard *keyboard) releaseHeldDuringCommand(letGo func(input.Key)) {
	for code, held := range keyboard.held {
		if !held.duringCommand {
			continue
		}
		if key, released := keyboard.release(code); released {
			letGo(key)
		}
	}
}

// forgetHeld forgets every key held, as the focus goes: the input lets go of them itself.
func (keyboard *keyboard) forgetHeld() { clear(keyboard.held) }

func (canvas *Canvas) keyPressed(event js.Value) {
	canvas.answerRequests(true) // a key lets a page take the whole screen, and lock the pointer
	shortcut := input.IsShortcut(event.Get("ctrlKey").Bool(), event.Get("altKey").Bool(), event.Get("metaKey").Bool())
	// each string read from the event is a copy of its own, so each is read once
	code, written := event.Get("code").String(), event.Get("key").String()
	modified := event.Get("altKey").Truthy() || event.Get("ctrlKey").Truthy() || event.Get("metaKey").Truthy()
	if key, known := canvas.keys.read(code, written, event.Get("shiftKey").Truthy(), modified); known {
		repeated := event.Get("repeat").Bool()
		if repeated {
			canvas.state.Feed().RepeatKey(key) // a press, when the key went down before the focus came
		} else {
			canvas.state.Feed().SetKey(key, true)
		}
		if _, held := canvas.keys.held[code]; !repeated || !held {
			canvas.keys.hold(code, heldKey{key: key, duringCommand: event.Get("metaKey").Bool()})
		}
	}
	if text, typed := typedText(written, shortcut); typed {
		for _, character := range text {
			canvas.state.Feed().AddCharacter(character)
		}
	}
	if !keepsDefault(code, shortcut) {
		event.Call("preventDefault")
	}
}

// keepsDefault tells whether the browser should still act on a key: copy, cut and paste, so the
// paste event brings the system clipboard's text, and reloading the page.
func keepsDefault(code string, shortcut bool) bool {
	if !shortcut {
		return false
	}
	switch code {
	case "KeyC", "KeyX", "KeyV", "KeyR":
		return true
	}
	return false
}

// keyReleased lets go of the key pressed at the event's place. When the last Command is let go,
// it also lets go of the keys pressed while it was held: on a Mac, browsers send no keyup for
// a key let go while Command is down, so those keys would stay held until the page lost the focus.
func (canvas *Canvas) keyReleased(event js.Value) {
	if key, released := canvas.keys.release(event.Get("code").String()); released {
		canvas.letGo(key)
	}
	if event.Get("metaKey").Bool() {
		return // a Command is still held: the keys pressed with it may still be down
	}
	canvas.keys.releaseHeldDuringCommand(canvas.letGo)
}

// letGo tells the input a key went up.
func (canvas *Canvas) letGo(key input.Key) { canvas.state.Feed().SetKey(key, false) }

// lostFocus lets go of everything held when the canvas loses the focus: the releases and the
// fingers' lifts would never arrive, so a camera would keep turning, and the next touch would
// count as a second finger and never become the pointer.
func (canvas *Canvas) lostFocus() {
	canvas.state.Feed().ReleaseEverything()
	canvas.keys.forgetHeld()
	canvas.buttons = 0 // released above
	canvas.fingers.Cancel(canvas.state)
}
