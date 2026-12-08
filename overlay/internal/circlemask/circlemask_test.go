package circlemask

import (
	"image"
	"math"
	"testing"
)

// coverage is a mask's value at a pixel, 0 for none and 255 for all.
func coverage(mask *image.Alpha, x, y int) uint8 { return mask.AlphaAt(x, y).A }

// A disc fills its square's centre and leaves its corners empty: a pill's corner is its quarter.
func TestADiscCoversItsCentreAndLeavesItsCornersEmpty(test *testing.T) {
	const radius = 16
	mask := Disc(radius)
	if side := mask.Bounds().Dx(); side != 2*radius {
		test.Fatalf("a disc of radius %d is %d pixels wide, want %d", radius, side, 2*radius)
	}
	if centre := coverage(mask, radius, radius); centre != 255 {
		test.Errorf("the centre is covered %d, want 255", centre)
	}
	if corner := coverage(mask, 0, 0); corner != 0 {
		test.Errorf("the corner is covered %d, want 0", corner)
	}
}

// A disc's anti-aliased edge lies on its radius, so it covers the area of its circle, πr²: a
// pill's fill must meet a ring of the same radius, its border, with no gap between them.
func TestADiscCoversTheAreaOfItsCircle(test *testing.T) {
	const radius, tolerance = 16, 0.01 // a disc half a pixel small covers 6% less
	covered := 0.0
	for _, alpha := range Disc(radius).Pix {
		covered += float64(alpha) / 255
	}
	want := math.Pi * radius * radius
	if math.Abs(covered-want) > tolerance*want {
		test.Errorf("a disc of radius %d covers %.1f pixels, want πr² = %.1f", radius, covered, want)
	}
}

// A ring covers its edge and leaves its middle empty, so a border shows what it surrounds.
func TestARingCoversItsEdgeAndNotItsMiddle(test *testing.T) {
	const radius, width = 16, 3
	mask := Ring(radius, width)
	if centre := coverage(mask, radius, radius); centre != 0 {
		test.Errorf("the middle is covered %d, want 0", centre)
	}
	if edge := coverage(mask, 1, radius); edge != 255 {
		test.Errorf("a pixel inside the edge is covered %d, want 255", edge)
	}
}

// A ring a sixteenth of a pixel thin is still drawn, faintly: a thin border on a huge circle,
// which the overlay draws shrunk and stretches back, must not vanish.
func TestARingThinnerThanAPixelIsDrawnFaintly(test *testing.T) {
	mask := Ring(256, 1.0/16)
	strongest := uint8(0)
	for _, alpha := range mask.Pix {
		strongest = max(strongest, alpha)
	}
	if strongest == 0 || strongest == 255 {
		test.Errorf("the thinnest ring's strongest pixel is %d, want faint but not none", strongest)
	}
}

// A shadow is solid inside radius-blur and fades out to nothing by radius+blur, never growing
// stronger on the way out: a soft edge, not a ring.
func TestAShadowIsSolidInsideAndFadesToNothingOutside(test *testing.T) {
	const radius, blur = 20, 8
	mask := Shadow(radius, blur)
	side := mask.Bounds().Dx()
	if side != 2*(radius+blur) {
		test.Fatalf("a shadow of radius %d and blur %d is %d pixels wide, want %d", radius, blur, side, 2*(radius+blur))
	}
	middle := side / 2
	if centre := coverage(mask, middle, middle); centre != 255 {
		test.Errorf("the centre is covered %d, want 255", centre)
	}
	if corner := coverage(mask, 0, 0); corner != 0 {
		test.Errorf("the corner, past radius+blur, is covered %d, want 0", corner)
	}
	for x := 1; x <= middle; x++ {
		if coverage(mask, x, middle) < coverage(mask, x-1, middle) {
			test.Fatalf("the shadow grows weaker toward its centre at x = %d", x)
		}
	}
}

// A shadow fades smoothly, as a soft light does: its coverage follows 1 - (3t² - 2t³), where t
// goes from 0 at radius-blur to 1 at radius+blur, flat at both ends rather than a straight line.
func TestAShadowFadesAlongASmoothCurve(test *testing.T) {
	const radius, blur = 20, 8
	mask := Shadow(radius, blur)
	middle := mask.Bounds().Dx() / 2
	inner, outer := float64(radius-blur), float64(radius+blur)
	for x := range mask.Bounds().Dx() {
		distance := math.Hypot(float64(x)+0.5-float64(middle), 0.5)
		along := math.Max(0, math.Min(1, (distance-inner)/(outer-inner)))
		want := 255 * (1 - along*along*(3-2*along))
		if got := float64(coverage(mask, x, middle)); math.Abs(got-want) > 1 {
			test.Fatalf("at %.2f pixels from the centre the shadow covers %v, want %.1f", distance, got, want)
		}
	}
}

// BenchmarkDrawingAShadow is a shadow corner picture drawn (circle with math.Hypot), the cost of
// a new pair of radius and blur in the overlay's atlas.
func BenchmarkDrawingAShadow(benchmark *testing.B) {
	benchmark.ReportAllocs()
	for range benchmark.N {
		Shadow(16, 24)
	}
}
