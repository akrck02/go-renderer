package opengl

import (
	"bytes"
	"slices"
	"testing"

	"github.com/go-gl/gl/v4.1-core/gl"

	"github.com/akrck02/go-renderer/graphics"
	"github.com/akrck02/go-renderer/opengl/overlay"
	"github.com/akrck02/go-renderer/scene"
)

// Hunter q, round 80: the depth passes draw whole casters first and masked ones after (48ffd9a),
// which is right only if the order of casters changes no pixel.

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
// in, which 48ffd9a now sets, changes nothing. (Against a copy of the tree whose depth passes draw
// in the scene's order, this frame was the same, byte for byte, alpha included.)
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
