package overlay

import (
	"github.com/akrck02/go-renderer/draw2d"
	"github.com/akrck02/go-renderer/failure"
	"github.com/akrck02/go-renderer/graphics"
	"github.com/akrck02/go-renderer/overlay/lucide"
	"github.com/akrck02/go-renderer/scene"
)

// Quad is a rectangle of the atlas drawn on screen with a colour: the atlas gives the coverage,
// the colour the paint. A quad of an image also reads its colours in the Pictures, which the
// colour then tints. Coordinates are pixels, with the origin at the top-left corner.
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

// Snapshot asks the backend, before it draws the quad at At, to take a picture of everything drawn
// so far. The backend blurs it by Blur screen pixels (a standard deviation), and the backdrop
// quads after it read that picture. There is one per layer that has backdrops, so many glass panels cost one blur.
type Snapshot struct {
	At   int
	Blur float32
}

// LightQuad is a light laid out: a square of the screen it shines on, and its colour (alpha: its
// intensity). It shines either through a picture (Pictured), or as a disc. The disc is full
// inside Inner (a share of the square's half side) and fades to nothing at its edge.
//
// A light added inside a draw2d clip shines only inside it (Clip, when Clipped). Its square stays
// whole, so its disc or picture keeps its shape. The backend draws only the part of it within the
// clip (AppendLightVertices does).
type LightQuad struct {
	Screen   [4]float32 // left, top, right, bottom on screen
	Color    [4]float32
	Picture  [4]float32 // where it reads its picture in the Pictures, when Pictured
	Pictured bool
	Inner    float32
	Clip     [4]float32 // left, top, right, bottom on screen: where it may shine, when Clipped
	Clipped  bool
}

// Lighting asks the backend, before it draws the quad at At, to light everything drawn so far.
// The lights from First to Last (in Lights) are added over Ambient into a picture of light. That
// picture then multiplies what is on screen. Light is kept at half (0.5 leaves a colour as it is), so it
// can brighten up to twice.
type Lighting struct {
	At, First, Last int
	Ambient         [4]float32
	// Area is what it lights on screen (left, top, right, bottom): its list's clip, or the whole
	// frame.
	Area [4]float32
}

// layoutFrame is what the layout needs to know about the frame being drawn.
type layoutFrame struct {
	ViewProjection graphics.Matrix // the camera's projection times its view
	Width, Height  int             // framebuffer size in pixels
	Scale          float32         // framebuffer pixels per layout pixel: 2 on a high-density screen; 0 = 1
	VerticalScale  float32         // the scene's vertical exaggeration; 0 = 1
}

// Painter lays out overlays frame after frame, keeping the atlas and the fonts between frames.
// It is used from one goroutine, the one that draws.
type Painter struct {
	labelPainter
	warned map[string]bool
	// Warn hears of a problem once (an unknown icon name, lights a GPU cannot draw), as an error
	// whose code a program checks with failure.Is (overlay.IconUnknown, gles.MeshSplit). Nil = the
	// default slog logger, which the program sets with slog.SetDefault (on the Nintendo 3DS, a line
	// on the console).
	Warn func(problem error)

	shown    []*draw2d.Image                 // the pictures the frame shows, reused
	anchored map[*scene.Node]bool            // the nodes PaintScene's labels follow, reused
	anchors  map[*scene.Node]graphics.Matrix // their world transforms, reused
	list     scene.Overlay                   // the overlay PaintList paints: its list alone
}

// NewPainter reads the fonts (Fonts{} for the default ones) and prepares an empty atlas.
func NewPainter(chosen Fonts) (*Painter, error) {
	loaded, err := loadFonts(chosen)
	if err != nil {
		return nil, err
	}
	painter := &Painter{
		labelPainter: labelPainter{listPainter: listPainter{
			atlasPainter: atlasPainter{atlas: newAtlas(), pictures: newPictures(), fonts: loaded}}},
		warned:   map[string]bool{},
		anchored: map[*scene.Node]bool{}, anchors: map[*scene.Node]graphics.Matrix{},
	}
	return painter, nil
}

// SetLargestTextureSide keeps the atlas and the pictures image within side pixels a side: the
// largest texture the device takes (gles.Limits). Without it they grow to 8192 and 4096. Call it
// before the first frame; an image already larger starts again, empty. A side of 0 or less (a
// device that could not say) holds nothing: no text or picture is drawn, and Report says so once
// (overlay.atlas-full).
func (painter *Painter) SetLargestTextureSide(side int) {
	side = max(side, 0) // a negative rectangle would read as a positive one, turned around
	painter.atlas.limitSide(side)
	painter.pictures.limitSide(side)
}

