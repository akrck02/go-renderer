package opengl

import (
	"bytes"
	"image/color"
	"slices"
	"testing"

	"github.com/akrck02/go-renderer/draw2d"
	"github.com/akrck02/go-renderer/graphics"
	"github.com/akrck02/go-renderer/internal/sceneplan"
	"github.com/akrck02/go-renderer/opengl/overlay"
	"github.com/akrck02/go-renderer/scene"
	"github.com/go-gl/gl/v4.1-core/gl"
)

// Casters that alternate masked and opaque are drawn opaque first, then masked, each once, so a
// depth pass puts each of its two programs in use once instead of once a caster.
func TestDepthPassesDrawEveryCasterOnceGroupedByProgram(test *testing.T) {
	cutoffs := []float32{0.5, 0, 0.5, 0, 0.3, 0}
	commands := make([]sceneplan.Command, len(cutoffs))
	for index, cutoff := range cutoffs {
		commands[index].Material = &scene.Material{AlphaCutoff: cutoff}
	}
	var drawn []float32
	(&depthPrograms{}).eachInProgramOrder(commands, func(command sceneplan.Command) {
		drawn = append(drawn, command.Material.AlphaCutoff)
	})
	if want := []float32{0, 0, 0, 0.5, 0.5, 0.3}; !slices.Equal(drawn, want) {
		test.Errorf("casters of cutoffs %v were drawn as %v, want %v", cutoffs, drawn, want)
	}
}

// orderTestSide is the side of the frame the order test reads, in pixels.
const orderTestSide = 256

// mixedCasters is a floor under water with 24 red cards over it: whole, masked and cut away,
// masked and kept, masked by vertex colours that cut each card along a line, and every fifth card
// instanced twice, its second copy cut by its colour. Pairs of cards overlap at the same height,
// so their depths are equal where they meet. All are red, so whichever is drawn on top of an equal
// depth paints the same colour.
func mixedCasters() (*scene.Scene, []*scene.Node) {
	world, _ := nightGround()
	world.Environment.SunDirection = graphics.Vector{-0.6, 1, 0.3, 0}
	world.Environment.Ambient = 0.3
	world.Environment.Water = &scene.Water{Level: -0.5, Size: 100, Shallow: graphics.Vector{0, 1, 0, 1},
		Deep: graphics.Vector{0, 0, 1, 1}, ColorDepth: 2}
	setHeight(world.Nodes[0].Mesh, -2)
	world.Nodes[0].Mesh.Ground = true
	var cards []*scene.Node
	for index := range 24 {
		cards = append(cards, mixedCaster(index))
	}
	return world, cards
}

// mixedCaster is the card of mixedCasters at an index.
func mixedCaster(index int) *scene.Node {
	opacity, cutoff := float32(1), float32(0)
	switch index % 4 {
	case 1:
		opacity, cutoff = 0.2, 0.5
	case 2:
		opacity, cutoff = 0.8, 0.5
	case 3:
		cutoff = 0.5
	}
	card := litCard(opacity, cutoff)
	x, z := float32(index%6)*2-6, float32(index/6)*2-4
	height := float32(3 + index%2)
	card.Mesh.Positions = []float32{x, height, z, x, height, z + 3, x + 3, height, z + 3, x + 3, height, z}
	if index%4 == 3 {
		for vertex := range 4 {
			card.Mesh.Colors = append(card.Mesh.Colors, 1, 1, 1, float32(vertex%2))
		}
	}
	if index%5 == 0 {
		card.Instances = &scene.Instances{Transforms: []graphics.Matrix{graphics.Identity(),
			graphics.Translate(graphics.Vector{0.5, 0, 0.5, 0})}, Colors: []graphics.Vector{{1, 1, 1, 1}, {1, 1, 1, 0.3}}}
	}
	return card
}

// framePixels draws the scene with shadows a few times, so every map is in place, and reads the
// whole frame's colours. Its alpha is left out: the window does not show it, and where two cards
// meet at one depth the main pass keeps whichever came first, whose opacity differs.
func framePixels(test *testing.T, world *scene.Scene) []byte {
	test.Helper()
	openTestContext(test, orderTestSide, orderTestSide)
	renderer, err := NewSceneRenderer(overlay.Fonts{})
	if err != nil {
		test.Fatal(err)
	}
	renderer.Shadows.Enabled = true
	_, lens := nightGround()
	lens.Position = graphics.Vector{0, 20, 0.001, 1}
	for range 3 {
		renderer.Draw(world, lens, orderTestSide, orderTestSide, 0)
	}
	pixels := make([]byte, orderTestSide*orderTestSide*3)
	gl.PixelStorei(gl.PACK_ALIGNMENT, 1)
	gl.ReadPixels(0, 0, orderTestSide, orderTestSide, gl.RGB, gl.UNSIGNED_BYTE, gl.Ptr(&pixels[0]))
	return pixels
}

