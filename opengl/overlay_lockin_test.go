package opengl

import (
	"image/color"
	"testing"

	"github.com/go-gl/gl/v4.1-core/gl"

	"github.com/akrck02/go-renderer/draw2d"
)

// These tests read back what OpenGL's overlay draws today, pixel by pixel, so that drawing it
// another way (through gles) can be checked against it. They open a hidden window, so they need a
// display (xvfb-run is enough); -short skips them.

// overlayTestSide is the side of the window the flat overlay tests draw in, in pixels.
const overlayTestSide = 64

// The tolerances of a channel, in units of 255: blending rounds by a unit or two, and the blur
// adds a few more steps of rounding.
const (
	blendingTolerance = 2
	blurTolerance     = 4
)

var (
	black       = draw2d.Color{0, 0, 0, 1}
	red         = draw2d.Color{1, 0, 0, 1}
	green       = draw2d.Color{0, 1, 0, 1}
	opaqueWhite = draw2d.Color{1, 1, 1, 1}
)

// pixelFromTop reads the pixel at (x, y) of a frame height pixels tall, counted from the top-left
// as the overlay's layout counts.
func pixelFromTop(x, y, height int) [4]uint8 {
	var pixel [4]uint8
	glFinishAndRead(x, height-1-y, &pixel)
	return pixel
}

// checkPixel checks the red, green and blue of the pixel at (x, y) from the top-left, each within
// tolerance of what is wanted.
func checkPixel(test *testing.T, name string, x, y, height int, wanted [3]uint8, tolerance int) {
	test.Helper()
	pixel := pixelFromTop(x, y, height)
	for channel := range wanted {
		if difference := int(pixel[channel]) - int(wanted[channel]); difference > tolerance || difference < -tolerance {
			test.Errorf("%s at (%d, %d): %v, wanted %v", name, x, y, pixel[:3], wanted)
			return
		}
	}
}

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

// The scene's own path: the overlay drawn over a 3D frame, a frosted panel over the scene, and a
// scene drawn into an area of the framebuffer with the overlay over the whole.
func TestAFrostedPanelOverTheSceneBlursItAndLeavesTheRest(test *testing.T) {
	renderer := newTextureTestRenderer(test)
	world, lens := twoTintedQuads()
	renderer.Draw(world, lens, texturedWidth, texturedHeight, 0)
	const row = 64
	light, dark := pixelFromTop(60, row, texturedHeight), pixelFromTop(40, row, texturedHeight)
	outside := pixelFromTop(2, row, texturedHeight)
	list := &draw2d.List{}
	list.Backdrop(draw2d.Rectangle{X: 32, Y: 32, Width: 192, Height: 64}, 0, 6)
	list.Rectangle(draw2d.Rectangle{Width: 16, Height: 16}, 0, green, draw2d.Color{}, 0)
	world.Overlay.Drawing = list
	renderer.Draw(world, lens, texturedWidth, texturedHeight, 0)
	frostedLight, frostedDark := pixelFromTop(60, row, texturedHeight), pixelFromTop(40, row, texturedHeight)
	if contrast, frosted := int(light[0])-int(dark[0]), int(frostedLight[0])-int(frostedDark[0]); frosted < -blurTolerance || frosted > contrast/8 {
		test.Errorf("the checker under the glass differs by %d in red, it did by %d unfrosted: not blurred", frosted, contrast)
	}
	if got := pixelFromTop(2, row, texturedHeight); got != outside {
		test.Errorf("the scene beside the glass changed from %v to %v", outside, got)
	}
	checkPixel(test, "the panel drawn after the glass", 4, 4, texturedHeight, [3]uint8{0, 255, 0}, blendingTolerance)
}

func TestASceneDrawnInAnAreaLeavesTheRestToTheOverlay(test *testing.T) {
	renderer := newTextureTestRenderer(test)
	world, lens := twoTintedQuads()
	gl.Viewport(0, 0, texturedWidth, texturedHeight)
	gl.ClearColor(1, 0, 1, 1)
	gl.Clear(gl.COLOR_BUFFER_BIT)
	world.Overlay.Drawing = &draw2d.List{}
	world.Overlay.Drawing.Rectangle(draw2d.Rectangle{X: 200, Y: 100, Width: 20, Height: 20}, 0, green, draw2d.Color{}, 0)
	renderer.DrawIn(world, lens, Area{Width: texturedWidth / 2, Height: texturedHeight}, 0)
	renderer.DrawOverlay(world, texturedWidth, texturedHeight)
	magenta := [3]uint8{255, 0, 255}
	if pixel := pixelFromTop(texturedWidth/2-1, 64, texturedHeight); [3]uint8(pixel[:3]) == magenta {
		test.Error("the area's last column shows no scene")
	}
	checkPixel(test, "just past the area", texturedWidth/2, 64, texturedHeight, magenta, 0)
	checkPixel(test, "the overlay past the area", 210, 110, texturedHeight, [3]uint8{0, 255, 0}, blendingTolerance)
	checkPixel(test, "beside the overlay past the area", 180, 110, texturedHeight, magenta, 0)
}