// reportProblems tells the program, once each, of what the frame could not draw: something the
// atlas or the pictures image had no room for (AtlasFull), a glyph far too large (GlyphTooLarge)
// and the icons the frame's list asked for in vain. Each is checked before its error is made, so
// a frame that meets a problem already told allocates nothing.
func (painter *Painter) reportProblems() {
	if (painter.atlas.full || painter.pictures.full) && !painter.warned[AtlasFull.Name()] {
		painter.reportOnce(AtlasFull.Name(), AtlasFull)
	}
	if painter.atlas.refusedGlyph != nil {
		painter.reportOnce(GlyphTooLarge.Name(), painter.atlas.refusedGlyph)
		painter.atlas.refusedGlyph = nil
	}
	for _, missing := range painter.missingIcons {
		painter.reportIcon(missing.name, missing.problem)
	}
	painter.missingIcons = painter.missingIcons[:0]
}

// Atlas returns the image the quads point into.
func (painter *Painter) Atlas() *Atlas { return painter.atlas }

// Pictures returns the image pictured quads read their colours from.
func (painter *Painter) Pictures() *Pictures { return painter.pictures }

// PaintList lays out a draw list for a frame of width × height pixels with nothing in a world to
// anchor labels to: a flat interface. scale is framebuffer pixels per layout pixel. The returned
// slice is reused by the next call.
func (painter *Painter) PaintList(list *draw2d.List, width, height int, scale float32) []Quad {
	painter.list.Drawing = list
	return painter.paint(&painter.list, nil, layoutFrame{Width: width, Height: height, Scale: scale})
}

// paint lays out the whole overlay for a frame. anchors holds the world transform of the nodes
// labels are anchored to; labels whose node is missing are not drawn.
func (painter *Painter) paint(overlay *scene.Overlay, anchors map[*scene.Node]graphics.Matrix, frame layoutFrame) []Quad {
	painter.atlas.beginFrame()
	painter.paintFrame(overlay, anchors, frame)
	if painter.atlas.restarted { // what the frame placed before the atlas started again is gone
		painter.atlas.restartable, painter.atlas.restarted = false, false
		painter.paintFrame(overlay, anchors, frame)
	}
	painter.atlas.restartable = false
	painter.reportProblems()
	return painter.quads
}

// paintFrame lays out the whole overlay for a frame into the painter's quads.
func (painter *Painter) paintFrame(overlay *scene.Overlay, anchors map[*scene.Node]graphics.Matrix, frame layoutFrame) {
	painter.quads, painter.occupied, painter.fittedTexts = painter.quads[:0], painter.occupied[:0], painter.fittedTexts[:0]
	painter.snapshots.reset()
	painter.lights.reset(frame.Width, frame.Height)
	painter.frame = rectangle{right: frame.Width, bottom: frame.Height}
	if overlay == nil || frame.Width <= 0 || frame.Height <= 0 {
		return
	}
	scale := frame.scale()
	painter.preparePictures(overlay, scale)
	bottom := painter.paintHeader(overlay.Header, scale)
	painter.notices = overlay.AppendVisibleNotices(painter.notices[:0])
	painter.paintNotices(painter.notices, bottom, scale)
	painter.paintLabels(overlay.Labels, anchors, frame)
	painter.paintDrawing(overlay.Drawing, scale)
}

// PaintScene lays out a scene's overlay for a frame of width × height pixels seen through
// viewProjection, its labels following their nodes: only the transforms of those nodes are worked
// out. scale is framebuffer pixels per layout pixel. The returned slice is reused by the next call.
func (painter *Painter) PaintScene(world *scene.Scene, viewProjection graphics.Matrix, width, height int, scale float32) []Quad {
	clear(painter.anchored)
	for _, label := range world.Overlay.Labels {
		if label != nil && label.Node != nil && !label.Hidden {
			painter.anchored[label.Node] = true
		}
	}
	frame := layoutFrame{ViewProjection: viewProjection, Width: width, Height: height, Scale: scale,
		VerticalScale: world.Environment.Effective().VerticalScale}
	return painter.paint(&world.Overlay, painter.anchorsIn(world), frame)
}

