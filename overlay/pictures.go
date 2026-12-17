package overlay

import (
	"image"
	"image/draw"

	"github.com/akrck02/go-renderer/draw2d"
	"github.com/akrck02/go-renderer/internal/fitting"
	"github.com/akrck02/go-renderer/scene"
	scaling "golang.org/x/image/draw"
)

// Pictures is the second atlas: the colours of the images a draw list shows (photos, a video's
// frames), side by side in one RGBA image. A picture's quads read their colours here. They read
// their coverage (the rounded corners) in the grey Atlas. So images are drawn in the same single
// draw call as everything else.
//
// A picture is copied in the first time it is drawn, and copied again into the same place when it
// changes (draw2d.Image.Changed). When no room is left, the image grows. At its largest, it is
// emptied and holds only the pictures of the frame being drawn. A backend uploads what changed:
// the whole image after it grew or was emptied, else only the areas pictures were copied into.
// The image is made with the first picture: an interface without any needs none.
type Pictures struct {
	Image *image.NRGBA

	entries map[uint64]*pictureEntry
	shelves shelves
	frame   int
	whole   bool              // the whole image is to be uploaded
	changed []image.Rectangle // areas to upload, when not the whole image
	full    bool              // a picture found no room even in an emptied image: it is not drawn
}

// pictureEntry is where a picture is, and which of its versions is there.
type pictureEntry struct {
	bounds    image.Rectangle // its pixels, without the border around them
	version   uint64
	lastFrame int
}

const (
	initialPicturesSize = 1024
	maximumPicturesSize = 4096
	// maximumPictureSide is the longest side a picture keeps: larger photos are scaled down to it,
	// which still fills a phone's screen across.
	maximumPictureSide = 2048
	// pictureBorder is copied from each picture's own edge around it, so linear filtering at the
	// edge reads the picture and not its neighbour.
	pictureBorder = 1
)

// newPictures returns an empty picture atlas, with no image yet.
func newPictures() *Pictures {
	pictures := &Pictures{entries: map[uint64]*pictureEntry{}, shelves: shelves{margin: pictureBorder}}
	pictures.shelves.limit(initialPicturesSize, maximumPicturesSize, maximumPicturesSize)
	return pictures
}

// Size returns the side of the square image, in pixels: 0 before the first picture.
func (pictures *Pictures) Size() int {
	if pictures.Image == nil {
		return 0
	}
	return pictures.Image.Rect.Dx()
}

// Pending tells what to upload: the whole image, or only some areas of it (none when nothing
// changed). The backend calls Uploaded once it has.
func (pictures *Pictures) Pending() (whole bool, areas []image.Rectangle) {
	return pictures.whole, pictures.changed
}

// Uploaded forgets what Pending told.
func (pictures *Pictures) Uploaded() {
	pictures.whole, pictures.changed = false, pictures.changed[:0]
}

// prepare makes sure every picture of a frame is in the atlas, in its latest version.
func (pictures *Pictures) prepare(frame []*draw2d.Image) {
	pictures.frame++
	for _, picture := range frame {
		if !pictures.keep(picture) {
			pictures.emptyFor(frame)
			return
		}
	}
}

// keep copies a picture in when it is new or changed; false when there is no room left.
func (pictures *Pictures) keep(picture *draw2d.Image) bool {
	entry, found := pictures.entries[picture.Number()]
	if found {
		entry.lastFrame = pictures.frame
		if entry.version != picture.Version() {
			pictures.copyInto(entry.bounds, picture)
			entry.version = picture.Version()
		}
		return true
	}
	width, height := keptSize(picture, pictures.longestPicture())
	bounds, placed := pictures.shelves.place(width, height, pictures.resize)
	if !placed {
		return false
	}
	pictures.copyInto(bounds, picture)
	pictures.entries[picture.Number()] = &pictureEntry{bounds: bounds, version: picture.Version(), lastFrame: pictures.frame}
	return true
}

