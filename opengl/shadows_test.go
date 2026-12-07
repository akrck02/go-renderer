package opengl

import (
	"testing"

	"github.com/akrck02/go-renderer/graphics"
	"github.com/akrck02/go-renderer/opengl/overlay"
	"github.com/akrck02/go-renderer/scene"
	"github.com/go-gl/gl/v4.1-core/gl"
)

// liftedCard is a lit opaque card six units over the floor's middle, pulled towards the camera by
// bias.
func liftedCard(bias float32) *scene.Node {
	card := &scene.Mesh{Positions: []float32{-2, 6, -2, -2, 6, 2, 2, 6, 2, 2, 6, -2},
		Normals: []float32{0, 1, 0, 0, 1, 0, 0, 1, 0, 0, 1, 0}, Indices: []uint32{0, 1, 2, 0, 2, 3},
		Material: &scene.Material{BaseColor: graphics.Vector{0.5, 0.5, 0.5, 1}, DoubleSided: true, DepthBias: bias}}
	return &scene.Node{Name: "card", Mesh: card}
}

// A depth bias pulls a surface towards the camera so that it wins its depth test: where it is
// seen, and so where its shadow falls, stay as they are. The shadow pass draws casters with the
// scene's vertex shader, which applies the bias towards cameraPosition, but the depth-only
// programs are never given the camera's position: there it is (0, 0, 0), the world's origin, and
// a biased caster is pulled towards it, so its shadow shrinks and slides off where it belongs.
func TestADepthBiasLeavesACastersShadowWhereItFalls(test *testing.T) {
	openTestContext(test, lightTestSide, lightTestSide)
	renderer, err := NewSceneRenderer(overlay.Fonts{})
	if err != nil {
		test.Fatal(err)
	}
	renderer.Shadows.Enabled = true
	world, lens := nightGround()
	world.Environment.SunDirection = graphics.Vector{-0.5, 1, 0, 0}
	world.Environment.Ambient = 0.3
	const shadowX, shadowY = 52, 32 // beside the card on screen, where its shadow falls
	shadowAt := func(bias float32) [4]byte {
		world.Nodes = append(world.Nodes[:1], liftedCard(bias))
		renderer.Draw(world, lens, lightTestSide, lightTestSide, 0)
		return floorPixel(shadowX, shadowY)
	}
	renderer.Draw(world, lens, lightTestSide, lightTestSide, 0)
	lit := floorPixel(shadowX, shadowY)
	unbiased := shadowAt(0)
	if unbiased == lit {
		test.Fatalf("the card casts no shadow at (%d, %d): %v", shadowX, shadowY, lit)
	}
	const bias = 0.3 // large, so a pull towards the wrong point moves the shadow many pixels
	if biased := shadowAt(bias); biased != unbiased {
		test.Errorf("with a bias of %v the floor shows %v where the card's shadow was %v (lit: %v)", bias, biased, unbiased, lit)
	}
}

// A shadow map made again at another resolution (a quality setting changed) deletes the one it
// replaces: its depth texture, its framebuffer and its two programs. At the default 4096 texels
// a side, each depth texture left behind holds 64 MiB of video memory.
func TestAShadowMapMadeAgainDeletesTheOneItReplaces(test *testing.T) {
	renderer := newTextureTestRenderer(test)
	renderer.Shadows.Enabled = true
	world, lens := twoTintedQuads()
	renderer.Draw(world, lens, texturedWidth, texturedHeight, 0)
	old := renderer.shadow
	for _, resolution := range []int32{1024, 2048, 512} {
		renderer.Shadows.Resolution = resolution
		renderer.Draw(world, lens, texturedWidth, texturedHeight, 0)
	}
	if renderer.shadow == old {
		test.Fatal("the shadow map was not made again")
	}
	if gl.IsTexture(old.depthTexture) || gl.IsFramebuffer(old.framebuffer) || gl.IsProgram(old.programs.plain.handle) || gl.IsProgram(old.programs.masked.handle) {
		test.Errorf("the replaced shadow map is still on the GPU: texture %v, framebuffer %v, programs %v and %v",
			gl.IsTexture(old.depthTexture), gl.IsFramebuffer(old.framebuffer), gl.IsProgram(old.programs.plain.handle), gl.IsProgram(old.programs.masked.handle))
	}
}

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
