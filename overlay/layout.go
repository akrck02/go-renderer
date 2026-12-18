// Package overlay lays out what is drawn over a scene as Quads, rectangles in screen pixels. What
// is drawn over a scene is a scene.Overlay: labels that follow nodes, the header, the notices and
// a draw2d list. A backend draws the quads from two images. The Atlas holds grey masks of the
// glyphs, icons and rounded corners. The Pictures hold the colours of images and emoji.
//
// It draws nothing itself and needs no graphics context, so it can be tested anywhere. Each
// backend uploads the two images and draws the quads.
package overlay

import (
	"cmp"
	"math"
	"slices"
	"strings"

	"github.com/akrck02/go-renderer/graphics"
	"github.com/akrck02/go-renderer/scene"
)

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

// screenPoint is where a point of the world falls on screen.
type screenPoint struct {
	X, Y    float32 // pixels from the top-left corner
	Depth   float32 // -1 at the near plane, 1 at the far plane: smaller is nearer
	Visible bool    // in front of the camera and inside the screen
}

// project places a world point on screen, applying the vertical exaggeration as the scene
// shaders do.
func project(point graphics.Vector, frame layoutFrame) screenPoint {
	point[1] *= frame.verticalScale()
	point[3] = 1
	clip := frame.ViewProjection.Apply(point)
	if clip[3] <= 1e-6 {
		return screenPoint{}
	}
	x, y, depth := clip[0]/clip[3], clip[1]/clip[3], clip[2]/clip[3]
	projection := screenPoint{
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
	projection screenPoint
}

// paintLabels draws the labels nearest first, skipping any that would cover one already drawn
// (or the header and the notices), so a crowded view stays readable.
func (painter *labelPainter) paintLabels(labels []*scene.Label, anchors map[*scene.Node]graphics.Matrix, frame layoutFrame) {
	placed := painter.placedLabels[:0]
	for _, label := range labels {
		if label == nil || label.Hidden || label.IsEmpty() {
			continue
		}
		point, found := anchorPoint(label, anchors)
		if !found {
			continue
		}
		projection := project(point, frame)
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
// what it drew (the top margin when there is no header, or no line shows anything).
func (painter *labelPainter) paintHeader(lines []scene.HeaderLine, scale float32) int {
	margin := pixels(screenMargin, scale)
	rows := painter.headerRows[:0]
	widest := 0
	for index, line := range lines {
		rows = append(rows, painter.measureContent(pillContent{icon: line.Icon, text: line.Text, tint: line.Tint}, headerStyleOf(index), scale))
		widest = max(widest, rows[index].width)
	}
	painter.headerRows = rows
	if widest == 0 { // no card, so the first notice's gap lands it on the margin
		return margin - pixels(noticeGap, scale)
	}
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
// when it is too long. A text of only white space writes nothing, so it is measured as none.
func (painter *labelPainter) measureContent(content pillContent, style pillStyle, scale float32) measuredContent {
	if strings.TrimSpace(content.text) == "" {
		content.text = ""
	}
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

const (
	iconFound      iconProblem = iota
	iconUnknown                // Lucide has no icon of that name
	iconFontAbsent             // there is no icon font (the ownicons tag, without Fonts.Icons)
	iconNotInFont              // the icon font has a part of Lucide without it (the smallfonts tag)
)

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
	painter.paintLine(content.text, content.textFace, content.textSize, 1, float32(pen), baseline, faded(content.style.textColour, opacity))
}
