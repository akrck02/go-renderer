package overlay

import (
	"testing"

	"github.com/akrck02/go-renderer/draw2d"
)

func TestALabelIsMeasuredAsTheMeasurerMeasuresItsText(test *testing.T) {
	painter := emojiPainter(test)
	measurer := &Measurer{fonts: painter.fonts}
	for _, text := range []string{"AVAWAY", "🌊 Sea", "Sea 🌊", "a\U000F0000b", "Harbour ⚓️", ""} {
		pill := painter.measureContent(pillContent{text: text}, labelStyle, 1)
		measured := measurer.MeasureText(text, labelStyle.textSize, draw2d.Medium, 1).Width // labels are drawn in the medium face
		if float32(pill.textWidth) < measured || float32(pill.textWidth) > measured+1 {
			test.Errorf("%q: the label's text is %d pixels wide, the measurer says %v", text, pill.textWidth, measured)
		}
	}
}

func TestACharacterNoFontHasIsMeasuredAsAQuestionMark(test *testing.T) {
	loaded, err := loadFonts(Fonts{Folders: []string{}}) // no system font to find the character in
	if err != nil {
		test.Fatal(err)
	}
	measurer := &Measurer{fonts: loaded}
	width := func(text string) float32 { return measurer.MeasureText(text, 16, draw2d.Regular, 1).Width }
	if missing, asked := width("a\U000F0000b"), width("a?b"); missing != asked {
		test.Fatalf(`"a<private>b" measures %v, "a?b" %v`, missing, asked)
	}
}
