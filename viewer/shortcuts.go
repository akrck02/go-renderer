package viewer

// The viewer's keys: what each shortcut changes (the camera, the map, the walking speed, the
// vertical scale); the cameras themselves are in cameras.go and the sun in sun.go.

import (
	"fmt"
	"math"

	"github.com/akrck02/go-renderer/graphics"
	"github.com/akrck02/go-renderer/input"
)

// handleShortcuts answers the keys the package comment lists, for one step of seconds.
func (session *viewer) handleShortcuts(state *input.State, seconds float64) {
	environment := &session.world.Environment
	if state.Pressed(input.KeyTab) {
		session.leaveMap()
		session.cameras.toggleWalking(&session.world.Environment)
	}
	if state.Pressed(input.KeyM) {
		session.switchMapView()
	}
	if state.Pressed(input.KeyF) {
		session.fog.toggle(environment, session.sceneSize)
	}
	if state.Pressed(input.KeyO) {
		session.shadowsEnabled = !session.shadowsEnabled
	}
	if state.Pressed(input.KeyN) {
		session.sun.toggleNight(environment)
	}
	session.adjustWalkingSpeed(state)
	session.sun.steer(environment, state, seconds)
	session.adjustVerticalScale(state, seconds)
}

// switchMapView goes from the orbit (or walking) to the map seen from straight above, then to the
// isometric view, then back to the orbit.
func (session *viewer) switchMapView() {
	switch {
	case !session.cameras.onMap:
		if session.cameras.walking {
			session.cameras.toggleWalking(&session.world.Environment)
		}
		session.enterMap(false)
	case !session.cameras.mapView.Isometric:
		session.cameras.mapView.Isometric = true
	default:
		session.leaveMap()
	}
}

// enterMap shows the map centred where the orbit looks. Fog is lifted: seen from high above
// without perspective, it would hide the whole map.
func (session *viewer) enterMap(isometric bool) {
	if session.cameras.enterMap(isometric) {
		session.fog.liftForMap(&session.world.Environment)
	}
}

// leaveMap goes back to the orbit, centred where the map was, with the fog it had.
func (session *viewer) leaveMap() {
	if session.cameras.leaveMap() {
		session.fog.restoreAfterMap(&session.world.Environment)
	}
}

// adjustWalkingSpeed makes walking faster with ] and slower with [, by a factor of 1.5 per press.
func (session *viewer) adjustWalkingSpeed(state *input.State) {
	factor := float32(1)
	if state.Pressed(input.KeyRightBracket) {
		factor = 1.5
	}
	if state.Pressed(input.KeyLeftBracket) {
		factor = 1 / 1.5
	}
	if factor == 1 {
		return
	}
	walk := session.cameras.walk
	walk.Speed = min(max(walk.Speed*factor, session.cameras.walkLimits[0]), session.cameras.walkLimits[1])
	notice := fmt.Sprintf("Walking at %.4g units a second (shift: ×%.0f)", walk.Speed, walk.RunFactor)
	session.world.Overlay.AddNotice(walkingIcon, notice, graphics.Vector{})
}

// The range X and Z move the vertical exaggeration within. A program may set any other scale:
// the keys never pull it into the range, they only stop at its ends when they move it.
const (
	smallestKeyedVerticalScale = 1
	largestKeyedVerticalScale  = 8
)

// adjustVerticalScale grows the exaggeration while X is held and shrinks it while Z is, by e
// times a second, up to the keys' range; a scale already past an end is left where it is.
func (session *viewer) adjustVerticalScale(state *input.State, seconds float64) {
	growing, shrinking := state.Down(input.KeyX), state.Down(input.KeyZ)
	if session.cameras.walking || growing == shrinking {
		return
	}
	environment := &session.world.Environment
	scale := float64(environment.EffectiveVerticalScale())
	if growing {
		scale = math.Max(scale, math.Min(largestKeyedVerticalScale, scale*math.Exp(seconds)))
	} else {
		scale = math.Min(scale, math.Max(smallestKeyedVerticalScale, scale*math.Exp(-seconds)))
	}
	environment.VerticalScale = float32(scale)
}
