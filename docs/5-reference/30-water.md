# water

```go
import "github.com/akrck02/go-renderer/water"
```

### Functions

| Function | |
|---|---|
| `func River(waveLength float32) *scene.Shading` | River is a shading for rivers and lakes: water whose waves, waveLength long (world units; the sea's, Sea.WaveLength, beside one), catch the sky and the sun, in the material's own colour. |
| `func Waterfall() *scene.Shading` | Waterfall is a shading for falling water: streaks that run down the surface at speeds of their own, in the material's colour, dimmed by the night. |

### Sea

Sea is an animated sea: a translucent surface with waves, whose colour deepens with the water under it, that fades into the shore with a line of foam and rises and falls with its tide, over a dark opaque floor, so nothing behind the scene shows through where the ground ends. Both follow the camera (scene.Node.FollowsCamera), so the sea has no edge in sight. A program makes one with NewSea and adds it to its scene with AddTo.

```go
type Sea struct {
	// Has unexported fields.
}
```

| Function or method | |
|---|---|
| `func NewSea(settings SeaSettings) *Sea` | NewSea makes a sea, its nodes and its shading. |
| `func SeaIn(world *scene.Scene) *Sea` | SeaIn finds the sea added to a scene (AddTo), or nil when it has none: a scene read from a file (waterfile.NewReader) has its sea there. |
| `func (sea *Sea) AddTo(world *scene.Scene)` | AddTo adds the sea's floor and surface to a scene, at its top. |
| `func (sea *Sea) Blocks(world *scene.Scene) func(x, z float32) bool` | Blocks tells where a walker on a scene's ground cannot go because of the sea: where the ground lies at or under the sea's surface, its tide included, and where there is no ground at all. |
| `func (sea *Sea) LevelAt(x, z float32) float32` | LevelAt is the height of the sea's surface at a point, with its tide. |
| `func (sea *Sea) Nodes() (surface, floor *scene.Node)` | Nodes are the sea's surface and its floor, for a program that places them itself. |
| `func (sea *Sea) SetGridDivisions(divisions int)` | SetGridDivisions makes the surface again with this many cells on each side (0 = 256), before it is first drawn: a slow device wants fewer. |
| `func (sea *Sea) SetTideAngle(radians float32)` | SetTideAngle turns the tide to an angle, in radians: a full turn is one tidal period. |
| `func (sea *Sea) Shading() *scene.Shading` | Shading is the shading the sea's surface is drawn with. |
| `func (sea *Sea) TideAngle() float32` | TideAngle is the angle the tide stands at, in radians. |
| `func (sea *Sea) WaveLength() float32` | WaveLength is the length of the sea's main wave, in world units: a river beside it wants the same (River). |

### SeaSettings

SeaSettings say what a sea looks like. Each length and depth left at zero takes its default, as its comment says, and so do the colours.

```go
type SeaSettings struct {
	Level      float32         // height of the still surface (world units)
	Shallow    graphics.Vector // colour over shallow ground; zero = a light, clear teal
	Deep       graphics.Vector // colour of deep water, and its opacity; zero = a dark, translucent teal
	Size       float32         // width of the surface, which follows the camera (world units); 0 = 1000
	WaveLength float32         // length of the main wave (world units); 0 = Size / 2000
	FloorDepth float32         // depth of the opaque floor drawn under the surface; 0 = Size / 500
	ColorDepth float32         // depth at which the colour is about two thirds of the way from Shallow to Deep; 0 = FloorDepth / 8
	ShoreFade  float32         // depth over which the sea fades into the shore; 0 = ColorDepth / 20
	Tide       *Tide           // raises and lowers the surface over an area; nil = still
	// GridDivisions is how many cells each side of the surface has; 0 = 256. A slow device (the
	// 3DS) wants fewer.
	GridDivisions int
}
```

### Tide

Tide raises and lowers the sea with one harmonic that differs from place to place: at each point the sea is InPhase·cos(Angle) + InQuadrature·sin(Angle) above its level, which is Amplitude·cos(Angle − Phase) with InPhase = Amplitude·cos(Phase) and InQuadrature = Amplitude·sin(Phase). A simulation turns the angle (Sea.SetTideAngle: a full turn per tidal period); the grids stay the same. Outside the area the values of the nearest edge apply.

```go
type Tide struct {
	MinimumX, MinimumZ float32 // corner of the area (world units)
	MaximumX, MaximumZ float32 // opposite corner; grid values sit at cell centres
	Columns, Rows      int
	InPhase            []float32 // Rows×Columns, row by row from MinimumZ; heights in world units
	InQuadrature       []float32
	Angle              float32 // radians: where the tide starts
}
```

| Function or method | |
|---|---|
| `func (tide *Tide) Cells() (int, bool)` | Cells is how many cells the grids have, Columns × Rows, and whether they can be read: false when a side is not positive, or either grid holds fewer heights than that. |
| `func (tide *Tide) OffsetAt(x, z, angle float32) float32` | OffsetAt is how far the tide lifts the sea above its level at a point, at an angle. |

---

[← Reference](0-packages.md) · generated from the doc comments by `generate.py`
