package viewer

import (
	"testing"

	"github.com/akrck02/go-renderer/scene"
)

// The map lifts the fog only while it is shown.
func TestLeavingTheMapBringsBackTheFogItLifted(test *testing.T) {
	environment := scene.Environment{FogNear: 10, FogFar: 50}
	control := newFogControl(&environment)

	control.liftForMap(&environment)
	if environment.FogFar != 0 {
		test.Fatalf("on the map the fog ends at %v, want no fog", environment.FogFar)
	}
	control.restoreAfterMap(&environment)
	if environment.FogNear != 10 || environment.FogFar != 50 {
		test.Errorf("after the map the fog is %v to %v, want 10 to 50", environment.FogNear, environment.FogFar)
	}
}

// F in a scene without fog must still show some, sized to the scene.
func TestFogTurnedOnInASceneWithoutFogFitsTheSceneSize(test *testing.T) {
	environment := scene.Environment{}
	control := newFogControl(&environment)

	control.toggle(&environment, 100)
	if environment.FogNear != 100*defaultFogNearPerSize || environment.FogFar != 100*defaultFogFarPerSize {
		test.Errorf("the fog is %v to %v, want %v to %v", environment.FogNear, environment.FogFar,
			100*defaultFogNearPerSize, 100*defaultFogFarPerSize)
	}
	control.toggle(&environment, 100)
	if environment.FogFar != 0 {
		test.Errorf("a second F leaves the fog ending at %v, want no fog", environment.FogFar)
	}
}

// Fog turned on while on the map is the person's choice: leaving the map keeps it rather than
// putting back the fog from before.
func TestFogTurnedOnOnTheMapIsKeptAfterIt(test *testing.T) {
	environment := scene.Environment{FogNear: 10, FogFar: 50}
	control := newFogControl(&environment)

	control.liftForMap(&environment)
	environment.FogNear, environment.FogFar = 20, 80
	control.restoreAfterMap(&environment)
	if environment.FogNear != 20 || environment.FogFar != 80 {
		test.Errorf("after the map the fog is %v to %v, want the 20 to 80 turned on there", environment.FogNear, environment.FogFar)
	}
}
