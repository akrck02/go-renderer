//go:build nintendo3ds

package nintendo3ds

/*
#include <3ds.h>
#include <string.h>

static void* copyToLinearMemory(const void* data, u32 size) {
	void* linear = linearAlloc(size);
	if (linear == NULL) return NULL;
	memcpy(linear, data, size);
	GSPGPU_FlushDataCache(linear, size);
	return linear;
}

static void* newLinearMemory(u32 size) {
	return linearAlloc(size);
}

static void flush(void* data, u32 size) {
	GSPGPU_FlushDataCache(data, size);
}

static void readMemory(u32* linearFree, u32* videoFree, s64* applicationFree, s64* applicationSize) {
	*linearFree = linearSpaceFree();
	*videoFree = vramSpaceFree();
	*applicationFree = osGetMemRegionFree(MEMREGION_APPLICATION);
	*applicationSize = osGetMemRegionSize(MEMREGION_APPLICATION);
}
*/
import "C"

import "unsafe"

// Memory is how much of the console's memory is free, in bytes: the linear memory the GPU reads
// (vertex buffers, textures), the video memory (screens, depth buffers) and the application's
// region, which holds the Go heap.
type Memory struct {
	LinearFree, VideoFree            uint64
	ApplicationFree, ApplicationSize uint64
}

// ReadMemory reads how much memory is free now. It is cheap: a few calls into the system.
func ReadMemory() Memory {
	var linearFree, videoFree C.u32
	var applicationFree, applicationSize C.s64
	C.readMemory(&linearFree, &videoFree, &applicationFree, &applicationSize)
	return Memory{LinearFree: uint64(linearFree), VideoFree: uint64(videoFree),
		ApplicationFree: uint64(applicationFree), ApplicationSize: uint64(applicationSize)}
}

// copyToLinearMemory copies size bytes to new linear memory, which the GPU reads; nil when it is
// full.
func copyToLinearMemory(data unsafe.Pointer, size int) unsafe.Pointer {
	return C.copyToLinearMemory(data, C.u32(size))
}

func freeLinearMemory(data unsafe.Pointer) {
	if data != nil {
		C.linearFree(data)
	}
}

// linearBuffer is linear memory the GPU reads vertices from, kept and grown from frame to frame.
type linearBuffer struct {
	data     unsafe.Pointer
	capacity int // in bytes
}

// firstVertexBuffer is the room a list's corners start with, a few thousand rectangles.
const firstVertexBuffer = 64 << 10

// flushLinear makes what the processor wrote into linear memory visible to the GPU.
func flushLinear(data unsafe.Pointer, size int) { C.flush(data, C.u32(size)) }

// growLinear makes sure a buffer of linear memory holds size bytes, with room to grow; false when
// there is no memory.
func growLinear(buffer *linearBuffer, size int) bool {
	if buffer.capacity >= size {
		return true
	}
	freeLinearMemory(buffer.data)
	buffer.capacity = max(2*size, firstVertexBuffer) // room to grow before the next allocation
	buffer.data = C.newLinearMemory(C.u32(buffer.capacity))
	if buffer.data == nil {
		buffer.capacity = 0
		return false
	}
	return true
}
