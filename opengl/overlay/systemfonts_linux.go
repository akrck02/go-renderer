//go:build linux && !android

package overlay

import (
	"os/exec"
	"strconv"
	"strings"
)

// desktopFonts are the fonts the desktop is set to: the families GNOME's settings name (which
// most desktops keep), or else fontconfig's sans-serif and monospace, found with fc-match. Without
// fc-match, or a file it names, it returns SystemFontNotFound and the fonts are looked for by name.
func desktopFonts() (Fonts, error) {
	family := desktopFamily("font-name", "sans-serif")
	regular := matchedFont(family)
	if regular.data == nil {
		return Fonts{}, SystemFontNotFound
	}
	bold := regular
	// a variable font holds every weight in one file: fc-match then names the same one
	if found := matchedFont(family + ":bold"); found.data != nil && (found.path != regular.path || found.index != regular.index) {
		bold = found
	} else {
		found.release() // the regular's own font, or none: not handed out
	}
	mono := matchedFont(desktopFamily("monospace-font-name", "monospace"))
	return Fonts{Regular: regular.data, Medium: regular.data, Bold: bold.data, Mono: mono.data,
		regularIndex: regular.index, mediumIndex: regular.index, boldIndex: bold.index, monoIndex: mono.index}, nil
}

// fontPlaceMask keeps the part of fontconfig's index that is a font's place in its file, the
// lower 16 bits; above them it writes a variable font's named instance.
const fontPlaceMask = 1<<16 - 1

// matchedFile is a font file fontconfig names, and which font of it is meant: its place in a
// collection (.ttc), 0 for a file of one font.
type matchedFile struct {
	path  string
	index int
	data  []byte
	// release lets the file's mapping go, for one found and then not handed out; a no-op
	// for no file
	release func()
}

// desktopFamily is the family a GNOME setting names, or fallback where there is no such setting.
func desktopFamily(setting, fallback string) string {
	output, err := exec.Command("gsettings", "get", "org.gnome.desktop.interface", setting).Output()
	if err != nil {
		return fallback // no gsettings, or not a GNOME setting here: fontconfig's own choice
	}
	if family := familyOf(string(output)); family != "" {
		return family
	}
	return fallback
}

// familyOf reads the family out of a GNOME font setting as gsettings prints it, the size after
// it: "'Adwaita Sans 11'" is "Adwaita Sans".
func familyOf(setting string) string {
	name := strings.Trim(strings.TrimSpace(setting), "'")
	words := strings.Fields(name)
	if len(words) > 1 && strings.Trim(words[len(words)-1], "0123456789.") == "" {
		words = words[:len(words)-1]
	}
	return strings.Join(words, " ")
}

// matchedFont is the file fontconfig draws a pattern ("Adwaita Sans", "monospace:bold") with, the
// font of it meant, and its bytes; no bytes when fc-match is missing or a painter cannot read the
// font.
func matchedFont(pattern string) matchedFile {
	output, err := exec.Command("fc-match", "--format=%{index}\n%{file}", pattern).Output()
	if err != nil {
		return matchedFile{release: func() {}} // no fontconfig: the fonts are looked for by name instead
	}
	indexText, path, _ := strings.Cut(strings.TrimSpace(string(output)), "\n")
	matched := matchedFile{path: strings.TrimSpace(path)}
	index, err := strconv.Atoi(strings.TrimSpace(indexText))
	if err != nil {
		index = 0 // an older fontconfig without the index: the file's first font
	}
	// the low bits are the font's place in its file; the high ones a variable font's named
	// instance (Bold), which x/image does not draw: the font's default instance is drawn instead
	matched.index = index & fontPlaceMask
	matched.data, matched.release = readableFontFile(matched.path, matched.index) // nil, as no file, when it cannot be read
	return matched
}
