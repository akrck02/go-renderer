package opengl

import (
	"strings"
	"testing"

	"github.com/go-gl/gl/v4.1-core/gl"

	"github.com/akrck02/go-renderer/backend/gles"
	"github.com/akrck02/go-renderer/draw2d"
	"github.com/akrck02/go-renderer/overlay"
)

// The overlay's shaders are written once, in GLSL ES 1.00; a core profile compiles only what
// desktopShaderSource makes of them, so the words OpenGL ES has and GLSL 4.10 has not must go.
func TestAnOpenGLESShaderIsRewrittenForTheCoreProfile(test *testing.T) {
	const vertex = "#version 100\nattribute vec2 corner;\nvarying vec2 coordinate;\nvoid main() {}\n"
	const fragment = "#version 100\nprecision mediump float;\nvarying vec2 coordinate;\nuniform sampler2D light;\n" +
		"void main() { gl_FragColor = texture2D(light, coordinate); }\n"
	for _, shader := range []struct {
		stage            gles.Enum
		source           string
		wanted, unwanted []string
	}{
		{gles.VertexShader, vertex, []string{"#version 410 core\n", "in vec2 corner;", "out vec2 coordinate;"}, []string{"attribute", "varying"}},
		{gles.FragmentShader, fragment, []string{"#version 410 core\nout vec4 fragmentColor;", "in vec2 coordinate;", "fragmentColor = texture(light, coordinate);"},
			[]string{"#version 100", "varying", "texture2D", "gl_FragColor"}},
	} {
		translated := desktopShaderSource(shader.source, shader.stage)
		for _, word := range shader.wanted {
			if !strings.Contains(translated, word) {
				test.Errorf("stage %#x: %q is missing from\n%s", shader.stage, word, translated)
			}
		}
		for _, word := range shader.unwanted {
			if strings.Contains(translated, word) {
				test.Errorf("stage %#x: %q is left in\n%s", shader.stage, word, translated)
			}
		}
	}
}

// OpenGL 4.1 promises textures of at least 16,384 pixels a side and always reads 32-bit
// indices: the desktop's answer is the driver's, and never fits anything away.
func TestTheDesktopSaysWhatItsDeviceTakes(test *testing.T) {
	openTestContext(test, 64, 64)
	limits := newDesktopFunctions().Limits()
	var largestSide int32
	gl.GetIntegerv(gl.MAX_TEXTURE_SIZE, &largestSide)
	if limits.LargestTextureSide != int(largestSide) || limits.LargestTextureSide < 16384 || !limits.ReadsLargeIndices {
		test.Fatalf("the desktop says %+v; the driver's side is %d, and 4.1 promises 16384 and 32-bit indices", limits, largestSide)
	}
}

// blurlessFunctions is the desktop's OpenGL whose blur shader does not compile: a backdrop that
// cannot blur, as on a frame wider than the device's largest texture (the device-limits plan).
type blurlessFunctions struct {
	*desktopFunctions
	broken map[gles.Shader]bool
}

// blurShaderMark is a word only the blur's fragment shader has: its array of weights.
const blurShaderMark = "weights["

func (functions *blurlessFunctions) SetShaderSource(shader gles.Shader, source string) {
	if strings.Contains(source, blurShaderMark) {
		functions.broken[shader] = true
	}
	functions.desktopFunctions.SetShaderSource(shader, source)
}

func (functions *blurlessFunctions) ShaderCompiled(shader gles.Shader) (bool, string) {
	if functions.broken[shader] {
		return false, "broken on purpose"
	}
	return functions.desktopFunctions.ShaderCompiled(shader)
}

