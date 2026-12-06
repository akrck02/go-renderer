//go:build nintendo3ds

package nintendo3ds

/*
#include <3ds.h>
#include <citro3d.h>
#include <malloc.h>
#include <stdlib.h>
#include <string.h>

// loadShader keeps the shader binary and the program in C memory: citro3d holds pointers to
// both while they are in use, which Go memory must not be lent for.
static shaderProgram_s* loadShader(const void* binary, u32 size, DVLB_s** parsed, void** copy) {
	*copy = memalign(4, size);
	if (*copy == NULL) return NULL;
	memcpy(*copy, binary, size);
	*parsed = DVLB_ParseFile((u32*)*copy, size);
	if (*parsed == NULL) return NULL;
	shaderProgram_s* program = malloc(sizeof(shaderProgram_s));
	if (program == NULL) return NULL;
	shaderProgramInit(program);
	shaderProgramSetVsh(program, &(*parsed)->DVLE[0]);
	return program;
}

static void freeShader(shaderProgram_s* program, DVLB_s* parsed, void* copy) {
	shaderProgramFree(program);
	free(program);
	DVLB_Free(parsed);
	free(copy);
}

static int uniformLocation(shaderProgram_s* program, const char* name) {
	return shaderInstanceGetUniformLocation(program->vertexShader, name);
}

// setMatrix takes the 16 floats already laid out the PICA200's way (nintendo3ds.GPUMatrix).
static void setMatrix(int location, const float* values) {
	C3D_Mtx matrix;
	memcpy(matrix.m, values, sizeof matrix.m);
	C3D_FVUnifMtx4x4(GPU_VERTEX_SHADER, location, &matrix);
}
*/
import "C"

import (
	"unsafe"

	"github.com/akrck02/go-renderer/failure"
	"github.com/akrck02/go-renderer/graphics"
)

// Shader is a vertex shader for the PICA200, assembled by devkitPro's picasso (a .shbin file).
type Shader struct {
	program *C.shaderProgram_s
	parsed  *C.DVLB_s
	copy    unsafe.Pointer
}

// LoadShader reads a .shbin binary. The bytes are copied, so the slice can be dropped.
func LoadShader(binary []byte) (*Shader, error) {
	if len(binary) == 0 {
		return nil, failure.Wrap(InvalidShader, "empty", nil)
	}
	shader := &Shader{}
	shader.program = C.loadShader(unsafe.Pointer(&binary[0]), C.u32(len(binary)), &shader.parsed, &shader.copy)
	if shader.program == nil {
		return nil, InvalidShader
	}
	return shader, nil
}

// Use makes the shader the one later draws go through.
func (shader *Shader) Use() {
	C.C3D_BindProgram(shader.program)
}

// Uniform answers where the shader reads a uniform, or -1 if it has none of that name.
func (shader *Shader) Uniform(name string) int {
	cName := C.CString(name)
	defer C.free(unsafe.Pointer(cName))
	return int(C.uniformLocation(shader.program, cName))
}

// Free releases the shader.
func (shader *Shader) Free() {
	C.freeShader(shader.program, shader.parsed, shader.copy)
}

// SetMatrix sets a 4×4 matrix uniform of the vertex shader in use.
func SetMatrix(location int, matrix graphics.Matrix) {
	if location < 0 {
		return
	}
	laidOut := GPUMatrix(matrix)
	C.setMatrix(C.int(location), (*C.float)(unsafe.Pointer(&laidOut[0])))
}
