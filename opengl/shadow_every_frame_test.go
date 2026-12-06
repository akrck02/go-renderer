package opengl

import (
	"testing"

	"github.com/go-gl/gl/v4.1-core/gl"
)

// Hunter q, round 98: a shadow resolution changed in every frame (a quality slider dragged, a
// setting that follows the frame rate), since 1fe83ee deletes the shadow map a new one replaces.

// tooLargeShadowResolution is more texels a side than any driver gives a texture: making a shadow
// map this large fails, and the renderer goes on without shadows.
const tooLargeShadowResolution = 1 << 17

// namesScanned is how many names of each kind liveObjectsByKind asks the driver about: far more
// than a test's context makes.
const namesScanned = 2000

// liveObjectsByKind counts the textures, framebuffers and programs the driver holds.
func liveObjectsByKind() [3]int {
	var live [3]int
	for name := uint32(1); name <= namesScanned; name++ {
		for kind, alive := range [3]bool{gl.IsTexture(name), gl.IsFramebuffer(name), gl.IsProgram(name)} {
			if alive {
				live[kind]++
			}
		}
	}
	return live
}

// A shadow map made again in every frame, at sizes that come and go and one the driver refuses,
// leaves on the GPU only the map in use: the depth textures, framebuffers and programs of the
// maps before it, and of the ones that failed, are deleted, and the frames after a failure keep
// the map they had.
func TestAShadowResolutionChangedEveryFrameKeepsOnlyTheMapInUse(test *testing.T) {
	renderer := newTextureTestRenderer(test)
	renderer.Shadows.Enabled = true
	world, lens := twoTintedQuads()
	renderer.Shadows.Resolution = 512
	renderer.Draw(world, lens, texturedWidth, texturedHeight, 0)
	before := liveObjectsByKind()
	previous := renderer.shadow.resolution
	for frame, resolution := range []int32{1024, 256, tooLargeShadowResolution, 2048, 256, 1024, tooLargeShadowResolution, 512} {
		renderer.Shadows.Resolution = resolution
		renderer.Draw(world, lens, texturedWidth, texturedHeight, float64(frame))
		wanted := resolution
		if resolution == tooLargeShadowResolution {
			wanted = previous
		}
		if renderer.shadow.resolution != wanted {
			test.Fatalf("frame %d asked for %d texels a side and has a map of %d, want %d", frame, resolution, renderer.shadow.resolution, wanted)
		}
		previous = renderer.shadow.resolution
	}
	if after := liveObjectsByKind(); after != before {
		test.Errorf("textures, framebuffers and programs alive: %v after the changes, %v with the first map", after, before)
	}
}