// anchorsIn is the world transform of every node a label follows, in a map reused every frame,
// as scene.WorldTransforms gives them but without making a new map: nodes hidden, or under a
// hidden node, or no longer in the scene are missing.
func (painter *Painter) anchorsIn(world *scene.Scene) map[*scene.Node]graphics.Matrix {
	clear(painter.anchors)
	if len(painter.anchored) == 0 {
		return painter.anchors
	}
	world.Walk(func(node *scene.Node, transform graphics.Matrix) {
		if painter.anchored[node] {
			painter.anchors[node] = transform
		}
	})
	return painter.anchors
}

// Snapshots lists where, in the quads PaintList or PaintScene just gave, the backend takes and
// blurs a picture of the frame so far; empty when nothing on screen is frosted, which then costs
// nothing.
func (painter *Painter) Snapshots() []Snapshot { return painter.snapshots.taken }

// Lights are the lights PaintList or PaintScene laid out, which the Lightings take in turn.
func (painter *Painter) Lights() []LightQuad { return painter.lights.quads }

// Lightings list where, in the quads PaintList or PaintScene just gave, the backend lights what
// it drew so far; empty when nothing is lit, which then costs nothing.
func (painter *Painter) Lightings() []Lighting { return painter.lights.lightings }

func (frame layoutFrame) scale() float32 {
	if frame.Scale <= 0 {
		return 1
	}
	return frame.Scale
}

func (frame layoutFrame) verticalScale() float32 {
	if frame.VerticalScale <= 0 {
		return 1
	}
	return frame.VerticalScale
}

// iconProblem is why an icon could not be drawn, or iconFound.
type iconProblem int

// findIcon is the character of an icon in the icon font, or 0 and why it has none. It reports
// nothing, so a frame can look an icon up as often as it draws it.
func (painter *atlasPainter) findIcon(name string) (rune, iconProblem) {
	if name == "" {
		return 0, iconFound // no icon asked for
	}
	character, found := lucide.Codepoint(name)
	if !found {
		return 0, iconUnknown
	}
	if painter.fonts.parsed[iconFace] == nil {
		return 0, iconFontAbsent
	}
	if !painter.fonts.drawsIcon(character) {
		return 0, iconNotInFont
	}
	return character, iconFound
}

// missingIcon is an icon the frame asked for that could not be drawn, and why.
type missingIcon struct {
	name    string
	problem iconProblem
}

// iconFor is the character of an icon in the icon font, or 0; an icon that cannot be drawn is
// noted in missingIcons, for the Painter to report.
func (painter *atlasPainter) iconFor(name string) rune {
	character, problem := painter.findIcon(name)
	if problem != iconFound {
		painter.missingIcons = append(painter.missingIcons, missingIcon{name, problem})
	}
	return character
}

// reportIcon tells the program, once for each name, why an icon is not drawn; nothing for an icon
// found.
func (painter *Painter) reportIcon(name string, problem iconProblem) {
	key := name
	if problem == iconFontAbsent {
		key = noIconFont
	}
	if problem == iconFound || painter.warned[key] {
		return // told already: the message is not made again every frame
	}
	if len(painter.warned) >= mostWarnedNames && problem != iconFontAbsent {
		return // a program that makes up names (from a file, from input) keeps no list without end
	}
	switch problem {
	case iconUnknown:
		painter.reportOnce(name, failure.Wrap(IconUnknown, quote(name)+" (see https://lucide.dev/icons)", nil))
	case iconFontAbsent:
		painter.reportOnce(noIconFont, IconFontMissing)
	case iconNotInFont:
		painter.reportOnce(name, failure.Wrap(IconNotInFont, quote(name), nil))
	}
}

// mostWarnedNames is how many problems a painter remembers telling: past them, a new icon name it
// cannot draw is not told. Each is told once, so a program meets the first few hundred, which is
// what a person reads. The icon font missing is one key whatever the names, so it is told past
// them.
const mostWarnedNames = 256

// noIconFont is the warned key of the missing icon font: one warning for every icon, since the
// font is what is missing. No icon name is empty, so it cannot clash with one.
const noIconFont = ""

// reportOnce reports a problem the first time key is warned about.
func (painter *Painter) reportOnce(key string, problem error) {
	if painter.warned[key] {
		return
	}
	painter.warned[key] = true
	painter.Report(problem)
}

// Report tells the program of a problem a frame works around: through Warn when the program set
// it, otherwise through warnByDefault (the default slog logger; a line on the console on the
// Nintendo 3DS, where slog would cost about 42 KB of every program). Backends that draw with the painter
// report through it too, so a program hears of every problem in one place.
func (painter *Painter) Report(problem error) {
	if painter.Warn != nil {
		painter.Warn(problem)
		return
	}
	warnByDefault(problem)
}

func quote(text string) string { return "\"" + text + "\"" }
