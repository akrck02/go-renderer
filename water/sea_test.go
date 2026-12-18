package water

import (
	"math"
	"testing"

	"github.com/akrck02/go-renderer/graphics"
	"github.com/akrck02/go-renderer/scene"
)

// A sea is everywhere the camera goes: its surface and its floor follow the camera, and the floor
// lies below the surface by its depth, so nothing behind the scene shows through the water.
func TestASeaFollowsTheCameraAndItsFloorLiesBelowIt(test *testing.T) {
	world := &scene.Scene{}
	sea := NewSea(SeaSettings{Level: 2, Size: 100, FloorDepth: 3})
	sea.AddTo(world)
	surface, floor := sea.Nodes()
	if len(world.Nodes) != 2 || !surface.FollowsCamera || !floor.FollowsCamera {
		test.Fatalf("the scene holds %d nodes; the surface follows the camera: %v, the floor: %v",
			len(world.Nodes), surface.FollowsCamera, floor.FollowsCamera)
	}
	if height := surface.Transform[13]; height != 2 {
		test.Errorf("the surface lies at %v, want the level, 2", height)
	}
	if height := floor.Transform[13]; height != -1 {
		test.Errorf("the floor lies at %v, want 3 below the level, -1", height)
	}
	if surface.Mesh.Material.Shading != sea.Shading() || !surface.Mesh.Material.Transparent {
		test.Error("the surface is not drawn, translucent, with the sea's shading")
	}
	if floor.Mesh.Material.Kind != scene.UnlitKind || floor.Mesh.Material.Transparent {
		test.Error("the floor is not opaque and unlit")
	}
	if SeaIn(world) != sea {
		test.Error("the scene does not lead back to its sea")
	}
}

// The tide lifts the sea by its grids, at the angle it stands at: the walker, which asks LevelAt,
// and the GPU, which reads the shading's data texture and parameters, see the same tide.
func TestTheTideRaisesTheSeaWhereItsGridSays(test *testing.T) {
	tide := &Tide{MaximumX: 2, MaximumZ: 1, Columns: 2, Rows: 1, InPhase: []float32{1, 3}, InQuadrature: []float32{0, 0}}
	sea := NewSea(SeaSettings{Level: 10, Tide: tide})
	if level := sea.LevelAt(0.5, 0.5); level != 11 {
		test.Errorf("at the first cell's centre the sea is at %v, want 11", level)
	}
	if level := sea.LevelAt(1, 0.5); level != 12 {
		test.Errorf("between the cells the sea is at %v, want 12", level)
	}
	sea.SetTideAngle(math.Pi)
	if level := sea.LevelAt(-50, 0.5); math.Abs(float64(level-9)) > 1e-5 {
		test.Errorf("outside the area, half a turn later, the sea is at %v, want 9", level)
	}
	shading := sea.Shading()
	grid := shading.DataTextures[0]
	if grid == nil || grid.Channels != 2 || len(grid.Values) != 4 || grid.Values[2] != 3 {
		test.Fatalf("the shading's tide grid is %+v, want both harmonics of each cell", grid)
	}
	if moves, angle := shading.Parameters[measuresParameter][3], shading.Parameters[tideAngleParameter][0]; moves != 1 || angle != math.Pi {
		test.Errorf("the shading's tide moves: %v, at %v; want 1, at π", moves, angle)
	}
}

// A sea without a tide lies at its level everywhere: the walker stops where the ground is at or
// under it.
func TestASeaWithoutATideLiesAtItsLevel(test *testing.T) {
	sea := NewSea(SeaSettings{Level: 3})
	if near, far := sea.LevelAt(0, 0), sea.LevelAt(500, -500); near != 3 || far != 3 {
		test.Errorf("the sea lies at %v and %v, want its level, 3, at both", near, far)
	}
}

// A sea whose tide's grids cannot be read stays still, on the processor and on the GPU alike.
func TestASeaWhoseTideCannotBeReadStaysStill(test *testing.T) {
	sea := NewSea(SeaSettings{Level: 1, Tide: &Tide{Columns: 3, Rows: 3, InPhase: []float32{1}}})
	if level := sea.LevelAt(0, 0); level != 1 {
		test.Errorf("the sea is at %v, want its level, 1", level)
	}
	if shading := sea.Shading(); shading.DataTextures[0] != nil || shading.Parameters[measuresParameter][3] != 0 {
		test.Error("the shading moves the sea by a tide it cannot read")
	}
}

// A slow device asks for a coarser surface, which is drawn with the sea's shading as a finer one.
func TestASeaCanBeMadeCoarser(test *testing.T) {
	sea := NewSea(SeaSettings{GridDivisions: 4})
	surface, _ := sea.Nodes()
	if surface.Mesh.VertexCount() != 25 || surface.Mesh.Material.Shading != sea.Shading() {
		test.Errorf("the coarser surface has %d vertices, want 25, and the sea's shading", surface.Mesh.VertexCount())
	}
}

