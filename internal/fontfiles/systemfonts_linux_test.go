//go:build linux && !android

package fontfiles

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"golang.org/x/image/font/gofont/goregular"
)

// A GNOME font setting, as gsettings prints it, is read as its family without the size after it.
func TestAGnomeFontSettingIsReadAsItsFamily(test *testing.T) {
	for setting, family := range map[string]string{
		"'Adwaita Sans 11'\n": "Adwaita Sans",
		"'Cantarell 10.5'":    "Cantarell",
		"'Noto Sans Mono'":    "Noto Sans Mono",
		"'Inter'":             "Inter",
	} {
		if got := familyOf(setting); got != family {
			test.Errorf("the setting %q is read as %q, not %q", setting, got, family)
		}
	}
}

// mappingsOf counts this process's memory mappings of a file, as /proc/self/maps lists them.
func mappingsOf(test *testing.T, path string) int {
	test.Helper()
	maps, err := os.ReadFile("/proc/self/maps")
	if err != nil {
		test.Skipf("no /proc/self/maps here: %v", err)
	}
	count := 0
	for _, line := range strings.Split(string(maps), "\n") {
		if strings.HasSuffix(line, " "+path) {
			count++
		}
	}
	return count
}

// DesktopFonts maps each font fontconfig names and keeps the mapping for as long as the program
// draws text. A bold that is the regular's own font (one file of every weight, as a GNOME
// desktop's variable fonts are) is not handed out: its mapping must be let go, or every call
// leaves a copy of the desktop's font mapped that nothing reads.
func TestABoldThatIsTheRegularLeavesNoMappingBehind(test *testing.T) {
	folder := test.TempDir()
	fontPath := filepath.Join(folder, "Variable.ttf")
	if err := os.WriteFile(fontPath, goregular.TTF, 0o600); err != nil {
		test.Fatal(err)
	}
	script := "#!/bin/sh\nprintf '0\\n%s' " + fontPath + "\n" // every pattern, bold too: the same font
	if err := os.WriteFile(filepath.Join(folder, "fc-match"), []byte(script), 0o700); err != nil {
		test.Fatal(err)
	}
	test.Setenv("PATH", folder) // no gsettings: fontconfig's own families
	fonts, found := DesktopFonts()
	if !found {
		test.Fatal("the fake fc-match's font is not found")
	}
	handedOut := map[*byte]bool{}
	for _, data := range [][]byte{fonts.Regular.Data, fonts.Bold.Data, fonts.Mono.Data} {
		if len(data) > 0 {
			handedOut[&data[0]] = true
		}
	}
	if mapped := mappingsOf(test, fontPath); mapped > len(handedOut) {
		test.Errorf("the font file is mapped %d times, and DesktopFonts handed out %d of them", mapped, len(handedOut))
	}
}

// collectionFamily is a family shipped as a collection on Debian and Ubuntu (fonts-wqy-zenhei),
// as the Noto CJK fonts a Chinese or Japanese desktop draws with are elsewhere.
const collectionFamily = "WenQuanYi Zen Hei"

// fontconfig names a collection (.ttc) for a family as readily as a single font. Whatever font of
// it is handed out, Parse (what a painter reads its fonts with) must read. (This machine's
// WenQuanYi has a table off the four-byte boundary x/image asks for, so it is not handed out.)
func TestAFontCollectionFontconfigNamesCanBePaintedWith(test *testing.T) {
	for _, family := range []string{collectionFamily, collectionFamily + " Mono"} {
		matched := matchedFont(family)
		if matched.data == nil {
			continue // none, or one a painter cannot read: not handed out
		}
		if _, err := Parse(matched.data, matched.index); err != nil {
			test.Errorf("fontconfig's %s for %q is handed out, and a painter refuses it: %v", matched.path, family, err)
		}
	}
}

// namedInstanceIndex is what fontconfig gives as %{index} for the second named instance ("Bold",
// say) of the first font of a variable font file: the instance in the upper 16 bits, the font's
// place in the file (0) in the lower 16, as fontconfig writes FC_INDEX.
const namedInstanceIndex = 2 << 16

// A GNOME desktop draws with variable fonts (Adwaita Sans, Cantarell), and fc-match names one of
// their named instances, with the instance in the index's upper bits. The font is still the file's
// first: DesktopFonts must hand it out, as it did before it read the index, not lose the
// desktop's font because the index is not a place in a collection.
func TestAVariableFontsNamedInstanceIsReadAsItsFont(test *testing.T) {
	folder := test.TempDir()
	fontPath := filepath.Join(folder, "Variable.ttf")
	if err := os.WriteFile(fontPath, goregular.TTF, 0o600); err != nil {
		test.Fatal(err)
	}
	script := "#!/bin/sh\nprintf '%s\\n%s' " + strconv.Itoa(namedInstanceIndex) + " " + fontPath + "\n"
	if err := os.WriteFile(filepath.Join(folder, "fc-match"), []byte(script), 0o700); err != nil {
		test.Fatal(err)
	}
	test.Setenv("PATH", folder)
	matched := matchedFont("Sans")
	if matched.path != fontPath {
		test.Fatalf("the fake fc-match named %q, want %q", matched.path, fontPath)
	}
	if matched.data == nil {
		test.Fatalf("fc-match's font at index %d (a named instance of the file's first font) is not read", namedInstanceIndex)
	}
}
