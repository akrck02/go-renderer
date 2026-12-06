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
}

// Unlimited is a device that takes anything, so nothing is fitted: what a backend answers until it
// asks its device.
var Unlimited = Limits{LargestTextureSide: 1 << 30, ReadsLargeIndices: true}
