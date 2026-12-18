# viewpoint

```go
import "github.com/akrck02/go-renderer/viewpoint"
```

Package viewpoint is where a scene is seen from. It holds a Lens (an eye, where
it looks, and how the view is projected) and the ray through a point of the
window. It also holds a headset's Rig, with the one lens that covers both eyes.
It is maths alone: what moves a viewpoint from input is in package camera,
so what plans or draws a frame from a Lens takes in no input.

### Functions

| Function | |
|---|---|
| `func Aspect(width, height int) float64` | Aspect returns a frame's width over its height, or 1 for a frame of no size (a minimized window): nothing is drawn into it, but the projection stays made of numbers a GPU can take. |
| `func UsableSeconds(seconds float64) float64` | UsableSeconds returns a frame's time if a camera can step by it, finite and at least 0, and 0 otherwise: a time worked out from 0/0, an overflow or a clock that went back is taken for a frame that took no time, rather than left to turn a camera's place and aim into NaN for good. |

### Constants and variables

```go
const (
	DefaultFieldOfViewRadians = math.Pi / 4
	DefaultNear               = 0.1
	DefaultFar                = 1000
)
```

Default projection values, used where a Lens's fields are zero.

### Lens

Lens is where a scene is seen from: a position looking at a target, with up saying which way is up, and how the view is projected onto the screen.

```go
type Lens struct {
	Position graphics.Vector
	Target   graphics.Vector
	Up       graphics.Vector // zero is +y (UpDirection)
	// FieldOfViewRadians is the vertical field of view; 0 is DefaultFieldOfViewRadians. It must
	// be less than π: a view of half a turn or more has no picture plane, and RayThrough gives no
	// ray through it.
	FieldOfViewRadians float32
	// Near and Far are the distances of the clipping planes; 0 is DefaultNear and DefaultFar.
	// Near must be above 0 and less than Far: with Near past Far, depth runs backwards and what
	// is far is drawn over what is near.
	Near float32
	Far  float32
	// OrthographicHeight, when above 0, makes the camera orthographic: no perspective, and this
	// many world units fit between the bottom and the top of the screen. Maps and isometric views
	// use it; 0 keeps the perspective of FieldOfViewRadians.
	OrthographicHeight float32
	// Focus is how far ahead the lens looks at what it shows, which what is sized to the view goes
	// by (a frame's shadowed region, and where it is centred); 0, or below 0, is the distance to
	// Target, the place an orbit or a map looks at. Facing sets it to 1, as its Target is no place
	// but a direction's far point.
	Focus float32
}
```

| Function or method | |
|---|---|
| `func CoveringLens(rig Rig, eyes []graphics.Pose, fields []graphics.FieldOfView, near, far float32) (lens Lens, aspect float32)` | CoveringLens is one symmetric camera that sees everything the eyes see, for planning a frame (culling, levels of detail, the order of translucent surfaces) once for all of them; aspect is the width over the height of its picture. |
| `func (camera Lens) Direction() graphics.Vector` | Direction is the unit vector the lens looks along, from Position toward Target; zero when the two are the same point. |
| `func (camera Lens) Facing(direction graphics.Vector) Lens` | Facing returns the lens looking from its Position along direction (a unit vector). |
| `func (camera Lens) FocusDistance() float32` | FocusDistance is how far ahead the lens looks at what it shows: Focus, or the distance to Target when Focus is 0 or below. |
| `func (camera Lens) IsOrthographic() bool` | IsOrthographic tells whether the camera has no perspective. |
| `func (camera Lens) Projection() (fieldOfViewRadians, near, far float32)` | Projection returns the camera's field of view (radians) and clipping planes, with the defaults where its fields are zero. |
| `func (camera Lens) ProjectionMatrix(aspect float64) graphics.Matrix` | ProjectionMatrix returns the camera's projection for OpenGL, perspective or orthographic, for a screen of this width over height. |
| `func (camera Lens) UpDirection() graphics.Vector` | UpDirection returns which way is up for the camera: Up, or where Up is zero, +y, the way a scene's ground lies flat along x and z. |
| `func (camera Lens) ViewMatrix() graphics.Matrix` | ViewMatrix returns the matrix from the world to the camera's eye, with +y up where Up is zero. |

### Ray

Ray is a half-line in the scene as it is drawn: from Origin along Direction (of length 1). Heights are drawn heights, already multiplied by the scene's vertical exaggeration.

```go
type Ray struct {
	Origin, Direction graphics.Vector
}
```

| Function or method | |
|---|---|
| `func RayThrough(view Lens, width, height int, x, y float64) (Ray, bool)` | RayThrough returns the ray from the camera through a point of the window: x and y in window pixels from the top-left corner of a window width × height pixels (where the pointer is). |
| `func (ray Ray) At(distance float32) graphics.Vector` | At returns the point at a distance along the ray. |
| `func (ray Ray) PointAtHeight(height float32) (graphics.Vector, bool)` | PointAtHeight returns where the ray meets the horizontal plane at a drawn height: a flat floor, a table top. |
| `func (ray Ray) PointOnGround(ground func(x, z float32) (float32, bool), verticalScale, lowest, highest float32) (graphics.Vector, bool)` | PointOnGround returns the first point where the ray meets a relief: ground gives the height of the ground at a point (in true heights, as scene.Scene.GroundHeight does, false where there is none), verticalScale is the exaggeration it is drawn with, and lowest and highest bound the ground's true heights (the scene's bounds), so the search only covers where it can be. |

### Rig

Rig places a headset's tracked space in the world. A headset reports where the eyes, the head and the hands are in its own space, in metres, from a point on the floor of the room. The rig says where that point stands in the scene, which way the room is turned, and how many scene units a metre is. Walking with a stick moves the rig; walking in the room moves the poses.

```go
type Rig struct {
	// Position is where the room's origin (on its floor) is in the world.
	Position graphics.Vector
	// YawRadians turns the room around the world's up (y) axis, counter-clockwise seen from above.
	YawRadians float32
	// Scale is scene units per metre (0 = 1). Above 1 the player is a giant: a step crosses more
	// of the scene and the eyes are wider apart in it, so the world looks smaller.
	Scale float32
}
```

| Function or method | |
|---|---|
| `func (rig Rig) EyePosition(eye graphics.Pose) graphics.Vector` | EyePosition is where an eye is in the world: what lighting, fog and reflections are worked out from. |
| `func (rig Rig) EyeView(eye graphics.Pose) graphics.Matrix` | EyeView is the view matrix of an eye (a pose in the headset's space): from the world to the eye. |
| `func (rig Rig) Matrix() graphics.Matrix` | Matrix takes the headset's space (metres) to the world: scale, turn, then move. |
| `func (rig Rig) Place(pose graphics.Pose) graphics.Matrix` | Place is the model matrix of something tracked (a hand, a controller) in the world. |

---

[← Reference](0-packages.md) · generated from the doc comments by `generate.py`
