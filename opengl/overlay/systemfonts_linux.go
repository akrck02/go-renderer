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

// readableFontFile maps a font file and gives its bytes when a painter can read the font at index
// in it (see parseFont): what desktopFonts hands out, NewPainter takes. A file it cannot read, or
// one x/image refuses (some CJK fonts have a table off the four-byte boundary it asks for), gives
// nil and is let go. What it gives is kept for as long as the program draws text: never released.
func readableFontFile(path string, index int) []byte {
	data, release, err := mapFile(path)
	if err != nil {
		return nil
	}
	if _, err := parseFont(fontSource{data, index}); err != nil {
		release()
		return nil
	}
	return data
}

// matchedFont is the file fontconfig draws a pattern ("Adwaita Sans", "monospace:bold") with, the
// font of it meant, and its bytes; no bytes when fc-match is missing or a painter cannot read the
// font.
func matchedFont(pattern string) matchedFile {
	output, err := exec.Command("fc-match", "--format=%{index}\n%{file}", pattern).Output()
	if err != nil {
		return matchedFile{} // no fontconfig: the fonts are looked for by name instead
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
	matched.data = readableFontFile(matched.path, matched.index) // nil, as no file, when it cannot be read
	return matched
}
