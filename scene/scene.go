// Package scene is a retained, backend-independent description of a 3D scene: nodes with
// transforms, meshes with per-vertex normals and colors, materials, GPU instancing and the
// environment (sun, sky, fog).
//
// Backends upload meshes once and draw them every frame. Simulations can change geometry or
// instances later and mark them, so that every renderer takes the new state: changes.go states
// that contract (which marks there are, who sets and who takes them), and Scene.UntakenMarks
// lists what a frame left.
//
// A scene belongs to one goroutine at a time: the one that draws it. Drawing writes into it, even
// when the program only reads: each renderer keeps its handles in the GPU fields and takes the
// marks (TakeChanges), with no lock, which a frame could not afford. Several renderers may draw
// one scene (two windows, a view and a small map), one after the other on that goroutine; on two
// goroutines at once they race. A simulation on a goroutine of its own hands its results to the
// drawing goroutine (over a channel), which writes them into the scene between frames.
//
// Where each part is declared:
//   - scene.go: the Scene, its tree of Nodes with their Instances, point lights and bounds
//   - walk.go: walking the tree in order, without allocating
//   - mesh.go and detail.go: a Mesh, its Material and normals, and its simpler versions
//   - texture.go: pictures a material lays over its surfaces
//   - shading.go and data_texture.go: a material's own shading on the GPU, and the grids of
//     numbers it reads
//   - builtin_textures.go, builtin_patterns.go and builtin_lattices.go: the textures the
//     package draws itself, the patterns they show and the lattices those are made of
//   - environment.go, sky.go and daylight.go: the fog, snow and wind, the sky over a day, and the
//     light at the sun's height
//   - ground.go and ground_placed.go: the walkable ground's height at a point
//   - overlay.go: the labels, header and notices drawn over the view
//   - changes.go: the change marks' contract
package scene

import (
	"math"

	"github.com/akrck02/go-renderer/graphics"
)

// Instances draws a mesh many times with a transform and a color per instance.
//
// After changing instances, a simulation either sets Dirty (most of them changed: everything is
// prepared again) or lists the changed ones with MarkChanged (only those are uploaded). A new
// number of instances prepares everything again whatever the marks say; one removed and another
// added in the same step keeps the number, so it needs Dirty, as the record cannot see it without
// reading every transform each frame. Renderers take the marks with TakeChanges, which keeps them
// for every renderer that draws the instances.
type Instances struct {
	Transforms []graphics.Matrix
	Colors     []graphics.Vector
	Dirty      bool
	GPU        any
	changed    []int        // the indices marked changed and not taken yet (MarkChanged)
	changes    changeRecord // the marks taken so far (TakeChanges)
}

// MarkChanged records that these instances changed their transform or color.
func (instances *Instances) MarkChanged(indices ...int) {
	instances.changed = append(instances.changed, indices...)
}

// Node places a mesh (optionally instanced) in the world; children inherit the transform. The
// nodes are a tree: no node is under itself, which a walk would follow forever, and no node in
// Scene.Nodes or Children is nil.
type Node struct {
	Name      string
	Transform graphics.Matrix
	Mesh      *Mesh
	Instances *Instances
	Children  []*Node
	Hidden    bool
	// Ground makes the node's mesh walkable here, whatever the mesh says (Mesh.Ground): for a mesh
	// shared by nodes of which only some are ground, a path and a roof made from one mesh.
	Ground bool
	// Moving says the node's transform changes often, turning as well as moving: a ship, a
	// vehicle. Backends that work a mesh's light out once for each way it is turned (nintendo3ds, on the
	// 3DS) light a moving node on the GPU every frame instead.
	Moving bool
	// FollowsCamera keeps the node under the camera: each frame, a renderer moves it in x and z
	// to where the camera stands, keeping its height, its turn and its scale, for a surface that
	// is everywhere (an endless ground, a sky dome). It is never culled, casts no shadow,
	// takes no point light, is not ground for a surface that reads the ground's depth, and is
	// drawn after the other surfaces of its kind, opaque or transparent. It is meant for a single
	// mesh: a node with Instances is drawn as any other (DrawnUnderCamera).
	FollowsCamera bool
	Tags          map[string]any // free data from the file (glTF extras) for the application
}

// Walkable tells whether the node's mesh is walkable ground where the node shows it: the mesh is
// marked so (Mesh.Ground), or the node is (Node.Ground).
func (node *Node) Walkable() bool { return node.Mesh != nil && (node.Mesh.Ground || node.Ground) }

// DrawnUnderCamera tells whether a renderer keeps the node under the camera: it follows the
// camera (FollowsCamera) and has no Instances, as a node with instances is drawn as any other.
// Everything that treats such a node apart (culling, shadows, the ground's depth, the order of
// drawing, the scene's bounds) asks this, so they all agree.
func (node *Node) DrawnUnderCamera() bool { return node.FollowsCamera && node.Instances == nil }

// Scene is everything a renderer draws: the tree of nodes, the environment, the point lights
// and the overlay. Backends read it; programs build it and change it between frames. New makes
// one with the default environment written out; a Scene literal works too, its zero Environment
// meaning the same daylight (Environment.Effective).
type Scene struct {
	Nodes       []*Node
	Environment Environment
	Tags        map[string]any
	Overlay     Overlay // labels, header and notices drawn over the view
	// Lights are the point lights besides the sun; a program changes them between frames as its
	// lamps move.
	Lights []PointLight

	ground *groundIndex
}

