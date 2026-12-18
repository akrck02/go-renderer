# scene/sample

```go
import "github.com/akrck02/go-renderer/scene/sample"
```

Package sample builds a small made-up island that uses most features the
renderers draw. It has relief with a snowy peak, the sea with a tide,
a river and instanced trees with levels of detail that sway. A house has stone,
shingle and plank textures, beside a paved square and a glowing lamp, which
lights the square at night. There are a waterfall, an unlit flag and a glass
box. Over them are the sky with clouds, moon and a constellation, and a label.
Cut-out cards (Material.AlphaCutoff) and additive light (Material.Additive)
are not in it: nothing on a quiet island calls for them. It needs no files,
so tests and backend comparisons can draw the same scene anywhere.

### Functions

| Function | |
|---|---|
| `func Island() *scene.Scene` | Island returns the scene, with the sun in the afternoon. |
| `func IslandWith(settings Settings) *scene.Scene` | IslandWith returns the island made lighter as the settings say, with the sun in the afternoon. |
| `func Night() *scene.Scene` | Night returns the island an hour before midnight, under the moon and the stars, its lamp lighting the square. |

### Settings

Settings make the island lighter for a device that wants less of it; the zero value is the whole island.

```go
type Settings struct {
	// SeaGridDivisions is how many cells each side of the sea's surface has; 0 is the water
	// package's own (water.SeaSettings.GridDivisions). A slow device (the 3DS) wants fewer.
	SeaGridDivisions int
}
```

| Function or method | |
|---|---|
| `func SmallDeviceSettings() Settings` | SmallDeviceSettings are the settings of a slow device (the 3DS): a sea of 32 × 32 cells, where the water package's 256 × 256 are most of the island's triangles. |

---

[← Reference](0-packages.md) · generated from the doc comments by `generate.py`
