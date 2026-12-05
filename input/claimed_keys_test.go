package input

import "testing"

func TestAClaimedKeyboardHidesAKeyPressedTwice(test *testing.T) {
	test.Skip("hunter: Unclaimed clears held, pressed and typed keys but not pressed-twice, so a double Shift typed into a field still reaches the viewer's shortcuts (severity 2)")
	state, clock := newStateWithClock()
	tap(state, clock, KeyShift)
	state.Feed().SetKey(KeyShift, true)
	state.ClaimKeyboard() // a text field has the keyboard
	free := state.Unclaimed()
	if free.Pressed(KeyShift) {
		test.Fatal("the claimed press reaches the copy")
	}
	if free.PressedTwice(KeyShift) {
		test.Fatal("the claimed double press reaches the copy")
	}
}

func TestLiftingAFingerThatIsNotDownChangesNothing(test *testing.T) {
	state := NewState()
	state.Feed().SetTouch(1, 10, 20)
	state.Feed().LiftTouch(7)
	touches := state.Touches()
	if len(touches) != 1 || touches[0] != (Touch{Finger: 1, X: 10, Y: 20}) {
		test.Fatalf("touches %+v, want only finger 1 at (10, 20)", touches)
	}
}
