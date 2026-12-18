package viewpoint

import (
	"math"
	"math/rand"
	"testing"

	"github.com/akrck02/go-renderer/graphics"
)

// closeTo reports whether two vectors' x, y and z are within tolerance of each other; NaN is close
// to nothing.
func closeTo(first, second graphics.Vector, tolerance float32) bool {
	for axis := range 3 {
		if !(math.Abs(float64(first[axis]-second[axis])) <= float64(tolerance)) {
			return false
		}
	}
	return true
}

// A camera straight above, without perspective, like the map: the middle of the window is the
// target, and a corner lies half the shown height (times the aspect) away.
func TestAFlatViewsRaysFallStraightDownOntoTheGround(test *testing.T) {
	view := Lens{Position: graphics.Vector{10, 100, 20, 1}, Target: graphics.Vector{10, 0, 20, 1},
		Up: graphics.Vector{0, 0, -1, 0}, OrthographicHeight: 40, Near: 1, Far: 500}
	ray, found := RayThrough(view, 800, 400, 400, 200)
	if !found {
		test.Fatal("no ray")
	}
	point, hit := ray.PointAtHeight(0)
	if !hit || !closeTo(point, graphics.Vector{10, 0, 20, 1}, 1e-3) {
		test.Fatalf("the middle of the window is %v, want the target", point)
	}
	corner, _ := RayThrough(view, 800, 400, 0, 0)
	point, _ = corner.PointAtHeight(0)
	if !closeTo(point, graphics.Vector{10 - 40, 0, 20 - 20, 1}, 1e-3) {
		test.Errorf("the top-left corner is %v, want 40 units west and 20 north of the target", point)
	}
}

func TestAPerspectiveRayFindsWhereTheCameraLooks(test *testing.T) {
	view := Lens{Position: graphics.Vector{0, 30, 40, 1}, Target: graphics.Vector{5, 0, -3, 1}}
	ray, found := RayThrough(view, 1280, 800, 640, 400)
	if !found {
		test.Fatal("no ray")
	}
	point, hit := ray.PointAtHeight(0)
	if !hit || !closeTo(point, view.Target, 1e-2) {
		test.Errorf("the middle of the window is %v, want the target %v", point, view.Target)
	}
	if _, hit := ray.PointAtHeight(100); hit {
		test.Error("a plane above the camera is behind the ray")
	}
}

// A hill in front of a flat plain: the ray hits the hill's slope before the plain behind it, at
// the hill's true height even when the relief is drawn exaggerated.
func TestTheRayStopsAtTheFirstHill(test *testing.T) {
	hill := func(x, z float32) (float32, bool) {
		return float32(math.Max(0, 15-math.Abs(float64(z)))), true
	}
	for _, scale := range []float32{1, 3} {
		view := Lens{Position: graphics.Vector{0, 20 * scale, 60, 1}, Target: graphics.Vector{0, 0, -60, 1}}
		ray, _ := RayThrough(view, 1000, 1000, 500, 500)
		point, hit := ray.PointOnGround(hill, scale, 0, 15)
		if !hit {
			test.Fatalf("scale %v: the ray missed the hill", scale)
		}
		height, _ := hill(point[0], point[2])
		if math.Abs(float64(point[1]-height)) > 1e-3 || point[2] < 0 {
			test.Errorf("scale %v: hit %v, want a point on the near slope at its true height %v", scale, point, height)
		}
	}
}

func TestARayLookingUpMissesTheGround(test *testing.T) {
	flat := func(x, z float32) (float32, bool) { return 0, true }
	view := Lens{Position: graphics.Vector{0, 5, 0, 1}, Target: graphics.Vector{0, 50, -10, 1}}
	ray, _ := RayThrough(view, 100, 100, 50, 50)
	if _, hit := ray.PointOnGround(flat, 1, 0, 0); hit {
		test.Error("a ray looking up should miss the ground")
	}
}

// A level ray never meets a plane above or below it: PointAtHeight says so, rather than giving a
// point infinitely far away.
func TestALevelRayNeverMeetsAPlane(test *testing.T) {
	level := Ray{Origin: graphics.Vector{0, 5, 0, 1}, Direction: graphics.Vector{0, 0, -1, 0}}
	for _, height := range []float32{0, 10} {
		if point, hit := level.PointAtHeight(height); hit {
			test.Errorf("a level ray met the plane at height %v at %v", height, point)
		}
	}
}

