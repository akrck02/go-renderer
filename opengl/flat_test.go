package opengl

import (
	"image"
	"image/color"
	"slices"
	"testing"

	"github.com/akrck02/go-renderer/draw2d"
	"github.com/akrck02/go-renderer/opengl/overlay"
	"github.com/go-gl/gl/v4.1-core/gl"
)

// grey is the background the lights fall on: half of each channel.
var grey = draw2d.Color{0.5, 0.5, 0.5, 1}

// TestTheLightLayerLightsTheFrame draws lit lists on OpenGL and reads back the pixels: the ambient
// alone tints the frame, and a point light is full at its centre and gone past its edge. It opens
// a hidden window, so it needs a display; -short skips it.
func TestTheLightLayerLightsTheFrame(test *testing.T) {
	renderer := openLightTestWindow(test, lightTestSide, lightTestSide)
	centre, corner := lightTestSide/2, 2
	cases := []struct {
		name           string
		draw           func(list *draw2d.List)
		at             int
		wanted         uint8
		wantedAtCorner uint8
	}{
		{"a white ambient leaves the colours as they are", func(list *draw2d.List) {
			list.Lighting(draw2d.Color{1, 1, 1, 1})
		}, centre, 128, 128},
		{"an ambient at half intensity halves them", func(list *draw2d.List) {
			list.Lighting(draw2d.Color{1, 1, 1, 0.5})
		}, centre, 64, 64},
		{"an ambient at twice the intensity doubles them", func(list *draw2d.List) {
			list.Lighting(draw2d.Color{1, 1, 1, 2})
		}, centre, 255, 255},
		{"a point light in the dark lights its centre only", func(list *draw2d.List) {
			list.PointLight(lightTestSide/2, lightTestSide/2, 8, 24, draw2d.Color{1, 1, 1, 1})
			list.Lighting(draw2d.Color{0, 0, 0, 1})
		}, centre, 128, 0},
	}
	for _, testCase := range cases {
		list := &draw2d.List{}
		testCase.draw(list)
		renderer.Draw(list, grey, lightTestSide, lightTestSide, 1)
		checkRed(test, testCase.name+", at the centre", centre, testCase.wanted)
		checkRed(test, testCase.name+", at a corner", corner, testCase.wantedAtCorner)
	}
}

// TestALightingLeavesWhatIsDrawnAfterItUnlit checks that an interface drawn after the lighting
// keeps its colours in the dark.
func TestALightingLeavesWhatIsDrawnAfterItUnlit(test *testing.T) {
	renderer := openLightTestWindow(test, lightTestSide, lightTestSide)
	list := &draw2d.List{}
	list.Lighting(draw2d.Color{0, 0, 0, 1})
	list.Rectangle(draw2d.Rectangle{X: 16, Y: 16, Width: 32, Height: 32}, 0, grey, draw2d.Color{}, 0)
	renderer.Draw(list, grey, lightTestSide, lightTestSide, 1)
	checkRed(test, "the rectangle after the lighting", lightTestSide/2, 128)
	checkRed(test, "the background before it", 2, 0)
}

// TestASpriteLightShinesThroughItsPicture lights the dark with a picture white on its left half and
// clear on its right: only the left is lit.
func TestASpriteLightShinesThroughItsPicture(test *testing.T) {
	renderer := openLightTestWindow(test, lightTestSide, lightTestSide)
	const pictureSide = 8
	pixels := image.NewNRGBA(image.Rect(0, 0, pictureSide, pictureSide))
	for x := range pictureSide / 2 {
		for y := range pictureSide {
			pixels.Set(x, y, color.NRGBA{255, 255, 255, 255})
		}
	}
	list := &draw2d.List{}
	list.SpriteLight(draw2d.NewImage(pixels), draw2d.Rectangle{Width: lightTestSide, Height: lightTestSide}, draw2d.Color{1, 1, 1, 1})
	list.Lighting(draw2d.Color{0, 0, 0, 1})
	renderer.Draw(list, grey, lightTestSide, lightTestSide, 1)
	checkRedAt(test, "the left, under the white", 8, lightTestSide/2, 128)
	checkRedAt(test, "the right, under the clear", lightTestSide-8, lightTestSide/2, 0)
}

