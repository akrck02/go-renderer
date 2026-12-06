package android

// isShortcut tells whether a key pressed with these modifiers held is a shortcut, which types
// nothing, as the browser and the desktop count it: Meta, or Control without Alt. Android itself
// would give Ctrl+C its letter, so a text field would type a c instead of copying. Alt alone
// types (a layout's Alt characters, the emulator's Alt+E accent), and so does Control with Alt,
// which some keyboards send for AltGr.
func isShortcut(control, alt, meta bool) bool {
	return meta || control && !alt
}
