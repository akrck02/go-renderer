package overlay

import "math"

// A round border wider in radius than largestDiscRadius is not stretched from a smaller ring: a
// line would be blurred over radius/largestDiscRadius pixels into a haze. Its corners are cut
// instead into strips a few pixels across, each copied pixel for pixel from a ring drawn
// largestDiscRadius in radius, at the same angle on the circle: the outer half of the band from
// that ring's outer edge, the inner half from its inner edge. Along a short strip the two arcs
// bend alike to within a fraction of a pixel, so the line stays as crisp and as strong as on a
// small circle, and the one ring serves every radius: a zoom adds no picture.

// largeRingStrip is how many pixels across each strip of a large border's corner is: the drawn
// ring's arc bends from the large one's by at most strip²/(4·largestDiscRadius), under a pixel's
// quarter here.
const largeRingStrip = 12

// Which borders are cut into strips. Each strip is read at the angle of the edge it lines up
// with, so the band's inner edge must cross every row strip, which run from the outer edge's 45°
// point, at about 29% of the corner in; and where the inner edge crosses them nearly flat, the
// drawn ring, more curved, drifts from it. A border up to the drawn ring's own 45° point
// (alwaysCutRing) bends in the drawn ring as it does on screen; a wider one is cut while it is
// under cutShare of the radius, up to thickestCutRing, whose drawn ring keeps a hole. Measured at
// every degree, both edges then stay within a pixel. Any other border is stretched.
const (
	alwaysCutRing   = 74
	thickestCutRing = 200
	cutShare        = 0.15
)

// cutIntoStrips tells whether a round border of radius and width is drawn in strips (paintRing)
// rather than stretched (stretchedRing).
func cutIntoStrips(radius, width int) bool {
	if radius <= largestDiscRadius || width > thickestCutRing {
		return false
	}
	return width <= alwaysCutRing || float64(width) <= cutShare*float64(radius)
}

// paintRing draws a border width pixels thick inside the area, its corners round to radius.
func (painter *atlasPainter) paintRing(area rectangle, radius, width int, colour [4]float32) {
	corner := min(radius, area.width()/2, area.height()/2)
	if !cutIntoStrips(corner, width) {
		painter.ninePatch(painter.atlas.ring(radius, width), area, radius, colour, false)
		return
	}
	entry := painter.atlas.ring(largestDiscRadius, cutFromWidth(width))
	if entry.Bounds.Empty() || colour[3] <= 0 {
		return
	}
	for _, right := range [2]bool{false, true} {
		for _, bottom := range [2]bool{false, true} {
			painter.paintLargeRingCorner(entry, area, ringCorner{corner, width, cutFromWidth(width), right, bottom}, colour)
		}
	}
	painter.paintLargeRingSides(entry, area, ringCorner{radius: corner, width: width, drawnWidth: cutFromWidth(width)}, colour)
}

// cutFromWidth is the width of the drawn ring a border of width is cut from: its own, while it
// bends in the drawn ring as on screen (alwaysCutRing), so a zoom of a border of one width keeps
// one picture; a thicker one, its width rounded up to a step of cutWidthStep: each edge is lined
// up on its own (ringCorner.pieces), so a wider drawn ring serves as well, and a zoom that
// thickens the border adds a few pictures, not one for each width. A drawn ring much wider than
// the border has an inner edge too curved for it, so the step stays small.
func cutFromWidth(width int) int {
	if width <= alwaysCutRing {
		return width
	}
	return min(thickestCutRing, (width+cutWidthStep-1)/cutWidthStep*cutWidthStep)
}

// cutWidthStep is the step, in pixels, of the drawn rings borders thicker than alwaysCutRing are
// cut from: six serve every width up to thickestCutRing.
const cutWidthStep = 25

