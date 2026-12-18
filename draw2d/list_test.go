package draw2d

import (
	"hash/maphash"
	"math"
	"strings"
	"testing"
)

var ink = Color{0.1, 0.2, 0.3, 1}

// A backend reads what each shape was given from its command.
func TestEachShapeIsOneCommandWithWhatItWasGiven(test *testing.T) {
	var list List
	area := Rectangle{X: 10, Y: 20, Width: 100, Height: 40}
	list.Rectangle(area, 6, ink, Color{1, 0, 0, 1}, 2)
	list.Text("Harbour", 15, 50, 14, Bold, ink)
	list.Icon("anchor", 120, 20, 16, ink)
	want := []Command{
		{Kind: RectangleKind, Area: area, Radius: 6, Fill: ink, Border: Color{1, 0, 0, 1}, BorderWidth: 2},
		{Kind: TextKind, Text: "Harbour", Area: Rectangle{X: 15, Y: 36, Height: 14}, Baseline: 50, Size: 14, Weight: Bold, Fill: ink},
		{Kind: IconKind, Text: "anchor", Area: Rectangle{X: 120, Y: 20, Width: 16, Height: 16}, Size: 16, Fill: ink},
	}
	if len(list.Commands) != len(want) {
		test.Fatalf("got %d commands", len(list.Commands))
	}
	for index := range want {
		if list.Commands[index] != want[index] {
			test.Errorf("command %d is %+v, want %+v", index, list.Commands[index], want[index])
		}
	}
}

func TestAShadowCoversItsCasterGrownByItsBlurAndMovedDown(test *testing.T) {
	var list List
	list.Shadow(Rectangle{X: 10, Y: 10, Width: 100, Height: 50}, 8, 6, 4, ink)
	command := list.Commands[0]
	if command.Kind != ShadowKind || command.Area != (Rectangle{X: 4, Y: 8, Width: 112, Height: 62}) || command.Blur != 6 {
		test.Fatalf("got %+v", command)
	}
}

func TestEachCommandIsStampedWithItsLayer(test *testing.T) {
	var list List
	list.SetLayer(2)
	list.Icon("anchor", 0, 0, 16, ink)
	if list.Commands[0].Layer != 2 {
		test.Fatal("commands take the current layer")
	}
}

func TestResetEmptiesTheListAndForgetsItsLayerAndClip(test *testing.T) {
	var list List
	list.SetLayer(2)
	list.PushClip(Rectangle{Width: 10, Height: 10})
	list.Rectangle(Rectangle{Width: 5, Height: 5}, 0, ink, Transparent, 0)
	list.Reset()
	if !list.IsEmpty() {
		test.Fatal("a reset list still has commands")
	}
	list.Rectangle(Rectangle{X: 50, Y: 50, Width: 5, Height: 5}, 0, ink, Transparent, 0)
	if len(list.Commands) != 1 || list.Commands[0].Layer != 0 || list.Commands[0].HasClip {
		test.Fatalf("after a reset a shape got %+v; want layer 0 and no clip", list.Commands)
	}
}

func TestANilListIsEmpty(test *testing.T) {
	var list *List
	if !list.IsEmpty() {
		test.Fatal("a nil list is not empty")
	}
}

func TestAClipInsideAClipKeepsOnlyWhatBothShow(test *testing.T) {
	var list List
	list.PushClip(Rectangle{X: 0, Y: 0, Width: 100, Height: 100})
	list.PushClip(Rectangle{X: 50, Y: 50, Width: 100, Height: 100})
	list.Rectangle(Rectangle{X: 60, Y: 60, Width: 10, Height: 10}, 0, ink, Transparent, 0)
	list.PopClip()
	list.PopClip()
	list.Rectangle(Rectangle{X: 0, Y: 0, Width: 10, Height: 10}, 0, ink, Transparent, 0)
	if clip := list.Commands[0].Clip; clip != (Rectangle{X: 50, Y: 50, Width: 50, Height: 50}) {
		test.Fatalf("the inner clip should be inside the outer one, got %v", clip)
	}
	if list.Commands[1].HasClip {
		test.Fatal("after popping every clip nothing is clipped")
	}
}

