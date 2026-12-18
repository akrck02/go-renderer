package nintendo3ds

import (
	"math"
	"testing"

	"github.com/akrck02/go-renderer/graphics"
	"github.com/akrck02/go-renderer/scene"
	"github.com/akrck02/go-renderer/viewpoint"
)

// Each light field left zero means the default one (scene.Environment.Effective), and opengl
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

// Thick fog makes a glow opaque, and a shading that asks for it (the water), as in the other
// backends; any other material keeps its own opacity.
func TestThickFogMakesGlowsAndShadingsThatAskOpaque(test *testing.T) {
	cases := []struct {
		name     string
		material *scene.Material
		want     float32
	}{
		{"a glow", &scene.Material{Kind: scene.GlowKind}, 1},
		{"a lit material", &scene.Material{Kind: scene.LitKind}, 0},
		{"a shading that asks", &scene.Material{Kind: scene.GlowKind, Shading: &scene.Shading{OpaqueInFog: true}}, 1},
		{"a shading that does not", &scene.Material{Kind: scene.GlowKind, Shading: &scene.Shading{}}, 0},
	}
	for _, each := range cases {
		if got := opaqueInFog(each.material); got != each.want {
			test.Errorf("%s: opaque in fog %v, want %v", each.name, got, each.want)
		}
	}
}

func TestEachMaterialKindPicksOneShading(test *testing.T) {
	cases := map[scene.MaterialKind]graphics.Vector{
		scene.LitKind:   {1, 0, 0, 0},
		scene.UnlitKind: {0, 1, 0, 0},
		scene.GlowKind:  {1, 0, 0, 0.7},
	}
	for kind, want := range cases {
		if got := materialWeights(lookOf(&scene.Material{Kind: kind}), 0.5); got != want {
			test.Errorf("kind %d: %v, want %v", kind, got, want)
		}
	}
}

// A material's own shading reaches the 3DS as its simple look: the sky sheen, whose light turns
// with the camera, is shaded on the GPU at every vertex, opaque at least as its look says, while
// a lit or unlit look is baked, as the core's kinds are.
func TestASheenMaterialIsShadedOnTheGPU(test *testing.T) {
	sheen := &scene.Material{Shading: &scene.Shading{Simple: scene.SimpleLook{Lighting: scene.SimpleSkySheen, MinimumOpacity: 0.5}}}
	look := lookOf(sheen)
	if !shadedOnTheGPU(sheen, false) {
		test.Error("a sheen material is baked, as if its light did not turn with the camera")
	}
	if weights := materialWeights(look, 0.5); weights != (graphics.Vector{0, 0, 1, 0}) {
		test.Errorf("a sheen material is weighted %v, want the sheen alone", weights)
	}
	if opacity := minimumAlpha(look); opacity != 0.5 {
		test.Errorf("a sheen material is at least %v opaque, want its look's 0.5", opacity)
	}
	unlit := &scene.Material{Kind: scene.LitKind, Shading: &scene.Shading{Simple: scene.SimpleLook{Lighting: scene.SimpleUnlit}}}
	if shadedOnTheGPU(unlit, false) || !shadedOnTheGPU(unlit, true) {
		test.Error("an unlit shading is shaded on the GPU when still, or baked when moving")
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