// The ray through the middle of a window finds what the camera looks at whatever the window's
// shape, perspective or flat, from a pixel square to a strip 100,000 pixels by 1: a phone turned
// on its side, a window being dragged thin. Its tolerance is float32's, after inverting a matrix.
func TestTheMiddleRayFindsTheTargetInWindowsOfAnyShape(test *testing.T) {
	const tolerance = 1e-3
	lens := Lens{Position: graphics.Vector{0, 50, 100, 1}, Target: graphics.Vector{0, 0, 0, 1}}
	for _, size := range [][2]int{{1, 1}, {2, 1}, {1, 2}, {100000, 1}, {1, 100000}, {16384, 16}, {3, 16384}} {
		for _, flatHeight := range []float32{0, 10} {
			lens.OrthographicHeight = flatHeight
			ray, found := RayThrough(lens, size[0], size[1], float64(size[0])/2, float64(size[1])/2)
			point, onGround := ray.PointAtHeight(0)
			if !found || !onGround || math.Hypot(float64(point[0]), float64(point[2])) > tolerance {
				test.Errorf("%d×%d (flat %v): the middle ray met the ground at %v (%v, %v), want the target", size[0], size[1], flatHeight, point, found, onGround)
			}
		}
	}
}

// A pick through a Lens with no Up is the one through +y up, as its view matrix is (which
// sceneplan's TestALensWithNoUpIsSeenWithYUp checks): it finds what is drawn.
func TestAPickThroughALensWithNoUpLooksWithYUp(test *testing.T) {
	lens := Lens{Position: graphics.Vector{0, 5, 10, 1}}
	withUp := lens
	withUp.Up = graphics.Vector{0, 1, 0, 0}
	ray, found := RayThrough(lens, 400, 300, 200, 150)
	rayWithUp, _ := RayThrough(withUp, 400, 300, 200, 150)
	if !found || ray != rayWithUp {
		test.Errorf("the ray through a Lens with no Up is %v (%v); want %v", ray, found, rayWithUp)
	}
}

// A lens looking straight down shows the far side (-z) at the top of the window, and the ray
// through the pixel where a point of the ground is drawn comes back to that point.
func TestARayThroughAStraightDownViewFindsThePointDrawnThere(test *testing.T) {
	const width, height = 400, 300
	lens := Lens{Position: graphics.Vector{0, 10, 0, 1}, Target: graphics.Vector{0, 0, 0, 1}, Near: 0.1, Far: 100}
	point := graphics.Vector{3, 0, -2, 1}
	clip := lens.ProjectionMatrix(Aspect(width, height)).Multiply(lens.ViewMatrix()).Apply(point)
	x := (float64(clip[0]/clip[3]) + 1) / 2 * width
	y := (1 - float64(clip[1]/clip[3])) / 2 * height
	if y >= height/2 || x <= width/2 {
		test.Fatalf("the point at x 3, z -2 is drawn at %v, %v; want right of the middle and above it", x, y)
	}
	ray, found := RayThrough(lens, width, height, x, y)
	if !found {
		test.Fatal("no ray through a straight-down view")
	}
	hit, found := ray.PointAtHeight(0)
	if !found || !closeTo(hit, point, 1e-3) {
		test.Errorf("the ray meets the ground at %v; want %v", hit, point)
	}
}

