package gles

import (
	"strings"
	"testing"
)

func TestShadersAreOpenGLESTwo(test *testing.T) {
	for name, source := range map[string]string{
		"quad vertex": quadVertexShader, "quad fragment": quadFragmentShader,
		"scene vertex": sceneVertexShader, "scene fragment": sceneFragmentShader,
		"backdrop vertex": backdropVertexShader, "backdrop fragment": backdropBlurShader,
		"light vertex": lightVertexShader, "light fragment": lightFragmentShader, "light multiply fragment": lightMultiplyShader,
		"light area vertex": lightAreaVertexShader,
	} {
		if !strings.HasPrefix(source, "#version 100\n") {
			test.Errorf("%s shader does not start with the GLSL ES 1.00 version line", name)
		}
		for _, newer := range []string{"layout(", " in ", " out ", "texture(", "inverse("} {
			if strings.Contains(source, newer) {
				test.Errorf("%s shader uses %q, which OpenGL ES 2 does not have", name, strings.TrimSpace(newer))
			}
		}
		if strings.Contains(name, "fragment") && !strings.Contains(source, "precision ") {
			test.Errorf("%s shader has no default precision, which OpenGL ES requires", name)
		}
		if strings.Contains(source, "\x00") {
			test.Errorf("%s shader holds a zero byte", name)
		}
	}
}

// Atlases are thousands of pixels wide; read in mediump, as phones give it, glyphs come out cut.
func TestAtlasesAreReadInHighPrecisionWhereThePhoneHasIt(test *testing.T) {
	highPrecision := "#ifdef GL_FRAGMENT_PRECISION_HIGH\nvarying highp vec2 atlasCoordinate;\nvarying highp vec2 pictureCoordinate;\n#else"
	if !strings.Contains(quadFragmentShader, highPrecision) {
		test.Fatal("the quad fragment shader does not read atlas and picture coordinates in highp where the phone has it")
	}
}

// GLSL ES 1.00 makes high precision optional in fragment shaders: a GPU without it (the Mali-400,
// the most common ES 2 only GPU) refuses a fragment shader that asks for it unguarded, and draws
// nothing. One that wants it must ask under GL_FRAGMENT_PRECISION_HIGH, and fall back to medium.
func TestNoFragmentShaderAsksForHighPrecisionUnguarded(test *testing.T) {
	fake, _, _ := newTexturedScene(test)
	for _, source := range fake.sourcesWith("gl_FragColor") {
		if strings.Contains(source, "precision highp float") && !strings.Contains(source, "GL_FRAGMENT_PRECISION_HIGH") {
			test.Fatalf("a fragment shader asks for high precision unguarded:\n%s", source[:min(len(source), 120)])
		}
	}
}
