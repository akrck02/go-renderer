package nintendo3ds

import "github.com/akrck02/go-renderer/opengl/overlay"

// newFlatPainter is the overlay painter of a FlatRenderer, its atlas and pictures image kept
// within the PICA200's largest texture: left to grow (to 8192 and 4096 pixels), they pass it, and
// what lies past it is never uploaded, so text and pictures vanish from the screens.
func newFlatPainter(fonts overlay.Fonts) (*overlay.Painter, error) {
	painter, err := overlay.NewPainter(fonts)
	if err != nil {
		return nil, err
	}
	painter.SetLargestTextureSide(largestTexture)
	return painter, nil
}

// listLayout is what a painted list's corners were made for. A list whose layout is the same in a
// later frame is drawn again from its corners, without laying it out.
type listLayout struct {
	fingerprint   uint64
	width, height int
	// atlasVersion is the atlas the corners' texture positions point into: its version, not its
	// size, since an atlas another list empties to make room keeps its size, and corners kept
	// across it would read glyphs that are gone
	atlasVersion int
	picturesSize int
}

// layoutOf is the layout of a list with this fingerprint, painted at width × height pixels on
// the painter's atlas as it is now and a pictures texture of picturesSize pixels a side.
func layoutOf(fingerprint uint64, width, height int, painter *overlay.Painter, picturesSize int) listLayout {
	return listLayout{fingerprint: fingerprint, width: width, height: height,
		atlasVersion: painter.Atlas().Version, picturesSize: picturesSize}
}