// paintLargeRingSides draws the four straight sides between the corners, each the drawn ring's
// middle row or column, stretched along the side only, so the line keeps its width: its outer
// half read from the drawn ring's outer edge and its inner half from its inner edge.
func (quads *frameQuads) paintLargeRingSides(entry atlasEntry, area rectangle, corner ringCorner, colour [4]float32) {
	side := float32(largestDiscRadius)
	left, top := float32(entry.Bounds.Min.X), float32(entry.Bounds.Min.Y)
	middleX, middleY := side-0.5, side-0.5
	along := [2]span{
		{float32(area.left + corner.radius), float32(area.right - corner.radius), middleX, middleX},
		{float32(area.top + corner.radius), float32(area.bottom - corner.radius), middleY, middleY},
	}
	half := float64(corner.width) / 2
	inward := float64(corner.drawnWidth - corner.width) // how much deeper the drawn inner edge is
	for _, across := range [2]span{
		spanFrom(0, half, 0),
		spanFrom(half, float64(corner.width)+1, -inward),
	} {
		for _, far := range [2]bool{false, true} {
			column := along[0]
			column.atlasStart, column.atlasEnd = column.atlasStart+left, column.atlasEnd+left
			quads.addSpanQuad(column, placeSpan(across, area.top, area.bottom, entry.Bounds.Min.Y, far), colour)
			row := along[1]
			row.atlasStart, row.atlasEnd = row.atlasStart+top, row.atlasEnd+top
			quads.addSpanQuad(placeSpan(across, area.left, area.right, entry.Bounds.Min.X, far), row, colour)
		}
	}
}

// ringCorner is one corner of a large border: its radius and width, the width of the drawn ring
// it is cut from, and which corner it is.
type ringCorner struct {
	radius, width, drawnWidth int
	right, bottom             bool
}

// paintLargeRingCorner draws a corner in strips: rows from the side to the 45° point, columns from
// there to the top or bottom, so that no pixel is drawn twice. Distances are measured inward from
// the corner of the area, along and across (see ringCorner.pieces).
func (quads *frameQuads) paintLargeRingCorner(entry atlasEntry, area rectangle, corner ringCorner, colour [4]float32) {
	diagonal := float64(corner.radius) * (1 - 1/math.Sqrt2) // where the outer edge meets the 45° line
	for _, column := range [2]bool{false, true} {
		for start := diagonal; start < float64(corner.radius); start += largeRingStrip {
			end := min(start+largeRingStrip, float64(corner.radius))
			if !quads.alongShown(area, corner, start, end, column) {
				continue // a zoomed border is mostly off the frame: skip working its pieces out
			}
			for _, piece := range corner.pieces(start, end) {
				if column { // past the 45° line, the rows drew it
					piece.across.screenEnd = min(piece.across.screenEnd, float32(diagonal))
					piece.across.atlasEnd = piece.across.atlasStart + piece.across.screenEnd - piece.across.screenStart
				}
				quads.addRingQuad(entry, area, corner, span{float32(start), float32(end), 0, 0}, piece, column, colour)
			}
		}
	}
}

// alongShown tells whether a strip from along = start to end lies, along its side, on the frame.
func (quads *frameQuads) alongShown(area rectangle, corner ringCorner, start, end float64, column bool) bool {
	along := span{screenStart: float32(start), screenEnd: float32(end)}
	if column {
		placed := placeSpan(along, area.left, area.right, 0, corner.right)
		return placed.screenEnd > 0 && placed.screenStart < float32(quads.frame.right)
	}
	placed := placeSpan(along, area.top, area.bottom, 0, corner.bottom)
	return placed.screenEnd > 0 && placed.screenStart < float32(quads.frame.bottom)
}

// ringPiece is part of a strip read from the drawn ring: its stretch across, on screen and in
// the drawn ring, and the drawn ring's distance along that the strip's middle reads.
type ringPiece struct {
	across      span
	drawnMiddle float64
}