// PointLight is a light that shines from a point all around, as a lamp: full within Inner of it
// and fading smoothly to nothing at Outer (world units), the same fade as draw2d's point lights.
// It lights the lit materials it reaches, besides the sun and the sky; each draw takes the few
// that reach it (see sceneplan.MaxLightsPerDraw).
type PointLight struct {
	Position graphics.Vector // in the world, before the vertical scale
	// Color is linear, like the materials'; its alpha is the intensity (1 a plain lamp, up to a few).
	Color        graphics.Vector
	Inner, Outer float32
}

// New returns an empty scene with the default environment.
func New() *Scene { return &Scene{Environment: DefaultEnvironment()} }

// Walk visits every visible node with its world transform, each before its children. It keeps
// its way down the tree in a list (walkLevel), not in the call stack, so a tree as deep as a file
// may have is walked within a console's small, fixed stack. A visitor may take the node it
// visits out of its list (slices.Delete) without crashing the walk. The walk keeps the list it
// reached, so it then skips the node that moved into the visited one's place, and the nil left at
// the end.
func (scene *Scene) Walk(visit func(node *Node, world graphics.Matrix)) {
	levels := make([]walkLevel, 0, walkLevelsOnStack)
	levels = append(levels, walkLevel{nodes: scene.Nodes, parentWorld: graphics.Identity()})
	for {
		node, parentWorld, rest := nextVisibleNode(levels)
		if node == nil {
			return
		}
		world := placedUnder(parentWorld, node)
		visit(node, world)
		levels = descend(rest, node, world)
	}
}

// Bounds returns the world-space bounding box of all meshes (instances counted by their origin),
// but those of nodes that follow the camera (Node.FollowsCamera), which are everywhere the camera
// goes. A scene with nothing to measure gives a minimum above its maximum: +Inf to −Inf.
func (scene *Scene) Bounds() (minimum, maximum graphics.Vector) {
	box := newBoundingBox()
	scene.Walk(func(node *Node, world graphics.Matrix) {
		switch {
		case node.Mesh == nil, node.DrawnUnderCamera():
		case node.Instances != nil:
			for _, transform := range node.Instances.Transforms {
				box.include(world.Multiply(transform).Apply(graphics.Vector{0, 0, 0, 1}))
			}
		default:
			for index := uint32(0); int(index) < node.Mesh.VertexCount(); index++ {
				box.include(world.Apply(node.Mesh.Vertex(index)))
			}
		}
	})
	return box.minimum, box.maximum
}

// Footprint is where bounds (from Scene.Bounds, or any box) sit on the ground, to fit a camera,
// a shadow or a framed rectangle to them: the middle of their x and z, at a height of 0, and the
// longer of those two sides, in scene units. The middle is a number for any finite bounds, even
// two corners near float32's largest. Side is 0 when there is nothing to measure: the bounds of
// nothing (whose middle is then the origin, not the NaN halfway from +Inf to −Inf), a single
// point, or a side past float32's range.
func Footprint(minimum, maximum graphics.Vector) (middle graphics.Vector, side float32) {
	if minimum[0] > maximum[0] {
		return graphics.Vector{0, 0, 0, 1}, 0
	}
	middle = graphics.Vector{halfway(minimum[0], maximum[0]), 0, halfway(minimum[2], maximum[2]), 1}
	side = max(maximum[0]-minimum[0], maximum[2]-minimum[2])
	if math.IsInf(float64(side), 0) {
		return middle, 0
	}
	return middle, side
}

// halfway is the number between two others, added in float64: two finite float32 values near
// float32's largest add up to infinity in float32.
func halfway(first, second float32) float32 {
	return float32((float64(first) + float64(second)) / 2)
}

type boundingBox struct{ minimum, maximum graphics.Vector }

func newBoundingBox() *boundingBox {
	infinity := float32(math.Inf(1))
	return &boundingBox{graphics.Vector{infinity, infinity, infinity, 1}, graphics.Vector{-infinity, -infinity, -infinity, 1}}
}

// include grows the box to hold a point. A point that is not finite (a broken export's NaN) is
// left out: math.Min and math.Max would carry it into the box, and every camera framed by it.
func (box *boundingBox) include(point graphics.Vector) {
	if !isFinite(point) {
		return
	}
	for axis := range 3 {
		box.minimum[axis] = float32(math.Min(float64(box.minimum[axis]), float64(point[axis])))
		box.maximum[axis] = float32(math.Max(float64(box.maximum[axis]), float64(point[axis])))
	}
}

// isFinite tells whether a point's x, y and z are all numbers, neither NaN nor infinite.
func isFinite(point graphics.Vector) bool {
	for axis := range 3 {
		if math.IsNaN(float64(point[axis])) || math.IsInf(float64(point[axis]), 0) {
			return false
		}
	}
	return true
}

// smoothStep goes smoothly from 0 at low to 1 at high (high may be below low, to go down), and
// steps from 0 to 1 at high when the two are the same. The sky works in float32 and the built-in
// textures in float64, so it takes either.
func smoothStep[Number float32 | float64](low, high, value Number) Number {
	if high == low { // no range to ease across: a step at high, not 0/0
		if value >= high {
			return 1
		}
		return 0
	}
	share := clampToUnit((value - low) / (high - low))
	return share * share * (3 - 2*share)
}

// clampToUnit keeps a value between 0 and 1; NaN stays NaN.
func clampToUnit[Number float32 | float64](value Number) Number { return min(max(value, 0), 1) }
