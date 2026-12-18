package nintendo3ds

import (
	"math"

	"github.com/akrck02/go-renderer/draw2d"
	"github.com/akrck02/go-renderer/overlay"
)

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

// floatsPerQuadVertex is a corner of an overlay rectangle: screen position 2, atlas position 2,
// colour 4 and picture position 2 (texture positions from 0 to 1, from the top: the tiling has
// already put the rows bottom first).
const floatsPerQuadVertex = 10

// quadRun is rectangles in a row that all show a picture, or none: each run is drawn with its own
// colour stages, in the list's order, so what is painted over what stays the same.
type quadRun struct {
	first, count int // in rectangles
	pictured     bool
}

// writeQuadVertices writes four corners per rectangle into vertices, which holds
// len(quads)·4·floatsPerQuadVertex floats (linear memory, on the console), and lists the runs
// they make. The corners go top-left, bottom-left, bottom-right, top-right: quadIndices make them
// two triangles. Written in place and multiplied rather than divided: on the console's processor
// this is most of what painting an interface costs.
func writeQuadVertices(vertices []float32, runs []quadRun, quads []overlay.Quad, atlasSize, picturesSize int) []quadRun {
	toAtlas, toPictures := 1/float32(atlasSize), 1/float32(max(picturesSize, 1))
	_ = vertices[len(quads)*4*floatsPerQuadVertex-1] // one bounds check for them all
	for index := range quads {
		quad := &quads[index]
		if len(runs) == 0 || runs[len(runs)-1].pictured != quad.Pictured {
			runs = append(runs, quadRun{first: index, pictured: quad.Pictured})
		}
		runs[len(runs)-1].count++
		left, top, right, bottom := quad.Screen[0], quad.Screen[1], quad.Screen[2], quad.Screen[3]
		atlasLeft, atlasTop, atlasRight, atlasBottom := quad.Atlas[0]*toAtlas, quad.Atlas[1]*toAtlas, quad.Atlas[2]*toAtlas, quad.Atlas[3]*toAtlas
		var pictureLeft, pictureTop, pictureRight, pictureBottom float32
		if quad.Pictured {
			pictureLeft, pictureTop, pictureRight, pictureBottom = quad.Picture[0]*toPictures, quad.Picture[1]*toPictures, quad.Picture[2]*toPictures, quad.Picture[3]*toPictures
		}
		corners := vertices[index*4*floatsPerQuadVertex : (index+1)*4*floatsPerQuadVertex]
		writeCorner(corners[0:floatsPerQuadVertex], left, top, atlasLeft, atlasTop, &quad.Color, pictureLeft, pictureTop)
		writeCorner(corners[floatsPerQuadVertex:2*floatsPerQuadVertex], left, bottom, atlasLeft, atlasBottom, &quad.Color, pictureLeft, pictureBottom)
		writeCorner(corners[2*floatsPerQuadVertex:3*floatsPerQuadVertex], right, bottom, atlasRight, atlasBottom, &quad.Color, pictureRight, pictureBottom)
		writeCorner(corners[3*floatsPerQuadVertex:4*floatsPerQuadVertex], right, top, atlasRight, atlasTop, &quad.Color, pictureRight, pictureTop)
	}
	return runs
}

func writeCorner(corner []float32, x, y, atlasX, atlasY float32, colour *[4]float32, pictureX, pictureY float32) {
	_ = corner[floatsPerQuadVertex-1]
	corner[0], corner[1], corner[2], corner[3] = x, y, atlasX, atlasY
	corner[4], corner[5], corner[6], corner[7] = colour[0], colour[1], colour[2], colour[3]
	corner[8], corner[9] = pictureX, pictureY
}

// maxQuadsPerList is how many rectangles one painted list can have: their corners are numbered
// with 16 bits. More are left out.
const maxQuadsPerList = 65536 / 4

// quickFingerprint sums up what a list draws in one number, as draw2d.List.Fingerprint does but
// mixing the values straight in, without writing them out as bytes first: it runs every frame
// on the console, to tell whether the list drew the same as the frame before.
func quickFingerprint(list *draw2d.List) uint64 {
	hash := uint64(14695981039346656037)
	for index := range list.Commands {
		command := &list.Commands[index]
		hash = mixed(hash, uint32(command.Kind)|uint32(command.Layer)<<8|uint32(command.Weight)<<16|uint32(boolToInt(command.HasClip))<<24)
		for _, value := range [...]float32{
			command.Area.X, command.Area.Y, command.Area.Width, command.Area.Height,
			command.Clip.X, command.Clip.Y, command.Clip.Width, command.Clip.Height,
			command.Radius, command.BorderWidth, command.Blur, command.Size, command.Baseline,
			command.Fill[0], command.Fill[1], command.Fill[2], command.Fill[3],
			command.Border[0], command.Border[1], command.Border[2], command.Border[3],
		} {
			hash = mixed(hash, math.Float32bits(value))
		}
		for position := range len(command.Text) {
			hash = mixed(hash, uint32(command.Text[position]))
		}
		hash = mixed(hash, 0xff) // so "ab"+"c" and "a"+"bc" differ
		if command.Picture != nil {
			hash = mixed(hash, uint32(command.Picture.Number()))
			hash = mixed(hash, uint32(command.Picture.Version()))
			hash = mixed(hash, uint32(boolToInt(command.Picture.Sharp)))
		}
	}
	return hash
}

// mixed is a hash with a value mixed in, FNV-1a style a word at a time.
func mixed(hash uint64, value uint32) uint64 {
	return (hash ^ uint64(value)) * 1099511628211
}