// TestABackdropAndALightingCutTheDrawingInTurn draws a glass panel, lights it in the dark, and
// draws a panel after: the glass goes dark with the rest, the panel after keeps its colour.
func TestABackdropAndALightingCutTheDrawingInTurn(test *testing.T) {
	renderer := openLightTestWindow(test, lightTestSide, lightTestSide)
	list := &draw2d.List{}
	list.Backdrop(draw2d.Rectangle{X: 4, Y: 4, Width: 24, Height: 24}, 0, 4)
	list.Lighting(draw2d.Color{0, 0, 0, 1})
	list.Rectangle(draw2d.Rectangle{X: 36, Y: 36, Width: 24, Height: 24}, 0, grey, draw2d.Color{}, 0)
	renderer.Draw(list, grey, lightTestSide, lightTestSide, 1)
	checkRedAt(test, "the glass panel, lit in the dark", 16, lightTestSide-16, 0)
	checkRedAt(test, "the panel after the lighting", 48, lightTestSide-48, 128)
}

// The measured frame's size, in pixels: a laptop's window.
const (
	measuredWidth  = 1280
	measuredHeight = 760
)

// BenchmarkAFrameUnlit and BenchmarkAFrameWithEightLights measure a frame of panels without and
// with eight point lights, the GPU's work waited for. Each opens its own window: OpenGL is bound
// to the thread that made it, and a sub-benchmark would run on another.
func BenchmarkAFrameUnlit(benchmark *testing.B) { measureFrame(benchmark, false) }

func BenchmarkAFrameWithEightLights(benchmark *testing.B) { measureFrame(benchmark, true) }

// measureFrame measures the frame of measuredFrame, lit or not, drawn again and again.
func measureFrame(benchmark *testing.B, lit bool) {
	renderer := openLightTestWindow(benchmark, measuredWidth, measuredHeight)
	list := measuredFrame(lit)
	benchmark.ResetTimer()
	for range benchmark.N {
		renderer.Draw(list, grey, measuredWidth, measuredHeight, 1)
		gl.Finish()
	}
}

// measuredFrame is twenty panels in rows, and when lit, eight lights over a dim ambient.
func measuredFrame(lit bool) *draw2d.List {
	const panels, columns, panelSide, lights, lightRadius = 20, 5, 200, 8, 160
	list := &draw2d.List{}
	for index := range panels {
		area := draw2d.Rectangle{X: float32(index%columns) * 250, Y: float32(index/columns) * 180, Width: panelSide, Height: panelSide / 2}
		list.Rectangle(area, 12, draw2d.Color{0.8, 0.7, 0.6, 1}, draw2d.Color{}, 0)
	}
	if !lit {
		return list
	}
	for index := range lights {
		x, y := float32(index%4)*320+160, float32(index/4)*380+190
		list.PointLight(x, y, lightRadius/2, lightRadius, draw2d.Color{1, 0.9, 0.6, 1})
	}
	list.Lighting(draw2d.Color{0.6, 0.6, 0.8, 0.7})
	return list
}

// TestALightingUnderAClipLeavesTheRestOfTheFrame lights the dark inside a clip only: what is drawn
// outside it, an interface around a scene's view, keeps its colours.
func TestALightingUnderAClipLeavesTheRestOfTheFrame(test *testing.T) {
	renderer := openLightTestWindow(test, lightTestSide, lightTestSide)
	list := &draw2d.List{}
	list.PushClip(draw2d.Rectangle{Width: lightTestSide / 2, Height: lightTestSide})
	list.Lighting(draw2d.Color{0, 0, 0, 1})
	list.PopClip()
	renderer.Draw(list, grey, lightTestSide, lightTestSide, 1)
	checkRedAt(test, "inside the clip, in the dark", 8, lightTestSide/2, 0)
	checkRedAt(test, "outside the clip", lightTestSide-8, lightTestSide/2, 128)
}

