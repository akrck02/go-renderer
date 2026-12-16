package viewer

import (
	"math"

	"github.com/akrck02/go-renderer/graphics"
	"github.com/akrck02/go-renderer/input"
	"github.com/akrck02/go-renderer/scene"
	"github.com/akrck02/go-renderer/viewpoint"
	"github.com/akrck02/go-renderer/viewpoint/camera"
)

// cameraModes are the session's three ways of looking at the scene (the orbit, walking and the
// map) and which one is in use: each keeps its place while another is shown, and switching hands
// the place over, so the map opens where the orbit looked and the walker starts where it stood.
type cameraModes struct {
	orbit      *camera.Orbit
	walk       *camera.Walk
	mapView    *camera.Map
	walking    bool
	onMap      bool       // showing the map (top or isometric view) instead of the orbit
	walkLimits [2]float32 // slowest and fastest walking speed [ and ] reach
	savedScale float32    // vertical exaggeration to restore when leaving walk mode
	sceneSize  float32
}

// newCameraModes fits the three cameras to a scene whose middle is center and whose size is size.
func newCameraModes(world *scene.Scene, center graphics.Vector, size float32) cameraModes {
	walk := newWalkFor(world, center, size)
	return cameraModes{orbit: newOrbitFor(world, center, size), walk: walk, mapView: newMapFor(world, center, size),
		walkLimits: walkingSpeedLimits(size, walk.Speed), sceneSize: size}
}

func newOrbitFor(world *scene.Scene, center graphics.Vector, size float32) *camera.Orbit {
	orbit := camera.NewOrbit(center, size*1.1)
	orbit.MaximumDistance = float64(size) * 3
	orbit.Ground = world.GroundHeight
	return orbit
}

func newMapFor(world *scene.Scene, center graphics.Vector, size float32) *camera.Map {
	view := camera.NewMap(center, size*1.05)
	view.Ground = world.GroundHeight
	return view
}

func newWalkFor(world *scene.Scene, center graphics.Vector, size float32) *camera.Walk {
	walk := camera.NewWalk(center[0], center[2], size*0.00004, size*0.00075)
	walk.Ground = world.GroundHeight
	walk.Blocked = func(x, z float32) bool { return isUnderWater(world, x, z) }
	return walk
}

// blockedWhereTheProgramSays stops the walker where a program's Blocked says, and wherever there
// is no ground.
func blockedWhereTheProgramSays(world *scene.Scene, blocked func(x, z float32) bool) func(x, z float32) bool {
	return func(x, z float32) bool {
		_, found := world.GroundHeight(x, z)
		return !found || blocked(x, z)
	}
}

// isUnderWater reports whether a point has no ground or lies below the water level.
// TODO(akrck02): the default until the water package tells the viewer where the sea is through
// Options.Blocked (proposal 7, T14); then the default is only "no ground".
func isUnderWater(world *scene.Scene, x, z float32) bool {
	height, found := world.GroundHeight(x, z)
	if !found {
		return true
	}
	return world.Environment.Water != nil && height <= world.Environment.Water.LevelAt(x, z)
}

// walkingSpeedLimits keeps [ and ] within a range around both the scene's size and the speed walking starts at, so
// a scene measured in large units (a few hundred metres in kilometres) can still be walked at a person's pace.
func walkingSpeedLimits(sceneSize, start float32) [2]float32 {
	return [2]float32{min(sceneSize*0.00002, start/20), max(sceneSize*0.02, start*20)}
}

// move lets the camera of the current mode follow the input.
func (modes *cameraModes) move(lens *viewpoint.Lens, state *input.State, seconds float64) {
	if modes.onMap {
		modes.mapView.Update(state, seconds, lens)
		return
	}
	lens.OrthographicHeight = 0
	lens.Far = modes.sceneSize * 12
	if modes.walking {
		modes.walk.Update(state, seconds, lens)
		lens.Near = modes.walk.EyeHeight * 0.1
	} else {
		modes.orbit.Update(state, seconds, lens)
		lens.Near = float32(math.Max(float64(modes.sceneSize)*0.00002, modes.orbit.Distance*0.002))
	}
}

// toggleWalking switches between the orbit camera and walking; walking uses true heights.
func (modes *cameraModes) toggleWalking(environment *scene.Environment) {
	modes.walking = !modes.walking
	if !modes.walking {
		// the orbit looks where the walker stands, the way it faced; its target's height is the
		// orbit's own to find on the ground, never below zero
		environment.VerticalScale = modes.savedScale
		modes.orbit.Target[0], modes.orbit.Target[2] = modes.walk.X, modes.walk.Z
		modes.orbit.Face(modes.walk.Heading())
		return
	}
	modes.savedScale = environment.Effective().VerticalScale
	environment.VerticalScale = 1
	modes.walk.X, modes.walk.Z = modes.orbit.Target[0], modes.orbit.Target[2]
	modes.walk.Face(modes.orbit.Heading())
}

// enterMap shows the map centred where the orbit looks, seen from above or isometric; it tells
// whether the map was opened now, not only turned.
func (modes *cameraModes) enterMap(isometric bool) bool {
	if modes.onMap {
		modes.mapView.Isometric = isometric
		return false
	}
	modes.onMap, modes.mapView.Isometric = true, isometric
	modes.mapView.Target = modes.orbit.Target
	return true
}

// leaveMap goes back to the orbit, centred where the map was and facing the way the screen's top
// faced on it; it tells whether the map was shown.
func (modes *cameraModes) leaveMap() bool {
	if !modes.onMap {
		return false
	}
	modes.onMap = false
	modes.orbit.Target[0], modes.orbit.Target[2] = modes.mapView.Target[0], modes.mapView.Target[2]
	modes.orbit.Face(modes.mapView.Heading())
	return true
}

// placeWalker applies the walking options: where the walker faces, looks and how tall it is.
func (modes *cameraModes) placeWalker(options Start) {
	if !math.IsNaN(options.HeadingDegrees) {
		modes.walk.Face(options.HeadingDegrees * math.Pi / 180)
	}
	modes.walk.Pitch = options.PitchDegrees * math.Pi / 180
	if options.EyeHeight > 0 {
		modes.walk.EyeHeight = float32(options.EyeHeight)
	}
	if options.WalkSpeed > 0 {
		modes.walk.Speed = float32(options.WalkSpeed)
	}
	modes.walkLimits = walkingSpeedLimits(modes.sceneSize, modes.walk.Speed)
}

// followVerticalScale tells the cameras the current exaggeration so they follow the drawn ground.
func (modes *cameraModes) followVerticalScale(scale float32) {
	modes.orbit.VerticalScale, modes.walk.VerticalScale, modes.mapView.VerticalScale = scale, scale, scale
}
