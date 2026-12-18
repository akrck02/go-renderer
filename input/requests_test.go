package input

import "testing"

type memoryClipboard struct{ text string }

func (clipboard *memoryClipboard) ClipboardText() string { return clipboard.text }

func (clipboard *memoryClipboard) SetClipboardText(text string) { clipboard.text = text }

func TestTheClipboardAndTheCursorShapeGoThroughTheState(test *testing.T) {
	state := NewState()
	state.SetClipboardText("lost")
	if state.ClipboardText() != "" {
		test.Fatal("without a clipboard, nothing is kept")
	}
	state.Clipboard = &memoryClipboard{}
	state.SetClipboardText("Faro")
	if state.ClipboardText() != "Faro" {
		test.Fatal("the clipboard keeps the text")
	}
	state.SetCursorShape(CursorText)
	state.Feed().EndFrame()
	if state.CursorShape() != CursorText {
		test.Fatal("the cursor shape stays until changed")
	}
}

func TestARequestForTheWholeScreenOrALockedCursorOutlivesTheStep(test *testing.T) {
	state := NewState()
	state.SetFullscreen(true)
	state.LockCursor(true)
	state.Feed().EndFrame()
	if !state.Fullscreen() || !state.CursorLocked() {
		test.Fatal("the end of a step undid what the program asked for")
	}
}
