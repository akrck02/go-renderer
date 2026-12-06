package overlay

import (
	"strings"
	"testing"
)

// Hunter q, round 126: the width fitText gives back (a58, 91e5d2f), which now sizes the pill.

// A pill's text is measured anew at each scale and in each face: a label painted on a screen of
// twice the density, then on the first one again, and a badge of the same text in its smaller
// size, are each as wide as their own text, cut or whole, never as wide as an earlier one.
func TestAPillsTextIsMeasuredAtItsOwnSizeEveryTime(test *testing.T) {
	painter := newTestPainter(test)
	for _, text := range []string{"North Point", "Café 🌊\tquay", strings.Repeat("harbour ", 40)} {
		content := pillContent{text: text}
		for _, each := range []struct {
			style pillStyle
			scale float32
		}{{labelStyle, 1}, {labelStyle, 2}, {badgeStyle, 1}, {labelStyle, 1}} {
			measured := painter.measureContent(content, each.style, each.scale)
			want := painter.fonts.textWidth(measured.text, each.style.face, measured.textSize)
			if measured.textWidth != want {
				test.Errorf("%q at scale %v, size %d: the pill holds %d pixels of text, its text is %d",
					text, each.scale, measured.textSize, measured.textWidth, want)
			}
		}
	}
}
