package fontfiles

import (
	"bytes"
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
	regular, bold, found := interfaceFontsIn([]string{folder}, faces)
	if !found || !bytes.Equal(regular.Data, goregular.TTF) || !bytes.Equal(bold.Data, gobold.TTF) {
		test.Errorf("the fonts found are not Noto's regular and bold")
	}
}

func TestWithoutASystemFontNoneIsFound(test *testing.T) {
	fonts, found := InterfaceFontsIn([]string{test.TempDir()}, "linux")
	if found || fonts.Regular.Data != nil || fonts.Mono.Data != nil {
		test.Errorf("fonts found in an empty folder: %v", fonts)
	}
}

func TestAVariableFontIsReadOnceForBothWeights(test *testing.T) {
	folder := test.TempDir()
	writeFonts(test, folder, map[string][]byte{"Variable.ttf": goregular.TTF})
	regular, bold, found := interfaceFontsIn([]string{folder}, []systemFace{{"Variable.ttf", "Variable.ttf"}})
	if !found {
		test.Fatal("the variable font is not found")
	}
	if &regular.Data[0] != &bold.Data[0] {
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
// passed over for the next face on the list: no font is handed out that Parse, which a painter
// reads its fonts with, refuses.
func TestAFontFileAPainterCannotReadIsPassedOver(test *testing.T) {
	folder := test.TempDir()
	writeFonts(test, folder, map[string][]byte{"Broken.ttf": []byte("not a font"), "Good.ttf": goregular.TTF})
	regular, _, found := interfaceFontsIn([]string{folder}, []systemFace{{"Broken.ttf", "Broken.ttf"}, {"Good.ttf", "Good.ttf"}})
	if !found || !bytes.Equal(regular.Data, goregular.TTF) {
		test.Fatal("the unreadable font was not passed over")
	}
	if _, err := Parse(regular.Data, regular.Index); err != nil {
		test.Fatalf("the font found is refused: %v", err)
	}
}
