# overlay

```go
import "github.com/akrck02/go-renderer/overlay"
```

Package overlay lays out what is drawn over a scene (scene.Overlay: labels that
follow nodes, the header, the notices and a draw2d list) as Quads, rectangles
in screen pixels, ready for a backend to draw from two images: the Atlas, grey
masks of the glyphs, icons and rounded corners, and the Pictures, the colours of
images and emoji. It draws nothing itself and needs no graphics context, so it
can be tested anywhere; each backend uploads the two images and draws the quads.

### Functions

| Function | |
|---|---|
| `func AppendLightVertices(vertices []float32, lights []LightQuad) []float32` | AppendLightVertices appends the corners of every light, CornersPerQuad of FloatsPerVertex each, in the layout the OpenGL light shaders read, each value where its LightCorner name says. |
| `func AppendQuadVertices(vertices []float32, quads []Quad) []float32` | AppendQuadVertices appends the corners of every quad, CornersPerQuad of FloatsPerVertex each, in the layout the OpenGL shaders read. |
| `func DefaultFontFolders() []string` | DefaultFontFolders are where the system's fonts are looked for by default, for characters the program's fonts lack: Android's own, or the usual folders of the desktop's system. |
| `func UseSystemEmoji(drawer SystemEmojiDrawer)` | UseSystemEmoji makes the overlay ask the platform to draw the emoji that no colour font file has, such as on an Android whose emoji font is drawn from outlines. |

### Constants and variables

```go
const (
	LightCornerScreen  = 0  // screen position, 2 floats
	LightCornerDisc    = 2  // place on the disc, 2 floats, -1 to 1 across the whole square
	LightCornerColor   = 4  // colour, 4 floats
	LightCornerPicture = 8  // picture position, 2 floats
	LightCornerInner   = 10 // inner radius, 1 float
)
```

Where each value of a light's corner starts, in floats from the corner's first.

```go
const CornersPerQuad = 6
```

CornersPerQuad is how many corners a rectangle is drawn with: two triangles of three, since OpenGL ES 2 cannot draw one rectangle many times (instancing).

```go
const FloatsPerVertex = 11
```

FloatsPerVertex is how many floats one corner of a quad or a light takes.

```go
var (
	// IconUnknown is a name that is no Lucide icon.
	IconUnknown = failure.Define("overlay.icon-unknown", "no icon has this name")
	// IconFontMissing is any icon in a program built with the ownicons tag that gives no
	// Fonts.Icons: there is no icon font to draw with. It is reported once for all icons.
	IconFontMissing = failure.Define("overlay.icon-font-missing", "no icon font: built with the ownicons tag, icons come only from Fonts.Icons")
	// IconNotInFont is a Lucide icon the icon font lacks: it holds a part of Lucide (the
	// smallfonts tag keeps lucide.SmallIcons).
	IconNotInFont = failure.Define("overlay.icon-not-in-font", "the icon font has no icon of this name: it holds a part of Lucide")
)
```

Codes of the icons a frame asks for in vain, each reported once through Painter.Report with the icon's name in its details; the icon is not drawn.

```go
var AtlasFull = failure.Define("overlay.atlas-full", "the overlay's images are full at the device's largest texture: some text or pictures are not drawn")
```

AtlasFull is reported once, through Painter.Report, when a glyph or a picture finds no room in the atlas or the pictures image at the largest side the device takes; it is then not drawn.

```go
var FontMissing = failure.Define("overlay.font-missing", "built with the ownfonts tag, the overlay needs Fonts.Regular")
```

FontMissing is returned by NewPainter and NewMeasurer, in a program built with the ownfonts tag (which builds in no text font), when Fonts gives no Regular to draw text with.

```go
var FontNotRead = failure.Define("overlay.font-not-read", "a font could not be read")
```

FontNotRead is returned by NewPainter and NewMeasurer when one of the fonts (the default ones or those given in Fonts) is not a TrueType or OpenType font.

```go
var GlyphTooLarge = failure.Define("overlay.glyph-too-large", "a font's glyph is far larger than the size it is drawn at: it is not drawn")
```

GlyphTooLarge is reported once, through Painter.Report, when a font's glyph is far larger than the size it is drawn at (largestGlyphInEms), as only a broken or hostile font's is; it is not drawn, and the text around it keeps its place.

```go
var SystemFontNotFound = failure.Define("overlay.system-font-not-found", "the system's interface font is not on this device")
```

SystemFontNotFound is returned by SystemFonts when none of the system's interface fonts it knows is on this device; the Go fonts are still there to draw with.

### Atlas

Atlas is one grey image holding the shapes the overlay draws: the glyphs of the text, the icons, and the discs, rings and soft shadows that round the corners of pills and boxes. Every picture is a coverage mask (0 = empty, 255 = covered) that the backend tints when it draws it, so a single texture and a single draw call paint the whole overlay. Pictures are added when first needed and never move. When the image is full during a frame (PaintList, PaintScene), it first starts again, empty, and the frame is painted again: what earlier frames needed (text at the sizes of a zoom passed through) is dropped, and only what this frame needs is drawn again. It doubles in size, keeping what it had in the same place, only when one frame's pictures do not fit it empty, or when the same picture keeps coming back after being dropped (two text sizes in turn), so it does not empty itself every frame. Version changes whenever pixels change, so the backend knows to upload the image again.

