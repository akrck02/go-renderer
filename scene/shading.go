package scene

import "github.com/akrck02/go-renderer/graphics"

// Shading is a material's own way of being shaded on the GPU: a surface that is not lit as the
// core lights others, such as lava or a force field. A material points to one
// (Material.Shading), and every material that points to the same Shading is drawn by the same
// program. A program makes one, keeps it, and changes its parameters at will: they are read
// every frame, so a change costs nothing more.
//
// Each backend's scene shader has three parts: a prelude of documented inputs (the light, the
// sun, the sky's colours, the night's brightness, the time, the ground's height below a point),
// a default surface shading function, and the main function. A source here replaces the surface
// shading function and, with MovesVertices, the function that moves each vertex too. Fog and
// gamma stay the core's. A chip without fragment shaders (the 3DS) reads Simple instead.
type Shading struct {
	Name    string // for errors: a renderer's ShadingError and the viewer's notices name the shading that failed
	Sources ShadingSources
	Simple  SimpleLook
	// Parameters are the shading's numbers, which its sources read in the same order.
	Parameters [MaximumShadingParameters]graphics.Vector
	// DataTextures are grids of numbers its sources read, the first and the second; nil reads
	// zeros.
	DataTextures [MaximumDataTextures]*DataTexture
	// ReadsGroundDepth asks for the ground depth map: how far below the surface the ground lies.
	// A frame draws the map only when a material in it asks.
	ReadsGroundDepth bool
	// MovesVertices says the sources also move each vertex (waves). Only the main pass moves
	// them: the sun's shadow map and the ground depth map draw the surface where its mesh puts
	// it, so a surface whose vertices move far casts its shadow from where it stands still.
	MovesVertices bool
	// OpaqueInFog makes the surface opaque where the fog is thick, so what lies behind it is not
	// seen through the fog.
	OpaqueInFog bool
	GPU         any // backend handles: the programs built from the sources
}

// MaximumShadingParameters is how many vectors Shading.Parameters holds.
const MaximumShadingParameters = 8

// MaximumDataTextures is how many data textures a Shading reads at most.
const MaximumDataTextures = 2

// ShadingSources are a shading's surface shading function in each shading language. OpenGL is GLSL 4.1,
// for backend/opengl; OpenGLES is GLSL ES 1.00, for backend/gles and the browser; Metal is the
// Metal Shading Language, for backend/metal. A GLSL source joins both stages of the scene program,
// so it keeps its vertex part (displaced) inside #ifdef VERTEX_STAGE and its fragment part
// (surfaceShading) inside #ifdef FRAGMENT_STAGE. A backend whose language is left empty draws the
// material with the default shading.
type ShadingSources struct {
	OpenGL   string
	OpenGLES string
	Metal    string
}

// SimpleLook is how a chip without fragment shaders draws a shading: one of a few ways of
// lighting each vertex, and how opaque the surface is at least. The 3DS reads it.
type SimpleLook struct {
	Lighting       SimpleLighting
	MinimumOpacity float32 // 0 to 1: a translucent surface is never clearer than this
}

// SimpleLighting is the way a vertex is lit in a SimpleLook.
type SimpleLighting int

// The ways a SimpleLook lights a vertex.
const (
	SimpleLit      SimpleLighting = iota // lit by the sun and the sky, as the default shading
	SimpleUnlit                          // its own colour, dimmed by the night
	SimpleSkySheen                       // flat light that turns towards the sky's reflection at grazing angles
)

// ReadsGroundDepth tells whether a material asks for the ground depth map: its Shading does
// (Shading.ReadsGroundDepth). A nil material, or one without a shading, does not.
func (material *Material) ReadsGroundDepth() bool {
	return material != nil && material.Shading != nil && material.Shading.ReadsGroundDepth
}