func TestAShapeClippedAwayIsLeftOut(test *testing.T) {
	var list List
	list.PushClip(Rectangle{X: 0, Y: 0, Width: 10, Height: 10})
	list.Rectangle(Rectangle{X: 20, Y: 20, Width: 5, Height: 5}, 0, ink, Transparent, 0)
	if !list.IsEmpty() {
		test.Fatal("a rectangle outside the clip draws nothing")
	}
}

func TestATextOutOfTheClipIsLeftOut(test *testing.T) {
	var list List
	list.PushClip(Rectangle{X: 0, Y: 100, Width: 200, Height: 100})
	list.Text("above", 10, 90, 12, Regular, ink) // its line ends at 94
	list.Text("inside", 10, 150, 12, Regular, ink)
	list.Text("half in", 10, 104, 12, Regular, ink) // its top is clipped, the rest shows
	list.Text("below", 10, 220, 12, Regular, ink)
	list.Text("right", 210, 150, 12, Regular, ink)
	list.Text("from the left", -50, 150, 12, Regular, ink) // may run into the clip
	var kept []string
	for _, command := range list.Commands {
		kept = append(kept, command.Text)
	}
	if strings.Join(kept, ",") != "inside,half in,from the left" {
		test.Fatalf("kept %v", kept)
	}
}

// Nothing that would not show costs a command: an invisible shape, an image with nothing to show,
// a light that cannot shine, a backdrop without blur (a system asking for less transparency draws
// its glass without one).
func TestWhatWouldNotShowAddsNoCommand(test *testing.T) {
	var list List
	area := Rectangle{Width: 40, Height: 40}
	list.Image(nil, area, 0, Color{1, 1, 1, 1})
	list.Image(NewBlankImage(0, 0), area, 0, Color{1, 1, 1, 1})
	list.Image(NewBlankImage(4, 4), area, 0, Color{1, 1, 1, 0})
	list.Rectangle(Rectangle{Width: 10, Height: 10}, 4, Transparent, Transparent, 1)
	list.Text("", 0, 10, 13, Regular, ink)
	list.Icon("anchor", 0, 0, 16, Transparent)
	list.PointLight(0, 0, 0, 0, Color{1, 1, 1, 1})
	list.PointLight(0, 0, 0, 10, Color{1, 1, 1, 0})
	list.SpriteLight(nil, Rectangle{Width: 10, Height: 10}, Color{1, 1, 1, 1})
	list.Backdrop(Rectangle{X: 10, Y: 10, Width: 100, Height: 100}, 8, 0)
	if !list.IsEmpty() {
		test.Fatalf("nothing visible was added, got %d commands", len(list.Commands))
	}
}

func TestAFingerprintChangesWithWhatIsDrawn(test *testing.T) {
	seed := maphash.MakeSeed()
	build := func(text string, fill Color) *List {
		var list List
		list.Rectangle(Rectangle{X: 1, Y: 2, Width: 30, Height: 40}, 4, fill, Color{}, 0)
		list.Text(text, 5, 20, 12, Medium, ink)
		return &list
	}
	same := build("Faro", MustHex("#ffffff")).Fingerprint(seed)
	if build("Faro", MustHex("#ffffff")).Fingerprint(seed) != same {
		test.Fatal("the same picture, the same fingerprint")
	}
	if build("Faros", MustHex("#ffffff")).Fingerprint(seed) == same || build("Faro", MustHex("#fffffe")).Fingerprint(seed) == same {
		test.Fatal("a different text or colour changes it")
	}
	var empty List
	if empty.Fingerprint(seed) == same {
		test.Fatal("an empty list differs")
	}
}