// SeaSettings promise that a Size left at zero is 1000, and that the wave length and depths left
// at zero follow from the size: a sea of zero settings must look as one 1000 wide, or its floor
// would lie in the surface itself and its colour turn deep at once.
func TestASeaOfZeroSizeTakesTheDefaultSizesMeasures(test *testing.T) {
	zero, sized := NewSea(SeaSettings{}), NewSea(SeaSettings{Size: defaultSize})
	if zero.Shading().Parameters[measuresParameter] != sized.Shading().Parameters[measuresParameter] {
		test.Errorf("a sea of zero settings has the measures %v, one %d wide %v",
			zero.Shading().Parameters[measuresParameter], defaultSize, sized.Shading().Parameters[measuresParameter])
	}
	_, zeroFloor := zero.Nodes()
	_, sizedFloor := sized.Nodes()
	if zeroFloor.Transform != sizedFloor.Transform {
		test.Errorf("a sea of zero settings has its floor at %v, one %d wide at %v", zeroFloor.Transform, defaultSize, sizedFloor.Transform)
	}
}

// A sea of infinite size is no size the surface can be built at: like a NaN one, it takes the
// default size, so the grid's vertices and the floor's depth are numbers. Built as it is, the
// grid's centre is infinity times 0, NaN, and the floor lies infinitely deep.
func TestASeaOfInfiniteSizeTakesTheDefaultSize(test *testing.T) {
	surface, floor := NewSea(SeaSettings{Size: float32(math.Inf(1))}).Nodes()
	for index, value := range surface.Mesh.Positions {
		if math.IsNaN(float64(value)) || math.IsInf(float64(value), 0) {
			test.Fatalf("the surface's position number %d is %v; want a number", index, value)
		}
	}
	if _, sizedFloor := NewSea(SeaSettings{Size: defaultSize}).Nodes(); floor.Transform != sizedFloor.Transform {
		test.Errorf("an infinite sea has its floor at %v; want %v, as one %d wide", floor.Transform, sizedFloor.Transform, defaultSize)
	}
}

// A sea given no colours takes the defaults SeaSettings promise: its surface is a dark,
// translucent teal, not a black one that shows nothing.
func TestASeaWithoutColoursTakesTheDefaultDeepColour(test *testing.T) {
	surface, _ := NewSea(SeaSettings{}).Nodes()
	if color := surface.Mesh.Material.BaseColor; color != defaultDeepColor {
		test.Errorf("the surface of a sea without colours is %v, want the default deep %v", color, defaultDeepColor)
	}
}

// The sea's floor is opaque whatever the deep water's opacity: nothing behind the scene shows
// through it.
func TestTheSeasFloorIsOpaque(test *testing.T) {
	_, floor := NewSea(SeaSettings{Deep: graphics.Vector{0.1, 0.2, 0.3, 0.4}}).Nodes()
	if opacity := floor.Mesh.Material.BaseColor[3]; opacity != 1 {
		test.Errorf("the floor's opacity is %v, want 1", opacity)
	}
}

// A sea's floor is its deep colour darkened, each channel alike, and opaque; the surface and the
// floor are drawn from both sides, so a camera under the water still sees them.
func TestTheFloorIsTheDeepColourDarkenedAndBothAreSeenFromBelow(test *testing.T) {
	deep := graphics.Vector{0.5, 0.25, 1, 0.5}
	surface, floor := NewSea(SeaSettings{Deep: deep}).Nodes()
	want := graphics.Vector{0.5 * floorDarkening, 0.25 * floorDarkening, floorDarkening, 1}
	if color := floor.Mesh.Material.BaseColor; color != want {
		test.Errorf("the floor is coloured %v, want %v", color, want)
	}
	if !surface.Mesh.Material.DoubleSided || !floor.Mesh.Material.DoubleSided {
		test.Error("the surface or the floor is drawn from one side only")
	}
}

// A tide height that is not a number leaves the sea at its level there: compared with NaN, every
// ground would seem dry, and the walker would be let into the sea.
func TestATideHeightThatIsNoNumberLeavesTheSeaAtItsLevel(test *testing.T) {
	tide := &Tide{MaximumX: 10, MaximumZ: 10, Columns: 1, Rows: 1,
		InPhase: []float32{float32(math.NaN())}, InQuadrature: []float32{0}}
	if level := NewSea(SeaSettings{Level: 2, Tide: tide}).LevelAt(5, 5); level != 2 {
		test.Errorf("under a tide height of NaN the sea stands at %v; want its level, 2", level)
	}
}
