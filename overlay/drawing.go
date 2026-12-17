package overlay

import (
	"cmp"
	"image"
	"math"
	"slices"

	"github.com/akrck02/go-renderer/draw2d"
)

// solidCornerRadius is the disc whose centre pixel paints square corners and plain rectangles:
// large enough that its centre is fully covered.
const solidCornerRadius = 4

// listPainter lays out a draw list (see draw2d) through the atlasPainter: its commands in layer
// order, the snapshots its backdrops ask for and the lights it shines. Its slices are kept between
// frames, so a frame like the last allocates nothing.
type listPainter struct {
	atlasPainter
	snapshots snapshotList
	lights    frameLights
	order     []int            // the drawing's commands sorted by layer, reused every frame
	layered   []layeredCommand // the commands with their layers, sorted when the layers are out of order
	runes     []rune           // a text's characters, reused: converting every text every frame is garbage
}

// paintDrawing lays out a draw list (see draw2d) as quads over everything painted so far, layer by
// layer, cutting each command to its clip rectangle.
func (painter *listPainter) paintDrawing(list *draw2d.List, scale float32) {
	if list.IsEmpty() {
		return
	}
	for _, index := range painter.drawingOrder(list) {
		command := &list.Commands[index]
		first := len(painter.quads)
		painter.paintCommand(command, scale)
		if command.HasClip {
			painter.clipQuads(first, screenArea(command.Clip, scale))
		}
		if command.Kind == draw2d.BackdropKind && len(painter.quads) > first {
			painter.snapshots.ask(command.Layer, command.Blur*scale, first) // only a backdrop that covers something
		}
	}
}

// drawingOrder lists the commands by layer, keeping their order within a layer.
func (painter *listPainter) drawingOrder(list *draw2d.List) []int {
	commands := list.Commands
	order := slices.Grow(painter.order[:0], len(commands))[:len(commands)]
	sorted := true
	previousLayer := math.MinInt
	for index := range commands {
		order[index] = index
		layer := commands[index].Layer
		sorted = sorted && layer >= previousLayer
		previousLayer = layer
	}
	painter.order = order
	if sorted {
		return order // most lists are drawn layer by layer already: no sort
	}
	layered := slices.Grow(painter.layered[:0], len(commands))
	for index := range commands {
		layered = append(layered, layeredCommand{layer: commands[index].Layer, index: index})
	}
	slices.SortFunc(layered, compareLayered) // a function that captures nothing: no garbage under TinyGo
	for position, command := range layered {
		order[position] = command.index
	}
	painter.layered = layered
	return order
}

// layeredCommand is a command's layer and its place in the list, sorted by both so commands of
// one layer keep their order without a stable sort.
type layeredCommand struct{ layer, index int }

func compareLayered(first, second layeredCommand) int {
	if first.layer != second.layer {
		return cmp.Compare(first.layer, second.layer)
	}
	return cmp.Compare(first.index, second.index)
}

func (painter *listPainter) paintCommand(command *draw2d.Command, scale float32) {
	switch command.Kind {
	case draw2d.RectangleKind:
		painter.paintRectangle(command, scale)
	case draw2d.ShadowKind:
		painter.paintShadow(command, scale)
	case draw2d.TextKind:
		painter.paintText(command, scale)
	case draw2d.IconKind:
		painter.paintIcon(command, scale)
	case draw2d.ImageKind:
		painter.paintImage(command, scale)
	case draw2d.BackdropKind:
		painter.paintBackdrop(command, scale)
	case draw2d.PointLightKind:
		painter.lights.addPoint(command, scale)
		painter.lights.clipLast(command, scale)
	case draw2d.SpriteLightKind:
		if bounds, found := painter.pictures.bounds(command.Picture); found {
			painter.lights.addPicture(command, scale, bounds)
			painter.lights.clipLast(command, scale)
		}
	case draw2d.LightingKind:
		painter.lights.light(command, scale, len(painter.quads))
	}
}

