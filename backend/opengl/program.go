package opengl

import (
	"strings"

	"github.com/akrck02/go-renderer/failure"
	"github.com/go-gl/gl/v4.1-core/gl"
)

// immediateVertexShader places the immediate-mode shapes with the projection, view and model
// matrices.
const immediateVertexShader = `
    #version 410
    layout(location = 0) in vec3 position;
    uniform mat4 projection;
    uniform mat4 view;
    uniform mat4 model;
    void main() {
        gl_Position = projection * view * model * vec4(position, 1.0);
    }
`

// immediateFragmentShader paints the immediate-mode shapes white.
const immediateFragmentShader = `
    #version 410
    out vec4 fragmentColour;
    uniform vec4 color;
    void main() {
        fragmentColour = vec4(1.0, 1.0, 1.0, 1.0);
    }
`

// newProgram compiles two shader sources and links them into a program.
func newProgram(vertexSource, fragmentSource string) (uint32, error) {
	vertexShader, err := compileShader(vertexSource, gl.VERTEX_SHADER)
	if err != nil {
		return 0, err
	}
	fragmentShader, err := compileShader(fragmentSource, gl.FRAGMENT_SHADER)
	if err != nil {
		gl.DeleteShader(vertexShader)
		return 0, err
	}
	program, err := linkProgram(vertexShader, fragmentShader)
	gl.DeleteShader(vertexShader)
	gl.DeleteShader(fragmentShader)
	return program, err
}

// compileShader compiles a shader of kind (gl.VERTEX_SHADER, gl.FRAGMENT_SHADER) from source.
func compileShader(source string, kind uint32) (uint32, error) {
	shader := gl.CreateShader(kind)
	setShaderSource(shader, source)
	gl.CompileShader(shader)
	if compiled, driverLog := shaderCompiled(shader); !compiled {
		gl.DeleteShader(shader)
		return 0, failure.Wrap(ShaderNotCompiled, driverLog, nil)
	}
	return shader, nil
}

// setShaderSource hands a shader its GLSL. gl.Strs copies the source without a terminating zero,
// so the length is given explicitly: with a nil length the driver reads on until the first zero
// byte in memory and compiles whatever follows the copy. Some sources still end in a zero, which
// GLSL must not see.
func setShaderSource(shader uint32, source string) {
	text := strings.TrimRight(source, "\x00")
	sources, free := gl.Strs(text)
	defer free()
	length := int32(len(text))
	gl.ShaderSource(shader, 1, sources, &length)
}

// shaderCompiled tells whether a shader compiled, and if not, the driver's log.
func shaderCompiled(shader uint32) (bool, string) {
	var status, length int32
	gl.GetShaderiv(shader, gl.COMPILE_STATUS, &status)
	if status == gl.TRUE {
		return true, ""
	}
	gl.GetShaderiv(shader, gl.INFO_LOG_LENGTH, &length)
	driverLog := make([]byte, length+1)
	gl.GetShaderInfoLog(shader, length, nil, &driverLog[0])
	return false, gl.GoStr(&driverLog[0])
}

// programLinked tells whether a program linked, and if not, the driver's log.
func programLinked(program uint32) (bool, string) {
	var status, length int32
	gl.GetProgramiv(program, gl.LINK_STATUS, &status)
	if status == gl.TRUE {
		return true, ""
	}
	gl.GetProgramiv(program, gl.INFO_LOG_LENGTH, &length)
	driverLog := make([]byte, length+1)
	gl.GetProgramInfoLog(program, length, nil, &driverLog[0])
	return false, gl.GoStr(&driverLog[0])
}

// linkProgram links a vertex and a fragment shader into a program.
func linkProgram(vertexShader, fragmentShader uint32) (uint32, error) {
	program := gl.CreateProgram()
	gl.AttachShader(program, vertexShader)
	gl.AttachShader(program, fragmentShader)
	gl.LinkProgram(program)
	if linked, driverLog := programLinked(program); !linked {
		gl.DeleteProgram(program)
		return 0, failure.Wrap(ProgramNotLinked, driverLog, nil)
	}
	return program, nil
}
