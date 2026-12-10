package overlay

import (
	"bytes"
	"errors"
	"testing"

	"golang.org/x/image/font/gofont/gobold"
	"golang.org/x/image/font/gofont/goregular"

	"github.com/akrck02/go-renderer/overlay/internal/fontfiles"
)

// A system ships its interface font in a regular and a bold weight, with no medium: the medium,
// which most text is drawn in, is the regular, as a browser draws it.
func TestTheSystemsMediumIsItsRegular(test *testing.T) {
	fonts := fontsOf(fontfiles.InterfaceFonts{Regular: fontfiles.Font{Data: goregular.TTF, Index: 1},
		Bold: fontfiles.Font{Data: gobold.TTF}})
	if !bytes.Equal(fonts.Medium, goregular.TTF) || fonts.mediumIndex != 1 || !bytes.Equal(fonts.Bold, gobold.TTF) {
		test.Errorf("the medium is not the regular, or the bold is not the bold")
	}
}

// Where no interface font is found the program still draws, with the Go fonts, and is told so.
func TestNoInterfaceFontInTheFoldersIsSystemFontNotFound(test *testing.T) {
	fonts, err := systemFontsFoundIn([]string{test.TempDir()})
	if !errors.Is(err, SystemFontNotFound) || fonts.Regular != nil {
		test.Errorf("SystemFonts over empty folders = %v and a regular font, want SystemFontNotFound without one", err)
	}
}
