//go:build linux && !android

package overlay

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"golang.org/x/image/font/gofont/goregular"
)

// Hunter q, round 137: the mappings desktopFonts makes and hands out.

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

// desktopFonts maps each font fontconfig names and keeps the mapping for as long as the program
// draws text. A bold that is the regular's own font (one file of every weight, as a GNOME
// desktop's variable fonts are) is not handed out: its mapping must be let go, or every call
// leaves a copy of the desktop's font mapped that nothing reads.
func TestABoldThatIsTheRegularLeavesNoMappingBehind(test *testing.T) {
	test.Skip("hunter: desktopFonts maps the bold fontconfig names, finds it is the regular's font, and drops it without letting its mapping go (severity 1, pre-existing)")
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
	fonts, err := desktopFonts()
	if err != nil {
		test.Fatal(err)
	}
	handedOut := map[*byte]bool{}
	for _, data := range [][]byte{fonts.Regular, fonts.Medium, fonts.Bold, fonts.Mono} {
		if len(data) > 0 {
			handedOut[&data[0]] = true
		}
	}
	if mapped := mappingsOf(test, fontPath); mapped > len(handedOut) {
		test.Errorf("the font file is mapped %d times, and desktopFonts handed out %d of them", mapped, len(handedOut))
	}
}
