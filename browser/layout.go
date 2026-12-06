//go:build js && wasm

package browser

import "syscall/js"

// readLayout asks the browser what each key writes without Shift on the keyboard's layout
// (navigator.keyboard.getLayoutMap, in Chromium browsers only), and reads the keys that write +
// or - by it from then on, with Shift held too, as the desktop reads them: on such a browser the
// Spanish + key is KeyPlus the first time it is pressed, with Shift or not. Elsewhere it does
// nothing, and shiftedPartners and earlier presses tell. The answer comes later; finished, when
// not nil, is called once it has been read, or at once when there is nothing to ask.
func (canvas *Canvas) readLayout(finished func()) {
	done := func() {
		if finished != nil {
			finished()
		}
	}
	keyboard := js.Global().Get("navigator").Get("keyboard")
	if !keyboard.Truthy() || !keyboard.Get("getLayoutMap").Truthy() {
		done()
		return
	}
	var read, refused js.Func
	release := func() {
		read.Release()
		refused.Release()
	}
	read = js.FuncOf(func(_ js.Value, arguments []js.Value) any {
		canvas.rememberLayout(arguments[0])
		release()
		done()
		return nil
	})
	refused = js.FuncOf(func(js.Value, []js.Value) any {
		release() // a page in a frame may not ask: the other ways still tell
		done()
		return nil
	})
	keyboard.Call("getLayoutMap").Call("then", read, refused)
}

// rememberLayout reads a layout map's places that write + or - without Shift by that character,
// and forgets what an earlier layout said of the places that now write something else: after a
// switch from Spanish to US, the key that wrote + writes ] again. The US = and - places that write
// something else are no key (placesKnownByCharacter).
func (canvas *Canvas) rememberLayout(layout js.Value) {
	each := js.FuncOf(func(_ js.Value, arguments []js.Value) any {
		character, code := arguments[0].String(), arguments[1].String()
		if key, found := keysByCharacter[character]; found {
			canvas.rememberReading(code, key)
			delete(canvas.writesOther, code)
			return nil
		}
		delete(canvas.readByCharacter, code)
		if placesKnownByCharacter[code] {
			canvas.rememberWritingOther(code)
		}
		return nil
	})
	defer each.Release()
	layout.Call("forEach", each)
}