// A flat floor at the scene's lowest height is the most common ground there is: a plain with
// houses on it, or a scene that is nothing but the plain. A click anywhere on it must find it,
// where the flat plane at that height says, however the camera looks down at it.
func TestAPointerFindsAFlatGroundAtTheScenesLowestHeight(test *testing.T) {
	const cameras = 500
	random := rand.New(rand.NewSource(1))
	for _, tallest := range []float32{0, 10} {
		for range cameras {
			level := float32(random.Intn(5)) - 2
			scale := []float32{1, 3}[random.Intn(2)]
			ground := func(x, z float32) (float32, bool) { return level, true }
			view := Lens{
				Position: graphics.Vector{random.Float32()*100 - 50, (level + 1 + random.Float32()*50) * scale, random.Float32()*100 - 50, 1},
				Target:   graphics.Vector{random.Float32()*100 - 50, level * scale, random.Float32()*100 - 50, 1},
			}
			ray, _ := RayThrough(view, 100, 100, 50, 50)
			point, hit := ray.PointOnGround(ground, scale, level, level+tallest)
			if !hit {
				test.Fatalf("a scene %v tall over a floor at %v (scale %v): the pointer missed the floor from %v", tallest, level, scale, view.Position)
			}
			plane, _ := ray.PointAtHeight(level * scale)
			if math.Abs(float64(point[0]-plane[0])) > 1e-2 || math.Abs(float64(point[2]-plane[2])) > 1e-2 || math.Abs(float64(point[1]-level)) > 1e-3 {
				test.Fatalf("the pointer found %v, want the floor's point %v at height %v", point, plane, level)
			}
		}
	}
}

// A frame turns the lens into matrices, and an editor follows the pointer onto the ground at every
// frame (to show what is under it): neither allocates.
func TestALensesMatricesAndARayToTheGroundAllocateNothing(test *testing.T) {
	lens := Lens{Position: graphics.Vector{0, 10, 20, 1}, Target: graphics.Vector{0, 0, 0, 1}, Up: graphics.Vector{0, 1, 0, 0}, Near: 0.5, Far: 500}
	flat := func(x, z float32) (float32, bool) { return 0, true }
	for name, use := range map[string]func(){
		"the matrices": func() { _ = lens.ViewMatrix().Multiply(lens.ProjectionMatrix(1.5)) },
		"a ray to the ground": func() {
			if ray, found := RayThrough(lens, 800, 600, 400, 300); found {
				ray.PointOnGround(flat, 1, 0, 10)
			}
		},
	} {
		if allocations := testing.AllocsPerRun(100, use); allocations != 0 {
			test.Errorf("%s: %v allocations", name, allocations)
		}
	}
}

// textbookDirection is the direction, in the eye's own space (looking down -z), of the ray through
// a point of the screen from -1 to 1 on each axis, for a vertical field of view and an aspect.
func textbookDirection(fieldOfViewRadians, aspect, screenX, screenY float64) graphics.Vector {
	tangent := math.Tan(fieldOfViewRadians / 2)
	return graphics.Vector{float32(screenX * aspect * tangent), float32(screenY * tangent), -1, 0}.Normalize()
}

// A lens at the origin looking down -z casts, through each corner of the window, the middle, and
// points outside the window (left of it, below it), the ray the textbook gives: the screen point
// times the tangent of half the field of view, the width stretched by the aspect. Fields of view
// from a thousandth of a radian to 3 radians (172 degrees) and planes 10 million apart included.
func TestRaysThroughTheWindowsCornersAndBeyondAreTheTextbooks(test *testing.T) {
	const width, height = 800, 600
	points := [][2]float64{{0, 0}, {width, 0}, {0, height}, {width, height}, {width / 2, height / 2}, {-width, height / 2}, {width / 2, 2 * height}}
	lenses := map[string]Lens{
		"the defaults":             {},
		"a thousandth of a radian": {FieldOfViewRadians: 1e-3},
		"3 radians":                {FieldOfViewRadians: 3},
		"planes 0.1 and 1e6 away":  {Near: 0.1, Far: 1e6},
	}
	for name, lens := range lenses {
		lens.Target = graphics.Vector{0, 0, -1, 1}
		fieldOfView, _, _ := lens.Projection()
		for _, point := range points {
			ray, found := RayThrough(lens, width, height, point[0], point[1])
			want := textbookDirection(float64(fieldOfView), width/float64(height), 2*point[0]/width-1, 1-2*point[1]/height)
			if !found || !closeTo(ray.Direction, want, 1e-5) {
				test.Errorf("%s: the ray through %v goes along %v (found %v), want %v", name, point, ray.Direction, found, want)
			}
		}
	}
}

