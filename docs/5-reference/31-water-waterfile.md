# water/waterfile

```go
import "github.com/akrck02/go-renderer/water/waterfile"
```

Package waterfile reads the water package's sea, rivers and waterfalls from
a glTF file's extras (docs/4-guides/4-gltf-extras.md), as a glTF extension.
It is a package of its own so a program that builds its water in code does not
carry the glTF loader with it.

### Functions

| Function | |
|---|---|
| `func NewReader() gltf.Extension` | NewReader is the glTF extension that reads water from a file's extras: a material whose "kind" is "water" is a river (water.River), one whose kind is "waterfall" a waterfall (water.Waterfall), and the scene's "environment"."water" is a sea (water.NewSea), added to the scene, where water.SeaIn finds it. |

### Constants and variables

```go
var (
	// InvalidTide is a file whose tide cannot be read: its grid's sides are not whole numbers
	// from 1 on, or a grid does not hold one height per cell.
	InvalidTide = failure.Define("waterfile.invalid-tide", "the tide in the file cannot be read")
)
```

The codes of the errors the waterfile package returns.

---

[← Reference](0-packages.md) · generated from the doc comments by `generate.py`
