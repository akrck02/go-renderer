package water

import (
	"cmp"
	"math"

	"github.com/akrck02/go-renderer/graphics"
	"github.com/akrck02/go-renderer/scene"
)

// Sea is an animated sea: a translucent surface with waves over a dark opaque floor. The
// surface's colour deepens with the water under it, and it fades into the shore with a line of
// foam and rises and falls with its tide. The floor keeps anything behind the scene from showing
// through where the ground ends. Both follow the camera (scene.Node.FollowsCamera), so the sea has no edge in sight. A program makes
// one with NewSea and adds it to its scene with AddTo.
type Sea struct {
	settings       SeaSettings // as given, but a Size that is not a usable length is defaultSize
	shading        *scene.Shading
	surface, floor *scene.Node
}

// seaTag is the tag of the sea's surface node that leads back to the sea (SeaIn).
const seaTag = "water.sea"

// NewSea makes a sea, its nodes and its shading.
func NewSea(settings SeaSettings) *Sea {
	if !isUsableLength(settings.Size) { // before any measure, as they follow from the size
		settings.Size = defaultSize
	}
	sea := &Sea{settings: settings, shading: newSeaShading(settings)}
	surfaceMaterial := &scene.Material{Name: "water", BaseColor: cmp.Or(settings.Deep, defaultDeepColor),
		Transparent: true, DoubleSided: true, Shading: sea.shading}
	sea.surface = &scene.Node{Name: "water", Transform: graphics.Translate(graphics.Vector{0, settings.Level, 0, 0}),
		Mesh: newSurfaceGrid(settings.Size, settings.GridDivisions, surfaceMaterial), FollowsCamera: true,
		Tags: map[string]any{seaTag: sea}}
	floorDepth, _, _ := depthsOf(settings)
	sea.floor = &scene.Node{Name: "water floor", Transform: graphics.Translate(graphics.Vector{0, settings.Level - floorDepth, 0, 0}),
		Mesh: newFloorPlane(settings.Size, sea.floorMaterial()), FollowsCamera: true}
	return sea
}

// floorMaterial is the floor's: unlit, the deep colour darkened, opaque. The deep colour is
// taken as given, so a sea without one has a black floor.
func (sea *Sea) floorMaterial() *scene.Material {
	deep := sea.settings.Deep
	color := graphics.Vector{deep[0] * floorDarkening, deep[1] * floorDarkening, deep[2] * floorDarkening, 1}
	return &scene.Material{Name: "water floor", Kind: scene.UnlitKind, DoubleSided: true, BaseColor: color}
}

// AddTo adds the sea's floor and surface to a scene, at its top.
func (sea *Sea) AddTo(world *scene.Scene) {
	world.Nodes = append(world.Nodes, sea.floor, sea.surface)
}

// Nodes are the sea's surface and its floor, for a program that places them itself.
func (sea *Sea) Nodes() (surface, floor *scene.Node) { return sea.surface, sea.floor }

// Shading is the shading the sea's surface is drawn with.
func (sea *Sea) Shading() *scene.Shading { return sea.shading }

// LevelAt is the height of the sea's surface at a point, with its tide. A tide height there that
// is not a number or is infinite leaves the sea at its level: compared with NaN, every ground
// would seem dry, and Blocks would let a walker into the sea.
func (sea *Sea) LevelAt(x, z float32) float32 {
	if sea.settings.Tide == nil {
		return sea.settings.Level
	}
	offset := sea.settings.Tide.OffsetAt(x, z, sea.TideAngle())
	if math.IsNaN(float64(offset)) || math.IsInf(float64(offset), 0) {
		return sea.settings.Level
	}
	return sea.settings.Level + offset
}

// SetTideAngle turns the tide to an angle, in radians: a full turn is one tidal period. It
// changes one of the shading's parameters, so it costs nothing on the GPU.
func (sea *Sea) SetTideAngle(radians float32) {
	sea.shading.Parameters[tideAngleParameter][0] = radians
}

// TideAngle is the angle the tide stands at, in radians.
func (sea *Sea) TideAngle() float32 {
	return sea.shading.Parameters[tideAngleParameter][0]
}

// WaveLength is the length of the sea's main wave, in world units: a river beside it wants the
// same (River).
func (sea *Sea) WaveLength() float32 {
	return waveLengthOf(sea.settings)
}

// SeaIn finds the sea added to a scene (AddTo), or nil when it has none: a scene read from a file
// (waterfile.NewReader) has its sea there.
func SeaIn(world *scene.Scene) *Sea {
	for _, node := range world.Nodes {
		if sea, found := node.Tags[seaTag].(*Sea); found {
			return sea
		}
	}
	return nil
}