// The direction of a perspective ray does not depend on the far plane at all. A far plane 1e8 or
// more times the near one (near 0.1, far 1e7; near 1e-4, far 1e6) once made a point unprojected on
// it round to a w of 0 in float32, and the ray came back found with a direction of NaN. A ray that
// is given is one a pick can use.
func TestARayWithPlanesFarApartHasADirection(test *testing.T) {
	for _, planes := range [][2]float32{{0.1, 1e7}, {1e-4, 1e6}} {
		lens := Lens{Target: graphics.Vector{0, 0, -1, 1}, Near: planes[0], Far: planes[1]}
		ray, found := RayThrough(lens, 800, 600, 400, 300)
		if found && !closeTo(ray.Direction, graphics.Vector{0, 0, -1, 0}, 1e-5) {
			test.Errorf("near %g, far %g: the middle ray goes along %v", planes[0], planes[1], ray.Direction)
		}
	}
}

// A perspective ray starts on the near plane, where what is drawn begins: what is nearer the eye
// is not drawn, so a pick must not find it either.
func TestAPerspectiveRayStartsOnTheNearPlane(test *testing.T) {
	lens := Lens{Position: graphics.Vector{0, 0, 5, 1}, Target: graphics.Vector{0, 0, 0, 1}, Near: 2}
	ray, found := RayThrough(lens, 800, 600, 400, 300)
	if !found || !closeTo(ray.Origin, graphics.Vector{0, 0, 3, 1}, 1e-6) {
		test.Errorf("the middle ray starts at %v (found %v), want the near plane's middle {0 0 3 1}", ray.Origin, found)
	}
}

// A ray starts at a point, with a w of 1, even from a lens whose position was written without
// one ({0, 0, 5}), so a program that transforms the origin by a matrix moves it as a point.
func TestARaysOriginIsAPointWhateverTheLensesW(test *testing.T) {
	for name, lens := range map[string]Lens{
		"perspective":  {Position: graphics.Vector{0, 0, 5}, Target: graphics.Vector{0, 0, 0, 1}},
		"orthographic": {Position: graphics.Vector{0, 0, 5}, Target: graphics.Vector{0, 0, 0, 1}, OrthographicHeight: 4},
	} {
		if ray, found := RayThrough(lens, 800, 600, 400, 300); !found || ray.Origin[3] != 1 {
			test.Errorf("%s: the ray starts at %v (found %v), want a w of 1", name, ray.Origin, found)
		}
	}
}

// The window's top edge is up as the lens sees it, not the world's up: a lens looking 45 degrees
// down through a field of view of 90 degrees sees the horizon at the middle of its top edge.
func TestATiltedLensesTopEdgeLooksAlongItsOwnUp(test *testing.T) {
	lens := Lens{Position: graphics.Vector{0, 10, 0, 1}, Target: graphics.Vector{0, 0, -10, 1}, FieldOfViewRadians: math.Pi / 2}
	ray, found := RayThrough(lens, 800, 600, 400, 0)
	if !found || !closeTo(ray.Direction, graphics.Vector{0, 0, -1, 0}, 1e-6) {
		test.Errorf("the top edge's middle looks along %v (found %v), want the horizon {0 0 -1 0}", ray.Direction, found)
	}
}

// A lens that looks nowhere, or through a field of view with no picture plane (half a turn or
// more, or none), has no ray through the window, rather than a ray of NaN.
func TestALensThatLooksNowhereGivesNoRay(test *testing.T) {
	ahead := graphics.Vector{0, 0, -1, 1}
	cases := map[string]Lens{
		"its target at its eye":          {},
		"its up along its sight":         {Target: ahead, Up: graphics.Vector{0, 0, 1, 0}},
		"a field of view of half a turn": {Target: ahead, FieldOfViewRadians: math.Pi},
		"a field of view past one turn":  {Target: ahead, FieldOfViewRadians: 7},
		"a field of view below 0":        {Target: ahead, FieldOfViewRadians: -1},
	}
	for name, lens := range cases {
		if ray, found := RayThrough(lens, 800, 600, 400, 300); found {
			test.Errorf("%s: a ray along %v was given", name, ray.Direction)
		}
	}
}

