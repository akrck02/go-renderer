package opengl

import (
	"testing"

	"github.com/akrck02/go-renderer/graphics"
	"github.com/akrck02/go-renderer/opengl/overlay"
	"github.com/akrck02/go-renderer/scene"
	"github.com/go-gl/gl/v4.1-core/gl"
)

// A batch given another mesh (a level of detail made again, a mesh replaced) gets a new vertex
// array; the old one and its instance buffer must go, or every such change leaks them.
func TestABatchGivenAnotherMeshFreesItsOldVertexArray(test *testing.T) {
	openTestContext(test, lightTestSide, lightTestSide)
	first, second := triangleMesh(), triangleMesh()
	packed := make([]float32, 20)
	store := instanceBatches{}
	old := store.FillBatch(nil, first, packed).(*instanceBatch)
	if again := store.FillBatch(old, first, packed).(*instanceBatch); again != old {
		test.Fatalf("a batch given the same mesh was made again")
	}
	made := store.FillBatch(old, second, packed).(*instanceBatch)
	if made == old {
		test.Fatalf("a batch given another mesh was kept")
	}
	// a deleted name may be given again at once, to the new batch
	if gl.IsVertexArray(old.vertexArray) && old.vertexArray != made.vertexArray {
		test.Errorf("the old batch's vertex array %d is still alive", old.vertexArray)
	}
	if gl.IsBuffer(old.instanceBuffer) && old.instanceBuffer != made.instanceBuffer {
		test.Errorf("the old batch's instance buffer %d is still alive", old.instanceBuffer)
	}
}

// triangleMesh is one triangle, enough to upload.
func triangleMesh() *scene.Mesh {
	return &scene.Mesh{Positions: []float32{0, 0, 0, 1, 0, 0, 0, 1, 0}, Normals: []float32{0, 0, 1, 0, 0, 1, 0, 0, 1}}
}

// unlitSquare is a square over the floor's middle in one unlit colour.
func unlitSquare(name string, colour graphics.Vector) *scene.Mesh {
	return &scene.Mesh{Name: name, Positions: []float32{-2, 1, -2, -2, 1, 2, 2, 1, 2, 2, 1, -2},
		Normals: []float32{0, 1, 0, 0, 1, 0, 0, 1, 0, 0, 1, 0}, Indices: []uint32{0, 1, 2, 0, 2, 3},
		Material: &scene.Material{Kind: scene.UnlitKind, BaseColor: colour, DoubleSided: true}}
}

// A mesh's detail levels are meshes of their own, each with its material: a glTF file names other
// meshes as a mesh's simpler versions (extras.detail), and the loader keeps their materials (a
// far tree as a card with a picture, say). A simpler version is drawn in its own material, not
// its finer version's, by both renderers, as a single node and as an instance (whose cells each
// choose their level, so each batch of one level is drawn in that level's material): a red
// square whose simpler version, always chosen here, is blue shows blue.
func TestADetailLevelIsDrawnWithItsOwnMaterial(test *testing.T) {
	for _, renderer := range desktopRenderers(test) {
		for _, instanced := range []bool{false, true} {
			fine := unlitSquare("fine", graphics.Vector{1, 0, 0, 1})
			const alwaysSimpler = 100 // screen heights: the square always looks smaller than this
			fine.Details = []scene.DetailLevel{{Mesh: unlitSquare("simple", graphics.Vector{0, 0, 1, 1}), ScreenSize: alwaysSimpler}}
			world, lens := nightGround()
			square := &scene.Node{Name: "square", Transform: graphics.Identity(), Mesh: fine}
			if instanced {
				square.Instances = &scene.Instances{Transforms: []graphics.Matrix{graphics.Identity()}}
			}
			world.Nodes = append(world.Nodes, square)
			renderer.draw(world, lens)
			if shown := middlePixel(); shown[2] == 0 || shown[0] != 0 {
				test.Errorf("%s (instanced: %v): the simpler version shows %v, not its own blue", renderer.name, instanced, shown)
			}
		}
	}
}

// A program that edits the mesh its instances copy (a field turning from green to gold) marks it
// Dirty, and the GPU's copies must follow, as a plain node's mesh does. Recolouring leaves the
// mesh's box as it was, so nothing about where the instances stand changes.
func TestAnInstancedMeshEditedInPlaceIsDrawnEdited(test *testing.T) {
	openTestContext(test, lightTestSide, lightTestSide)
	newRenderer := func() *SceneRenderer {
		renderer, err := NewSceneRenderer(overlay.Fonts{})
		if err != nil {
			test.Fatal(err)
		}
		renderer.Shadows.Enabled = false
		return renderer
	}
	world, lens := nightGround()
	world.Environment.SunDirection = graphics.Vector{0.3, 1, 0.2, 0}.Normalize()
	floor := world.Nodes[0]
	floor.Mesh.Colors = []float32{1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1}
	floor.Instances = &scene.Instances{Transforms: []graphics.Matrix{graphics.Identity()}}
	renderer := newRenderer()
	renderer.Draw(world, lens, lightTestSide, lightTestSide, 0)
	before := middlePixel()
	for vertex := range 4 {
		copy(floor.Mesh.Colors[4*vertex:], []float32{1, 0, 0, 1}) // white to red
	}
	floor.Mesh.Dirty = true
	renderer.Draw(world, lens, lightTestSide, lightTestSide, 0)
	got := middlePixel()
	newRenderer().Draw(world, lens, lightTestSide, lightTestSide, 0)
	if want := middlePixel(); got != want || want == before {
		test.Errorf("the edited instances show %v (before the edit %v); a renderer drawing them afresh shows %v", got, before, want)
	}
}