// openLightTestWindow opens a hidden window with an OpenGL context of a size, and a flat renderer.
func openLightTestWindow(test testing.TB, width, height int) *FlatRenderer {
	test.Helper()
	openTestContext(test, width, height)
	renderer, err := NewFlatRenderer(overlay.Fonts{})
	if err != nil {
		test.Fatal(err)
	}
	return renderer
}

// TestAFrameAfterTheFirstAllocatesNothing draws panels behind glass, under eight lights: every
// pass of a flat frame, none of which may make garbage once the first frame has made its buffers.
func TestAFrameAfterTheFirstAllocatesNothing(test *testing.T) {
	renderer := openLightTestWindow(test, measuredWidth, measuredHeight)
	list := measuredFrame(true)
	list.Backdrop(draw2d.Rectangle{X: 40, Y: 40, Width: 300, Height: 200}, 12, 6)
	list.Rectangle(draw2d.Rectangle{X: 40, Y: 40, Width: 300, Height: 200}, 12, draw2d.Color{1, 1, 1, 0.4}, draw2d.Color{}, 0)
	renderer.Draw(list, grey, measuredWidth, measuredHeight, 1)
	allocations := testing.AllocsPerRun(10, func() {
		renderer.Draw(list, grey, measuredWidth, measuredHeight, 1)
		gl.Finish()
	})
	if allocations != 0 {
		test.Fatalf("a frame allocates %v times", allocations)
	}
}

// The tests below read back what the overlay draws, pixel by pixel, so that drawing it another way
// can be checked against them. They open a hidden window, so they need a display (xvfb-run is
// enough); -short skips them.

// overlayTestSide is the side of the window the flat overlay tests draw in, in pixels.
const overlayTestSide = 64

// The colours the overlay tests draw with.
var (
	black       = draw2d.Color{0, 0, 0, 1}
	red         = draw2d.Color{1, 0, 0, 1}
	green       = draw2d.Color{0, 1, 0, 1}
	opaqueWhite = draw2d.Color{1, 1, 1, 1}
)

func TestAQuadFillsExactlyItsPixels(test *testing.T) {
	renderer := openLightTestWindow(test, overlayTestSide, overlayTestSide)
	list := &draw2d.List{}
	list.Rectangle(draw2d.Rectangle{X: 16, Y: 16, Width: 32, Height: 32}, 0, red, draw2d.Color{}, 0)
	renderer.Draw(list, black, overlayTestSide, overlayTestSide, 1)
	for _, x := range []int{16, 32, 47} {
		checkPixel(test, "inside the quad", x, 32, overlayTestSide, [3]uint8{255, 0, 0}, blendingTolerance)
		checkPixel(test, "inside the quad", 32, x, overlayTestSide, [3]uint8{255, 0, 0}, blendingTolerance)
	}
	for _, x := range []int{15, 48} {
		checkPixel(test, "beside the quad", x, 32, overlayTestSide, [3]uint8{}, blendingTolerance)
		checkPixel(test, "above or below the quad", 32, x, overlayTestSide, [3]uint8{}, blendingTolerance)
	}
}

