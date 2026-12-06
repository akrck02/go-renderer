// Package scene is a retained, backend-independent description of a 3D scene: nodes with
// transforms, meshes with per-vertex normals and colors, materials, GPU instancing and the
// environment (sun, sky, fog, water).
//
// Backends upload meshes once and draw them every frame. Simulations can change geometry or
// instances later and mark them, so that every renderer takes the new state: changes.go states
// that contract (which marks there are, who sets and who takes them), and Scene.UntakenMarks
// lists what a frame left.
package scene

import (
	"cmp"
	"math"

	"github.com/akrck02/go-renderer/graphics"
)

// MaterialKind selects the shading model.
type MaterialKind int

const (
	LitKind       MaterialKind = iota // diffuse sun + sky ambient + fog
	UnlitKind                         // flat color (+ fog)
	WaterKind                         // animated water surface
	WaterfallKind                     // animated, translucent falling water
	GlowKind                          // lit by day; shines with its own colour in the dark (glowing flowers, lamps)
)

// Material describes how a mesh is shaded.
type Material struct {
	Name        string
	Kind        MaterialKind
	BaseColor   graphics.Vector // linear RGBA multiplied with vertex colors
	DoubleSided bool
	Transparent bool
	// AlphaCutoff cuts the surface where its opacity (BaseColor × the vertex colour × the texture)
	// is under it: nothing is drawn there, and the rest is opaque, sorted and casting shadows as an
	// opaque surface does. Leaves, fences and grass cards are cut so (glTF's alphaMode MASK).
	// 0 cuts nothing.
	AlphaCutoff float32
	// Additive adds the surface's light to what is behind it instead of covering it: beams, sparks,
	// glows. It never darkens, and is drawn with the transparent surfaces (its alpha scales it).
	Additive  bool
	Sway      float32 // how much the wind bends the mesh (0 = rigid); for plants modelled with height 1
	DepthBias float32 // pulls the surface towards the camera by this share of its distance, so thin surfaces
	// lying on terrain (rivers, roads) stay visible over the terrain's simpler far versions; 0 = none
	Foliage bool // takes the environment's FoliageTint (leaves that change with the seasons)
	// Texture lays a picture over the surface (nil = none): its colour is BaseColor × the vertex
	// colour × the texture at (UV × TextureScale + TextureOffset), lit as before.
	Texture       *Texture
	TextureScale  [2]float32 // repeats of the texture for each unit of UV, along u and v; 0 = 1
	TextureOffset [2]float32 // moves the texture along u and v, in repeats
}

// Mesh is triangle geometry. Positions and normals are xyz triples, colors rgba quads (linear),
// UVs (where on a texture each vertex lies) uv pairs. Indices are optional: without them every
// three vertices form a triangle.
type Mesh struct {
	Name      string
	Positions []float32
	Normals   []float32
	Colors    []float32
	UVs       []float32 // optional; without them a texture is projected from the positions (SurfaceUVs)
	Indices   []uint32
	Material  *Material
	Details   []DetailLevel // simpler versions for when the mesh looks small, from finer to coarser
	Ground    bool          // walkable wherever it is shown (GroundHeight); a node alone can be too (Node.Ground)
	Dirty     bool          // geometry changed: backends upload it again (ClearDirty)
	GPU       any           // backend handle
	version   uint64        // the Dirty marks cleared so far (Version)
}

// VertexCount returns the number of vertices.
func (mesh *Mesh) VertexCount() int { return len(mesh.Positions) / 3 }

// Vertex returns the position of a vertex.
func (mesh *Mesh) Vertex(index uint32) graphics.Vector {
	return graphics.Vector{mesh.Positions[3*index], mesh.Positions[3*index+1], mesh.Positions[3*index+2], 1}
}

// ForEachTriangle calls visit with the vertex indices of every triangle.
func (mesh *Mesh) ForEachTriangle(visit func(first, second, third uint32)) {
	if len(mesh.Indices) > 0 {
		for index := 0; index+2 < len(mesh.Indices); index += 3 {
			visit(mesh.Indices[index], mesh.Indices[index+1], mesh.Indices[index+2])
		}
		return
	}
	for index := uint32(0); int(index)+2 < mesh.VertexCount(); index += 3 {
		visit(index, index+1, index+2)
	}
}

// Instances draws a mesh many times with a transform and a color per instance.
//
// After changing instances, a simulation either sets Dirty (instances were added or removed, or
// most of them changed: everything is prepared again) or lists the changed ones with MarkChanged
// (only those are uploaded). Renderers take both with TakeChanges, which keeps them for every
// renderer that draws the instances.
type Instances struct {
	Transforms []graphics.Matrix
	Colors     []graphics.Vector
	Dirty      bool
	Changed    []int // indices changed since the last draw
	GPU        any
	changes    changeRecord // the marks taken so far (TakeChanges)
}

