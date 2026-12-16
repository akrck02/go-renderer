package scene

import (
	"math"
	"testing"

	"github.com/akrck02/go-renderer/graphics"
)

func TestAnEnvironmentWithoutSkyOrScaleTakesTheDefaults(test *testing.T) {
	var environment Environment
	if environment.Effective().Sky == nil || environment.Effective().VerticalScale != 1 {
		test.Fatalf("sky %v, vertical scale %v; want the default sky and 1", environment.Effective().Sky, environment.Effective().VerticalScale)
	}
	own := &Sky{}
	environment.Sky, environment.VerticalScale = own, 3
	if environment.Effective().Sky != own || environment.Effective().VerticalScale != 3 {
		test.Fatalf("sky %p, vertical scale %v; want its own sky %p and 3", environment.Effective().Sky, environment.Effective().VerticalScale, own)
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
	if kept := moonlit.Effective(); lightOf(kept) != lightOf(moonlit) {
		test.Fatalf("a dim moon became %+v", lightOf(kept))
	}
}

// A literal that sets only some of the light (the sun's direction, as the viewer's sun control
// does at start) still has the default colours for the rest, not black.
func TestALightSetInPartTakesTheDefaultsForTheRest(test *testing.T) {
	sunDirection := graphics.Vector{0, 1, 0, 0}
	light, defaults := Environment{SunDirection: sunDirection}.Effective(), DefaultEnvironment()
	want := Environment{SunDirection: sunDirection, SunColor: defaults.SunColor, SkyZenith: defaults.SkyZenith,
		SkyHorizon: defaults.SkyHorizon, GroundAmbient: defaults.GroundAmbient, Ambient: defaults.Ambient,
		FogColor: defaults.FogColor}
	if lightOf(light) != lightOf(want) {
		test.Fatalf("a light with only its sun's direction set is %+v", lightOf(light))
	}
}

// lightOf is an environment's light fields alone, the ones ExactLight speaks of.
func lightOf(environment Environment) Environment {
	return Environment{SunDirection: environment.SunDirection, SunColor: environment.SunColor,
		SkyZenith: environment.SkyZenith, SkyHorizon: environment.SkyHorizon, GroundAmbient: environment.GroundAmbient,
		Ambient: environment.Ambient, FogColor: environment.FogColor}
}

// The light is worked out every frame, which must not allocate.
func TestTheEffectiveEnvironmentAllocatesNothing(test *testing.T) {
	var zero Environment
	if allocations := testing.AllocsPerRun(10, func() { zero.Effective() }); allocations != 0 {
		test.Fatalf("Effective allocates %v times", allocations)
	}
}

// A light marked exact keeps its zeros: a cave asks for no ambient and gets none, where an
// ambient of 0 would otherwise mean the default one.
func TestAnExactLightKeepsItsZeros(test *testing.T) {
	cave := DefaultEnvironment()
	cave.Ambient, cave.GroundAmbient = 0, graphics.Vector{}
	if light := cave.Effective(); light.Ambient != 0 || light.GroundAmbient != (graphics.Vector{}) {
		test.Fatalf("a cave with no ambient is drawn with %v and %v", light.Ambient, light.GroundAmbient)
	}
}

// ExampleEnvironment_Effective sets, it says, "a low sun", and a program copies its
// direction for one. SunDirection points towards the sun, so {0, -1, 1, 0} is a sun 45° under
// the horizon: night. The example's sun is up.
func TestTheEffectiveExamplesLowSunIsAboveTheHorizon(test *testing.T) {
	sketched := Environment{SunDirection: graphics.Vector{0, 0.3, 1, 0}} // as the example writes it
	if light := sketched.Daylight(); light.SunVisible == 0 {
		test.Errorf("the example's low sun %v is under the horizon: day amount %v", sketched.SunDirection, light.DayAmount)
	}
}

// Water left with zero lengths and depths takes each default its field's comment names, in
// chain from the size; a length or depth it sets is kept, and one below zero counts as unset.
func TestWaterTakesTheDefaultOfEachLengthAndDepthLeftZero(test *testing.T) {
	derived := (&Water{Size: 4000}).Effective()
	if derived.WaveLength != 2 || derived.FloorDepth != 8 || derived.ColorDepth != 1 || derived.ShoreFade != 0.05 {
		test.Errorf("water 4000 wide: wave %v, floor %v, colour %v, shore %v; want 2, 8, 1 and 0.05",
			derived.WaveLength, derived.FloorDepth, derived.ColorDepth, derived.ShoreFade)
	}
	set := Water{Size: 4000, WaveLength: 3, FloorDepth: -1, ColorDepth: 4, ShoreFade: 0.5}
	if kept := set.Effective(); kept.WaveLength != 3 || kept.FloorDepth != 8 || kept.ColorDepth != 4 || kept.ShoreFade != 0.5 {
		test.Errorf("water set in part: %+v; want its own wave, colour and shore, and the default floor", kept)
	}
}

// Hunter q, round 300: b167 (7746f7a) turned the Effective* methods' `field > 0` into
// `field <= 0`, which differ for a length that is not a number (a ratio worked out from 0/0).
// Before, such water took each default, as one left zero does; now the NaN is kept, its floor
// is drawn at no depth and WaveLengthFor gives 1 instead of Size / 2000. `!(field > 0)` keeps it.

// A water length or depth that is not a number is unset, as before b167: it takes its default.
func TestAWaterLengthThatIsNotANumberTakesItsDefault(test *testing.T) {
	test.Skip("hunter: b167 keeps a NaN water length where the Effective* methods took its default (round 300)")
	notANumber := float32(math.NaN())
	water := Water{Size: 4000, WaveLength: notANumber, FloorDepth: notANumber, ColorDepth: notANumber, ShoreFade: notANumber}
	if got := water.Effective(); got.WaveLength != 2 || got.FloorDepth != 8 || got.ColorDepth != 1 || got.ShoreFade != 0.05 {
		test.Errorf("water 4000 wide with NaN lengths: wave %v, floor %v, colour %v, shore %v; want 2, 8, 1 and 0.05, as before",
			got.WaveLength, got.FloorDepth, got.ColorDepth, got.ShoreFade)
	}
}
