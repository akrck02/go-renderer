package opengl

import (
	"testing"

	"github.com/go-gl/gl/v4.1-core/gl"

	"github.com/akrck02/go-renderer/graphics"
	"github.com/akrck02/go-renderer/opengl/overlay"
	"github.com/akrck02/go-renderer/scene"
)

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
