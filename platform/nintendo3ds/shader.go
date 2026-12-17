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

// drawTriangles describes one buffer of interleaved float attributes (sizes, one per input
// register v0, v1, …) and draws it as triangles.
static void drawTriangles(void* vertices, int stride, const u8* sizes, int attributes, int count) {
	C3D_AttrInfo* attributeInfo = C3D_GetAttrInfo();
	AttrInfo_Init(attributeInfo);
	u64 permutation = 0;
	for (int index = 0; index < attributes; index++) {
		AttrInfo_AddLoader(attributeInfo, index, GPU_FLOAT, sizes[index]);
		permutation |= (u64)index << (index * 4);
	}
	C3D_BufInfo* bufferInfo = C3D_GetBufInfo();
	BufInfo_Init(bufferInfo);
	BufInfo_Add(bufferInfo, vertices, stride, attributes, permutation);
	C3D_DrawArrays(GPU_TRIANGLES, 0, count);
}
*/
import "C"

import (
	"slices"
	"unsafe"

	"github.com/akrck02/go-renderer/graphics"
)

// Shader is a vertex shader for the PICA200, assembled by devkitPro's picasso (a .shbin file).
type Shader struct {
	program *C.shaderProgram_s
	parsed  *C.DVLB_s
	copy    unsafe.Pointer
	freed   bool // Free ran: a second does nothing, as the memory may belong to something else since
}

// LoadShader reads a .shbin binary. The bytes are copied, so the slice can be dropped.
func LoadShader(binary []byte) (*Shader, error) {
	if err := checkShaderBinary(binary); err != nil {
		return nil, err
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

// Free releases the shader. Call it between frames, once a BeginFrame after the last frame that
// drew with it has waited for the GPU, or when the program ends: the GPU runs a frame's draws only
// after EndFrame. A second Free does nothing, as the memory may belong to something else since; a
// shader used after Free is not refused, and its draws read memory that is gone.
func (shader *Shader) Free() {
	if !shader.freed {
		shader.freed = true
		C.freeShader(shader.program, shader.parsed, shader.copy)
	}
}

// SetMatrix sets a 4×4 matrix uniform of the vertex shader in use.
func SetMatrix(location int, matrix graphics.Matrix) {
	if location < 0 {
		return
	}
	laidOut := GPUMatrix(matrix)
	C.setMatrix(C.int(location), (*C.float)(unsafe.Pointer(&laidOut[0])))
}

// VertexBuffer is a list of vertices in the linear memory the GPU reads, outside the Go heap,
// so the garbage collector never scans it.
type VertexBuffer struct {
	data     unsafe.Pointer
	sizes    []uint8 // floats of each attribute, in input register order
	stride   int     // bytes per vertex
	vertices int
	freed    bool // Free ran: a second does nothing
}

// NewVertexBuffer copies interleaved float attributes to linear memory. sizes gives how many
// floats each attribute has, for instance {3, 4} for a position and a colour.
func NewVertexBuffer(values []float32, sizes []uint8) (*VertexBuffer, error) {
	floats, err := floatsPerVertex(values, sizes)
	if err != nil {
		return nil, err
	}
	bytes := len(values) * 4
	data := copyToLinearMemory(unsafe.Pointer(&values[0]), bytes)
	if data == nil {
		return nil, OutOfLinearMemory
	}
	return &VertexBuffer{data: data, sizes: slices.Clone(sizes), stride: floats * 4, vertices: len(values) / floats}, nil
}

// DrawTriangles draws the buffer's vertices, three by three, through the shader in use.
func (buffer *VertexBuffer) DrawTriangles() {
	C.drawTriangles(buffer.data, C.int(buffer.stride), (*C.u8)(unsafe.Pointer(&buffer.sizes[0])), C.int(len(buffer.sizes)), C.int(buffer.vertices))
}

// Free releases the buffer's linear memory. Call it between frames, once a BeginFrame after the
// last frame that drew it has waited for the GPU, or when the program ends, as Shader.Free. A
// second Free does nothing; a buffer drawn after Free is not refused, and the GPU reads memory that
// is gone.
func (buffer *VertexBuffer) Free() {
	if !buffer.freed {
		buffer.freed = true
		C.linearFree(buffer.data)
	}
}
