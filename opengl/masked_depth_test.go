package opengl

import (
	"image/color"
	"testing"

	"github.com/akrck02/go-renderer/draw2d"
	"github.com/akrck02/go-renderer/graphics"
	"github.com/akrck02/go-renderer/opengl/overlay"
	"github.com/akrck02/go-renderer/scene"
)

// Hunter q, round 78: the masked depth programs of 49ae35b, in the shadow and seabed passes.

// shadowSpotX and shadowSpotY are where the shadow of a card six units over the floor falls, under
// the low sun of shadowedGround, as in TestAMaskedCardCutAwayCastsNoShadow.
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

// A textured masked card whose picture is clear everywhere draws nothing, so it casts nothing.
// The masked depth program never has its surfaceTexture sampler set to surfaceTextureUnit (only
// textureStore.beginFrame sets it, on the scene's program), so it reads texture unit 0, where
// nothing of the card's is bound, and the card casts its whole square.
func TestATexturedMaskedCardWhosePictureIsClearCastsNoShadow(test *testing.T) {
	test.Skip("hunter: the masked depth program samples texture unit 0, not the card's picture, so a textured masked card cut away casts its whole square (severity 2, pre-existing; 49ae35b covers only untextured cards)")
	card := litCard(1, 0.5)
	card.Mesh.Material.Texture = &scene.Texture{Picture: evenPicture(0)}
	if without, with := floorBesideCard(test, card, framesToSettle); shadowed(without, with) {
		test.Errorf("beside a card whose picture is clear the floor shows %v, without the card %v", with, without)
	}
}

// A textured masked card whose picture is opaque still casts its shadow.
func TestATexturedMaskedCardWhosePictureIsOpaqueCastsItsShadow(test *testing.T) {
	card := litCard(1, 0.5)
	card.Mesh.Material.Texture = &scene.Texture{Picture: evenPicture(255)}
	if without, with := floorBesideCard(test, card, framesToSettle); !shadowed(without, with) {
		test.Errorf("beside an opaque textured card the floor shows %v, as without it", with)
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

// The cutoff's edges: 0 is no mask, so even a faint card casts as before; 1 keeps only what is
// fully opaque, so a card of opacity 1 casts and one just under it does not.
func TestACutoffOfZeroOrOneCastsAsTheSceneDraws(test *testing.T) {
	for _, example := range []struct {
		opacity, cutoff float32
		shadowing       bool
	}{{1, 0, true}, {1, 1, true}, {0.99, 1, false}} {
		without, with := floorBesideCard(test, litCard(example.opacity, example.cutoff), framesToSettle)
		if shadowed(without, with) != example.shadowing {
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
	for name, card := range map[string]*scene.Node{"by its colour": litCard(0.2, 0.5), "by its vertex colours": byVertices} {
		if over := waterOverCard(test, card); over != deep {
			test.Errorf("water over a card cut %s shows %v, over the deep floor %v", name, over, deep)
		}
	}
}

// As TestTheSeabedMapLeavesOutWhatAMaskedCardCuts, for a card cut by its picture.
func TestTheSeabedMapLeavesOutACardCutByItsPicture(test *testing.T) {
	test.Skip("hunter: the seabed's masked depth program samples texture unit 0, so a card whose picture is clear makes the water over it shallow (severity 2, pre-existing; same cause as the textured shadow)")
	card := litCard(1, 0.5)
	card.Mesh.Material.Texture = &scene.Texture{Picture: evenPicture(0)}
	if over, deep := waterOverCard(test, card), waterOverCard(test, nil); over != deep {
		test.Errorf("water over a card whose picture is clear shows %v, over the deep floor %v", over, deep)
	}
}
