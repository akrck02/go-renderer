package overlay

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/akrck02/go-renderer/draw2d"
	"github.com/akrck02/go-renderer/opengl/overlay/lucide"
	"golang.org/x/image/font/gofont/goregular"
)

// withFontFolder makes a folder of system fonts for a test, with files of these names and fonts,
// and returns the default fonts with it as their only folder.
func withFontFolder(test *testing.T, files map[string][]byte) Fonts {
	test.Helper()
	folder := test.TempDir()
	for name, data := range files {
		if err := os.WriteFile(filepath.Join(folder, name), data, 0o644); err != nil {
			test.Fatal(err)
		}
	}
	return Fonts{Folders: []string{folder}}
}

func TestAFontNamedForTheScriptIsFound(test *testing.T) {
	icons := lucide.Font()
	fonts := withFontFolder(test, map[string][]byte{"NotoSansSymbols-Regular.ttf": goregular.TTF, "NotoSansLucide-Regular.ttf": icons})
	systemFonts, _ := systemFontsIn(fonts.Folders)
	star, _ := lucide.Codepoint("star")
	if systemFonts.FontFor('λ') == nil {
		test.Fatal("a Greek letter is in the folder's Go font")
	}
	if systemFonts.FontFor(star) == nil {
		test.Fatal("a character of no script is looked for in every font, the last resort")
	}
	if systemFonts.FontFor('中') != nil {
		test.Fatal("no font in the folder has Chinese")
	}
}

func TestTextTheFontsLackIsMeasuredInTheSystemsFont(test *testing.T) {
	fonts := withFontFolder(test, map[string][]byte{"Icons.ttf": lucide.Font()})
	measurer, err := NewMeasurer(fonts)
	if err != nil {
		test.Fatal(err)
	}
	star, _ := lucide.Codepoint("star")
	drawn := measurer.MeasureText(string(star), 16, draw2d.Regular, 1)
	question := measurer.MeasureText("?", 16, draw2d.Regular, 1)
	if drawn.Width == question.Width || drawn.Width <= 0 {
		test.Fatalf("the system's glyph, not a question mark: %v and %v", drawn.Width, question.Width)
	}
	nowhere, err := NewMeasurer(Fonts{Folders: []string{}})
	if err != nil {
		test.Fatal(err)
	}
	if measured := nowhere.MeasureText(string(rune(0xe001)), 16, draw2d.Regular, 1); measured.Width != question.Width {
		test.Fatalf("with no system fonts it is a question mark: %v", measured.Width)
	}
}
