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

// Codes of what the flat renderer gives up to fit the 3DS, reported once each through the
// painter's Report.
var (
	// PicturesTooLarge is the overlay's pictures grown past the largest texture: pictures added
	// after that are not drawn.
	PicturesTooLarge = failure.Define("nintendo3ds.pictures-too-large",
		"the overlay's pictures outgrew the largest texture, and new ones are not drawn")
	// AtlasTooLarge is the overlay's atlas grown past the largest texture: glyphs and icons added
	// after that are not drawn.
	AtlasTooLarge = failure.Define("nintendo3ds.atlas-too-large",
		"the overlay's atlas outgrew the largest texture, and new glyphs and icons are not drawn")
	// LightsUnlit is no room for the 2D lights' textures: lists are drawn without their lights.
	LightsUnlit = failure.Define("nintendo3ds.lights-unlit",
		"there is no room for the 2D lights' textures, so lists are drawn unlit")
)
