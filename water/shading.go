package water

import (
	"cmp"

	"github.com/akrck02/go-renderer/graphics"
	"github.com/akrck02/go-renderer/scene"
)

// Where the sea's shading keeps its numbers (scene.Shading.Parameters), which its sources read
// by the same places:
//
//	0  the shallow colour
//	1  the wave length, the colour depth, the shore's fade, and 1 when the tide moves it
//	2  the tide's area: minimum x, minimum z, maximum x, maximum z
//	3  the tide's angle (x)
//
// A river's shading reads only the wave length, in the same place. The tide's grids are the
// first data texture: in phase (r) and in quadrature (g).
const (
	shallowColorParameter = 0
	measuresParameter     = 1
	tideAreaParameter     = 2
	tideAngleParameter    = 3
)

// minimumOpacity is how opaque water is at least on a chip without fragment shaders (the 3DS),
// which cannot fade it by its depth: never more than a quarter clear.
const minimumOpacity = 0.75

// waterLook is how a chip without fragment shaders draws the sea and rivers: light that turns to
// the sky's reflection at grazing angles.
var waterLook = scene.SimpleLook{Lighting: scene.SimpleSkySheen, MinimumOpacity: minimumOpacity}

// newSeaShading makes the sea's shading, its parameters filled from the settings and its tide's
// grids uploaded as its first data texture.
func newSeaShading(settings SeaSettings) *scene.Shading {
	shading := &scene.Shading{Name: "sea",
		Sources: scene.ShadingSources{OpenGL: seaOpenGL, OpenGLES: seaOpenGLES, Metal: seaMetal},
		Simple:  waterLook, ReadsGroundDepth: true, MovesVertices: true, OpaqueInFog: true}
	shading.Parameters[shallowColorParameter] = cmp.Or(settings.Shallow, defaultShallowColor)
	_, colorDepth, shoreFade := depthsOf(settings)
	shading.Parameters[measuresParameter] = graphics.Vector{waveLengthOf(settings), colorDepth, shoreFade, 0}
	tide := settings.Tide
	if tide == nil {
		return shading
	}
	shading.Parameters[tideAngleParameter][0] = tide.Angle
	if shading.DataTextures[0] = tide.dataTexture(); shading.DataTextures[0] == nil {
		return shading // grids that cannot be read leave the sea still
	}
	shading.Parameters[measuresParameter][3] = 1
	shading.Parameters[tideAreaParameter] = graphics.Vector{tide.MinimumX, tide.MinimumZ, tide.MaximumX, tide.MaximumZ}
	return shading
}

// River is a shading for rivers and lakes: water whose waves, waveLength long (world units; the
// sea's, Sea.WaveLength, beside one), catch the sky and the sun, in the material's own colour.
// Its material is transparent. Every material that shares one River is drawn by one program, so
// a program makes one and gives it to each of its rivers.
func River(waveLength float32) *scene.Shading {
	shading := &scene.Shading{Name: "river",
		Sources: scene.ShadingSources{OpenGL: riverOpenGL, OpenGLES: riverOpenGLES, Metal: riverMetal},
		Simple:  waterLook, OpaqueInFog: true}
	if !isUsableLength(waveLength) {
		waveLength = 1
	}
	shading.Parameters[measuresParameter][0] = waveLength
	return shading
}

// Waterfall is a shading for falling water: streaks that run down the surface at speeds of their
// own, in the material's colour, dimmed by the night. Its material is transparent. As with River,
// one is shared by every waterfall.
func Waterfall() *scene.Shading {
	return &scene.Shading{Name: "waterfall",
		Sources: scene.ShadingSources{OpenGL: waterfallOpenGL, OpenGLES: waterfallOpenGLES, Metal: waterfallMetal},
		Simple:  scene.SimpleLook{Lighting: scene.SimpleUnlit}, OpaqueInFog: true}
}
