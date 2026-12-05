package android

import (
	"testing"

	"github.com/akrck02/go-renderer/gles"
)

// What an OpenGL ES context says of itself decides what the renderers fit: an ES 3 context always
// reads 32-bit indices, an ES 2 one only with GL_OES_element_index_uint, and a side the driver
// does not give falls back to the least the version promises, never to 0.
func TestAContextsLimitsComeFromItsVersionAndExtensions(test *testing.T) {
	cases := []struct {
		name        string
		largestSide int
		version     string
		extensions  string
		want        gles.Limits
	}{
		{"ES 3", 4096, "OpenGL ES 3.2 V@0502.0", "", gles.Limits{LargestTextureSide: 4096, ReadsLargeIndices: true}},
		{"ES 2 with the extension", 2048, "OpenGL ES 2.0 build 1.0",
			"GL_OES_rgb8_rgba8 GL_OES_element_index_uint GL_OES_depth24", gles.Limits{LargestTextureSide: 2048, ReadsLargeIndices: true}},
		{"ES 2 without it", 2048, "OpenGL ES 2.0 build 1.0", "GL_OES_rgb8_rgba8 GL_OES_element_index_uint_more",
			gles.Limits{LargestTextureSide: 2048}},
		{"ES 2 with no side", 0, "OpenGL ES 2.0", "", gles.Limits{LargestTextureSide: 64}},
		{"ES 3 with no side", 0, "OpenGL ES 3.0", "", gles.Limits{LargestTextureSide: 2048, ReadsLargeIndices: true}},
		{"an unreadable version", 1024, "", "", gles.Limits{LargestTextureSide: 1024}},
	}
	for _, each := range cases {
		if got := limitsOf(each.largestSide, each.version, each.extensions); got != each.want {
			test.Errorf("%s: got %+v, want %+v", each.name, got, each.want)
		}
	}
}
