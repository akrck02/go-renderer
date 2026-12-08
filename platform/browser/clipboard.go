//go:build js && wasm

package browser

import "syscall/js"

func (canvas *Canvas) pasted(event js.Value) {
	text := event.Get("clipboardData").Call("getData", "text")
	if clipboard, isPageClipboard := canvas.state.Clipboard.(*pageClipboard); isPageClipboard {
		clipboard.text = text.String()
	}
}

// pageClipboard keeps copied text for the page. Copying also offers it to the system clipboard;
// reading the system's needs a permission, so pasting takes the text the browser's paste event
// brings (Control or Command and V).
type pageClipboard struct{ text string }

func (clipboard *pageClipboard) ClipboardText() string { return clipboard.text }

func (clipboard *pageClipboard) SetClipboardText(text string) {
	clipboard.text = text
	system := js.Global().Get("navigator").Get("clipboard")
	if system.IsUndefined() {
		return
	}
	system.Call("writeText", text) // a promise; failing (no permission) leaves the page's copy
}
