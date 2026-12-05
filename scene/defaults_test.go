package scene

import "testing"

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
