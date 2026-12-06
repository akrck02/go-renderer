package scene

import (
	"testing"

	"github.com/akrck02/go-renderer/graphics"
)

// A program may write scene.Scene{} instead of scene.New(): its zero environment must light the
// scene as the default one does, not draw everything black.
func TestAZeroEnvironmentIsLitAsTheDefaultOne(test *testing.T) {
	if zero, defaults := (Environment{}).Daylight(), DefaultEnvironment().Daylight(); zero != defaults {
		test.Fatalf("a zero environment's light is %+v; the default one's is %+v", zero, defaults)
	}
}

// A light a program set, however dark, is its own: a dim moon over a night scene stays dim.
func TestADimLightIsKeptAsItIs(test *testing.T) {
	dim := graphics.Vector{0.02, 0.02, 0.04, 1}
	moonlit := Environment{SunDirection: graphics.Vector{0, -1, 0, 0}, SunColor: dim, SkyZenith: dim,
		SkyHorizon: dim, GroundAmbient: dim, Ambient: 0.01, FogColor: dim}
	if kept := moonlit.EffectiveLight(); kept != moonlit {
		test.Fatalf("a dim moon became %+v", kept)
	}
}

// A literal that sets only some of the light (the sun's direction, as the viewer's sun control
// does at start) still has the default colours for the rest, not black.
func TestALightSetInPartTakesTheDefaultsForTheRest(test *testing.T) {
	sunDirection := graphics.Vector{0, 1, 0, 0}
	light, defaults := Environment{SunDirection: sunDirection}.EffectiveLight(), DefaultEnvironment()
	want := Environment{SunDirection: sunDirection, SunColor: defaults.SunColor, SkyZenith: defaults.SkyZenith,
		SkyHorizon: defaults.SkyHorizon, GroundAmbient: defaults.GroundAmbient, Ambient: defaults.Ambient,
		FogColor: defaults.FogColor}
	if light != want {
		test.Fatalf("a light with only its sun's direction set is %+v", light)
	}
}

// The light is worked out every frame, which must not allocate.
func TestTheEffectiveLightAllocatesNothing(test *testing.T) {
	var zero Environment
	if allocations := testing.AllocsPerRun(10, func() { zero.EffectiveLight() }); allocations != 0 {
		test.Fatalf("EffectiveLight allocates %v times", allocations)
	}
}