```go
type Atlas struct {
	Image   *image.Alpha
	Version int

	// Has unexported fields.
}
```

| Function or method | |
|---|---|
| `func (atlas *Atlas) Pending() (whole bool, area image.Rectangle)` | Pending tells what to upload: the whole image, or only the area pictures were copied into since the last upload (empty when nothing changed). |
| `func (atlas *Atlas) Size() int` | Size returns the side of the square image, in pixels. |
| `func (atlas *Atlas) Uploaded()` | Uploaded forgets what Pending told. |

### Fonts

Fonts are what a Painter or a Measurer draws text with: the TrueType or OpenType fonts, one per weight, and where the system's fonts are, for the characters they lack. The zero value is the default: the Go fonts and the system's usual folders. Built with the ownfonts tag, which embeds no text font, Regular must be given, and each other weight left empty is drawn with it.

```go
type Fonts struct {
	// Regular, Medium, Bold and Mono are a font file's bytes each; an empty one keeps the Go font
	// of that weight. A Bold that is the Regular's own file (a variable font, which holds every
	// weight) is drawn as a made-up bold, its strokes widened. Display is a decorative font for
	// the labels that ask for it (scene.Label.Display); an empty one writes them in the labels'
	// own font (Medium).
	Regular, Medium, Bold, Mono, Display []byte
	// Icons is an icon font with Lucide's characters (lucide.ttf, or a part of it); an empty one
	// keeps the built-in Lucide, or, built with the ownicons tag, draws no icons.
	Icons []byte
	// Folders are where the system's fonts and colour emoji are looked for, for characters the
	// fonts lack. nil is DefaultFontFolders(); an empty, non-nil list looks nowhere, and such
	// characters are drawn as a question mark, unless UseSystemEmoji has a drawer for them. In
	// a browser the emoji come from the browser itself, and Folders is not looked in for them.
	Folders []string

	// Has unexported fields.
}
```

| Function or method | |
|---|---|
| `func SystemFonts() (Fonts, error)` | SystemFonts are the fonts the system draws its own interface with, so a program reads like the rest of the device and like a web page using system-ui on it, and the one it reads code in (Mono). |

### LightQuad

LightQuad is a light laid out: a square of the screen it shines on, its colour (alpha: its intensity) and either a picture it shines through (Pictured), or a disc that is full inside Inner (a share of the square's half side) and fades to nothing at its edge. A light added inside a draw2d clip shines only inside it (Clip, when Clipped): its square stays whole, so its disc or picture keeps its shape, and the backend draws only the part of it within the clip (AppendLightVertices does).

```go
type LightQuad struct {
	Screen   [4]float32 // left, top, right, bottom on screen
	Color    [4]float32
	Picture  [4]float32 // where it reads its picture in the Pictures, when Pictured
	Pictured bool
	Inner    float32
	Clip     [4]float32 // left, top, right, bottom on screen: where it may shine, when Clipped
	Clipped  bool
}
```

| Function or method | |
|---|---|
| `func (light LightQuad) Shown() (screen, disc, picture [4]float32)` | Shown is what a backend draws of the light: the part of its square on screen (all of it, or what lies within its clip when Clipped; an empty square when none does), where that part lies on its disc (-1 to 1 across the whole square, so the disc keeps its shape) and the part of its picture it covers (-1 on every edge when not Pictured). |

### Lighting

Lighting asks the backend, before it draws the quad at At, to light everything drawn so far: the lights from First to Last (in Lights) are added over Ambient into a picture of light, which then multiplies what is on screen. Light is kept at half (0.5 leaves a colour as it is), so it can brighten up to twice.

```go
type Lighting struct {
	At, First, Last int
	Ambient         [4]float32
	// Area is what it lights on screen (left, top, right, bottom): its list's clip, or the whole
	// frame.
	Area [4]float32
}
```

### Measurer

Measurer measures text the way the painter draws it, without an atlas or a graphics context, so an interface library can lay out its controls before the frame is drawn. It implements draw2d.Measurer.

```go
type Measurer struct {
	// Has unexported fields.
}
```

| Function or method | |
|---|---|
| `func NewMeasurer(chosen Fonts) (*Measurer, error)` | NewMeasurer reads the fonts (Fonts{} for the default ones). |
| `func (measurer *Measurer) HasIcon(name string) bool` | HasIcon tells whether an icon of this name is drawn: a name of Lucide's that the icon font has (the whole Lucide, the smallfonts tag's SmallIcons, or the part given in Fonts.Icons). |
| `func (measurer *Measurer) MeasureText(text string, size float32, weight draw2d.Weight, scale float32) draw2d.TextMetrics` | MeasureText measures a line at a size in layout pixels on a screen of a density (see draw2d.Measurer). |

### Painter

Painter lays out overlays frame after frame, keeping the atlas and the fonts between frames. It is used from one goroutine, the one that draws.

