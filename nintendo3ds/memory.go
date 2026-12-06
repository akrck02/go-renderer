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
