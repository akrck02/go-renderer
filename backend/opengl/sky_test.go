package opengl

import (
	"testing"

	"github.com/akrck02/go-renderer/graphics"
	"github.com/akrck02/go-renderer/scene"
	"github.com/go-gl/gl/v4.1-core/gl"
)

// triangleSky is a sky of its own with one constellation of three stars.
func triangleSky() *scene.Sky {
	sky := scene.DefaultSky()
	sky.Constellations = []scene.Constellation{{Name: "Triangle",
		Stars: []graphics.Vector{{0, 1, 0, 0}, {0.6, 0.8, 0, 0}, {0, 0.8, 0.6, 0}},
		Lines: [][2]int{{0, 1}, {1, 2}, {2, 0}}, Color: graphics.Vector{1, 1, 1, 1}}}
	return sky
}

// constellationWorld is a small scene under a triangleSky.
func constellationWorld() *scene.Scene {
	world, _ := twoTintedQuads()
	world.Environment.Sky = triangleSky()
	return world
}

// constellationsOf is the buffers a renderer uploaded for a sky's constellations, or nil.
func constellationsOf(renderer *SceneRenderer, sky *scene.Sky) *constellationBuffers {
	for _, buffers := range renderer.sky.constellations {
		if buffers.sky == sky {
			return buffers
		}
	}
	return nil
}

// Two scenes under different skies drawn into one frame (a preview of a console's two screens)
// keep their constellations uploaded from frame to frame: drawing one does not upload the other's
// again, which would allocate in every frame and leave the old buffers on the GPU.
func TestTwoScenesInOneFrameKeepTheirConstellationsUploaded(test *testing.T) {
	renderer := newTextureTestRenderer(test)
	_, lens := twoTintedQuads()
	top, bottom := constellationWorld(), constellationWorld()
	frame := func() {
		renderer.DrawIn(top, lens, Area{0, 0, texturedWidth, texturedHeight / 2}, 0)
		renderer.DrawIn(bottom, lens, Area{0, texturedHeight / 2, texturedWidth, texturedHeight / 2}, 0)
	}
	frame()
	first := constellationsOf(renderer, top.Environment.Sky)
	if allocations := testing.AllocsPerRun(5, frame); allocations != 0 {
		test.Errorf("a frame of two scenes allocated %v times, want 0", allocations)
	}
	if constellationsOf(renderer, top.Environment.Sky) != first || first == nil {
		test.Error("the top scene's constellations were uploaded again")
	}
}

// A sky replaced (a program trying skies) takes its constellations' buffers off the GPU: kept,
// every sky ever drawn would hold two buffers for as long as the renderer lives.
func TestTheConstellationsOfASkyReplacedAreDeletedFromTheGPU(test *testing.T) {
	renderer := newTextureTestRenderer(test)
	_, lens := twoTintedQuads()
	world := constellationWorld()
	renderer.Draw(world, lens, texturedWidth, texturedHeight, 0)
	old := constellationsOf(renderer, world.Environment.Sky)
	world.Environment.Sky = triangleSky()
	renderer.Draw(world, lens, texturedWidth, texturedHeight, 0)
	current := constellationsOf(renderer, world.Environment.Sky)
	if len(renderer.sky.constellations) != 1 || current == nil {
		test.Fatalf("the renderer keeps %d skies' constellations, want only the one drawn", len(renderer.sky.constellations))
	}
	// a deleted name may be given again to the new sky's buffers
	if gl.IsBuffer(old.vertexBuffer) && old.vertexBuffer != current.vertexBuffer {
		test.Error("the replaced sky's vertex buffer is still on the GPU")
	}
	if gl.IsVertexArray(old.vertexArray) && old.vertexArray != current.vertexArray {
		test.Error("the replaced sky's vertex array is still on the GPU")
	}
}