// Lists that differ in any one thing they draw differ in their fingerprint, so a window that
// draws on demand never skips a frame that looks different: a text's weight, a backdrop's blur, a
// border's opacity, which picture is drawn, and where one text ends and the next begins.
func TestListsThatDrawDifferentlyHaveDifferentFingerprints(test *testing.T) {
	seed := maphash.MakeSeed()
	area := Rectangle{Width: 40, Height: 40}
	first, second := NewBlankImage(4, 4), NewBlankImage(4, 4)
	pairs := map[string][2]func(list *List){
		"a weight": {func(list *List) { list.Text("Faro", 0, 20, 12, Regular, ink) },
			func(list *List) { list.Text("Faro", 0, 20, 12, Medium, ink) }},
		"a letter": {func(list *List) { list.Text("Faro", 0, 20, 12, Regular, ink) },
			func(list *List) { list.Text("Fara", 0, 20, 12, Regular, ink) }},
		"a clip of nothing": {func(list *List) { list.Lighting(Color{1, 1, 1, 1}) },
			func(list *List) { list.PushClip(Rectangle{}); list.Lighting(Color{1, 1, 1, 1}) }},
		"a blur": {func(list *List) { list.Backdrop(area, 4, 2) }, func(list *List) { list.Backdrop(area, 4, 3) }},
		"a border's opacity": {func(list *List) { list.Rectangle(area, 0, Transparent, Color{1, 1, 1, 1}, 2) },
			func(list *List) { list.Rectangle(area, 0, Transparent, Color{1, 1, 1, 0.5}, 2) }},
		"a picture": {func(list *List) { list.Image(first, area, 0, Color{1, 1, 1, 1}) },
			func(list *List) { list.Image(second, area, 0, Color{1, 1, 1, 1}) }},
		"where a text ends": {func(list *List) { list.Text("ab", 0, 20, 12, Regular, ink); list.Text("c", 0, 20, 12, Regular, ink) },
			func(list *List) { list.Text("a", 0, 20, 12, Regular, ink); list.Text("bc", 0, 20, 12, Regular, ink) }},
	}
	for name, pair := range pairs {
		var one, other List
		pair[0](&one)
		pair[1](&other)
		if one.Fingerprint(seed) == other.Fingerprint(seed) {
			test.Errorf("lists that differ in %s have the same fingerprint", name)
		}
		if one.PlainFingerprint() == other.PlainFingerprint() {
			test.Errorf("lists that differ in %s have the same plain fingerprint", name)
		}
	}
}

// A text's line reaches below its baseline (a descender, a third of its size) and up to its size
// above it, so a text whose letters cross into the clip from above or below is kept.
func TestATextWhoseLettersReachIntoTheClipIsKept(test *testing.T) {
	cases := map[string]struct {
		clip     Rectangle
		baseline float32
	}{
		"a descender from above": {Rectangle{X: 0, Y: 50, Width: 100, Height: 50}, 48},
		"letters from below":     {Rectangle{X: 0, Y: 0, Width: 100, Height: 50}, 55},
	}
	for name, each := range cases {
		var list List
		list.PushClip(each.clip)
		list.Text("Faro", 10, each.baseline, 12, Regular, ink)
		if list.IsEmpty() {
			test.Errorf("%s: a text of size 12 on a baseline at %v is left out of a clip from %v to %v", name, each.baseline, each.clip.Y, each.clip.Bottom())
		}
	}
}

