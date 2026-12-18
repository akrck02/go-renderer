package gles

import "testing"

// What an OpenGL ES context says of itself decides what the renderers fit: an ES 3 context always
// reads 32-bit indices, an ES 2 one only with GL_OES_element_index_uint, and a side the driver
// does not give falls back to the least the version promises, never to 0.
func TestAContextsLimitsComeFromItsVersionAndExtensions(test *testing.T) {
	cases := []struct {
		name        string
		largestSide int
		version     string
		extensions  string
		want        Limits
	}{
		{"ES 3", 4096, "OpenGL ES 3.2 V@0502.0", "", Limits{LargestTextureSide: 4096, ReadsLargeIndices: true, ReadsHalfFloatTextures: true, SamplesAnySides: true}},
		{"ES 2 with the extension", 2048, "OpenGL ES 2.0 build 1.0",
			"GL_OES_rgb8_rgba8 GL_OES_element_index_uint GL_OES_depth24", Limits{LargestTextureSide: 2048, ReadsLargeIndices: true}},
		{"ES 2 without it", 2048, "OpenGL ES 2.0 build 1.0", "GL_OES_rgb8_rgba8 GL_OES_element_index_uint_more",
			Limits{LargestTextureSide: 2048}},
		{"ES 2 with no side", 0, "OpenGL ES 2.0", "", Limits{LargestTextureSide: 64}},
		{"ES 3 with no side", 0, "OpenGL ES 3.0", "", Limits{LargestTextureSide: 2048, ReadsLargeIndices: true, ReadsHalfFloatTextures: true,
			SamplesAnySides: true}},
		{"an unreadable version", 1024, "", "", Limits{LargestTextureSide: 1024}},
	}
	for _, each := range cases {
		if got := LimitsOfOpenGLES(each.largestSide, each.version, each.extensions); got != each.want {
			test.Errorf("%s: got %+v, want %+v", each.name, got, each.want)
		}
	}
}

// The major version is read after "OpenGL ES ", whatever the vendor writes after it; a string of
// another API (ES-CM, the 1.x profile) is not an ES 2 or 3 one.
func TestTheVersionIsReadThroughTheVendorsText(test *testing.T) {
	cases := map[string]int{
		"OpenGL ES 3.2 V@0502.0 (GIT@...)":       3,
		"OpenGL ES 3.0 (OpenGL ES 3.0 Chromium)": 3,
		"OpenGL ES 3.1 Mesa 23.0.4":              3,
		"OpenGL ES 3.2 build 1.13@5776728":       3,
		"OpenGL ES 2.0 build 1.9@2166536":        2,
		"OpenGL ES-CM 1.1":                       0,
		"OpenGL ES ":                             0,
		"OpenGL 4.6":                             0,
	}
	for version, want := range cases {
		if got := majorVersionOf(version); got != want {
			test.Errorf("%q reads as %d, want %d", version, got, want)
		}
	}
}

// Only the exact extension name lets an ES 2 context read 32-bit indices: not a longer name that
// starts with it, nor one that ends with it; and any spacing between names is read.
func TestOnlyTheExactExtensionNameCounts(test *testing.T) {
	cases := map[string]bool{
		"GL_OES_element_index_uint":                     true,
		"GL_EXT_a\tGL_OES_element_index_uint\nGL_EXT_b": true,
		"  GL_OES_element_index_uint  ":                 true,
		"GL_OES_element_index_uint_more GL_EXT_b":       false,
		"XGL_OES_element_index_uint GL_EXT_b":           false,
		"GL_OES_element_index_uint32":                   false,
		"":                                              false,
	}
	for extensions, want := range cases {
		if got := LimitsOfOpenGLES(2048, "OpenGL ES 2.0", extensions).ReadsLargeIndices; got != want {
			test.Errorf("extensions %q read large indices: %v, want %v", extensions, got, want)
		}
	}
}
