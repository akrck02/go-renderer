package opengl

import (
	"strings"
	"testing"

	"github.com/akrck02/go-renderer/draw2d"
	"github.com/akrck02/go-renderer/gles"
	"github.com/akrck02/go-renderer/opengl/overlay"
)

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
// step 1). Today its quads still sample the blur's texture unit, which has nothing bound: the
// glass is an opaque black panel.
func TestABackdropThatCannotBlurLeavesThePixelsUnderIt(test *testing.T) {
	test.Skip("hunter: a backdrop whose blur cannot run is drawn opaque black (severity 2)")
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
