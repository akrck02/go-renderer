package opengl

import (
	"github.com/akrck02/go-renderer/graphics"
	"github.com/akrck02/go-renderer/internal/sceneplan"
	"github.com/go-gl/gl/v4.1-core/gl"
)

// shaderProgram is a linked program with its uniform locations cached by name.
type shaderProgram struct {
	handle    uint32
	locations map[string]int32
	// staging holds a matrix or a vector on its way to OpenGL: a pointer to a value on the stack
	// would move the value to the heap at every call, as cgo's arguments must.
	staging [16]float32
	// preparedFrame is the scene renderer's frame this program was last given what the frame's
	// programs share (SceneRenderer.useProgram); 0 for none yet.
	preparedFrame uint64
}

func newShaderProgram(vertexSource, fragmentSource string) (*shaderProgram, error) {
	handle, err := newProgram(vertexSource, fragmentSource)
	if err != nil {
		return nil, err
	}
	return &shaderProgram{handle: handle, locations: map[string]int32{}}, nil
}

func (program *shaderProgram) location(name string) int32 {
	if location, cached := program.locations[name]; cached {
		return location
	}
	location := gl.GetUniformLocation(program.handle, gl.Str(name+"\x00"))
	program.locations[name] = location
	return location
}

func (program *shaderProgram) setVector3(name string, value graphics.Vector) {
	gl.Uniform3f(program.location(name), value[0], value[1], value[2])
}

func (program *shaderProgram) setVector4(name string, value graphics.Vector) {
	copy(program.staging[:], value[:])
	gl.Uniform4fv(program.location(name), 1, &program.staging[0])
}

func (program *shaderProgram) setMatrix(name string, value graphics.Matrix) {
	copy(program.staging[:], value[:])
	gl.UniformMatrix4fv(program.location(name), 1, false, &program.staging[0])
}

// setModel places a draw: its model matrix, the matrix that turns its normals and its handedness,
// worked out here rather than in every vertex (a model with no inverse, flattened along an axis,
// has no determinant to read them from).
func (program *shaderProgram) setModel(model graphics.Matrix) {
	program.setMatrix("model", model)
	normals := sceneplan.NormalMatrix(model)
	copy(program.staging[:], normals[:])
	gl.UniformMatrix3fv(program.location("normalMatrix"), 1, false, &program.staging[0])
	program.setFloat("modelHandedness", sceneplan.Handedness(model))
}

func (program *shaderProgram) setFloat(name string, value float32) {
	gl.Uniform1f(program.location(name), value)
}

func (program *shaderProgram) setInteger(name string, value int32) {
	gl.Uniform1i(program.location(name), value)
}

// boolToInteger is 1 for true and 0 for false: a shader's switch, for an int uniform.
func boolToInteger(value bool) int32 {
	if value {
		return 1
	}
	return 0
}
