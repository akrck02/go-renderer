package overlay

import (
	"math"
	"testing"

	"github.com/akrck02/go-renderer/draw2d"
	"github.com/akrck02/go-renderer/scene"
)

// coverageAt is how much of a quad list's colour the screen shows at a point, as the GPU draws
// it: the point's pixel is coloured by each quad over that pixel's centre, which reads the atlas
// there with smooth (bilinear) sampling, as gles and opengl set it; it also tells how many quads
// cover the pixel.
func coverageAt(quads []Quad, atlas *Atlas, x, y float32) (float64, int) {
	centreX, centreY := float32(math.Floor(float64(x)))+0.5, float32(math.Floor(float64(y)))+0.5
	uncovered, covering := 1.0, 0
	for _, quad := range quads {
		screen, inAtlas := quad.Screen, quad.Atlas
		if centreX < screen[0] || centreX >= screen[2] || centreY < screen[1] || centreY >= screen[3] {
			continue
		}
		covering++
		atlasX := inAtlas[0] + (centreX-screen[0])/(screen[2]-screen[0])*(inAtlas[2]-inAtlas[0])
		atlasY := inAtlas[1] + (centreY-screen[1])/(screen[3]-screen[1])*(inAtlas[3]-inAtlas[1])
		uncovered *= 1 - smoothAlphaAt(atlas, atlasX, atlasY)*float64(quad.Color[3])
	}
	return 1 - uncovered, covering
}

// strongestNear is the strongest any pixel shows of a quad list's colour among those whose centre
// is within a pixel and a half of a point: how strong a line through that point looks. A line one
// pixel wide always has a pixel centre within half a pixel of its middle there, and a pixel and a
// half either way along the line holds one; a gap the eye would read as a dash has none.
func strongestNear(quads []Quad, atlas *Atlas, x, y float64) float64 {
	const reach = 1.5
	strongest := 0.0
	for row := math.Floor(y - reach); row <= y+reach; row++ {
		for column := math.Floor(x - reach); column <= x+reach; column++ {
			if math.Hypot(column+0.5-x, row+0.5-y) > reach {
				continue
			}
			strength, _ := coverageAt(quads, atlas, float32(column+0.5), float32(row+0.5))
			strongest = max(strongest, strength)
		}
	}
	return strongest
}

// smoothAlphaAt is the atlas's opacity at a point, blended from the four nearest texel centres.
func smoothAlphaAt(atlas *Atlas, x, y float32) float64 {
	left, top := math.Floor(float64(x)-0.5), math.Floor(float64(y)-0.5)
	acrossShare, downShare := float64(x)-0.5-left, float64(y)-0.5-top
	at := func(column, row float64) float64 {
		return float64(atlas.Image.AlphaAt(int(column), int(row)).A) / 255
	}
	upper := at(left, top)*(1-acrossShare) + at(left+1, top)*acrossShare
	lower := at(left, top+1)*(1-acrossShare) + at(left+1, top+1)*acrossShare
	return upper*(1-downShare) + lower*downShare
}

// A border on a circle far larger than largestDiscRadius is drawn where the circle is, as a line
// of its own width, at every angle: strong on its middle, drawn once there, and clear a couple of
// pixels to either side.
func TestALargeBorderIsACrispLineOnItsCircle(test *testing.T) {
	const radius = 3000
	for _, width := range []float64{1, 24, 150} {
		for degrees := 5.0; degrees < 360; degrees += 25 {
			angle := degrees * math.Pi / 180
			middle := radius - width/2
			centreX, centreY := 400-middle*math.Cos(angle), 300-middle*math.Sin(angle)
			painter, err := NewPainter(Fonts{})
			if err != nil {
				test.Fatal(err)
			}
			circle := &draw2d.List{}
			circle.Rectangle(draw2d.Rectangle{X: float32(centreX - radius), Y: float32(centreY - radius), Width: 2 * radius, Height: 2 * radius},
				radius, draw2d.Color{}, draw2d.Color{0, 0, 0, 1}, float32(width))
			quads := painter.Paint(&scene.Overlay{Drawing: circle}, nil, Frame{Width: 800, Height: 600, Scale: 1})
			at := func(distance float64) (float64, int) {
				return coverageAt(quads, painter.atlas, float32(centreX+distance*math.Cos(angle)), float32(centreY+distance*math.Sin(angle)))
			}
			lineX, lineY := centreX+middle*math.Cos(angle), centreY+middle*math.Sin(angle)
			if strength := strongestNear(quads, painter.atlas, lineX, lineY); strength < 0.5 {
				test.Errorf("width %v at %v°: the line is covered at most %.2f", width, degrees, strength)
			}
			if _, covering := at(middle); covering != 1 {
				test.Errorf("width %v at %v°: the line's middle is drawn by %d quads", width, degrees, covering)
			}
			for _, beside := range []float64{radius + 2, radius - width - 2} {
				if strength, _ := at(beside); strength > 0.1 {
					test.Errorf("width %v at %v°: %.1f from the centre is covered %.2f", width, degrees, beside, strength)
				}
			}
		}
	}
}

// A large border costs only the strips the frame shows: a circle far past the frame draws a few
// hundred quads, not one for every strip around it.
func TestALargeBorderDrawsOnlyWhatTheFrameShows(test *testing.T) {
	painter, err := NewPainter(Fonts{})
	if err != nil {
		test.Fatal(err)
	}
	const side = 24000
	circle := &draw2d.List{}
	circle.Rectangle(draw2d.Rectangle{X: -side + 400, Y: 300 - side/2, Width: side, Height: side}, side/2,
		draw2d.Color{}, draw2d.Color{0, 0, 0, 1}, 2)
	if quads := painter.Paint(&scene.Overlay{Drawing: circle}, nil, Frame{Width: 800, Height: 600, Scale: 1}); len(quads) > 200 {
		test.Errorf("one large border drew %d quads", len(quads))
	}
}

// A zoom through a round border that thickens with its circle (a tenth of its radius, from 75 to
// 200 pixels) keeps few pictures: borders that thick are cut from drawn rings a step of width
// apart, not one for each width.
func TestAZoomThroughAThickeningBorderKeepsFewPictures(test *testing.T) {
	const mostPictures = 1 + (thickestCutRing-alwaysCutRing)/cutWidthStep + 1
	painter, err := NewPainter(Fonts{})
	if err != nil {
		test.Fatal(err)
	}
	for side := float32(1500); side <= 4000; side += 20 {
		marker := &draw2d.List{}
		marker.Rectangle(draw2d.Rectangle{X: 400 - side/2, Y: 300 - side/4, Width: side, Height: side}, side/2,
			draw2d.Color{}, draw2d.Color{0, 0, 0, 1}, side/20)
		painter.Paint(&scene.Overlay{Drawing: marker}, nil, Frame{Width: 800, Height: 600, Scale: 1})
	}
	if pictures := len(painter.atlas.entries); pictures > mostPictures {
		test.Errorf("one border thickened through a zoom keeps %d pictures", pictures)
	}
}
