# overlay/lucide

```go
import "github.com/akrck02/go-renderer/overlay/lucide"
```

Package lucide embeds the Lucide icon font (https://lucide.dev, ISC licence,
see LICENSE). It also embeds the table from icon names ("anchor", "sailboat",
"clock"…) to its characters, so the overlay can draw icons by name. The font and
the table are copied from the lucide-static npm package; generate.go explains
how to update them.

The whole font is about 900 KB (416 KB compressed). A program that must download
little (a web page) can be built with the smallfonts tag. It embeds only
SmallIcons, cut from the font by ../smallfonts/cut.go, and every other icon
then draws nothing. A program that brings its own icon font, or draws none,
can be built with the ownicons tag, which embeds none: it gives the font itself
in the overlay's Fonts.Icons.

### Functions

| Function | |
|---|---|
| `func Codepoint(name string) (rune, bool)` | Codepoint returns the character of an icon in Lucide's fonts, and false for an unknown name. |
| `func Font() []byte` | Font returns the TrueType data of the icon font: the whole of it, SmallIcons with the smallfonts tag, or nil with the ownicons tag. |

### Constants and variables

```go
const Version = "1.48.0"
```

Version is the lucide-static release the font and this table come from.

```go
var SmallIcons = []string{
	"anchor", "sailboat", "lightbulb", "map", "house", "clock", "settings", "circle",
	"x", "check", "plus", "minus", "menu", "search", "info", "circle-alert", "triangle-alert",
	"chevron-left", "chevron-right", "chevron-up", "chevron-down",
	"arrow-left", "arrow-right", "arrow-up", "arrow-down",
	"trash-2", "pencil", "save", "folder", "file", "download", "upload", "share-2", "copy",
	"play", "pause", "square", "volume-2", "volume-x", "eye", "eye-off", "lock", "lock-open",
	"user", "heart", "star", "bell", "calendar", "refresh-cw", "maximize", "minimize",
	"zoom-in", "zoom-out", "rotate-ccw", "layers", "compass",
	"sun", "moon", "mountain", "trees", "waves",
}
```

SmallIcons are the icons a build with the smallfonts tag keeps: the ones interfaces and maps ask for most (moving about, files, playing, the weather, the land and the sea).

---

[← Reference](0-packages.md) · generated from the doc comments by `generate.py`
