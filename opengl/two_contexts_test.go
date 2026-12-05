package opengl

import (
	"testing"

	"github.com/go-gl/gl/v4.1-core/gl"
	"github.com/go-gl/glfw/v3.4/glfw"

	"github.com/akrck02/go-renderer/opengl/overlay"
)

// Hunter q, round 49: one scene drawn by two desktop renderers, each in a window of its own, so
// each in its own OpenGL context (GLFW shares none unless asked).

// openSecondContext opens another hidden window, with a context of its own, and makes it current.
func openSecondContext(test *testing.T) *glfw.Window {
	test.Helper()
	window, err := glfw.CreateWindow(texturedWidth, texturedHeight, "second", nil, nil)
	if err != nil {
		test.Skip("no second OpenGL 4.1 window: ", err)
	}
	test.Cleanup(window.Destroy)
	window.MakeContextCurrent()
	return window
}

// centrePixel is the pixel at the middle of the left quad of twoTintedQuads' frame.
func centrePixel() [4]byte {
	var pixel [4]byte
	gl.ReadPixels(texturedWidth/4, texturedHeight/2, 1, 1, gl.RGBA, gl.UNSIGNED_BYTE, gl.Ptr(&pixel[0]))
	return pixel
}

// The second window draws the scene as the first does: its renderer must not take the meshes'
// buffers (Mesh.GPU), made in the first context, for its own, where those names mean nothing.
func TestASceneDrawnInTwoWindowsLooksTheSameInBoth(test *testing.T) {
	test.Skip("hunter: opengl keeps a mesh's buffers in Mesh.GPU with no owner, so a second context draws with the first's names and shows nothing (severity 2)")
	first := newTextureTestRenderer(test)
	firstWindow := glfw.GetCurrentContext()
	world, lens := twoTintedQuads()
	first.Draw(world, lens, texturedWidth, texturedHeight, 0)
	want := centrePixel()
	openSecondContext(test)
	second, err := NewSceneRenderer(overlay.Fonts{})
	if err != nil {
		test.Fatal(err)
	}
	second.Shadows.Enabled = false
	second.Draw(world, lens, texturedWidth, texturedHeight, 0)
	if got := centrePixel(); got != want {
		test.Errorf("the second window shows %v where the first shows %v", got, want)
	}
	firstWindow.MakeContextCurrent()
	first.Draw(world, lens, texturedWidth, texturedHeight, 0)
	if got := centrePixel(); got != want {
		test.Errorf("after the second window drew, the first shows %v where it showed %v", got, want)
	}
}
