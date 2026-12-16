package input

import "testing"

// The browser and Android find a letter or a digit by its offset from KeyA or Key0, so each one
// must sit at its own offset, not only the last: KeyB and KeyC swapped would keep KeyZ 25 keys
// after KeyA, and a browser's "KeyB" would then press KeyC.
func TestLettersAndDigitsRunInOrder(test *testing.T) {
	letters := []Key{KeyA, KeyB, KeyC, KeyD, KeyE, KeyF, KeyG, KeyH, KeyI, KeyJ, KeyK, KeyL, KeyM,
		KeyN, KeyO, KeyP, KeyQ, KeyR, KeyS, KeyT, KeyU, KeyV, KeyW, KeyX, KeyY, KeyZ}
	for offset, key := range letters {
		if key != KeyA+Key(offset) {
			test.Errorf("Key%c is %d keys after KeyA, want %d", 'A'+offset, key-KeyA, offset)
		}
	}
	digits := []Key{Key0, Key1, Key2, Key3, Key4, Key5, Key6, Key7, Key8, Key9}
	for offset, key := range digits {
		if key != Key0+Key(offset) {
			test.Errorf("Key%c is %d keys after Key0, want %d", '0'+offset, key-Key0, offset)
		}
	}
}
