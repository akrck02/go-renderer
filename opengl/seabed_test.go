package opengl

import (
	"errors"
	"image"
	"strings"
	"testing"

	"github.com/akrck02/go-renderer/graphics"
	"github.com/akrck02/go-renderer/internal/collectortest"
	"github.com/akrck02/go-renderer/internal/handles"
	"github.com/akrck02/go-renderer/opengl/overlay"
	"github.com/akrck02/go-renderer/scene"
	"github.com/go-gl/gl/v4.1-core/gl"
	"github.com/go-gl/glfw/v3.4/glfw"
)

// TestInstancesMovedIntoViewOverWaterAreDrawn moves the one instance of a floor tile from far
// away to under the camera, in a scene with water: drawing the seabed map must not use up the
// change, which the main pass needs to see the tile where it now is.
func TestInstancesMovedIntoViewOverWaterAreDrawn(test *testing.T) {
	openTestContext(test, lightTestSide, lightTestSide)
	renderer, err := NewSceneRenderer(overlay.Fonts{})
	if err != nil {
		test.Fatal(err)
	}
	renderer.Shadows.Enabled = false
	world, camera := nightGround()
	world.Environment.Water = &scene.Water{Level: -1, Size: 100}
	tile := world.Nodes[0]
	tile.Instances = &scene.Instances{Transforms: []graphics.Matrix{graphics.Translate(graphics.Vector{500, 0, 0, 0})}}
	renderer.Draw(world, camera, lightTestSide, lightTestSide, 0)
	if drawn := renderer.Statistics.Instances; drawn != 0 {
		test.Fatalf("the tile far away drew %d instances, wanted none", drawn)
	}
	tile.Instances.Transforms[0] = graphics.Identity()
	tile.Instances.Dirty = true
	renderer.Draw(world, camera, lightTestSide, lightTestSide, 0)
	if drawn := renderer.Statistics.Instances; drawn != 1 {
		test.Fatalf("the tile moved under the camera drew %d instances, wanted 1", drawn)
	}
}

// waterOverCard draws still water over a floor four units down, with the card, if any, one unit
// under the surface, and reads the water in the middle: its colour follows the depth the seabed
// map holds there.
func waterOverCard(test *testing.T, card *scene.Node) [4]byte {
	test.Helper()
	openTestContext(test, lightTestSide, lightTestSide)
	renderer, err := NewSceneRenderer(overlay.Fonts{})
	if err != nil {
		test.Fatal(err)
	}
	renderer.Shadows.Enabled = false
	world, lens := nightGround()
	world.Environment.SunDirection = graphics.Vector{-1, 0.6, 0.4, 0} // slanted, so the sun's glint misses the middle
	world.Environment.Ambient = 0.3
	world.Environment.Water = &scene.Water{Level: 0, Size: 100, Shallow: graphics.Vector{0, 1, 0, 1},
		Deep: graphics.Vector{0, 0, 1, 1}, ColorDepth: 2}
	setHeight(world.Nodes[0].Mesh, -4)
	if card != nil {
		setHeight(card.Mesh, -1)
		world.Nodes = append(world.Nodes, card)
	}
	for range framesToSettle {
		renderer.Draw(world, lens, lightTestSide, lightTestSide, 0)
	}
	return floorPixel(lightTestSide/2, lightTestSide/2)
}

// setHeight puts every vertex of a flat mesh at one height.
func setHeight(mesh *scene.Mesh, height float32) {
	for vertex := 1; vertex < len(mesh.Positions); vertex += 3 {
		mesh.Positions[vertex] = height
	}
}

// The seabed map holds the ground under the water, which a cut card is not: the water over a card
// cut away, by its colour, its vertex colours or its picture, is as deep as with no card, and over
// a whole card shallower.
func TestTheSeabedMapLeavesOutWhatAMaskedCardCuts(test *testing.T) {
	deep := waterOverCard(test, nil)
	if whole := waterOverCard(test, litCard(1, 0.5)); whole == deep {
		test.Fatalf("water over a whole card shows %v, as over the deep floor: the test sees no seabed", whole)
	}
	byVertices := litCard(1, 0.5)
	for range 4 {
		byVertices.Mesh.Colors = append(byVertices.Mesh.Colors, 1, 1, 1, 0.2)
	}
	byPicture := litCard(1, 0.5)
	byPicture.Mesh.Material.Texture = &scene.Texture{Picture: evenPicture(0)}
	cards := map[string]*scene.Node{"by its colour": litCard(0.2, 0.5), "by its vertex colours": byVertices, "by its picture": byPicture}
	for name, card := range cards {
		if over := waterOverCard(test, card); over != deep {
			test.Errorf("water over a card cut %s shows %v, over the deep floor %v", name, over, deep)
		}
	}
}

