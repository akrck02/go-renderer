package overlay

import (
	"image"
	"image/draw"
	"math"

	"github.com/akrck02/go-renderer/overlay/internal/circlemask"
	"golang.org/x/image/font"
	"golang.org/x/image/math/fixed"
)

// Atlas is one grey image holding the shapes the overlay draws. These are the glyphs of the text,
// the icons, and the discs, rings and soft shadows that round the corners of pills and boxes.
// Every picture is a coverage mask (0 = empty, 255 = covered) that the backend tints when it
// draws it. So a single texture and a single draw call paint the whole overlay.
//
// Pictures are added when first needed and never move. The image may be full during a frame
// (PaintList, PaintScene). Then it first starts again, empty, and the frame is painted again.
// What earlier frames needed (text at the sizes of a zoom passed through) is dropped, and only
// what this frame needs is drawn again.
//
// It doubles in size, keeping what it had in the same place, in only two cases. One is when a
// frame's pictures do not fit it empty. The other is when the same picture keeps coming back
// after being dropped (two text sizes in turn). So it does not empty itself every frame. Version changes whenever
// pixels change, so the backend knows to upload the image again.
type Atlas struct {
	Image   *image.Alpha
	Version int

	shelves shelves
	entries map[entryKey]atlasEntry
	full    bool // a picture found no room at the largest side: it is not drawn
	// refusedGlyph is why a glyph was last not drawn (GlyphTooLarge), until the painter reports it
	refusedGlyph error
	// restartable says the atlas may start again, empty, rather than grow, for a picture that
	// finds no room (the painter's first pass over a frame); restarted says it did
	restartable, restarted bool
	// dropped holds the entries the last start again let go, and cameBackLastTime says whether
	// the picture that caused that start was among those of the start before: two such starts
	// running grow the atlas instead, so pictures it keeps coming back to settle in it
	dropped          map[entryKey]atlasEntry
	cameBackLastTime bool
	// emptied counts the times the entries were all let go: a copy of some kept elsewhere
	// (lineFace) is stale once it changes
	emptied int
	// whole says the whole image is to be uploaded (new, grown, emptied); else changed is the
	// area pictures were copied into since the last upload (Pending)
	whole   bool
	changed image.Rectangle
}

// atlasEntry is a picture in the atlas: where its pixels are, and where to draw them relative to a
// pen position (for glyphs, the dot on the baseline).
type atlasEntry struct {
	Bounds  image.Rectangle // pixels in the atlas
	Offset  image.Point     // top-left corner of the picture relative to the pen
	Advance float32         // how far the pen moves after a glyph, in pixels
}

// entryKey names a picture: a glyph of a face at a size, or a shape of a size.
type entryKey struct {
	kind      entryKind
	face      faceName
	size      int // pixels
	character rune
	extra     int // ring width, shadow blur; in sixteenths of a pixel for the stretched kinds
}

type entryKind int

const (
	glyphEntry entryKind = iota
	discEntry
	ringEntry
	shadowEntry
	stretchedRingEntry   // a ring rounder than largestDiscRadius, drawn at it (stretchedRing)
	stretchedShadowEntry // a shadow wider than largestDiscRadius, drawn at it (stretchedShadow)
)

// sixteenths is how finely a stretched ring's width and a stretched shadow's blur are told apart
// in the atlas's keys, per pixel of the drawn picture.
const sixteenths = 16

// entryPadding keeps one empty pixel around every picture, so linear filtering never mixes
// neighbours.
const entryPadding = 1

const initialAtlasSize = 512
const maximumAtlasSize = 8192

// newAtlas returns an empty atlas.
func newAtlas() *Atlas {
	atlas := &Atlas{Image: image.NewAlpha(image.Rect(0, 0, initialAtlasSize, initialAtlasSize)),
		entries: map[entryKey]atlasEntry{}, dropped: map[entryKey]atlasEntry{}, Version: 1, whole: true,
		shelves: shelves{side: initialAtlasSize, margin: entryPadding}}
	atlas.shelves.limit(initialAtlasSize, maximumAtlasSize, maximumAtlasSize)
	return atlas
}

// shelves packs rectangles into a square image, in rows from left to right (a shelf packer), each
// with a margin of its own around it that no neighbour shares. When none is left, the square
// doubles, keeping what it holds where it was.
type shelves struct {
	side                        int // the square's side, in pixels: 0 before it is made
	smallestSide, largestSide   int // the side it is first made with, and the most it grows to
	margin                      int // pixels kept around each rectangle
	cursorX, cursorY, rowHeight int // where the row being filled has room, and its height
}

