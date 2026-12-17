# scene/sample

```go
import "github.com/akrck02/go-renderer/scene/sample"
```

Package sample builds a small made-up island that uses every feature the
renderers draw: relief with snow, the sea with a tide, a river, instanced trees
with levels of detail that sway, a house with stone, shingle and plank textures,
a paved square, a glowing lamp, a waterfall, an unlit flag, a glass box,
the sky with clouds, moon and a constellation, and a label. It needs no files,
so tests and backend comparisons can draw the same scene anywhere.

### Functions

| Function | |
|---|---|
| `func Island() *scene.Scene` | Island returns the scene, with the sun in the afternoon. |
| `func IslandWith(settings Settings) *scene.Scene` | IslandWith returns the island made lighter as the settings say, with the sun in the afternoon. |
| `func Night() *scene.Scene` | Night returns the island an hour before midnight, under the moon and the stars. |

### Settings

Settings make the island lighter for a device that wants less of it; the zero value is the whole island.

```go
type Settings struct {
	// SeaGridDivisions is how many cells each side of the sea's surface has; 0 is the water
	// package's own (water.SeaSettings.GridDivisions). A slow device (the 3DS) wants fewer, and
	// asking here, rather than through water.Sea.SetGridDivisions later, never builds the finer one.
	SeaGridDivisions int
}
```

---

[← Reference](0-packages.md) · generated from the doc comments by `generate.py`
