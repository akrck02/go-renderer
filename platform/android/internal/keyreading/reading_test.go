package keyreading

import (
	"os"
	"strings"
	"testing"

	"github.com/akrck02/go-renderer/input"
)

// deadAcute is what Android's getUnicodeChar gives a dead acute key (´): the combining acute, with
// the combiningAccent bit, which is an int32's sign bit, as Java's int carries it.
var deadAcute = func() int32 {
	bits := uint32(0x0301) | combiningAccent
	return int32(bits)
}()

// types is a character function for a key that types one character.
func types(character int32) func() int32 { return func() int32 { return character } }

// pressAndLetGo passes a key's press, then its release, and tells whether the program took both.
func pressAndLetGo(reader *Reader, state *input.State, press Press, character func() int32) bool {
	press.Pressed = true
	took := reader.Pass(state, press, character)
	press.Pressed = false
	return reader.Pass(state, press, character) && took
}

// Ctrl+C copies: a shortcut types nothing, as on a desktop, though Android would give it its
// letter, and Android is not even asked; the key itself still reaches the program.
func TestAShortcutTypesNothingButItsKeyIsPressed(test *testing.T) {
	state, reader := input.NewState(), Reader{}
	asked := 0
	reader.Pass(state, Press{Key: input.KeyC, Pressed: true, Shortcut: true}, func() int32 { asked++; return 'c' })
	if state.TypedText() != "" || asked != 0 {
		test.Errorf("a shortcut typed %q, and Android was asked %d times", state.TypedText(), asked)
	}
	if !state.Down(input.KeyC) {
		test.Error("the shortcut's key is not held")
	}
}

// A dead key held down repeats; its accent waits once for the next letter, not once per repeat.
func TestADeadKeyHeldDownWaitsOnceForTheNextLetter(test *testing.T) {
	state, reader := input.NewState(), Reader{}
	reader.Pass(state, Press{Pressed: true}, types(deadAcute))
	reader.Pass(state, Press{Pressed: true, Repeated: true}, types(deadAcute))
	reader.Pass(state, Press{Pressed: true, Repeated: true}, types(deadAcute))
	reader.Pass(state, Press{}, types(deadAcute))
	pressAndLetGo(&reader, state, Press{Key: input.KeyE}, types('e'))
	if typed := state.TypedText(); typed != "é" {
		test.Errorf("a dead acute held, then e, typed %q, want é", typed)
	}
}

// Backspace after a dead key takes the waiting accent back, as Android's own fields do, and
// deletes nothing: neither its press nor its release reaches the text field.
func TestABackspaceTakesAWaitingAccentBackAndDeletesNothing(test *testing.T) {
	state, reader := input.NewState(), Reader{}
	pressAndLetGo(&reader, state, Press{}, types(deadAcute))
	if !pressAndLetGo(&reader, state, Press{Key: input.KeyBackspace}, types(0)) {
		test.Error("the Backspace that took the accent back was left to Android")
	}
	if state.Typed(input.KeyBackspace) {
		test.Error("the Backspace that took the accent back reached the text field")
	}
	pressAndLetGo(&reader, state, Press{Key: input.KeyE}, types('e'))
	if typed := state.TypedText(); typed != "e" {
		test.Errorf("after the accent was taken back, e typed %q", typed)
	}
	pressAndLetGo(&reader, state, Press{Key: input.KeyBackspace}, types(0))
	if !state.Typed(input.KeyBackspace) {
		test.Error("a Backspace with no accent waiting did not reach the text field")
	}
}

// The Backspace that takes a waiting accent back leaves the program nothing to read in its step,
// press or release: no key held, typed or let go, and no input to wake for. Its release is the
// release of a key the program never saw go down.
func TestABackspaceThatTakesAnAccentBackLeavesNoTraceOfItsPressOrItsRelease(test *testing.T) {
	state, reader := input.NewState(), Reader{}
	pressAndLetGo(&reader, state, Press{}, types(deadAcute))
	state.Feed().EndFrame()
	reader.Pass(state, Press{Key: input.KeyBackspace, Pressed: true}, types(0))
	if state.Down(input.KeyBackspace) || state.Feed().HasInput() {
		test.Error("the press that took the accent back reached the program")
	}
	reader.Pass(state, Press{Key: input.KeyBackspace}, types(0))
	if state.Down(input.KeyBackspace) || state.Typed(input.KeyBackspace) || state.Feed().HasInput() {
		test.Error("the release of the Backspace that took the accent back reached the program")
	}
	pressAndLetGo(&reader, state, Press{Key: input.KeyBackspace}, types(0))
	if !state.Typed(input.KeyBackspace) {
		test.Error("the next Backspace, with no accent waiting, did not reach the text field")
	}
}

// The system's Back (a key, or the gesture) goes back once in the program, not once more for each
// repeat while it is held; Android is told the program took it.
func TestTheBackKeyGoesBackOnceWhileHeld(test *testing.T) {
	state, reader := input.NewState(), Reader{}
	if !reader.Pass(state, Press{Back: true, Pressed: true, Repeated: true}, types(0)) {
		test.Error("a held Back was left to Android")
	}
	if state.TakeBack() {
		test.Error("a repeat of a held Back went back")
	}
	reader.Pass(state, Press{Back: true, Pressed: true}, types(0))
	if !state.TakeBack() {
		test.Error("a Back pressed did not go back")
	}
}