// A sky image, a water level variation and the seabed's instances each get a texture or a batch
// in both windows' contexts, as meshes do, not one shared by both renderers; finding its own
// costs a later frame no allocation.
func TestASkyImageVariationAndSeabedInstancesHaveHandlesInEachWindow(test *testing.T) {
	openTestContext(test, lightTestSide, lightTestSide)
	firstWindow := glfw.GetCurrentContext()
	world, lens := nightGround()
	tile := world.Nodes[0]
	tile.Instances = &scene.Instances{Transforms: []graphics.Matrix{graphics.Identity()}}
	variation := &scene.LevelVariation{MaximumX: 1, MaximumZ: 1, Columns: 1, Rows: 1, InPhase: []float32{0}, InQuadrature: []float32{0}}
	world.Environment.Water = &scene.Water{Level: -1, Size: 100, Variation: variation}
	skyImage := &scene.SkyImage{Equirectangular: image.NewRGBA(image.Rect(0, 0, 2, 1))}
	sky := *scene.DefaultSky()
	sky.DayImage = skyImage
	world.Environment.Sky = &sky
	renderers := make([]*SceneRenderer, 0, 2)
	for _, makeCurrent := range []func(){firstWindow.MakeContextCurrent, func() { openSecondContext(test) }} {
		makeCurrent()
		renderer, err := NewSceneRenderer(overlay.Fonts{})
		if err != nil {
			test.Fatal(err)
		}
		renderer.Shadows.Enabled = false
		renderer.Draw(world, lens, lightTestSide, lightTestSide, 0)
		renderers = append(renderers, renderer)
	}
	counts := map[string]int{
		"sky image":       len(*handles.In[SceneRenderer, uint32](&skyImage.GPU)),
		"level variation": len(*handles.In[SceneRenderer, uint32](&variation.GPU)),
		"seabed batch":    len(*handles.In[SceneRenderer, *instanceBatch](&tile.Instances.GPU)),
	}
	for thing, count := range counts {
		if count != len(renderers) {
			test.Errorf("the %s has handles in %d contexts; want %d", thing, count, len(renderers))
		}
	}
	second := renderers[1] // its context is current
	if allocations := testing.AllocsPerRun(5, func() { second.Draw(world, lens, lightTestSide, lightTestSide, 0) }); allocations != 0 {
		test.Errorf("a later frame in the second window allocated %v times", allocations)
	}
	firstWindow.MakeContextCurrent()
}

// A set of instances the program replaced is deleted from the GPU once it is collected, as a
// replaced mesh is, and the renderer no longer keeps it for Release: a program that builds its
// instances anew (a forest grown again) leaves nothing behind for each old set.
func TestAReplacedSetOfInstancesIsDeletedFromTheGPU(test *testing.T) {
	collectortest.Settle(test)
	openTestContext(test, lightTestSide, lightTestSide)
	renderer, err := NewSceneRenderer(overlay.Fonts{})
	if err != nil {
		test.Fatal(err)
	}
	test.Cleanup(renderer.Release)
	renderer.Shadows.Enabled = false
	world, camera := nightGround()
	world.Environment.Water = &scene.Water{Level: -1, Size: 100}
	tile := world.Nodes[0]
	tile.Instances = &scene.Instances{Transforms: []graphics.Matrix{graphics.Identity()}}
	renderer.Draw(world, camera, lightTestSide, lightTestSide, 0)
	batch, _, found := (*handles.In[SceneRenderer, *instanceBatch](&tile.Instances.GPU)).Of(renderer.self)
	if !found {
		test.Fatal("the seabed map made no batch for the tile's instances")
	}
	old := *batch
	oldBatch := batch // the batch alone: it does not keep the set from the collector
	tile.Instances = &scene.Instances{Transforms: []graphics.Matrix{graphics.Translate(graphics.Vector{1, 0, 0, 0})}}
	for range framesUntilPlannerLetsGo {
		renderer.Draw(world, camera, lightTestSide, lightTestSide, 0)
	}
	deleted := collectortest.WaitFor(func() bool {
		return !gl.IsVertexArray(old.vertexArray) && !gl.IsBuffer(old.instanceBuffer)
	}, func() { renderer.Draw(world, camera, lightTestSide, lightTestSide, 0) })
	if !deleted {
		test.Error("a replaced set's batch is still on the GPU")
	}
	if _, kept := renderer.made.batches[oldBatch]; kept {
		test.Error("the replaced set's batch is still kept for Release")
	}
}

// A seabed map that cannot be made says it is the seabed's, not the shadow's: a program, or
// whoever reads its log, looks for the fault where the error points.
func TestASeabedMapThatCannotBeMadeSaysSo(test *testing.T) {
	owner := handlesTestOwner(test)
	var largestSide int32
	gl.GetIntegerv(gl.MAX_TEXTURE_SIZE, &largestSide)
	seabed, err := newSeabedMap(2*largestSide, owner)
	if err == nil {
		seabed.delete()
		test.Fatal("a seabed map larger than any texture was made")
	}
	if !errors.Is(err, FramebufferIncomplete) || !strings.Contains(err.Error(), "seabed map") {
		test.Errorf("the seabed map's failure reads %q, want %s naming the seabed map", err, FramebufferIncomplete.Name())
	}
}