// MarkChanged records that these instances changed their transform or color.
func (instances *Instances) MarkChanged(indices ...int) {
	instances.Changed = append(instances.Changed, indices...)
}

// Node places a mesh (optionally instanced) in the world; children inherit the transform.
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
	Tags   map[string]any // free data from the file (glTF extras) for the application
}

// Walkable tells whether the node's mesh is walkable ground where the node shows it: the mesh is
// marked so (Mesh.Ground), or the node is (Node.Ground).
func (node *Node) Walkable() bool { return node.Mesh != nil && (node.Mesh.Ground || node.Ground) }

// Water is an animated sea: a plane Size wide at Level, deep and shallow colours, and waves.
type Water struct {
	Level      float32
	Shallow    graphics.Vector
	Deep       graphics.Vector
	Size       float32         // extent of the plane (world units)
	WaveLength float32         // length of the main wave (world units); 0 = Size / 2000
	FloorDepth float32         // depth of an opaque floor drawn under the water; 0 = Size / 500
	ColorDepth float32         // water depth at which the color is about two thirds of the way from Shallow to Deep; 0 = FloorDepth / 8
	Variation  *LevelVariation // raises and lowers the surface over an area (tides, for example); nil = flat
	ShoreFade  float32         // depth over which the sea fades into the shore; 0 = ColorDepth / 20
}

// EffectiveShoreFade returns the shore fade depth, deriving it from the color depth when unset.
func (water *Water) EffectiveShoreFade() float32 {
	if water.ShoreFade > 0 {
		return water.ShoreFade
	}
	return water.EffectiveColorDepth() / 20
}

// LevelAt returns the height of the water surface at a point.
func (water *Water) LevelAt(x, z float32) float32 {
	if water.Variation == nil {
		return water.Level
	}
	return water.Level + water.Variation.OffsetAt(x, z)
}

// EffectiveWaveLength returns the wave length, deriving it from the size when unset.
func (water *Water) EffectiveWaveLength() float32 {
	if water.WaveLength > 0 {
		return water.WaveLength
	}
	return water.Size / 2000
}

// EffectiveFloorDepth returns the floor depth, deriving it from the size when unset.
func (water *Water) EffectiveFloorDepth() float32 {
	if water.FloorDepth > 0 {
		return water.FloorDepth
	}
	return water.Size / 500
}

// EffectiveColorDepth returns the color depth, deriving it from the floor depth when unset.
func (water *Water) EffectiveColorDepth() float32 {
	if water.ColorDepth > 0 {
		return water.ColorDepth
	}
	return water.EffectiveFloorDepth() / 8
}

// Environment holds the lighting and atmosphere.
type Environment struct {
	SunDirection  graphics.Vector // towards the sun, normalized
	SunColor      graphics.Vector
	SkyZenith     graphics.Vector
	SkyHorizon    graphics.Vector
	GroundAmbient graphics.Vector
	Ambient       float32
	FogColor      graphics.Vector
	FogNear       float32
	FogFar        float32 // 0 = no fog
	Water         *Water
	VerticalScale float32 // vertical exaggeration applied to the whole scene (0 = 1)
	Sky           *Sky    // sky over the day and night (nil = DefaultSky)
	Wind          Wind
	Snow          *Snow           // snow on the ground above a height (nil = none)
	FoliageTint   graphics.Vector // colour foliage materials take (alpha = how much; zero = none): the season's
}

// Snow covers the lit surfaces that face up above a height, blending over a band.
type Snow struct {
	Level float32         // world units, before vertical scaling
	Blend float32         // world units over which the snow fades in
	Color graphics.Vector // linear
}

// Wind moves clouds and bends plants (materials with Sway).
type Wind struct {
	Direction graphics.Vector // horizontal direction the wind blows towards
	Strength  float32         // 0 calm, 1 strong
}

// DefaultEnvironment returns a daylight environment.
func DefaultEnvironment() Environment {
	return Environment{
		SunDirection:  graphics.Vector{-0.5, 0.6, 0.6, 0}.Normalize(),
		SunColor:      graphics.Vector{1, 0.95, 0.85, 1},
		SkyZenith:     graphics.Vector{0.28, 0.48, 0.72, 1},
		SkyHorizon:    graphics.Vector{0.74, 0.82, 0.86, 1},
		GroundAmbient: graphics.Vector{0.23, 0.27, 0.2, 1},
		Ambient:       0.55,
		FogColor:      graphics.Vector{0.74, 0.82, 0.86, 1},
		VerticalScale: 1,
		Sky:           DefaultSky(),
		Wind:          Wind{Direction: graphics.Vector{1, 0, 0.3, 0}.Normalize(), Strength: 0.35},
	}
}