// emptyFor starts the image again with only the pictures of this frame.
func (pictures *Pictures) emptyFor(frame []*draw2d.Image) {
	clear(pictures.entries)
	pictures.shelves.empty()
	pictures.whole, pictures.changed = true, pictures.changed[:0]
	for _, picture := range frame {
		if _, found := pictures.entries[picture.Number()]; !found {
			pictures.full = pictures.full || !pictures.keep(picture) // what does not fit even now is not drawn
		}
	}
}

// keptSize is the size a picture has in the atlas: its own, or scaled down to longestSide.
func keptSize(picture *draw2d.Image, longestSide int) (width, height int) {
	width, height = picture.Size()
	return fitting.FittedSize(width, height, longestSide)
}

// longestPicture is the longest side a picture keeps: maximumPictureSide, or less when the image
// itself may not be that large, so that a picture with its border always fits alone.
func (pictures *Pictures) longestPicture() int {
	return max(min(maximumPictureSide, pictures.shelves.largestSide-2*pictureBorder), 1)
}

// limitSide keeps the image within largest pixels a side, for a device whose textures are no
// larger. An image already larger is forgotten: the next frame makes it again, at most that side.
func (pictures *Pictures) limitSide(largest int) {
	pictures.shelves.limit(initialPicturesSize, maximumPicturesSize, largest)
	if pictures.Size() <= pictures.shelves.largestSide {
		return
	}
	pictures.Image = nil
	pictures.shelves.side = 0
	pictures.shelves.empty()
	clear(pictures.entries)
	pictures.whole, pictures.changed = true, pictures.changed[:0]
}

// resize makes the image side pixels wide, or makes it, keeping every picture where it was.
func (pictures *Pictures) resize(side int) {
	larger := image.NewNRGBA(image.Rect(0, 0, side, side))
	if pictures.Image != nil {
		draw.Draw(larger, pictures.Image.Rect, pictures.Image, image.Point{}, draw.Src)
	}
	pictures.Image, pictures.whole = larger, true
}

// copyInto copies a picture's pixels into its place, scaled to it, and repeats its edge pixels in
// the border around it.
func (pictures *Pictures) copyInto(bounds image.Rectangle, picture *draw2d.Image) {
	source := picture.Pixels
	if bounds.Size() == source.Rect.Size() {
		draw.Draw(pictures.Image, bounds, source, source.Rect.Min, draw.Src)
	} else {
		scaling.BiLinear.Scale(pictures.Image, bounds, source, source.Rect, draw.Src, nil)
	}
	pictures.repeatEdges(bounds)
	if !pictures.whole {
		pictures.changed = append(pictures.changed, bounds.Inset(-pictureBorder))
	}
}

// repeatEdges fills the border around a picture with the picture's own outermost pixels.
func (pictures *Pictures) repeatEdges(bounds image.Rectangle) {
	atlas := pictures.Image
	for x := bounds.Min.X; x < bounds.Max.X; x++ {
		atlas.SetNRGBA(x, bounds.Min.Y-1, atlas.NRGBAAt(x, bounds.Min.Y))
		atlas.SetNRGBA(x, bounds.Max.Y, atlas.NRGBAAt(x, bounds.Max.Y-1))
	}
	for y := bounds.Min.Y - 1; y <= bounds.Max.Y; y++ {
		atlas.SetNRGBA(bounds.Min.X-1, y, atlas.NRGBAAt(bounds.Min.X, y))
		atlas.SetNRGBA(bounds.Max.X, y, atlas.NRGBAAt(bounds.Max.X-1, y))
	}
}

// bounds tells where a picture of this frame is.
func (pictures *Pictures) bounds(picture *draw2d.Image) (image.Rectangle, bool) {
	entry, found := pictures.entries[picture.Number()]
	if !found || entry.lastFrame != pictures.frame {
		return image.Rectangle{}, false
	}
	return entry.bounds, true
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
