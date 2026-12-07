# nintendo3ds

```go
import "github.com/akrck02/go-renderer/nintendo3ds"
```

> Built only with the `nintendo3ds` build tag.

Package nintendo3ds draws through the Nintendo 3DS's graphics chip, the PICA200,
with citro3d. The drawing part is built only for the nintendo3ds target
(TinyGo); the matrix conversions here are plain Go, so they are tested on any
computer.

### Functions

| Function | |
|---|---|
| `func CheckTexture(texture *scene.Texture) error` | CheckTexture tells whether the 3DS can keep a texture as it asks: a picture with see-through pixels in a format without opacity is TextureLosesTransparency (drawing keeps it in RGBA8). |
| `func EyeViewProjection(camera viewpoint.Lens, eye Eye, separation, focalDistance float32, width, height int) graphics.Matrix` | EyeViewProjection is an eye's OpenGL view-projection: its camera's, with the picture moved sideways so that what lies at the focal distance falls on the same place for both eyes, on the plane of the screen; nearer comes out of it, farther goes in. |
| `func GPUMatrix(matrix graphics.Matrix) [16]float32` | GPUMatrix lays out a matrix the way citro3d and the PICA200 read it: row by row, and inside each row the components in reverse order (w, z, y, x). |
| `func GPUViewProjection(openGL graphics.Matrix) graphics.Matrix` | GPUViewProjection is an OpenGL view-projection matrix (sceneplan's) made ready for the PICA200. |
| `func OrthographicTilt(left, right, bottom, top, near, far float32) graphics.Matrix` | OrthographicTilt is citro3d's Mtx_OrthoTilt for a right-handed view: an orthographic projection with the depth range the PICA200 wants, [-1, 0], turned a quarter turn around the view axis, because the 3DS's screens are portrait panels mounted on their side. |

### Constants and variables

```go
var (
	// ScreenNotOpened is a screen citro3d could not prepare for drawing.
	ScreenNotOpened = failure.Define("nintendo3ds.screen-not-opened", "citro3d could not open the screen")
	// InvalidShader is a shader binary that is empty or that the GPU's library cannot read.
	InvalidShader = failure.Define("nintendo3ds.invalid-shader", "the shader binary cannot be read")
	// InvalidVertices is a list of values that does not make whole vertices.
	InvalidVertices = failure.Define("nintendo3ds.invalid-vertices", "the values do not make whole vertices")
	// OutOfLinearMemory is the GPU's memory (linear memory) full.
	OutOfLinearMemory = failure.Define("nintendo3ds.out-of-linear-memory", "the GPU's linear memory is full")
)
```

Codes of the errors the 3DS screens and renderers return.

```go
var (
	// PicturesTooLarge is the overlay's pictures grown past the largest texture: pictures added
	// after that are not drawn.
	PicturesTooLarge = failure.Define("nintendo3ds.pictures-too-large",
		"the overlay's pictures outgrew the largest texture, and new ones are not drawn")
	// AtlasTooLarge is the overlay's atlas grown past the largest texture: glyphs and icons added
	// after that are not drawn.
	AtlasTooLarge = failure.Define("nintendo3ds.atlas-too-large",
		"the overlay's atlas outgrew the largest texture, and new glyphs and icons are not drawn")
	// LightsUnlit is no room for the 2D lights' textures: lists are drawn without their lights.
	LightsUnlit = failure.Define("nintendo3ds.lights-unlit",
		"there is no room for the 2D lights' textures, so lists are drawn unlit")
)
```

Codes of what the flat renderer gives up to fit the 3DS, reported once each through the painter's Report.

```go
var TextureLosesTransparency = failure.Define("nintendo3ds.texture-loses-transparency",
```

### Buttons

Buttons are held buttons, one bit each, numbered as libctru numbers them (KEY_A, KEY_B, …).

```go
type Buttons uint32
```

```go
const (
	ButtonA      Buttons = 1 << 0
	ButtonB      Buttons = 1 << 1
	ButtonSelect Buttons = 1 << 2
	ButtonStart  Buttons = 1 << 3
	ButtonRight  Buttons = 1 << 4
	ButtonLeft   Buttons = 1 << 5
	ButtonUp     Buttons = 1 << 6
	ButtonDown   Buttons = 1 << 7
	ButtonR      Buttons = 1 << 8
	ButtonL      Buttons = 1 << 9
	ButtonX      Buttons = 1 << 10
	ButtonY      Buttons = 1 << 11
	ButtonZL     Buttons = 1 << 14 // New 3DS only
	ButtonZR     Buttons = 1 << 15 // New 3DS only
	ButtonTouch  Buttons = 1 << 20 // a finger or the stylus on the bottom screen
)
```

The 3DS's buttons, each its bit in Buttons.

### Controls

Controls follows the hardware from reading to reading, to tell presses and releases apart.

```go
type Controls struct {
	// Has unexported fields.
}
```

| Function or method | |
|---|---|
| `func (controls *Controls) Apply(state *input.State, reading Reading)` | Apply puts a reading into the input state: the buttons as keys (B also as the system's back), the circle pad as the stick, and the touch screen as the pointer, so dragging works like dragging with a mouse. |

### Eye

Eye is one of the two pictures of the top screen in 3D.

```go
type Eye int
```

```go
const (
	LeftEye Eye = iota
	RightEye
)
```

The two eyes of the top screen in 3D.

### Gyroscope

Gyroscope is how fast the console turns, in degrees a second, once StartMotionControls started it: about the axis across its screens (Pitch), up through them (Yaw) and out of them (Roll).

```go
type Gyroscope struct {
	Roll, Pitch, Yaw float64
}
```

### Reading

Reading is the hardware at one moment.

```go
type Reading struct {
	Held                     Buttons
	Pressed                  Buttons // held now and not at the previous reading
	TouchX, TouchY           int     // on the bottom screen, 320 × 240, when ButtonTouch is held
	StickX, StickY           int     // the circle pad, ±156; up is positive
	RightStickX, RightStickY int     // the C-stick, about ±146, once StartMotionControls started it
	Gyroscope                Gyroscope
}
```

| Function or method | |
|---|---|
| `func (reading Reading) RightStick() (x, y float64)` | RightStick is the C-stick (the New 3DS's second stick) from -1 to 1 on each axis (up positive), 0 inside its dead zone. |
| `func (reading Reading) Stick() (x, y float64)` | Stick is the circle pad, the main stick, from -1 to 1 on each axis (up positive), 0 inside its dead zone. |

---

[← Reference](0-packages.md) · generated from the doc comments by `generate.py`
