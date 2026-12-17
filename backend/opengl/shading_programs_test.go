package opengl

import (
	"testing"

	"github.com/akrck02/go-renderer/backend/gles"
	"github.com/akrck02/go-renderer/failure"
	"github.com/akrck02/go-renderer/graphics"
	"github.com/akrck02/go-renderer/internal/handles"
	"github.com/akrck02/go-renderer/overlay"
	"github.com/akrck02/go-renderer/scene"
)

// lavaSource is a made-up surface that is not water: it glows with its first parameter where its
// data texture is hot and shows its second, the crust, where it is cold, rippled across the
// floor, and is not lit by the sun. It reads only the prelude's documented inputs.
const lavaSource = `
vec4 surfaceShading(vec4 color, vec3 towardsCamera) {
    float heat = texture(shadingDataFirst, (worldPosition.xz + 10.0) / 20.0).r;
    heat *= 0.75 + 0.25 * cos(worldPosition.x * 0.8) * cos(worldPosition.z * 0.8);
    return vec4(mix(shadingParameters[1].rgb, shadingParameters[0].rgb, heat), 1.0);
}
`

// lavaSourceES is the same lava in GLSL ES 1.00, for gles.
const lavaSourceES = `
vec4 surfaceShading(vec4 color, vec3 towardsCamera) {
    float heat = texture2D(shadingDataFirst, (worldPosition.xz + 10.0) / 20.0).r;
    heat *= 0.75 + 0.25 * cos(worldPosition.x * 0.8) * cos(worldPosition.z * 0.8);
    return vec4(mix(shadingParameters[1].rgb, shadingParameters[0].rgb, heat), 1.0);
}
`

// lavaShading is the made-up lava: a hot glow over a dark crust, hot everywhere its grid says.
func lavaShading() *scene.Shading {
	heat := &scene.DataTexture{Columns: 2, Rows: 2, Channels: 1, Values: []float32{1, 1, 1, 1}}
	shading := &scene.Shading{Name: "lava", Sources: scene.ShadingSources{OpenGL: lavaSource, OpenGLES: lavaSourceES}}
	shading.Parameters[0] = graphics.Vector{1, 0.25, 0, 1}       // the glow
	shading.Parameters[1] = graphics.Vector{0.05, 0.02, 0.02, 1} // the crust
	shading.DataTextures[0] = heat
	return shading
}

// A material that carries its own shading is drawn by a program built from its source, which
// reads its parameters and its data texture, and drawing it again costs no allocation: the
// program is kept in the shading, as a mesh keeps its buffers.
func TestAMadeUpLavaShadingDrawsThroughItsOwnProgramAndAllocatesNothingPerFrame(test *testing.T) {
	openTestContext(test, lightTestSide, lightTestSide)
	renderer := newTestSceneRenderer(test)
	test.Cleanup(renderer.Release)
	world, camera := nightGround()
	lava := lavaShading()
	world.Nodes[0].Mesh.Material.Shading = lava
	draw := func() { renderer.Draw(world, camera, lightTestSide, lightTestSide, 0) }
	draw()
	built := handles.Kept[SceneRenderer, *shadingProgram](&lava.GPU)
	if built == nil || len(*built) != 1 || (*built)[0].Handle.program == nil {
		test.Fatalf("the lava has no program of its own: %v", renderer.ShadingError(lava))
	}
	glow := [3]uint8{255, 136, 0} // the first parameter, after gamma
	checkPixel(test, "the lava's glow", lightTestSide/2, lightTestSide/2, lightTestSide, glow, 10)
	checkReferencePicture(test, "lava-shading", lightTestSide, lightTestSide)
	if allocations := testing.AllocsPerRun(5, draw); allocations != 0 {
		test.Errorf("a frame with the lava allocated %v times", allocations)
	}
}

// A shading whose source does not compile is drawn by the core's shading, and the renderer keeps
// the driver's complaint for the program to read, instead of trying again every frame.
func TestAShadingThatDoesNotCompileIsDrawnByTheCoreAndItsErrorKept(test *testing.T) {
	openTestContext(test, lightTestSide, lightTestSide)
	renderer := newTestSceneRenderer(test)
	test.Cleanup(renderer.Release)
	world, camera := nightGround()
	broken := &scene.Shading{Name: "broken", Sources: scene.ShadingSources{OpenGL: "this is not GLSL"}}
	world.Nodes[0].Mesh.Material.Shading = broken
	renderer.Draw(world, camera, lightTestSide, lightTestSide, 0)
	if err := renderer.ShadingError(broken); !failure.Is(err, ShaderNotCompiled) {
		test.Errorf("the broken shading left %v, want %s", err, ShaderNotCompiled.Name())
	}
	if allocations := testing.AllocsPerRun(5, func() { renderer.Draw(world, camera, lightTestSide, lightTestSide, 0) }); allocations != 0 {
		test.Errorf("a frame with the broken shading allocated %v times: it is built again", allocations)
	}
}

// The lava's GLSL ES source compiles with gles's prelude on a real driver, reads its parameters
// and its data texture of half floats, and draws its glow, as on a phone or in a browser.
func TestTheLavaShadingDrawsItsGlowThroughGLES(test *testing.T) {
	openTestContext(test, lightTestSide, lightTestSide)
	renderer, err := gles.NewSceneRenderer(newDesktopFunctions(), overlay.Fonts{})
	if err != nil {
		test.Fatal(err)
	}
	test.Cleanup(renderer.Release)
	world, camera := nightGround()
	lava := lavaShading()
	world.Nodes[0].Mesh.Material.Shading = lava
	renderer.Draw(world, camera, lightTestSide, lightTestSide)
	if err := renderer.ShadingError(lava); err != nil {
		test.Fatal(err)
	}
	checkPixel(test, "the lava's glow", lightTestSide/2, lightTestSide/2, lightTestSide, [3]uint8{255, 136, 0}, 10)
}