// pieces is where the band crosses a strip from along = start to end (measured inward from the
// corner), as two pieces split at the band's middle: the outer half lined up on the outer edge,
// read from the drawn ring at the outer circle's angle, and the inner half lined up on the inner
// edge, at the inner circle's angle. One piece for the whole band would line up one edge only: the
// drawn ring is wider for its radius, so at 45° its band is a couple of pixels thicker across a
// row. Each piece reads the drawn ring's rows one for one, a whole number of pixels from the
// screen's on both axes, so each screen pixel's centre reads a texel's centre and the GPU's
// smooth sampling adds no blur: a line keeps its strength, each edge within a pixel. The outer
// piece starts a pixel outside the outer edge at the strip's far end, and the inner one ends a
// pixel inside the inner edge at its near end, so the anti-aliased edges are copied whole.
func (corner ringCorner) pieces(start, end float64) [2]ringPiece {
	radius, width, drawn := float64(corner.radius), float64(corner.width), float64(largestDiscRadius)
	drawnInner := drawn - float64(corner.drawnWidth)
	middle := (start + end) / 2
	split := (edgeAcross(radius, radius, middle) + edgeAcross(radius, radius-width, middle)) / 2
	outer := corner.edgePiece(radius, drawn, middle)
	outerStart := edgeAcross(drawn, drawn, outer.drawnMiddle+(end-middle)) - 1
	outer.across = spanFrom(outerStart+outer.offset, split, outer.offset)
	inner := corner.edgePiece(radius-width, drawnInner, middle)
	innerEnd := edgeAcross(drawn, drawnInner, inner.drawnMiddle-(middle-start)) + 1
	inner.across = spanFrom(split, innerEnd+inner.offset, inner.offset)
	return [2]ringPiece{outer.ringPiece, inner.ringPiece}
}

// edgePiece is a piece lined up on one edge of the band, a circle of edge radius on screen and
// drawnEdge in the drawn ring: the drawn ring's distance along at the same angle as the strip's
// middle, and how far the drawn edge is moved across to meet the screen's, both in whole pixels.
func (corner ringCorner) edgePiece(edge, drawnEdge, middle float64) linedUpPiece {
	radius, drawn := float64(corner.radius), float64(largestDiscRadius)
	drawnMiddle := middle + math.Round(drawn-drawnEdge*(radius-middle)/edge-middle)
	offset := math.Round(edgeAcross(radius, edge, middle) - edgeAcross(drawn, drawnEdge, drawnMiddle))
	return linedUpPiece{ringPiece{drawnMiddle: drawnMiddle}, offset}
}

// linedUpPiece is a ringPiece with how far across the drawn ring is moved to meet the screen.
type linedUpPiece struct {
	ringPiece
	offset float64
}

// spanFrom is a span from start to end on screen, read offset pixels nearer in the drawn ring.
func spanFrom(start, end, offset float64) span {
	return span{float32(start), float32(end), float32(start - offset), float32(end - offset)}
}

// edgeAcross is how far inward from the corner a circle of edge radius, centred radius from the
// corner along both sides, is crossed at a distance along: where the band's outer or inner edge is.
// Past the circle it is the centre's distance.
func edgeAcross(radius, edge, along float64) float64 {
	off := radius - along
	return radius - math.Sqrt(max(0, edge*edge-off*off))
}

// addRingQuad places a piece of a strip of a large border's corner on screen and reads it from the
// drawn ring. A row strip runs along the side's height, a column strip along its width; the right
// and bottom corners are mirrored, on screen and in the drawn ring alike.
func (quads *frameQuads) addRingQuad(entry atlasEntry, area rectangle, corner ringCorner, along span, piece ringPiece, column bool, colour [4]float32) {
	middle := (along.screenStart + along.screenEnd) / 2
	drawnMiddle := float32(piece.drawnMiddle)
	drawnLong := span{along.screenStart, along.screenEnd, drawnMiddle - (middle - along.screenStart), drawnMiddle + (along.screenEnd - middle)}
	horizontal, vertical := piece.across, drawnLong
	if column {
		horizontal, vertical = drawnLong, piece.across
	}
	quads.addVisibleQuad(placeSpan(horizontal, area.left, area.right, entry.Bounds.Min.X, corner.right),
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
func (quads *frameQuads) addVisibleQuad(column, row span, colour [4]float32) {
	if column.screenEnd <= 0 || row.screenEnd <= 0 ||
		column.screenStart >= float32(quads.frame.right) || row.screenStart >= float32(quads.frame.bottom) {
		return
	}
	quads.addSpanQuad(column, row, colour)
}
