//go:build nintendo3ds

package nintendo3ds

/*
#include <3ds.h>
#include <citro3d.h>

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

import "unsafe"

// VertexBuffer is a list of vertices in the linear memory the GPU reads, outside the Go heap,
// so the garbage collector never scans it.
type VertexBuffer struct {
	data     unsafe.Pointer
	sizes    []uint8 // floats of each attribute, in input register order
	stride   int     // bytes per vertex
	vertices int
}

// NewVertexBuffer copies interleaved float attributes to linear memory. sizes gives how many
// floats each attribute has, for instance {3, 4} for a position and a colour.
func NewVertexBuffer(values []float32, sizes []uint8) (*VertexBuffer, error) {
	floatsPerVertex := 0
	for _, size := range sizes {
		floatsPerVertex += int(size)
	}
	if floatsPerVertex == 0 || len(values) == 0 || len(values)%floatsPerVertex != 0 {
		return nil, InvalidVertices
	}
	bytes := len(values) * 4
	data := copyToLinearMemory(unsafe.Pointer(&values[0]), bytes)
	if data == nil {
		return nil, OutOfLinearMemory
	}
	return &VertexBuffer{data: data, sizes: append([]uint8(nil), sizes...), stride: floatsPerVertex * 4, vertices: len(values) / floatsPerVertex}, nil
}

// DrawTriangles draws the buffer's vertices, three by three, through the shader in use.
func (buffer *VertexBuffer) DrawTriangles() {
	C.drawTriangles(buffer.data, C.int(buffer.stride), (*C.u8)(unsafe.Pointer(&buffer.sizes[0])), C.int(len(buffer.sizes)), C.int(buffer.vertices))
}

// Free releases the buffer's linear memory.
func (buffer *VertexBuffer) Free() {
	C.linearFree(buffer.data)
}
