// Package overlay lays out the scene's overlay (labels over the world, the header and the notices,
// see scene.Overlay) as textured rectangles in screen pixels, ready for a backend to draw with one
// texture: the Atlas, which holds the glyphs of the text, the Lucide icons and the corners of the
// rounded pills. It does no drawing itself and needs no graphics context, so it can be tested
// anywhere; the OpenGL scene renderer uploads its atlas and draws its quads.
package overlay

import (
	"cmp"
	"image"
	"math"
	"slices"

	"github.com/akrck02/go-renderer/draw2d"
	"github.com/akrck02/go-renderer/graphics"
	"github.com/akrck02/go-renderer/opengl/overlay/lucide"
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
// so far and blur it by Blur screen pixels (a standard deviation): the backdrop quads after it read
// that picture. There is one per layer that has backdrops, so many glass panels cost one blur.
type Snapshot struct {
	At   int
	Blur float32
}

// LightQuad is a light laid out: a square of the screen it shines on, its colour (alpha: its
// intensity) and either a picture it shines through (Pictured), or a disc that is full inside Inner
// (a share of the square's half side) and fades to nothing at its edge. A light added inside a
// draw2d clip shines only inside it (Clip, when Clipped): its square stays whole, so its disc or
// picture keeps its shape, and the backend draws only the part of it within the clip
// (AppendLightVertices does).
type LightQuad struct {
	Screen   [4]float32 // left, top, right, bottom on screen
	Color    [4]float32
	Picture  [4]float32 // where it reads its picture in the Pictures, when Pictured
	Pictured bool
	Inner    float32
	Clip     [4]float32 // left, top, right, bottom on screen: where it may shine, when Clipped
	Clipped  bool
}

// Lighting asks the backend, before it draws the quad at At, to light everything drawn so far:
// the lights from First to Last (in Lights) are added over Ambient into a picture of light, which
// then multiplies what is on screen. Light is kept at half (0.5 leaves a colour as it is), so it
// can brighten up to twice.
type Lighting struct {
	At, First, Last int
	Ambient         [4]float32
	// Area is what it lights on screen (left, top, right, bottom): its list's clip, or the whole
	// frame.
	Area [4]float32
}

// Frame is what the layout needs to know about the frame being drawn.
type Frame struct {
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
	// Warn hears of a problem once (an unknown icon name, lights a GPU cannot draw); nil = the
	// default slog logger, which the program sets with slog.SetDefault (on the Nintendo 3DS, a line
	// on the console).
	Warn func(message string)

	shown    []*draw2d.Image                 // the pictures the frame shows, reused
	anchored map[*scene.Node]bool            // the nodes PaintScene's labels follow, reused
	anchors  map[*scene.Node]graphics.Matrix // their world transforms, reused
}

// labelPainter lays out a scene's overlay through the listPainter beneath it: the labels that
// follow their nodes, each where it does not cover another, the header's cards and the notices
// under them. Its slices are kept between frames.
type labelPainter struct {
	listPainter
	occupied     []rectangle       // the areas the frame's labels, header and notices took
	placedLabels []placedLabel     // the labels on screen this frame, reused
	fittedTexts  []rune            // the frame's pill and header texts, fitted, one after another, reused
	headerRows   []measuredContent // the header's lines, measured, reused

	notices []scene.VisibleNotice // the notices shown this frame, reused
}

// NewPainter reads the fonts (Fonts{} for the default ones) and prepares an empty atlas.
func NewPainter(chosen Fonts) (*Painter, error) {
	loaded, err := loadFonts(chosen)
	if err != nil {
		return nil, err
	}
	painter := &Painter{
		labelPainter: labelPainter{listPainter: listPainter{
			atlasPainter: atlasPainter{atlas: NewAtlas(), pictures: NewPictures(), fonts: loaded}}},
		warned:   map[string]bool{},
		anchored: map[*scene.Node]bool{}, anchors: map[*scene.Node]graphics.Matrix{},
	}
	return painter, nil
}

// SetLargestTextureSide keeps the atlas and the pictures image within side pixels a side: the
// largest texture the device takes (gles.Limits). Without it they grow to 8192 and 4096. Call it
// before the first frame; an image already larger starts again, empty. A side of 0 or less (a
// device that could not say) holds nothing: no text or picture is drawn, and atlas-full says so.
func (painter *Painter) SetLargestTextureSide(side int) {
	side = max(side, 0) // a negative rectangle would read as a positive one, turned around
	painter.atlas.limitSide(side)
	painter.pictures.limitSide(side)
}

// reportFull tells the program, once, that the atlas or the pictures image had no room for
// something, which is then not drawn.
func (painter *Painter) reportFull() {
	if !painter.atlas.full && !painter.pictures.full || painter.warned[atlasFull.Name()] {
		return
	}
	painter.warned[atlasFull.Name()] = true
	painter.Report(atlasFull.Error())
}

// Atlas returns the image the quads point into.
func (painter *Painter) Atlas() *Atlas { return painter.atlas }

// Pictures returns the image pictured quads read their colours from.
func (painter *Painter) Pictures() *Pictures { return painter.pictures }

// Paint lays out the whole overlay for a frame. anchors holds the world transform of the nodes
// labels are anchored to (scene.WorldTransforms); labels whose node is missing are not drawn.
// The returned slice is reused by the next call.
func (painter *Painter) Paint(overlay *scene.Overlay, anchors map[*scene.Node]graphics.Matrix, frame Frame) []Quad {
	painter.atlas.beginFrame()
	painter.paintFrame(overlay, anchors, frame)
	if painter.atlas.restarted { // what the frame placed before the atlas started again is gone
		painter.atlas.restartable, painter.atlas.restarted = false, false
		painter.paintFrame(overlay, anchors, frame)
	}
	painter.atlas.restartable = false
	painter.reportFull()
	return painter.quads
}

// paintFrame lays out the whole overlay for a frame into the painter's quads.
func (painter *Painter) paintFrame(overlay *scene.Overlay, anchors map[*scene.Node]graphics.Matrix, frame Frame) {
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
	painter.reportMissingIcons()
}

// reportMissingIcons tells the program of the icons the frame's list could not draw, once each,
// and forgets them for the next frame.
func (painter *Painter) reportMissingIcons() {
	for _, missing := range painter.missingIcons {
		painter.reportIcon(missing.name, missing.problem)
	}
	painter.missingIcons = painter.missingIcons[:0]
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
	frame := Frame{ViewProjection: viewProjection, Width: width, Height: height, Scale: scale,
		VerticalScale: world.Environment.EffectiveVerticalScale()}
	return painter.Paint(&world.Overlay, painter.anchorsIn(world), frame)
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

// Snapshots lists where, in the quads Paint just gave, the backend takes and blurs a picture of the
// frame so far; empty when nothing on screen is frosted, which then costs nothing.
func (painter *Painter) Snapshots() []Snapshot { return painter.snapshots.taken }

// Lights are the lights Paint laid out, which the Lightings take in turn.
func (painter *Painter) Lights() []LightQuad { return painter.lights.quads }

// Lightings list where, in the quads Paint just gave, the backend lights what it drew so far;
// empty when nothing is lit, which then costs nothing.
func (painter *Painter) Lightings() []Lighting { return painter.lights.lightings }

func (frame Frame) scale() float32 {
	if frame.Scale <= 0 {
		return 1
	}
	return frame.Scale
}

func (frame Frame) verticalScale() float32 {
	if frame.VerticalScale <= 0 {
		return 1
	}
	return frame.VerticalScale
}

// rectangle is an area of the screen in whole pixels.
type rectangle struct{ left, top, right, bottom int }

func (area rectangle) width() int  { return area.right - area.left }
func (area rectangle) height() int { return area.bottom - area.top }

func (area rectangle) overlaps(other rectangle) bool {
	return area.left < other.right && other.left < area.right && area.top < other.bottom && other.top < area.bottom
}

func (area rectangle) grown(margin int) rectangle {
	return rectangle{area.left - margin, area.top - margin, area.right + margin, area.bottom + margin}
}

func (area rectangle) moved(x, y int) rectangle {
	return rectangle{area.left + x, area.top + y, area.right + x, area.bottom + y}
}

// Projection is where a point of the world falls on screen.
type Projection struct {
	X, Y    float32 // pixels from the top-left corner
	Depth   float32 // -1 at the near plane, 1 at the far plane: smaller is nearer
	Visible bool    // in front of the camera and inside the screen
}

// Project places a world point on screen, applying the vertical exaggeration as the scene
// shaders do.
func Project(point graphics.Vector, frame Frame) Projection {
	point[1] *= frame.verticalScale()
	point[3] = 1
	clip := frame.ViewProjection.Apply(point)
	if clip[3] <= 1e-6 {
		return Projection{}
	}
	x, y, depth := clip[0]/clip[3], clip[1]/clip[3], clip[2]/clip[3]
	projection := Projection{
		X:     (x + 1) / 2 * float32(frame.Width),
		Y:     (1 - y) / 2 * float32(frame.Height),
		Depth: depth,
	}
	projection.Visible = x >= -1 && x <= 1 && y >= -1 && y <= 1 && depth >= -1 && depth <= 1
	return projection
}

// anchorPoint returns the world point a label stands on: its node's origin or its point, lifted
// by its height.
func anchorPoint(label *scene.Label, anchors map[*scene.Node]graphics.Matrix) (graphics.Vector, bool) {
	point := label.Point
	if label.Node != nil {
		transform, found := anchors[label.Node]
		if !found {
			return graphics.Vector{}, false
		}
		point = transform.Apply(graphics.Vector{0, 0, 0, 1})
	}
	point[1] += label.Height
	return point, true
}

// placedLabel is a label that is on screen this frame.
type placedLabel struct {
	label      *scene.Label
	projection Projection
}

// paintLabels draws the labels nearest first, skipping any that would cover one already drawn
// (or the header and the notices), so a crowded view stays readable.
func (painter *labelPainter) paintLabels(labels []*scene.Label, anchors map[*scene.Node]graphics.Matrix, frame Frame) {
	placed := painter.placedLabels[:0]
	for _, label := range labels {
		if label == nil || label.Hidden || label.IsEmpty() {
			continue
		}
		point, found := anchorPoint(label, anchors)
		if !found {
			continue
		}
		projection := Project(point, frame)
		if projection.Visible {
			placed = append(placed, placedLabel{label, projection})
		}
	}
	painter.placedLabels = placed
	slices.SortStableFunc(placed, nearerFirst)
	for _, candidate := range placed {
		painter.paintLabel(candidate, frame.scale())
	}
}

// nearerFirst orders two labels by their depth, the nearer first. Declared once, so sorting
// makes no closure every frame.
func nearerFirst(first, second placedLabel) int {
	return cmp.Compare(first.projection.Depth, second.projection.Depth)
}

// labelGap is the space between a label's anchor and the bottom of the label, in layout pixels.
const labelGap = 6

// badgeGap is the space between a label and its badge, in layout pixels.
const badgeGap = 3

// labelStyleFor is the pill a label is drawn in: the labels' own, in the display font when the label
// asks for it.
func labelStyleFor(label *scene.Label) pillStyle {
	style := labelStyle
	if label.Display {
		style.face = displayFace
	}
	return style
}

// paintLabel draws a label centred over its anchor: the label pill, and the badge under it.
func (painter *labelPainter) paintLabel(placed placedLabel, scale float32) {
	label := placed.label
	main := painter.measurePill(pillContent{icon: label.Icon, text: label.Text, tint: label.Tint}, labelStyleFor(label), scale)
	badge := painter.measurePill(pillContent{text: label.Badge, tint: label.Tint}, badgeStyle, scale)
	stackHeight := main.height + badge.height
	if main.height > 0 && badge.height > 0 {
		stackHeight += pixels(badgeGap, scale)
	}
	if stackHeight == 0 {
		return
	}
	centerX := int(math.Round(float64(placed.projection.X)))
	bottom := int(math.Round(float64(placed.projection.Y))) - pixels(labelGap, scale)
	top := bottom - stackHeight
	stackWidth := max(main.width, badge.width)
	stack := rectangle{centerX - stackWidth/2, top, centerX - stackWidth/2 + stackWidth, bottom}
	if !painter.claim(stack, pixels(2, scale)) {
		return
	}
	if main.height > 0 {
		painter.paintPill(main, centerX-main.width/2, top, 1)
	}
	if badge.height > 0 {
		painter.paintPill(badge, centerX-badge.width/2, bottom-badge.height, 1)
	}
}

// claim reserves an area of the screen, and refuses when another label or the header is there.
func (painter *labelPainter) claim(area rectangle, margin int) bool {
	padded := area.grown(margin)
	for _, taken := range painter.occupied {
		if padded.overlaps(taken) {
			return false
		}
	}
	painter.occupied = append(painter.occupied, area)
	return true
}

// screenMargin is the space between the header and the edges of the screen, in layout pixels.
const screenMargin = 16

// noticeGap separates the header from the notices and the notices from each other.
const noticeGap = 6

// paintHeader draws the header lines in a card at the top-left corner and returns the bottom of
// what it drew (the top margin when there is no header).
func (painter *labelPainter) paintHeader(lines []scene.HeaderLine, scale float32) int {
	margin := pixels(screenMargin, scale)
	if len(lines) == 0 {
		return margin - pixels(noticeGap, scale)
	}
	rows := painter.headerRows[:0]
	widest := 0
	for index, line := range lines {
		rows = append(rows, painter.measureContent(pillContent{icon: line.Icon, text: line.Text, tint: line.Tint}, headerStyleOf(index), scale))
		widest = max(widest, rows[index].width)
	}
	painter.headerRows = rows
	padding, rowHeight := pixels(headerPadding, scale), pixels(headerRowHeight, scale)
	card := rectangle{margin, margin, margin + widest + 2*padding, margin + len(rows)*rowHeight + 2*padding}
	painter.paintRoundedBox(card, pixels(headerRadius, scale), panelFill, panelBorder, 1, scale)
	for index, row := range rows {
		painter.paintContent(row, card.left+padding, card.top+padding+index*rowHeight, rowHeight, 1)
	}
	painter.occupied = append(painter.occupied, card)
	return card.bottom
}

// headerStyleOf is the style of a header's line: the first one stands out.
func headerStyleOf(index int) pillStyle {
	if index == 0 {
		return headerFirstLineStyle
	}
	return headerStyle
}

// paintNotices draws the notices under the header, newest first, each fading as it ends.
func (painter *labelPainter) paintNotices(notices []scene.VisibleNotice, top int, scale float32) {
	left, gap := pixels(screenMargin, scale), pixels(noticeGap, scale)
	for _, notice := range notices {
		pill := painter.measurePill(pillContent{icon: notice.Icon, text: notice.Text, tint: notice.Tint}, noticeStyle, scale)
		if pill.height == 0 {
			continue
		}
		top += gap
		painter.paintPill(pill, left, top, notice.Opacity)
		painter.occupied = append(painter.occupied, rectangle{left, top, left + pill.width, top + pill.height})
		top += pill.height
	}
}

// pillContent is what goes in a pill or a header row: an icon, a text, and the icon's colour.
type pillContent struct {
	icon, text string
	tint       graphics.Vector
}

// measuredContent is an icon and a text measured in screen pixels, ready to draw.
type measuredContent struct {
	style      pillStyle
	scale      float32
	icon       rune // 0 = none
	text       []rune
	textWidth  int
	iconSize   int
	gap        int
	width      int
	tint       graphics.Vector
	textFace   faceName
	textSize   int
	iconColour [4]float32
}

// measuredPill is a pill measured in screen pixels.
type measuredPill struct {
	content       measuredContent
	width, height int
}

// measureContent measures an icon and a text side by side, cutting the text with an ellipsis
// when it is too long.
func (painter *labelPainter) measureContent(content pillContent, style pillStyle, scale float32) measuredContent {
	measured := measuredContent{style: style, scale: scale, tint: content.tint, textFace: style.face,
		textSize: pixels(style.textSize, scale), iconSize: pixels(style.iconSize, scale)}
	measured.icon = painter.iconFor(content.icon)
	start := len(painter.fittedTexts)
	var width float32
	painter.fittedTexts, width = painter.fonts.fitText(painter.fittedTexts, content.text, style.face, measured.textSize, pixels(style.maximumTextWidth, scale))
	measured.text = painter.fittedTexts[start:len(painter.fittedTexts):len(painter.fittedTexts)]
	measured.textWidth = int(math.Ceil(float64(width))) // whole pixels, rounded up as fits does
	measured.iconColour = iconColour(content.tint)
	if measured.icon == 0 {
		measured.iconSize = 0
	}
	if measured.icon != 0 && len(measured.text) > 0 {
		measured.gap = pixels(style.gap, scale)
	}
	measured.width = measured.iconSize + measured.gap + measured.textWidth
	return measured
}

// measurePill measures a pill; an empty one (no known icon, no text) has no size.
func (painter *labelPainter) measurePill(content pillContent, style pillStyle, scale float32) measuredPill {
	measured := painter.measureContent(content, style, scale)
	if measured.width == 0 {
		return measuredPill{}
	}
	height := evenPixels(style.height, scale)
	width := measured.width + 2*pixels(style.padding, scale)
	if len(measured.text) == 0 {
		width = height // an icon alone sits in a circle
	}
	return measuredPill{content: measured, width: max(width, height), height: height}
}

// evenPixels rounds a length to an even number of pixels, so a pill's radius is whole.
func evenPixels(length, scale float32) int {
	return 2 * int(math.Round(float64(length*scale/2)))
}

// iconProblem is why an icon could not be drawn, or iconFound.
type iconProblem int

const (
	iconFound      iconProblem = iota
	iconUnknown                // Lucide has no icon of that name
	iconFontAbsent             // there is no icon font (the ownicons tag, without Fonts.Icons)
	iconNotInFont              // the icon font has a part of Lucide without it (the smallfonts tag)
)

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
	switch problem {
	case iconUnknown:
		painter.reportOnce(name, "overlay: no icon named "+quote(name)+" (see https://lucide.dev/icons)")
	case iconFontAbsent:
		painter.reportOnce(noIconFont, "overlay: no icon font: built with the ownicons tag, icons come only from Fonts.Icons")
	case iconNotInFont:
		painter.reportOnce(name, "overlay: the icon font has no "+quote(name)+": it holds a part of Lucide (the smallfonts tag keeps lucide.SmallIcons)")
	}
}

// noIconFont is the warned key of the missing icon font: one warning for every icon, since the
// font is what is missing. No icon name is empty, so it cannot clash with one.
const noIconFont = ""

// reportOnce reports message the first time key is warned about.
func (painter *Painter) reportOnce(key, message string) {
	if painter.warned[key] {
		return
	}
	painter.warned[key] = true
	painter.Report(message)
}

// Report tells the program of a problem a frame works around: through Warn when the program set
// it, otherwise through warnByDefault (the default slog logger; a line on the console on the
// Nintendo 3DS, where slog would cost about 42 KB of every program). Backends that draw with the painter
// report through it too, so a program hears of every problem in one place.
func (painter *Painter) Report(message string) {
	if painter.Warn != nil {
		painter.Warn(message)
		return
	}
	warnByDefault(message)
}

func quote(text string) string { return "\"" + text + "\"" }

// paintPill draws a pill with its shadow, fill, border and content, at its top-left corner.
func (painter *atlasPainter) paintPill(pill measuredPill, left, top int, opacity float32) {
	area := rectangle{left, top, left + pill.width, top + pill.height}
	style, scale := pill.content.style, pill.content.scale
	radius := pill.height / 2
	fill, border := style.colours(pill.content.tint)
	painter.paintRoundedBox(area, radius, fill, border, opacity, scale)
	contentLeft := left + (pill.width-pill.content.width)/2
	painter.paintContent(pill.content, contentLeft, top, pill.height, opacity)
}

// paintRoundedBox draws a soft shadow, the fill and the border of a rounded rectangle.
func (painter *atlasPainter) paintRoundedBox(area rectangle, radius int, fill, border [4]float32, opacity, scale float32) {
	blur, drop := max(pixels(shadowBlur, scale), 1), pixels(shadowDrop, scale)
	shadowArea := area.grown(blur).moved(0, drop)
	painter.ninePatch(painter.atlas.shadow(radius, blur), shadowArea, radius+blur, faded(shadowColour, opacity), true)
	painter.ninePatch(painter.atlas.disc(radius), area, radius, faded(fill, opacity), true)
	painter.paintRing(area, radius, max(pixels(1, scale), 1), faded(border, opacity))
}

// paintContent draws an icon and a text side by side, centred vertically in a row.
func (painter *atlasPainter) paintContent(content measuredContent, left, top, rowHeight int, opacity float32) {
	pen := left
	if content.icon != 0 {
		iconTop := top + (rowHeight-content.iconSize)/2
		// Lucide glyphs fill the em square above the baseline: the dot sits at its bottom-left
		painter.paintGlyph(iconFace, content.iconSize, content.icon, pen, iconTop+content.iconSize, faded(content.iconColour, opacity))
		pen += content.iconSize + content.gap
	}
	metrics := painter.fonts.metrics(content.textFace, content.textSize)
	baseline := top + int(math.Round(float64(float32(rowHeight)+metrics.capHeight)/2))
	painter.paintLine(content.text, content.textFace, content.textSize, float32(pen), baseline, faded(content.style.textColour, opacity))
}

// paintGlyph draws one character with its dot at (x, y) and returns its entry.
func (painter *atlasPainter) paintGlyph(face faceName, size int, character rune, x, y int, colour [4]float32) Entry {
	return painter.placeGlyph(painter.atlas.glyph(painter.fonts, face, size, character), x, y, colour)
}

// placeGlyph adds the quad of a glyph's atlas entry with its dot at x, y, and returns the entry.
func (quads *frameQuads) placeGlyph(entry Entry, x, y int, colour [4]float32) Entry {
	if entry.Bounds.Empty() {
		return entry
	}
	left, top := float32(x+entry.Offset.X), float32(y+entry.Offset.Y)
	bounds := entry.Bounds
	quads.quads = append(quads.quads, Quad{
		Screen: [4]float32{left, top, left + float32(bounds.Dx()), top + float32(bounds.Dy())},
		Atlas:  rectangleOf(bounds),
		Color:  colour,
	})
	return entry
}

func rectangleOf(bounds image.Rectangle) [4]float32 {
	return [4]float32{float32(bounds.Min.X), float32(bounds.Min.Y), float32(bounds.Max.X), float32(bounds.Max.Y)}
}

// ninePatch stretches a square picture over a rectangle: its four corners (corner pixels wide)
// keep their size, or are stretched from a picture whose corners are smaller, the middle row and column of the picture stretch along the edges, and its
// centre pixel fills the middle when fillCentre is set.
func (quads *frameQuads) ninePatch(entry Entry, area rectangle, corner int, colour [4]float32, fillCentre bool) {
	if entry.Bounds.Empty() || colour[3] <= 0 {
		return
	}
	corner = min(corner, area.width()/2, area.height()/2)
	pictureCorner := float32(entry.Bounds.Dx() / 2)
	// a corner larger than the picture's (a disc no larger than largestDiscRadius) stretches it
	atlasCorner := min(float32(corner), pictureCorner)
	atlasLeft, atlasTop := float32(entry.Bounds.Min.X), float32(entry.Bounds.Min.Y)
	middle := [2]float32{atlasLeft + pictureCorner - 0.5, atlasTop + pictureCorner - 0.5}
	columns := [3]span{
		{float32(area.left), float32(area.left + corner), atlasLeft, atlasLeft + atlasCorner},
		{float32(area.left + corner), float32(area.right - corner), middle[0], middle[0]},
		{float32(area.right - corner), float32(area.right), atlasLeft + 2*pictureCorner - atlasCorner, atlasLeft + 2*pictureCorner},
	}
	rows := [3]span{
		{float32(area.top), float32(area.top + corner), atlasTop, atlasTop + atlasCorner},
		{float32(area.top + corner), float32(area.bottom - corner), middle[1], middle[1]},
		{float32(area.bottom - corner), float32(area.bottom), atlasTop + 2*pictureCorner - atlasCorner, atlasTop + 2*pictureCorner},
	}
	for rowIndex, row := range rows {
		for columnIndex, column := range columns {
			if rowIndex == 1 && columnIndex == 1 && !fillCentre {
				continue
			}
			quads.addSpanQuad(column, row, colour)
		}
	}
}

// span is a stretch of the screen and the stretch of the atlas drawn on it, along one axis.
type span struct{ screenStart, screenEnd, atlasStart, atlasEnd float32 }

// atlasPainter draws what is kept in the atlas and the pictures, in pixels on the frame: glyphs
// and lines of text, colour emoji, icons looked up by name (findIcon), filled, bordered or shadowed
// rounded rectangles, images, backdrops and pills. Each part of the painter draws through it, and
// it reports nothing: what it could not draw, its callers tell the program of.
type atlasPainter struct {
	frameQuads
	atlas    *Atlas
	pictures *Pictures
	fonts    *fonts
	// missingIcons are the icons the frame asked for that could not be drawn, for the Painter to
	// report once the frame is laid out, reused.
	missingIcons []missingIcon
}

// frameQuads are the quads a frame is painted with, and the frame they fall on, in pixels:
// what every part of the painter writes to, so a part that needs nothing else is a method here.
type frameQuads struct {
	quads []Quad
	frame rectangle
}

// addSpanQuad adds a quad drawing the atlas's stretch of row and column on their stretch of the
// screen, unless it is empty.
func (quads *frameQuads) addSpanQuad(column, row span, colour [4]float32) {
	if column.screenEnd <= column.screenStart || row.screenEnd <= row.screenStart {
		return
	}
	quads.quads = append(quads.quads, Quad{
		Screen: [4]float32{column.screenStart, row.screenStart, column.screenEnd, row.screenEnd},
		Atlas:  [4]float32{column.atlasStart, row.atlasStart, column.atlasEnd, row.atlasEnd},
		Color:  colour,
	})
}

func faded(colour [4]float32, opacity float32) [4]float32 {
	colour[3] *= opacity
	return colour
}