// The same casters in the opposite order draw the same colours, shadows and water over the seabed
// included, pixel for pixel: depth alone is written in the depth passes, so the order they draw
// in (whole casters first, masked ones after, by eachInProgramOrder) changes nothing.
func TestTheOrderOfCastersChangesNoPixel(test *testing.T) {
	world, cards := mixedCasters()
	floor := world.Nodes[0]
	world.Nodes = append([]*scene.Node{floor}, cards...)
	forwards := framePixels(test, world)
	reversed := slices.Clone(cards)
	slices.Reverse(reversed)
	world, _ = mixedCasters()
	world.Nodes = append([]*scene.Node{world.Nodes[0]}, reversed...)
	if backwards := framePixels(test, world); !bytes.Equal(forwards, backwards) {
		differing := 0
		for index := range forwards {
			if forwards[index] != backwards[index] {
				differing++
			}
		}
		test.Errorf("the casters in the opposite order change %d colour bytes of the frame", differing)
	}
}

// alternatingCasters is how many cards BenchmarkAlternatingMaskedAndOpaqueCasters draws, every
// other one masked: the order that switches depth program on every caster when drawn as listed.
const alternatingCasters = 1000

// BenchmarkAlternatingMaskedAndOpaqueCasters measures a frame with shadows of many textured cards,
// masked and opaque in turn, on a small frame so that drawing calls weigh more than filling
// pixels, the GPU's work waited for.
func BenchmarkAlternatingMaskedAndOpaqueCasters(benchmark *testing.B) {
	openTestContext(benchmark, lightTestSide, lightTestSide)
	renderer, err := NewSceneRenderer(overlay.Fonts{})
	if err != nil {
		benchmark.Fatal(err)
	}
	renderer.Shadows.Enabled = true
	world, lens := nightGround()
	picture := evenPicture(255)
	for index := range alternatingCasters {
		cutoff := float32(0)
		if index%2 == 0 {
			cutoff = 0.5
		}
		card := litCard(1, cutoff)
		card.Mesh.Material.Texture = &scene.Texture{Picture: picture}
		card.Transform = graphics.Translate(graphics.Vector{float32(index%40) - 20, 0, float32(index/40) - 12, 0})
		world.Nodes = append(world.Nodes, card)
	}
	renderer.Draw(world, lens, lightTestSide, lightTestSide, 0)
	benchmark.ResetTimer()
	for range benchmark.N {
		renderer.Draw(world, lens, lightTestSide, lightTestSide, 0)
		gl.Finish()
	}
}

// shadowSpotX and shadowSpotY are where the shadow of a card six units over the floor falls, under
// the low sun floorBesideCard sets.
const shadowSpotX, shadowSpotY = 52, 32

// litCard is a lit masked card six units over the floor, of the given opacity, cut under the
// given cutoff, with UVs that lay a picture once over it.
func litCard(opacity, cutoff float32) *scene.Node {
	card := maskedCard(opacity)
	card.Mesh.Material.Kind = scene.LitKind
	card.Mesh.Material.AlphaCutoff = cutoff
	card.Mesh.Positions = []float32{-2, 6, -2, -2, 6, 2, 2, 6, 2, 2, 6, -2}
	card.Mesh.UVs = []float32{0, 0, 0, 1, 1, 1, 1, 0}
	return card
}

// evenPicture is a 4×4 picture of one opacity, white.
func evenPicture(alpha uint8) *draw2d.Image {
	picture := draw2d.NewBlankImage(4, 4)
	for y := range 4 {
		for x := range 4 {
			picture.Pixels.SetNRGBA(x, y, color.NRGBA{255, 255, 255, alpha})
		}
	}
	return picture
}