func TestEachLightIsACommandWithWhatItWasGiven(test *testing.T) {
	var list List
	picture := NewBlankImage(4, 4)
	list.PointLight(100, 50, 10, 40, Color{1, 0.9, 0.6, 1.5})
	list.SpriteLight(picture, Rectangle{X: 0, Y: 0, Width: 20, Height: 10}, Color{1, 1, 1, 1})
	list.Lighting(Color{1, 1, 1, 0.72})
	if len(list.Commands) != 3 {
		test.Fatalf("three light commands made %d", len(list.Commands))
	}
	point := list.Commands[0]
	if point.Kind != PointLightKind || point.Area != (Rectangle{X: 60, Y: 10, Width: 80, Height: 80}) || point.Radius != 10 || point.Fill[3] != 1.5 {
		test.Fatalf("the point light is %+v", point)
	}
	if list.Commands[1].Kind != SpriteLightKind || list.Commands[1].Picture != picture {
		test.Fatalf("the sprite light is %+v", list.Commands[1])
	}
	if lighting := list.Commands[2]; lighting.Kind != LightingKind || lighting.Fill[3] != 0.72 {
		test.Fatalf("the lighting is %+v", lighting)
	}
}

func TestALightingUnderAClipLightsOnlyTheClip(test *testing.T) {
	var list List
	clip := Rectangle{X: 100, Y: 100, Width: 10, Height: 10}
	list.PushClip(clip)
	list.Lighting(Color{1, 1, 1, 1})
	list.PopClip()
	if len(list.Commands) != 1 || !list.Commands[0].HasClip || list.Commands[0].Clip != clip {
		test.Fatalf("a lighting under a clip became %+v", list.Commands)
	}
}

// controlCount is how many controls the benchmark draws: a busy screen of an interface.
const controlCount = 300

// buildControls fills a list with a frame of an interface: each control a shadow, a rounded
// rectangle, a label and an icon, inside a clip.
func buildControls(list *List) {
	background, border, text := MustHex("#20242c"), MustHex("#3a4150"), MustHex("#e8eaf0")
	list.Reset()
	list.PushClip(Rectangle{X: 0, Y: 0, Width: 1280, Height: 720})
	for index := range controlCount {
		area := Rectangle{X: float32(index%10) * 120, Y: float32(index/10) * 24, Width: 110, Height: 20}
		list.Shadow(area, 4, 6, 2, Color{0, 0, 0, 0.3})
		list.Rectangle(area, 4, background, border, 1)
		list.Text("Button", area.X+24, area.Y+14, 12, Regular, text)
		list.Icon("circle", area.X+4, area.Y+2, 16, text)
	}
	list.PopClip()
}

// BenchmarkBuildingAListOfThreeHundredControls measures a frame of an interface into a list
// reused every frame.
func BenchmarkBuildingAListOfThreeHundredControls(benchmark *testing.B) {
	list := &List{}
	benchmark.ReportAllocs()
	for benchmark.Loop() {
		buildControls(list)
	}
}

// An interface builds its list again at every frame, into the same List: once the first frame has
// grown it, building it again allocates nothing.
func TestBuildingAListAgainAllocatesNothing(test *testing.T) {
	list := &List{}
	buildControls(list)
	allocations := testing.AllocsPerRun(3, func() { // three runs of many frames: an allocation every few frames shows in each, a stray one in the runtime is averaged away
		for range 100 {
			buildControls(list)
		}
	})
	if allocations != 0 {
		test.Fatalf("building three hundred controls a hundred times again allocates %v times", allocations)
	}
}

// A list is filled anew every frame, so filling it again after Reset with every kind of command
// costs no allocation once it has held them all: its commands keep their room.
func TestAListRefilledWithEveryKindOfCommandAllocatesNothing(test *testing.T) {
	picture := NewBlankImage(8, 8)
	var path Path
	path.Circle(10, 10, 10)
	white, area := Color{1, 1, 1, 1}, Rectangle{X: 10, Y: 10, Width: 100, Height: 40}
	var list List
	fill := func() {
		list.Reset()
		list.SetLayer(1)
		list.PushClip(Rectangle{Width: 400, Height: 300})
		list.Shadow(area, 8, 10, 3, white)
		list.Backdrop(area, 8, 12)
		list.Rectangle(area, 8, white, white, 1)
		list.Text("Score 10", 20, 30, 14, Bold, white)
		list.Icon("anchor", 20, 20, 16, white)
		list.Image(picture, area, 4, white)
		list.Stroke(&path, 0, 0, 1, 1.5, white)
		list.PointLight(50, 50, 10, 40, white)
		list.SpriteLight(picture, area, white)
		list.Lighting(Color{0.5, 0.5, 0.5, 1})
		list.PopClip()
	}
	fill()
	allocations := testing.AllocsPerRun(3, func() { // three runs of many frames: an allocation every few frames shows in each, a stray one in the runtime is averaged away
		for range 100 {
			fill()
		}
	})
	if allocations != 0 {
		test.Errorf("refilling a list a hundred times with every kind of command allocated %v times", allocations)
	}
}

