package overlay

import "math"

// A round border wider in radius than largestDiscRadius is not stretched from a smaller ring: a
// thin line would be blurred over radius/largestDiscRadius pixels into a faint haze. Its corners
// are cut instead into strips a few pixels across, each copied pixel for pixel from the ring of
// the same width drawn largestDiscRadius in radius, at the same angle on the circle. Along a short
// strip the two arcs bend alike to within a fraction of a pixel, so the line stays as crisp and as
// strong as on a small circle, and the one ring serves every radius: a zoom adds no picture.

// largeRingStrip is how many pixels across each strip of a large border's corner is: the drawn
// ring's arc bends from the large one's by at most strip²/(4·largestDiscRadius), under a pixel's
// quarter here.
const largeRingStrip = 12

// thickestCutRing is the widest border, in pixels, cut into strips: the drawn ring's band must lie
// past its 45° point, at largestDiscRadius·(1 − 1/√2), about 75. A thicker border is stretched
// (stretchedRing), where a thick line loses nothing much.
const thickestCutRing = 74

// paintRing draws a border width pixels thick inside the area, its corners round to radius.
func (painter *Painter) paintRing(area rectangle, radius, width int, colour [4]float32) {
	corner := min(radius, area.width()/2, area.height()/2)
	if corner <= largestDiscRadius || width > thickestCutRing {
		painter.ninePatch(painter.atlas.ring(radius, width), area, radius, colour, false)
		return
	}
	entry := painter.atlas.ring(largestDiscRadius, width)
	if entry.Bounds.Empty() || colour[3] <= 0 {
		return
	}
	painter.paintLargeRingEdges(entry, area, corner, colour)
	for _, right := range [2]bool{false, true} {
		for _, bottom := range [2]bool{false, true} {
			painter.paintLargeRingCorner(entry, area, ringCorner{radius: corner, width: width, right: right, bottom: bottom}, colour)
		}
	}
}

// paintLargeRingEdges draws the four straight sides between the corners, each the drawn ring's
// middle row or column, stretched along the side only, so the line keeps its width.
func (painter *Painter) paintLargeRingEdges(entry Entry, area rectangle, corner int, colour [4]float32) {
	side := float32(largestDiscRadius)
	left, top := float32(entry.Bounds.Min.X), float32(entry.Bounds.Min.Y)
	middleX, middleY := left+side-0.5, top+side-0.5
	inner := [2]span{
		{float32(area.left + corner), float32(area.right - corner), middleX, middleX},
		{float32(area.top + corner), float32(area.bottom - corner), middleY, middleY},
	}
	painter.addSpanQuad(inner[0], span{float32(area.top), float32(area.top) + side, top, top + side}, colour)
	painter.addSpanQuad(inner[0], span{float32(area.bottom) - side, float32(area.bottom), top + side, top + 2*side}, colour)
	painter.addSpanQuad(span{float32(area.left), float32(area.left) + side, left, left + side}, inner[1], colour)
	painter.addSpanQuad(span{float32(area.right) - side, float32(area.right), left + side, left + 2*side}, inner[1], colour)
}

// ringCorner is one corner of a large border: its radius and width, and which corner it is.
type ringCorner struct {
	radius, width int
	right, bottom bool
}

// paintLargeRingCorner draws a corner in strips: rows from the side to the 45° point, columns from
// there to the top or bottom, so that no pixel is drawn twice. Distances are measured inward from
// the corner of the area, along and across (see ringCorner.place).
func (painter *Painter) paintLargeRingCorner(entry Entry, area rectangle, corner ringCorner, colour [4]float32) {
	diagonal := float64(corner.radius) * (1 - 1/math.Sqrt2) // where the outer edge meets the 45° line
	for start := diagonal; start < float64(corner.radius); start += largeRingStrip {
		end := min(start+largeRingStrip, float64(corner.radius))
		across, drawnAcross := corner.strip(start, end)
		painter.addRingQuad(entry, area, corner, span{float32(start), float32(end), 0, 0}, across, drawnAcross, false, colour)
	}
	for start := diagonal; start < float64(corner.radius); start += largeRingStrip {
		end := min(start+largeRingStrip, float64(corner.radius))
		across, drawnAcross := corner.strip(start, end)
		across.screenEnd = min(across.screenEnd, float32(diagonal)) // past it, the rows drew it
		drawnAcross.atlasEnd = drawnAcross.atlasStart + across.screenEnd - across.screenStart
		painter.addRingQuad(entry, area, corner, span{float32(start), float32(end), 0, 0}, across, drawnAcross, true, colour)
	}
}

