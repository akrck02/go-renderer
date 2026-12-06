//go:build js && wasm

package browser

import (
	"testing"

	"github.com/akrck02/go-renderer/input"
)

// A key is let go of as it was read when pressed, and only once no other place stands for it: the
// two Shifts are one KeyShift, so letting go of the first lets go of nothing.
func TestTheKeyboardLetsGoOfAKeyOnlyWhenNoPlaceHoldsIt(test *testing.T) {
	var keys keyboard
	keys.hold("ShiftLeft", heldKey{key: input.KeyShift})
	keys.hold("ShiftRight", heldKey{key: input.KeyShift})
	if _, released := keys.release("ShiftLeft"); released {
		test.Fatal("letting go of one Shift let go of KeyShift while the other is down")
	}
	if key, released := keys.release("ShiftRight"); !released || key != input.KeyShift {
		test.Fatalf("letting go of the last Shift gave %v (%v), want KeyShift", key, released)
	}
	if _, released := keys.release("ShiftRight"); released {
		test.Error("a place let go of twice let go of a key again")
	}
}

// On a Mac a key let go while Command is down sends no keyup: the keys pressed during Command are
// let go of with it, and those pressed before it stay held.
func TestTheKeyboardLetsGoOfTheKeysPressedDuringCommand(test *testing.T) {
	var keys keyboard
	keys.hold("KeyW", heldKey{key: input.KeyW})
	keys.hold("KeyC", heldKey{key: input.KeyC, duringCommand: true})
	var letGo []input.Key
	keys.releaseHeldDuringCommand(func(key input.Key) { letGo = append(letGo, key) })
	if len(letGo) != 1 || letGo[0] != input.KeyC || !keys.holds(input.KeyW) || keys.holds(input.KeyC) {
		test.Fatalf("let go of %v; W held %v, C held %v; want only C let go", letGo, keys.holds(input.KeyW), keys.holds(input.KeyC))
	}
}

// What a place writes without Shift, learnt from the layout, is how it is read with Shift too; a
// layout that changes forgets it, and a US = place that writes something else is no key.
func TestTheKeyboardReadsAPlaceByWhatTheLayoutSaysItWrites(test *testing.T) {
	var keys keyboard
	keys.learnPlace("BracketRight", "+") // the Spanish + key
	if key, known := keys.read("BracketRight", "*", true, false); !known || key != input.KeyPlus {
		test.Fatalf("the Spanish + key with Shift reads %v (%v), want KeyPlus", key, known)
	}
	keys.learnPlace("BracketRight", "]") // back to a US layout
	if key, _ := keys.read("BracketRight", "}", true, false); key == input.KeyPlus {
		test.Error("a place the new layout gives ] still reads as KeyPlus")
	}
	keys.learnPlace("Equal", "¡")
	if _, known := keys.read("Equal", "¡", false, false); known {
		test.Error("the US = place writing ¡ reads as a key")
	}
}
