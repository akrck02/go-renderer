package overlay

import (
	"math"
	"testing"

	"github.com/akrck02/go-renderer/draw2d"
)

// Hunter q, round 128: measuring and painting a line after a59 (7bde768) keeps each glyph's
// advance from the lookup that finds it, and kerns only letters of the face itself.

// sentinel is a glyph every face draws, put after a line to see where painting left the pen.
const sentinel = '|'

// lastQuadLeft is where the last glyph of a line painted at x is drawn, in screen pixels.
func lastQuadLeft(test *testing.T, painter *Painter, text string, x, size float32) float32 {
	test.Helper()
	list := &draw2d.List{}
	list.Text(text, x, 40, size, draw2d.Regular, white)
	quads := paintFrame(painter, list)
	if len(quads) == 0 {
		test.Fatalf("%q drew nothing", text)
	}
	return quads[len(quads)-1].Screen[0]
}

// Painting a line leaves the pen where measuring it says, whatever the line mixes: letters that
// kern, a letter from a system font in the middle of a word, an emoji, an accent written apart, a
// tab and a control character. A label sized by its measure then holds its text exactly, and the
// sentinel after the line is drawn as far from the line's start as the line is wide. The fonts are
// the program's own (the Go fonts, which do not kern) and the system's, which kern when the
// machine has one that does.
func TestPaintingALineLeavesThePenWhereMeasuringSaysItEnds(test *testing.T) {
	painters := []*Painter{newTestPainter(test)}
	if system, err := SystemFonts(); err == nil {
		painter, err := NewPainter(system)
		if err != nil {
			test.Fatal(err)
		}
		painters = append(painters, painter)
	}
	for _, painter := range painters {
		paintsWhereMeasured(test, painter)
	}
}

func paintsWhereMeasured(test *testing.T, painter *Painter) {
	const x = 10 // pixels, whole so rounding the start changes nothing
	for _, size := range []float32{13, 26} {
		pixels := int(size)
		alone := lastQuadLeft(test, painter, string(sentinel), x, size)
		for _, text := range []string{"AVATAR To", "AV中Vo", "Te😀To", "Wa\tVe", "café To", "x\x01Vo", "Ти ДА"} {
			line := []rune(text + string(sentinel))
			measured := painter.fonts.lineWidth(line, regularFace, pixels) - painter.fonts.advance(regularFace, pixels, sentinel)
			painted := lastQuadLeft(test, painter, text+string(sentinel), x, size) - alone
			if want := float32(math.Round(float64(x+measured))) - x; painted != want {
				test.Errorf("%q at %v: painting moved the pen %v pixels, measuring says %v", text, size, painted, want)
			}
		}
	}
}