// place finds room for a width × height rectangle and returns where it is, without its margin.
// While there is none, it doubles the side (or makes the first) and calls resize with it, so the
// owner makes its image as large; false when the side would pass its largest.
func (packer *shelves) place(width, height int, resize func(side int)) (image.Rectangle, bool) {
	outerWidth, outerHeight := width+2*packer.margin, height+2*packer.margin
	for !packer.fits(outerWidth, outerHeight) {
		side := max(packer.side*2, packer.smallestSide)
		if side > packer.largestSide || side <= packer.side { // a side of 0 never grows: nothing fits
			return image.Rectangle{}, false
		}
		resize(side)
		packer.side = side
	}
	if packer.cursorX+outerWidth > packer.side {
		packer.cursorX, packer.cursorY, packer.rowHeight = 0, packer.cursorY+packer.rowHeight, 0
	}
	origin := image.Pt(packer.cursorX+packer.margin, packer.cursorY+packer.margin)
	packer.cursorX += outerWidth
	packer.rowHeight = max(packer.rowHeight, outerHeight)
	return image.Rectangle{Min: origin, Max: origin.Add(image.Pt(width, height))}, true
}

// fits tells whether a rectangle, with its margin, fits on the current row or on a new one.
func (packer *shelves) fits(outerWidth, outerHeight int) bool {
	if outerWidth > packer.side {
		return false
	}
	if packer.cursorX+outerWidth <= packer.side {
		return packer.cursorY+outerHeight <= packer.side
	}
	return packer.cursorY+packer.rowHeight+outerHeight <= packer.side
}

// usedArea is about how many pixels the rows placed so far take: every row above the current one
// across the whole side, and the current row up to the cursor.
func (packer *shelves) usedArea() int {
	return packer.cursorY*packer.side + packer.cursorX*packer.rowHeight
}

// limit sets the sides the square may take: it grows to maximum, or to largest when that is less
// (a device's largest texture), and is first made initial pixels a side, or largest when that is
// less.
func (packer *shelves) limit(initial, maximum, largest int) {
	packer.largestSide = min(maximum, largest)
	packer.smallestSide = min(initial, packer.largestSide)
}

// empty forgets every rectangle placed, keeping the side.
func (packer *shelves) empty() {
	packer.cursorX, packer.cursorY, packer.rowHeight = 0, 0, 0
}

// Size returns the side of the square image, in pixels.
func (atlas *Atlas) Size() int { return atlas.Image.Bounds().Dx() }

// limitSide keeps the atlas within largest pixels a side, for a device whose textures are no
// larger. An atlas already larger starts again, empty, at that side: what it held is drawn again
// when next needed.
func (atlas *Atlas) limitSide(largest int) {
	atlas.shelves.limit(initialAtlasSize, maximumAtlasSize, largest)
	side := atlas.shelves.largestSide
	if atlas.Size() <= side {
		return
	}
	atlas.Image = image.NewAlpha(image.Rect(0, 0, side, side))
	atlas.shelves.side = side
	atlas.shelves.empty()
	clear(atlas.entries)
	atlas.emptied++
	atlas.whole = true
	atlas.Version++
}

// beginFrame lets the atlas start again during the frame about to be painted.
func (atlas *Atlas) beginFrame() { atlas.restartable = true }

// Pending tells what to upload: the whole image, or only the area pictures were copied into since
// the last upload (empty when nothing changed). A frame that draws a few new characters sends
// those, not the whole image again.
func (atlas *Atlas) Pending() (whole bool, area image.Rectangle) { return atlas.whole, atlas.changed }

// Uploaded forgets what Pending told.
func (atlas *Atlas) Uploaded() { atlas.whole, atlas.changed = false, image.Rectangle{} }

// store keeps a picture just drawn under its key: its mask copied into free space, and the entry
// that says how to place it. Each picture's method looks its key up first and draws only on a
// miss, so a frame that asks for pictures it has drawn draws and allocates nothing.
func (atlas *Atlas) store(key entryKey, mask *image.Alpha, entry atlasEntry) atlasEntry {
	if mask != nil && !mask.Bounds().Empty() {
		entry.Bounds = atlas.place(key, mask)
	}
	atlas.entries[key] = entry
	return entry
}

// place copies a mask into free space and returns where it went: an empty rectangle when the
// atlas is full at its largest.
func (atlas *Atlas) place(key entryKey, mask *image.Alpha) image.Rectangle {
	atlas.restartIfFull(key, mask)
	bounds, placed := atlas.shelves.place(mask.Bounds().Dx(), mask.Bounds().Dy(), atlas.resize)
	if !placed {
		atlas.full = true
		return image.Rectangle{}
	}
	copyAlpha(atlas.Image, bounds, mask, mask.Bounds().Min)
	atlas.changed = atlas.changed.Union(bounds)
	atlas.Version++
	return bounds
}

