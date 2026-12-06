# camera

```go
import "github.com/akrck02/go-renderer/camera"
```

Package camera is the controllers that move where a scene is seen from:
an orbit, a walker, a map, and a headset's rig walked with a pad's sticks.

Controllers are independent of the graphics backend: they read an input.State
and write a viewpoint.Lens (or move a viewpoint.Rig). A GroundFunc lets them
follow a terrain without knowing about it. The Lens itself, and the maths of
rays and rigs, are in package viewpoint, so what only draws from a Lens needs no
input. Each controller turns in an angle of its own; heading.go says which way
each one faces, in the one rule the sun and the map use too.

### Functions

| Function | |
|---|---|
| `func Aspect(width, height int) float64` | Aspect is viewpoint.Aspect. |
| `func DirectionHeading(x, z float64) float64` | DirectionHeading is the heading that faces a direction along the ground; the direction need not be of unit length. |
| `func HeadingDirection(heading float64) (x, z float64)` | HeadingDirection is the direction along the ground, x and z of unit length, a heading faces. |
| `func LensHeading(lens viewpoint.Lens) float64` | LensHeading is the way a lens looks along the ground, whichever controller placed it: from its position towards its target, its height left out. |

### Constants and variables

```go
const (
	DefaultRigWalkSpeedMetres = 1.5         // a calm walk
	DefaultRigTurnRadians     = math.Pi / 6 // twelve steps make a whole turn
)
```

Defaults of a RigWalk, used where its fields are zero.

```go
const (
	DefaultFieldOfViewRadians = viewpoint.DefaultFieldOfViewRadians
	DefaultNear               = viewpoint.DefaultNear
	DefaultFar                = viewpoint.DefaultFar
)
```

Default projection values, used where a Lens's fields are zero.

### GroundFunc

GroundFunc returns the ground height at (x, z) in world units, and false when there is no ground there.

```go
type GroundFunc func(x, z float32) (float32, bool)
```

### Lens

Lens is viewpoint.Lens. Deprecated: use viewpoint.Lens.

```go
type Lens = viewpoint.Lens
```

| Function or method | |
|---|---|
| `func CoveringLens(rig Rig, eyes []graphics.Pose, fields []graphics.FieldOfView, near, far float32) (lens Lens, aspect float32)` | CoveringLens is viewpoint.CoveringLens. |

### Map

Map looks at the ground like a map, without perspective: from straight above, with north up, or isometric, from 35.26° up and at 45° to the axes, like the drawings of a town in an atlas. A drag with the left or right button moves the map with the cursor, scroll and +/- zoom, arrows move it too, and Q and E turn it a quarter.

```go
type Map struct {
	Target        graphics.Vector
	Span          float64 // world units from the bottom to the top of the screen
	Isometric     bool
	Turns         int     // quarter turns: 0 has north up in the top view
	Distance      float64 // how far the camera stands from the target, so the whole scene is in front of it
	MinimumSpan   float64
	MaximumSpan   float64
	ZoomSpeed     float64    // fraction of the span per scroll step
	TargetLimits  [4]float32 // optional: minimum x, maximum x, minimum z, maximum z (all zero = none)
	Ground        GroundFunc
	VerticalScale float32 // scale applied to ground heights (vertical exaggeration); 0 = 1
}
```

| Function or method | |
|---|---|
| `func NewMap(target graphics.Vector, sceneSize float32) *Map` | NewMap returns a map of a scene of the given size (in world units), showing all of it. |
| `func (view *Map) Face(heading float64)` | Face turns the map by quarter turns so that the screen's top faces as near heading as it can. |
| `func (view *Map) Heading() float64` | Heading is the way the screen's top faces along the ground: north in the top view, north-east in the isometric one, a quarter turn further for each of Turns. |
| `func (view *Map) Update(state *input.State, seconds float64, camera *viewpoint.Lens)` | Update applies this frame's input and places the camera. |

### Orbit

Orbit rotates around a target: left drag rotates, right drag (or shift + left drag) pans, scroll zooms. From the keyboard, the left and right arrows rotate, up and down tilt and +/- zoom.

```go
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
```