// frameLights are the lights a frame lays out, and the lightings that ask the backend to shine
// them over what was drawn before a quad.
type frameLights struct {
	quads     []LightQuad
	lightings []Lighting
	lit       int        // the first light the next lighting takes
	frameArea [4]float32 // the whole frame on screen, what a lighting with no clip lights
}

// reset empties the lights for a frame of width × height pixels, keeping their room.
func (lights *frameLights) reset(width, height int) {
	lights.quads, lights.lightings, lights.lit = lights.quads[:0], lights.lightings[:0], 0
	lights.frameArea = [4]float32{0, 0, float32(width), float32(height)}
}

// addPoint lays out a disc of light as a light quad over its square.
func (lights *frameLights) addPoint(command *draw2d.Command, scale float32) {
	half := command.Area.Width / 2
	lights.quads = append(lights.quads, LightQuad{
		Screen: lightArea(command.Area, scale), Color: colourOf(command.Fill), Inner: command.Radius / half,
	})
}

// addPicture lays out a picture (bounds, in the Pictures) shining as a light over its area.
func (lights *frameLights) addPicture(command *draw2d.Command, scale float32, bounds image.Rectangle) {
	lights.quads = append(lights.quads, LightQuad{
		Screen: lightArea(command.Area, scale), Color: colourOf(command.Fill), Picture: rectangleOf(bounds), Pictured: true,
	})
}

// clipLast keeps the light just added inside its command's clip, as draw2d promises of everything
// drawn inside one.
func (lights *frameLights) clipLast(command *draw2d.Command, scale float32) {
	if !command.HasClip {
		return
	}
	last := &lights.quads[len(lights.quads)-1]
	last.Clip, last.Clipped = lightArea(command.Clip, scale), true
}

// lightArea is a light's square on screen, in pixels that are not rounded.
func lightArea(area draw2d.Rectangle, scale float32) [4]float32 {
	return [4]float32{area.X * scale, area.Y * scale, (area.X + area.Width) * scale, (area.Y + area.Height) * scale}
}

// light asks the backend, before it draws the quad at, to light what was drawn so far with the
// lights since the last lighting.
func (lights *frameLights) light(command *draw2d.Command, scale float32, at int) {
	area := lights.frameArea
	if command.HasClip {
		clip := command.Clip
		area = [4]float32{clip.X * scale, clip.Y * scale, clip.Right() * scale, clip.Bottom() * scale}
	}
	lights.lightings = append(lights.lightings, Lighting{
		At: at, First: lights.lit, Last: len(lights.quads), Ambient: colourOf(command.Fill), Area: area,
	})
	lights.lit = len(lights.quads)
}

// snapshotList is where a frame's backdrops ask the backend for a blurred picture of what was
// drawn before them: one snapshot per layer that has backdrops.
type snapshotList struct {
	taken []Snapshot
	layer int // the layer of the last snapshot taken, or noSnapshotLayer
}

// noSnapshotLayer is no layer at all: no snapshot was taken yet in this frame.
const noSnapshotLayer = math.MinInt

// reset empties the list for a frame, keeping its room.
func (snapshots *snapshotList) reset() {
	snapshots.taken, snapshots.layer = snapshots.taken[:0], noSnapshotLayer
}

// ask makes sure a backdrop's layer has a snapshot taken before the quad at: the first backdrop
// of a layer asks for one, the others of the layer read it, taking the widest blur.
func (snapshots *snapshotList) ask(layer int, blur float32, at int) {
	if layer == snapshots.layer {
		last := &snapshots.taken[len(snapshots.taken)-1]
		last.Blur = max(last.Blur, blur)
		return
	}
	snapshots.taken = append(snapshots.taken, Snapshot{At: at, Blur: blur})
	snapshots.layer = layer
}

