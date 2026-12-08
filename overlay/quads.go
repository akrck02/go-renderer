package overlay

import "image"

// frameQuads are the quads a frame is painted with, and the frame they fall on, in pixels:
// what every part of the painter writes to, so a part that needs nothing else is a method here.
type frameQuads struct {
	quads []Quad
	frame rectangle
}

// span is a stretch of the screen and the stretch of the atlas drawn on it, along one axis.
type span struct{ screenStart, screenEnd, atlasStart, atlasEnd float32 }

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

// placeGlyph adds the quad of a glyph's atlas entry with its dot at x, y, and returns the entry.
func (quads *frameQuads) placeGlyph(entry atlasEntry, x, y int, colour [4]float32) atlasEntry {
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
// keep their size, or are stretched from a picture whose corners are smaller; the middle row and
// column of the picture stretch along the edges, and its centre pixel fills the middle when
// fillCentre is set.
func (quads *frameQuads) ninePatch(entry atlasEntry, area rectangle, corner int, colour [4]float32, fillCentre bool) {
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

func faded(colour [4]float32, opacity float32) [4]float32 {
	colour[3] *= opacity
	return colour
}
