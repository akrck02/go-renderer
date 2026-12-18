package camera

import (
	"math"

	"github.com/akrck02/go-renderer/graphics"
	"github.com/akrck02/go-renderer/input"
	"github.com/akrck02/go-renderer/viewpoint"
)

// Orbit rotates around a target: left drag rotates, right drag (or shift + left drag) pans,
// scroll zooms. From the keyboard, the left and right arrows rotate, up and down tilt and +/- zoom.
type Orbit struct {
	Target          graphics.Vector
	Distance        float64
	Yaw             float64 // radians around the vertical axis
	Pitch           float64 // radians; 0 looks from the horizon, pi/2 from straight above
	MinimumDistance float64
	MaximumDistance float64
	RotationSpeed   float64 // radians per cursor unit
	ZoomSpeed       float64 // fraction of the distance per scroll step
	Ground          GroundFunc
	GroundClearance float32    // minimum camera height above the ground
	TargetLimits    [4]float32 // optional: minimum x, maximum x, minimum z, maximum z (all zero = none)
	VerticalScale   float32    // scale applied to ground heights (vertical exaggeration); 0 = 1
}

// The orbit's defaults: where it starts looking from and how fast it answers.
const (
	orbitStartYawRadians      = 0.4
	orbitStartPitchRadians    = 0.95
	orbitClosestToScene       = 0.002  // the closest distance, as a fraction of the scene
	orbitFarthestToScene      = 3      // the farthest distance, in scene sizes
	orbitRadiansPerCursorUnit = 0.006  // a drag turns the camera this much per cursor unit
	orbitZoomPerScrollStep    = 0.12   // the fraction of the distance one scroll step zooms
	orbitGroundClearanceScene = 0.0005 // how high above the ground the camera keeps, as a fraction of the scene
)

// NewOrbit returns an orbit controller with sensible defaults for a scene of the given size (in
// world units).
func NewOrbit(target graphics.Vector, sceneSize float32) *Orbit {
	size := float64(sceneSize)
	return &Orbit{
		Target: target, Distance: size, Yaw: orbitStartYawRadians, Pitch: orbitStartPitchRadians,
		MinimumDistance: size * orbitClosestToScene, MaximumDistance: size * orbitFarthestToScene,
		RotationSpeed: orbitRadiansPerCursorUnit, ZoomSpeed: orbitZoomPerScrollStep,
		GroundClearance: sceneSize * orbitGroundClearanceScene,
	}
}

// Update applies this frame's input and places the camera.
func (orbit *Orbit) Update(state *input.State, seconds float64, camera *viewpoint.Lens) {
	seconds = viewpoint.UsableSeconds(seconds)
	if state != nil {
		orbit.applyMouse(state)
		orbit.applyKeyboard(state, seconds)
		orbit.applyStick(state, seconds)
	}
	orbit.clampAngleAndDistance()
	orbit.Target = targetOnGround(orbit.Target, orbit.TargetLimits, orbit.Ground, orbit.VerticalScale)
	camera.Position = orbit.cameraPositionAboveGround()
	camera.Target = orbit.Target
	camera.Focus = 0 // it looks at its Target
	camera.Up = graphics.Vector{0, 1, 0, 0}
}

// Gesture applies what two fingers did (input.TwoFingers), as a map does: the ground that was
// between the fingers stays between them while they spread (closer), turn (the view turns with
// them) and move together. Call it before Update, which places the camera.
func (orbit *Orbit) Gesture(gesture input.Gesture, windowWidth, windowHeight int) {
	if !isFiniteGesture(gesture) {
		return // fingers read at NaN or infinity for a frame: the camera stays where it was
	}
	halfWidth, halfHeight := float64(windowWidth)/2, float64(windowHeight)/2
	// the fingers' middle before, from the window's middle, and the ground under it
	beforeX, beforeY := gesture.CenterX-gesture.PanX-halfWidth, gesture.CenterY-gesture.PanY-halfHeight
	underX, underZ := orbit.groundOffset(beforeX, beforeY, windowHeight)
	anchorX, anchorZ := float64(orbit.Target[0])+underX, float64(orbit.Target[2])+underZ
	// turning the fingers counterclockwise turns the ground counterclockwise on screen, which is the
	// camera going round the other way
	orbit.Yaw -= gesture.Turn
	if gesture.Spread > 0 {
		orbit.Distance /= gesture.Spread
	}
	// the target goes where that ground is under the fingers' middle now (exact across the screen,
	// close enough up and down, where perspective stretches the ground)
	afterX, afterZ := orbit.groundOffset(gesture.CenterX-halfWidth, gesture.CenterY-halfHeight, windowHeight)
	x, z := float32(anchorX-afterX), float32(anchorZ-afterZ)
	if isFiniteOnGround(x, z) { // fingers read at 1e300 would send the target past float32's range
		orbit.Target[0], orbit.Target[2] = x, z
	}
}

