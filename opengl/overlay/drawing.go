package overlay

import (
	"image"
	"math"
	"slices"
	"sort"

	"github.com/akrck02/go-renderer/draw2d"
	"github.com/akrck02/go-renderer/internal/grapheme"
	"github.com/akrck02/go-renderer/opengl/overlay/lucide"
	"github.com/akrck02/go-renderer/scene"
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
	order     []int  // the drawing's commands sorted by layer, reused every frame
	runes     []rune // a text's characters, reused: converting every text every frame is garbage
}

// paintDrawing lays out a draw list (see draw2d) as quads over everything painted so far, layer by
// layer, cutting each command to its clip rectangle.
func (painter *listPainter) paintDrawing(list *draw2d.List, scale float32) {
	if list.IsEmpty() {
		return
	}
	for _, index := range painter.drawingOrder(list) {
		command := &list.Commands[index]
		if command.Kind == draw2d.BackdropKind {
			painter.snapshots.ask(command.Layer, command.Blur*scale, len(painter.quads))
		}
		first := len(painter.quads)
		painter.paintCommand(command, scale)
		if command.HasClip {
			painter.clipQuads(first, screenArea(command.Clip, scale))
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
		return order // most lists are drawn layer by layer already: no sort, no closure
	}
	sort.SliceStable(order, func(first, second int) bool {
		return list.Commands[order[first]].Layer < list.Commands[order[second]].Layer
	})
	return order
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
// snapshot instead of a colour.
func (painter *atlasPainter) paintBackdrop(command *draw2d.Command, scale float32) {
	area := screenArea(command.Area, scale)
	if area.width() <= 0 || area.height() <= 0 {
		return
	}
	first := len(painter.quads)
	painter.paintFill(area, cornerPixels(command.Radius, area, scale), [4]float32{1, 1, 1, 1})
	for index := first; index < len(painter.quads); index++ {
		painter.quads[index].Backdrop = true
	}
}

// preparePictures puts the pictures an overlay shows in the picture atlas before anything is laid
// out, so none moves while the frame's quads point at it: the drawing's images, and the emoji in
// every text.
func (painter *Painter) preparePictures(overlay *scene.Overlay, scale float32) {
	shown := painter.shown[:0]
	for index, line := range overlay.Header {
		shown = painter.emojiPictures(line.Text, headerStyleOf(index), scale, shown)
	}
	for _, notice := range overlay.Notices {
		shown = painter.emojiPictures(notice.Text, noticeStyle, scale, shown)
	}
	for _, label := range overlay.Labels {
		if label != nil {
			shown = painter.emojiPictures(label.Text, labelStyleFor(label), scale, shown)
			shown = painter.emojiPictures(label.Badge, badgeStyle, scale, shown)
		}
	}
	if overlay.Drawing != nil {
		shown = painter.drawingPictures(overlay.Drawing, scale, shown)
	}
	painter.shown = shown
	if len(shown) > 0 {
		painter.pictures.prepare(shown)
	}
}

// drawingPictures adds the pictures a draw list shows to a list: its images and its texts' emoji.
func (painter *listPainter) drawingPictures(list *draw2d.List, scale float32, shown []*draw2d.Image) []*draw2d.Image {
	for index := range list.Commands {
		command := &list.Commands[index]
		switch {
		case (command.Kind == draw2d.ImageKind || command.Kind == draw2d.SpriteLightKind) && command.Picture != nil:
			shown = append(shown, command.Picture)
		case command.Kind == draw2d.TextKind:
			style := pillStyle{face: faceForWeight(command.Weight), textSize: command.Size}
			shown = painter.emojiPictures(command.Text, style, scale, shown)
		}
	}
	return shown
}

// emojiPictures adds the pictures of a text's emoji, in a style's face and size, to a list.
func (painter *listPainter) emojiPictures(text string, style pillStyle, scale float32, shown []*draw2d.Image) []*draw2d.Image {
	if isASCII(text) {
		return shown // no emoji in it: most texts
	}
	size, _ := textSize(style.textSize, scale) // the size it is drawn at, stretched from there
	if size == 0 {
		return shown
	}
	characters := painter.runesOf(text)
	for index, character := range characters {
		if emoji, coloured := painter.fonts.colourFor(style.face, size, character, presentationAt(characters, index)); coloured {
			shown = append(shown, emoji.picture)
		}
	}
	return shown
}

// paintImage fills a rounded rectangle with a picture: the corners' coverage from the grey atlas
// as for any fill, the colours from the picture atlas, cropped to cover the rectangle.
func (painter *atlasPainter) paintImage(command *draw2d.Command, scale float32) {
	area := screenArea(command.Area, scale)
	if area.width() <= 0 || area.height() <= 0 {
		return
	}
	bounds, found := painter.pictures.bounds(command.Picture)
	if !found {
		return
	}
	first := len(painter.quads)
	painter.paintFill(area, cornerPixels(command.Radius, area, scale), colourOf(command.Fill))
	painter.pictureQuads(first, area, coverCrop(bounds, area))
	for index := first; index < len(painter.quads); index++ {
		painter.quads[index].Sharp = command.Picture.Sharp
	}
}

// pictureQuads gives the quads from first on the colours of a part of the picture atlas, source,
// stretched over an area.
func (quads *frameQuads) pictureQuads(first int, area rectangle, source [4]float32) {
	for index := first; index < len(quads.quads); index++ {
		quad := &quads.quads[index]
		for axis := range 2 {
			start, length := float32(area.left), float32(area.width())
			if axis == 1 {
				start, length = float32(area.top), float32(area.height())
			}
			for _, edge := range [2]int{axis, axis + 2} {
				along := (quad.Screen[edge] - start) / length
				quad.Picture[edge] = source[axis] + along*(source[axis+2]-source[axis])
			}
		}
		quad.Pictured = true
	}
}

// coverCrop is the part of a picture that covers an area of another shape: all of it along one
// axis, the middle of it along the other.
func coverCrop(bounds image.Rectangle, area rectangle) [4]float32 {
	left, top := float32(bounds.Min.X), float32(bounds.Min.Y)
	width, height := float32(bounds.Dx()), float32(bounds.Dy())
	areaShape := float32(area.width()) / float32(area.height())
	if width/height > areaShape {
		kept := height * areaShape
		left += (width - kept) / 2
		width = kept
	} else {
		kept := width / areaShape
		top += (height - kept) / 2
		height = kept
	}
	return [4]float32{left, top, left + width, top + height}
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

func (painter *listPainter) paintText(command *draw2d.Command, scale float32) {
	size, stretch := textSize(command.Size, scale)
	if size == 0 {
		return
	}
	face := faceForWeight(command.Weight)
	first, pen, baseline := len(painter.quads), command.Area.X*scale, pixels(command.Baseline, scale)
	reach := float32(size) * stretch * glyphReachInSizes
	if float32(baseline)+reach < float32(painter.frame.top) || float32(baseline)-reach > float32(painter.frame.bottom) || pen > float32(painter.frame.right) {
		return // a line above, below or right of the frame shows nothing
	}
	painter.paintLine(painter.runesOf(command.Text), face, size, pen, baseline, colourOf(command.Fill))
	painter.stretchQuads(first, pen, float32(baseline), stretch)
}

// largestGlyphSize is the largest size, in pixels, glyphs are drawn at into the atlas: larger
// text is drawn at it and stretched, a little softer at its edges, as a corner rounder than
// largestDiscRadius is. A glyph of a size no one sets otherwise fills gigabytes (a million pixels
// tall) or a device's whole atlas; one this size fits even the 3DS's, 1024 pixels a side.
const largestGlyphSize = 256

// textSize is the size in whole pixels a text of size, at a scale, is drawn at, and how much it is
// stretched from there (1 up to largestGlyphSize). A size of 0 or less, or not a number, is 0:
// such a text draws and measures nothing. Any size above 0 draws at least a pixel.
func textSize(size, scale float32) (int, float32) {
	wanted := float64(size) * float64(scale)
	if !(wanted > 0) || math.IsInf(wanted, 0) {
		return 0, 0
	}
	if wanted <= largestGlyphSize {
		return max(int(math.Round(wanted)), 1), 1
	}
	return largestGlyphSize, float32(wanted / largestGlyphSize)
}

// stretchQuads stretches the quads from first onwards by a factor, away from a point on screen.
func (quads *frameQuads) stretchQuads(first int, x, y, stretch float32) {
	if stretch == 1 {
		return
	}
	for index := first; index < len(quads.quads); index++ {
		screen := &quads.quads[index].Screen
		screen[0], screen[2] = x+(screen[0]-x)*stretch, x+(screen[2]-x)*stretch
		screen[1], screen[3] = y+(screen[1]-y)*stretch, y+(screen[3]-y)*stretch
	}
}

// glyphReachInSizes is how far, in text sizes, a glyph may reach from its pen on the baseline: no
// letter of the faces drawn rises, falls or leans out further. Text further than this outside the
// frame shows nothing.
const glyphReachInSizes = 2

// paintLine draws a line of text from pen on the baseline: its glyphs in colour, its emoji in their
// own colours, faded as the text is. It stops where the line leaves the frame on the right: a line
// far longer than the frame (a pasted file) would otherwise make a quad for every letter. Stretched
// text only moves further right, so stopping before stretching is safe.
func (painter *atlasPainter) paintLine(text []rune, face faceName, size int, pen float32, baseline int, colour [4]float32) {
	emojiColour := [4]float32{1, 1, 1, colour[3]}
	previous := noLetter
	var letterPen, letterAdvance float32 // where the last letter or emoji was drawn, for the marks over it
	lastPen := float32(painter.frame.right) + float32(size)*glyphReachInSizes
	line := painter.fonts.lineFace(face, size)
	for index := range text {
		if pen > lastPen {
			return
		}
		drawn := painter.fonts.characterAt(text, index, line, previous)
		if !drawn.visible {
			continue
		}
		if drawn.mark { // over the letter before, which the next one still kerns against
			painter.paintMark(face, size, drawn.character, letterPen, letterAdvance, baseline, colour)
			continue
		}
		previous = drawn.letter()
		if drawn.emoji != nil {
			painter.paintEmoji(drawn.emoji, int(math.Round(float64(pen))), baseline, emojiColour)
			letterPen, letterAdvance = pen, drawn.emoji.advance
			pen += drawn.emoji.advance
			continue
		}
		pen += drawn.kerning
		entry := line.glyph(painter.atlas, painter.fonts, drawn.character)
		advance := painter.placeGlyph(entry, int(math.Round(float64(pen))), baseline, colour).Advance
		letterPen, letterAdvance = pen, advance
		pen += advance
	}
}

// paintMark draws a combining mark over the letter drawn at letterPen, letterAdvance wide. A mark
// with an advance of its own (the Go fonts' accents are spacing glyphs) is centred over the letter;
// one without is drawn at the letter's end, where its font places it itself, as fonts expect.
func (painter *atlasPainter) paintMark(face faceName, size int, mark rune, letterPen, letterAdvance float32, baseline int, colour [4]float32) {
	markAdvance := painter.fonts.advance(face, size, mark)
	pen := letterPen + letterAdvance
	if markAdvance > 0 {
		pen = letterPen + (letterAdvance-markAdvance)/2
	}
	painter.paintGlyph(face, size, mark, int(math.Round(float64(pen))), baseline, colour)
}

// paintEmoji draws an emoji's picture with its left edge and top placed from the pen on the
// baseline, as a glyph's would be.
func (painter *atlasPainter) paintEmoji(emoji *emojiGlyph, pen, baseline int, colour [4]float32) {
	bounds, found := painter.pictures.bounds(emoji.picture)
	if !found {
		return
	}
	left := pen + int(math.Round(float64(emoji.left)))
	top := baseline - int(math.Round(float64(emoji.top)))
	area := rectangle{left, top, left + emoji.pixelWidth, top + emoji.pixelHeight}
	first := len(painter.quads)
	painter.paintFill(area, 0, colour)
	painter.pictureQuads(first, area, [4]float32{float32(bounds.Min.X), float32(bounds.Min.Y), float32(bounds.Max.X), float32(bounds.Max.Y)})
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

// clipQuads cuts the quads from first onwards to a rectangle of the screen, moving their atlas
// coordinates with their edges, and drops the ones left outside.
func (quads *frameQuads) clipQuads(first int, clip rectangle) {
	limits := [4]float32{float32(clip.left), float32(clip.top), float32(clip.right), float32(clip.bottom)}
	painted := quads.quads
	kept := first
	for index := first; index < len(painted); index++ {
		quad := &painted[index]
		if isInside(quad.Screen, limits) { // most quads: kept as they are, without copying them twice
			if kept != index {
				painted[kept] = *quad
			}
			kept++
			continue
		}
		if clipped, visible := clipQuad(*quad, limits); visible {
			painted[kept] = clipped
			kept++
		}
	}
	quads.quads = painted[:kept]
}

// isInside tells whether a quad's screen rectangle lies wholly within the limits (left, top,
// right, bottom) and covers some area.
func isInside(screen, limits [4]float32) bool {
	return screen[0] >= limits[0] && screen[1] >= limits[1] && screen[2] <= limits[2] && screen[3] <= limits[3] &&
		screen[2] > screen[0] && screen[3] > screen[1]
}

// clipQuad cuts a quad to the limits (left, top, right, bottom), its atlas and picture with it;
// false when nothing of it is left.
func clipQuad(quad Quad, limits [4]float32) (Quad, bool) {
	for axis := 0; axis < 2; axis++ {
		low, high := axis, axis+2
		start, end := quad.Screen[low], quad.Screen[high]
		if end <= limits[low] || start >= limits[high] || end <= start {
			return quad, false
		}
		atlasPerPixel := (quad.Atlas[high] - quad.Atlas[low]) / (end - start)
		picturePerPixel := (quad.Picture[high] - quad.Picture[low]) / (end - start)
		if start < limits[low] {
			quad.Atlas[low] += (limits[low] - start) * atlasPerPixel
			quad.Picture[low] += (limits[low] - start) * picturePerPixel
			quad.Screen[low] = limits[low]
		}
		if end > limits[high] {
			quad.Atlas[high] -= (end - limits[high]) * atlasPerPixel
			quad.Picture[high] -= (end - limits[high]) * picturePerPixel
			quad.Screen[high] = limits[high]
		}
	}
	return quad, true
}

func colourOf(color draw2d.Color) [4]float32 { return [4]float32(color) }

func faceForWeight(weight draw2d.Weight) faceName {
	switch weight {
	case draw2d.Medium:
		return textFace
	case draw2d.Bold:
		return strongFace
	case draw2d.Mono:
		return monoFace
	default:
		return regularFace
	}
}

// Measurer measures text the way the painter draws it, without an atlas or a graphics context, so
// an interface library can lay out its controls before the frame is drawn. It implements
// draw2d.Measurer.
type Measurer struct {
	fonts *fonts
	runes []rune // the characters of the text measured last, kept to be filled again
}

// NewMeasurer reads the fonts (Fonts{} for the default ones). Give it the fonts the painter draws
// with, so what is measured is what is drawn.
func NewMeasurer(chosen Fonts) (*Measurer, error) {
	loaded, err := loadFonts(chosen)
	if err != nil {
		return nil, err
	}
	return &Measurer{fonts: loaded}, nil
}

// MeasureText measures a line at a size in layout pixels on a screen of a density (see
// draw2d.Measurer). A character the font lacks is measured in the system's font that has it
// (Fonts.Folders), or as a question mark, as it is drawn.
func (measurer *Measurer) MeasureText(text string, size float32, weight draw2d.Weight, scale float32) draw2d.TextMetrics {
	if scale <= 0 {
		scale = 1
	}
	pixelSize, stretch := textSize(size, scale)
	face := faceForWeight(weight)
	if pixelSize == 0 || measurer.fonts.face(face, pixelSize) == nil {
		return draw2d.TextMetrics{}
	}
	measurer.runes = appendRunes(measurer.runes[:0], text)
	width := measurer.fonts.lineWidth(measurer.runes, face, pixelSize)
	metrics := measurer.fonts.metrics(face, pixelSize)
	stretch /= scale // measured at the size drawn, given in layout pixels at the size asked
	return draw2d.TextMetrics{Width: width * stretch, Ascent: metrics.ascent * stretch, Descent: metrics.descent * stretch}
}

// HasIcon tells whether an icon of this name is drawn: a name of Lucide's that the icon font has
// (the whole Lucide, the smallfonts tag's SmallIcons, or the part given in Fonts.Icons).
func (measurer *Measurer) HasIcon(name string) bool {
	character, found := lucide.Codepoint(name)
	return found && measurer.fonts.drawsIcon(character)
}

// runesOf is a text's characters in a slice the painter keeps: valid until the next call.
func (painter *listPainter) runesOf(text string) []rune {
	painter.runes = appendRunes(painter.runes[:0], text)
	return painter.runes
}

// appendRunes appends a text's characters to a slice, which, kept and filled again, makes a text
// cost no allocation once a longer one has been seen. A letter and an accent written apart are
// appended as one character when Unicode has it (grapheme.Composed): the fonts hold «é» whole
// more often than a combining acute, and measuring and painting both read the text through here.
func appendRunes(into []rune, text string) []rune {
	for _, character := range text {
		if last := len(into) - 1; last >= 0 {
			if composed, found := grapheme.Composed(into[last], character); found {
				into[last] = composed
				continue
			}
		}
		into = append(into, character)
	}
	return into
}

// isASCII tells whether a text is plain ASCII, without looking at it character by character.
func isASCII(text string) bool {
	for index := 0; index < len(text); index++ {
		if text[index] >= 0x80 {
			return false
		}
	}
	return true
}
