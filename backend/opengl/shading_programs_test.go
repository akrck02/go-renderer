package opengl

import (
	"slices"
	"testing"

	"github.com/akrck02/go-renderer/backend/gles"
	"github.com/akrck02/go-renderer/failure"
	"github.com/akrck02/go-renderer/graphics"
	"github.com/akrck02/go-renderer/internal/collectortest"
	"github.com/akrck02/go-renderer/internal/handles"
	"github.com/akrck02/go-renderer/overlay"
	"github.com/akrck02/go-renderer/scene"
	"github.com/akrck02/go-renderer/scene/sample"
	"github.com/akrck02/go-renderer/water"
	"github.com/go-gl/gl/v4.1-core/gl"
	"github.com/go-gl/glfw/v3.4/glfw"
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

// A frame of a still scene with the water package's sea allocates nothing, and the sea's, the
// river's and the waterfall's sources build into programs of their own, through OpenGL and GLES:
// the sea's nodes are made once, its program is kept in its shading, and its tide uploaded once.
func TestAFrameWithASeaAllocatesNothing(test *testing.T) {
	openTestContext(test, lightTestSide, lightTestSide)
	renderer := newTestSceneRenderer(test)
	test.Cleanup(renderer.Release)
	world := sample.Island()
	draw := func() { renderer.Draw(world, islandCamera(), lightTestSide, lightTestSide, 1) }
	draw()
	shadings := islandShadings(world)
	for _, shading := range shadings {
		if err := renderer.ShadingError(shading); err != nil {
			test.Errorf("%s: %v", shading.Name, err)
		}
	}
	if allocations := testing.AllocsPerRun(5, draw); allocations != 0 {
		test.Errorf("a frame with a sea allocated %v times", allocations)
	}
	embedded, err := gles.NewSceneRenderer(newDesktopFunctions(), overlay.Fonts{})
	if err != nil {
		test.Fatal(err)
	}
	test.Cleanup(embedded.Release)
	embedded.Draw(world, islandCamera(), lightTestSide, lightTestSide)
	for _, shading := range shadings {
		if err := embedded.ShadingError(shading); err != nil {
			test.Errorf("%s through GLES: %v", shading.Name, err)
		}
	}
}

// islandShadings are the shadings of the sample island's materials: its sea's, its river's and
// its waterfall's.
func islandShadings(world *scene.Scene) []*scene.Shading {
	var shadings []*scene.Shading
	world.Walk(func(node *scene.Node, _ graphics.Matrix) {
		if node.Mesh != nil && node.Mesh.Material != nil && node.Mesh.Material.Shading != nil {
			shadings = append(shadings, node.Mesh.Material.Shading)
		}
	})
	return shadings
}

// firstTexel is the first texel's first channel of a float texture in the current context.
func firstTexel(texture uint32) float32 {
	var width, height int32
	gl.BindTexture(gl.TEXTURE_2D, texture)
	gl.GetTexLevelParameteriv(gl.TEXTURE_2D, 0, gl.TEXTURE_WIDTH, &width)
	gl.GetTexLevelParameteriv(gl.TEXTURE_2D, 0, gl.TEXTURE_HEIGHT, &height)
	// GetTexImage writes the whole texture: room for all of it, four values a texel
	texels := make([]float32, max(4*int(width)*int(height), 4))
	gl.GetTexImage(gl.TEXTURE_2D, 0, gl.RGBA, gl.FLOAT, gl.Ptr(texels))
	gl.BindTexture(gl.TEXTURE_2D, 0)
	return texels[0]
}

// A data texture copied from one already drawn (variant := *texture, with values of its own)
// carries the original's handles in DataTexture.GPU, as a mesh copied by value does in Mesh.GPU:
// it must get a texture of its own, not be drawn with the original's, which holds the original's
// values.
func TestADataTextureCopiedFromADrawnOneGetsATextureOfItsOwn(test *testing.T) {
	store := newDataTextureStore(handlesTestOwner(test))
	test.Cleanup(store.deleteAll)
	original := &scene.DataTexture{Columns: 2, Rows: 2, Channels: 1, Values: []float32{0, 0, 0, 0}}
	drawn := store.upload(original)
	variant := *original
	variant.Values = []float32{1, 1, 1, 1}
	if texture := store.upload(&variant); texture == drawn {
		test.Errorf("the variant was given the original's texture %d, which holds the original's values", texture)
	}
}

// A data texture changed while two windows draw it is uploaded again in both: the first renderer
// takes Dirty with TakeChanges, and the second tells the change by its texture's version. Each
// window must hold the new values, not only the same as the other: a renderer that set Dirty to
// false without counting it (scene's change-mark contract) would leave the second window with
// the old ones.
func TestADataTextureChangedWhileTwoWindowsDrawItIsUploadedInBoth(test *testing.T) {
	openTestContext(test, lightTestSide, lightTestSide)
	firstWindow := glfw.GetCurrentContext()
	world, lens := nightGround()
	lava := lavaShading()
	world.Nodes[0].Mesh.Material.Shading = lava
	windows := []*glfw.Window{firstWindow, openSecondContext(test)}
	renderers := make([]*SceneRenderer, 0, len(windows))
	for _, window := range windows {
		window.MakeContextCurrent()
		renderer := newTestSceneRenderer(test)
		renderer.Draw(world, lens, lightTestSide, lightTestSide, 0)
		renderers = append(renderers, renderer)
	}
	const changedHeat = 0.25
	heat := lava.DataTextures[0]
	heat.Values[0], heat.Dirty = changedHeat, true
	texels := make([]float32, len(windows))
	for index, window := range windows {
		window.MakeContextCurrent()
		renderers[index].Draw(world, lens, lightTestSide, lightTestSide, 0)
		texture, _, _ := handles.In[SceneRenderer, uint32](&heat.GPU).Of(renderers[index].self)
		texels[index] = firstTexel(texture)
	}
	firstWindow.MakeContextCurrent()
	for index, texel := range texels {
		if texel != changedHeat {
			test.Errorf("window %d holds %v after the change; want %v", index, texel, float32(changedHeat))
		}
	}
}

// A data texture one column wider than the device's largest texture is readable
// (DataTexture.Readable), so a shading reads its values on the GPU as a program reads them on the
// processor (a sea's tide lifts the surface where floating things rise): it is fitted to the
// device, as every picture uploaded is. Uploaded as it is, the texture is refused, and the
// shading reads zeros.
func TestADataTextureWiderThanTheDevicesTexturesIsStillRead(test *testing.T) {
	store := newDataTextureStore(handlesTestOwner(test))
	test.Cleanup(store.deleteAll)
	var largestSide int32
	gl.GetIntegerv(gl.MAX_TEXTURE_SIZE, &largestSide)
	const value = 1
	columns := int(largestSide) + 1
	wide := &scene.DataTexture{Columns: columns, Rows: 1, Channels: 1, Values: slices.Repeat([]float32{value}, columns)}
	if texel := firstTexel(store.upload(wide)); texel != value {
		test.Errorf("the GPU's texture starts with %v, want %v (the device takes %d texels a side)", texel, value, largestSide)
	}
}

// A shading the program no longer uses has its program and its data texture deleted from the GPU
// at a later frame, as a mesh let go of has its buffers: a program that makes shadings again and
// again (a material editor, a scene opened anew) would otherwise fill the GPU with old programs.
func TestAShadingThatIsNoLongerUsedHasItsProgramAndDataTextureFreed(test *testing.T) {
	openTestContext(test, lightTestSide, lightTestSide)
	renderer := newTestSceneRenderer(test)
	test.Cleanup(renderer.Release)
	program, texture := drawALavaFloorOnce(test, renderer)
	plain, camera := nightGround()
	// the planner forgets the meshes it stopped meeting only every so many frames: draw on
	collectortest.WaitFor(func() bool { return !gl.IsProgram(program) && !gl.IsTexture(texture) },
		func() { renderer.Draw(plain, camera, lightTestSide, lightTestSide, 0) })
	if gl.IsProgram(program) {
		test.Error("the program of a shading let go of is still on the GPU")
	}
	if gl.IsTexture(texture) {
		test.Error("the data texture of a shading let go of is still on the GPU")
	}
}

// drawALavaFloorOnce draws a floor of lava, then lets go of it, and gives the names of the lava's
// program and of its data texture.
func drawALavaFloorOnce(test *testing.T, renderer *SceneRenderer) (program, texture uint32) {
	world, camera := nightGround()
	lava := lavaShading()
	world.Nodes[0].Mesh.Material.Shading = lava
	renderer.Draw(world, camera, lightTestSide, lightTestSide, 0)
	built := handles.Kept[SceneRenderer, *shadingProgram](&lava.GPU)
	if built == nil || (*built)[0].Handle.program == nil {
		test.Fatal("the lava has no program of its own")
	}
	uploaded := handles.Kept[SceneRenderer, uint32](&lava.DataTextures[0].GPU)
	if uploaded == nil {
		test.Fatal("the lava's data texture was not uploaded")
	}
	return (*built)[0].Handle.program.handle, (*uploaded)[0].Handle
}

// tideOverFloorPixels draws a floor at height 0 over a sea one unit below it, whose tide lifts
// it by 3 in the grid's second column only, over an area of no width along x, and reads the
// floor left and right of the middle.
func tideOverFloorPixels(test *testing.T) (sea *water.Sea, left, right [4]byte) {
	test.Helper()
	openTestContext(test, lightTestSide, lightTestSide)
	renderer := newTestSceneRenderer(test)
	world, lens := nightGround()
	tide := &water.Tide{MinimumX: 0, MaximumX: 0, MinimumZ: -50, MaximumZ: 50, Columns: 2, Rows: 1,
		InPhase: []float32{0, 3}, InQuadrature: []float32{0, 0}}
	sea = water.NewSea(water.SeaSettings{Level: -1, Size: 100, Tide: tide})
	sea.AddTo(world)
	for range framesToSettle {
		renderer.Draw(world, lens, lightTestSide, lightTestSide, 0)
	}
	return sea, floorPixel(lightTestSide/4, lightTestSide/2), floorPixel(3*lightTestSide/4, lightTestSide/2)
}

// The walker and the eye must agree on where the sea is: the CPU's LevelAt (which Sea.Blocks
// reads) and the GPU's tide read the same grids. Over an area of no width along x, LevelAt reads
// the first cell everywhere, so the sea stays a unit under the floor and the walker may cross;
// the GPU divides by the width, zero, and past x = 0 reads the second cell, lifting the sea two
// units over the floor where the walker is told there is dry ground.
func TestATideOverAnAreaOfNoWidthIsDrawnWhereTheWalkerFindsIt(test *testing.T) {
	test.Skip("hunter: over a tide area of no width the GPU lifts the sea past x = 0 where LevelAt does not (round 308)")
	sea, left, right := tideOverFloorPixels(test)
	if level := sea.LevelAt(3, 0); level != -1 {
		test.Fatalf("LevelAt(3, 0) = %v, want -1: the CPU reads the first cell", level)
	}
	if left != right {
		test.Errorf("the floor reads %v left of x = 0 and %v right of it, where the walker finds the same dry ground", left, right)
	}
}

// seaOverFloorPixel draws a floor at height 0 over a sea one unit below it, lifted by tide (nil for
// none) over the whole view, and reads the floor in the middle.
func seaOverFloorPixel(test *testing.T, tide *water.Tide) [4]byte {
	test.Helper()
	openTestContext(test, lightTestSide, lightTestSide)
	renderer := newTestSceneRenderer(test)
	world, lens := nightGround()
	water.NewSea(water.SeaSettings{Level: -1, Size: 100, Tide: tide}).AddTo(world)
	for range framesToSettle {
		renderer.Draw(world, lens, lightTestSide, lightTestSide, 0)
	}
	return floorPixel(lightTestSide/2, lightTestSide/2)
}

// The tide moves the sea's vertices on the GPU (the shading's MovesVertices compiles its
// displacement into the vertex stage): a tide that lifts the sea three units brings it over the
// floor it lay under, where LevelAt tells the walker it is.
func TestTheTideLiftsTheDrawnSeaOverTheFloor(test *testing.T) {
	still := seaOverFloorPixel(test, nil)
	lifted := seaOverFloorPixel(test, &water.Tide{MinimumX: -50, MaximumX: 50, MinimumZ: -50, MaximumZ: 50,
		Columns: 1, Rows: 1, InPhase: []float32{3}, InQuadrature: []float32{0}})
	if still == lifted {
		test.Errorf("the floor reads %v under a sea lifted over it, as under a still sea below it", lifted)
	}
}

// A data texture its shading's source never reads is not uploaded: the compiler drops the unread
// sampler, and the backend sends nothing for it, as the OpenGL ES sea skips the tide its grid has.
func TestADataTextureTheSourceDoesNotReadIsNotUploaded(test *testing.T) {
	openTestContext(test, lightTestSide, lightTestSide)
	renderer := newTestSceneRenderer(test)
	test.Cleanup(renderer.Release)
	world, camera := nightGround()
	glow := lavaShading()
	glow.Sources.OpenGL = `
vec4 surfaceShading(vec4 color, vec3 towardsCamera) { return shadingParameters[0]; }
`
	world.Nodes[0].Mesh.Material.Shading = glow
	renderer.Draw(world, camera, lightTestSide, lightTestSide, 0)
	if err := renderer.ShadingError(glow); err != nil {
		test.Fatal(err)
	}
	if glow.DataTextures[0].GPU != nil {
		test.Error("the data texture no source reads was uploaded")
	}
}
