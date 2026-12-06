package overlay

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"golang.org/x/image/font/gofont/gobold"
	"golang.org/x/image/font/gofont/gomono"
	"golang.org/x/image/font/gofont/goregular"
)

// writeFonts writes font files into a folder, each name with its bytes.
func writeFonts(test *testing.T, folder string, files map[string][]byte) {
	test.Helper()
	for name, content := range files {
		if err := os.WriteFile(filepath.Join(folder, name), content, 0o644); err != nil {
			test.Fatal(err)
		}
	}
}

func TestTheSystemFontIsTheFirstOneFoundWithBothWeights(test *testing.T) {
	folder := test.TempDir()
	nested := filepath.Join(folder, "truetype", "noto")
	if err := os.MkdirAll(nested, 0o755); err != nil {
		test.Fatal(err)
	}
	writeFonts(test, nested, map[string][]byte{"OnlyRegular.ttf": gomono.TTF, "Noto.ttf": goregular.TTF, "NotoBold.ttf": gobold.TTF})
	faces := []systemFace{{"OnlyRegular.ttf", "Missing.ttf"}, {"Noto.ttf", "NotoBold.ttf"}}
	fonts, err := interfaceFontsIn([]string{folder}, faces)
	if err != nil || !bytes.Equal(fonts.Regular, goregular.TTF) || !bytes.Equal(fonts.Medium, goregular.TTF) || !bytes.Equal(fonts.Bold, gobold.TTF) {
		test.Errorf("the fonts found are not Noto's regular and bold: %v", err)
	}
}

func TestWithoutASystemFontTheGoFontsStay(test *testing.T) {
	fonts, err := interfaceFontsIn([]string{test.TempDir()}, systemFaces["linux"])
	if !errors.Is(err, SystemFontNotFound) || fonts.Regular != nil {
		test.Errorf("fonts %v, %v", fonts, err)
	}
}

func TestAVariableFontIsReadOnceForBothWeights(test *testing.T) {
	folder := test.TempDir()
	writeFonts(test, folder, map[string][]byte{"Variable.ttf": goregular.TTF})
	fonts, err := interfaceFontsIn([]string{folder}, []systemFace{{"Variable.ttf", "Variable.ttf"}})
	if err != nil {
		test.Fatal(err)
	}
	if &fonts.Regular[0] != &fonts.Bold[0] {
		test.Errorf("the regular and bold weights of one file are two copies in memory")
	}
}

func TestTheSystemMonospacedFontIsTheFirstOneFound(test *testing.T) {
	folder := test.TempDir()
	writeFonts(test, folder, map[string][]byte{"Second.ttf": gomono.TTF})
	if mono := monoFontIn([]string{folder}, []string{"First.ttf", "Second.ttf"}); !bytes.Equal(mono, gomono.TTF) {
		test.Errorf("the monospaced font read is not the first one found")
	}
	if mono := monoFontIn([]string{folder}, []string{"Missing.ttf"}); mono != nil {
		test.Errorf("a monospaced font %q is read where there is none", mono)
	}
}

// A file named as a font that a painter cannot read (not a font, or one x/image refuses) is
// passed over for the next face on the list: SystemFonts hands out no font NewPainter refuses.
func TestAFontFileAPainterCannotReadIsPassedOver(test *testing.T) {
	folder := test.TempDir()
	writeFonts(test, folder, map[string][]byte{"Broken.ttf": []byte("not a font"), "Good.ttf": goregular.TTF})
	fonts, err := interfaceFontsIn([]string{folder}, []systemFace{{"Broken.ttf", "Broken.ttf"}, {"Good.ttf", "Good.ttf"}})
	if err != nil || !bytes.Equal(fonts.Regular, goregular.TTF) {
		test.Fatalf("the unreadable font was not passed over: %v", err)
	}
	if _, err := NewPainter(fonts); err != nil {
		test.Fatalf("the fonts found are refused: %v", err)
	}
}