// floorBesideCard draws the night floor under a low sun without the card, then with it for the
// given number of frames, and reads the floor where the card's shadow would fall each time.
func floorBesideCard(test *testing.T, card *scene.Node, frames int) (without, with [4]byte) {
	test.Helper()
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
	without = floorPixel(shadowSpotX, shadowSpotY)
	world.Nodes = append(world.Nodes, card)
	for range frames {
		renderer.Draw(world, lens, lightTestSide, lightTestSide, 0)
	}
	return without, floorPixel(shadowSpotX, shadowSpotY)
}

// framesToSettle draws a scene twice, so what the first frame alone prepares (UVs, the seabed
// map) is in place when the pixels are read.
const framesToSettle = 2

// shadowed says whether the card darkened the floor where its shadow would fall.
func shadowed(without, with [4]byte) bool { return with[0] < without[0] }

// A textured masked card casts the shadow of its picture: one whose picture is clear everywhere
// draws nothing, so it casts nothing, and one whose picture is opaque casts its shadow. The masked
// depth program must sample the card's picture at surfaceTextureUnit, as the scene's program
// does, not whatever is bound at texture unit 0.
func TestATexturedMaskedCardCastsTheShadowOfItsPicture(test *testing.T) {
	for _, example := range []struct {
		alpha     uint8
		shadowing bool
	}{{0, false}, {255, true}} {
		card := litCard(1, 0.5)
		card.Mesh.Material.Texture = &scene.Texture{Picture: evenPicture(example.alpha)}
		if without, with := floorBesideCard(test, card, framesToSettle); shadowed(without, with) != example.shadowing {
			test.Errorf("picture opacity %d: the floor shows %v, without the card %v", example.alpha, with, without)
		}
	}
}

// A masked card with no texture is cut by its vertex colours' opacity alone, in the shadow pass
// as in the scene: under the cutoff it casts nothing, over it its shadow.
func TestAMaskedCardIsCutByItsVertexColoursAloneInTheShadowPass(test *testing.T) {
	for _, example := range []struct {
		alpha     float32
		shadowing bool
	}{{0.2, false}, {1, true}} {
		card := litCard(1, 0.5)
		for range 4 {
			card.Mesh.Colors = append(card.Mesh.Colors, 1, 1, 1, example.alpha)
		}
		if without, with := floorBesideCard(test, card, framesToSettle); shadowed(without, with) != example.shadowing {
			test.Errorf("vertex opacity %v: the floor shows %v, without the card %v", example.alpha, with, without)
		}
	}
}

// A masked card casts the shadow of what is drawn of it, as an opaque card does: a lit card six
// units over the floor whose opacity is under its cutoff draws nothing and casts nothing on the
// floor beside it, where a low sun throws its shadow, and one over its cutoff casts its shadow.
// The cutoff's edges: 0 is no mask, so even a faint card casts; 1 keeps only what is fully
// opaque, so a card of opacity 1 casts and one just under it does not.
func TestAMaskedCardCastsAShadowOnlyWhenItsOpacityReachesItsCutoff(test *testing.T) {
	for _, example := range []struct {
		opacity, cutoff float32
		shadowing       bool
	}{{0.2, 0.5, false}, {0.8, 0.5, true}, {1, 0, true}, {1, 1, true}, {0.99, 1, false}} {
		without, with := floorBesideCard(test, litCard(example.opacity, example.cutoff), framesToSettle)
		if shadowed(without, with) != example.shadowing || !example.shadowing && with != without {
			test.Errorf("opacity %v, cutoff %v: the floor shows %v, without the card %v", example.opacity, example.cutoff, with, without)
		}
	}
}

// Instanced masked cards are cut in the shadow pass too, by the material and by each instance's
// colour. (The opengl renderer has no skinned meshes.)
func TestInstancedMaskedCardsAreCutInTheShadowPass(test *testing.T) {
	for _, example := range []struct {
		name               string
		opacity, instanceA float32
		shadowing          bool
	}{{"whole", 1, 1, true}, {"cut by the material", 0.2, 1, false}, {"cut by the instance", 1, 0.2, false}} {
		card := litCard(example.opacity, 0.5)
		card.Instances = &scene.Instances{Transforms: []graphics.Matrix{graphics.Identity()},
			Colors: []graphics.Vector{{1, 1, 1, example.instanceA}}}
		if without, with := floorBesideCard(test, card, framesToSettle); shadowed(without, with) != example.shadowing {
			test.Errorf("%s: the floor shows %v, without the card %v", example.name, with, without)
		}
	}
}