// strip is where the band crosses a strip from along = start to end (measured inward from the
// corner): the stretch across it on screen and, of equal length, in the drawn ring. The drawn
// ring's rows are read one for one, centred at the same angle as the strip's middle, and both are
// lined up on the outer edge at that middle; the stretch starts a pixel outside the outer edge at
// the strip's far end and ends a pixel inside the inner edge at its near end, so the anti-aliased
// edges are copied whole. In the returned spans, screenStart and screenEnd are on screen,
// atlasStart and atlasEnd in the drawn ring.
func (corner ringCorner) strip(start, end float64) (span, span) {
	radius, width, drawn := float64(corner.radius), float64(corner.width), float64(largestDiscRadius)
	middle := (start + end) / 2
	drawnMiddle := drawnAlong(middle, radius)
	drawnStart, drawnEnd := drawnMiddle-(middle-start), drawnMiddle+(end-middle)
	outerDrawn := edgeAcross(drawn, drawn, drawnEnd) - 1
	innerDrawn := edgeAcross(drawn, drawn-width, drawnStart) + 1
	offset := edgeAcross(radius, radius, middle) - edgeAcross(drawn, drawn, drawnMiddle)
	ring := span{atlasStart: float32(outerDrawn), atlasEnd: float32(innerDrawn)}
	screen := span{screenStart: float32(outerDrawn + offset), screenEnd: float32(innerDrawn + offset)}
	return screen, ring
}

// drawnAlong is the distance along the drawn ring's corner at the same angle as along on a corner
// of radius: both are the same share of their radius from the circle's centre.
func drawnAlong(along, radius float64) float64 {
	return largestDiscRadius - largestDiscRadius*(radius-along)/radius
}

// edgeAcross is how far inward from the corner a circle of edge radius, centred radius from the
// corner along both sides, is crossed at a distance along: where the band's outer or inner edge is.
// Past the circle it is the centre's distance.
func edgeAcross(radius, edge, along float64) float64 {
	off := radius - along
	return radius - math.Sqrt(max(0, edge*edge-off*off))
}

// addRingQuad places a strip of a large border's corner on screen and reads it from the drawn
// ring. A row strip runs along the side's height, a column strip along its width; the right and
// bottom corners are mirrored, on screen and in the drawn ring alike.
func (painter *Painter) addRingQuad(entry Entry, area rectangle, corner ringCorner, along, across, drawnAcross span, column bool, colour [4]float32) {
	middle := (along.screenStart + along.screenEnd) / 2
	drawnMiddle := float32(drawnAlong(float64(middle), float64(corner.radius)))
	drawnLong := span{along.screenStart, along.screenEnd, drawnMiddle - (middle - along.screenStart), drawnMiddle + (along.screenEnd - middle)}
	wide := span{across.screenStart, across.screenEnd, drawnAcross.atlasStart, drawnAcross.atlasEnd}
	horizontal, vertical := wide, drawnLong
	if column {
		horizontal, vertical = drawnLong, wide
	}
	painter.addVisibleQuad(placeSpan(horizontal, area.left, area.right, entry.Bounds.Min.X, corner.right),
		placeSpan(vertical, area.top, area.bottom, entry.Bounds.Min.Y, corner.bottom), colour)
}

// placeSpan turns a span measured inward from a corner into one on screen and in the atlas, from
// the near side (low) or, mirrored, from the far one (high).
func placeSpan(inward span, low, high, atlasLow int, mirrored bool) span {
	ring := float32(atlasLow)
	if !mirrored {
		return span{float32(low) + inward.screenStart, float32(low) + inward.screenEnd, ring + inward.atlasStart, ring + inward.atlasEnd}
	}
	far := ring + 2*largestDiscRadius
	return span{float32(high) - inward.screenEnd, float32(high) - inward.screenStart, far - inward.atlasEnd, far - inward.atlasStart}
}

// addVisibleQuad adds a quad only when some of it is on the frame: a zoomed border is mostly off
// it, and costs only the strips the frame shows.
func (painter *Painter) addVisibleQuad(column, row span, colour [4]float32) {
	if column.screenEnd <= 0 || row.screenEnd <= 0 ||
		column.screenStart >= float32(painter.frame.right) || row.screenStart >= float32(painter.frame.bottom) {
		return
	}
	painter.addSpanQuad(column, row, colour)
}
