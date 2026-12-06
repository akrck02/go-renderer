package viewer

import "github.com/akrck02/go-renderer/scene"

// Where F puts the fog in a scene that has none, as multiples of the scene's size.
const (
	defaultFogNearPerSize = 1.1
	defaultFogFarPerSize  = 3
)

// fogControl turns the scene's fog off and on (F) and lifts it while the map is shown. It
// remembers the scene's own fog, to bring it back, and the fog the map lifted.
type fogControl struct {
	sceneNear, sceneFar float32    // the fog the scene came with; 0, 0 = none
	beforeMap           [2]float32 // fog near and far to restore when leaving the map
}

// newFogControl remembers the scene's own fog.
func newFogControl(environment *scene.Environment) fogControl {
	return fogControl{sceneNear: environment.FogNear, sceneFar: environment.FogFar}
}

// toggle clears the fog, or brings back the scene's own; a scene without fog gets one that fits
// its size.
func (control *fogControl) toggle(environment *scene.Environment, sceneSize float32) {
	if environment.FogFar > 0 {
		environment.FogNear, environment.FogFar = 0, 0
		return
	}
	environment.FogNear, environment.FogFar = control.sceneNear, control.sceneFar
	if environment.FogFar == 0 {
		environment.FogNear, environment.FogFar = sceneSize*defaultFogNearPerSize, sceneSize*defaultFogFarPerSize
	}
}

// liftForMap clears the fog: seen from high above without perspective, it would hide the whole map.
func (control *fogControl) liftForMap(environment *scene.Environment) {
	control.beforeMap = [2]float32{environment.FogNear, environment.FogFar}
	environment.FogNear, environment.FogFar = 0, 0
}

// restoreAfterMap brings back the fog the map lifted, unless F turned one on meanwhile.
func (control *fogControl) restoreAfterMap(environment *scene.Environment) {
	if environment.FogFar == 0 {
		environment.FogNear, environment.FogFar = control.beforeMap[0], control.beforeMap[1]
	}
}
