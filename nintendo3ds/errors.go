package nintendo3ds

import "github.com/akrck02/go-renderer/failure"

// Codes of the errors the 3DS screens and renderers return.
var (
	// ScreenNotOpened is a screen citro3d could not prepare for drawing.
	ScreenNotOpened = failure.Define("nintendo3ds.screen-not-opened", "citro3d could not open the screen")
	// InvalidShader is a shader binary that is empty or that the GPU's library cannot read.
	InvalidShader = failure.Define("nintendo3ds.invalid-shader", "the shader binary cannot be read")
	// InvalidVertices is a list of values that does not make whole vertices.
	InvalidVertices = failure.Define("nintendo3ds.invalid-vertices", "the values do not make whole vertices")
	// OutOfLinearMemory is the GPU's memory (linear memory) full.
	OutOfLinearMemory = failure.Define("nintendo3ds.out-of-linear-memory", "the GPU's linear memory is full")
)

// TextureLosesTransparency is a texture with see-through pixels asked to be kept in a format
// without opacity (RGB565 or ETC1). Drawing keeps such a texture in RGBA8 instead.
var TextureLosesTransparency = failure.Define("nintendo3ds.texture-loses-transparency",
	"the texture has see-through pixels and its format keeps no opacity")

// LightsUnlit is no room in the GPU's memory for the 2D lights' textures, reported once through
// the painter's Report: lists are drawn without their lights from then on, as the textures are
// not tried for again.
var LightsUnlit = failure.Define("nintendo3ds.lights-unlit",
	"there is no room for the 2D lights' textures, so lists are drawn unlit")

// ListsUnpainted is no room in the GPU's memory for a 2D list's corners, the atlas's texture or
// the rectangles' indices, reported once for each flat renderer through the painter's Report: the
// lists that do not fit are not painted, and each frame tries again, as memory may have been freed.
var ListsUnpainted = failure.Define("nintendo3ds.lists-unpainted",
	"there is no room in the GPU's memory for a 2D list, so it is not painted")

// reporter tells a program of a problem a frame works around: the overlay's painter
// (overlay.Painter.Report), through its Warn or, without one, a warning line on the console.
type reporter interface {
	Report(message string)
}

// toldOnce tells a program of a failure the first time it happens and keeps quiet after it: a
// failure that comes back at every frame (a GPU's memory still full) would otherwise write a
// line at every frame.
type toldOnce struct {
	told bool
}

// tell reports the error's message through to, unless it was told already.
func (once *toldOnce) tell(to reporter, err error) {
	if once.told {
		return
	}
	once.told = true
	to.Report(err.Error())
}
