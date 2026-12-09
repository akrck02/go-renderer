package overlay

import (
	"errors"
	"testing"
)

func TestAFontThatIsNotAFontIsFontNotRead(test *testing.T) {
	broken := Fonts{Bold: []byte("not a font")}
	if _, err := NewPainter(withBuiltInFonts(test, broken)); !errors.Is(err, FontNotRead) {
		test.Fatalf("NewPainter returned %v, not %s", err, FontNotRead.Name())
	}
	if _, err := NewMeasurer(withBuiltInFonts(test, broken)); !errors.Is(err, FontNotRead) {
		test.Fatalf("NewMeasurer returned %v, not %s", err, FontNotRead.Name())
	}
}
