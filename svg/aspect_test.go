package svg

import "testing"

// preserveAspectRatio is read as SVG writes it: an alignment or none, then meet or slice. Its
// words are case-sensitive, and what cannot be read is the default, xMidYMid meet.
func TestAPreserveAspectRatioIsReadOrIsTheCentredDefault(test *testing.T) {
	cases := map[string]aspect{
		"":                centredMeet,
		"xMinYMax":        {alignX: 0, alignY: 1},
		"xMaxYMin meet":   {alignX: 1, alignY: 0},
		"xMidYMid slice":  {alignX: 0.5, alignY: 0.5, slice: true},
		"none":            {none: true},
		"xminymin":        centredMeet,
		"xMinYMin wide":   centredMeet,
		"xMinYMin meet x": centredMeet,
		"xMinYMinMax":     centredMeet,
		"yMinxMin":        centredMeet,
		"aMinYMin":        centredMeet,
		"xMinZMin":        centredMeet,
	}
	for value, want := range cases {
		if read := aspectOf(value); read != want {
			test.Errorf("%q is read as %+v, want %+v", value, read, want)
		}
	}
}

// A square view box in an area twice as wide as tall: meet scales it to the height and places it
// along the width, slice scales it to the width and places it along the height, and none
// stretches it to both.
func TestAViewBoxIsFittedAsItsAspectSays(test *testing.T) {
	box := rectangle{0, 0, 10, 10}
	cases := []struct {
		name string
		fit  aspect
		want transform
	}{
		{"meet at the left", aspect{alignX: 0, alignY: 0.5}, transform{2, 0, 0, 2, 0, 0}},
		{"meet at the right", aspect{alignX: 1, alignY: 0.5}, transform{2, 0, 0, 2, 20, 0}},
		{"slice in the middle", aspect{alignX: 0.5, alignY: 0.5, slice: true}, transform{4, 0, 0, 4, 0, -10}},
		{"slice at the bottom", aspect{alignX: 0.5, alignY: 1, slice: true}, transform{4, 0, 0, 4, 0, -20}},
		{"none", aspect{none: true}, transform{4, 0, 0, 2, 0, 0}},
	}
	for _, each := range cases {
		if fitted := fitted(box, 40, 20, each.fit); fitted != each.want {
			test.Errorf("%s: fitted as %v, want %v", each.name, fitted, each.want)
		}
	}
}

// The root's preserveAspectRatio places its view box in the picture: a square drawing aligned to
// xMin fills the left of a wide picture, not its middle.
func TestTheRootsPreserveAspectRatioPlacesTheDrawing(test *testing.T) {
	source := `<svg viewBox="0 0 10 10" preserveAspectRatio="xMinYMid"><rect width="10" height="10"/></svg>`
	drawing, err := Read([]byte(source))
	if err != nil {
		test.Fatal(err)
	}
	picture := drawing.Picture(40, 20)
	if alphaAt(picture, 5, 10) == 0 || alphaAt(picture, 30, 10) != 0 {
		test.Errorf("at the left %d and the middle right %d; want the square at the left only",
			alphaAt(picture, 5, 10), alphaAt(picture, 30, 10))
	}
}

// Without a viewBox there is nothing for preserveAspectRatio to fit, so SVG does not read it: the
// drawing stays centred in a wide picture.
func TestARootWithoutAViewBoxIsCentredWhateverItsAspect(test *testing.T) {
	source := `<svg width="10" height="10" preserveAspectRatio="xMinYMid"><rect width="10" height="10"/></svg>`
	drawing, err := Read([]byte(source))
	if err != nil {
		test.Fatal(err)
	}
	picture := drawing.Picture(40, 20)
	if alphaAt(picture, 5, 10) != 0 || alphaAt(picture, 20, 10) == 0 {
		test.Errorf("at the left %d and the middle %d; want the square in the middle only",
			alphaAt(picture, 5, 10), alphaAt(picture, 20, 10))
	}
}

// An svg inside another is fitted by its own preserveAspectRatio: none stretches its square view
// box over the whole wide viewport.
func TestANestedSvgsPreserveAspectRatioFitsItsViewBox(test *testing.T) {
	source := `<svg viewBox="0 0 40 20"><svg width="40" height="20" viewBox="0 0 10 10" preserveAspectRatio="none">` +
		`<rect width="10" height="10"/></svg></svg>`
	picture := pictureOf(test, source, 40) // the 40 by 20 drawing in the middle of a 40 by 40 picture
	if alphaAt(picture, 2, 20) == 0 || alphaAt(picture, 37, 20) == 0 {
		test.Errorf("the stretched square leaves its sides bare: %d and %d", alphaAt(picture, 2, 20), alphaAt(picture, 37, 20))
	}
}