| Function or method | |
|---|---|
| `func NewOrbit(target graphics.Vector, sceneSize float32) *Orbit` | NewOrbit returns an orbit controller with sensible defaults for a scene of the given size (in world units). |
| `func (orbit *Orbit) Face(heading float64)` | Face turns the orbit round its target so that its camera faces heading. |
| `func (orbit *Orbit) Gesture(gesture input.Gesture, windowWidth, windowHeight int)` | Gesture applies what two fingers did (input.TwoFingers), as a map does: the ground that was between the fingers stays between them while they spread (closer), turn (the view turns with them) and move together. |
| `func (orbit *Orbit) Heading() float64` | Heading is the way the orbit's camera faces along the ground. |
| `func (orbit *Orbit) Update(state *input.State, seconds float64, camera *viewpoint.Lens)` | Update applies this frame's input and places the camera. |

### Ray

Ray is viewpoint.Ray. Deprecated: use viewpoint.Ray.

```go
type Ray = viewpoint.Ray
```

| Function or method | |
|---|---|
| `func RayThrough(view Lens, width, height int, x, y float64) (Ray, bool)` | RayThrough is viewpoint.RayThrough. |

### Rig

Rig is viewpoint.Rig. Deprecated: use viewpoint.Rig.

```go
type Rig = viewpoint.Rig
```

### RigWalk

RigWalk moves a headset's rig with a pad's sticks: the left stick walks the way the head looks (flat on the ground), the right stick turns in steps around the head. The head itself is never moved by the program: a view that turns smoothly without the head turning makes many people sick, a step does not.

```go
type RigWalk struct {
	// SpeedMetres is how far a full stick walks in a second, in the room's metres (0 =
	// DefaultRigWalkSpeedMetres); a giant (Rig.Scale above 1) covers as many of its own metres.
	SpeedMetres float32
	// TurnRadians is one step of a turn (0 = DefaultRigTurnRadians).
	TurnRadians float32
	// Ground, when set, keeps the room's floor on the ground under the head.
	Ground GroundFunc

	// Has unexported fields.
}
```

| Function or method | |
|---|---|
| `func (walk *RigWalk) Face(heading float64, head graphics.Pose, rig *viewpoint.Rig)` | Face turns the room around the head, as a stick's step does, so that the head looks along heading; the player stays where they stand. |
| `func (walk *RigWalk) Heading(head graphics.Pose, rig *viewpoint.Rig) float64` | Heading is the way the head looks along the ground, in the world: the rig's turn and the head's own together (heading.go). |
| `func (walk *RigWalk) Update(state *input.State, seconds float64, head graphics.Pose, rig *viewpoint.Rig)` | Update walks and turns the rig from the input's sticks, seconds after the last update. |

### Walk

Walk is a first-person controller that stays on the ground: WASD or the up and down arrows move, the left and right arrows turn, the mouse looks around (while the left or right button is held, or always when the cursor is locked), shift runs.

```go
type Walk struct {
	X, Z          float32
	Yaw           float64 // radians; 0 looks towards -Z
	Pitch         float64 // radians; positive looks up
	EyeHeight     float32
	Speed         float32 // world units per second
	RunFactor     float32
	LookSpeed     float64 // radians per cursor unit
	Ground        GroundFunc
	Blocked       func(x, z float32) bool // optional: true where the walker cannot go (water, walls)
	VerticalScale float32                 // 0 = 1
}
```

| Function or method | |
|---|---|
| `func NewWalk(x, z, eyeHeight, speed float32) *Walk` | NewWalk returns a walker at (x, z) with defaults for the given eye height and walking speed. |
| `func (walk *Walk) Face(heading float64)` | Face turns the walker to face heading, keeping how far it looks up or down. |
| `func (walk *Walk) Heading() float64` | Heading is the way the walker faces along the ground: its Yaw is already a heading. |
| `func (walk *Walk) Steer(forward, sideways float32, seconds float64)` | Steer walks as a stick on a phone's screen says: forward and sideways from -1 to 1 (right and ahead positive), at the walking speed. |
| `func (walk *Walk) Turn(deltaX, deltaY float64)` | Turn looks around by a finger's movement, in layout pixels: right turns right, down looks down. |
| `func (walk *Walk) Update(state *input.State, seconds float64, camera *viewpoint.Lens)` | Update applies this frame's input and places the camera at eye height. |

---

[← Reference](0-packages.md) · generated from the doc comments by `generate.py`