// A key the program neither knows nor types with (a volume key) is left to Android, which then
// does its own (the volume changes); one that types a character the input has no key for (ñ) is
// the program's.
func TestAKeyThatNeitherNamesNorTypesIsLeftToAndroid(test *testing.T) {
	state, reader := input.NewState(), Reader{}
	if reader.Pass(state, Press{Pressed: true}, types(0)) {
		test.Error("a key with no name and no character was taken from Android")
	}
	if !reader.Pass(state, Press{Pressed: true}, types('ñ')) || state.TypedText() != "ñ" {
		test.Errorf("a key that types ñ was left to Android, or typed %q", state.TypedText())
	}
}

// Press's comment sends a reader to the android package's file where the drawing thread reads key
// events: the file it names must be the one that makes presses (after a split it once named
// input.go, which holds the pointers alone).
func TestTheFilePressesCommentNamesMakesThePresses(test *testing.T) {
	source, err := os.ReadFile("reading.go")
	if err != nil {
		test.Fatal(err)
	}
	const named = "the android package's key_events.go"
	if !strings.Contains(string(source), named) {
		test.Fatalf("Press's comment no longer says %s: name the file that makes presses, and check it here", named)
	}
	android, err := os.ReadFile("../../key_events.go")
	if err != nil {
		test.Fatal(err)
	}
	if !strings.Contains(string(android), "keyreading.Press{") {
		test.Errorf("Press's comment says presses are made in %s, but no keyreading.Press is made there", named)
	}
}

// Keys come many a second while someone types or plays: passing them allocates nothing, whether
// they type nothing (an arrow, a shortcut, Back) or type a letter, an accent waiting for it, or
// both composed, once the input's text has grown.
func TestPassingKeysAllocatesNothing(test *testing.T) {
	state, reader := input.NewState(), &Reader{}
	typesNothing := func() int32 { return 0 }
	presses := []Press{
		{Key: input.KeyLeft, Pressed: true}, {Key: input.KeyLeft, Pressed: true, Repeated: true}, {Key: input.KeyLeft},
		{Key: input.KeyC, Pressed: true, Shortcut: true}, {Key: input.KeyC, Shortcut: true},
		{Back: true, Pressed: true}, {Back: true},
	}
	typing := []int32{'a', deadKey(0x301), 'e', deadKey(0x301), 'x'}
	passAll := func() {
		for _, press := range presses {
			reader.Pass(state, press, typesNothing)
		}
		for _, character := range typing {
			reader.Pass(state, Press{Pressed: true}, func() int32 { return character })
		}
		state.Feed().EndFrame()
	}
	passAll()
	if allocations := testing.AllocsPerRun(100, passAll); allocations != 0 {
		test.Errorf("passing the keys allocated %v times", allocations)
	}
}

// The activity pauses while W is held (letGo releases everything, input.Feed.ReleaseEverything),
// and resumes with W still down: Android goes on repeating it, with a repeat count above 0 and no
// first press. Pass hands a repeat to RepeatKey, which only types again, so W stays up and a
// walker stands still while its key is held: the browser's bug of round 322, on Android's path.
func TestAKeyStillHeldWhenTheActivityResumesIsHeld(test *testing.T) {
	test.Skip("hunter: a key repeated after the activity resumed is typed but never held (round 323)")
	state, reader := input.NewState(), Reader{}
	reader.Pass(state, Press{Key: input.KeyW, Pressed: true}, types('w'))
	state.Feed().EndFrame()
	state.Feed().ReleaseEverything() // the activity paused
	state.Feed().EndFrame()
	reader.Pass(state, Press{Key: input.KeyW, Pressed: true, Repeated: true}, types('w'))
	if !state.Down(input.KeyW) {
		test.Fatal("W is held and repeating, yet the input reads it as up")
	}
	reader.Pass(state, Press{Key: input.KeyW}, types('w'))
	state.Feed().EndFrame()
	if state.Down(input.KeyW) {
		test.Error("W let go is still down")
	}
}

// Back held down repeats, as any key, but it is one back: a dialog closes, not the dialog and
// the program after it.
func TestBackHeldDownIsOneBack(test *testing.T) {
	state, reader := input.NewState(), Reader{}
	reader.Pass(state, Press{Back: true, Pressed: true}, types(0))
	state.Feed().EndFrame()
	if !state.Feed().BackUnanswered() {
		test.Fatal("the first Back is not seen")
	}
	state, reader = input.NewState(), Reader{}
	for range 3 {
		reader.Pass(state, Press{Back: true, Pressed: true, Repeated: true}, types(0))
	}
	reader.Pass(state, Press{Back: true}, types(0))
	state.Feed().EndFrame()
	if state.Feed().BackUnanswered() {
		test.Error("Back's repeats and its release are a back of their own")
	}
}