func TestARoundedCornerLeavesItsCornerAndSmoothsItsCurve(test *testing.T) {
	renderer := openLightTestWindow(test, overlayTestSide, overlayTestSide)
	list := &draw2d.List{}
	list.Rectangle(draw2d.Rectangle{X: 16, Y: 16, Width: 32, Height: 32}, 12, red, green, 2)
	renderer.Draw(list, black, overlayTestSide, overlayTestSide, 1)
	checkPixel(test, "the cut corner", 17, 17, overlayTestSide, [3]uint8{}, blendingTolerance)
	checkPixel(test, "the border on the curve", 20, 20, overlayTestSide, [3]uint8{0, 255, 0}, blendingTolerance)
	checkPixel(test, "the curve's edge, half covered", 19, 19, overlayTestSide, [3]uint8{64, 122, 0}, blendingTolerance)
	checkPixel(test, "the border on the top side", 28, 16, overlayTestSide, [3]uint8{3, 252, 0}, blendingTolerance)
	checkPixel(test, "the fill against the border", 18, 32, overlayTestSide, [3]uint8{252, 3, 0}, blendingTolerance)
	checkPixel(test, "the fill", 32, 32, overlayTestSide, [3]uint8{255, 0, 0}, blendingTolerance)
}

func TestAColouredLightFallsOffBetweenItsRadii(test *testing.T) {
	renderer := openLightTestWindow(test, overlayTestSide, overlayTestSide)
	list := &draw2d.List{}
	list.PointLight(32, 32, 8, 24, draw2d.Color{1, 0.5, 0, 1})
	list.Lighting(black)
	renderer.Draw(list, grey, overlayTestSide, overlayTestSide, 1)
	checkPixel(test, "the centre", 32, 32, overlayTestSide, [3]uint8{128, 64, 0}, blendingTolerance)
	checkPixel(test, "the inner radius", 40, 32, overlayTestSide, [3]uint8{128, 64, 0}, blendingTolerance)
	checkPixel(test, "halfway out", 48, 32, overlayTestSide, [3]uint8{58, 30, 0}, blendingTolerance)
	checkPixel(test, "the outer radius", 56, 32, overlayTestSide, [3]uint8{}, blendingTolerance)
}

func TestAFrostedBackdropBlursOnlyWhatIsUnderIt(test *testing.T) {
	renderer := openLightTestWindow(test, overlayTestSide, overlayTestSide)
	list := &draw2d.List{}
	list.Rectangle(draw2d.Rectangle{Width: 32, Height: 64}, 0, opaqueWhite, draw2d.Color{}, 0) // white left, black right
	list.Backdrop(draw2d.Rectangle{X: 16, Y: 16, Width: 32, Height: 32}, 0, 4)
	renderer.Draw(list, black, overlayTestSide, overlayTestSide, 1)
	for _, sample := range []struct {
		x     int
		value uint8
	}{{17, 255}, {24, 250}, {28, 207}, {31, 141}, {32, 114}, {36, 32}, {46, 0}} {
		level := sample.value
		checkPixel(test, "under the glass", sample.x, 32, overlayTestSide, [3]uint8{level, level, level}, blurTolerance)
	}
	checkPixel(test, "above the glass, opaqueWhite", 31, 8, overlayTestSide, [3]uint8{255, 255, 255}, blendingTolerance)
	checkPixel(test, "above the glass, black", 32, 8, overlayTestSide, [3]uint8{}, blendingTolerance)
}

func TestAPictureIsDrawnFromTheTextureStore(test *testing.T) {
	renderer := openLightTestWindow(test, overlayTestSide, overlayTestSide)
	picture := draw2d.NewBlankImage(2, 2)
	picture.Pixels.SetNRGBA(0, 0, color.NRGBA{255, 0, 0, 255})
	picture.Pixels.SetNRGBA(1, 0, color.NRGBA{0, 255, 0, 255})
	picture.Pixels.SetNRGBA(0, 1, color.NRGBA{0, 0, 255, 255})
	picture.Pixels.SetNRGBA(1, 1, color.NRGBA{255, 255, 255, 128}) // half see-through
	picture.Sharp = true
	list := &draw2d.List{}
	list.Image(picture, draw2d.Rectangle{X: 16, Y: 16, Width: 32, Height: 32}, 0, opaqueWhite)
	renderer.Draw(list, black, overlayTestSide, overlayTestSide, 1)
	checkPixel(test, "the top-left pixel", 20, 20, overlayTestSide, [3]uint8{255, 0, 0}, blendingTolerance)
	checkPixel(test, "the top-left pixel's last column", 31, 20, overlayTestSide, [3]uint8{255, 0, 0}, blendingTolerance)
	checkPixel(test, "the top-right pixel", 32, 20, overlayTestSide, [3]uint8{0, 255, 0}, blendingTolerance)
	checkPixel(test, "the bottom-left pixel", 20, 44, overlayTestSide, [3]uint8{0, 0, 255}, blendingTolerance)
	checkPixel(test, "the half see-through pixel", 44, 44, overlayTestSide, [3]uint8{128, 128, 128}, blendingTolerance)
	checkPixel(test, "beside the picture", 15, 20, overlayTestSide, [3]uint8{}, blendingTolerance)
}

