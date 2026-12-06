//go:build linux && !android

package overlay

import (
	"os"
	"path/filepath"
	"strconv"
	"testing"

	"golang.org/x/image/font/gofont/goregular"
)

// Hunter q, round 133: fontconfig's index of a variable font's named instance.

// namedInstanceIndex is what fontconfig gives as %{index} for the second named instance ("Bold",
// say) of the first font of a variable font file: the instance in the upper 16 bits, the font's
// place in the file (0) in the lower 16, as fontconfig writes FC_INDEX.
const namedInstanceIndex = 2 << 16

// The desktop's bold, a named instance of the same variable font, is the same font to x/image
// (which draws only the default instance), so it is drawn as a made-up bold, as before the index
// was read.
func TestAVariableFontsBoldInstanceIsAMadeUpBold(test *testing.T) {
	folder := test.TempDir()
	fontPath := filepath.Join(folder, "Variable.ttf")
	if err := os.WriteFile(fontPath, goregular.TTF, 0o600); err != nil {
		test.Fatal(err)
	}
	script := "#!/bin/sh\nprintf '%s\\n%s' " + strconv.Itoa(namedInstanceIndex) + " " + fontPath + "\n"
	if err := os.WriteFile(filepath.Join(folder, "fc-match"), []byte(script), 0o700); err != nil {
		test.Fatal(err)
	}
	test.Setenv("PATH", folder) // no gsettings: fontconfig's own families
	fonts, err := SystemFonts() // the fake fc-match names the desktop's fonts
	if err != nil {
		test.Fatal(err)
	}
	loaded, err := loadFonts(fonts)
	if err != nil {
		test.Fatal(err)
	}
	if !loaded.boldMadeUp {
		test.Fatal("the bold instance of the regular's variable font is not drawn as a made-up bold")
	}
}