// restartIfFull empties the atlas, keeping its side, when a mask finds no room in it and it may
// start again: the painter paints the frame again on the empty atlas, and the atlas grows only if
// one frame's pictures do not fit. When the picture that finds no room is one the last start
// again let go, twice running, the atlas grows instead: text that keeps coming back (two sizes in
// turn, a pinch rocking between them) would otherwise empty it at every frame, while a zoom passing
// through sizes it rarely comes back to keeps it small.
func (atlas *Atlas) restartIfFull(key entryKey, mask *image.Alpha) {
	outerWidth, outerHeight := mask.Bounds().Dx()+2*atlas.shelves.margin, mask.Bounds().Dy()+2*atlas.shelves.margin
	if !atlas.restartable || atlas.restarted || atlas.shelves.usedArea() == 0 || atlas.shelves.fits(outerWidth, outerHeight) {
		return
	}
	_, cameBack := atlas.dropped[key]
	if cameBack && atlas.cameBackLastTime {
		return
	}
	atlas.cameBackLastTime = cameBack
	atlas.shelves.empty()
	atlas.dropped, atlas.entries = atlas.entries, atlas.dropped // kept to tell what comes back
	clear(atlas.entries)
	atlas.emptied++
	clear(atlas.Image.Pix) // a picture's empty margin must not show what was there before
	atlas.restarted, atlas.whole = true, true
	atlas.Version++
}

// copyAlpha copies the pixels of from starting at fromMin into the area of into, a row at a time:
// image/draw has no fast path between two *image.Alpha and reads them a pixel at a time through the
// colour model, most of what drawing a new text size cost.
func copyAlpha(into *image.Alpha, area image.Rectangle, from *image.Alpha, fromMin image.Point) {
	shift := fromMin.Sub(area.Min) // from a pixel of into to its pixel in from
	area = area.Intersect(into.Rect).Intersect(from.Rect.Sub(shift))
	width := area.Dx()
	for y := area.Min.Y; y < area.Max.Y; y++ {
		start := into.PixOffset(area.Min.X, y)
		fromStart := from.PixOffset(area.Min.X+shift.X, y+shift.Y)
		copy(into.Pix[start:start+width], from.Pix[fromStart:fromStart+width])
	}
}

// resize makes the image side pixels wide, keeping every picture where it was.
func (atlas *Atlas) resize(side int) {
	larger := image.NewAlpha(image.Rect(0, 0, side, side))
	copyAlpha(larger, atlas.Image.Bounds(), atlas.Image, image.Point{})
	atlas.Image = larger
	atlas.whole = true
	atlas.Version++
}

// largestDiscRadius is the largest disc drawn, in pixels: a corner rounder than this is its
// quarter stretched (ninePatch), its edge a little softer, rather than a mask of its own, which a
// map's pin zoomed to thousands of pixels would make hundreds of megabytes, every frame of a zoom.
const largestDiscRadius = 256

// disc returns a filled circle of a radius, anti-aliased, no larger than largestDiscRadius; its
// quarters are the corners of pills.
func (atlas *Atlas) disc(radius int) atlasEntry {
	radius = min(radius, largestDiscRadius)
	key := entryKey{kind: discEntry, size: radius}
	if entry, found := atlas.entries[key]; found {
		return entry
	}
	return atlas.store(key, circlemask.Disc(radius), atlasEntry{})
}

// ring returns the outline of a circle, width pixels thick inside the radius: the pill borders.
// A ring rounder than largestDiscRadius is drawn at it and stretched (stretchedRing).
func (atlas *Atlas) ring(radius, width int) atlasEntry {
	if radius > largestDiscRadius && !cutIntoStrips(radius, width) {
		return atlas.stretchedRing(radius, width)
	}
	if radius > largestDiscRadius {
		radius, width = largestDiscRadius, cutFromWidth(width) // the ring it is cut from (paintRing)
	}
	key := entryKey{kind: ringEntry, size: radius, extra: width}
	if entry, found := atlas.entries[key]; found {
		return entry
	}
	return atlas.store(key, circlemask.Ring(radius, float64(width)), atlasEntry{})
}