// A backdrop that cannot blur must leave the pixels under it as they are (the device-limits plan,
// step 1): never an opaque black panel.
func TestABackdropThatCannotBlurLeavesThePixelsUnderIt(test *testing.T) {
	openTestContext(test, overlayTestSide, overlayTestSide)
	renderer, err := gles.NewFlatRenderer(&blurlessFunctions{newDesktopFunctions(), map[gles.Shader]bool{}}, overlay.Fonts{})
	if err != nil {
		test.Fatal(err)
	}
	list := &draw2d.List{}
	list.Rectangle(draw2d.Rectangle{Width: overlayTestSide, Height: overlayTestSide}, 0, draw2d.MustHex("#808080"), draw2d.Transparent, 0)
	list.Backdrop(draw2d.Rectangle{X: 16, Y: 16, Width: 32, Height: 32}, 0, 4)
	renderer.Draw(list, black, overlayTestSide, overlayTestSide, 1)
	grey := [3]uint8{128, 128, 128}
	checkPixel(test, "beside the glass", 4, 4, overlayTestSide, grey, blendingTolerance)
	checkPixel(test, "under the glass", 32, 32, overlayTestSide, grey, blendingTolerance)
}

// A backdrop whose blur cannot run leaves the pixels under it as they were, and its panel's tint
// is drawn over them: never a black hole where the glass should be.
func TestABackdropWithoutItsBlurLeavesThePixelsUnderItAndTintsThem(test *testing.T) {
	openTestContext(test, overlayTestSide, overlayTestSide)
	functions := &blurlessFunctions{desktopFunctions: newDesktopFunctions(), broken: map[gles.Shader]bool{}}
	renderer, err := gles.NewFlatRenderer(functions, overlay.Fonts{})
	if err != nil {
		test.Fatal(err)
	}
	list := &draw2d.List{}
	list.Rectangle(draw2d.Rectangle{Width: 32, Height: 64}, 0, opaqueWhite, draw2d.Color{}, 0) // white left, black right
	glass := draw2d.Rectangle{X: 16, Y: 16, Width: 32, Height: 32}
	list.Backdrop(glass, 0, 4)
	list.Rectangle(draw2d.Rectangle{X: 16, Y: 16, Width: 32, Height: 16}, 0, draw2d.Color{1, 0, 0, 0.5}, draw2d.Color{}, 0) // the tint, on the glass's top half
	renderer.Draw(list, black, overlayTestSide, overlayTestSide, 1)
	checkPixel(test, "white under the bare glass", 20, 40, overlayTestSide, [3]uint8{255, 255, 255}, blendingTolerance)
	checkPixel(test, "black under the bare glass", 44, 40, overlayTestSide, [3]uint8{0, 0, 0}, blendingTolerance)
	checkPixel(test, "white under the tint", 20, 20, overlayTestSide, [3]uint8{255, 128, 128}, blendingTolerance)
	checkPixel(test, "black under the tint", 44, 20, overlayTestSide, [3]uint8{128, 0, 0}, blendingTolerance)
}

// smallDeviceFunctions is the desktop's OpenGL answering that its textures are side texels a side
// at most: a frame larger than that cannot be copied for the blur.
type smallDeviceFunctions struct {
	*desktopFunctions
	side int
}

func (functions smallDeviceFunctions) Limits() gles.Limits {
	return gles.Limits{LargestTextureSide: functions.side, ReadsLargeIndices: true}
}

// A backdrop over a frame larger than the device's largest texture is drawn unblurred: the pixels
// under it stay as they are, sharp, not black and not blurred.
func TestABackdropOverAFrameLargerThanTheDeviceLeavesThePixelsUnderIt(test *testing.T) {
	openTestContext(test, overlayTestSide, overlayTestSide)
	renderer, err := gles.NewFlatRenderer(smallDeviceFunctions{newDesktopFunctions(), overlayTestSide / 2}, overlay.Fonts{})
	if err != nil {
		test.Fatal(err)
	}
	list := &draw2d.List{}
	list.Rectangle(draw2d.Rectangle{Width: 32, Height: 64}, 0, opaqueWhite, draw2d.Color{}, 0) // white left, black right
	list.Backdrop(draw2d.Rectangle{X: 16, Y: 16, Width: 32, Height: 32}, 0, 4)
	renderer.Draw(list, black, overlayTestSide, overlayTestSide, 1)
	checkPixel(test, "white beside the edge under the glass", 30, 32, overlayTestSide, [3]uint8{255, 255, 255}, blendingTolerance)
	checkPixel(test, "black beside the edge under the glass", 34, 32, overlayTestSide, [3]uint8{0, 0, 0}, blendingTolerance)
}
