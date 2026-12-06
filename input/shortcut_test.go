package input

import "testing"

// A hardware keyboard's Ctrl+C, Ctrl+V and Ctrl+Z are a text field's copy, paste and undo, not
// letters, while Alt and AltGr still type a layout's characters.
func TestAShortcutTypesNothingButAltStillTypes(test *testing.T) {
	for _, each := range []struct {
		name               string
		control, alt, meta bool
		want               bool
	}{
		{"a letter alone", false, false, false, false},
		{"Control and a letter", true, false, false, true},
		{"Meta (Search, Command) and a letter", false, false, true, true},
		{"Alt and a letter, a layout's Alt character", false, true, false, false},
		{"Control and Alt, AltGr on some keyboards", true, true, false, false},
	} {
		if got := IsShortcut(each.control, each.alt, each.meta); got != each.want {
			test.Errorf("%s: a shortcut %v, want %v", each.name, got, each.want)
		}
	}
}
