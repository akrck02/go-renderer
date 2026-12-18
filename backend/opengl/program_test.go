package opengl

import (
	"errors"
	"testing"

	"github.com/akrck02/go-renderer/failure"
	"github.com/go-gl/gl/v4.1-core/gl"
)

// A shader that does not compile, or a pair that does not link, is told with the driver's log in
// the error's details, so the program's author sees which line the driver refused. A source that
// ends in a zero, as the gles ones do, compiles as if it did not.
func TestAShaderTheDriverRefusesCarriesItsLog(test *testing.T) {
	openTestContext(test, 1, 1)
	if _, err := compileShader("#version 410\nvoid main() { undeclared = 1.0; }", gl.FRAGMENT_SHADER); !errors.Is(err, ShaderNotCompiled) || detailsOf(err) == "" {
		test.Errorf("a broken shader gives %v, want ShaderNotCompiled with the driver's log", err)
	}
	shader, err := compileShader(immediateFragmentShader+"\x00", gl.FRAGMENT_SHADER)
	if err != nil {
		test.Fatalf("a source ending in a zero does not compile: %v", err)
	}
	gl.DeleteShader(shader)
	vertex, _ := compileShader("#version 410\nout float unmatched; void main() { unmatched = 1.0; gl_Position = vec4(0.0); }", gl.VERTEX_SHADER)
	fragment, _ := compileShader("#version 410\nin vec2 unmatched; out vec4 colour; void main() { colour = vec4(unmatched, 0.0, 1.0); }", gl.FRAGMENT_SHADER)
	if _, err := linkProgram(vertex, fragment); !errors.Is(err, ProgramNotLinked) || detailsOf(err) == "" {
		test.Errorf("two shaders that do not match give %v, want ProgramNotLinked with the driver's log", err)
	}
}

// detailsOf is the details of a failure.Error, or nothing.
func detailsOf(err error) string {
	var failed *failure.Error
	if !errors.As(err, &failed) {
		return ""
	}
	return failed.Details
}
