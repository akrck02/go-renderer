//go:build !linux || android

package fontfiles

// DesktopFonts is where a desktop names its fonts; elsewhere none is named, and they are looked
// for by name (InterfaceFontsIn).
func DesktopFonts() (fonts InterfaceFonts, found bool) { return InterfaceFonts{}, false }