// stretchedRing is a ring drawn at largestDiscRadius with its width shrunk by as much, which the
// nine-patch stretches back over the corner: the border keeps its weight, a thin one blurred over
// radius/largestDiscRadius pixels. A zoom that grows width with the radius finds the same one.
func (atlas *Atlas) stretchedRing(radius, width int) atlasEntry {
	shrunk := float64(width) * largestDiscRadius / float64(radius)
	// at least a sixteenth, so a thin border on a huge circle stays faint rather than gone
	key := entryKey{kind: stretchedRingEntry, size: largestDiscRadius, extra: max(1, int(math.Round(shrunk*sixteenths)))}
	if entry, found := atlas.entries[key]; found {
		return entry
	}
	return atlas.store(key, circlemask.Ring(largestDiscRadius, float64(key.extra)/sixteenths), atlasEntry{})
}

// shadow returns a soft disc: solid up to radius minus blur, fading out to radius plus blur. Its
// side is 2·(radius+blur), so its corners are radius+blur wide.
// A shadow wider than largestDiscRadius is drawn at it and stretched (stretchedShadow).
func (atlas *Atlas) shadow(radius, blur int) atlasEntry {
	if radius+blur > largestDiscRadius {
		return atlas.stretchedShadow(radius, blur)
	}
	key := entryKey{kind: shadowEntry, size: radius, extra: blur}
	if entry, found := atlas.entries[key]; found {
		return entry
	}
	return atlas.store(key, circlemask.Shadow(float64(radius), float64(blur)), atlasEntry{})
}

// stretchedShadow is a shadow drawn largestDiscRadius wide, its radius and blur shrunk by as
// much, which the nine-patch stretches back: a soft edge loses nothing to the stretch.
func (atlas *Atlas) stretchedShadow(radius, blur int) atlasEntry {
	shrunk := float64(blur) * largestDiscRadius / float64(radius+blur)
	key := entryKey{kind: stretchedShadowEntry, size: largestDiscRadius, extra: int(math.Round(shrunk * sixteenths))}
	if entry, found := atlas.entries[key]; found {
		return entry
	}
	blurDrawn := float64(key.extra) / sixteenths
	return atlas.store(key, circlemask.Shadow(largestDiscRadius-blurDrawn, blurDrawn), atlasEntry{})
}

// glyph returns the picture of a character in a face of the fonts, drawing it into the atlas the
// first time. The entry's offset places the picture relative to the dot on the baseline.
func (atlas *Atlas) glyph(loaded *fonts, name faceName, size int, character rune) atlasEntry {
	key := entryKey{kind: glyphEntry, face: name, size: size, character: character}
	if entry, found := atlas.entries[key]; found {
		return entry
	}
	mask, entry, err := rasteriseGlyph(loaded.faceFor(name, size, character), size, character)
	if err != nil {
		atlas.refusedGlyph = err // kept, with its entry, until the painter reports it
	}
	return atlas.store(key, mask, entry)
}

// rasteriseGlyph draws a character of a face of size pixels into a mask of its own, and says
// where it sits. A character the face lacks draws nothing and takes no room (face.Glyph would
// rasterise the font's .notdef first, of any size). A glyph larger than largestGlyphInEms is not
// drawn (GlyphTooLarge), but keeps its advance, so the text around it keeps its place.
func rasteriseGlyph(face font.Face, size int, character rune) (*image.Alpha, atlasEntry, error) {
	if face == nil {
		return nil, atlasEntry{}, nil
	}
	outline, advance, found := face.GlyphBounds(character)
	if !found {
		return nil, atlasEntry{}, nil
	}
	if isTooLarge(outline, size) {
		return nil, atlasEntry{Advance: toPixels(advance)}, GlyphTooLarge
	}
	bounds, mask, maskPoint, advance, _ := face.Glyph(fixed.Point26_6{}, character) // found, as its bounds were
	entry := atlasEntry{Offset: bounds.Min, Advance: toPixels(advance)}
	if bounds.Empty() {
		return nil, entry, nil
	}
	copied := image.NewAlpha(image.Rect(0, 0, bounds.Dx(), bounds.Dy()))
	if alpha, isAlpha := mask.(*image.Alpha); isAlpha { // what the fonts give: copied a row at a time
		copyAlpha(copied, copied.Bounds(), alpha, maskPoint)
		return copied, entry, nil
	}
	draw.Draw(copied, copied.Bounds(), mask, maskPoint, draw.Src)
	return copied, entry, nil
}

// paintGlyph draws one character with its dot at (x, y) and returns its entry.
func (painter *atlasPainter) paintGlyph(face faceName, size int, character rune, x, y int, colour [4]float32) atlasEntry {
	return painter.placeGlyph(painter.atlas.glyph(painter.fonts, face, size, character), x, y, colour)
}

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