func TestTextIsDrawnWithinItsLineAndLeavesItsCounters(test *testing.T) {
	renderer := openLightTestWindow(test, overlayTestSide, overlayTestSide)
	list := &draw2d.List{}
	list.Text("H", 16, 48, 32, draw2d.Regular, opaqueWhite)
	renderer.Draw(list, black, overlayTestSide, overlayTestSide, 1)
	checkPixel(test, "the left stem", 20, 30, overlayTestSide, [3]uint8{255, 255, 255}, blendingTolerance)
	checkPixel(test, "the right stem", 34, 30, overlayTestSide, [3]uint8{255, 255, 255}, blendingTolerance)
	checkPixel(test, "the bar", 27, 36, overlayTestSide, [3]uint8{255, 255, 255}, blendingTolerance)
	checkPixel(test, "between the stems, above the bar", 27, 30, overlayTestSide, [3]uint8{}, blendingTolerance)
	for y := range overlayTestSide {
		for x := range overlayTestSide {
			inside := x >= 16 && x < 44 && y >= 20 && y <= 48
			if pixel := pixelFromTop(x, y, overlayTestSide); !inside && pixel[0] > blendingTolerance {
				test.Fatalf("text left the box of its glyph at (%d, %d): %v", x, y, pixel)
			}
		}
	}
}

// typingSide is the side of the window the typing test draws in, in pixels.
const typingSide = 160

// typedLine is a line of Greek letters, none drawn ahead of need, so each new one is added to the
// atlas on the frame it is typed.
const typedLine = "αβγδεζηθικλμ"

// The atlas sends the GPU only the area new characters were drawn into: text typed a letter a
// frame looks on screen exactly as the same text drawn at once, which sends the atlas whole.
func TestTextTypedALetterAFrameLooksAsTextDrawnAtOnce(test *testing.T) {
	openTestContext(test, typingSide, typingSide)
	typed := drawnTyping(test, len([]rune(typedLine)))
	atOnce := drawnTyping(test, 1)
	if !slices.Equal(typed, atOnce) {
		test.Error("text typed a letter a frame looks different from the same text drawn at once")
	}
}

// drawnTyping draws typedLine on a fresh renderer in the given number of frames, a letter more
// each frame and the whole line on the last, and reads the last frame.
func drawnTyping(test *testing.T, frames int) []byte {
	test.Helper()
	renderer, err := NewFlatRenderer(overlay.Fonts{})
	if err != nil {
		test.Fatal(err)
	}
	letters := []rune(typedLine)
	for frame := 1; frame <= frames; frame++ {
		shown := letters[:len(letters)-frames+frame]
		list := &draw2d.List{}
		list.Text(string(shown), 4, 40, 18, draw2d.Regular, draw2d.Color{0, 0, 0, 1})
		renderer.Draw(list, draw2d.Color{1, 1, 1, 1}, typingSide, typingSide, 1)
	}
	pixels := make([]byte, typingSide*typingSide*4)
	gl.ReadPixels(0, 0, typingSide, typingSide, gl.RGBA, gl.UNSIGNED_BYTE, gl.Ptr(&pixels[0]))
	return pixels
}