// highCard is a lit square six units over the floor, where a low sun throws its shadow beside it.
func highCard(material *scene.Material) *scene.Mesh {
	return &scene.Mesh{Positions: []float32{-2, 6, -2, -2, 6, 2, 2, 6, 2, 2, 6, -2},
		Normals: []float32{0, 1, 0, 0, 1, 0, 0, 1, 0, 0, 1, 0}, Indices: []uint32{0, 1, 2, 0, 2, 3}, Material: material}
}

// An instanced node's batches are drawn each in its detail level's material (sceneplan.
// LevelMaterial), in the shadow pass as in the main pass: a far tree drawn as a masked card (a
// level with AlphaCutoff) casts the shadow of what the card shows, not its whole square. Here a
// card cut away entirely, so nothing is drawn of it, leaves the floor beside it as it was.
func TestAnInstancedLevelCastsTheShadowOfItsOwnMaterial(test *testing.T) {
	openTestContext(test, lightTestSide, lightTestSide)
	renderer, err := NewSceneRenderer(overlay.Fonts{})
	if err != nil {
		test.Fatal(err)
	}
	renderer.Shadows.Enabled = true
	world, lens := nightGround()
	world.Environment.SunDirection = graphics.Vector{-0.5, 1, 0, 0}
	world.Environment.Ambient = 0.3
	renderer.Draw(world, lens, lightTestSide, lightTestSide, 0)
	const shadowX, shadowY = 52, 32 // where an opaque card's shadow falls (TestAMaskedCardCastsAShadowOnlyWhenItsOpacityReachesItsCutoff)
	floor := floorPixel(shadowX, shadowY)
	fine := highCard(&scene.Material{Kind: scene.LitKind, BaseColor: graphics.Vector{1, 0, 0, 1}})
	cutAway := highCard(&scene.Material{Kind: scene.LitKind, BaseColor: graphics.Vector{1, 0, 0, 0.2}, AlphaCutoff: 0.5})
	const alwaysSimpler = 100 // screen heights: the card always looks smaller than this
	fine.Details = []scene.DetailLevel{{Mesh: cutAway, ScreenSize: alwaysSimpler}}
	world.Nodes = append(world.Nodes, &scene.Node{Name: "cards", Transform: graphics.Identity(), Mesh: fine,
		Instances: &scene.Instances{Transforms: []graphics.Matrix{graphics.Identity()}}})
	renderer.Draw(world, lens, lightTestSide, lightTestSide, 0)
	if under := floorPixel(shadowX, shadowY); under != floor {
		test.Errorf("beside an instanced card whose level is cut away the floor shows %v, without it %v", under, floor)
	}
}

// framesForASweptGroupToBeFreed is enough frames, at the planner's one sweep a second, for a group
// left out of the scene to be swept and its batches freed when no group takes them over.
const framesForASweptGroupToBeFreed = 300

// A forest removed from the scene for good (a level left behind) must not keep its instance
// batches' vertex arrays and buffers on the GPU until the renderer is released.
func TestTheBatchesOfAnInstancedGroupGoneForGoodAreDeleted(test *testing.T) {
	renderer := newTextureTestRenderer(test)
	world, lens := twoTintedQuads()
	world.Nodes = append(world.Nodes, &scene.Node{Transform: graphics.Identity(), Mesh: world.Nodes[0].Mesh,
		Instances: &scene.Instances{Transforms: []graphics.Matrix{graphics.Identity()}}})
	renderer.Draw(world, lens, texturedWidth, texturedHeight, 0)
	var vertexArrays []uint32
	for batch := range renderer.made.batches {
		vertexArrays = append(vertexArrays, batch.vertexArray)
	}
	if len(vertexArrays) == 0 {
		test.Fatal("the instanced node made no batch")
	}
	world.Nodes = world.Nodes[:2]
	for range framesForASweptGroupToBeFreed {
		renderer.Draw(world, lens, texturedWidth, texturedHeight, 0)
	}
	for _, vertexArray := range vertexArrays {
		if gl.IsVertexArray(vertexArray) {
			test.Errorf("vertex array %d of a group gone for good is still on the GPU", vertexArray)
		}
	}
	if left := len(renderer.made.batches); left != 0 {
		test.Errorf("the renderer still counts %d batches of a group gone for good", left)
	}
	renderer.Release()
}
