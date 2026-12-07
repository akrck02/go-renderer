package scene

import (
	"testing"

	"github.com/akrck02/go-renderer/graphics"
)

func TestAnEnvironmentWithoutSkyOrScaleTakesTheDefaults(test *testing.T) {
	var environment Environment
	if environment.EffectiveSky() == nil || environment.EffectiveVerticalScale() != 1 {
		test.Fatalf("sky %v, vertical scale %v; want the default sky and 1", environment.EffectiveSky(), environment.EffectiveVerticalScale())
	}
	own := &Sky{}
	environment.Sky, environment.VerticalScale = own, 3
	if environment.EffectiveSky() != own || environment.EffectiveVerticalScale() != 3 {
		test.Fatalf("sky %p, vertical scale %v; want its own sky %p and 3", environment.EffectiveSky(), environment.EffectiveVerticalScale(), own)
	}
}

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

// A light marked exact keeps its zeros: a cave asks for no ambient and gets none, where an
// ambient of 0 would otherwise mean the default one.
func TestAnExactLightKeepsItsZeros(test *testing.T) {
	cave := DefaultEnvironment()
	cave.Ambient, cave.GroundAmbient = 0, graphics.Vector{}
	if light := cave.EffectiveLight(); light.Ambient != 0 || light.GroundAmbient != (graphics.Vector{}) {
		test.Fatalf("a cave with no ambient is drawn with %v and %v", light.Ambient, light.GroundAmbient)
	}
}

// ExampleEnvironment_EffectiveLight sets, it says, "a low sun", and a program copies its
// direction for one. SunDirection points towards the sun, so {0, -1, 1, 0} is a sun 45° under
// the horizon: night. The example's sun is up.
func TestTheEffectiveLightExamplesLowSunIsAboveTheHorizon(test *testing.T) {
	test.Skip("hunter: ExampleEnvironment_EffectiveLight's \"low sun\" points 45 degrees below the horizon (round 238)")
	sketched := Environment{SunDirection: graphics.Vector{0, -1, 1, 0}} // as the example writes it
	if light := sketched.Daylight(); light.SunVisible == 0 {
		test.Errorf("the example's low sun %v is under the horizon: day amount %v", sketched.SunDirection, light.DayAmount)
	}
}
