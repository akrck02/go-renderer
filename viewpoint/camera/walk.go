package camera

import (
	"math"

	"github.com/akrck02/go-renderer/graphics"
	"github.com/akrck02/go-renderer/input"
	"github.com/akrck02/go-renderer/viewpoint"
)

// Walk is a first-person controller that stays on the ground. WASD or the up and down arrows move,
// and the left and right arrows turn. The mouse looks around while the left or right button is
// held, or always when the cursor is locked. Shift runs.
type Walk struct {
	X, Z          float32
	Yaw           float64 // radians; 0 looks towards -Z
	Pitch         float64 // radians; positive looks up
	EyeHeight     float32
	Speed         float32 // world units per second
	RunFactor     float32
	LookSpeed     float64 // radians per cursor unit
	Ground        GroundFunc
	Blocked       func(x, z float32) bool // optional: true where the walker cannot go (a wall, a cliff, wherever the program says); a walker already there walks freely
	VerticalScale float32                 // 0 = 1
}

// WalkPitchLimitRadians is how far a walker looks up or down: a little short of straight, where
// the view's up would turn over.
const WalkPitchLimitRadians = 1.3

// NewWalk returns a walker at (x, z) with defaults for the given eye height and walking speed.
func NewWalk(x, z, eyeHeight, speed float32) *Walk {
	return &Walk{X: x, Z: z, EyeHeight: eyeHeight, Speed: speed, RunFactor: 4, LookSpeed: 0.004}
}

// Update applies this frame's input and places the camera at eye height.
func (walk *Walk) Update(state *input.State, seconds float64, camera *viewpoint.Lens) {
	seconds = viewpoint.UsableSeconds(seconds)
	if state != nil {
		walk.look(state)
		walk.turnWithArrows(state, seconds)
		walk.move(state, seconds)
		stickX, stickY := finiteStick(state.Stick())
		walk.Steer(float32(stickY), float32(stickX), seconds) // the stick walks, as on a phone's screen
	}
	walk.Yaw = wrapAngle(walk.Yaw)
	eye := graphics.Vector{walk.X, walk.groundUnderFeet() + walk.EyeHeight, walk.Z, 1}
	camera.Position = eye
	camera.Up = graphics.Vector{0, 1, 0, 0}
	*camera = camera.Facing(walk.viewDirection())
}

func isLooking(state *input.State) bool {
	return state.CursorLocked() || state.Button(input.MouseLeft) || state.Button(input.MouseRight)
}

func (walk *Walk) look(state *input.State) {
	if !isLooking(state) {
		return
	}
	walk.Turn(finitePointer(state.CursorDeltaX, state.CursorDeltaY))
}

func (walk *Walk) turnWithArrows(state *input.State, seconds float64) {
	walk.Yaw += state.KeyAxis(input.KeyLeft, input.KeyRight) * arrowTurnRadiansPerSecond * seconds
}

// movementIntent is the forward and sideways movement the held keys ask for, -1, 0 or 1 each.
func movementIntent(state *input.State) (forward, sideways float32) {
	if state.Down(input.KeyW) || state.Down(input.KeyUp) {
		forward++
	}
	if state.Down(input.KeyS) || state.Down(input.KeyDown) {
		forward--
	}
	return forward, float32(state.KeyAxis(input.KeyA, input.KeyD))
}

func (walk *Walk) move(state *input.State, seconds float64) {
	forward, sideways := movementIntent(state)
	if forward == 0 && sideways == 0 {
		return
	}
	distance := walk.Speed * float32(seconds)
	if state.Down(input.KeyShift) {
		distance *= walk.RunFactor
	}
	walk.step(forward, sideways, distance)
}

// Steer walks as a stick on a phone's screen says: forward and sideways from -1 to 1 (right and
// ahead positive), at the walking speed. Call it before Update.
func (walk *Walk) Steer(forward, sideways float32, seconds float64) {
	if forward == 0 && sideways == 0 {
		return
	}
	walk.step(forward, sideways, walk.Speed*float32(viewpoint.UsableSeconds(seconds)))
}

// Turn looks around by a finger's movement, in layout pixels: right turns right, down looks down.
func (walk *Walk) Turn(deltaX, deltaY float64) {
	walk.Yaw += deltaX * walk.LookSpeed
	walk.Pitch = clamp(walk.Pitch-deltaY*walk.LookSpeed, -WalkPitchLimitRadians, WalkPitchLimitRadians)
}

// step moves by a distance along forward and sideways amounts, unless it would go into a blocked
// place from a free one. Amounts longer than one together, keys held or a stick pushed into a
// corner, are shortened to one, so walking diagonally is no faster than straight ahead.
func (walk *Walk) step(forward, sideways, distance float32) {
	if length := float32(math.Hypot(float64(forward), float64(sideways))); length > 1 {
		forward, sideways = forward/length, sideways/length
	}
	aheadX, aheadZ := HeadingDirection(walk.Yaw)
	rightX, rightZ := float32(-aheadZ), float32(aheadX)
	nextX := walk.X + (float32(aheadX)*forward+rightX*sideways)*distance
	nextZ := walk.Z + (float32(aheadZ)*forward+rightZ*sideways)*distance
	if walk.Blocked == nil || walk.Blocked(walk.X, walk.Z) || !walk.Blocked(nextX, nextZ) { // blocked keeps a walker out, never in: a rising tide must not strand one
		walk.X, walk.Z = nextX, nextZ
	}
}

// groundUnderFeet samples a small footprint so the eye never dips below a slope between samples.
// Where no sample finds ground, the walker stands at height 0; ground below zero (a valley, a
// scene placed lower) is stood on like any other.
func (walk *Walk) groundUnderFeet() float32 {
	radius := walk.EyeHeight * 0.8
	highest, foundAny := float32(0), false
	for _, offset := range [][2]float32{{0, 0}, {radius, 0}, {-radius, 0}, {0, radius}, {0, -radius}} {
		height, found := walk.Ground.scaledHeight(walk.X+offset[0], walk.Z+offset[1], walk.VerticalScale)
		if found && (!foundAny || height > highest) {
			highest, foundAny = height, true
		}
	}
	return highest
}

func (walk *Walk) viewDirection() graphics.Vector {
	cosinePitch := math.Cos(walk.Pitch)
	aheadX, aheadZ := HeadingDirection(walk.Yaw)
	return graphics.Vector{float32(aheadX * cosinePitch), float32(math.Sin(walk.Pitch)), float32(aheadZ * cosinePitch), 0}
}
