package input

// IsShortcut tells whether a key pressed with these modifiers held is a shortcut, which types
// nothing: Meta (Command, Search), or Control without Alt, as browsers and desktops count it. Each
// backend that has to tell typing from shortcuts asks it, so the rule is the same on every device.
// Android itself would give Ctrl+C its letter, so a text field would type a c instead of copying.
// Alt alone types (a layout's Alt characters, the emulator's Alt+E accent), and so does Control
// with Alt, which is AltGr on Windows and some keyboards: it types "@", "€" and the brackets on many
// European layouts.
func IsShortcut(control, alt, meta bool) bool {
	return meta || control && !alt
}
