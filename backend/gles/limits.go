package gles

// Limits is what a graphics device can take: what the renderers fit their uploads to, so a
// program never draws blank on a smaller GPU. Each Functions reads it from its device; a renderer
// asks once, when it is made, so a context made again is asked again.
type Limits struct {
	// LargestTextureSide is the widest texture the device accepts, in pixels a side
	// (GL_MAX_TEXTURE_SIZE).
	LargestTextureSide int
	// ReadsLargeIndices is whether indexed draws may use 32-bit indices: always on desktop
	// OpenGL, OpenGL ES 3 and WebGL2; on OpenGL ES 2 only with OES_element_index_uint.
	ReadsLargeIndices bool
	// ReadsHalfFloatTextures is whether the device takes and filters textures of half floats
	// (RGBA16F), which shadings' data textures are uploaded as: desktop OpenGL, OpenGL ES 3 and
	// WebGL2. Without them a shading reads its data textures as zeros.
	ReadsHalfFloatTextures bool
	// SamplesAnySides is whether the device repeats a picture, and makes its smaller copies
	// (mipmaps), whatever its sides: desktop OpenGL, OpenGL ES 3 and WebGL2. OpenGL ES 2 does
	// only for sides that are powers of two, and clamps any other picture at its edges.
	SamplesAnySides bool
}