var fallbackSky = DefaultSky()

// EffectiveSky returns the sky, or the default sky when unset.
func (environment Environment) EffectiveSky() *Sky {
	return cmp.Or(environment.Sky, fallbackSky)
}

// EffectiveVerticalScale returns the vertical scale, treating 0 as 1.
func (environment Environment) EffectiveVerticalScale() float32 {
	return cmp.Or(environment.VerticalScale, 1)
}

// Scene is everything a renderer draws: the tree of nodes, the environment, the point lights
// and the overlay. Backends read it; programs build it and change it between frames.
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
// may have is walked within a console's small, fixed stack.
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

// Bounds returns the world-space bounding box of all meshes (instances counted by their origin).
// A scene with nothing to measure gives a minimum above its maximum: +Inf to −Inf.
func (scene *Scene) Bounds() (minimum, maximum graphics.Vector) {
	box := newBoundingBox()
	scene.Walk(func(node *Node, world graphics.Matrix) {
		switch {
		case node.Mesh == nil:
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
	for axis := 0; axis < 3; axis++ {
		box.minimum[axis] = float32(math.Min(float64(box.minimum[axis]), float64(point[axis])))
		box.maximum[axis] = float32(math.Max(float64(box.maximum[axis]), float64(point[axis])))
	}
}

// isFinite tells whether a point's x, y and z are all numbers, neither NaN nor infinite.
func isFinite(point graphics.Vector) bool {
	for axis := 0; axis < 3; axis++ {
		if math.IsNaN(float64(point[axis])) || math.IsInf(float64(point[axis]), 0) {
			return false
		}
	}
	return true
}

// ComputeNormals fills smooth vertex normals from the triangles (weighted by triangle area). A
// triangle with an index past the positions is left out.
func (mesh *Mesh) ComputeNormals() {
	normals := make([]float32, len(mesh.Positions))
	mesh.ForEachTriangle(func(first, second, third uint32) {
		if !mesh.namesVertices(first, second, third) {
			return // an index past the positions (a mesh a program built) has no corner to turn
		}
		faceNormal := triangleNormal(mesh.Vertex(first), mesh.Vertex(second), mesh.Vertex(third))
		for _, vertex := range []uint32{first, second, third} {
			normals[3*vertex] += faceNormal[0]
			normals[3*vertex+1] += faceNormal[1]
			normals[3*vertex+2] += faceNormal[2]
		}
	})
	normalizeEachTriple(normals)
	mesh.Normals = normals
}

// namesVertices tells whether every corner of a triangle is one of the mesh's vertices: a mesh a
// program builds can hold an index past its positions, and reading that corner panicked.
func (mesh *Mesh) namesVertices(first, second, third uint32) bool {
	return uint64(max(first, second, third)) < uint64(mesh.VertexCount())
}

// triangleNormal returns the unnormalized normal of a triangle (its length is twice the area).
func triangleNormal(first, second, third graphics.Vector) graphics.Vector {
	edgeOne := graphics.Vector{second[0] - first[0], second[1] - first[1], second[2] - first[2], 0}
	edgeTwo := graphics.Vector{third[0] - first[0], third[1] - first[1], third[2] - first[2], 0}
	return edgeOne.Cross(edgeTwo)
}

// normalizeEachTriple normalizes consecutive xyz triples; zero vectors become straight up.
func normalizeEachTriple(values []float32) {
	for index := 0; index+2 < len(values); index += 3 {
		unit := graphics.Vector{values[index], values[index+1], values[index+2], 0}.Normalize()
		if unit == (graphics.Vector{}) {
			unit = graphics.Vector{0, 1, 0, 0}
		}
		values[index], values[index+1], values[index+2] = unit[0], unit[1], unit[2]
	}
}

// smoothStep goes smoothly from 0 at low to 1 at high (high may be below low, to go down). The
// sky works in float32 and the built-in textures in float64, so it takes either.
func smoothStep[Number float32 | float64](low, high, value Number) Number {
	share := clampToUnit((value - low) / (high - low))
	return share * share * (3 - 2*share)
}

// clampToUnit keeps a value between 0 and 1; NaN stays NaN.
func clampToUnit[Number float32 | float64](value Number) Number { return min(max(value, 0), 1) }