// isFiniteGesture tells whether every part of a gesture is a number.
func isFiniteGesture(gesture input.Gesture) bool {
	for _, value := range []float64{gesture.Spread, gesture.Turn, gesture.PanX, gesture.PanY, gesture.CenterX, gesture.CenterY} {
		if !isFinite(value) {
			return false
		}
	}
	return true
}

// groundOffset is where the ground is, from the target, at a point of the window given from its
// middle in layout pixels: right is the camera's right, down is towards the camera.
func (orbit *Orbit) groundOffset(screenX, screenY float64, windowHeight int) (x, z float64) {
	worldPerCursorUnit := orbit.Distance / math.Max(float64(windowHeight), 1) * 0.9
	forwardX, forwardZ := HeadingDirection(orbit.Heading())
	rightX, rightZ := -forwardZ, forwardX
	return (screenX*rightX - screenY*forwardX) * worldPerCursorUnit, (screenX*rightZ - screenY*forwardZ) * worldPerCursorUnit
}

func isPanning(state *input.State) bool {
	return state.Button(input.MouseRight) || (state.Button(input.MouseLeft) && state.Down(input.KeyShift))
}

func (orbit *Orbit) applyMouse(state *input.State) {
	deltaX, deltaY := finitePointer(state.CursorDeltaX, state.CursorDeltaY)
	if isPanning(state) {
		orbit.pan(deltaX, deltaY, state.WindowHeight)
	} else if state.Button(input.MouseLeft) {
		orbit.Yaw -= deltaX * orbit.RotationSpeed
		orbit.Pitch += deltaY * orbit.RotationSpeed * 0.8
	}
	orbit.Distance *= math.Exp(-finiteScroll(state.ScrollDelta) * orbit.ZoomSpeed)
}

// pan moves the target on the ground plane so that the scene follows the cursor.
func (orbit *Orbit) pan(deltaX, deltaY float64, windowHeight int) {
	underX, underZ := orbit.groundOffset(deltaX, deltaY, windowHeight)
	x, z := orbit.Target[0]-float32(underX), orbit.Target[2]-float32(underZ)
	if isFiniteOnGround(x, z) {
		orbit.Target[0], orbit.Target[2] = x, z
	}
}

func (orbit *Orbit) applyKeyboard(state *input.State, seconds float64) {
	angleStep := arrowTurnRadiansPerSecond * seconds
	orbit.Yaw -= state.KeyAxis(input.KeyLeft, input.KeyRight) * angleStep
	orbit.Pitch += state.KeyAxis(input.KeyDown, input.KeyUp) * angleStep
	orbit.Distance *= math.Exp(state.KeyAxis(input.KeyPlus, input.KeyMinus) * 2 * seconds)
}

// applyStick moves the target over the ground the way the stick leans, as a game moves its
// player: up goes away from the camera, right to its right, half a screen's height a second at most.
func (orbit *Orbit) applyStick(state *input.State, seconds float64) {
	stickX, stickY := finiteStick(state.Stick())
	if stickX == 0 && stickY == 0 {
		return
	}
	pixels := float64(max(state.WindowHeight, 1)) * seconds / 2
	moveX, moveZ := orbit.groundOffset(stickX*pixels, -stickY*pixels, state.WindowHeight)
	orbit.Target[0] += float32(moveX)
	orbit.Target[2] += float32(moveZ)
}

func (orbit *Orbit) clampAngleAndDistance() {
	orbit.Yaw = wrapAngle(orbit.Yaw)
	orbit.Pitch = clamp(orbit.Pitch, 0.02, 1.55)
	orbit.Distance = clamp(orbit.Distance, orbit.MinimumDistance, orbit.MaximumDistance)
}

func (orbit *Orbit) cameraPositionAboveGround() graphics.Vector {
	cosinePitch, sinePitch := math.Cos(orbit.Pitch), math.Sin(orbit.Pitch)
	position := graphics.Vector{
		orbit.Target[0] + float32(orbit.Distance*cosinePitch*math.Sin(orbit.Yaw)),
		orbit.Target[1] + float32(orbit.Distance*sinePitch),
		orbit.Target[2] + float32(orbit.Distance*cosinePitch*math.Cos(orbit.Yaw)),
		1,
	}
	if height, found := orbit.Ground.scaledHeight(position[0], position[2], orbit.VerticalScale); found {
		lowest := height + orbit.GroundClearance
		position[1] = float32(math.Max(float64(position[1]), float64(lowest)))
	}
	return position
}