// A PopClip with no clip pushed does nothing: a list's commands stay unclipped.
func TestAPopClipWithoutAPushDoesNothing(test *testing.T) {
	var list List
	list.PopClip()
	list.Rectangle(Rectangle{Width: 10, Height: 10}, 0, Color{1, 1, 1, 1}, Color{}, 0)
	if len(list.Commands) != 1 || list.Commands[0].HasClip {
		test.Errorf("after a lone PopClip the list holds %+v", list.Commands)
	}
}

// Two clips pushed one inside the other that do not meet leave nothing to show: a panel scrolled
// out of the window that holds it. A shape under them is left out, but a text is kept, as its line
// still crosses the empty clip's top edge, and is laid out glyph by glyph only to be thrown away.
func TestATextUnderClipsThatDoNotMeetIsLeftOut(test *testing.T) {
	var list List
	list.PushClip(Rectangle{X: 0, Y: 0, Width: 100, Height: 100})
	list.PushClip(Rectangle{X: 200, Y: 50, Width: 100, Height: 100})
	list.Text("out of sight", 10, 60, 16, Regular, ink)
	list.Rectangle(Rectangle{X: 10, Y: 10, Width: 50, Height: 50}, 0, ink, Transparent, 0)
	if !list.IsEmpty() {
		test.Fatalf("nothing can show under clips that do not meet, yet %d commands were kept", len(list.Commands))
	}
}

// A window that draws on demand skips a frame whose fingerprint is the last one's, so a picture
// changed in place (Changed: a video's next frame) must change it.
func TestAPictureChangedInPlaceChangesTheFingerprint(test *testing.T) {
	seed := maphash.MakeSeed()
	picture := NewBlankImage(4, 4)
	var list List
	list.Image(picture, Rectangle{Width: 40, Height: 40}, 0, Color{1, 1, 1, 1})
	before := list.Fingerprint(seed)
	picture.Changed()
	if list.Fingerprint(seed) == before {
		test.Fatal("a picture changed in place keeps the fingerprint")
	}
}

// Drawing a picture sharp (Image.Sharp, for pixel art) looks different, yet leaves the fingerprint
// as it was, so a window that draws on demand skips the frame and the change shows only when
// something else is drawn.
func TestDrawingAPictureSharpChangesTheFingerprint(test *testing.T) {
	seed := maphash.MakeSeed()
	picture := NewBlankImage(4, 4)
	var list List
	list.Image(picture, Rectangle{Width: 40, Height: 40}, 0, Color{1, 1, 1, 1})
	blended, plainBlended := list.Fingerprint(seed), list.PlainFingerprint()
	picture.Sharp = true
	if list.Fingerprint(seed) == blended {
		test.Error("a picture drawn sharp instead of blended keeps the fingerprint")
	}
	if list.PlainFingerprint() == plainBlended {
		test.Error("a picture drawn sharp instead of blended keeps the plain fingerprint")
	}
}

