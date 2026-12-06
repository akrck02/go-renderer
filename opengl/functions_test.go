package opengl

import (
	"strings"
	"testing"

	"github.com/go-gl/gl/v4.1-core/gl"

	"github.com/akrck02/go-renderer/gles"
)

// The overlay's shaders are written once, in GLSL ES 1.00; a core profile compiles only what
// desktopShaderSource makes of them, so the words OpenGL ES has and GLSL 4.10 has not must go.
func TestAnOpenGLESShaderIsRewrittenForTheCoreProfile(test *testing.T) {
	const vertex = "#version 100\nattribute vec2 corner;\nvarying vec2 coordinate;\nvoid main() {}\n"
	const fragment = "#version 100\nprecision mediump float;\nvarying vec2 coordinate;\nuniform sampler2D light;\n" +
		"void main() { gl_FragColor = texture2D(light, coordinate); }\n"
	for _, shader := range []struct {
		stage            gles.Enum
		source           string
		wanted, unwanted []string
	}{
		{gles.VertexShader, vertex, []string{"#version 410 core\n", "in vec2 corner;", "out vec2 coordinate;"}, []string{"attribute", "varying"}},
		{gles.FragmentShader, fragment, []string{"#version 410 core\nout vec4 fragmentColor;", "in vec2 coordinate;", "fragmentColor = texture(light, coordinate);"},
			[]string{"#version 100", "varying", "texture2D", "gl_FragColor"}},
	} {
		translated := desktopShaderSource(shader.source, shader.stage)
		for _, word := range shader.wanted {
			if !strings.Contains(translated, word) {
				test.Errorf("stage %#x: %q is missing from\n%s", shader.stage, word, translated)
			}
		}
		for _, word := range shader.unwanted {
			if strings.Contains(translated, word) {
				test.Errorf("stage %#x: %q is left in\n%s", shader.stage, word, translated)
			}
		}
	}
}

// OpenGL 4.1 promises textures of at least 16,384 pixels a side and always reads 32-bit
// indices: the desktop's answer is the driver's, and never fits anything away.
func TestTheDesktopSaysWhatItsDeviceTakes(test *testing.T) {
	openTestContext(test, 64, 64)
	limits := newDesktopFunctions().Limits()
	var largestSide int32
	gl.GetIntegerv(gl.MAX_TEXTURE_SIZE, &largestSide)
	if limits.LargestTextureSide != int(largestSide) || limits.LargestTextureSide < 16384 || !limits.ReadsLargeIndices {
		test.Fatalf("the desktop says %+v; the driver's side is %d, and 4.1 promises 16384 and 32-bit indices", limits, largestSide)
	}
}
