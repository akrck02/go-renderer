package opengl

import (
	"testing"

	"github.com/akrck02/go-renderer/graphics"
	"github.com/akrck02/go-renderer/opengl/overlay"
	"github.com/akrck02/go-renderer/scene"
)

// highCard is a lit square six units over the floor, where a low sun throws its shadow beside it.
func highCard(material *scene.Material) *scene.Mesh {
	return &scene.Mesh{Positions: []float32{-2, 6, -2, -2, 6, 2, 2, 6, 2, 2, 6, -2},
		Normals: []float32{0, 1, 0, 0, 1, 0, 0, 1, 0, 0, 1, 0}, Indices: []uint32{0, 1, 2, 0, 2, 3}, Material: material}
}

// An instanced node's batches are drawn each in its detail level's material (sceneplan.
// LevelMaterial), but only in the main pass: the shadow pass picks its program, plain or masked,
// from the command's material, the finer version's. A far tree drawn as a masked card (a level
// with AlphaCutoff) casts the whole square of the card, where the card shows only its picture:
// here a card cut away entirely, so nothing is drawn of it, darkens the floor beside it as an
// opaque square would. A batch casts the shadow of its own level's material.
func TestAnInstancedLevelCastsTheShadowOfItsOwnMaterial(test *testing.T) {
	test.Skip("hunter: the shadow pass draws an instanced level in the finer version's material (round 220)")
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
	const shadowX, shadowY = 52, 32 // where an opaque card's shadow falls (TestAMaskedCardCutAwayCastsNoShadow)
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