```go
type Painter struct {

	// Warn hears of a problem once (an unknown icon name, lights a GPU cannot draw), as an error
	// whose code a program checks with failure.Is (overlay.IconUnknown, gles.MeshSplit). Nil = the
	// default slog logger, which the program sets with slog.SetDefault (on the Nintendo 3DS, a line
	// on the console).
	Warn func(problem error)

	// Has unexported fields.
}
```

| Function or method | |
|---|---|
| `func NewPainter(chosen Fonts) (*Painter, error)` | NewPainter reads the fonts (Fonts{} for the default ones) and prepares an empty atlas. |
| `func (painter *Painter) Atlas() *Atlas` | Atlas returns the image the quads point into. |
| `func (painter *Painter) Lightings() []Lighting` | Lightings list where, in the quads PaintList or PaintScene just gave, the backend lights what it drew so far; empty when nothing is lit, which then costs nothing. |
| `func (painter *Painter) Lights() []LightQuad` | Lights are the lights PaintList or PaintScene laid out, which the Lightings take in turn. |
| `func (painter *Painter) PaintList(list *draw2d.List, width, height int, scale float32) []Quad` | PaintList lays out a draw list for a frame of width × height pixels with nothing in a world to anchor labels to: a flat interface. |
| `func (painter *Painter) PaintScene(world *scene.Scene, viewProjection graphics.Matrix, width, height int, scale float32) []Quad` | PaintScene lays out a scene's overlay for a frame of width × height pixels seen through viewProjection, its labels following their nodes: only the transforms of those nodes are worked out. |
| `func (painter *Painter) Pictures() *Pictures` | Pictures returns the image pictured quads read their colours from. |
| `func (painter *Painter) Report(problem error)` | Report tells the program of a problem a frame works around: through Warn when the program set it, otherwise through warnByDefault (the default slog logger; a line on the console on the Nintendo 3DS, where slog would cost about 42 KB of every program). |
| `func (painter *Painter) SetLargestTextureSide(side int)` | SetLargestTextureSide keeps the atlas and the pictures image within side pixels a side: the largest texture the device takes (gles.Limits). |
| `func (painter *Painter) Snapshots() []Snapshot` | Snapshots lists where, in the quads PaintList or PaintScene just gave, the backend takes and blurs a picture of the frame so far; empty when nothing on screen is frosted, which then costs nothing. |

### Pictures

Pictures is the second atlas: the colours of the images a draw list shows (photos, a video's frames), side by side in one RGBA image. A picture's quads read their colours here and their coverage (the rounded corners) in the grey Atlas, so images are drawn in the same single draw call as everything else. A picture is copied in the first time it is drawn, and copied again into the same place when it changes (draw2d.Image.Changed). When no room is left, the image grows; at its largest, it is emptied and holds only the pictures of the frame being drawn. A backend uploads what changed: the whole image after it grew or was emptied, else only the areas pictures were copied into. The image is made with the first picture: an interface without any needs none.

```go
type Pictures struct {
	Image *image.NRGBA

	// Has unexported fields.
}
```

| Function or method | |
|---|---|
| `func (pictures *Pictures) Pending() (whole bool, areas []image.Rectangle)` | Pending tells what to upload: the whole image, or only some areas of it (none when nothing changed). |
| `func (pictures *Pictures) Size() int` | Size returns the side of the square image, in pixels: 0 before the first picture. |
| `func (pictures *Pictures) Uploaded()` | Uploaded forgets what Pending told. |

### Quad

Quad is a rectangle of the atlas drawn on screen with a colour: the atlas gives the coverage, the colour the paint. A quad of an image also reads its colours in the Pictures, which the colour then tints. Coordinates are pixels, with the origin at the top-left corner.

```go
type Quad struct {
	Screen [4]float32 // left, top, right, bottom on screen
	Atlas  [4]float32 // left, top, right, bottom in the atlas
	Color  [4]float32 // straight RGBA; its alpha multiplies the coverage
	// Picture is where the quad reads its colours in the Pictures (left, top, right, bottom), when
	// Pictured.
	Picture  [4]float32
	Pictured bool
	Sharp    bool // the picture is read at the nearest pixel (draw2d.Image's Sharp)
	// Backdrop quads show the blurred picture of what was drawn before them (see Snapshot), cut
	// by the atlas's coverage, instead of their colour.
	Backdrop bool
}
```

### Snapshot

Snapshot asks the backend, before it draws the quad at At, to take a picture of everything drawn so far and blur it by Blur screen pixels (a standard deviation): the backdrop quads after it read that picture. There is one per layer that has backdrops, so many glass panels cost one blur.

```go
type Snapshot struct {
	At   int
	Blur float32
}
```

### SystemEmojiDrawer

SystemEmojiDrawer draws a character as a colour emoji at a size in pixels, with the platform's own emoji. It returns the picture and where it sits, in pixels: left of the pen, top above the baseline, and the pen's move after it; found is false when the platform has no colour emoji of the character (a letter drawn in one colour is not one).

```go
type SystemEmojiDrawer func(character rune, pixels int) (picture image.Image, left, top, advance float32, found bool)
```

---

[← Reference](0-packages.md) · generated from the doc comments by `generate.py`
