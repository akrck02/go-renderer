package nintendo3ds

import (
	"math"
	"testing"

	"github.com/akrck02/go-renderer/graphics"
	"github.com/akrck02/go-renderer/scene"
	"github.com/akrck02/go-renderer/viewpoint"
)

// Each light field left zero means the default one (scene.Environment.EffectiveLight), and opengl
// and gles light a scene literal so. The 3DS must too: reading environment.Ambient itself, 0 in a
// literal, lit such a scene by the sun alone, every face turned from it black. The 3DS shades a
// literal scene as it shades the default environment's.
func TestTheThreeDSLightsALiteralSceneAsTheDefaultOne(test *testing.T) {
	camera := cameraAt(0, 0, 0)
	literal, defaults := scene.Environment{}, scene.DefaultEnvironment()
	fromLiteral := shadingFor(literal, literal.Daylight(), camera)
	fromDefaults := shadingFor(defaults, defaults.Daylight(), camera)
	if fromLiteral.ambientGround != fromDefaults.ambientGround || fromLiteral.ambientSpan != fromDefaults.ambientSpan {
		test.Errorf("a literal scene's ambient is %v and %v; the default environment's %v and %v",
			fromLiteral.ambientGround, fromLiteral.ambientSpan, fromDefaults.ambientGround, fromDefaults.ambientSpan)
	}
}

func TestEachMaterialKindPicksOneShading(test *testing.T) {
	cases := map[scene.MaterialKind]graphics.Vector{
		scene.LitKind:       {1, 0, 0, 0},
		scene.UnlitKind:     {0, 1, 0, 0},
		scene.WaterKind:     {0, 0, 1, 0},
		scene.WaterfallKind: {0, 1, 0, 0},
		scene.GlowKind:      {1, 0, 0, 0.7},
	}
	for kind, want := range cases {
		if got := materialWeights(kind, 0.5); got != want {
			test.Errorf("kind %d: %v, want %v", kind, got, want)
		}
	}
}

func TestTheFogIsOffWithoutAFarDistance(test *testing.T) {
	shading := shadingFor(scene.Environment{FogNear: 10, VerticalScale: 1}, scene.Daylight{LightDirection: graphics.Vector{0, 1, 0, 0}}, cameraAt(0, 0, 0))
	if shading.fog[1] != 0 {
		test.Fatalf("fog %v, want no fog", shading.fog)
	}
	shading = shadingFor(scene.Environment{FogNear: 10, FogFar: 20, VerticalScale: 1}, scene.Daylight{LightDirection: graphics.Vector{0, 1, 0, 0}}, cameraAt(0, 0, 0))
	if shading.fog[0] != 10 || shading.fog[1] != 0.1 {
		test.Fatalf("fog %v, want near 10 and 1/10", shading.fog)
	}
}

func TestTheHorizonIsPackedInTheScreensGamma(test *testing.T) {
	if got := screenColour(graphics.Vector{1, 0, 0.2195, 1}); got != 0xFF0080FF {
		test.Fatalf("%08X, want FF0080FF", got)
	}
}

func cameraAt(x, y, z float32) viewpoint.Lens {
	return viewpoint.Lens{Position: graphics.Vector{x, y, z, 1}}
}

// A masked material is cut on the 3DS where gles and opengl cut it: a vertex whose baked alpha
// is under the cutoff fails the alpha test (alpha >= cutoff), one at or over it passes, and a
// material with no cutoff is never tested.
func TestTheAlphaTestCutsWhatTheShadersCut(test *testing.T) {
	if alphaCutoffByte(0) != 0 {
		test.Fatal("a material with no cutoff turns the alpha test on")
	}
	for _, cutoff := range []float32{0.001, 0.25, 0.5, 0.9, 1} {
		cut := uint32(alphaCutoffByte(cutoff))
		for _, alpha := range []float32{0, 0.1, 0.249, 0.25, 0.499, 0.5, 0.51, 0.899, 0.9, 1} {
			if passes, drawn := linearByte(alpha) >= cut, alpha >= cutoff; passes != drawn && math.Abs(float64(alpha-cutoff)) > 1.0/255 {
				test.Errorf("an alpha of %v under a cutoff of %v: the 3DS draws it %v, the shaders %v", alpha, cutoff, passes, drawn)
			}
		}
	}
}
