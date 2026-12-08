package opengl

import (
	"github.com/akrck02/go-renderer/internal/fitting"
	"github.com/akrck02/go-renderer/internal/handles"
	"github.com/akrck02/go-renderer/internal/sceneplan"
	"github.com/akrck02/go-renderer/scene"
	"github.com/go-gl/gl/v4.1-core/gl"
)

// levelVariationUnit is the texture unit of the water level variation.
const levelVariationUnit = 7

// harmonicChannels is how many values a cell of the variation's texture holds: in phase and in
// quadrature (sceneplan.InterleaveHarmonics).
const harmonicChannels = 2

// levelVariationTexture holds the harmonic grids of a varying water surface on the GPU, and a
// placeholder for scenes without one (some drivers check every sampler on every draw).
type levelVariationTexture struct {
	placeholder uint32
	active      bool         // the frame's water has a variation (draws of the sea surface turn it on)
	owner       contextOwner // the renderer whose context the variations are uploaded in
}

func newLevelVariationTexture(owner contextOwner) *levelVariationTexture {
	return &levelVariationTexture{placeholder: uploadHarmonicTexture(1, 1, []float32{0, 0}), owner: owner}
}

// bind gives the scene program the variation of the water, or turns it off.
func (textures *levelVariationTexture) bind(program *shaderProgram, water *scene.Water) {
	program.setInteger("levelVariation", levelVariationUnit)
	gl.ActiveTexture(gl.TEXTURE0 + levelVariationUnit)
	defer gl.ActiveTexture(gl.TEXTURE0)
	textures.active = water != nil && water.Variation != nil && isReadable(water.Variation)
	program.setInteger("levelVariationEnabled", 0)
	if !textures.active {
		gl.BindTexture(gl.TEXTURE_2D, textures.placeholder)
		return
	}
	variation := water.Variation
	gl.BindTexture(gl.TEXTURE_2D, uploadVariation(textures.owner, variation))
	program.setVector4("levelVariationArea", [4]float32{variation.MinimumX, variation.MinimumZ, variation.MaximumX, variation.MaximumZ})
	program.setFloat("levelVariationAngle", variation.Angle)
}

// uploadVariation returns the texture of a variation in the owner's context, uploading it when
// new or changed.
func uploadVariation(owner contextOwner, variation *scene.LevelVariation) uint32 {
	variation.ClearDirty() // counted in its version, which each context's texture is compared with
	contexts := handles.In[SceneRenderer, uint32](&variation.GPU)
	texture, version, uploaded := contexts.Of(owner)
	if uploaded && version == variation.Version() {
		return texture
	}
	renderer := owner.Value()
	if uploaded {
		changed := texture // handed to cgo by address, so on the heap: only here, not in every frame
		gl.DeleteTextures(1, &changed)
		if renderer != nil {
			delete(renderer.made.variations, texture)
		}
	}
	var largestSide int32
	gl.GetIntegerv(gl.MAX_TEXTURE_SIZE, &largestSide)
	// fitted to the device, as every picture uploaded is: a wider grid is refused, and the water
	// would draw flat where OffsetAt lifts what floats on it
	data, columns, rows := fitting.ShrinkGrid(sceneplan.InterleaveHarmonics(variation), harmonicChannels, variation.Columns, variation.Rows, int(largestSide))
	texture = uploadHarmonicTexture(columns, rows, data)
	if renderer != nil {
		renderer.made.variations[texture] = struct{}{}
	}
	contexts.Set(owner, texture, variation.Version())
	return texture
}

// uploadHarmonicTexture creates a two-channel float texture, linearly filtered and clamped.
func uploadHarmonicTexture(columns, rows int, data []float32) uint32 {
	var texture uint32
	gl.GenTextures(1, &texture)
	gl.BindTexture(gl.TEXTURE_2D, texture)
	gl.PixelStorei(gl.UNPACK_ALIGNMENT, 4)
	gl.TexImage2D(gl.TEXTURE_2D, 0, gl.RG32F, int32(columns), int32(rows), 0, gl.RG, gl.FLOAT, gl.Ptr(data))
	setSmoothSampling()
	return texture
}

// isReadable tells whether a variation's grids can be read and uploaded (LevelVariation.Cells).
func isReadable(variation *scene.LevelVariation) bool {
	_, readable := variation.Cells()
	return readable
}
