package nintendo3ds

import "unsafe"

// What the renderers hold in the GPU's memory, and how they let go of it. A mesh is baked once for
// each way it is drawn (bake.go): each node's turn, material and light, and, under lamps, each
// place it stands. These are the bakes kept for a mesh, and how many; and, at Release, the
// letting go of everything a renderer holds, once.

// meshOnGPU is a mesh in linear memory, in pieces of 16-bit indices.
type meshOnGPU struct {
	pieces []pieceOnGPU
}

type pieceOnGPU struct {
	vertices, indices unsafe.Pointer
	count             int
}

// bakedVariant is one bake of a mesh, and the frame it was last drawn in.
type bakedVariant struct {
	key      bakeKey
	onGPU    *meshOnGPU
	lastUsed int
}

// maximumBakedVariants is how many ways of turning one mesh are kept baked. A mesh drawn by a
// few nodes turned differently (the same tree, rotated) keeps one for each; a node that turns all
// the time without being marked Moving would otherwise leave a new one behind every frame, and
// fill linear memory. Past this, the least recently drawn one is baked again for the new turn.
const maximumBakedVariants = 4

// maximumLampPlacements is how many places one mesh is kept baked in under lamps: there, every
// node that shares the mesh is lit differently, so a street of twenty crates keeps twenty bakes,
// baked once while nothing moves, instead of baking again and again in turns of four.
const maximumLampPlacements = 64

// placeFor is where a new bake of a mesh goes among its bakes: -1 to add it, else the index of
// the one it replaces, the least recently drawn of its own sort (under lamps or not) once that
// sort has as many as it keeps.
func placeFor(variants []bakedVariant, underLamps bool) int {
	count, oldest := 0, -1
	for index := range variants {
		variant := &variants[index]
		if (variant.key.lamps.count > 0) != underLamps {
			continue
		}
		count++
		if oldest < 0 || variant.lastUsed < variants[oldest].lastUsed {
			oldest = index
		}
	}
	limit := maximumBakedVariants
	if underLamps {
		limit = maximumLampPlacements
	}
	if count < limit {
		return -1
	}
	return oldest
}

// releaseOnce guards a renderer's Release, and a Shader's or a VertexBuffer's Free: the first lets
// go of what was made, and a second does nothing, as its memory may belong to something else since.
type releaseOnce struct {
	released bool
}

// first tells whether this is the first Release, and counts it.
func (once *releaseOnce) first() bool {
	if once.released {
		return false
	}
	once.released = true
	return true
}

// letGoOfAll frees each thing a map holds and empties the map.
func letGoOfAll[Key comparable, Held any](held map[Key]Held, free func(Held)) {
	for key, kept := range held {
		free(kept)
		delete(held, key)
	}
}

// releasing is a released renderer whose GPU memory is let go of at the next BeginFrame, in two
// steps: what citro3d deletes only outside a frame (a render target, which waits for the GPU to
// finish), then, once C3D_FrameBegin has waited for the frames before to finish, everything the
// GPU may still have been reading (textures, shaders, linear memory). Freed sooner, inside the
// frame that draws with it or just after EndFrame, the GPU would read memory that is gone, and
// citro3d stops the console on a render target deleted inside a frame.
type releasing interface {
	releaseOutsideFrame()
	releaseAfterTheGPU()
}

// retiring is GPU memory a renderer stopped using in the middle of a frame (a texture outgrown, a
// mesh baked again): a draw earlier in the same frame may still read it, as the GPU runs the
// frame's draws only after EndFrame, so it is freed after the next BeginFrame has waited.
type retiring interface {
	free()
}

// releaseQueue holds the renderers released and the memory retired since the last BeginFrame.
// Only the main thread uses it, as it draws.
type releaseQueue struct {
	renderers []releasing
	retired   []retiring
}

// released is the program's release queue: there is one GPU, and one frame at a time.
var released releaseQueue

// add puts a released renderer in the queue.
func (queue *releaseQueue) add(renderer releasing) {
	queue.renderers = append(queue.renderers, renderer)
}

// retire puts memory no longer used in the queue. The list grows to the most retired between two
// frames' begins, then is reused.
func (queue *releaseQueue) retire(memory retiring) {
	queue.retired = append(queue.retired, memory)
}

// beginFrame lets go of what the queue holds around begin, which starts a frame and waits for the
// GPU to finish the frames before, and empties the queue.
func (queue *releaseQueue) beginFrame(begin func()) {
	for _, renderer := range queue.renderers {
		renderer.releaseOutsideFrame()
	}
	begin()
	for _, renderer := range queue.renderers {
		renderer.releaseAfterTheGPU()
	}
	for _, memory := range queue.retired {
		memory.free()
	}
	clear(queue.renderers)
	clear(queue.retired)
	queue.renderers, queue.retired = queue.renderers[:0], queue.retired[:0]
}