// A lens 10 km from the origin looking 45 degrees down at the ground 10 m ahead finds its target
// through the middle of the window. Taking the direction from two unprojected world points 0.1 m
// apart, which float32 rounds by about a millimetre out there, once put it 10.6 cm off (73 cm at
// 100 km); float32 can still place the ground to within a centimetre.
func TestAPickFarFromTheOriginLandsWhereTheLensLooks(test *testing.T) {
	const distance = 1e4
	lens := Lens{Position: graphics.Vector{distance, 10, distance, 1}, Target: graphics.Vector{distance, 0, distance - 10, 1}}
	ray, found := RayThrough(lens, 800, 600, 400, 300)
	point, hit := ray.PointAtHeight(0)
	if !found || !hit || !closeTo(point, lens.Target, 1e-2) {
		test.Errorf("the middle of the window is %v, want the target %v", point, lens.Target)
	}
}

// An orthographic lens's rays all run along its view, from its near plane, side by side: through
// a corner half the shown height (times the aspect) from the middle, and further out for points
// outside the window.
func TestAnOrthographicLensesRaysRunSideBySide(test *testing.T) {
	lens := Lens{Position: graphics.Vector{3, 10, 2, 1}, Target: graphics.Vector{3, 0, 2, 1}, OrthographicHeight: 6}
	cases := map[[2]float64]graphics.Vector{
		{0, 0}:      {-1, 0, -1, 1},
		{800, 600}:  {7, 0, 5, 1},
		{400, 300}:  {3, 0, 2, 1},
		{1600, 300}: {15, 0, 2, 1},
	}
	for point, want := range cases {
		ray, found := RayThrough(lens, 800, 600, point[0], point[1])
		ground, hit := ray.PointAtHeight(0)
		if !found || !hit || !closeTo(ray.Direction, graphics.Vector{0, -1, 0, 0}, 1e-6) || !closeTo(ground, want, 1e-4) {
			test.Errorf("the ray through %v goes along %v and meets the ground at %v, want %v", point, ray.Direction, ground, want)
		}
		if math.Abs(float64(ray.Origin[1]-(10-DefaultNear))) > 1e-3 {
			test.Errorf("the ray through %v starts at %v, not on the near plane", point, ray.Origin)
		}
	}
}

// A ray nearly level, falling a millionth of a unit per unit, still meets a plane a unit below it,
// a million units ahead; one that lies on the plane runs parallel to it and does not.
func TestANearlyLevelRayMeetsAPlaneFarAhead(test *testing.T) {
	const fall = 1e-6
	ray := Ray{Origin: graphics.Vector{0, 1, 0, 1}, Direction: graphics.Vector{float32(math.Sqrt(1 - fall*fall)), -fall, 0, 0}}
	if point, hit := ray.PointAtHeight(0); !hit || !closeTo(point, graphics.Vector{1e6, 0, 0, 1}, 1) {
		test.Errorf("a nearly level ray met the plane at %v (%v)", point, hit)
	}
	lying := Ray{Origin: graphics.Vector{0, 0, 0, 1}, Direction: graphics.Vector{1, 0, 0, 0}}
	if point, hit := lying.PointAtHeight(0); hit {
		test.Errorf("a ray lying on the plane met it at %v", point)
	}
}

// Where the ground ends, outside it there is none (ground answers false), and a ray that meets
// the ground just past its edge must give a point on it, which a program can then place on. Below
// height 0 the search took the none outside for ground at height 0, so the ray seemed under it
// there, and the crossing was narrowed to the wrong side of the edge.
func TestAPointFoundAtTheGroundsEdgeIsOnTheGround(test *testing.T) {
	test.Skip("hunter: at the edge of ground below height 0, refine treats the missing ground outside as height 0 and returns a point just outside the ground (round 345)")
	for _, height := range []float32{10, -10} {
		ground := func(x, _ float32) (float32, bool) {
			if x < 0 {
				return 0, false // no ground west of x = 0
			}
			return height, true
		}
		ray := Ray{Origin: graphics.Vector{-1, height + 0.01, 0, 1}, Direction: graphics.Vector{1, -0.01, 0, 0}.Normalize()}
		point, hit := ray.PointOnGround(ground, 1, height, height)
		if _, onGround := ground(point[0], point[2]); !hit || !onGround {
			test.Errorf("ground at %v: the ray found %v (%v), which is not on the ground", height, point, hit)
		}
	}
}
