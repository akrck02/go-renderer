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

// A light a program set, however dark (a night with only a dim moon-blue ambient), is its own:
// only a light left wholly unset takes the defaults.
func TestALightWithAnyFieldSetIsKeptAsItIs(test *testing.T) {
	dark := Environment{GroundAmbient: graphics.Vector{0.01, 0.01, 0.02, 1}}
	if kept := dark.EffectiveLight(); kept != dark {
		test.Fatalf("a dark light became %+v", kept)
	}
}

// The light is worked out every frame, which must not allocate.
func TestTheEffectiveLightAllocatesNothing(test *testing.T) {
	var zero Environment
	if allocations := testing.AllocsPerRun(10, func() { zero.EffectiveLight() }); allocations != 0 {
		test.Fatalf("EffectiveLight allocates %v times", allocations)
	}
}
