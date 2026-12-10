package overlay

import (
	"runtime"

	"github.com/akrck02/go-renderer/overlay/internal/fontfiles"
)

// SystemFonts are the fonts the system draws its own interface with, so a program reads like the
// rest of the device and like a web page using system-ui on it, and the one it reads code in
// (Mono). The medium weight is the regular one, as a browser draws it when the font has no medium.
// A desktop that names its fonts (GNOME's settings, or fontconfig's sans-serif and monospace) is
// asked first; otherwise the fonts are looked for in DefaultFontFolders. When no known interface
// font is there it returns SystemFontNotFound, with the Go fonts for the interface (and the
// system's monospaced font, if one was found).
func SystemFonts() (Fonts, error) {
	if found, isNamed := fontfiles.DesktopFonts(); isNamed {
		return fontsOf(found), nil
	}
	return systemFontsFoundIn(DefaultFontFolders())
}

// systemFontsFoundIn are the system's interface fonts found by name in folders, or
// SystemFontNotFound with the Go fonts when none of them is there.
func systemFontsFoundIn(folders []string) (Fonts, error) {
	found, isFound := fontfiles.InterfaceFontsIn(folders, runtime.GOOS)
	if !isFound {
		return Fonts{Mono: found.Mono.Data, monoIndex: found.Mono.Index}, SystemFontNotFound
	}
	return fontsOf(found), nil
}

// fontsOf are the interface fonts found as Fonts, the medium weight the regular one.
func fontsOf(found fontfiles.InterfaceFonts) Fonts {
	return Fonts{Regular: found.Regular.Data, Medium: found.Regular.Data, Bold: found.Bold.Data, Mono: found.Mono.Data,
		regularIndex: found.Regular.Index, mediumIndex: found.Regular.Index, boldIndex: found.Bold.Index,
		monoIndex: found.Mono.Index}
}
