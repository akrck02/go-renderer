package gles

import (
	"slices"
	"strings"
)

// The least each OpenGL ES version promises for GL_MAX_TEXTURE_SIZE, taken when the driver
// answers nothing usable.
const (
	smallestTextureSideOfES2 = 64
	smallestTextureSideOfES3 = 2048
)

// largeIndicesExtension lets an OpenGL ES 2 context draw with 32-bit indices; ES 3 always can.
const largeIndicesExtension = "GL_OES_element_index_uint"

// LimitsOfOpenGLES works out what an OpenGL ES context takes from what it says of itself, for a
// Functions over one (Android's): its largest texture side (GL_MAX_TEXTURE_SIZE), its version
// (GL_VERSION, "OpenGL ES 3.2 …") and its extensions (GL_EXTENSIONS, names apart by spaces).
// A driver that answers no usable side gets the least its version promises.
func LimitsOfOpenGLES(largestSide int, version, extensions string) Limits {
	isES3 := majorVersionOf(version) >= 3
	if largestSide <= 0 {
		largestSide = smallestTextureSideOfES2
		if isES3 {
			largestSide = smallestTextureSideOfES3
		}
	}
	readsLargeIndices := isES3 || slices.Contains(strings.Fields(extensions), largeIndicesExtension)
	return Limits{LargestTextureSide: largestSide, ReadsLargeIndices: readsLargeIndices, ReadsHalfFloatTextures: isES3,
		SamplesAnySides: isES3}
}

// majorVersionOf reads the major version from an OpenGL ES GL_VERSION string ("OpenGL ES 3.2
// V@0502.0" gives 3), or 0 when the string is not one.
func majorVersionOf(version string) int {
	rest, isES := strings.CutPrefix(version, "OpenGL ES ")
	if !isES || rest == "" || rest[0] < '0' || rest[0] > '9' {
		return 0
	}
	return int(rest[0] - '0')
}