// paintBackdrop lays out a backdrop like a filled rounded rectangle, whose quads read the blurred
// snapshot instead of a colour. A backdrop outside the frame makes none, so it asks for no
// snapshot.
func (painter *atlasPainter) paintBackdrop(command *draw2d.Command, scale float32) {
	area := screenArea(command.Area, scale)
	if area.width() <= 0 || area.height() <= 0 || !area.overlaps(painter.frame) {
		return
	}
	first := len(painter.quads)
	painter.paintFill(area, cornerPixels(command.Radius, area, scale), [4]float32{1, 1, 1, 1})
	for index := first; index < len(painter.quads); index++ {
		painter.quads[index].Backdrop = true
	}
}

// screenArea turns a rectangle in layout pixels into whole screen pixels.
func screenArea(area draw2d.Rectangle, scale float32) rectangle {
	left, top := pixels(area.X, scale), pixels(area.Y, scale)
	return rectangle{left, top, pixels(area.Right(), scale), pixels(area.Bottom(), scale)}
}

// cornerPixels is a corner radius in screen pixels, no more than half the shorter side.
func cornerPixels(radius float32, area rectangle, scale float32) int {
	return max(0, min(pixels(radius, scale), area.width()/2, area.height()/2))
}

func (painter *atlasPainter) paintRectangle(command *draw2d.Command, scale float32) {
	area := screenArea(command.Area, scale)
	if area.width() <= 0 || area.height() <= 0 {
		return
	}
	radius := cornerPixels(command.Radius, area, scale)
	painter.paintFill(area, radius, colourOf(command.Fill))
	if command.BorderWidth > 0 && command.Border.IsVisible() {
		painter.paintBorder(area, radius, max(pixels(command.BorderWidth, scale), 1), colourOf(command.Border))
	}
}

func (painter *atlasPainter) paintFill(area rectangle, radius int, colour [4]float32) {
	if radius == 0 {
		painter.ninePatch(painter.atlas.disc(solidCornerRadius), area, 0, colour, true)
		return
	}
	painter.ninePatch(painter.atlas.disc(radius), area, radius, colour, true)
}

// paintBorder draws an outline inside the area: a ring's nine patches when the corners are round,
// four thin rectangles when they are square.
func (painter *atlasPainter) paintBorder(area rectangle, radius, width int, colour [4]float32) {
	if radius > 0 {
		painter.paintRing(area, radius, width, colour)
		return
	}
	width = min(width, area.width()/2, area.height()/2)
	edges := [4]rectangle{ // an array: a slice here would be garbage every border
		{area.left, area.top, area.right, area.top + width},
		{area.left, area.bottom - width, area.right, area.bottom},
		{area.left, area.top + width, area.left + width, area.bottom - width},
		{area.right - width, area.top + width, area.right, area.bottom - width},
	}
	for _, edge := range edges {
		painter.paintFill(edge, 0, colour)
	}
}

func (painter *atlasPainter) paintShadow(command *draw2d.Command, scale float32) {
	area := screenArea(command.Area, scale)
	blur := max(pixels(command.Blur, scale), 1)
	radius := max(pixels(command.Radius, scale), 1)
	painter.ninePatch(painter.atlas.shadow(radius, blur), area, radius+blur, colourOf(command.Fill), true)
}

func (painter *atlasPainter) paintIcon(command *draw2d.Command, scale float32) {
	character := painter.iconFor(command.Text)
	if character == 0 {
		return
	}
	size, stretch := textSize(command.Size, scale)
	if size == 0 {
		return
	}
	left, top := pixels(command.Area.X, scale), pixels(command.Area.Y, scale)
	first := len(painter.quads)
	// Lucide glyphs fill the em square above the baseline: the dot sits at its bottom-left
	painter.paintGlyph(iconFace, size, character, left, top+size, colourOf(command.Fill))
	painter.stretchQuads(first, float32(left), float32(top), stretch)
}

func colourOf(color draw2d.Color) [4]float32 { return [4]float32(color) }