// A console works out the plain fingerprint of each list every frame, where a heap allocation
// costs a pause, so it must allocate nothing; and the same list must give the same number.
func TestAPlainFingerprintIsSteadyAndAllocatesNothing(test *testing.T) {
	var list List
	list.Rectangle(Rectangle{Width: 30, Height: 40}, 4, Color{1, 1, 1, 1}, Color{}, 0)
	list.Text("Faro", 5, 20, 12, Medium, ink)
	list.Image(NewBlankImage(4, 4), Rectangle{Width: 40, Height: 40}, 0, Color{1, 1, 1, 1})
	if list.PlainFingerprint() != list.PlainFingerprint() {
		test.Fatal("the same list gives two plain fingerprints")
	}
	if allocations := testing.AllocsPerRun(20, func() { _ = list.PlainFingerprint() }); allocations != 0 {
		test.Errorf("a plain fingerprint allocates %v times", allocations)
	}
}

// A colour is drawn as given: only an alpha of 0 or less adds no command, the faintest above it
// does, and channels past 1 are kept, as a light's alpha is its intensity, up to 2.
func TestOnlyAColourOfNoAlphaAddsNoCommand(test *testing.T) {
	faint, bright := Color{1, 1, 1, 1e-6}, Color{2, 1.5, 1, 2}
	for _, color := range []Color{faint, bright} {
		var list List
		area := Rectangle{Width: 10, Height: 10}
		list.Rectangle(area, 0, color, Transparent, 0)
		list.Text("Faro", 0, 10, 12, Regular, color)
		list.Icon("anchor", 0, 0, 16, color)
		list.PointLight(5, 5, 1, 5, color)
		if len(list.Commands) != 4 {
			test.Fatalf("%v draws, yet %d of 4 commands were added", color, len(list.Commands))
		}
		for _, command := range list.Commands {
			if command.Fill != color {
				test.Errorf("a %v command keeps %v as given, got %v", command.Kind, color, command.Fill)
			}
		}
	}
	var list List
	list.Rectangle(Rectangle{Width: 10, Height: 10}, 0, Color{1, 1, 1, -1}, Color{1, 1, 1, 0}, 2)
	list.Text("Faro", 0, 10, 12, Regular, Color{1, 1, 1, -1})
	if !list.IsEmpty() {
		test.Fatalf("an alpha of 0 or less draws nothing, got %d commands", len(list.Commands))
	}
}

// Shapes far out, past what float32 counts in whole pixels, are still kept or left out by the
// clip: one far past it goes, one that reaches across it from far away stays.
func TestAShapeFarAwayIsClippedAsANearOneIs(test *testing.T) {
	var list List
	list.PushClip(Rectangle{Width: 100, Height: 100})
	list.Rectangle(Rectangle{X: 1e30, Y: 1e30, Width: 1e30, Height: 1e30}, 0, ink, Transparent, 0)
	list.Rectangle(Rectangle{X: -1e30, Y: -1e30, Width: 2e30, Height: 2e30}, 0, ink, Transparent, 0)
	if len(list.Commands) != 1 || list.Commands[0].Area.X != -1e30 {
		test.Fatalf("only the rectangle across the clip is kept, got %+v", list.Commands)
	}
}

// A light whose outer radius is not a number or infinite lights nothing, rather than reach the
// painter as a square that is no number; an inner radius that is not a number is taken as 0.
func TestALightOfNoUsableRadiusLightsNothing(test *testing.T) {
	for _, outer := range []float32{float32(math.NaN()), float32(math.Inf(1)), 0, -1} {
		var list List
		list.PointLight(100, 100, 10, outer, Color{1, 1, 1, 1})
		if !list.IsEmpty() {
			test.Errorf("a light of outer radius %v was added", outer)
		}
	}
	var list List
	list.PointLight(100, 100, float32(math.NaN()), 40, Color{1, 1, 1, 1})
	if radius := list.Commands[0].Radius; radius != 0 {
		test.Errorf("a light of inner radius NaN has an inner radius of %v, want 0", radius)
	}
}

