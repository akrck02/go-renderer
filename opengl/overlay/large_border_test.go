package overlay

import (
	"math"
	"runtime"
	"testing"
	"time"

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

// A one-pixel border on a circle 6,000 pixels across is a line of even strength all the way round,
// between its strips too: read as TestALargeBorderIsACrispLineOnItsCircle reads it, but at the
// angles where two strips meet (every 12 pixels along the corner, and the 45° point where rows
// give way to columns), which that test's 25° steps pass by. There the line faded to a third, and
// the circle showed as dashes. The strength is read as the screen shows it, a pixel coloured from
// its centre with smooth sampling: read at any point along the normal, a one-pixel border on an
// ordinary 200-pixel circle would fail as well.
func TestALargeThinBorderKeepsItsStrengthWhereItsStripsMeet(test *testing.T) {
	const radius, width = 3000.0, 1.0
	for _, degrees := range []float64{9.5, 18.5, 28, 43.2, 45, 62, 71.5, 80.5} {
		// the circle a quarter of a pixel further each time, so the strips' cuts fall at every
		// place between the screen's pixels
		for _, shift := range []float64{0, 0.25, 0.5, 0.75} {
			angle := degrees * math.Pi / 180
			middle := radius - width/2
			centreX, centreY := 400+shift-middle*math.Cos(angle), 300+shift/2-middle*math.Sin(angle)
			painter, err := NewPainter(Fonts{})
			if err != nil {
				test.Fatal(err)
			}
			circle := &draw2d.List{}
			circle.Rectangle(draw2d.Rectangle{X: float32(centreX - radius), Y: float32(centreY - radius), Width: 2 * radius, Height: 2 * radius},
				radius, draw2d.Color{}, draw2d.Color{0, 0, 0, 1}, width)
			quads := painter.Paint(&scene.Overlay{Drawing: circle}, nil, Frame{Width: 800, Height: 600, Scale: 1})
			// read as the screen shows it (strongestNear); read along the line's normal alone, at
			// any point, a one-pixel line on a circle of 200 pixels falls under half at 64 angles in 180
			strongest := strongestNear(quads, painter.atlas, centreX+middle*math.Cos(angle), centreY+middle*math.Sin(angle))
			if strongest < 0.5 {
				test.Errorf("at %v°, moved %v of a pixel, the line is covered at most %.2f", degrees, shift, strongest)
			}
		}
	}
}

// A zoom through round corners larger than largestDiscRadius draws one disc for all of them, not
// one for each radius: the atlas does not fill up while a map's pin grows.
func TestCornersRounderThanTheLargestDiscShareOne(test *testing.T) {
	atlas := NewAtlas()
	first := atlas.disc(largestDiscRadius)
	for radius := largestDiscRadius + 1; radius < 4*largestDiscRadius; radius += 37 {
		if entry := atlas.disc(radius); entry != first {
			test.Fatalf("a corner of %d pixels drew a disc of its own", radius)
		}
	}
	if len(atlas.entries) != 1 {
		test.Fatalf("the atlas holds %d pictures; want the one disc", len(atlas.entries))
	}
}

// A corner rounder than the largest disc stretches the disc's quarter over it: the corner's quad
// covers the corner on the screen and the whole quarter in the atlas.
func TestALargeCornerStretchesTheDiscsQuarter(test *testing.T) {
	painter, err := NewPainter(Fonts{})
	if err != nil {
		test.Fatal(err)
	}
	const side = 8 * largestDiscRadius
	marker := &draw2d.List{}
	marker.Rectangle(draw2d.Rectangle{Width: side, Height: side}, side/2, draw2d.Color{1, 0, 0, 1}, draw2d.Color{}, 0)
	quads := painter.Paint(&scene.Overlay{Drawing: marker}, nil, Frame{Width: side, Height: side, Scale: 1})
	disc := painter.atlas.disc(largestDiscRadius).Bounds
	corner := quads[0]
	wantScreen := [4]float32{0, 0, side / 2, side / 2}
	wantAtlas := [4]float32{float32(disc.Min.X), float32(disc.Min.Y), float32(disc.Min.X + largestDiscRadius), float32(disc.Min.Y + largestDiscRadius)}
	if corner.Screen != wantScreen || corner.Atlas != wantAtlas {
		test.Errorf("the top left corner is drawn %v from %v; want %v from %v", corner.Screen, corner.Atlas, wantScreen, wantAtlas)
	}
}

// A border zoomed with its circle past largestDiscRadius keeps one picture: a thin one (its width
// fixed, as a map's pin in layout pixels) the ring of its width it is cut from, a thick one (its
// width growing with the radius) and a shadow the one they are stretched from.
func TestABorderAndAShadowZoomedWithTheirCircleShareOnePicture(test *testing.T) {
	atlas := NewAtlas()
	thin, thick := atlas.ring(2*largestDiscRadius, 8), atlas.ring(2*largestDiscRadius, 2*(thickestCutRing+1))
	shadow := atlas.shadow(2*largestDiscRadius-8, 8)
	for factor := 3; factor <= 24; factor++ {
		radius := factor * largestDiscRadius
		if entry := atlas.ring(radius, 8); entry != thin {
			test.Fatalf("a thin ring of radius %d drew a picture of its own", radius)
		}
		if entry := atlas.ring(radius, factor*(thickestCutRing+1)); entry != thick {
			test.Fatalf("a thick ring of radius %d drew a picture of its own", radius)
		}
		if entry := atlas.shadow(radius-4*factor, 4*factor); entry != shadow {
			test.Fatalf("a shadow of radius %d drew a picture of its own", radius)
		}
	}
	if len(atlas.entries) != 3 {
		test.Fatalf("the atlas holds %d pictures; want two rings and the shadow", len(atlas.entries))
	}
}

// A thin border on a circle far rounder than largestDiscRadius is still drawn, faint, not dropped:
// its stretched ring has some coverage.
func TestAThinBorderOnAHugeCircleIsNotDropped(test *testing.T) {
	mask := ringMask(largestDiscRadius, 1.0/sixteenths)
	covered := false
	for _, alpha := range mask.Pix {
		covered = covered || alpha > 0
	}
	if !covered {
		test.Fatal("the thinnest stretched ring covers nothing")
	}
}

// A zoom through a round marker whose border keeps its width (a 24-pixel outline, as a map's pin
// drawn in layout pixels has) keeps few pictures in the atlas: the stretched ring is keyed by its
// width shrunk by the radius, in sixteenths of a pixel, so each step of the zoom finds a new key,
// and the atlas grows to 8192 × 8192 pixels for one marker.
func TestAZoomThroughABorderOfOneWidthKeepsFewPictures(test *testing.T) {
	const mostPictures = 16
	painter, err := NewPainter(Fonts{})
	if err != nil {
		test.Fatal(err)
	}
	for side := float32(600); side < 24000; side += 40 {
		marker := &draw2d.List{}
		marker.Rectangle(draw2d.Rectangle{X: 400 - side/2, Y: 300 - side/2, Width: side, Height: side}, side/2,
			draw2d.Color{}, draw2d.Color{0, 0, 0, 1}, 24)
		painter.Paint(&scene.Overlay{Drawing: marker}, nil, Frame{Width: 800, Height: 600, Scale: 1})
	}
	if pictures := len(painter.atlas.entries); pictures > mostPictures {
		test.Errorf("one border zoomed keeps %d pictures in an atlas of %v", pictures, painter.atlas.Image.Rect)
	}
}

// A one-pixel border on a large circle is drawn as strongly as it is on a small one: its darkest
// pixel shows at least half its colour. Stretched, the ring is drawn a sixteenth of a pixel wide at
// a radius of 6,000 and stretched 23 times: a black outline becomes a grey haze, 6% at its darkest.
func TestAThinBorderOnALargeCircleKeepsItsStrength(test *testing.T) {
	const halfStrength = 128
	atlas := NewAtlas()
	for _, radius := range []int{2048, 6000} {
		entry := atlas.ring(radius, 1)
		darkest := uint8(0)
		for y := entry.Bounds.Min.Y; y < entry.Bounds.Max.Y; y++ {
			for x := entry.Bounds.Min.X; x < entry.Bounds.Max.X; x++ {
				darkest = max(darkest, atlas.Image.AlphaAt(x, y).A)
			}
		}
		if darkest < halfStrength {
			test.Errorf("a one-pixel border at radius %d shows at most %d of 255", radius, darkest)
		}
	}
}

// paintedCost paints one list on an 800 × 600 frame with a new painter and gives what it
// allocated, in bytes, and how long it took.
func paintedCost(test *testing.T, list *draw2d.List) (uint64, time.Duration) {
	test.Helper()
	painter, err := NewPainter(Fonts{})
	if err != nil {
		test.Fatal(err)
	}
	var before, after runtime.MemStats
	runtime.ReadMemStats(&before)
	started := time.Now()
	painter.Paint(&scene.Overlay{Drawing: list}, nil, Frame{Width: 800, Height: 600, Scale: 1})
	took := time.Since(started)
	runtime.ReadMemStats(&after)
	return after.TotalAlloc - before.TotalAlloc, took
}

// zoomedSide is the side of a round marker zoomed far past the frame, in pixels.
const zoomedSide = 12000

// largestAllocationForAShape is what painting one shape on an 800 × 600 frame may allocate, in
// bytes: a few frames' worth of the frame's own pixels.
const largestAllocationForAShape = 32 << 20

// zoomedShapes are the parts of a round marker (a map's pin, its radius half its side) zoomed
// zoomedSide pixels across, centred on an 800 × 600 frame, each drawn into a list.
var zoomedShapes = map[string]func(list *draw2d.List, area draw2d.Rectangle){
	"fill": func(list *draw2d.List, area draw2d.Rectangle) {
		list.Rectangle(area, zoomedSide/2, draw2d.Color{1, 0, 0, 1}, draw2d.Color{}, 0)
	},
	"fill and thin border": func(list *draw2d.List, area draw2d.Rectangle) {
		list.Rectangle(area, zoomedSide/2, draw2d.Color{1, 0, 0, 1}, draw2d.Color{0, 0, 0, 1}, 2)
	},
	"thick border": func(list *draw2d.List, area draw2d.Rectangle) {
		list.Rectangle(area, zoomedSide/2, draw2d.Color{}, draw2d.Color{0, 0, 0, 1}, 40)
	},
	"sharp shadow": func(list *draw2d.List, area draw2d.Rectangle) {
		list.Shadow(area, zoomedSide/2, 12, 4, draw2d.Color{0, 0, 0, 0.3})
	},
	"soft shadow": func(list *draw2d.List, area draw2d.Rectangle) {
		list.Shadow(area, zoomedSide/2, 200, 0, draw2d.Color{0, 0, 0, 0.5})
	},
}

// A round marker zoomed far past the frame costs what the frame shows of it, whatever it is drawn
// with: its fill's disc, its border's ring and its shadow's soft disc are each drawn no larger
// than the largest disc and stretched. Drawn whole at its own radius (2r × 2r pixels), a
// 12,000-pixel circle allocates over 200 MB and takes over 3 s in one frame, and a zoom through
// such sizes draws a new one every frame.
func TestARoundMarkerZoomedFarPastTheFrameCostsWhatTheFrameShows(test *testing.T) {
	area := draw2d.Rectangle{X: 400 - zoomedSide/2, Y: 300 - zoomedSide/2, Width: zoomedSide, Height: zoomedSide}
	for name, draw := range zoomedShapes {
		list := &draw2d.List{}
		draw(list, area)
		if allocated, took := paintedCost(test, list); allocated > largestAllocationForAShape {
			test.Errorf("painting one marker's %s allocated %d MB in %v", name, allocated>>20, took)
		}
	}
}

// A ring or a shadow larger than the largest disc, found again in a later frame (a zoomed map's
// pin, every frame of the zoom), costs no allocation: the stretched picture is looked up by its
// key, not drawn or keyed anew.
func TestAStretchedRingOrShadowFoundAgainAllocatesNothing(test *testing.T) {
	atlas := NewAtlas()
	const radius, thickBorder, blur = 1000, thickestCutRing + 10, 24
	if cutIntoStrips(radius, thickBorder) {
		test.Fatalf("a %d-pixel border on a %d-pixel corner is cut into strips, not stretched", thickBorder, radius)
	}
	find := func() {
		atlas.ring(radius, thickBorder)
		atlas.shadow(radius, blur)
	}
	find()
	if allocations := testing.AllocsPerRun(10, find); allocations != 0 {
		test.Errorf("finding a stretched ring and shadow again allocated %v times", allocations)
	}
}