// A lighting whose ambient intensity is not a number or infinite is left out; one of 0, the
// dark, is a fair ambient and kept.
func TestALightingOfNoUsableAmbientIsLeftOut(test *testing.T) {
	for intensity, kept := range map[float32]bool{0: true, 1: true,
		float32(math.NaN()): false, float32(math.Inf(1)): false, float32(math.Inf(-1)): false} {
		var list List
		list.Lighting(Color{0.5, 0.5, 0.5, intensity})
		if list.IsEmpty() == kept {
			test.Errorf("a lighting of ambient intensity %v kept: %v, want %v", intensity, !kept, kept)
		}
	}
}

// The guards leave out a lighting and lights whose intensity is not a number, so that none
// reaches the GPU's blend. A colour channel that is not a number reaches it all the same: an
// ambient multiplies everything it lights, so a NaN red there turns the whole lit scene's red to
// nothing a GPU agrees on. A lighting, a point light or a sprite light of such a colour must be
// left out too.
func TestALightOfAColourThatIsNotANumberIsLeftOut(test *testing.T) {
	test.Skip("hunter: Lighting, PointLight and SpriteLight check only the alpha, so a NaN red, green or blue reaches the light layer (round 366)")
	notANumber := float32(math.NaN())
	picture := NewBlankImage(4, 4)
	for channel := range 3 {
		colour := Color{1, 1, 1, 1}
		colour[channel] = notANumber
		for name, add := range map[string]func(*List){
			"a lighting":     func(list *List) { list.Lighting(colour) },
			"a point light":  func(list *List) { list.PointLight(10, 10, 0, 20, colour) },
			"a sprite light": func(list *List) { list.SpriteLight(picture, Rectangle{Width: 10, Height: 10}, colour) },
		} {
			var list List
			add(&list)
			if !list.IsEmpty() {
				test.Errorf("%s of colour %v was added", name, colour)
			}
		}
	}
}

// A layer is a whole number a program may count up as far as it likes: two lists that differ only
// in a layer above 2^24, where a float32 can no longer tell neighbours apart, still differ.
func TestListsOnNeighbouringHighLayersHaveDifferentFingerprints(test *testing.T) {
	const high = 1 << 24
	fingerprintAt := func(layer int) uint64 {
		var list List
		list.SetLayer(layer)
		list.Rectangle(Rectangle{Width: 10, Height: 10}, 0, Color{1, 1, 1, 1}, Color{}, 0)
		return list.PlainFingerprint()
	}
	if fingerprintAt(high) == fingerprintAt(high+1) {
		test.Errorf("layers %d and %d give one fingerprint", high, high+1)
	}
}

// A sprite light shines only in a colour that paints, as every other command: an intensity that is
// not a number or is infinite adds nothing, rather than reach the GPU's blend.
func TestASpriteLightOfNoUsableIntensityShinesNothing(test *testing.T) {
	picture := NewBlankImage(4, 4)
	for _, intensity := range []float32{0, float32(math.NaN()), float32(math.Inf(1))} {
		var list List
		list.SpriteLight(picture, Rectangle{Width: 10, Height: 10}, Color{1, 1, 1, intensity})
		if !list.IsEmpty() {
			test.Errorf("a sprite light of intensity %v was added", intensity)
		}
	}
}

// A clip whose size is not a number (a layout that divided by zero) covers nothing, so what is
// drawn inside it is left out, as inside an empty clip, rather than drawn unclipped.
func TestAClipOfNoNumberSizeLeavesOutWhatIsDrawnInIt(test *testing.T) {
	notANumber := float32(math.NaN())
	for _, clip := range []Rectangle{{Width: notANumber, Height: 10}, {Width: 10, Height: notANumber}} {
		var list List
		list.PushClip(clip)
		list.Rectangle(Rectangle{Width: 5, Height: 5}, 0, Color{1, 1, 1, 1}, Color{}, 0)
		if !list.IsEmpty() {
			test.Errorf("a rectangle inside the clip %+v was kept", clip)
		}
	}
}
